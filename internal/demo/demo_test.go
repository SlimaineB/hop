package demo

import (
	"context"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/plugin"
)

func TestRuntimeContainsEverySource(t *testing.T) {
	runtime, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer runtime.Close()

	snapshot := runtime.App.Snapshot()
	if snapshot == nil || len(snapshot.Pods) != 12 {
		t.Fatalf("snapshot = %+v", snapshot)
	}

	got := map[string]bool{}
	for _, source := range runtime.Registry.Sources() {
		got[source.ID()] = true
	}
	for _, id := range []string{"pods", "servers", "containers", "repos", "packages", "deps", "tickets", "shortcuts"} {
		if !got[id] {
			t.Fatalf("source %s missing: %+v", id, got)
		}
	}

	response := runtime.Registry.Search(context.Background(), plugin.Query{Raw: "checkout", Limit: 100})
	if len(response.Sections) == 0 {
		t.Fatal("search returned no sections")
	}
}

func TestBackendDetailStatsAndLogs(t *testing.T) {
	runtime, err := New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer runtime.Close()

	ref := runtime.App.Snapshot().Pods[0].Ref()
	detail, err := runtime.Backend.Detail(context.Background(), ref, nil)
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Pod.Node == nil || len(detail.Pod.Events) == 0 {
		t.Fatalf("detail = %+v", detail)
	}
	stats, err := runtime.Backend.PodStats(context.Background(), ref)
	if err != nil {
		t.Fatalf("PodStats: %v", err)
	}
	if stats.CPU <= 0 || stats.Node == nil {
		t.Fatalf("stats = %+v", stats)
	}
	logs, err := runtime.Backend.PodLogs(context.Background(), ref, nil)
	if err != nil {
		t.Fatalf("PodLogs: %v", err)
	}
	if !strings.Contains(logs, "INFO") {
		t.Fatalf("logs = %q", logs)
	}
}

func TestNamedContextsDiffer(t *testing.T) {
	acme, err := NewNamed("acme", Options{})
	if err != nil {
		t.Fatalf("NewNamed acme: %v", err)
	}
	defer acme.Close()
	beta, err := NewNamed("beta", Options{})
	if err != nil {
		t.Fatalf("NewNamed beta: %v", err)
	}
	defer beta.Close()

	if got := len(acme.App.Snapshot().Pods); got != 12 {
		t.Fatalf("acme pods = %d", got)
	}
	if got := len(beta.App.Snapshot().Pods); got == 0 || got >= 12 {
		t.Fatalf("beta pods = %d, want a smaller staging-only set", got)
	}
	if len(acme.Config.Servers) == len(beta.Config.Servers) {
		t.Fatalf("expected different server inventories")
	}
	if len(beta.Config.Kube.ExcludeContexts) == 0 {
		t.Fatalf("beta should exclude demo-prod")
	}
}

func TestDemoIncludesReachableLocalhost(t *testing.T) {
	for _, name := range []string{"acme", "beta"} {
		cfg := ConfigFor(name, Options{})
		found := false
		for _, server := range cfg.Servers {
			if server.Name != "localhost" {
				continue
			}
			found = true
			if server.Host != "127.0.0.1" {
				t.Fatalf("%s localhost host = %q", name, server.Host)
			}
			if server.NetworkChecks == nil || !*server.NetworkChecks {
				t.Fatalf("%s localhost network checks are disabled", name)
			}
			if server.SSHChecks == nil || !*server.SSHChecks {
				t.Fatalf("%s localhost machine checks are disabled", name)
			}
		}
		if !found {
			t.Fatalf("%s demo has no localhost server", name)
		}
	}
}

func TestDemoAppsExercisePortalDetails(t *testing.T) {
	cfg := Config()
	if len(cfg.Apps) < 13 {
		t.Fatalf("apps = %d, want at least 13", len(cfg.Apps))
	}
	var checkout bool
	for _, app := range cfg.Apps {
		if app.Name != "checkout-api" {
			continue
		}
		checkout = true
		if len(app.Links) != 3 || len(app.Servers) != 2 || len(app.Kubernetes) != 2 || len(app.Dependencies) != 2 {
			t.Fatalf("checkout details = links %d servers %d kube %d deps %d", len(app.Links), len(app.Servers), len(app.Kubernetes), len(app.Dependencies))
		}
		if len(app.Links[0].Credentials) != 2 {
			t.Fatalf("checkout credentials = %+v", app.Links[0].Credentials)
		}
	}
	if !checkout {
		t.Fatal("checkout-api missing from demo")
	}
}
