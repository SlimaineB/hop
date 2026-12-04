package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
