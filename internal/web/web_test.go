package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/attention"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/dashboard"
	"github.com/SlimaineB/hop/internal/diag"
	"github.com/SlimaineB/hop/internal/doctor"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/plugin"
	"github.com/SlimaineB/hop/internal/plugins"
	"github.com/SlimaineB/hop/internal/search"
)

type fakeBackend struct {
	detail *app.Detail
	stats  *kube.PodStats
	rng    *search.TimeRange
	result *app.SearchResult
}

func (f *fakeBackend) Contexts(context.Context) ([]kube.Context, error) { return nil, nil }

func (f *fakeBackend) Search(context.Context, app.SearchRequest) (*app.SearchResult, error) {
	return f.searchResult(), nil
}

func (f *fakeBackend) SearchLocal(app.SearchRequest) (*app.SearchResult, error) {
	return f.searchResult(), nil
}

func (f *fakeBackend) searchResult() *app.SearchResult {
	if f.result != nil {
		return f.result
	}
	return &app.SearchResult{}
}

func (f *fakeBackend) Detail(_ context.Context, _ kube.PodRef, rng *search.TimeRange) (*app.Detail, error) {
	f.rng = rng
	return f.detail, nil
}

func (f *fakeBackend) PodStats(_ context.Context, ref kube.PodRef) (*kube.PodStats, error) {
	if f.stats != nil {
		return f.stats, nil
	}
	return &kube.PodStats{Context: ref.Context, Namespace: ref.Namespace, Name: ref.Name, Source: "kubelet"}, nil
}

func (f *fakeBackend) PodLogs(context.Context, kube.PodRef, *search.TimeRange) (string, error) {
	return "2026-11-27T10:00:00Z [api] INFO started\n2026-11-27T10:00:01Z [api] ERROR boom\n", nil
}

func (f *fakeBackend) Stats() app.Stats { return app.Stats{} }

func (f *fakeBackend) Snapshot() *app.Snapshot { return nil }

func TestDomainPagesExposeProviders(t *testing.T) {
	cfg := &config.Config{
		Providers: map[string]config.ProviderConfig{
			"jira-lab":   {Type: "jira"},
			"gitlab-lab": {Type: "gitlab"},
		},
		ContainerRegistries: []config.RegistryConfig{
			{Host: "ghcr.io", Type: "ghcr"},
			{Host: "registry.example.com", Type: "artifactory"},
			{Host: "registry.gitlab.com", Type: "gitlab"},
		},
		Git: config.Git{Providers: map[string]string{
			"github.com":         "github",
			"gitlab.example.com": "gitlab",
			"bitbucket.org":      "bitbucket",
		}},
	}
	server, err := New(&fakeBackend{}, Options{Config: cfg})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	cases := []struct {
		path string
		want string
	}{
		{"/tickets", `["gitlab-lab","jira-lab"]`},
		{"/images", `["artifactory","ghcr","gitlab"]`},
		{"/git", `["bitbucket","github","gitlab"]`},
	}
	for _, tc := range cases {
		recorder := httptest.NewRecorder()
		server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d, body=%s", tc.path, recorder.Code, recorder.Body.String())
		}
		body := recorder.Body.String()
		for _, needle := range []string{`id="provider-tabs"`, tc.want, "page-config.js", "page-config.css"} {
			if !strings.Contains(body, needle) {
				t.Fatalf("%s body missing %q", tc.path, needle)
			}
		}
	}

	actionCases := []struct {
		path string
		want string
	}{
		{"/kubernetes", `data-page-config="kubeconfigs,kube_contexts"`},
		{"/git", `data-page-config-add="git_repos"`},
		{"/images", `data-page-config-add="packages_images"`},
		{"/tickets", `data-page-config-add="providers"`},
	}
	for _, tc := range actionCases {
		recorder := httptest.NewRecorder()
		server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d", tc.path, recorder.Code)
		}
		if body := recorder.Body.String(); !strings.Contains(body, tc.want) {
			t.Fatalf("%s body missing config action %q", tc.path, tc.want)
		}
	}

	for _, path := range []string{"/kubernetes", "/containers", "/packages", "/search"} {
		recorder := httptest.NewRecorder()
		server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d, body=%s", path, recorder.Code, recorder.Body.String())
		}
		if strings.Contains(recorder.Body.String(), `id="provider-tabs"`) {
			t.Fatalf("%s should not expose provider tabs", path)
		}
	}
}

func TestDomainProvidersDefaults(t *testing.T) {
	server := &Server{options: Options{Config: &config.Config{}}}
	if got := strings.Join(server.domainProviders("packages"), ","); got != "ghcr,gitlab" {
		t.Fatalf("package providers = %q", got)
	}
	if got := server.domainProviders("tickets"); len(got) != 0 {
		t.Fatalf("ticket providers = %+v", got)
	}
	if got := server.domainProviders("repos"); len(got) != 0 {
		t.Fatalf("repo providers = %+v", got)
	}
}

