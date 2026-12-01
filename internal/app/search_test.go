package app

import (
	"context"
	"testing"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/kube"
)

type captureProvider struct {
	contexts []kube.Context
	last     []string
	lastOpts kube.ListOptions
	calls    int
}

func (p *captureProvider) Contexts(context.Context) ([]kube.Context, error) {
	return p.contexts, nil
}

func (p *captureProvider) ListPods(_ context.Context, opts kube.ListOptions) (*kube.ListResult, error) {
	p.calls++
	p.last = append([]string(nil), opts.Contexts...)
	p.lastOpts = opts
	return &kube.ListResult{Contexts: p.contexts, FetchedAt: time.Now()}, nil
}

func (p *captureProvider) ListMetrics(context.Context, kube.ListOptions) (*kube.MetricsResult, error) {
	return &kube.MetricsResult{}, nil
}

func (p *captureProvider) GetPod(context.Context, kube.PodRef) (*kube.PodDetail, error) {
	return nil, nil
}

func (p *captureProvider) Close() error { return nil }

func TestSearchScopesWarmupToEnvironment(t *testing.T) {
	cfg := config.Default()
	cfg.Kube.CacheTTL = 0
	provider := &captureProvider{contexts: []kube.Context{
		{Name: "prod-eu", Env: "prod"},
		{Name: "dev-eu", Env: "dev"},
	}}
	service, err := NewWithProvider(cfg, provider)
	if err != nil {
		t.Fatal(err)
	}
	service.cache = nil

	if _, err := service.Search(context.Background(), SearchRequest{Query: "api", Env: "prod"}); err != nil {
		t.Fatal(err)
	}
	if len(provider.last) != 1 || provider.last[0] != "prod-eu" {
		t.Fatalf("warm contexts = %v, want [prod-eu]", provider.last)
	}
}

func TestSearchDetectsEnvironmentTerm(t *testing.T) {
	cfg := config.Default()
	cfg.Kube.CacheTTL = 0
	provider := &captureProvider{contexts: []kube.Context{
		{Name: "prod-eu", Env: "prod"},
		{Name: "dev-eu", Env: "dev"},
		{Name: "uat-eu", Env: "uat"},
	}}
	service, err := NewWithProvider(cfg, provider)
	if err != nil {
		t.Fatal(err)
	}
	service.cache = nil

	if _, err := service.Search(context.Background(), SearchRequest{Query: "api prod"}); err != nil {
		t.Fatal(err)
	}
	if len(provider.last) != 1 || provider.last[0] != "prod-eu" {
		t.Fatalf("warm contexts = %v, want [prod-eu]", provider.last)
	}

	if _, err := service.Search(context.Background(), SearchRequest{Query: "api prod uat"}); err != nil {
		t.Fatal(err)
	}
	if len(provider.last) != 2 {
		t.Fatalf("warm contexts = %v, want prod and uat", provider.last)
	}
}

func TestSearchPushesNamespaceAndLabelFilters(t *testing.T) {
	cfg := config.Default()
	cfg.Kube.CacheTTL = 0
	provider := &captureProvider{contexts: []kube.Context{{Name: "prod-eu", Env: "prod"}}}
	service, err := NewWithProvider(cfg, provider)
	if err != nil {
		t.Fatal(err)
	}
	service.cache = nil

	if _, err := service.Search(context.Background(), SearchRequest{Query: "api ns:apps label:app=api"}); err != nil {
		t.Fatal(err)
	}
	if got := provider.lastOpts.Namespaces; len(got) != 1 || got[0] != "apps" {
		t.Fatalf("namespaces = %v, want [apps]", got)
	}
	if provider.lastOpts.LabelSelector != "app=api" {
		t.Fatalf("label selector = %q, want app=api", provider.lastOpts.LabelSelector)
	}
}

func TestSearchPushesOnlySafeFilters(t *testing.T) {
	cfg := config.Default()
	cfg.Kube.CacheTTL = 0
	provider := &captureProvider{contexts: []kube.Context{{Name: "prod-eu", Env: "prod"}}}
	service, err := NewWithProvider(cfg, provider)
	if err != nil {
		t.Fatal(err)
	}
	service.cache = nil

	if _, err := service.Search(context.Background(), SearchRequest{Query: "api ns:prod-* label:app=api label:!tier"}); err != nil {
		t.Fatal(err)
	}
	if len(provider.lastOpts.Namespaces) != 0 {
		t.Fatalf("namespaces = %v, want none", provider.lastOpts.Namespaces)
	}
	if provider.lastOpts.LabelSelector != "app=api" {
		t.Fatalf("label selector = %q, want app=api", provider.lastOpts.LabelSelector)
	}
}

func TestSearchFullSnapshotIgnoresScopedFetch(t *testing.T) {
	cfg := config.Default()
	cfg.Kube.CacheTTL = 0
	provider := &captureProvider{contexts: []kube.Context{{Name: "prod-eu", Env: "prod"}}}
	service, err := NewWithProvider(cfg, provider)
	if err != nil {
		t.Fatal(err)
	}
	service.cache = nil

	if _, err := service.Search(context.Background(), SearchRequest{Query: "api ns:apps", FullSnapshot: true}); err != nil {
		t.Fatal(err)
	}
	if len(provider.lastOpts.Namespaces) != 0 {
		t.Fatalf("namespaces = %v, want none", provider.lastOpts.Namespaces)
	}
}

func TestSearchScopesContextFilter(t *testing.T) {
	cfg := config.Default()
	cfg.Kube.CacheTTL = 0
	provider := &captureProvider{contexts: []kube.Context{
		{Name: "prod-eu", Env: "prod"},
		{Name: "dev-eu", Env: "dev"},
	}}
	service, err := NewWithProvider(cfg, provider)
	if err != nil {
		t.Fatal(err)
	}
	service.cache = nil

	if _, err := service.Search(context.Background(), SearchRequest{Query: "api ctx:prod-*"}); err != nil {
		t.Fatal(err)
	}
	if len(provider.last) != 1 || provider.last[0] != "prod-eu" {
		t.Fatalf("warm contexts = %v, want [prod-eu]", provider.last)
	}
}

func TestSearchPushesRequestNamespaces(t *testing.T) {
	cfg := config.Default()
	cfg.Kube.CacheTTL = 0
	provider := &captureProvider{contexts: []kube.Context{{Name: "prod-eu", Env: "prod"}}}
	service, err := NewWithProvider(cfg, provider)
	if err != nil {
		t.Fatal(err)
	}
	service.cache = nil

	if _, err := service.Search(context.Background(), SearchRequest{Query: "api", Namespaces: []string{"apps"}}); err != nil {
		t.Fatal(err)
	}
	if got := provider.lastOpts.Namespaces; len(got) != 1 || got[0] != "apps" {
		t.Fatalf("namespaces = %v, want [apps]", got)
	}
}
