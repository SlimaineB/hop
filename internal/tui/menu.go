package tui

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// MenuEntry is one command in the hop cockpit shell.
type MenuEntry struct {
	Label   string
	Desc    string
	Section string
	Args    []string
	Aliases []string
	View    ViewFactory
}

type ViewSession struct {
	Model  tea.Model
	Title  string
	Close  func()
	OnQuit func(tea.Model) (*ViewSession, error)
}

type ViewFactory func(args []string) (*ViewSession, error)

type shellBackMsg struct{}

// MenuOptions configures the cockpit shell.
type MenuOptions struct {
	Entries    []MenuEntry
	Executable string
	BaseArgs   []string
	BaseArgsFn func() []string
	Exec       func(MenuEntry) error
}

type menuMode int

const (
	menuModeNormal menuMode = iota
	menuModeFilter
	menuModeCommand
)

// MenuModel is the cockpit shell shown by a bare `hop`.
type MenuModel struct {
	opts MenuOptions

	all           []MenuEntry
	entries       []MenuEntry
	sections      []string
	activeSection int
	cursor        int
	offset        int
	filter        string
	mode          menuMode
	input         textinput.Model
	width         int
	height        int
	help          bool
	status        string
	active        *ViewSession
}

func NewMenu(opts MenuOptions) MenuModel {
	input := textinput.New()
	input.Prompt = ":"
	input.Placeholder = "pod, vm, git, ticket…"
	input.CharLimit = 120
	input.Width = 64

	m := MenuModel{
		opts:          opts,
		all:           append([]MenuEntry(nil), opts.Entries...),
		activeSection: -1,
		input:         input,
		width:         100,
		height:        30,
	}
	m.rebuildSections()
	m.applyFilter()
	return m
}

func (m MenuModel) Init() tea.Cmd {
	return nil
}

func (m MenuModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(24, min(84, m.width-16))
		m.ensureVisible()
		if m.active != nil {
			activeMsg := msg
			activeMsg.Height = max(1, msg.Height-1)
			updated, cmd := m.active.Model.Update(activeMsg)
			m.active.Model = updated
			return m, shellWrapCmd(cmd)
		}
		return m, nil

	case tea.KeyMsg:
		key := msg.String()
		if key == "ctrl+c" {
			m.closeActive()
			return m, tea.Quit
		}
		if m.active != nil {
			if m.mode != menuModeNormal {
				return m.handleModeKey(msg)
			}
			switch {
			case key == "ctrl+b":
				m.closeActive()
				m.status = "back to shell"
				return m, nil
			case key == "ctrl+k":
				m.startMode(menuModeCommand)
				return m, nil
			case key == ":" && !shellTyping(m.active.Model):
				m.startMode(menuModeCommand)
				return m, nil
			}
			updated, cmd := m.active.Model.Update(msg)
			m.active.Model = updated
			return m, shellWrapCmd(cmd)
		}
		return m.handleKey(msg)

	case shellBackMsg:
		if m.active != nil && m.active.OnQuit != nil {
			model := m.active.Model
			onQuit := m.active.OnQuit
			session, err := onQuit(model)
			m.closeActive()
			if err != nil {
				m.status = "reload view: " + err.Error()
				return m, nil
			}
			if session != nil {
				return m, m.openSession(session)
			}
			return m, nil
		}
		m.closeActive()
		return m, nil
	}
	if m.active != nil {
		updated, cmd := m.active.Model.Update(msg)
		m.active.Model = updated
		return m, shellWrapCmd(cmd)
	}
	if state, ok := msg.(statusMsg); ok {
		if state.err != nil {
			m.status = state.text + ": " + state.err.Error()
		} else {
			m.status = state.text
		}
	}
	return m, nil
}

func (m MenuModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		m.closeActive()
		return m, tea.Quit
	}
	if m.help {
		switch key {
		case "esc", "?", "q", "enter":
			m.help = false
		}
		return m, nil
	}
	if m.mode != menuModeNormal {
		return m.handleModeKey(msg)
	}
	switch key {
	case "q":
		m.closeActive()
		return m, tea.Quit
	case "?":
		m.help = true
	case ":":
		m.startMode(menuModeCommand)
	case "/":
		m.startMode(menuModeFilter)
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
	case "tab", "right", "l":
		m.moveSection(1)
	case "shift+tab", "left", "h":
		m.moveSection(-1)
	case "enter", "o":
		return m, m.runCmd()
	case "esc":
		if m.filter != "" {
			m.filter = ""
			m.applyFilter()
		}
		m.status = ""
	default:
		if index, ok := menuNumber(key); ok && index < len(m.entries) {
			m.cursor = index
			m.ensureVisible()
			return m, m.runCmd()
		}
	}
	return m, nil
}

