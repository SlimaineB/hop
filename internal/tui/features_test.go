package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

type featureTestState struct {
	items []FeatureItem
	saved map[string]bool
}

func testFeaturesModel(t *testing.T) (FeaturesModel, *featureTestState) {
	t.Helper()
	state := &featureTestState{
		items: []FeatureItem{
			{ID: "pods", Title: "Pods", Detail: "Kubernetes pods", Enabled: true, Builtin: true},
			{ID: "tickets", Title: "Tickets", Detail: "Issue tracker tickets", Selectors: []string{"ticket"}, Enabled: false, Builtin: true},
		},
		saved: map[string]bool{},
	}
	model := NewFeatures(FeatureOptions{
		Items: state.items,
		Save: func(id string, enabled bool) error {
			state.saved[id] = enabled
			for i := range state.items {
				if state.items[i].ID == id {
					state.items[i].Enabled = enabled
				}
			}
			return nil
		},
		Reload: func() ([]FeatureItem, error) {
			return append([]FeatureItem(nil), state.items...), nil
		},
	})
	return model, state
}

func TestFeaturesViewModelRenders(t *testing.T) {
	model, _ := testFeaturesModel(t)
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	view := updated.View()
	for _, needle := range []string{"hop · features", "pods", "tickets", "[x]", "[ ]"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %q", needle, view)
		}
	}
}

func TestFeaturesToggle(t *testing.T) {
	model, state := testFeaturesModel(t)
	model.moveCursor(1)
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")})
	got := updated.(FeaturesModel)
	if state.saved["tickets"] != true {
		t.Fatalf("saved = %+v", state.saved)
	}
	if !strings.Contains(got.status, "enabled tickets") {
		t.Fatalf("status = %q", got.status)
	}
}

func TestFeaturesFilter(t *testing.T) {
	model, _ := testFeaturesModel(t)
	model.query = "issue"
	model.applyFilter("")
	if len(model.hits) != 1 || model.hits[0].ID != "tickets" {
		t.Fatalf("hits = %+v", model.hits)
	}
}

func TestFeaturesHelp(t *testing.T) {
	model, _ := testFeaturesModel(t)
	updated, _ := model.Update(keyRunes("?"))
	view := updated.View()
	if !strings.Contains(view, "toggle the selected source") {
		t.Fatalf("help view incomplete: %q", view)
	}
}
