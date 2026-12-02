package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/providers"
)

func TestProviderSearchGetCreate(t *testing.T) {
	t.Setenv("TEST_JIRA_TOKEN", "secret")
	t.Setenv("TEST_JIRA_USER", "me@example.com")
	var created map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok || user != "me@example.com" || password != "secret" {
			t.Fatalf("unexpected auth: %v %q %q", ok, user, password)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/rest/api/2/search":
			if !strings.Contains(r.URL.Query().Get("jql"), `text ~ "checkout"`) {
				t.Fatalf("unexpected jql: %s", r.URL.Query().Get("jql"))
			}
			_, _ = w.Write([]byte(`{"total":1,"issues":[{"key":"OPS-1","fields":{"summary":"Checkout timeout","description":"Payments time out","status":{"name":"Open"},"updated":"2026-11-25T10:00:00.000+0000"}}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/rest/api/2/issue/OPS-1":
			_, _ = w.Write([]byte(`{"key":"OPS-1","fields":{"summary":"Checkout timeout","description":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Payments time out"}]}]},"status":{"name":"Open"},"updated":"2026-11-25T10:00:00.000+0000"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/rest/api/2/issue":
			if err := json.NewDecoder(r.Body).Decode(&created); err != nil {
				t.Fatalf("decode request: %v", err)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"key":"OPS-2","self":"http://jira/rest/api/2/issue/2"}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
	}))
	defer server.Close()

	provider, err := New("jira-prod", config.ProviderConfig{
		Type:        "jira",
		BaseURL:     server.URL,
		UsernameEnv: "TEST_JIRA_USER",
		TokenEnv:    "TEST_JIRA_TOKEN",
		Defaults:    map[string]string{"project": "OPS", "issue_type": "Task"},
	})
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	if !provider.IsKey("OPS-123") || provider.IsKey("checkout-timeout") {
		t.Fatalf("IsKey mismatch")
	}

	tickets, err := provider.Search(context.Background(), "checkout", 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(tickets) != 1 || tickets[0].Key != "OPS-1" || tickets[0].Status != "Open" {
		t.Fatalf("tickets = %+v", tickets)
	}
	if tickets[0].URL != server.URL+"/browse/OPS-1" {
		t.Fatalf("url = %s", tickets[0].URL)
	}
	if tickets[0].Description != "Payments time out" {
		t.Fatalf("description = %q", tickets[0].Description)
	}

	ticket, err := provider.Get(context.Background(), "OPS-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if ticket.Title != "Checkout timeout" || ticket.Description != "Payments time out" {
		t.Fatalf("ticket = %+v", ticket)
	}

	createdTicket, err := provider.Create(context.Background(), providers.TicketDraft{
		Title:  "Pod api crashloop",
		Body:   "details",
		Fields: map[string]string{"type": "Bug"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if createdTicket.Key != "OPS-2" {
		t.Fatalf("created = %+v", createdTicket)
	}
	fields := created["fields"].(map[string]any)
	if fields["summary"] != "Pod api crashloop" || fields["description"] != "details" {
		t.Fatalf("fields = %+v", fields)
	}
	if fields["project"].(map[string]any)["key"] != "OPS" {
		t.Fatalf("project = %+v", fields["project"])
	}
	if fields["issuetype"].(map[string]any)["name"] != "Bug" {
		t.Fatalf("issuetype = %+v", fields["issuetype"])
	}
}

func TestProviderRequiresTokenForAPI(t *testing.T) {
	t.Setenv("TEST_EMPTY_TOKEN", "")
	provider, err := New("jira", config.ProviderConfig{
		Type:     "jira",
		BaseURL:  "https://jira.example.com",
		TokenEnv: "TEST_EMPTY_TOKEN",
	})
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	if _, err := provider.Search(context.Background(), "test", 5); err == nil || !strings.Contains(err.Error(), "token is not set") {
		t.Fatalf("expected token error, got %v", err)
	}
	if provider.URL("OPS-1") != "https://jira.example.com/browse/OPS-1" {
		t.Fatalf("url = %s", provider.URL("OPS-1"))
	}
}

func TestProviderRejectsInvalidBaseURL(t *testing.T) {
	_, err := New("jira", config.ProviderConfig{Type: "jira", BaseURL: "not-a-url"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestProviderMinimalConfig(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Fatalf("unexpected authorization: %q", r.Header.Get("Authorization"))
		}
		if r.URL.Path != "/rest/api/2/search" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		jql := r.URL.Query().Get("jql")
		if !strings.Contains(jql, `project IN ("OPS","DEV")`) || !strings.Contains(jql, `text ~ "timeout"`) {
			t.Fatalf("unexpected jql: %s", jql)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"issues":[{"key":"OPS-1","fields":{"summary":"Timeout","status":{"name":"Open"},"updated":"2026-11-25T10:00:00.000+0000"}}]}`))
	}))
	defer server.Close()

	provider, err := New("jira", config.ProviderConfig{
		BaseURL:  server.URL,
		Token:    "secret",
		Projects: []string{"OPS", "DEV"},
	})
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	tickets, err := provider.Search(context.Background(), "timeout", 5)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(tickets) != 1 || tickets[0].Key != "OPS-1" {
		t.Fatalf("tickets = %+v", tickets)
	}
}

func TestProviderSingleProjectIsDefaultForCreate(t *testing.T) {
	var created map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/rest/api/2/issue" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		if err := json.NewDecoder(r.Body).Decode(&created); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"key":"OPS-2"}`))
	}))
	defer server.Close()

	provider, err := New("jira", config.ProviderConfig{
		BaseURL:  server.URL,
		Token:    "secret",
		Projects: []string{"OPS"},
	})
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	if _, err := provider.Create(context.Background(), providers.TicketDraft{Title: "Disk full"}); err != nil {
		t.Fatalf("create: %v", err)
	}
	fields := created["fields"].(map[string]any)
	if fields["project"].(map[string]any)["key"] != "OPS" {
		t.Fatalf("project = %+v", fields["project"])
	}
}

func TestProviderSearchPaginatesBeyondFifty(t *testing.T) {
	var starts []string
	var sizes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/rest/api/2/search" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		start := r.URL.Query().Get("startAt")
		starts = append(starts, start)
		sizes = append(sizes, r.URL.Query().Get("maxResults"))
		w.Header().Set("Content-Type", "application/json")
		switch start {
		case "0":
			issues := make([]string, 0, 100)
			for i := 1; i <= 100; i++ {
				issues = append(issues, fmt.Sprintf(`{"key":"OPS-%d","fields":{"summary":"Ticket %d","status":{"name":"Open"}}}`, i, i))
			}
			_, _ = w.Write([]byte(`{"total":120,"issues":[` + strings.Join(issues, ",") + `]}`))
		case "100":
			issues := make([]string, 0, 20)
			for i := 101; i <= 120; i++ {
				issues = append(issues, fmt.Sprintf(`{"key":"OPS-%d","fields":{"summary":"Ticket %d","status":{"name":"Open"}}}`, i, i))
			}
			_, _ = w.Write([]byte(`{"total":120,"issues":[` + strings.Join(issues, ",") + `]}`))
		default:
			t.Fatalf("unexpected startAt: %s", start)
		}
	}))
	defer server.Close()

	provider, err := New("jira", config.ProviderConfig{Type: "jira", BaseURL: server.URL, Token: "secret"})
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	tickets, err := provider.Search(context.Background(), "", 120)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(tickets) != 120 {
		t.Fatalf("tickets = %d", len(tickets))
	}
	if strings.Join(starts, ",") != "0,100" {
		t.Fatalf("starts = %v", starts)
	}
	if strings.Join(sizes, ",") != "100,20" {
		t.Fatalf("sizes = %v", sizes)
	}
}