func (m MenuModel) handleModeKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		if m.mode == menuModeFilter {
			m.filter = ""
			m.input.SetValue("")
			m.applyFilter()
		}
		m.mode = menuModeNormal
		m.input.Blur()
		m.status = ""
		return m, nil
	case "tab":
		if m.mode == menuModeCommand {
			m.completeCommand()
		}
		return m, nil
	case "enter":
		if m.mode == menuModeCommand {
			raw := strings.TrimSpace(m.input.Value())
			if raw != "" {
				if cmd, ok := m.commandCmd(raw); ok {
					m.activeSection = -1
					m.filter = ""
					m.applyFilter()
					m.mode = menuModeNormal
					m.input.Blur()
					return m, cmd
				}
				m.status = "unknown command: " + raw
				return m, nil
			}
		}
		if m.mode == menuModeFilter {
			m.filter = strings.TrimSpace(m.input.Value())
			m.applyFilter()
		}
		m.mode = menuModeNormal
		m.input.Blur()
		return m, nil
	}
	if m.mode == menuModeFilter {
		m.filter = strings.TrimSpace(m.input.Value())
		m.applyFilter()
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.mode == menuModeFilter {
		m.filter = strings.TrimSpace(m.input.Value())
		m.applyFilter()
	}
	return m, cmd
}

func (m *MenuModel) startMode(mode menuMode) {
	m.mode = mode
	m.status = ""
	m.input.Focus()
	m.input.CursorEnd()
	switch mode {
	case menuModeFilter:
		m.input.Prompt = "/"
		m.input.Placeholder = "filter commands"
		m.input.SetValue(m.filter)
	default:
		m.input.Prompt = ":"
		m.input.Placeholder = "pod, vm, git, ticket…"
		m.input.SetValue("")
	}
}

func (m *MenuModel) rebuildSections() {
	seen := map[string]bool{}
	m.sections = m.sections[:0]
	for _, entry := range m.all {
		section := strings.TrimSpace(entry.Section)
		if section == "" || seen[section] {
			continue
		}
		seen[section] = true
		m.sections = append(m.sections, section)
	}
}

func (m *MenuModel) applyFilter() {
	section := ""
	if m.activeSection >= 0 && m.activeSection < len(m.sections) {
		section = m.sections[m.activeSection]
	}
	query := strings.ToLower(strings.TrimSpace(m.filter))
	filtered := make([]MenuEntry, 0, len(m.all))
	for _, entry := range m.all {
		if section != "" && !strings.EqualFold(entry.Section, section) {
			continue
		}
		if query != "" && !menuEntryMatches(entry, query) {
			continue
		}
		filtered = append(filtered, entry)
	}
	m.entries = filtered
	if m.cursor >= len(m.entries) {
		m.cursor = max(0, len(m.entries)-1)
	}
	m.ensureVisible()
}

func menuEntryMatches(entry MenuEntry, query string) bool {
	haystack := strings.ToLower(strings.Join([]string{
		entry.Label, entry.Desc, entry.Section,
		strings.Join(entry.Aliases, " "), strings.Join(entry.Args, " "),
	}, " "))
	return strings.Contains(haystack, query)
}

func (m *MenuModel) moveSection(delta int) {
	if len(m.sections) == 0 {
		return
	}
	next := m.activeSection + delta
	if m.activeSection < 0 {
		if delta > 0 {
			next = 0
		} else {
			next = len(m.sections) - 1
		}
	}
	if next < -1 {
		next = len(m.sections) - 1
	}
	if next >= len(m.sections) {
		next = -1
	}
	m.activeSection = next
	m.cursor = 0
	m.offset = 0
	m.applyFilter()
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
	return max(4, max(18, m.height)-10)
}

func (m *MenuModel) runCmd() tea.Cmd {
	entry, ok := m.selected()
	if !ok {
		return nil
	}
	return m.runEntry(entry, nil)
}

