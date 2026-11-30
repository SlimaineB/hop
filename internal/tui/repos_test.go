package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/config"
)

func TestReposViewTwoColumns(t *testing.T) {
	model := NewRepos(RepoOptions{
		Items: []RepoItem{
			{Name: "hop", Path: "/dev/hop", Branch: "main", State: "clean", Commit: "abc1234"},
			{Name: "api", Path: "group/api", RemoteProject: true, CloneURL: "https://gitlab.com/group/api.git", Provider: "gitlab"},
			{Name: "platform", Path: "platform", Group: true, WebURL: "https://gitlab.com/platform", Provider: "gitlab"},
		},
		RemoteEnabled: true,
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 130, Height: 40})
	view := updated.View()
	for _, want := range []string{"REPOSITORIES", "hop", "api", "platform", "1 local", "2 remote", "LOCAL", "/dev/hop"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
}

func TestReposProviderFormIsGeneric(t *testing.T) {
	var savedName string
	var saved config.ProviderConfig
	model := NewRepos(RepoOptions{
		SaveProvider: func(name string, provider config.ProviderConfig) error {
			savedName = name
			saved = provider
			return nil
		},
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	updated, _ = updated.Update(keyRunes("P"))
	next := updated.(ReposModel)
	if next.form == nil || next.form.mode != "provider" {
		t.Fatal("P did not open the provider form")
	}
	if len(next.form.inputs) != 5 {
		t.Fatalf("provider fields = %d", len(next.form.inputs))
	}
	next.form.inputs[0].SetValue("work")
	next.form.inputs[2].SetValue("https://gitlab.example.com")
	next.form.inputs[3].SetValue("WORK_TOKEN")
	next.form.inputs[4].SetValue("platform, tools")
	updated, _ = next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next = updated.(ReposModel)
	if next.form != nil {
		t.Fatalf("form still open: %s", next.form.err)
	}
	if savedName != "work" || saved.Type != "gitlab" || saved.BaseURL != "https://gitlab.example.com" {
		t.Fatalf("saved provider = %q %+v", savedName, saved)
	}
	if len(saved.Groups) != 2 {
		t.Fatalf("groups = %v", saved.Groups)
	}
}
