package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func keyRune(value string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(value)}
}

func TestContextPanelSwitchesHopContext(t *testing.T) {
	model := New(Options{
		HopContext:  "default",
		HopContexts: []string{"default", "work"},
	})
	updated, _ := model.Update(keyRune("c"))
	if !updated.(Model).contextMode {
		t.Fatal("context panel should be open")
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyDown})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	outcome := updated.(Model).Outcome()
	if outcome == nil || outcome.HopContext != "work" {
		t.Fatalf("outcome = %+v", outcome)
	}
}

func TestContextPanelSavesExclusionsAndEnv(t *testing.T) {
	var saved []string
	var savedEnv map[string]string
	model := New(Options{
		HopContext:   "work",
		HopContexts:  []string{"work"},
		Environments: []string{"dev", "prod"},
		KubeContexts: []ContextChoice{
			{Name: "dev-eu", Included: true},
			{Name: "prod-eu", Included: true},
		},
		SaveKubeContexts: func(excluded []string, env map[string]string) error {
			saved = append([]string(nil), excluded...)
			savedEnv = map[string]string{}
			for name, value := range env {
				savedEnv[name] = value
			}
			return nil
		},
	})
	updated, _ := model.Update(keyRune("c"))
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyTab})
	updated, _ = updated.Update(keyRune(" "))
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyDown})
	updated, _ = updated.Update(keyRune("e"))
	updated, _ = updated.Update(keyRune("s"))
	outcome := updated.(Model).Outcome()
	if outcome == nil || !outcome.Reload {
		t.Fatalf("outcome = %+v", outcome)
	}
	if len(saved) != 1 || saved[0] != "dev-eu" {
		t.Fatalf("saved = %v", saved)
	}
	if got := savedEnv["prod-eu"]; got != "dev" {
		t.Fatalf("saved env = %v", savedEnv)
	}
}

func TestContextPanelCyclesExplicitEnv(t *testing.T) {
	model := New(Options{
		HopContext:   "work",
		HopContexts:  []string{"work"},
		Environments: []string{"dev", "prod"},
		KubeContexts: []ContextChoice{{Name: "cluster-1", Env: "dev", Included: true}},
	})
	model.contextMode = true
	model.openContextMode()
	model.contextSection = 1
	model.contextCursor = 0
	updated, _ := model.Update(keyRune("e"))
	model = updated.(Model)
	if model.contextEnv["cluster-1"] != "dev" {
		t.Fatalf("first cycle should set dev: %v", model.contextEnv)
	}
	updated, _ = model.Update(keyRune("e"))
	model = updated.(Model)
	if model.contextEnv["cluster-1"] != "prod" {
		t.Fatalf("second cycle should set prod: %v", model.contextEnv)
	}
}

func TestContextViewShowsContexts(t *testing.T) {
	model := New(Options{
		HopContext:   "work",
		HopContexts:  []string{"default", "work"},
		KubeContexts: []ContextChoice{{Name: "prod-eu", Env: "prod", Included: false}},
	})
	model.contextMode = true
	model.openContextMode()
	view := model.contextView()
	for _, needle := range []string{"HOP CONTEXT", "KUBE CONTEXTS", "work", "prod-eu"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %s", needle, view)
		}
	}
}

func TestContextPanelCreatesHopContext(t *testing.T) {
	var created string
	model := New(Options{
		HopContext:       "default",
		HopContexts:      []string{"default"},
		CreateHopContext: func(name string) error { created = name; return nil },
	})
	updated, _ := model.Update(keyRune("c"))
	updated, _ = updated.Update(keyRune("a"))
	updated, _ = updated.Update(keyRune("lab"))
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if created != "lab" {
		t.Fatalf("created = %q, want lab", created)
	}
	if model.contextNew {
		t.Fatal("creation input should be closed")
	}
	found := false
	for _, name := range model.opts.HopContexts {
		if name == "lab" {
			found = true
		}
	}
	if !found {
		t.Fatalf("hop contexts = %v, want lab", model.opts.HopContexts)
	}
}
