package tui

import (
	"fmt"
	"os/exec"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ContainerItem is one Docker or Podman container shown by the manager.
type ContainerItem struct {
	Engine     string
	EngineType string
	Name       string
	Image      string
	State      string
	Status     string
	Ports      string
	Project    string
	Service    string
}

// ContainerOptions wires the container manager to the CLI.
type ContainerOptions struct {
	Items     []ContainerItem
	Initial   string
	EmptyHint string
	Reload    func() ([]ContainerItem, error)
	Logs      func(item ContainerItem, follow bool) (*exec.Cmd, error)
	Shell     func(item ContainerItem) (*exec.Cmd, error)
	Inspect   func(item ContainerItem) (*exec.Cmd, error)
	Stats     func(item ContainerItem) (*exec.Cmd, error)
	CopyText  func(value string) error
}

// ContainersModel is the interactive container manager.
type ContainersModel struct {
	opts ContainerOptions

	all   []ContainerItem
	hits  []ContainerItem
	query string
	input textinput.Model

	width  int
	height int

	cursor int
	offset int

	editing bool
	help    bool
	status  string
}

func NewContainers(opts ContainerOptions) ContainersModel {
	input := textinput.New()
	input.Placeholder = "filter containers"
	input.Prompt = "› "
	input.CharLimit = 200
	input.Width = 64

	model := ContainersModel{
		opts:   opts,
		all:    append([]ContainerItem(nil), opts.Items...),
		query:  strings.TrimSpace(opts.Initial),
		input:  input,
		width:  110,
		height: 30,
	}
	model.input.SetValue(model.query)
	model.input.CursorEnd()
	model.applyFilter("")
	return model
}

func (m ContainersModel) Init() tea.Cmd { return nil }

func (m ContainersModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(24, min(80, m.width-16))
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

func (m ContainersModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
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
	if m.editing {
		switch key {
		case "enter", "tab":
			m.editing = false
			m.input.Blur()
			m.query = strings.TrimSpace(m.input.Value())
			m.input.SetValue(m.query)
			m.applyFilter("")
			return m, nil
		case "esc":
			m.editing = false
			m.input.Blur()
			m.input.SetValue(m.query)
			m.applyFilter("")
			return m, nil
		}
		before := m.input.Value()
		focus := m.selectedKey()
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != before {
			m.query = strings.TrimSpace(m.input.Value())
			m.applyFilter(focus)
		}
		return m, cmd
	}

	switch key {
	case "q":
		return m, tea.Quit
	case "?":
		m.help = true
	case "/", "i":
		m.editing = true
		m.input.Focus()
		m.input.SetValue(m.query)
		m.input.CursorEnd()
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "pgup":
		m.moveCursor(-m.visibleRows())
	case "pgdown":
		m.moveCursor(m.visibleRows())
	case "g":
		m.cursor = 0
		m.ensureVisible()
	case "G":
		m.cursor = max(0, len(m.hits)-1)
		m.ensureVisible()
	case "enter", "l":
		return m, m.execCmd(m.opts.Logs, false, "logs")
	case "L":
		return m, m.execCmd(m.opts.Logs, true, "follow logs")
	case "s":
		return m, m.execCmdNoArg(m.opts.Shell, "shell")
	case "I":
		return m, m.execCmdNoArg(m.opts.Inspect, "inspect")
	case "S":
		return m, m.execCmdNoArg(m.opts.Stats, "stats")
	case "y":
		return m, m.copyCmd()
	case "r":
		m.reload(m.selectedKey())
	case "esc":
		m.status = ""
	}
	return m, nil
}

func (m ContainersModel) execCmd(fn func(ContainerItem, bool) (*exec.Cmd, error), follow bool, action string) tea.Cmd {
	item, ok := m.selected()
	if !ok {
		return nil
	}
	if fn == nil {
		return func() tea.Msg {
			return statusMsg{text: action + " " + item.Name, err: fmt.Errorf("%s is not available", action)}
		}
	}
	cmd, err := fn(item, follow)
	if err != nil {
		return func() tea.Msg { return statusMsg{text: action + " " + item.Name, err: err} }
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return statusMsg{text: action + " " + item.Name, err: err}
		}
		return statusMsg{text: action + " " + item.Name + " finished"}
	})
}

