package web

import (
	"encoding/json"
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
