package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestReposEmptyViewAndAdd(t *testing.T) {
	var added string
	model := NewRepos(RepoOptions{
		Add: func(path string, root bool) error {
			added = path
			return nil
		},
		Reload: func() ([]RepoItem, error) { return nil, nil },
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	view := updated.View()
	for _, needle := range []string{"hop · git", "no git repos found", "add a git repo"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %q", needle, view)
		}
	}
	updated, _ = updated.Update(keyRunes("a"))
	form := updated.(ReposModel)
	if form.form == nil {
		t.Fatal("a did not open the add form")
	}
	form.form.inputs[0].SetValue("/tmp/repo")
	updated, _ = form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if added != "/tmp/repo" {
		t.Fatalf("added = %q", added)
	}
}

func TestPackagesEmptyViewAndAdd(t *testing.T) {
	var added string
	model := NewPackages(PackageOptions{
		Add: func(image string) error {
			added = image
			return nil
		},
		Reload: func() ([]PackageItem, error) { return nil, nil },
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	view := updated.View()
	for _, needle := range []string{"hop · packages", "no packages found", "add an image"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %q", needle, view)
		}
	}
	updated, _ = updated.Update(keyRunes("a"))
	form := updated.(PackagesModel)
	form.form.input.SetValue("ghcr.io/acme/app:latest")
	updated, _ = form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if added != "ghcr.io/acme/app:latest" {
		t.Fatalf("added = %q", added)
	}
}

func TestTicketsEmptyViewAndCreate(t *testing.T) {
	var created string
	model := NewTickets(TicketOptions{
		Providers: []string{"jira"},
		Create: func(provider, title, body, project, issueType string) (TicketItem, error) {
			created = provider + ":" + title
			return TicketItem{Provider: "jira", Key: "OPS-1", Title: title, URL: "https://example.test/OPS-1"}, nil
		},
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	view := updated.View()
	for _, needle := range []string{"hop · tickets", "no tickets loaded", "create a ticket"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %q", needle, view)
		}
	}
	updated, _ = updated.Update(keyRunes("n"))
	form := updated.(TicketsModel)
	if form.form == nil {
		t.Fatal("n did not open the create form")
	}
	form.form.inputs[ticketFieldTitle].SetValue("Fix checkout")
	updated, cmd := form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("create returned no command")
	}
	msg := cmd()
	updated, _ = updated.Update(msg)
	got := updated.(TicketsModel)
	if created != "jira:Fix checkout" {
		t.Fatalf("created = %q", created)
	}
	if got.form != nil {
		t.Fatal("form still open")
	}
	if !strings.Contains(got.status, "created OPS-1") {
		t.Fatalf("status = %q", got.status)
	}
}

func TestTicketsInitialSearchLoadsRecentAndShowsDetail(t *testing.T) {
	var searched string
	model := NewTickets(TicketOptions{
		Search: func(query string) ([]TicketItem, error) {
			searched = query
			return []TicketItem{{
				Provider:    "jira",
				Key:         "OPS-123",
				Title:       "Checkout timeout",
				Description: "Payments are timing out after the deploy.",
				Status:      "In Progress",
				URL:         "https://jira.example.test/browse/OPS-123",
				Updated:     "2026-12-02T10:00:00Z",
			}}, nil
		},
	})
	cmd := model.Init()
	if cmd == nil {
		t.Fatal("initial search was not started")
	}
	updated, _ := model.Update(cmd())
	if searched != "" {
		t.Fatalf("initial search query = %q", searched)
	}
	view := updated.View()
	for _, needle := range []string{"OPS-123", "Payments are timing out", "https://jira.example.test/browse/OPS-123"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %q", needle, view)
		}
	}
}

func TestTicketsSearchFromInput(t *testing.T) {
	var searched string
	model := NewTickets(TicketOptions{
		Search: func(query string) ([]TicketItem, error) {
			searched = query
			return []TicketItem{{Provider: "jira", Key: "OPS-1", Title: "Checkout timeout"}}, nil
		},
	})
	updated, _ := model.Update(keyRunes("/"))
	updated, _ = updated.Update(keyRunes("checkout"))
	updated, cmd := updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("search returned no command")
	}
	updated, _ = updated.Update(cmd())
	if searched != "checkout" {
		t.Fatalf("searched = %q", searched)
	}
	if got := updated.(TicketsModel); len(got.hits) != 1 || got.hits[0].Key != "OPS-1" {
		t.Fatalf("hits = %+v", got.hits)
	}
}

func TestContainersEmptyView(t *testing.T) {
	model := NewContainers(ContainerOptions{EmptyHint: "docker daemon unavailable"})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	view := updated.View()
	for _, needle := range []string{"hop · containers", "no containers found", "docker daemon unavailable"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %q", needle, view)
		}
	}
}

func TestPackagesRegistryModeAndSave(t *testing.T) {
	var saved map[string]any
	model := NewPackages(PackageOptions{
		Registries: []RegistryItem{{Name: "ghcr", Host: "ghcr.io", Type: "ghcr"}},
		SaveRegistry: func(item map[string]any) error {
			saved = item
			return nil
		},
		ReloadRegistries: func() ([]RegistryItem, error) {
			return []RegistryItem{{Name: "quay", Host: "quay.io", Type: "docker"}}, nil
		},
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	updated, _ = updated.Update(keyRunes("R"))
	view := updated.View()
	for _, needle := range []string{"hop · registries", "REGISTRIES", "ghcr"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %q", needle, view)
		}
	}
	updated, _ = updated.Update(keyRunes("a"))
	form := updated.(PackagesModel)
	if form.registryForm == nil {
		t.Fatal("a did not open the registry form")
	}
	form.registryForm.fields[0].input.SetValue("quay")
	form.registryForm.fields[1].input.SetValue("quay.io")
	form.registryForm.fields[2].input.SetValue("docker")
	updated, _ = form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if saved == nil || saved["name"] != "quay" || saved["host"] != "quay.io" {
		t.Fatalf("saved = %+v", saved)
	}
	got := updated.(PackagesModel)
	if got.registryForm != nil {
		t.Fatal("registry form still open")
	}
	if !strings.Contains(got.status, "saved registry quay") {
		t.Fatalf("status = %q", got.status)
	}
}

func TestRegistriesManagerStartsInRegistryMode(t *testing.T) {
	model := NewRegistries(PackageOptions{
		Registries: []RegistryItem{{Name: "ghcr", Host: "ghcr.io", Type: "ghcr"}},
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	view := updated.View()
	for _, needle := range []string{"hop · registries", "REGISTRIES", "ghcr", "esc quits"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %q", needle, view)
		}
	}
	updated, _ = updated.Update(keyRunes("a"))
	if got := updated.(PackagesModel); got.registryForm == nil {
		t.Fatal("a did not open the registry form")
	}
}
