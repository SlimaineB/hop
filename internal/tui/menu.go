package tui

import (
	"fmt"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// MenuEntry is one command in the general hop menu.
type MenuEntry struct {
	Key   string
	Label string
	Desc  string
	Args  []string
}

// MenuOptions configures the general menu.
type MenuOptions struct {
	Entries    []MenuEntry
	Executable string
	BaseArgs   []string
	Exec       func(MenuEntry) error
}

// MenuModel is the hub shown by a bare `hop`.
type MenuModel struct {
	opts MenuOptions

	entries []MenuEntry
	cursor  int
	offset  int

	width  int
	height int

	help   bool
	status string
}

func NewMenu(opts MenuOptions) MenuModel {
	return MenuModel{
		opts:    opts,
		entries: append([]MenuEntry(nil), opts.Entries...),
		width:   100,
		height:  30,
	}
}

func (m MenuModel) Init() tea.Cmd {
	return nil
}

func (m MenuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ensureVisible()
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case statusMsg:
		if msg.err != nil {
			m.status = msg.text + ": " + msg.err.Error()
		} else {
			m.status = msg.text
		}
		return m, nil
	}
	return m, nil
}

func (m MenuModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.help {
		switch key {
		case "esc", "?", "q", "enter":
			m.help = false
		}
		return m, nil
	}
	switch key {
	case "q":
		return m, tea.Quit
	case "?":
		m.help = true
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "g":
		m.cursor = 0
		m.ensureVisible()
	case "G":
		m.cursor = max(0, len(m.entries)-1)
		m.ensureVisible()
	case "enter", "o", "right", "l":
		return m, m.runCmd()
	case "esc":
		m.status = ""
	default:
		if index, ok := menuNumber(key); ok && index < len(m.entries) {
			m.cursor = index
			return m, m.runCmd()
		}
	}
	return m, nil
}

func menuNumber(key string) (int, bool) {
	if len(key) != 1 || key[0] < '1' || key[0] > '9' {
		return 0, false
	}
	return int(key[0] - '1'), true
}

func (m MenuModel) selected() (MenuEntry, bool) {
	if m.cursor < 0 || m.cursor >= len(m.entries) {
		return MenuEntry{}, false
	}
	return m.entries[m.cursor], true
}

func (m *MenuModel) moveCursor(delta int) {
	if len(m.entries) == 0 {
		return
	}
	next := m.cursor + delta
	if next < 0 {
		next = 0
	}
	if next >= len(m.entries) {
		next = len(m.entries) - 1
	}
	m.cursor = next
	m.ensureVisible()
}

func (m *MenuModel) ensureVisible() {
	rows := max(1, m.visibleRows())
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m MenuModel) visibleRows() int {
	return max(4, max(18, m.height)-7)
}

func (m MenuModel) runCmd() tea.Cmd {
	entry, ok := m.selected()
	if !ok {
		return nil
	}
	if m.opts.Exec != nil {
		exec := m.opts.Exec
		return func() tea.Msg {
			if err := exec(entry); err != nil {
				return statusMsg{text: "run " + entry.Label, err: err}
			}
			return statusMsg{text: "back to menu"}
		}
	}
	executable := m.opts.Executable
	if executable == "" {
		executable = "hop"
	}
	args := append(append([]string{}, m.opts.BaseArgs...), entry.Args...)
	command := exec.Command(executable, args...)
	label := entry.Label
	return tea.ExecProcess(command, func(err error) tea.Msg {
		if err != nil {
			return statusMsg{text: "run " + label, err: err}
		}
		return statusMsg{text: "back to menu"}
	})
}

func (m MenuModel) View() string {
	if m.help {
		return m.helpView()
	}
	width := max(60, m.width)
	height := max(20, m.height)
	header := m.headerView(width)
	footer := m.footerView(width)
	bodyHeight := height - lipgloss.Height(header) - lipgloss.Height(footer) - 1
	if bodyHeight < 8 {
		bodyHeight = 8
	}
	return strings.Join([]string{header, m.listView(width, bodyHeight), footer}, "\n")
}

func (m MenuModel) headerView(width int) string {
	title := styleTitle.Render("hop") + styleSubtitle.Render("  ·  general menu")
	parts := []string{fmt.Sprintf("%d commands", len(m.entries))}
	if m.status != "" {
		parts = append(parts, styleDim.Render(clip(m.status, max(24, width/2))))
	} else {
		parts = append(parts, styleDim.Render("pick a command with ↑↓ or its number"))
	}
	return strings.Join([]string{title, strings.Join(parts, styleDim.Render("  ·  "))}, "\n")
}

func (m MenuModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip("COMMANDS", width-4))}
	if len(m.entries) == 0 {
		content = append(content, styleMuted.Render("  no commands available"))
	}
	offset := m.offset
	if offset > len(m.entries) {
		offset = len(m.entries)
	}
	labelWidth := max(16, width*28/100)
	for i := offset; i < len(m.entries) && len(content) < rows; i++ {
		entry := m.entries[i]
		marker := "  "
		if i == m.cursor {
			marker = styleCursor.Render("▸ ")
		}
		number := " "
		if i < 9 {
			number = fmt.Sprintf("%d", i+1)
		}
		label := padRight(clip(entry.Label, labelWidth), labelWidth)
		desc := clip(entry.Desc, max(10, width-labelWidth-12))
		line := number + "  " + label + " " + desc
		if i == m.cursor {
			content = append(content, styleSelected.Render(" "+marker+clip(line, width-5)))
		} else {
			content = append(content, " "+marker+line)
		}
	}
	for len(content) < rows {
		content = append(content, "")
	}
	if len(content) > rows {
		content = content[:rows]
	}
	return styleBox.Width(width - 2).Height(rows).Render(strings.Join(content, "\n"))
}

func (m MenuModel) footerView(width int) string {
	keys := [][2]string{
		{"↑↓", "move"}, {"1-9", "jump"}, {"enter", "run"},
		{"?", "help"}, {"q", "quit"},
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	footer := strings.Join(parts, "  ")
	return styleDim.Render(strings.Repeat("─", max(1, width))) + "\n" + lipgloss.NewStyle().MaxWidth(max(1, width)).Render(footer)
}

func (m MenuModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · general menu"),
		"",
		styleHelpKey.Render("↑↓ / j k") + styleDim.Render("   move selection"),
		styleHelpKey.Render("1-9") + styleDim.Render("        run the numbered command"),
		styleHelpKey.Render("enter / o") + styleDim.Render("  run the selected command"),
		styleHelpKey.Render("g / G") + styleDim.Render("      first / last"),
		styleHelpKey.Render("q") + styleDim.Render("          quit"),
		"",
		styleDim.Render("Each command opens its own TUI or output, then returns to this menu."),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}
