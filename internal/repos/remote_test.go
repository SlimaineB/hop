package repos

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func TestSearchRemote(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "secret" {
			t.Fatalf("unexpected token: %q", r.Header.Get("PRIVATE-TOKEN"))
		}
		if r.URL.Query().Get("search") != "hop" {
			t.Fatalf("unexpected search: %s", r.URL.Query().Get("search"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"name":"hop","path":"hop","path_with_namespace":"lab/hop","web_url":"` + server.URL + `/lab/hop","http_url_to_repo":"` + server.URL + `/lab/hop.git","ssh_url_to_repo":"git@example.com:lab/hop.git","default_branch":"main","visibility":"private","last_activity_at":"2026-11-25T10:00:00Z"}]`))
	}))
	defer server.Close()

	cfg := &config.Config{Providers: map[string]config.ProviderConfig{
		"gitlab": {Type: "gitlab", BaseURL: server.URL, Token: "secret"},
	}}
	service := New(cfg)
	if !service.RemoteEnabled() {
		t.Fatal("remote search should be enabled")
	}
	projects, err := service.SearchRemote(context.Background(), "hop", 10)
	if err != nil {
		t.Fatalf("search remote: %v", err)
	}
	if len(projects) != 1 {
		t.Fatalf("projects = %+v", projects)
	}
	if projects[0].PathWithNamespace != "lab/hop" || projects[0].Provider != "gitlab" {
		t.Fatalf("project = %+v", projects[0])
	}
	if projects[0].LocalPath != "" {
		t.Fatalf("local path = %q, want empty", projects[0].LocalPath)
	}
}

func TestSearchRemoteDisabled(t *testing.T) {
	service := New(&config.Config{})
	if service.RemoteEnabled() {
		t.Fatal("remote search should be disabled without a GitLab provider")
	}
	projects, err := service.SearchRemote(context.Background(), "hop", 10)
	if err != nil || projects != nil {
		t.Fatalf("projects=%+v err=%v", projects, err)
	}
}