func TestTemplatesRender(t *testing.T) {
	backend := &fakeBackend{detail: sampleDetail()}
	server, err := New(backend, Options{})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	index := httptest.NewRecorder()
	server.Handler().ServeHTTP(index, httptest.NewRequest(http.MethodGet, "/dashboard", nil))
	if index.Code != http.StatusOK {
		t.Fatalf("index status = %d, body=%s", index.Code, index.Body.String())
	}
	for _, needle := range []string{"Fleet health", "Group by", "dashboard.js", "theme-toggle"} {
		if !strings.Contains(index.Body.String(), needle) {
			t.Fatalf("dashboard body missing %q", needle)
		}
	}

	for _, path := range []string{"/", "/cockpit"} {
		cockpitPage := httptest.NewRecorder()
		server.Handler().ServeHTTP(cockpitPage, httptest.NewRequest(http.MethodGet, path, nil))
		if cockpitPage.Code != http.StatusOK {
			t.Fatalf("cockpit %s status = %d, body=%s", path, cockpitPage.Code, cockpitPage.Body.String())
		}
		for _, needle := range []string{"cx-app-field", "cockpit.js", "cockpit.css", "page-config.js", "page-config.css", `id="page-config"`, "cx-rail-left", "cx-rail-right", "Monitoring", "Kubernetes", "Applications", "side-switch", "frame-view"} {
			if !strings.Contains(cockpitPage.Body.String(), needle) {
				t.Fatalf("cockpit %s body missing %q", path, needle)
			}
		}
	}

	searchPage := httptest.NewRecorder()
	server.Handler().ServeHTTP(searchPage, httptest.NewRequest(http.MethodGet, "/search", nil))
	if searchPage.Code != http.StatusOK {
		t.Fatalf("search status = %d, body=%s", searchPage.Code, searchPage.Body.String())
	}
	searchBody := searchPage.Body.String()
	for _, needle := range []string{"Search everything", "data-palette-open", "topbar-home", `data-page-config="shortcuts"`} {
		if !strings.Contains(searchBody, needle) {
			t.Fatalf("search body missing %q", needle)
		}
	}

	domainPage := httptest.NewRecorder()
	server.Handler().ServeHTTP(domainPage, httptest.NewRequest(http.MethodGet, "/git", nil))
	if domainPage.Code != http.StatusOK {
		t.Fatalf("domain status = %d, body=%s", domainPage.Code, domainPage.Body.String())
	}
	for _, needle := range []string{"Git", `data-sources="repos"`, "index.js", `data-view="list"`, `data-view="cards"`} {
		if !strings.Contains(domainPage.Body.String(), needle) {
			t.Fatalf("domain body missing %q", needle)
		}
	}

	values := url.Values{}
	values.Set("context", "prod-eu")
	values.Set("namespace", "apps")
	values.Set("name", "api-123")
	values.Set("q", "12h 14h")
	request := httptest.NewRequest(http.MethodGet, "/pod?"+values.Encode(), nil)
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("pod status = %d, body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, needle := range []string{"api-123", "node-1", "10.0.1.2", "Logs/metrics range", "kubectl", "Topology", "topology-data", "Ingress", "data-tabs", `role="tab"`, "panel-overview", "panel-topology", "Live usage", "data-live-metrics", "data-live-refresh", "panel-logs", "data-pod-logs", "Requests / limits", "req 250m / lim 1.00c", "req 256.0 MiB / lim 512.0 MiB"} {
		if !strings.Contains(body, needle) {
			t.Fatalf("pod body missing %q", needle)
		}
	}
	if backend.rng == nil {
		t.Fatalf("backend did not receive time range")
	}
}

func TestEmbedFramingHeaders(t *testing.T) {
	backend := &fakeBackend{detail: sampleDetail()}
	server, err := New(backend, Options{})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	cases := []struct {
		path      string
		frame     string
		ancestors string
	}{
		{path: "/dashboard", frame: "DENY", ancestors: "frame-ancestors 'none'"},
		{path: "/dashboard?embed=1", frame: "SAMEORIGIN", ancestors: "frame-ancestors 'self'"},
	}
	for _, tc := range cases {
		recorder := httptest.NewRecorder()
		server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d", tc.path, recorder.Code)
		}
		if got := recorder.Header().Get("X-Frame-Options"); got != tc.frame {
			t.Fatalf("%s X-Frame-Options = %q, want %q", tc.path, got, tc.frame)
		}
		if csp := recorder.Header().Get("Content-Security-Policy"); !strings.Contains(csp, tc.ancestors) {
			t.Fatalf("%s CSP = %q, want %q", tc.path, csp, tc.ancestors)
		}
	}
}

