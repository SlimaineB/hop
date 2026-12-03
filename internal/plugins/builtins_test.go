package plugins

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/deps"
	"github.com/SlimaineB/hop/internal/plugin"
	"github.com/SlimaineB/hop/internal/repos"
)

type podsOnly struct{}

func (podsOnly) Search(context.Context, app.SearchRequest) (*app.SearchResult, error) {
	return &app.SearchResult{}, nil
}
func (podsOnly) SearchLocal(app.SearchRequest) (*app.SearchResult, error) {
	return &app.SearchResult{}, nil
}
func (podsOnly) Stats() app.Stats        { return app.Stats{} }
func (podsOnly) Snapshot() *app.Snapshot { return nil }

func TestBuildSkipsDisabledSources(t *testing.T) {
	cfg := &config.Config{}
	cfg.Sources.Disabled = []string{"pod", "link", "custom"}
	registry := Build(cfg, Deps{
		Pods:      podsOnly{},
		Shortcuts: []config.ShortcutConfig{{Name: "grafana", URL: "https://example.com"}},
	})
	if sources := registry.Sources(); len(sources) != 0 {
		t.Fatalf("sources = %+v", sources)
	}

	registry = Build(&config.Config{}, Deps{Pods: podsOnly{}})
	if sources := registry.Sources(); len(sources) != 1 || sources[0].ID() != "pods" {
		t.Fatalf("sources = %+v", sources)
	}
}

func TestRepoSourceSearchesRemoteProjects(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "secret" {
			t.Fatalf("unexpected token: %q", r.Header.Get("PRIVATE-TOKEN"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v4/projects":
			if r.URL.Query().Get("search") != "hop" {
				t.Fatalf("unexpected search: %s", r.URL.Query().Get("search"))
			}
			_, _ = w.Write([]byte(`[{"id":1,"name":"hop","path":"hop","path_with_namespace":"lab/hop","web_url":"` + server.URL + `/lab/hop","default_branch":"main","last_activity_at":"2026-11-25T10:00:00Z"}]`))
		case "/api/v4/groups":
			_, _ = w.Write([]byte(`[{"id":2,"name":"Tools","path":"tools","full_path":"lab/tools","web_url":"` + server.URL + `/lab/tools"}]`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	cfg := &config.Config{Providers: map[string]config.ProviderConfig{
		"gitlab": {Type: "gitlab", BaseURL: server.URL, Token: "secret"},
	}}
	service := repos.New(cfg)
	registry := Build(cfg, Deps{Repos: service})
	result := registry.Search(context.Background(), plugin.Query{Raw: "hop", Limit: 10})
	if len(result.Sections) != 1 || result.Sections[0].ID != "repos" {
		t.Fatalf("sections = %+v", result.Sections)
	}
	items := result.Sections[0].Items
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Badge != "gitlab" || items[0].Title != "hop" {
		t.Fatalf("project item = %+v", items[0])
	}
	if items[1].Meta["group"] != "true" || items[1].Subtitle != "lab/tools" {
		t.Fatalf("group item = %+v", items[1])
	}
}

func TestCatalogMatchesBuiltinIDs(t *testing.T) {
	want := map[string]bool{
		"pods": true, "servers": true, "containers": true, "files": true,
		"s3": true, "repos": true, "packages": true, "deps": true, "tickets": true,
		"shortcuts": true,
	}
	for _, info := range Catalog() {
		if !want[info.ID] {
			t.Fatalf("unexpected catalog entry %+v", info)
		}
		delete(want, info.ID)
	}
	if len(want) != 0 {
		t.Fatalf("missing catalog entries: %v", want)
	}
}
func TestDependencySource(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "requirements.txt"), []byte("flask==3.0.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Git: config.Git{Roots: []string{root}}}
	registry := Build(cfg, Deps{Dependencies: deps.New(cfg)})
	result := registry.Search(context.Background(), plugin.Query{Raw: "flask", Limit: 10})
	if len(result.Sections) != 1 || result.Sections[0].ID != "deps" {
		t.Fatalf("sections = %+v", result.Sections)
	}
	items := result.Sections[0].Items
	if len(items) != 1 || items[0].Title != "flask" || items[0].Copy != "flask==3.0.3" {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Badge != "PyPI" || items[0].Meta["version"] != "3.0.3" {
		t.Fatalf("item = %+v", items[0])
	}
}
