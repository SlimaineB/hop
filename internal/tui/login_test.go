package tui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/config"
)

type loginTestState struct {
	services   []config.LoginConfig
	configured map[string]bool
	ran        string
}

func testLoginModel(t *testing.T) (LoginModel, *loginTestState) {
	t.Helper()
	state := &loginTestState{
		services: []config.LoginConfig{
			{Name: "aws", Title: "AWS", Command: "aws sso login", Description: "AWS SSO"},
			{Name: "gitlab", Title: "GitLab", Command: "glab auth login", Tags: []string{"git"}},
		},
		configured: map[string]bool{"gitlab": true},
	}
	model := NewLogins(LoginOptions{
		Services:   state.services,
		Configured: state.configured,
		Run: func(service config.LoginConfig) error {
			state.ran = service.Name
			return nil
		},
		Save: func(service config.LoginConfig) error {
			for i := range state.services {
				if strings.EqualFold(state.services[i].Name, service.Name) {
					state.services[i] = service
					state.configured[strings.ToLower(service.Name)] = true
					return nil
				}
			}
			state.services = append(state.services, service)
			state.configured[strings.ToLower(service.Name)] = true
			return nil
		},
		Remove: func(name string) error {
			for i := range state.services {
				if strings.EqualFold(state.services[i].Name, name) {
					state.services = append(state.services[:i], state.services[i+1:]...)
					delete(state.configured, strings.ToLower(name))
					return nil
				}
			}
			return nil
		},
		Reload: func() ([]config.LoginConfig, map[string]bool, error) {
			return append([]config.LoginConfig(nil), state.services...), state.configured, nil
		},
	})
	return model, state
}

func TestLoginViewModelRenders(t *testing.T) {
	model, _ := testLoginModel(t)
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	view := updated.View()
	for _, needle := range []string{"hop", "login providers", "PROVIDERS", "aws", "gitlab", "custom"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %q", needle, view)
		}
	}
}

func TestLoginViewEmptyAndHelp(t *testing.T) {
	model := NewLogins(LoginOptions{})
	view := model.View()
	if !strings.Contains(view, "press a to add one") {
		t.Fatalf("empty view missing add hint: %q", view)
	}
	updated, _ := model.Update(keyRunes("?"))
	view = updated.View()
	if !strings.Contains(view, "add a custom provider") || !strings.Contains(view, "run the selected login command") {
		t.Fatalf("help view incomplete: %q", view)
	}
}

func TestLoginFilter(t *testing.T) {
	model, _ := testLoginModel(t)
	model.query = "gitlab"
	model.applyFilter("")
	if len(model.hits) != 1 || model.hits[0].Name != "gitlab" {
		t.Fatalf("hits = %+v", model.hits)
	}
	model.query = "missing"
	model.applyFilter("")
	if len(model.hits) != 0 {
		t.Fatalf("unexpected hits = %+v", model.hits)
	}
}

func TestLoginAddForm(t *testing.T) {
	model, state := testLoginModel(t)
	model.form = newLoginForm(nil)
	model.form.inputs[0].SetValue("vault")
	model.form.inputs[1].SetValue("Vault")
	model.form.inputs[2].SetValue("vault login")
	model.form.inputs[4].SetValue("secrets, infra")
	updated, _ := model.saveForm()
	form := updated.(LoginModel)
	if form.form != nil {
		t.Fatalf("form still open: %#v", form.form)
	}
	if !state.configured["vault"] {
		t.Fatalf("vault not configured: %+v", state.services)
	}
	for _, service := range state.services {
		if service.Name == "vault" {
			if service.Command != "vault login" || len(service.Tags) != 2 {
				t.Fatalf("vault = %+v", service)
			}
			return
		}
	}
	t.Fatalf("vault not saved: %+v", state.services)
}

func TestLoginRunSelected(t *testing.T) {
	model, state := testLoginModel(t)
	_, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("run returned nil command")
	}
	msg, ok := cmd().(statusMsg)
	if !ok || msg.err != nil || !strings.Contains(msg.text, "aws") {
		t.Fatalf("run msg = %#v", msg)
	}
	if state.ran != "aws" {
		t.Fatalf("ran = %q", state.ran)
	}
}

func TestLoginDeleteOnlyCustom(t *testing.T) {
	model, state := testLoginModel(t)
	model.cursor = 0
	if model.hits[0].Name != "aws" {
		t.Fatalf("first hit = %q", model.hits[0].Name)
	}
	updated, _ := model.Update(keyRunes("d"))
	afterBuiltin := updated.(LoginModel)
	if afterBuiltin.confirmDelete {
		t.Fatal("builtin should not prompt for delete")
	}
	if !strings.Contains(afterBuiltin.status, "builtin") {
		t.Fatalf("status = %q", afterBuiltin.status)
	}
	if len(state.services) != 2 {
		t.Fatalf("services changed: %+v", state.services)
	}

	model.cursor = 1
	updated, _ = model.Update(keyRunes("d"))
	afterCustom := updated.(LoginModel)
	if !afterCustom.confirmDelete {
		t.Fatal("custom provider should prompt for delete")
	}
	updated, _ = afterCustom.Update(keyRunes("y"))
	if _, ok := state.configured["gitlab"]; ok {
		t.Fatalf("gitlab still configured: %+v", state.services)
	}
}

func TestLoginRunError(t *testing.T) {
	model := NewLogins(LoginOptions{
		Services: []config.LoginConfig{{Name: "aws", Command: "aws sso login"}},
		Run: func(config.LoginConfig) error {
			return errors.New("boom")
		},
	})
	_, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	msg, ok := cmd().(statusMsg)
	if !ok || msg.err == nil {
		t.Fatalf("msg = %#v", msg)
	}
}