func TestPodStatsEndpoint(t *testing.T) {
	backend := &fakeBackend{stats: &kube.PodStats{
		Context: "prod-eu", Namespace: "apps", Name: "api-123",
		Source: "kubelet", CPU: 750, Memory: 512 * 1024 * 1024,
		Network: kube.NetworkStats{RxBytes: 1000, TxBytes: 2000},
		Disk:    kube.DiskStats{UsedBytes: 10, CapacityBytes: 100},
	}}
	server, err := New(backend, Options{})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	values := url.Values{}
	values.Set("context", "prod-eu")
	values.Set("namespace", "apps")
	values.Set("name", "api-123")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/pod/stats?"+values.Encode(), nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	var stats kube.PodStats
	if err := json.NewDecoder(response.Body).Decode(&stats); err != nil {
		t.Fatal(err)
	}
	if stats.Source != "kubelet" || stats.CPU != 750 || stats.Disk.CapacityBytes != 100 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestPodLogsEndpoint(t *testing.T) {
	server, err := New(&fakeBackend{}, Options{})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	values := url.Values{}
	values.Set("context", "prod-eu")
	values.Set("namespace", "apps")
	values.Set("name", "api-123")
	values.Set("q", "12h 14h")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/pod/logs?"+values.Encode(), nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	var payload struct {
		Logs  string `json:"logs"`
		Range string `json:"range"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload.Logs, "ERROR boom") || payload.Range == "" {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestIndexRendersShortcuts(t *testing.T) {
	server, err := New(&fakeBackend{}, Options{Shortcuts: []config.ShortcutConfig{
		{Name: "grafana", URL: "https://grafana.example.com", Keywords: []string{"metrics"}},
		{Name: "bad", URL: "javascript:alert(1)"},
	}})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/search", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	body := response.Body.String()
	for _, needle := range []string{"Browser shortcuts", "grafana", "https://grafana.example.com"} {
		if !strings.Contains(body, needle) {
			t.Fatalf("body missing %q", needle)
		}
	}
	if strings.Contains(body, "javascript:alert(1)") {
		t.Fatalf("unsafe shortcut URL rendered")
	}
}

type fakeDashboardPods struct {
	snapshot *app.Snapshot
}

func (f *fakeDashboardPods) Snapshot() *app.Snapshot { return f.snapshot }

func (f *fakeDashboardPods) Warm(context.Context, app.WarmRequest) (*app.Snapshot, error) {
	return f.snapshot, nil
}

func (f *fakeDashboardPods) Metrics(context.Context, app.MetricsRequest) (*kube.MetricsResult, error) {
	return &kube.MetricsResult{}, nil
}

func TestDashboardEndpoint(t *testing.T) {
	pods := &fakeDashboardPods{snapshot: &app.Snapshot{Pods: []kube.Pod{
		{Context: "prod", Namespace: "apps", Name: "api-1", Phase: "Running", Ready: true, Env: "prod", Labels: map[string]string{"app": "api"}},
	}}}
	server, err := New(&fakeBackend{}, Options{
		Dashboard: dashboard.New(pods, nil, &config.Config{}),
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/dashboard", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	var overview dashboard.Overview
	if err := json.NewDecoder(response.Body).Decode(&overview); err != nil {
		t.Fatal(err)
	}
	if overview.Totals.Pods != 1 || len(overview.Groups["env"]) != 1 {
		t.Fatalf("overview = %+v", overview)
	}
}

func TestDoctorPageAndEndpoint(t *testing.T) {
	cfg := &config.Config{Sources: config.Sources{Disabled: []string{"pods", "servers", "repos", "containers", "files", "s3", "tickets"}}}
	server, err := New(&fakeBackend{}, Options{Config: cfg})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	page := httptest.NewRecorder()
	server.Handler().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/doctor", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "doctor.js") {
		t.Fatalf("page status = %d, body=%s", page.Code, page.Body.String())
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/doctor", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	var report doctor.Report
	if err := json.NewDecoder(response.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	if report.Errors != 0 || len(report.Checks) == 0 {
		t.Fatalf("report = %+v", report)
	}
}

func TestAttentionPageAndEndpoint(t *testing.T) {
	pods := &fakeDashboardPods{snapshot: &app.Snapshot{Pods: []kube.Pod{
		{Context: "prod", Namespace: "apps", Name: "api-1", Phase: "Running", Ready: false, Restarts: 2, Env: "prod", Labels: map[string]string{"app": "api"}},
	}}}
	server, err := New(&fakeBackend{}, Options{
		Dashboard: dashboard.New(pods, nil, &config.Config{}),
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	page := httptest.NewRecorder()
	server.Handler().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/attention", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "attention.js") {
		t.Fatalf("page status = %d, body=%s", page.Code, page.Body.String())
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/attention", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	var view attention.View
	if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
		t.Fatal(err)
	}
	if view.Summary.Total != 1 || view.Summary.Pods != 1 || len(view.Items) != 1 {
		t.Fatalf("view = %+v", view)
	}
	if view.Items[0].Kind != "pod" || view.Items[0].Severity != attention.SeverityCritical {
		t.Fatalf("item = %+v", view.Items[0])
	}
}

func TestDiagnosticsEndpoints(t *testing.T) {
	cfg := config.Config{Apps: []config.AppConfig{{
		Name: "checkout",
		Env:  "prod",
		Probes: []config.AppProbeConfig{
			{ID: "ok", Title: "Process", Type: "command", Command: "echo ready"},
		},
	}}}
	cfg.Normalize()
	server, err := New(&fakeBackend{}, Options{Apps: cfg.Apps, Diagnostics: cfg.Diagnostics})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	page := httptest.NewRecorder()
	server.Handler().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/diagnostics", nil))
	if page.Code != http.StatusOK {
		t.Fatalf("page status = %d, body=%s", page.Code, page.Body.String())
	}
	for _, needle := range []string{"App", "diag-apps", "diag-search", "diag-filters", "diag-pagination", "diagnostics.js", `data-page-config="connections,apps"`, `data-page-config-add="apps"`, "page-config.js"} {
		if !strings.Contains(page.Body.String(), needle) {
			t.Fatalf("diagnostics page missing %q", needle)
		}
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/diagnostics/apps", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("api status = %d, body=%s", response.Code, response.Body.String())
	}
	var payload struct {
		Apps []diag.Report `json:"apps"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Apps) != 1 || payload.Apps[0].Target != "checkout" || len(payload.Apps[0].Probes) != 1 {
		t.Fatalf("apps = %+v", payload.Apps)
	}
	if payload.Apps[0].Verdict != diag.SeverityInfo {
		t.Fatalf("verdict = %s, findings=%+v", payload.Apps[0].Verdict, payload.Apps[0].Findings)
	}
}

