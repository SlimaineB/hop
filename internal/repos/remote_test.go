package repos

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SlimaineB/hop/internal/cache"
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

func TestSearchRemoteMarksCachedClone(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":1,"name":"hop","path":"hop","path_with_namespace":"lab/hop","web_url":"` + server.URL + `/lab/hop","default_branch":"main","last_activity_at":"2026-11-25T10:00:00Z"}]`))
	}))
	defer server.Close()

	cfg := &config.Config{Providers: map[string]config.ProviderConfig{
		"gitlab": {Type: "gitlab", BaseURL: server.URL, Token: "secret"},
	}}
	service := New(cfg)
	store, err := cache.NewAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service.paths = newPathCacheAt(store)
	clone := t.TempDir()
	service.paths.Remember(server.URL+"/lab/hop", clone)

	projects, err := service.SearchRemote(context.Background(), "hop", 10)
	if err != nil {
		t.Fatalf("search remote: %v", err)
	}
	if len(projects) != 1 || projects[0].LocalPath != clone {
		t.Fatalf("projects = %+v, want local path %s", projects, clone)
	}
}

func TestSearchRemoteGitHub(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gh-token" {
			t.Fatalf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v3/search/repositories":
			if r.URL.Query().Get("q") != "hop" {
				t.Fatalf("unexpected query: %s", r.URL.Query().Get("q"))
			}
			_, _ = w.Write([]byte(`{"items":[{"id":7,"name":"hop","full_name":"acme/hop","description":"cockpit","html_url":"` + server.URL + `/acme/hop","clone_url":"` + server.URL + `/acme/hop.git","ssh_url":"git@github.com:acme/hop.git","default_branch":"main","visibility":"private","updated_at":"2026-11-25T10:00:00Z"}]}`))
		case "/api/v3/user/orgs":
			_, _ = w.Write([]byte(`[{"id":3,"login":"acme","name":"Acme","description":"tools","html_url":"` + server.URL + `/acme"}]`))
		case "/api/v3/orgs/acme/repos":
			_, _ = w.Write([]byte(`[{"id":8,"name":"api","full_name":"acme/api","html_url":"` + server.URL + `/acme/api","clone_url":"` + server.URL + `/acme/api.git","default_branch":"main","private":false,"updated_at":"2026-11-24T10:00:00Z"}]`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	cfg := &config.Config{Providers: map[string]config.ProviderConfig{
		"github": {Type: "github", BaseURL: server.URL + "/api/v3", Token: "gh-token"},
	}}
	service := New(cfg)
	projects, err := service.SearchRemote(context.Background(), "hop", 10)
	if err != nil {
		t.Fatalf("search remote: %v", err)
	}
	if len(projects) != 1 || projects[0].Provider != "github" || projects[0].PathWithNamespace != "acme/hop" {
		t.Fatalf("projects = %+v", projects)
	}
	if projects[0].Visibility != "private" {
		t.Fatalf("visibility = %q", projects[0].Visibility)
	}

	groups, err := service.SearchRemoteGroups(context.Background(), "", 10)
	if err != nil {
		t.Fatalf("search groups: %v", err)
	}
	if len(groups) != 1 || groups[0].Path != "acme" || groups[0].Provider != "github" {
		t.Fatalf("groups = %+v", groups)
	}

	groupProjects, err := service.SearchRemoteGroupProjects(context.Background(), "acme", "", 10)
	if err != nil {
		t.Fatalf("group projects: %v", err)
	}
	if len(groupProjects) != 1 || groupProjects[0].PathWithNamespace != "acme/api" {
		t.Fatalf("group projects = %+v", groupProjects)
	}
}

func TestSearchRemoteBitbucket(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			t.Fatal("missing authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/2.0/repositories":
			_, _ = w.Write([]byte(`{"values":[{"uuid":"{1}","name":"hop","full_name":"acme/hop","description":"cockpit","is_private":true,"updated_on":"2026-11-25T10:00:00Z","mainbranch":{"name":"main"},"links":{"html":{"href":"` + server.URL + `/acme/hop"},"clone":[{"name":"https","href":"` + server.URL + `/acme/hop.git"},{"name":"ssh","href":"git@bitbucket.org:acme/hop.git"}]}}]}`))
		case "/2.0/workspaces":
			_, _ = w.Write([]byte(`{"values":[{"uuid":"{2}","name":"Acme","slug":"acme","is_private":true,"links":{"html":{"href":"` + server.URL + `/acme"}}}]}`))
		case "/2.0/repositories/acme":
			_, _ = w.Write([]byte(`{"values":[{"uuid":"{3}","name":"api","full_name":"acme/api","is_private":false,"updated_on":"2026-11-24T10:00:00Z","mainbranch":{"name":"main"},"links":{"html":{"href":"` + server.URL + `/acme/api"},"clone":[{"name":"https","href":"` + server.URL + `/acme/api.git"}]}}]}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	cfg := &config.Config{Providers: map[string]config.ProviderConfig{
		"bitbucket": {Type: "bitbucket", BaseURL: server.URL + "/2.0", Username: "me", Token: "bb-token"},
	}}
	service := New(cfg)
	projects, err := service.SearchRemote(context.Background(), "hop", 10)
	if err != nil {
		t.Fatalf("search remote: %v", err)
	}
	if len(projects) != 1 || projects[0].Provider != "bitbucket" || projects[0].PathWithNamespace != "acme/hop" {
		t.Fatalf("projects = %+v", projects)
	}
	if projects[0].HTTPURLToRepo != server.URL+"/acme/hop.git" || projects[0].SSHURLToRepo != "git@bitbucket.org:acme/hop.git" {
		t.Fatalf("clone links = %+v", projects[0])
	}

	groups, err := service.SearchRemoteGroups(context.Background(), "", 10)
	if err != nil {
		t.Fatalf("search groups: %v", err)
	}
	if len(groups) != 1 || groups[0].Path != "acme" || groups[0].Provider != "bitbucket" {
		t.Fatalf("groups = %+v", groups)
	}

	groupProjects, err := service.SearchRemoteGroupProjects(context.Background(), "acme", "", 10)
	if err != nil {
		t.Fatalf("group projects: %v", err)
	}
	if len(groupProjects) != 1 || groupProjects[0].PathWithNamespace != "acme/api" {
		t.Fatalf("group projects = %+v", groupProjects)
	}
}
