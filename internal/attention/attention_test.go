package attention

import (
	"strings"
	"testing"
	"time"

	"github.com/SlimaineB/hop/internal/dashboard"
	"github.com/SlimaineB/hop/internal/diag"
)

func TestBuildUnifiesPodsAppsAndServers(t *testing.T) {
	overview := &dashboard.Overview{
		IssueTotal: 2,
		Issues: []dashboard.PodIssue{{
			Context: "prod", Namespace: "shop", Name: "api-0", Env: "prod",
			App: "api", Phase: "Running", Reason: "CrashLoopBackOff",
			Ready: false, Restarts: 12, Age: "2h", Severity: 120,
		}},
		Servers: []dashboard.ServerCard{
			{Name: "web01", Host: "10.0.0.5", Env: "prod", Status: "err", Error: "ssh timeout"},
			{Name: "web02", Host: "10.0.0.6", Status: "warn", FailedUnits: []string{"nginx.service"}},
			{Name: "web03", Host: "10.0.0.7", Status: "ok"},
		},
	}
	reports := []*diag.Report{
		{Kind: "app", Target: "checkout", Env: "prod", Verdict: diag.SeverityCritical, Summary: "health check failed", Findings: []diag.Finding{{Remedy: "restart the app"}}},
		{Kind: "app", Target: "worker", Verdict: diag.SeverityWarning, Summary: "one probe failed"},
		{Kind: "app", Target: "docs", Verdict: diag.SeverityInfo},
	}
	view := Build(overview, reports)
	if view.Summary.Total != 5 || view.Summary.Critical != 3 || view.Summary.Warning != 2 {
		t.Fatalf("summary = %+v", view.Summary)
	}
	if view.Summary.Pods != 1 || view.Summary.Apps != 2 || view.Summary.Servers != 2 {
		t.Fatalf("kind summary = %+v", view.Summary)
	}
	if !view.Truncated {
		t.Fatal("expected truncated issue list")
	}
	if view.Items[0].Kind != "pod" || view.Items[0].Severity != SeverityCritical {
		t.Fatalf("first item = %+v", view.Items[0])
	}
	if !strings.Contains(view.Items[0].URL, "context=prod") || !strings.Contains(view.Items[0].URL, "name=api-0") {
		t.Fatalf("pod url = %q", view.Items[0].URL)
	}
	app := findItem(view.Items, "app:checkout")
	if app == nil || app.Hint != "restart the app" || app.URL != "/app?name=checkout" {
		t.Fatalf("app item = %+v", app)
	}
	server := findItem(view.Items, "server:web01")
	if server == nil || server.Detail != "ssh timeout" {
		t.Fatalf("server item = %+v", server)
	}
	if findItem(view.Items, "server:web03") != nil {
		t.Fatal("healthy server should not be listed")
	}
	if findItem(view.Items, "app:docs") != nil {
		t.Fatal("info app should not be listed")
	}
}

func TestBuildWithoutOverview(t *testing.T) {
	view := Build(nil, []*diag.Report{{
		Kind: "app", Target: "api", Verdict: diag.SeverityWarning,
		CheckedAt: time.Now(),
	}})
	if len(view.Items) != 1 || view.Summary.Warning != 1 {
		t.Fatalf("view = %+v", view)
	}
}

func findItem(items []Item, id string) *Item {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}
