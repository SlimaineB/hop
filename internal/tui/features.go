package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// FeatureItem is one optional source shown by the feature manager.
type FeatureItem struct {
	ID        string
	Title     string
	Detail    string
	Selectors []string
	Enabled   bool
	Builtin   bool
}

// FeatureOptions wires the feature manager to the config layer.
type FeatureOptions struct {
	Items  []FeatureItem
	Save   func(id string, enabled bool) error
	Reload func() ([]FeatureItem, error)
}

// FeaturesModel is the interactive feature toggle screen.
type FeaturesModel struct {
	opts FeatureOptions

	all   []FeatureItem
	hits  []FeatureItem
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

func NewFeatures(opts FeatureOptions) FeaturesModel {
	input := textinput.New()
	input.Placeholder = "filter features"
	input.Prompt = "› "
	input.CharLimit = 200
	input.Width = 64

	model := FeaturesModel{
		opts:   opts,
		all:    append([]FeatureItem(nil), opts.Items...),
		input:  input,
		width:  100,
		height: 28,
	}
	model.applyFilter("")
	return model
}

func (m FeaturesModel) Init() tea.Cmd {
	return nil
}

func (m FeaturesModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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

func (m FeaturesModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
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
		focus := m.selectedID()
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
	case "enter", " ", "t":
		return m.toggleSelected()
	case "r":
		m.reload(m.selectedID())
	case "esc":
		m.status = ""
	}
	return m, nil
}

func (m FeaturesModel) toggleSelected() (tea.Model, tea.Cmd) {
	item, ok := m.selected()
	if !ok {
		return m, nil
	}
	if m.opts.Save == nil {
		m.status = "toggling features is not available"
		return m, nil
	}
	enabled := !item.Enabled
	if err := m.opts.Save(item.ID, enabled); err != nil {
		m.status = "toggle " + item.ID + ": " + err.Error()
		return m, nil
	}
	state := "disabled"
	if enabled {
		state = "enabled"
	}
	m.status = state + " " + item.ID
	m.reload(item.ID)
	return m, nil
}

func (m *FeaturesModel) reload(focus string) {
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

func (m *FeaturesModel) applyFilter(focus string) {
	terms := strings.Fields(strings.ToLower(m.query))
	m.hits = m.hits[:0]
	for _, item := range m.all {
		if matchesFeature(item, terms) {
			m.hits = append(m.hits, item)
		}
	}
	if focus != "" {
		for i, item := range m.hits {
			if item.ID == focus {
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

func matchesFeature(item FeatureItem, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(item.ID + " " + item.Title + " " + item.Detail + " " + strings.Join(item.Selectors, " "))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func (m FeaturesModel) selected() (FeatureItem, bool) {
	if m.cursor < 0 || m.cursor >= len(m.hits) {
		return FeatureItem{}, false
	}
	return m.hits[m.cursor], true
}

func (m FeaturesModel) selectedID() string {
	item, ok := m.selected()
	if !ok {
		return ""
	}
	return item.ID
}

func (m *FeaturesModel) moveCursor(delta int) {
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

func (m *FeaturesModel) ensureVisible() {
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

func (m FeaturesModel) visibleRows() int {
	return max(4, max(16, m.height)-8)
}

func (m FeaturesModel) View() string {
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

func (m FeaturesModel) headerView(width int) string {
	enabled := 0
	for _, item := range m.all {
		if item.Enabled {
			enabled++
		}
	}
	line := styleTitle.Render("hop · features")
	line += "  " + styleChipOK.Render(fmt.Sprintf("%d on", enabled))
	line += "  " + styleChip.Render(fmt.Sprintf("%d total", len(m.all)))
	filter := styleMuted.Render("type to filter")
	if m.editing {
		filter = m.input.View()
	} else if m.query != "" {
		filter = styleQuery.Render("› " + m.query)
	}
	return clip(line, width) + "\n" + filter
}

func (m FeaturesModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("FEATURES  %d", len(m.hits)), width-4))}
	if len(m.hits) == 0 {
		content = append(content, styleMuted.Render("  no features"))
	}
	start := m.offset
	if start > len(m.hits) {
		start = len(m.hits)
	}
	for i := start; i < len(m.hits) && len(content) < rows+1; i++ {
		item := m.hits[i]
		box := "[ ]"
		boxStyle := styleDim
		if item.Enabled {
			box = "[x]"
			boxStyle = styleChipOK
		}
		nameWidth := max(12, width/2-4)
		line := boxStyle.Render(box) + " " + padRight(clip(item.ID, nameWidth), nameWidth)
		remaining := width - 4 - lipgloss.Width(line) - 2
		if remaining > 4 {
			detail := item.Detail
			if len(item.Selectors) > 0 {
				detail = "(" + strings.Join(item.Selectors, ", ") + ") " + detail
			}
			line += " " + styleDim.Render(clip(detail, remaining))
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
	if len(content) > rows {
		content = content[:rows]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(content, "\n"))
}

func (m FeaturesModel) previewView(width, height int) string {
	item, ok := m.selected()
	if !ok {
		return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a feature"))
	}
	state := styleErr.Render("disabled")
	if item.Enabled {
		state = styleOK.Render("enabled")
	}
	kind := "custom"
	if item.Builtin {
		kind = "builtin"
	}
	title := item.Title
	if title == "" {
		title = item.ID
	}
	lines := []string{
		styleTitle.Render(clip(title, max(16, width-4))),
		state,
		"",
		styleSection.Render("FEATURE"),
		styleMuted.Render("id        ") + dashTUI(item.ID),
		styleMuted.Render("type      ") + dashTUI(kind),
	}
	if len(item.Selectors) > 0 {
		lines = append(lines, styleMuted.Render("selectors ")+clip(strings.Join(item.Selectors, ", "), max(8, width-14)))
	}
	if item.Detail != "" {
		lines = append(lines, "", styleSection.Render("DETAIL"), styleMuted.Render(clip(item.Detail, max(16, width-4))))
	}
	lines = append(lines, "", styleDim.Render("space toggles · r reloads"))
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines, "\n"))
}

func (m FeaturesModel) footerView(width int) string {
	keys := [][2]string{
		{"space", "toggle"}, {"enter", "toggle"}, {"/", "filter"},
		{"r", "reload"}, {"?", "help"}, {"q", "quit"},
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

func (m FeaturesModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · features"),
		"",
		styleHelpKey.Render("↑↓ / j k") + styleDim.Render("     move selection"),
		styleHelpKey.Render("space / enter") + styleDim.Render(" toggle the selected source"),
		styleHelpKey.Render("/ or i") + styleDim.Render("      filter features"),
		styleHelpKey.Render("r") + styleDim.Render("           reload features"),
		styleHelpKey.Render("g / G") + styleDim.Render("       first / last"),
		styleHelpKey.Render("q") + styleDim.Render("           quit"),
		"",
		styleDim.Render("Disabling a feature hides it from the cockpit and blocks its commands without deleting its config."),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}
