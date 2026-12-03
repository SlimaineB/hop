package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func TestConnectionsPageListsReusableTargets(t *testing.T) {
	cfg := config.Default()
	cfg.Connections = []config.ConnectionConfig{
		{Name: "prod-bastion", Host: "10.10.0.5", User: "ops", IdentityFile: "~/.ssh/id_ed25519"},
		{Name: "prod-api", SSH: "prod-api-01", ProxyJump: "bastion-01", PasswordEnv: "PROD_SSH_PASSWORD"},
	}
	cfg.Servers = []config.ServerConfig{{Name: "prod-api-01", Connection: "prod-api"}}
	cfg.Normalize()
	server, err := New(nil, Options{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/connections", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, needle := range []string{
		"Connections",
		"prod-bastion",
		"ops@10.10.0.5",
		"prod-api",
		"ssh prod-api-01",
		"password env PROD_SSH_PASSWORD",
		"1 server",
		`data-nav="/connections"`,
	} {
		if !strings.Contains(body, needle) {
			t.Fatalf("connections page missing %q", needle)
		}
	}
}