func (m ContainersModel) execCmdNoArg(fn func(ContainerItem) (*exec.Cmd, error), action string) tea.Cmd {
	item, ok := m.selected()
	if !ok {
		return nil
	}
	if fn == nil {
		return func() tea.Msg {
			return statusMsg{text: action + " " + item.Name, err: fmt.Errorf("%s is not available", action)}
		}
	}
	cmd, err := fn(item)
	if err != nil {
		return func() tea.Msg { return statusMsg{text: action + " " + item.Name, err: err} }
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return statusMsg{text: action + " " + item.Name, err: err}
		}
		return statusMsg{text: action + " " + item.Name + " finished"}
	})
}

func (m ContainersModel) copyCmd() tea.Cmd {
	item, ok := m.selected()
	if !ok {
		return nil
	}
	copyText := m.opts.CopyText
	return func() tea.Msg {
		if copyText == nil {
			return statusMsg{text: "copy " + item.Name, err: fmt.Errorf("copy is not available")}
		}
		if err := copyText(item.Name); err != nil {
			return statusMsg{text: "copy " + item.Name, err: err}
		}
		return statusMsg{text: "copied " + item.Name}
	}
}

func (m *ContainersModel) reload(focus string) {
	if m.opts.Reload == nil {
		m.applyFilter(focus)
		return
	}
	items, err := m.opts.Reload()
	if err != nil {
		m.status = "reload: " + err.Error()
		m.applyFilter(focus)
		return
	}
	m.all = items
	m.applyFilter(focus)
}

func (m *ContainersModel) applyFilter(focus string) {
	terms := strings.Fields(strings.ToLower(m.query))
	m.hits = m.hits[:0]
	for _, item := range m.all {
		if matchesContainer(item, terms) {
			m.hits = append(m.hits, item)
		}
	}
	if focus != "" {
		for i, item := range m.hits {
			if containerKey(item) == focus {
				m.cursor = i
				break
			}
		}
	}
	if m.cursor >= len(m.hits) {
		m.cursor = max(0, len(m.hits)-1)
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.ensureVisible()
}

func matchesContainer(item ContainerItem, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		item.Engine, item.EngineType, item.Name, item.Image, item.State, item.Status, item.Ports, item.Project, item.Service,
	}, " "))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func containerKey(item ContainerItem) string { return item.Engine + ":" + item.Name }

func (m ContainersModel) selected() (ContainerItem, bool) {
	if m.cursor < 0 || m.cursor >= len(m.hits) {
		return ContainerItem{}, false
	}
	return m.hits[m.cursor], true
}

func (m ContainersModel) selectedKey() string {
	item, ok := m.selected()
	if !ok {
		return ""
	}
	return containerKey(item)
}

func (m *ContainersModel) moveCursor(delta int) {
	if len(m.hits) == 0 {
		return
	}
	next := m.cursor + delta
	if next < 0 {
		next = 0
	}
	if next >= len(m.hits) {
		next = len(m.hits) - 1
	}
	m.cursor = next
	m.ensureVisible()
}

func (m *ContainersModel) ensureVisible() {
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

func (m ContainersModel) visibleRows() int { return max(4, max(16, m.height)-8) }

func (m ContainersModel) View() string {
	if m.help {
		return m.helpView()
	}
	width := max(60, m.width)
	height := max(18, m.height)
	header := m.headerView(width)
	footer := m.footerView(width)
	bodyHeight := height - lipgloss.Height(header) - lipgloss.Height(footer) - 1
	if bodyHeight < 6 {
		bodyHeight = 6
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

func (m ContainersModel) headerView(width int) string {
	line := styleTitle.Render("hop · containers") + "  " + styleChip.Render(fmt.Sprintf("%d found", len(m.all)))
	counts := map[string]int{}
	for _, item := range m.all {
		label := item.EngineType
		if label == "" {
			label = item.Engine
		}
		if label != "" {
			counts[label]++
		}
	}
	labels := make([]string, 0, len(counts))
	for label := range counts {
		labels = append(labels, label)
	}
	sort.Strings(labels)
	for _, label := range labels {
		line += " " + styleChip.Render(fmt.Sprintf("%d %s", counts[label], label))
	}
	filter := styleMuted.Render("type to filter")
	if m.editing {
		filter = m.input.View()
	} else if m.query != "" {
		filter = styleQuery.Render("› " + m.query)
	}
	return clip(line, width) + "\n" + filter
}

func (m ContainersModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("CONTAINERS  %d", len(m.hits)), width-4))}
	if len(m.hits) == 0 {
		content = append(content, styleMuted.Render("  no containers found"))
		hint := m.opts.EmptyHint
		if hint == "" {
			hint = "start a container with Docker or Podman, then press r"
		}
		content = append(content, styleDim.Render(clip("  "+hint, width-4)))
	}
	start := m.offset
	if start > len(m.hits) {
		start = len(m.hits)
	}
	for i := start; i < len(m.hits) && len(content) < rows+1; i++ {
		item := m.hits[i]
		state := item.State
		if state == "" {
			state = "unknown"
		}
		badge := stateStyleForContainer(state).Render("●")
		nameWidth := max(12, width/2-2)
		line := badge + " " + padRight(clip(item.Name, nameWidth), nameWidth)
		remaining := width - 4 - lipgloss.Width(line) - 2
		if remaining > 4 {
			label := state
			if item.EngineType != "" {
				label += " · " + item.EngineType
			} else if item.Engine != "" {
				label += " · " + item.Engine
			}
			line += " " + styleMuted.Render(clip(label, remaining))
		}
		if i == m.cursor {
			content = append(content, styleCursor.Render("▸ ")+styleSelected.Render(clip(line, width-6)))
		} else {
			content = append(content, "  "+clip(line, width-6))
		}
	}
	for len(content) < rows {
		content = append(content, "")
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(content, "\n"))
}

