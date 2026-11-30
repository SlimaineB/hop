package bitbucket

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
		if r.Header.Get("Authorization") == "" {
			t.Fatal("missing authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/2.0/repositories/acme/hop/issues" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"values":[{"id":12,"title":"checkout timeout","state":"open","updated_on":"2026-11-25T10:00:00Z","content":{"raw":"logs"},"links":{"html":{"href":"` + server.URL + `/acme/hop/issues/12"}}}]}`))
		case r.URL.Path == "/2.0/repositories/acme/hop/issues/12":
			_, _ = w.Write([]byte(`{"id":12,"title":"checkout timeout","state":"open","updated_on":"2026-11-25T10:00:00Z","links":{"html":{"href":"` + server.URL + `/acme/hop/issues/12"}}}`))
		case r.URL.Path == "/2.0/repositories/acme/hop/issues" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"id":13,"title":"new issue","state":"open","updated_on":"2026-11-26T10:00:00Z","links":{"html":{"href":"` + server.URL + `/acme/hop/issues/13"}}}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	provider, err := New("bitbucket", config.ProviderConfig{
		Type:     "bitbucket",
		BaseURL:  server.URL + "/2.0",
		Username: "me",
		Token:    "bb-token",
		Projects: []string{"acme/hop"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tickets, err := provider.Search(context.Background(), "checkout", 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(tickets) != 1 || tickets[0].Key != "acme/hop#12" || tickets[0].Provider != "bitbucket" {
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
	provider, err := New("bitbucket", config.ProviderConfig{
		Type:    "bitbucket",
		BaseURL: "https://bitbucket.org",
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
		"acme/hop#12": "acme/hop#12",
		"https://bitbucket.org/acme/hop/issues/12": "acme/hop#12",
		"#12": "acme/hop#12",
	} {
		got, ok := normalizer.NormalizeKey(input)
		if !ok || got != want {
			t.Fatalf("NormalizeKey(%q) = %q, %v; want %q", input, got, ok, want)
		}
	}
}
