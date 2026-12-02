package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func TestVisualConfigAPI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	initial := `servers:
  - name: web01
    host: 10.0.0.10
    port: 22
    metrics_url: http://10.0.0.10:9100/metrics
    check_ports: [22, 80]
`
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := New(&fakeBackend{}, Options{ConfigPath: path})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	getVisual := func() visualView {
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/config/visual", nil))
		if response.Code != http.StatusOK {
			t.Fatalf("GET status = %d, body=%s", response.Code, response.Body.String())
		}
		var view visualView
		if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
			t.Fatal(err)
		}
		return view
	}

	view := getVisual()
	var servers *visualSectionView
	for i := range view.Sections {
		if view.Sections[i].ID == "servers" {
			servers = &view.Sections[i]
		}
	}
	if servers == nil || len(servers.Items) != 1 || servers.Items[0]["name"] != "web01" {
		t.Fatalf("servers section = %+v", servers)
	}

	// Edit only the env: advanced fields (metrics_url, check_ports) must survive.
	body := `{"section":"servers","item":{"name":"web01","host":"10.0.0.10","port":22,"env":"prod"}}`
	request := httptest.NewRequest(http.MethodPost, "/api/config/visual", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("POST status = %d, body=%s", response.Code, response.Body.String())
	}

	cfg, _, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Servers) != 1 {
		t.Fatalf("servers = %+v", cfg.Servers)
	}
	entry := cfg.Servers[0]
	if entry.Env != "prod" || entry.Port != 22 {
		t.Fatalf("entry = %+v", entry)
	}
	if entry.MetricsURL == "" || len(entry.CheckPorts) != 2 {
		t.Fatalf("advanced fields dropped: %+v", entry)
	}

	// Add an app with a list field.
	body = `{"section":"apps","item":{"name":"api","port":8080,"icon":"🛒","tags":["backend","critical"]}}`
	request = httptest.NewRequest(http.MethodPost, "/api/config/visual", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("POST app status = %d, body=%s", response.Code, response.Body.String())
	}
	cfg, _, err = config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Apps) != 1 || cfg.Apps[0].Port != 8080 || len(cfg.Apps[0].Tags) != 2 || cfg.Apps[0].Icon != "🛒" {
		t.Fatalf("apps = %+v", cfg.Apps)
	}

	// Nested app lists must round-trip through the visual editor.
	body = `{"section":"apps","item":{"name":"api","links":[{"name":"dashboard","kind":"link","url":"https://app.example.com","credentials":[{"name":"admin","kind":"password","value":"env:APP_PASSWORD","secret":true}]}],"kubernetes":[{"context":"prod-eu","namespace":"payments"}],"dependencies":[{"name":"cache","type":"redis","dsn_env":"CACHE_DSN"}],"probes":[{"id":"health","type":"http","url":"https://app.example.com/healthz"}]}}`
	request = httptest.NewRequest(http.MethodPost, "/api/config/visual", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response = httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("POST nested app status = %d, body=%s", response.Code, response.Body.String())
	}
	cfg, _, err = config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	app := cfg.Apps[0]
	if len(app.Links) != 1 || app.Links[0].Name != "dashboard" || len(app.Links[0].Credentials) != 1 || !app.Links[0].Credentials[0].Secret {
		t.Fatalf("links = %+v", app.Links)
	}
	if len(app.Kubernetes) != 1 || app.Kubernetes[0].Context != "prod-eu" || app.Kubernetes[0].Namespace != "payments" {
		t.Fatalf("kubernetes = %+v", app.Kubernetes)
	}
	if len(app.Dependencies) != 1 || app.Dependencies[0].Name != "cache" || app.Dependencies[0].DSNEnv != "CACHE_DSN" {
		t.Fatalf("dependencies = %+v", app.Dependencies)
	}
	if len(app.Probes) != 1 || app.Probes[0].ID != "health" {
		t.Fatalf("probes = %+v", app.Probes)
	}

	// Delete the server.
	request = httptest.NewRequest(http.MethodDelete, "/api/config/visual?section=servers&name=web01", nil)
	response = httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d, body=%s", response.Code, response.Body.String())
	}
	cfg, _, err = config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Servers) != 0 {
		t.Fatalf("servers after delete = %+v", cfg.Servers)
	}
}