func (m ContainersModel) previewView(width, height int) string {
	item, ok := m.selected()
	if !ok {
		return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a container"))
	}
	state := item.State
	if state == "" {
		state = "unknown"
	}
	engineType := item.EngineType
	if engineType == "" {
		engineType = item.Engine
	}
	if engineType == "" {
		engineType = "container engine"
	}
	lines := []string{
		styleTitle.Render(clip(item.Name, max(16, width-4))),
		stateStyleForContainer(state).Render(state),
		"",
		styleSection.Render("CONTAINER"),
		styleMuted.Render("engine   ") + dashTUI(item.Engine),
		styleMuted.Render("type     ") + dashTUI(engineType),
		styleMuted.Render("state    ") + dashTUI(state),
		styleMuted.Render("status   ") + dashTUI(item.Status),
		styleMuted.Render("image    ") + clip(dashTUI(item.Image), max(16, width-13)),
	}
	if item.Ports != "" {
		lines = append(lines, styleMuted.Render("ports    ")+clip(item.Ports, max(16, width-13)))
	}
	if item.Project != "" {
		lines = append(lines, styleMuted.Render("project  ")+clip(item.Project, max(16, width-13)))
	}
	if item.Service != "" {
		lines = append(lines, styleMuted.Render("service  ")+clip(item.Service, max(16, width-13)))
	}
	lines = append(lines, "", styleDim.Render("enter logs · L follow · s shell · I inspect · S stats · y copy"))
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines, "\n"))
}

func stateStyleForContainer(state string) lipgloss.Style {
	switch strings.ToLower(state) {
	case "running":
		return styleOK
	case "paused":
		return styleWarn
	case "exited", "dead":
		return styleErr
	default:
		return styleMuted
	}
}

func (m ContainersModel) footerView(width int) string {
	keys := [][2]string{
		{"enter", "logs"}, {"L", "follow"}, {"s", "shell"}, {"I", "inspect"},
		{"S", "stats"}, {"y", "copy"}, {"/", "filter"}, {"r", "reload"}, {"?", "help"}, {"q", "quit"},
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	footer := styleDim.Render(strings.Repeat("─", max(1, width))) + "\n" + clip(strings.Join(parts, "  "), width)
	if m.status != "" {
		footer += "\n" + clip(styleMuted.Render(m.status), width)
	}
	return footer
}

func (m ContainersModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · containers"),
		"",
		styleHelpKey.Render("↑↓ / j k") + styleDim.Render("     move selection"),
		styleHelpKey.Render("enter / l") + styleDim.Render("   show logs"),
		styleHelpKey.Render("L") + styleDim.Render("           follow logs"),
		styleHelpKey.Render("s") + styleDim.Render("           open a shell"),
		styleHelpKey.Render("I") + styleDim.Render("           inspect the container"),
		styleHelpKey.Render("S") + styleDim.Render("           show resource usage"),
		styleHelpKey.Render("y") + styleDim.Render("           copy the container name"),
		styleHelpKey.Render("/ or i") + styleDim.Render("      filter containers"),
		styleHelpKey.Render("r") + styleDim.Render("           reload containers"),
		styleHelpKey.Render("q") + styleDim.Render("           quit"),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}
