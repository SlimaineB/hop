package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func testMenu(t *testing.T, exec func(MenuEntry) error) MenuModel {
	t.Helper()
	return NewMenu(MenuOptions{
		Entries: []MenuEntry{
			{Label: "VMs", Desc: "servers", Args: []string{"vm"}},
			{Label: "Pods", Desc: "kubernetes", Args: []string{"pod"}},
			{Label: "Apps", Desc: "applications", Args: []string{"app"}},
		},
		Exec: exec,
	})
}

func TestMenuRunsSelectedEntry(t *testing.T) {
	var ran MenuEntry
	model := testMenu(t, func(entry MenuEntry) error { ran = entry; return nil })

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
	next := updated.(MenuModel)
	updated, cmd := next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next = updated.(MenuModel)
	if cmd == nil {
		t.Fatal("enter returned no command")
	}
	cmd()
	if ran.Args[0] != "pod" {
		t.Fatalf("ran %#v, want pod", ran)
	}
	if next.cursor != 1 {
		t.Fatalf("cursor = %d", next.cursor)
	}
}

func TestMenuNumberRunsEntry(t *testing.T) {
	var ran MenuEntry
	model := testMenu(t, func(entry MenuEntry) error { ran = entry; return nil })

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
	next := updated.(MenuModel)
	if cmd == nil {
		t.Fatal("number shortcut returned no command")
	}
	cmd()
	if ran.Args[0] != "app" {
		t.Fatalf("ran %#v, want app", ran)
	}
	if next.cursor != 2 {
		t.Fatalf("cursor = %d", next.cursor)
	}
}

func TestMenuViewListsEntries(t *testing.T) {
	model := testMenu(t, nil)
	model.width = 100
	model.height = 30
	view := model.View()
	for _, want := range []string{"general menu", "VMs", "Pods", "Apps"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q: %q", want, view)
		}
	}
}

func TestMenuNumbersEveryEntry(t *testing.T) {
	entries := make([]MenuEntry, 12)
	for i := range entries {
		entries[i] = MenuEntry{Label: fmt.Sprintf("Command %d", i+1)}
	}
	model := NewMenu(MenuOptions{Entries: entries})
	model.width = 100
	model.height = 30
	view := model.View()
	for _, want := range []string{" 1  Command 1", " 9  Command 9", "10  Command 10", "12  Command 12"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q: %q", want, view)
		}
	}
}

func TestMenuHelpToggle(t *testing.T) {
	model := testMenu(t, nil)
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	next := updated.(MenuModel)
	if !next.help {
		t.Fatal("help not shown")
	}
	if view := next.View(); !strings.Contains(view, "general menu") {
		t.Fatalf("help view unexpected: %q", view)
	}
	updated, _ = next.Update(tea.KeyMsg{Type: tea.KeyEsc})
	next = updated.(MenuModel)
	if next.help {
		t.Fatal("help not closed")
	}
}