func TestUnifiedEndpointCombinesSections(t *testing.T) {
	backend := &fakeBackend{result: &app.SearchResult{
		Hits: []app.HitView{{Pod: kube.Pod{Name: "api-1"}}},
		Meta: app.Meta{TotalPods: 1},
	}}
	shortcuts := []config.ShortcutConfig{
		{Name: "grafana", URL: "https://grafana.example.com", Keywords: []string{"metrics"}},
	}
	registry := plugins.Build(&config.Config{}, plugins.Deps{Pods: backend, Shortcuts: shortcuts})
	server, err := New(backend, Options{Shortcuts: shortcuts, Registry: registry})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/unified?q=grafana", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	var result plugin.Response
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	pods := sectionByID(result.Sections, "pods")
	if pods == nil || len(pods.Items) != 1 || pods.Items[0].Title != "api-1" {
		t.Fatalf("pods = %+v", pods)
	}
	links := sectionByID(result.Sections, "shortcuts")
	if links == nil || len(links.Items) != 1 || links.Items[0].Title != "grafana" {
		t.Fatalf("shortcuts = %+v", links)
	}
	if result.Total != 2 {
		t.Fatalf("total = %d", result.Total)
	}

	restricted := httptest.NewRecorder()
	server.Handler().ServeHTTP(restricted, httptest.NewRequest(http.MethodGet, "/api/unified?q=grafana&sources=shortcuts", nil))
	if restricted.Code != http.StatusOK {
		t.Fatalf("restricted status = %d", restricted.Code)
	}
	var restrictedResult plugin.Response
	if err := json.NewDecoder(restricted.Body).Decode(&restrictedResult); err != nil {
		t.Fatal(err)
	}
	if len(restrictedResult.Sections) != 1 || restrictedResult.Sections[0].ID != "shortcuts" {
		t.Fatalf("restricted sections = %+v", restrictedResult.Sections)
	}
}

func sectionByID(sections []plugin.Result, id string) *plugin.Result {
	for i := range sections {
		if sections[i].ID == id {
			return &sections[i]
		}
	}
	return nil
}

