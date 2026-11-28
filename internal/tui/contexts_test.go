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

func TestContextPanelSavesExclusions(t *testing.T) {
	var saved []string
	model := New(Options{
		HopContext:  "work",
		HopContexts: []string{"work"},
		KubeContexts: []ContextChoice{
			{Name: "dev-eu", Included: true},
			{Name: "prod-eu", Included: true},
		},
		SaveKubeExclusions: func(excluded []string) error {
			saved = append([]string(nil), excluded...)
			return nil
		},
	})
	updated, _ := model.Update(keyRune("c"))
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyTab})
	updated, _ = updated.Update(keyRune(" "))
	updated, _ = updated.Update(keyRune("s"))
	outcome := updated.(Model).Outcome()
	if outcome == nil || !outcome.Reload {
		t.Fatalf("outcome = %+v", outcome)
	}
	if len(saved) != 1 || saved[0] != "dev-eu" {
		t.Fatalf("saved = %v", saved)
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
