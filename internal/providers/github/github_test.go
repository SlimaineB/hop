package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/providers"
)

func TestSearchGetAndCreate(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gh-token" {
			t.Fatalf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v3/search/issues":
			if r.URL.Query().Get("q") != "is:issue repo:acme/hop checkout" {
				t.Fatalf("unexpected query: %s", r.URL.Query().Get("q"))
			}
			_, _ = w.Write([]byte(`{"items":[{"number":12,"title":"checkout timeout","state":"open","html_url":"` + server.URL + `/acme/hop/issues/12","updated_at":"2026-11-25T10:00:00Z","repository_url":"` + server.URL + `/api/v3/repos/acme/hop"}]}`))
		case r.URL.Path == "/api/v3/repos/acme/hop/issues/12":
			_, _ = w.Write([]byte(`{"number":12,"title":"checkout timeout","state":"open","html_url":"` + server.URL + `/acme/hop/issues/12","updated_at":"2026-11-25T10:00:00Z"}`))
		case r.URL.Path == "/api/v3/repos/acme/hop/issues" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"number":13,"title":"new issue","state":"open","html_url":"` + server.URL + `/acme/hop/issues/13","updated_at":"2026-11-26T10:00:00Z"}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	provider, err := New("github", config.ProviderConfig{
		Type:     "github",
		BaseURL:  server.URL + "/api/v3",
		Token:    "gh-token",
		Projects: []string{"acme/hop"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tickets, err := provider.Search(context.Background(), "checkout", 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(tickets) != 1 || tickets[0].Key != "acme/hop#12" || tickets[0].Provider != "github" {
		t.Fatalf("tickets = %+v", tickets)
	}
	ticket, err := provider.Get(context.Background(), "acme/hop#12")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if ticket.Title != "checkout timeout" {
		t.Fatalf("ticket = %+v", ticket)
	}
	created, err := provider.Create(context.Background(), providers.TicketDraft{
		Title:  "new issue",
		Fields: map[string]string{"project": "acme/hop"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Key != "acme/hop#13" {
		t.Fatalf("created = %+v", created)
	}
}

func TestNormalizeKey(t *testing.T) {
	provider, err := New("github", config.ProviderConfig{
		Type:    "github",
		BaseURL: "https://github.com",
		Token:   "x",
		Defaults: map[string]string{
			"project": "acme/hop",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	normalizer, ok := provider.(providers.KeyNormalizer)
	if !ok {
		t.Fatal("provider should normalize keys")
	}
	for input, want := range map[string]string{
		"acme/hop#12":                           "acme/hop#12",
		"https://github.com/acme/hop/issues/12": "acme/hop#12",
		"#12":                                   "acme/hop#12",
	} {
		got, ok := normalizer.NormalizeKey(input)
		if !ok || got != want {
			t.Fatalf("NormalizeKey(%q) = %q, %v; want %q", input, got, ok, want)
		}
	}
}