func sampleDetail() *app.Detail {
	pod := kube.Pod{
		Context:         "prod-eu",
		Cluster:         "prod-eu-1",
		Env:             "prod",
		Display:         "PRODUCTION",
		Namespace:       "apps",
		Name:            "api-123",
		Phase:           "Running",
		Ready:           true,
		ReadyContainers: 1,
		ContainersCount: 1,
		Node:            "node-1",
		PodIP:           "10.0.2.10",
		StartTime:       time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC),
		OwnerKind:       "Deployment",
		OwnerName:       "api",
		CPURequest:      250,
		CPULimit:        1000,
		MemoryRequest:   256 << 20,
		MemoryLimit:     512 << 20,
		Containers: []kube.Container{
			{Name: "api", Image: "ghcr.io/example/api:1.0", Ready: true, State: "running"},
		},
	}
	node := &kube.NodeInfo{
		Name:              "node-1",
		Ready:             true,
		InternalIP:        "10.0.1.2",
		Hostname:          "node-1.internal",
		OperatingSystem:   "linux",
		Architecture:      "amd64",
		KernelVersion:     "6.8.0",
		ContainerRuntime:  "containerd://1.7.0",
		KubeletVersion:    "v1.30.1",
		CapacityCPU:       "8",
		CapacityMemory:    "32Gi",
		CapacityPods:      "110",
		AllocatableCPU:    "7500m",
		AllocatableMemory: "30Gi",
		AllocatablePods:   "100",
		Labels:            map[string]string{"zone": "eu-west-1a"},
		Taints:            []kube.NodeTaint{{Key: "dedicated", Value: "gpu", Effect: "NoSchedule"}},
		Conditions: []kube.NodeCondition{
			{Type: "Ready", Status: "True", Reason: "KubeletReady", LastHeartbeatTime: time.Now()},
		},
		CreationTimestamp: time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC),
	}
	return &app.Detail{
		Pod: kube.PodDetail{
			Pod:  pod,
			Node: node,
			Conditions: []kube.Condition{
				{Type: "Ready", Status: "True"},
			},
			Events: []kube.Event{
				{Type: "Normal", Reason: "Started", Message: "Started container api", LastSeen: time.Now()},
			},
			Labels:      map[string]string{"app": "api"},
			Annotations: map[string]string{"deployment.kubernetes.io/revision": "12"},
			Describe:    "Name: api-123",
			YAML:        "kind: Pod",
			Topology: &kube.Topology{
				Nodes: []kube.TopologyNode{
					{ID: "pod/apps/api-123", Kind: "Pod", Name: "api-123", Status: "Running", Command: "kubectl --context prod-eu -n apps describe pod api-123"},
					{ID: "ingress/apps/api", Kind: "Ingress", Name: "api", Status: "api.example.com"},
					{ID: "service/apps/api", Kind: "Service", Name: "api", Subtitle: "ClusterIP"},
				},
				Edges: []kube.TopologyEdge{
					{From: "ingress/apps/api", To: "service/apps/api", Label: "routes to"},
					{From: "service/apps/api", To: "pod/apps/api-123", Label: "selects"},
				},
			},
		},
		Context: app.ContextInfo{Name: "prod-eu", Cluster: "prod-eu-1", Env: "prod", Display: "PRODUCTION"},
		Commands: []actions.Command{
			{ID: "k9s", Label: "Open in k9s", Command: "k9s --context prod-eu -n apps"},
			{ID: "logs", Label: "Logs", Command: "kubectl logs api-123"},
		},
	}
}