func (m *MenuModel) runEntry(entry MenuEntry, extra []string) tea.Cmd {
	if entry.View != nil {
		return m.activate(entry, extra)
	}
	if len(extra) > 0 {
		entry.Args = append(append([]string(nil), entry.Args...), extra...)
	}
	m.closeActive()
	if m.opts.Exec != nil {
		exec := m.opts.Exec
		return func() tea.Msg {
			if err := exec(entry); err != nil {
				return statusMsg{text: "run " + entry.Label, err: err}
			}
			return statusMsg{text: "back to shell"}
		}
	}
	executable := m.opts.Executable
	if executable == "" {
		executable = "hop"
	}
	args := append(append([]string{}, m.baseArgs()...), entry.Args...)
	command := exec.Command(executable, args...)
	label := entry.Label
	return tea.ExecProcess(command, func(err error) tea.Msg {
		if err != nil {
			return statusMsg{text: "run " + label, err: err}
		}
		return statusMsg{text: "back to shell"}
	})
}

func (m MenuModel) baseArgs() []string {
	if m.opts.BaseArgsFn != nil {
		return m.opts.BaseArgsFn()
	}
	return m.opts.BaseArgs
}

func (m *MenuModel) commandCmd(raw string) (tea.Cmd, bool) {
	fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(raw), ":"))
	if len(fields) == 0 {
		return nil, false
	}
	entry, ok := m.findCommand(fields[0])
	if !ok {
		return nil, false
	}
	return m.runEntry(entry, fields[1:]), true
}

func (m MenuModel) findCommand(token string) (MenuEntry, bool) {
	token = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(token), ":"))
	if token == "" {
		return MenuEntry{}, false
	}
	for _, entry := range m.all {
		for _, name := range menuEntryCommands(entry) {
			if name == token {
				return entry, true
			}
		}
	}
	for _, entry := range m.all {
		for _, name := range menuEntryCommands(entry) {
			if strings.HasPrefix(name, token) {
				return entry, true
			}
		}
	}
	return MenuEntry{}, false
}

func (m *MenuModel) completeCommand() {
	raw := strings.TrimSpace(m.input.Value())
	if raw == "" {
		return
	}
	prefix := strings.ToLower(strings.Fields(raw)[0])
	for _, entry := range m.all {
		for _, name := range menuEntryCommands(entry) {
			if strings.HasPrefix(name, prefix) {
				m.input.SetValue(name + " ")
				m.input.CursorEnd()
				return
			}
		}
	}
}

func menuEntryCommands(entry MenuEntry) []string {
	seen := map[string]bool{}
	names := make([]string, 0, len(entry.Aliases)+2)
	add := func(value string) {
		value = strings.ToLower(strings.TrimSpace(value))
		value = strings.TrimPrefix(value, "-")
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		names = append(names, value)
	}
	for _, alias := range entry.Aliases {
		add(alias)
	}
	for _, arg := range entry.Args {
		if !strings.HasPrefix(arg, "-") {
			add(arg)
			break
		}
	}
	add(strings.ReplaceAll(strings.ToLower(entry.Label), " ", ""))
	return names
}

func (m MenuModel) View() string {
	if m.help {
		return m.helpView()
	}
	if m.active != nil && m.mode == menuModeNormal {
		return m.activeView()
	}
	width := max(60, m.width)
	height := max(20, m.height)
	header := m.headerView(width)
	footer := m.footerView(width)
	bodyHeight := height - lipgloss.Height(header) - lipgloss.Height(footer) - 1
	if bodyHeight < 8 {
		bodyHeight = 8
	}
	listWidth := width * 50 / 100
	if listWidth < 42 {
		listWidth = 42
	}
	if listWidth > width-36 {
		listWidth = width - 36
	}
	if listWidth < 30 {
		listWidth = 30
	}
	previewWidth := width - listWidth - 1
	if previewWidth < 30 {
		previewWidth = 30
		listWidth = max(28, width-previewWidth-1)
	}
	body := lipgloss.JoinHorizontal(
		lipgloss.Top,
		m.listView(listWidth, bodyHeight),
		" ",
		m.previewView(previewWidth, bodyHeight),
	)
	return strings.Join([]string{header, body, footer}, "\n")
}

