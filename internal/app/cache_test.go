package app

import (
	"context"
	"testing"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/kube"
)

type scriptedProvider struct {
	contexts []kube.Context
	calls    int
	seen     []kube.ListOptions
	list     func(kube.ListOptions) (*kube.ListResult, error)
}

func (p *scriptedProvider) Contexts(context.Context) ([]kube.Context, error) {
	return p.contexts, nil
}

func (p *scriptedProvider) ListPods(_ context.Context, opts kube.ListOptions) (*kube.ListResult, error) {
	p.calls++
	p.seen = append(p.seen, opts)
	if p.list != nil {
		return p.list(opts)
	}
	return &kube.ListResult{Contexts: p.contexts, FetchedAt: time.Now()}, nil
}

func (p *scriptedProvider) ListMetrics(context.Context, kube.ListOptions) (*kube.MetricsResult, error) {
	return &kube.MetricsResult{}, nil
}

func (p *scriptedProvider) GetPod(context.Context, kube.PodRef) (*kube.PodDetail, error) {
	return nil, nil
}

func (p *scriptedProvider) Close() error { return nil }

func TestWarmKeepsCachedPodsForFailedContext(t *testing.T) {
	cfg := config.Default()
	cfg.Kube.CacheTTL = config.Duration(time.Minute)
	provider := &scriptedProvider{
		contexts: []kube.Context{{Name: "broken", Env: "prod"}},
		list: func(kube.ListOptions) (*kube.ListResult, error) {
			return &kube.ListResult{
				Contexts:  providerContexts("broken"),
				Errors:    []kube.ContextError{{Context: "broken", Error: "timeout"}},
				FetchedAt: time.Now(),
			}, nil
		},
	}
	service, err := NewWithProvider(cfg, provider)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	service.cache = nil
	service.contextCache["broken"] = contextSnapshot{
		Context:   "broken",
		Pods:      []kube.Pod{{Context: "broken", Namespace: "apps", Name: "api"}},
		FetchedAt: time.Now().Add(-2 * time.Minute),
	}

	snapshot, err := service.Warm(context.Background(), WarmRequest{ForceRefresh: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Errors) != 1 {
		t.Fatalf("errors = %v", snapshot.Errors)
	}
	if len(snapshot.Pods) != 1 || snapshot.Pods[0].Name != "api" {
		t.Fatalf("pods = %+v, want cached api pod", snapshot.Pods)
	}
}

func TestWarmRefreshesOnlyStaleContexts(t *testing.T) {
	cfg := config.Default()
	cfg.Kube.CacheTTL = config.Duration(time.Minute)
	provider := &scriptedProvider{
		contexts: []kube.Context{{Name: "ok"}, {Name: "stale"}},
		list: func(opts kube.ListOptions) (*kube.ListResult, error) {
			pods := make([]kube.Pod, 0, len(opts.Contexts))
			for _, name := range opts.Contexts {
				pods = append(pods, kube.Pod{Context: name, Namespace: "apps", Name: "new"})
			}
			return &kube.ListResult{Contexts: providerContexts("ok", "stale"), Pods: pods, FetchedAt: time.Now()}, nil
		},
	}
	service, err := NewWithProvider(cfg, provider)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	service.cache = nil
	service.contextCache["ok"] = contextSnapshot{
		Context:   "ok",
		Pods:      []kube.Pod{{Context: "ok", Namespace: "apps", Name: "old"}},
		FetchedAt: time.Now(),
	}
	service.contextCache["stale"] = contextSnapshot{
		Context:   "stale",
		Pods:      []kube.Pod{{Context: "stale", Namespace: "apps", Name: "old"}},
		FetchedAt: time.Now().Add(-2 * time.Minute),
	}

	snapshot, err := service.Warm(context.Background(), WarmRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(provider.seen) != 1 {
		t.Fatalf("provider calls = %d, want 1", len(provider.seen))
	}
	if got := provider.seen[0].Contexts; len(got) != 1 || got[0] != "stale" {
		t.Fatalf("listed contexts = %v, want [stale]", got)
	}
	if len(snapshot.Pods) != 2 {
		t.Fatalf("pods = %+v, want ok old and stale new", snapshot.Pods)
	}
	names := map[string]string{}
	for _, pod := range snapshot.Pods {
		names[pod.Context] = pod.Name
	}
	if names["ok"] != "old" || names["stale"] != "new" {
		t.Fatalf("pod names = %v", names)
	}
}

func TestWarmReusesFreshSnapshot(t *testing.T) {
	cfg := config.Default()
	cfg.Kube.CacheTTL = config.Duration(time.Minute)
	provider := &scriptedProvider{contexts: []kube.Context{{Name: "ok"}}}
	service, err := NewWithProvider(cfg, provider)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	service.cache = nil

	if _, err := service.Warm(context.Background(), WarmRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Warm(context.Background(), WarmRequest{}); err != nil {
		t.Fatal(err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.calls)
	}
}

func providerContexts(names ...string) []kube.Context {
	contexts := make([]kube.Context, 0, len(names))
	for _, name := range names {
		contexts = append(contexts, kube.Context{Name: name})
	}
	return contexts
}