func TestAPIKubeContexts(t *testing.T) {
	dir := t.TempDir()
	kubeconfig := filepath.Join(dir, "kubeconfig")
	if err := os.WriteFile(kubeconfig, []byte(`apiVersion: v1
kind: Config
clusters:
  - name: c1
    cluster:
      server: https://example.com
contexts:
  - name: dev-eu
    context:
      cluster: c1
      user: u
  - name: prod-eu
    context:
      cluster: c1
      user: u
current-context: dev-eu
users:
  - name: u
    user: {}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(configPath, []byte("kube:\n  kubeconfigs: ["+kubeconfig+"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Kube: config.Kube{Kubeconfigs: []string{kubeconfig}}}
	server, err := New(&fakeBackend{}, Options{ConfigPath: configPath, Config: cfg})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	get := httptest.NewRecorder()
	server.Handler().ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/kube-contexts", nil))
	if get.Code != http.StatusOK {
		t.Fatalf("get status = %d, body=%s", get.Code, get.Body.String())
	}
	var view kubeContextsView
	if err := json.Unmarshal(get.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(view.Contexts) != 2 || view.ReadOnly {
		t.Fatalf("view = %+v", view)
	}
	if !view.Contexts[0].Included || !view.Contexts[1].Included {
		t.Fatalf("contexts should be included by default: %+v", view.Contexts)
	}

	post := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/kube-contexts", strings.NewReader(`{"exclude":["prod-eu"],"env":{"dev-eu":"dev"}}`))
	request.Header.Set("Content-Type", "application/json")
	server.Handler().ServeHTTP(post, request)
	if post.Code != http.StatusOK {
		t.Fatalf("post status = %d, body=%s", post.Code, post.Body.String())
	}
	if err := json.Unmarshal(post.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode post: %v", err)
	}
	if len(view.Exclude) != 1 || view.Exclude[0] != "prod-eu" {
		t.Fatalf("exclude = %v", view.Exclude)
	}
	for _, item := range view.Contexts {
		if item.Name == "prod-eu" && item.Included {
			t.Fatalf("prod-eu should be excluded: %+v", view.Contexts)
		}
		if item.Name == "dev-eu" && item.EnvOverride != "dev" {
			t.Fatalf("dev-eu env override = %q", item.EnvOverride)
		}
	}
}

func TestDiagnosticsAppDependencyEndpoint(t *testing.T) {
	t.Setenv("CHECKOUT_CACHE_DSN", "redis://cache:6379")
	cfg := config.Config{Apps: []config.AppConfig{{
		Name: "checkout",
		Dependencies: []config.AppDependencyConfig{{
			Name:   "cache",
			Type:   "redis",
			DSNEnv: "CHECKOUT_CACHE_DSN",
		}},
	}}}
	cfg.Normalize()
	server, err := New(&fakeBackend{}, Options{Apps: cfg.Apps, Diagnostics: cfg.Diagnostics})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/diagnostics/app/dependency?app=checkout&index=0", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	var payload struct {
		Name string `json:"name"`
		Type string `json:"type"`
		DSN  string `json:"dsn"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Name != "cache" || payload.Type != "redis" || payload.DSN != "redis://cache:6379" {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestAppPortalEndpoints(t *testing.T) {
	t.Setenv("CHECKOUT_ADMIN_PASSWORD", "s3cret")
	backend := &fakeBackend{result: &app.SearchResult{Hits: []app.HitView{{
		Pod: kube.Pod{
			Context: "prod-eu", Namespace: "payments", Name: "checkout-1",
			Phase: "Running", Ready: true, Restarts: 2, StartTime: time.Now().Add(-2 * time.Hour),
			Labels: map[string]string{"app": "checkout"},
		},
	}}}}
	cfg := config.Config{Apps: []config.AppConfig{{
		Name: "checkout",
		Env:  "prod",
		Links: []config.AppLinkConfig{{
			Name: "Admin",
			Kind: "ui",
			URL:  "https://checkout.example.com",
			Credentials: []config.AppCredentialConfig{{
				Name:  "admin",
				Kind:  "password",
				Value: "env:CHECKOUT_ADMIN_PASSWORD",
			}},
		}},
		Kubernetes: []config.AppKubeTargetConfig{{Context: "prod-eu", Namespace: "payments"}},
		Commands: []config.AppCommandConfig{{
			Name:    "Greet",
			Command: "printf hello; exit 3",
			Confirm: true,
			Timeout: config.Duration(30 * time.Second),
		}},
	}}}
	cfg.Links = config.Links{
		Grafana: config.Grafana{
			URL:           "https://grafana.example.com",
			AppLogsURL:    "{grafana}/logs?namespace={namespace}&app={app}",
			AppMetricsURL: "{grafana}/metrics?namespace={namespace}&app={app}",
		},
		Loki: config.Loki{
			URL:           "https://loki.example.com",
			AppExploreURL: "{grafana}/explore?namespace={namespace}&app={app}",
			AppQuery:      `{namespace="{namespace}", app=~"{app}"}`,
		},
		Mimir: config.Mimir{
			URL:           "https://mimir.example.com",
			AppExploreURL: "{grafana}/explore?namespace={namespace}&app={app}",
			AppQuery:      `sum(rate(container_cpu_usage_seconds_total{namespace="{namespace}", app=~"{app}"}[5m]))`,
		},
	}
	cfg.Normalize()
	server, err := New(backend, Options{Apps: cfg.Apps, Diagnostics: cfg.Diagnostics, Config: &cfg})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	page := httptest.NewRecorder()
	server.Handler().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/app?name=checkout", nil))
	if page.Code != http.StatusOK {
		t.Fatalf("page status = %d, body=%s", page.Code, page.Body.String())
	}
	for _, needle := range []string{`data-app="checkout"`, "app.js", "app-portal"} {
		if !strings.Contains(page.Body.String(), needle) {
			t.Fatalf("app page missing %q", needle)
		}
	}

	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/app?name=checkout", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("api status = %d, body=%s", response.Code, response.Body.String())
	}
	var payload appPortal
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.App.Name != "checkout" || len(payload.App.Links) != 1 || len(payload.App.Links[0].Credentials) != 1 {
		t.Fatalf("app payload = %+v", payload.App)
	}
	if len(payload.App.Commands) != 1 || payload.App.Commands[0].Name != "Greet" || !payload.App.Commands[0].Confirm {
		t.Fatalf("commands = %+v", payload.App.Commands)
	}
	if payload.App.Links[0].Credentials[0].Name != "admin" || payload.App.Links[0].Credentials[0].Kind != "password" {
		t.Fatalf("credential metadata = %+v", payload.App.Links[0].Credentials[0])
	}
	if len(payload.Pods) != 1 || payload.Pods[0].Name != "checkout-1" || !payload.Pods[0].Ready {
		t.Fatalf("pods = %+v", payload.Pods)
	}
	if payload.Stats.Pods != 1 || payload.Stats.Ready != 1 || payload.Stats.Contexts != 1 || payload.Stats.Namespaces != 1 {
		t.Fatalf("stats = %+v", payload.Stats)
	}
	if len(payload.App.LogTargets) != 1 {
		t.Fatalf("log targets = %+v", payload.App.LogTargets)
	}
	loki := payload.App.LogTargets[0]
	if loki.Kind != "loki" || loki.Namespace != "payments" || loki.URL != "https://grafana.example.com/explore?namespace=payments&app=checkout" || loki.GrafanaURL != "https://grafana.example.com/logs?namespace=payments&app=checkout" || loki.Query != `{namespace="payments", app=~"checkout"}` {
		t.Fatalf("loki log target = %+v", loki)
	}
	if len(payload.App.MetricTargets) != 1 {
		t.Fatalf("metric targets = %+v", payload.App.MetricTargets)
	}
	mimir := payload.App.MetricTargets[0]
	if mimir.Kind != "mimir" || mimir.GrafanaURL != "https://grafana.example.com/metrics?namespace=payments&app=checkout" || mimir.Query != `sum(rate(container_cpu_usage_seconds_total{namespace="payments", app=~"checkout"}[5m]))` {
		t.Fatalf("mimir metric target = %+v", mimir)
	}

	credential := httptest.NewRecorder()
	server.Handler().ServeHTTP(credential, httptest.NewRequest(http.MethodGet, "/api/app/credential?app=checkout&link=0&credential=0", nil))
	if credential.Code != http.StatusOK {
		t.Fatalf("credential status = %d, body=%s", credential.Code, credential.Body.String())
	}
	if value := credential.Header().Get("Cache-Control"); value != "no-store" {
		t.Fatalf("cache-control = %q", value)
	}
	var secret struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(credential.Body).Decode(&secret); err != nil {
		t.Fatal(err)
	}
	if secret.Value != "s3cret" {
		t.Fatalf("credential value = %q", secret.Value)
	}

	missing := httptest.NewRecorder()
	server.Handler().ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/api/app?name=missing", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d", missing.Code)
	}

	command := httptest.NewRecorder()
	commandRequest := httptest.NewRequest(http.MethodPost, "/api/app/command", strings.NewReader(`{"app":"checkout","index":0}`))
	commandRequest.Header.Set("Content-Type", "application/json")
	server.Handler().ServeHTTP(command, commandRequest)
	if command.Code != http.StatusOK {
		t.Fatalf("command status = %d, body=%s", command.Code, command.Body.String())
	}
	bodyText := command.Body.String()
	for _, needle := range []string{`"type":"start"`, `"data":"hello"`, `"type":"exit"`, `"code":3`} {
		if !strings.Contains(bodyText, needle) {
			t.Fatalf("command output missing %q: %s", needle, bodyText)
		}
	}
}

func TestAppCommandEndpointValidation(t *testing.T) {
	apps := []config.AppConfig{{
		Name: "checkout",
		Commands: []config.AppCommandConfig{{
			Name:    "Greet",
			Command: "printf hello",
		}},
	}}
	server, err := New(&fakeBackend{}, Options{Apps: apps})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	if response := httptest.NewRecorder(); true {
		server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/app/command", nil))
		if response.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET status = %d", response.Code)
		}
	}

	crossOrigin := httptest.NewRequest(http.MethodPost, "/api/app/command", strings.NewReader(`{"app":"checkout","index":0}`))
	crossOrigin.Header.Set("Content-Type", "application/json")
	crossOrigin.Header.Set("Origin", "https://evil.example")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, crossOrigin)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status = %d, body=%s", response.Code, response.Body.String())
	}

	for _, body := range []string{`{"app":"missing","index":0}`, `{"app":"checkout","index":9}`, `{"app":"checkout","index":0,"extra":true}`} {
		request := httptest.NewRequest(http.MethodPost, "/api/app/command", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, request)
		if response.Code != http.StatusNotFound && response.Code != http.StatusBadRequest {
			t.Fatalf("invalid request %s status = %d, body=%s", body, response.Code, response.Body.String())
		}
	}
}