func TestVisualConfigProvidersAndSources(t *testing.T) {
	dir := t.TempDir()
	gitRoot := filepath.Join(dir, "repos")
	if err := os.Mkdir(gitRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRoot2 := filepath.Join(dir, "more-repos")
	if err := os.Mkdir(gitRoot2, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	initial := fmt.Sprintf(`providers:
  jira:
    base_url: https://jira.example.com
    token_env: JIRA_TOKEN
    projects: [OPS]
git:
  roots: [%q]
container_registries:
  - name: ghcr
    host: ghcr.io
s3:
  sources:
    - name: lab
      region: us-east-1
files:
  sources:
    - name: local
      type: local
      root: %q
workspaces:
  - name: prod
    context: "*-prod-*"
    env: prod
`, gitRoot, dir)
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := New(&fakeBackend{}, Options{ConfigPath: path})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	getVisual := func() visualView {
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/config/visual", nil))
		if response.Code != http.StatusOK {
			t.Fatalf("GET status = %d, body=%s", response.Code, response.Body.String())
		}
		var view visualView
		if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
			t.Fatal(err)
		}
		return view
	}
	sectionByID := func(view visualView, id string) *visualSectionView {
		for i := range view.Sections {
			if view.Sections[i].ID == id {
				return &view.Sections[i]
			}
		}
		return nil
	}
	post := func(body string) {
		request := httptest.NewRequest(http.MethodPost, "/api/config/visual", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("POST %s status = %d, body=%s", body, response.Code, response.Body.String())
		}
	}
	deleteItem := func(section, name string) {
		request := httptest.NewRequest(http.MethodDelete, "/api/config/visual?section="+section+"&name="+name, nil)
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("DELETE %s/%s status = %d, body=%s", section, name, response.Code, response.Body.String())
		}
	}

	view := getVisual()
	checks := []struct {
		section string
		name    string
	}{
		{"providers", "jira"},
		{"git_roots", gitRoot},
		{"container_registries", "ghcr"},
		{"s3_sources", "lab"},
		{"file_sources", "local"},
		{"workspaces", "prod"},
	}
	for _, check := range checks {
		section := sectionByID(view, check.section)
		if section == nil || len(section.Items) != 1 || section.Items[0]["name"] != check.name {
			t.Fatalf("%s section = %+v", check.section, section)
		}
	}
	providers := sectionByID(view, "providers")
	if providers.Items[0]["base_url"] != "https://jira.example.com" {
		t.Fatalf("provider item = %+v", providers.Items[0])
	}
	if sectionByID(view, "git_roots").Immutable != true {
		t.Fatal("git roots should be immutable")
	}

	post(`{"section":"providers","item":{"name":"gitlab","type":"gitlab","base_url":"https://gitlab.example.com","token_env":"GITLAB_TOKEN","projects":["lab/hop"]}}`)
	post(`{"section":"git_roots","item":{"name":` + fmt.Sprintf("%q", gitRoot2) + `}}`)
	post(`{"section":"container_registries","item":{"name":"gitlab","host":"registry.gitlab.com","type":"gitlab"}}`)
	post(`{"section":"s3_sources","item":{"name":"backup","bucket":"backups","region":"us-east-1"}}`)
	post(`{"section":"file_sources","item":{"name":"logs","type":"local","root":"/tmp"}}`)
	post(`{"section":"workspaces","item":{"name":"staging","context":"*-staging-*","env":"staging"}}`)
	post(`{"section":"kubeconfigs","item":{"name":"/tmp/extra-kubeconfig"}}`)
	post(`{"section":"plugins","item":{"name":"jira-search","title":"Jira search","kind":"ticket","selectors":["jira"],"command":"jira-search","args":["--json"],"timeout":"10s"}}`)

	cfg, _, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Providers) != 2 || cfg.Providers["gitlab"].BaseURL != "https://gitlab.example.com" || len(cfg.Providers["gitlab"].Projects) != 1 {
		t.Fatalf("providers = %+v", cfg.Providers)
	}
	if len(cfg.Git.Roots) != 2 {
		t.Fatalf("git roots = %+v", cfg.Git.Roots)
	}
	if len(cfg.ContainerRegistries) != 2 || cfg.ContainerRegistries[1].Host != "registry.gitlab.com" {
		t.Fatalf("registries = %+v", cfg.ContainerRegistries)
	}
	if len(cfg.S3.Sources) != 2 || cfg.S3.Sources[1].Bucket != "backups" {
		t.Fatalf("s3 sources = %+v", cfg.S3.Sources)
	}
	if len(cfg.Files.Sources) != 2 || cfg.Files.Sources[1].Root != "/tmp" {
		t.Fatalf("file sources = %+v", cfg.Files.Sources)
	}
	if len(cfg.Workspaces) != 2 || cfg.Workspaces[1].Context != "*-staging-*" {
		t.Fatalf("workspaces = %+v", cfg.Workspaces)
	}
	if len(cfg.Kube.Kubeconfigs) != 1 || cfg.Kube.Kubeconfigs[0] != "/tmp/extra-kubeconfig" {
		t.Fatalf("kubeconfigs = %+v", cfg.Kube.Kubeconfigs)
	}
	if len(cfg.Plugins) != 1 || cfg.Plugins[0].ID != "jira-search" || cfg.Plugins[0].Command != "jira-search" || len(cfg.Plugins[0].Args) != 1 {
		t.Fatalf("plugins = %+v", cfg.Plugins)
	}

	deleteItem("providers", "jira")
	deleteItem("git_roots", gitRoot2)
	deleteItem("container_registries", "ghcr")
	deleteItem("s3_sources", "backup")
	deleteItem("file_sources", "logs")
	deleteItem("workspaces", "staging")
	deleteItem("kubeconfigs", "/tmp/extra-kubeconfig")
	deleteItem("plugins", "jira-search")

	cfg, _, err = config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Providers) != 1 || cfg.Providers["gitlab"].Type != "gitlab" {
		t.Fatalf("providers after delete = %+v", cfg.Providers)
	}
	if len(cfg.Git.Roots) != 1 || cfg.Git.Roots[0] != gitRoot {
		t.Fatalf("git roots after delete = %+v", cfg.Git.Roots)
	}
	if len(cfg.ContainerRegistries) != 1 || cfg.ContainerRegistries[0].Name != "gitlab" {
		t.Fatalf("registries after delete = %+v", cfg.ContainerRegistries)
	}
	if len(cfg.S3.Sources) != 1 || cfg.S3.Sources[0].Name != "lab" {
		t.Fatalf("s3 sources after delete = %+v", cfg.S3.Sources)
	}
	if len(cfg.Files.Sources) != 1 || cfg.Files.Sources[0].Name != "local" {
		t.Fatalf("file sources after delete = %+v", cfg.Files.Sources)
	}
	if len(cfg.Workspaces) != 1 || cfg.Workspaces[0].Name != "prod" {
		t.Fatalf("workspaces after delete = %+v", cfg.Workspaces)
	}
	if len(cfg.Kube.Kubeconfigs) != 0 {
		t.Fatalf("kubeconfigs after delete = %+v", cfg.Kube.Kubeconfigs)
	}
	if len(cfg.Plugins) != 0 {
		t.Fatalf("plugins after delete = %+v", cfg.Plugins)
	}
}
