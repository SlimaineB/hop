package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SlimaineB/hop/internal/config"
)

func TestAliasesPageAndAPI(t *testing.T) {
	server, err := New(&fakeBackend{}, Options{Aliases: []config.AliasConfig{
		{Name: "grafana", Icon: "📊", URL: "https://grafana.example.com", Keywords: []string{"metrics"}},
		{Name: "restart-api", Icon: "https://example.com/icon.svg", Command: "printf hello", Description: "Restart checkout", Timeout: config.Duration(20 * time.Second)},
		{Name: "broken", URL: "javascript:alert(1)"},
	}})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	page := httptest.NewRecorder()
	server.Handler().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/aliases", nil))
	if page.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", page.Code, page.Body.String())
	}
	body := page.Body.String()
	for _, needle := range []string{"Command and link", "grafana", "📊", "restart-api", "https://example.com/icon.svg", "https://grafana.example.com", "printf hello", "aliases.css", "aliases.js", `data-page-config="aliases"`} {
		if !strings.Contains(body, needle) {
			t.Fatalf("body missing %q", needle)
		}
	}
	if strings.Contains(body, "javascript:alert(1)") {
		t.Fatal("unsafe alias URL rendered")
	}

	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/aliases", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("api status = %d, body=%s", response.Code, response.Body.String())
	}
	var payload struct {
		Aliases []aliasView `json:"aliases"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Aliases) != 2 || payload.Aliases[0].Name != "grafana" || payload.Aliases[0].Icon != "📊" || payload.Aliases[1].Icon != "https://example.com/icon.svg" || payload.Aliases[1].Timeout != "20s" {
		t.Fatalf("aliases = %+v", payload.Aliases)
	}
}

func TestAliasCommandEndpoint(t *testing.T) {
	server, err := New(&fakeBackend{}, Options{Aliases: []config.AliasConfig{
		{Name: "greet", Command: "printf hello; exit 3", Timeout: config.Duration(time.Second)},
		{Name: "docs", URL: "https://example.com"},
	}})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/alias/command", strings.NewReader(`{"name":"greet"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, needle := range []string{`"type":"start"`, `"data":"hello"`, `"type":"exit"`, `"code":3`} {
		if !strings.Contains(body, needle) {
			t.Fatalf("body missing %q: %s", needle, body)
		}
	}

	none := httptest.NewRecorder()
	server.Handler().ServeHTTP(none, httptest.NewRequest(http.MethodGet, "/api/alias/command", nil))
	if none.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d", none.Code)
	}
	crossOrigin := httptest.NewRequest(http.MethodPost, "/api/alias/command", strings.NewReader(`{"name":"greet"}`))
	crossOrigin.Header.Set("Content-Type", "application/json")
	crossOrigin.Header.Set("Origin", "https://evil.example")
	forbidden := httptest.NewRecorder()
	server.Handler().ServeHTTP(forbidden, crossOrigin)
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status = %d, body=%s", forbidden.Code, forbidden.Body.String())
	}
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"name":"missing"}`, http.StatusNotFound},
		{`{"name":"docs"}`, http.StatusBadRequest},
		{`{"name":"greet","extra":true}`, http.StatusBadRequest},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/alias/command", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		server.Handler().ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("body %s status = %d, body=%s", tc.body, rec.Code, rec.Body.String())
		}
	}
}

func TestAliasAPIReloadsConfigAfterSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("aliases:\n  - name: greet\n    command: printf old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := New(&fakeBackend{}, Options{
		ConfigPath: path,
		Aliases:    []config.AliasConfig{{Name: "stale", Command: "printf stale"}},
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	getAliases := func() []aliasView {
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/aliases", nil))
		if response.Code != http.StatusOK {
			t.Fatalf("aliases status = %d, body=%s", response.Code, response.Body.String())
		}
		var payload struct {
			Aliases []aliasView `json:"aliases"`
		}
		if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		return payload.Aliases
	}

	aliases := getAliases()
	if len(aliases) != 1 || aliases[0].Name != "greet" || aliases[0].Command != "printf old" {
		t.Fatalf("initial aliases = %+v", aliases)
	}

	body := `{"section":"aliases","item":{"name":"greet","command":"printf new","url":"","server":"","confirm":false,"timeout":""}}`
	request := httptest.NewRequest(http.MethodPost, "/api/config/visual", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("save status = %d, body=%s", response.Code, response.Body.String())
	}

	aliases = getAliases()
	if len(aliases) != 1 || aliases[0].Name != "greet" || aliases[0].Command != "printf new" {
		t.Fatalf("aliases after save = %+v", aliases)
	}

	command := httptest.NewRecorder()
	commandRequest := httptest.NewRequest(http.MethodPost, "/api/alias/command", strings.NewReader(`{"name":"greet"}`))
	commandRequest.Header.Set("Content-Type", "application/json")
	server.Handler().ServeHTTP(command, commandRequest)
	if command.Code != http.StatusOK {
		t.Fatalf("command status = %d, body=%s", command.Code, command.Body.String())
	}
	if !strings.Contains(command.Body.String(), `"data":"new"`) {
		t.Fatalf("command did not use reloaded alias: %s", command.Body.String())
	}
}