func TestAppCommandTimeout(t *testing.T) {
	apps := []config.AppConfig{{
		Name: "checkout",
		Commands: []config.AppCommandConfig{{
			Name:    "Slow",
			Command: "sleep 2",
			Timeout: config.Duration(50 * time.Millisecond),
		}},
	}}
	server, err := New(&fakeBackend{}, Options{Apps: apps})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/app/command", strings.NewReader(`{"app":"checkout","index":0}`))
	request.Header.Set("Content-Type", "application/json")
	started := time.Now()
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("timed out command took %s", elapsed)
	}
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	if !strings.Contains(body, `"type":"exit"`) || !strings.Contains(body, `"code":-1`) || !strings.Contains(body, "timed out after 50ms") {
		t.Fatalf("timeout output = %s", body)
	}
}

func TestConfigConnectionEndpoint(t *testing.T) {
	server, err := New(&fakeBackend{}, Options{Config: &config.Config{}})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer health.Close()

	root := t.TempDir()
	cases := []struct {
		name    string
		section string
		item    map[string]any
		ok      bool
		want    string
	}{
		{"directory", "git_roots", map[string]any{"name": root}, true, "readable"},
		{"not a repo", "git_repos", map[string]any{"name": root}, false, "Not a Git repository"},
		{"shortcut", "shortcuts", map[string]any{"name": "health", "url": health.URL}, true, "Reachable"},
		{"app", "apps", map[string]any{"name": "health", "health_url": health.URL}, true, "Reachable"},
		{"missing app target", "apps", map[string]any{"name": "missing"}, false, "health_url"},
		{"unsupported", "plugins", map[string]any{"name": "x"}, false, "not available"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := postConfigTest(t, server, tc.section, tc.item)
			if result.OK != tc.ok {
				t.Fatalf("ok = %v, want %v (result %+v)", result.OK, tc.ok, result)
			}
			if !strings.Contains(result.Message, tc.want) {
				t.Fatalf("message = %q, want %q", result.Message, tc.want)
			}
			if result.Section != tc.section {
				t.Fatalf("section = %q, want %q", result.Section, tc.section)
			}
		})
	}

	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/config/test", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d", recorder.Code)
	}
}

