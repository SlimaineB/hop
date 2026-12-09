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
	for _, want := range []string{"cockpit shell", "VMs", "Pods", "Apps"} {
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
	if view := next.View(); !strings.Contains(view, "cockpit shell") {
		t.Fatalf("help view unexpected: %q", view)
	}
	updated, _ = next.Update(tea.KeyMsg{Type: tea.KeyEsc})
	next = updated.(MenuModel)
	if next.help {
		t.Fatal("help not closed")
	}
}

func TestMenuCommandRunsEntry(t *testing.T) {
	var ran MenuEntry
	model := testMenu(t, func(entry MenuEntry) error { ran = entry; return nil })
	model.width = 100
	model.height = 30

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(":")})
	model = updated.(MenuModel)
	for _, r := range "pod" {
		updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		model = updated.(MenuModel)
	}
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(MenuModel)
	if cmd == nil {
		t.Fatal("command bar returned no command")
	}
	cmd()
	if ran.Args[0] != "pod" {
		t.Fatalf("ran %#v, want pod", ran)
	}
	if model.mode != menuModeNormal {
		t.Fatalf("mode = %v, want normal", model.mode)
	}
}

func TestMenuFilterNarrowsEntries(t *testing.T) {
	model := testMenu(t, nil)
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	model = updated.(MenuModel)
	for _, r := range "apps" {
		updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		model = updated.(MenuModel)
	}
	if len(model.entries) != 1 || model.entries[0].Label != "Apps" {
		t.Fatalf("filtered entries = %+v", model.entries)
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEsc})
	model = updated.(MenuModel)
	if model.filter != "" || len(model.entries) != 3 {
		t.Fatalf("filter not cleared: filter=%q entries=%d", model.filter, len(model.entries))
	}
}

func TestMenuSectionsFilterEntries(t *testing.T) {
	model := NewMenu(MenuOptions{Entries: []MenuEntry{
		{Label: "Pods", Section: "KUBERNETES", Args: []string{"pod"}},
		{Label: "VMs", Section: "SERVERS", Args: []string{"vm"}},
	}})
	if len(model.sections) != 2 {
		t.Fatalf("sections = %+v", model.sections)
	}
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(MenuModel)
	if model.activeSection != 0 || len(model.entries) != 1 || model.entries[0].Label != "Pods" {
		t.Fatalf("active=%d entries=%+v", model.activeSection, model.entries)
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = updated.(MenuModel)
	if model.activeSection != 1 || model.entries[0].Label != "VMs" {
		t.Fatalf("active=%d entries=%+v", model.activeSection, model.entries)
	}
}

type shellTestView struct {
	last string
}

func (m shellTestView) Init() tea.Cmd { return nil }

func (m shellTestView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		m.last = key.String()
		if key.String() == "q" {
			return m, tea.Quit
		}
	}
	if _, ok := msg.(shellTestMsg); ok {
		m.last = "background"
	}
	return m, nil
}

func (m shellTestView) View() string { return "CHILD " + m.last }

func TestMenuHostsViewAndReturnsOnQuit(t *testing.T) {
	model := NewMenu(MenuOptions{Entries: []MenuEntry{{
		Label: "Pods",
		Args:  []string{"pod"},
		View: func(args []string) (*ViewSession, error) {
			return &ViewSession{Model: shellTestView{}, Title: "test"}, nil
		},
	}}})
	model.width = 100
	model.height = 30
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(MenuModel)
	if model.active == nil {
		t.Fatal("view was not activated")
	}
	if !strings.Contains(model.View(), "CHILD") {
		t.Fatalf("view not rendered: %q", model.View())
	}
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	model = updated.(MenuModel)
	if cmd == nil {
		t.Fatal("child quit returned no command")
	}
	if _, ok := cmd().(shellBackMsg); !ok {
		t.Fatal("child quit was not converted to shell back")
	}
	updated, _ = model.Update(shellBackMsg{})
	model = updated.(MenuModel)
	if model.active != nil {
		t.Fatal("view was not closed")
	}
}

type shellTestMsg struct{}

func TestMenuForwardsBackgroundMessagesToView(t *testing.T) {
	model := NewMenu(MenuOptions{Entries: []MenuEntry{{
		Label: "Pods",
		Args:  []string{"pod"},
		View: func(args []string) (*ViewSession, error) {
			return &ViewSession{Model: shellTestView{}, Title: "test"}, nil
		},
	}}})
	model.width = 100
	model.height = 30
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(MenuModel)
	updated, _ = model.Update(shellTestMsg{})
	model = updated.(MenuModel)
	child, ok := model.active.Model.(shellTestView)
	if !ok {
		t.Fatalf("active model = %T", model.active.Model)
	}
	if child.last != "background" {
		t.Fatalf("background message was not forwarded: %q", child.last)
	}
}

func TestMenuUsesDynamicBaseArgs(t *testing.T) {
	configPath := "one"
	model := NewMenu(MenuOptions{
		Entries:    []MenuEntry{{Label: "Pods", Args: []string{"pod"}}},
		BaseArgs:   []string{"--config", "stale"},
		BaseArgsFn: func() []string { return []string{"--config", configPath} },
	})
	if got := strings.Join(model.baseArgs(), " "); got != "--config one" {
		t.Fatalf("base args = %q", got)
	}
	configPath = "two"
	if got := strings.Join(model.baseArgs(), " "); got != "--config two" {
		t.Fatalf("base args after switch = %q", got)
	}
}

func TestMenuCommandBarWorksOverView(t *testing.T) {
	var ran MenuEntry
	model := NewMenu(MenuOptions{
		Entries: []MenuEntry{
			{Label: "Pods", Args: []string{"pod"}, View: func(args []string) (*ViewSession, error) {
				return &ViewSession{Model: shellTestView{}, Title: "pods"}, nil
			}},
			{Label: "Settings", Args: []string{"settings"}, View: func(args []string) (*ViewSession, error) {
				return &ViewSession{Model: shellTestView{}, Title: "settings"}, nil
			}},
			{Label: "Web", Args: []string{"web"}},
		},
		Exec: func(entry MenuEntry) error { ran = entry; return nil },
	})
	model.width = 100
	model.height = 30
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(MenuModel)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	model = updated.(MenuModel)
	if model.mode != menuModeCommand {
		t.Fatalf("mode = %v, want command", model.mode)
	}
	for _, r := range "web" {
		updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		model = updated.(MenuModel)
	}
	if model.input.Value() != "web" {
		t.Fatalf("command input = %q, want web", model.input.Value())
	}
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(MenuModel)
	if cmd == nil {
		t.Fatal("command returned no command")
	}
	if model.active != nil {
		t.Fatal("external command did not close active view")
	}
	cmd()
	if ran.Args[0] != "web" {
		t.Fatalf("ran %#v, want web", ran)
	}
}

func TestMenuControlBackClosesView(t *testing.T) {
	model := NewMenu(MenuOptions{Entries: []MenuEntry{{
		Label: "Pods",
		Args:  []string{"pod"},
		View: func(args []string) (*ViewSession, error) {
			return &ViewSession{Model: shellTestView{}}, nil
		},
	}}})
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(MenuModel)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	model = updated.(MenuModel)
	if model.active != nil {
		t.Fatal("ctrl+b did not close view")
	}
}
