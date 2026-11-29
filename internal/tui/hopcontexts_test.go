package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

type hopContextTestState struct {
	items    []HopContextItem
	used     string
	created  string
	renamed  [2]string
	deleted  string
	reloaded int
}

func testHopContextsModel(t *testing.T) (HopContextsModel, *hopContextTestState) {
	t.Helper()
	state := &hopContextTestState{items: []HopContextItem{
		{Name: "default", Path: "/tmp/config.yaml", Default: true, Active: true},
		{Name: "work", Path: "/tmp/contexts/work.yaml"},
		{Name: "lab", Path: "/tmp/contexts/lab.yaml"},
	}}
	model := NewHopContexts(HopContextOptions{
		Items:   state.items,
		Default: "default",
		Active:  "default",
		Use: func(name string) error {
			state.used = name
			return nil
		},
		Create: func(name string) error {
			state.created = name
			state.items = append(state.items, HopContextItem{Name: name, Path: "/tmp/contexts/" + name + ".yaml"})
			return nil
		},
		Rename: func(oldName, newName string) error {
			state.renamed = [2]string{oldName, newName}
			for i := range state.items {
				if state.items[i].Name == oldName {
					state.items[i].Name = newName
					state.items[i].Path = "/tmp/contexts/" + newName + ".yaml"
				}
			}
			return nil
		},
		Delete: func(name string) error {
			state.deleted = name
			kept := state.items[:0]
			for _, item := range state.items {
				if item.Name != name {
					kept = append(kept, item)
				}
			}
			state.items = kept
			return nil
		},
		Reload: func() ([]HopContextItem, string, string, error) {
			state.reloaded++
			return append([]HopContextItem(nil), state.items...), "default", "default", nil
		},
	})
	return model, state
}

func TestHopContextsViewModelRendersHopContextsOnly(t *testing.T) {
	model, _ := testHopContextsModel(t)
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	view := updated.View()
	for _, needle := range []string{"hop · contexts", "default", "work", "lab", "/tmp/contexts/work.yaml"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %q", needle, view)
		}
	}
	if strings.Contains(view, "KUBE CONTEXTS") {
		t.Fatalf("contexts view must not show kube contexts: %q", view)
	}
}

func TestHopContextsUseSelected(t *testing.T) {
	model, state := testHopContextsModel(t)
	model.moveCursor(1)
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := updated.(HopContextsModel)
	if state.used != "work" {
		t.Fatalf("used = %q", state.used)
	}
	if !strings.Contains(got.status, "work") {
		t.Fatalf("status = %q", got.status)
	}
}

func TestHopContextsAddForm(t *testing.T) {
	model, state := testHopContextsModel(t)
	updated, _ := model.Update(keyRunes("a"))
	form := updated.(HopContextsModel)
	if form.form == nil {
		t.Fatal("a did not open the add form")
	}
	form.form.input.SetValue("prod")
	updated, _ = form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := updated.(HopContextsModel)
	if state.created != "prod" {
		t.Fatalf("created = %q", state.created)
	}
	if got.form != nil {
		t.Fatal("form still open")
	}
}

func TestHopContextsRenameAndDelete(t *testing.T) {
	model, state := testHopContextsModel(t)
	model.moveCursor(1)
	updated, _ := model.Update(keyRunes("e"))
	form := updated.(HopContextsModel)
	if form.form == nil || form.form.original != "work" {
		t.Fatalf("rename form = %+v", form.form)
	}
	form.form.input.SetValue("office")
	updated, _ = form.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := updated.(HopContextsModel)
	if state.renamed != [2]string{"work", "office"} {
		t.Fatalf("renamed = %v", state.renamed)
	}

	updated, _ = got.Update(keyRunes("d"))
	confirm := updated.(HopContextsModel)
	if !confirm.confirmDelete {
		t.Fatal("d did not ask for confirmation")
	}
	updated, _ = confirm.Update(keyRunes("y"))
	if state.deleted != "office" {
		t.Fatalf("deleted = %q", state.deleted)
	}
}

func TestHopContextsDefaultCannotBeDeleted(t *testing.T) {
	model, _ := testHopContextsModel(t)
	updated, _ := model.Update(keyRunes("d"))
	got := updated.(HopContextsModel)
	if got.confirmDelete {
		t.Fatal("default context should not be deletable")
	}
	if !strings.Contains(got.status, "default") {
		t.Fatalf("status = %q", got.status)
	}
}

func TestHopContextsFilter(t *testing.T) {
	model, _ := testHopContextsModel(t)
	model.query = "lab"
	model.applyFilter("")
	if len(model.hits) != 1 || model.hits[0].Name != "lab" {
		t.Fatalf("hits = %+v", model.hits)
	}
	model.query = "missing"
	model.applyFilter("")
	if len(model.hits) != 0 {
		t.Fatalf("unexpected hits = %+v", model.hits)
	}
}