func postConfigTest(t *testing.T, server *Server, section string, item map[string]any) configTestResult {
	t.Helper()
	payload, err := json.Marshal(configTestRequest{Section: section, Item: item})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/config/test", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	var result configTestResult
	if err := json.NewDecoder(recorder.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestAppComponentLogsAndTargets(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "worker-1.log")
	newPath := filepath.Join(dir, "worker-2.log")
	if err := os.WriteFile(oldPath, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := os.Chtimes(oldPath, now.Add(-time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newPath, now, now); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Apps: []config.AppConfig{{
		Name: "checkout",
		Components: []config.AppComponentConfig{{
			Name:       "worker",
			LogPath:    filepath.Join(dir, "worker-*.log"),
			Servers:    []string{"prod-worker-01"},
			Kubernetes: []config.AppKubeTargetConfig{{Context: "prod-eu", Namespace: "payments"}},
		}},
	}}}
	cfg.Normalize()
	backend := &fakeBackend{result: &app.SearchResult{Hits: []app.HitView{{
		Pod: kube.Pod{
			Context: "prod-eu", Namespace: "payments", Name: "worker-1",
			Phase: "Running", Ready: true,
			Labels: map[string]string{"app": "worker"},
		},
	}}}}
	server, err := New(backend, Options{Apps: cfg.Apps, Diagnostics: cfg.Diagnostics})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/app?name=checkout", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("api status = %d, body=%s", response.Code, response.Body.String())
	}
	var payload appPortal
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.App.Components) != 1 || payload.App.Components[0].Name != "worker" {
		t.Fatalf("components = %+v", payload.App.Components)
	}
	if got := payload.App.Components[0].LogPaths; len(got) != 1 || got[0] != filepath.Join(dir, "worker-*.log") {
		t.Fatalf("component logs = %+v", got)
	}
	if len(payload.App.Components[0].ServerNames) != 1 || payload.App.Components[0].ServerNames[0] != "prod-worker-01" {
		t.Fatalf("component servers = %+v", payload.App.Components[0].ServerNames)
	}
	if len(payload.Pods) != 1 || payload.Pods[0].Component != "worker" {
		t.Fatalf("pods = %+v", payload.Pods)
	}

	logs := httptest.NewRecorder()
	server.Handler().ServeHTTP(logs, httptest.NewRequest(http.MethodGet, "/api/diagnostics/app/logs?app=checkout&component=0&path=0", nil))
	if logs.Code != http.StatusOK {
		t.Fatalf("logs status = %d, body=%s", logs.Code, logs.Body.String())
	}
	if logs.Body.String() != "new\n" {
		t.Fatalf("logs body = %q", logs.Body.String())
	}
	if got := logs.Header().Get("X-Hop-Log-Path"); got != newPath {
		t.Fatalf("log path = %q, want %q", got, newPath)
	}
	if got := logs.Header().Get("X-Hop-Log-Component"); got != "worker" {
		t.Fatalf("log component = %q", got)
	}
}