func (m MenuModel) activeView() string {
	keys := [][2]string{
		{"ctrl+k", "command"}, {"ctrl+b", "shell"}, {":", "command"},
		{"ctrl+c", "quit"},
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	hint := strings.Join(parts, "  ")
	return m.active.Model.View() + "\n" + lipgloss.NewStyle().MaxWidth(max(1, m.width)).Render(hint)
}

func (m MenuModel) headerView(width int) string {
	brand := styleBrand.Render("◆ hop") + styleSubtitle.Render("  ·  cockpit shell")
	modeLine := m.modeLine(width)
	tabs := m.tabsLine(width)
	return strings.Join([]string{
		clip(brand, width),
		clip(modeLine, width),
		clip(tabs, width),
		clip(m.metaLine(width), width),
	}, "\n")
}

func (m MenuModel) modeLine(width int) string {
	switch m.mode {
	case menuModeCommand, menuModeFilter:
		return m.input.View()
	}
	if m.filter != "" {
		return stylePrompt.Render("/ ") + styleQuery.Render(clip(m.filter, max(8, width-30))) +
			styleDim.Render("   esc clears")
	}
	hint := stylePrompt.Render(":") + styleMuted.Render(" command") +
		styleDim.Render("   / filter") +
		styleDim.Render("   tab section")
	return clip(hint, width)
}

func (m MenuModel) tabsLine(width int) string {
	if len(m.sections) == 0 {
		return styleDim.Render("ALL")
	}
	tabs := make([]string, 0, len(m.sections)+1)
	tabs = append(tabs, m.tabLabel("all", m.activeSection == -1))
	for i, section := range m.sections {
		tabs = append(tabs, m.tabLabel(section, i == m.activeSection))
	}
	return clip(strings.Join(tabs, "  "), width)
}

func (m MenuModel) tabLabel(label string, active bool) string {
	text := " " + strings.ToUpper(label) + " "
	if active {
		return styleTabActive.Render(text)
	}
	return styleTab.Render(text)
}

func (m MenuModel) metaLine(width int) string {
	parts := []string{fmt.Sprintf("%d commands", len(m.entries))}
	if m.activeSection >= 0 && m.activeSection < len(m.sections) {
		parts = append(parts, strings.ToUpper(m.sections[m.activeSection]))
	}
	if m.filter != "" {
		parts = append(parts, "filter: "+m.filter)
	}
	if m.status != "" {
		parts = append(parts, styleDim.Render(clip(m.status, max(24, width/2))))
	} else {
		parts = append(parts, styleDim.Render("↑↓ move · enter run · : command · / filter"))
	}
	return strings.Join(parts, styleDim.Render("  ·  "))
}

func (m MenuModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip("COMMANDS", width-4))}
	if len(m.entries) == 0 {
		content = append(content, styleMuted.Render("  no matching command"))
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
		number := fmt.Sprintf("%2d", i+1)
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

func (m MenuModel) previewView(width, height int) string {
	entry, ok := m.selected()
	if !ok {
		return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a command"))
	}
	executable := m.opts.Executable
	if executable == "" {
		executable = "hop"
	}
	run := "in-process"
	if m.opts.Exec == nil {
		run = executable
		for _, arg := range m.baseArgs() {
			run += " " + arg
		}
		for _, arg := range entry.Args {
			run += " " + arg
		}
	}
	lines := []string{
		styleTitle.Render(clip(entry.Label, max(16, width-4))),
		"",
		styleSection.Render("COMMAND"),
		styleMuted.Render("section  ") + dashTUI(valueOr(entry.Section)),
		styleMuted.Render("run      ") + clip(run, max(8, width-13)),
	}
	if names := menuEntryCommands(entry); len(names) > 0 {
		lines = append(lines, styleMuted.Render("commands ")+clip(":"+strings.Join(names, " :"), max(8, width-13)))
	}
	if entry.Desc != "" {
		lines = append(lines, "", styleSection.Render("ABOUT"), styleMuted.Render(clip(entry.Desc, max(16, width-4))))
	}
	lines = append(lines, "", styleDim.Render("enter runs · : command · / filter · ? help"))
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines, "\n"))
}

func (m MenuModel) footerView(width int) string {
	keys := [][2]string{
		{"↑↓", "move"}, {"enter", "run"}, {":", "command"},
		{"/", "filter"}, {"tab", "section"}, {"?", "help"}, {"q", "quit"},
	}
	switch m.mode {
	case menuModeCommand:
		keys = [][2]string{{"enter", "run"}, {"tab", "complete"}, {"esc", "cancel"}}
	case menuModeFilter:
		keys = [][2]string{{"enter", "keep"}, {"esc", "clear"}}
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	footer := strings.Join(parts, "  ")
	return styleDim.Render(strings.Repeat("─", max(1, width))) + "\n" + lipgloss.NewStyle().MaxWidth(max(1, width)).Render(footer)
}

func (m *MenuModel) activate(entry MenuEntry, extra []string) tea.Cmd {
	session, err := entry.View(extra)
	if err != nil {
		m.closeActive()
		m.mode = menuModeNormal
		m.input.Blur()
		m.status = "open " + entry.Label + ": " + err.Error()
		return nil
	}
	if session == nil || session.Model == nil {
		m.closeActive()
		m.mode = menuModeNormal
		m.input.Blur()
		m.status = "open " + entry.Label + ": empty view"
		return nil
	}
	return m.openSession(session)
}

func (m *MenuModel) openSession(session *ViewSession) tea.Cmd {
	previous := m.active
	m.active = session
	m.mode = menuModeNormal
	m.input.Blur()
	m.filter = ""
	m.activeSection = -1
	m.help = false
	m.status = ""
	m.applyFilter()
	if previous != nil && previous != session && previous.Close != nil {
		previous.Close()
	}
	initCmd := session.Model.Init()
	updated, sizeCmd := session.Model.Update(tea.WindowSizeMsg{Width: m.width, Height: max(1, m.height-1)})
	session.Model = updated
	return shellWrapCmd(tea.Batch(initCmd, sizeCmd))
}

func (m *MenuModel) closeActive() {
	if m.active == nil {
		return
	}
	if m.active.Close != nil {
		m.active.Close()
	}
	m.active = nil
}

func (m *MenuModel) Close() {
	m.closeActive()
}

func shellWrapCmd(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		msg := cmd()
		switch value := msg.(type) {
		case tea.QuitMsg:
			return shellBackMsg{}
		case tea.BatchMsg:
			wrapped := make(tea.BatchMsg, len(value))
			for i, child := range value {
				wrapped[i] = shellWrapCmd(child)
			}
			return wrapped
		}
		return msg
	}
}

func shellTyping(model tea.Model) bool {
	switch m := model.(type) {
	case Model:
		return m.editing || m.contextMode
	case ServerModel:
		return m.editing || m.form != nil
	case ContainersModel:
		return m.editing
	case DiagnosticsModel:
		return m.form != nil
	case FeaturesModel:
		return m.editing
	case FileModel:
		return m.editing
	case HopContextsModel:
		return m.editing || m.form != nil
	case LinkModel:
		return m.editing || m.form != nil
	case LoginModel:
		return m.editing || m.form != nil
	case PackagesModel:
		return m.editing || m.form != nil
	case ReposModel:
		return m.editing || m.form != nil
	case SettingsModel:
		return m.editing || m.form != nil
	case TicketsModel:
		return m.editing || m.form != nil
	case UnifiedModel:
		return m.editing
	}
	return false
}

func menuHelpLine(key, description string) string {
	return styleHelpKey.Render(padRight(key, 12)) + styleDim.Render(description)
}

func (m MenuModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · cockpit shell"),
		"",
		styleSection.Render("NAVIGATE"),
		menuHelpLine("↑↓ / j k", "move selection"),
		menuHelpLine("tab / ← →", "cycle command sections"),
		menuHelpLine("1-9", "quick jump to a command"),
		menuHelpLine("g / G", "first / last command"),
		"",
		styleSection.Render("COMMAND BAR"),
		menuHelpLine(":", "open command bar"),
		menuHelpLine(":pod api", "run a command with arguments"),
		menuHelpLine("tab", "complete a command name"),
		menuHelpLine("/", "filter commands"),
		"",
		styleSection.Render("ACTIONS"),
		menuHelpLine("enter / o", "run the selected command"),
		menuHelpLine("?", "toggle help"),
		menuHelpLine("q", "quit"),
		"",
		styleSection.Render("VIEWS"),
		menuHelpLine("ctrl+k", "open this shell from any view"),
		menuHelpLine("ctrl+b", "leave the current view"),
		menuHelpLine("q", "return to the shell from a view"),
		menuHelpLine("ctrl+c", "quit hop"),
		"",
		styleDim.Render("Most screens open inside the shell; web, alias and demo launch their own command."),
		styleDim.Render("Examples: :pod, :vm api, :git, :issue, :settings"),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}
