package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// HopContextItem is one hop context shown by the context manager.
type HopContextItem struct {
	Name    string
	Path    string
	Default bool
	Active  bool
}

// HopContextOptions wires the context manager to the config layer.
type HopContextOptions struct {
	Items   []HopContextItem
	Default string
	Active  string

	Use    func(name string) error
	Create func(name string) error
	Rename func(oldName, newName string) error
	Delete func(name string) error
	Reload func() (items []HopContextItem, defaultName, activeName string, err error)
}

type hopContextForm struct {
	original string
	input    textinput.Model
	err      string
}

func newHopContextForm(item *HopContextItem) *hopContextForm {
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = "ex: work"
	input.CharLimit = 80
	input.Width = 48
	if item != nil {
		input.SetValue(item.Name)
	}
	input.Focus()
	input.CursorEnd()
	form := &hopContextForm{input: input}
	if item != nil {
		form.original = item.Name
	}
	return form
}

func (f *hopContextForm) resize(width int) {
	f.input.Width = max(24, min(72, width-24))
}

type hopContextEditedMsg struct {
	name string
	err  error
}

// HopContextsModel is the interactive hop context manager.
type HopContextsModel struct {
	opts HopContextOptions

	all   []HopContextItem
	hits  []HopContextItem
	query string
	input textinput.Model

	width  int
	height int

	cursor int
	offset int

	editing       bool
	help          bool
	form          *hopContextForm
	confirmDelete bool
	status        string
}

func NewHopContexts(opts HopContextOptions) HopContextsModel {
	input := textinput.New()
	input.Placeholder = "filter hop contexts"
	input.Prompt = "› "
	input.CharLimit = 200
	input.Width = 64

	model := HopContextsModel{
		opts:   opts,
		all:    append([]HopContextItem(nil), opts.Items...),
		input:  input,
		width:  100,
		height: 28,
	}
	model.applyFilter("")
	return model
}

func (m HopContextsModel) Init() tea.Cmd {
	return nil
}

func (m HopContextsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(24, min(80, m.width-16))
		if m.form != nil {
			m.form.resize(m.width)
		}
		m.ensureVisible()
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case hopContextEditedMsg:
		if msg.err != nil {
			m.status = "edit " + msg.name + ": " + msg.err.Error()
		} else {
			m.status = "edited " + msg.name
		}
		m.reload(msg.name)
		return m, nil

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

func (m HopContextsModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.form != nil {
		return m.handleFormKey(msg)
	}
	if m.help {
		switch key {
		case "esc", "?", "q", "enter":
			m.help = false
		}
		return m, nil
	}
	if m.confirmDelete {
		switch key {
		case "y", "enter":
			return m.deleteSelected()
		case "n", "esc":
			m.confirmDelete = false
			m.status = ""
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
		focus := m.selectedName()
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
	case "enter", "u":
		return m.useSelected()
	case "a":
		m.form = newHopContextForm(nil)
		m.form.resize(m.width)
		m.status = ""
	case "e":
		if item, ok := m.selected(); ok {
			if item.Name == "default" {
				m.status = "the default context is the base config; rename the file instead"
				return m, nil
			}
			m.form = newHopContextForm(&item)
			m.form.resize(m.width)
			m.status = ""
		}
	case "E":
		return m, m.editFileCmd()
	case "d":
		if item, ok := m.selected(); ok {
			if item.Name == "default" {
				m.status = "the default context is the base config; remove the file instead"
				return m, nil
			}
			m.confirmDelete = true
			m.status = ""
		}
	case "r":
		m.reload(m.selectedName())
	case "esc":
		m.status = ""
	}
	return m, nil
}

func (m HopContextsModel) handleFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.form = nil
		m.status = ""
		return m, nil
	case "enter":
		return m.saveForm()
	}
	var cmd tea.Cmd
	m.form.input, cmd = m.form.input.Update(msg)
	m.form.err = ""
	return m, cmd
}

func (m HopContextsModel) saveForm() (tea.Model, tea.Cmd) {
	form := m.form
	name := strings.TrimSpace(form.input.Value())
	if name == "" {
		form.err = "hop context name is required"
		return m, nil
	}
	var err error
	if form.original == "" {
		if m.opts.Create == nil {
			form.err = "creating a hop context is not available"
			return m, nil
		}
		err = m.opts.Create(name)
	} else {
		if m.opts.Rename == nil {
			form.err = "renaming a hop context is not available"
			return m, nil
		}
		err = m.opts.Rename(form.original, name)
	}
	if err != nil {
		form.err = err.Error()
		return m, nil
	}
	m.form = nil
	if form.original == "" {
		m.status = "added " + name
	} else {
		m.status = "renamed " + form.original + " to " + name
	}
	m.reload(name)
	return m, nil
}

func (m HopContextsModel) useSelected() (tea.Model, tea.Cmd) {
	item, ok := m.selected()
	if !ok {
		return m, nil
	}
	if m.opts.Use == nil {
		m.status = "selecting a hop context is not available"
		return m, nil
	}
	if err := m.opts.Use(item.Name); err != nil {
		m.status = "use: " + err.Error()
		return m, nil
	}
	m.status = "hop context: " + item.Name
	m.reload(item.Name)
	return m, nil
}

func (m HopContextsModel) deleteSelected() (tea.Model, tea.Cmd) {
	item, ok := m.selected()
	m.confirmDelete = false
	if !ok {
		return m, nil
	}
	if m.opts.Delete == nil {
		m.status = "delete is not available"
		return m, nil
	}
	if err := m.opts.Delete(item.Name); err != nil {
		m.status = "delete: " + err.Error()
		return m, nil
	}
	m.status = "deleted " + item.Name
	m.reload("")
	return m, nil
}

func hopContextEditPath(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return path
	}
	preferred := filepath.Join(path, "config.yaml")
	if _, err := os.Stat(preferred); err == nil {
		return preferred
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return path
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext == ".yaml" || ext == ".yml" {
			return filepath.Join(path, entry.Name())
		}
	}
	return path
}

func (m HopContextsModel) editFileCmd() tea.Cmd {
	item, ok := m.selected()
	if !ok {
		return nil
	}
	editor := strings.TrimSpace(os.Getenv("EDITOR"))
	if editor == "" {
		editor = strings.TrimSpace(os.Getenv("VISUAL"))
	}
	if editor == "" {
		editor = "vi"
	}
	parts := strings.Fields(editor)
	if len(parts) == 0 {
		parts = []string{"vi"}
	}
	args := append(append([]string(nil), parts[1:]...), hopContextEditPath(item.Path))
	command := exec.Command(parts[0], args...)
	name := item.Name
	return tea.ExecProcess(command, func(err error) tea.Msg {
		return hopContextEditedMsg{name: name, err: err}
	})
}

func (m *HopContextsModel) reload(focus string) {
	if m.opts.Reload == nil {
		m.applyFilter(focus)
		return
	}
	items, defaultName, activeName, err := m.opts.Reload()
	if err != nil {
		m.status = "reload: " + err.Error()
		m.applyFilter(focus)
		return
	}
	m.all = items
	m.opts.Default = defaultName
	m.opts.Active = activeName
	m.applyFilter(focus)
}

func (m *HopContextsModel) applyFilter(focus string) {
	terms := strings.Fields(strings.ToLower(m.query))
	m.hits = m.hits[:0]
	for _, item := range m.all {
		if matchesHopContext(item, terms) {
			m.hits = append(m.hits, item)
		}
	}
	if focus != "" {
		for i, item := range m.hits {
			if item.Name == focus {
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

func matchesHopContext(item HopContextItem, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(item.Name + " " + item.Path)
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func (m HopContextsModel) selected() (HopContextItem, bool) {
	if m.cursor < 0 || m.cursor >= len(m.hits) {
		return HopContextItem{}, false
	}
	return m.hits[m.cursor], true
}

func (m HopContextsModel) selectedName() string {
	item, ok := m.selected()
	if !ok {
		return ""
	}
	return item.Name
}

func (m *HopContextsModel) moveCursor(delta int) {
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

func (m *HopContextsModel) ensureVisible() {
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

func (m HopContextsModel) visibleRows() int {
	return max(4, max(16, m.height)-8)
}

func (m HopContextsModel) View() string {
	if m.form != nil {
		return m.formView()
	}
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

func (m HopContextsModel) headerView(width int) string {
	line := styleTitle.Render("hop · contexts")
	if m.opts.Default != "" {
		line += "  " + styleChipInfo.Render("default "+m.opts.Default)
	}
	if m.opts.Active != "" {
		line += "  " + styleChipOK.Render("active "+m.opts.Active)
	}
	filter := styleMuted.Render("type to filter")
	if m.editing {
		filter = m.input.View()
	} else if m.query != "" {
		filter = styleQuery.Render("› " + m.query)
	}
	return clip(line, width) + "\n" + filter
}

func (m HopContextsModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("HOP CONTEXTS  %d", len(m.hits)), width-4))}
	if len(m.hits) == 0 {
		content = append(content, styleMuted.Render("  no hop contexts"))
	}
	start := m.offset
	if start > len(m.hits) {
		start = len(m.hits)
	}
	for i := start; i < len(m.hits) && len(content) < rows+1; i++ {
		item := m.hits[i]
		badge := styleDim.Render("●")
		meta := item.Path
		if item.Active {
			badge = styleOK.Render("●")
			meta = "active · " + meta
		}
		if item.Default {
			meta = "default · " + meta
		}
		nameWidth := max(10, width/2-4)
		line := badge + " " + padRight(clip(item.Name, nameWidth), nameWidth)
		remaining := width - 4 - lipgloss.Width(line) - 2
		if remaining > 4 && meta != "" {
			line += " " + styleMuted.Render(clip(meta, remaining))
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

func (m HopContextsModel) previewView(width, height int) string {
	item, ok := m.selected()
	if !ok {
		return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a hop context"))
	}
	kind := "hop context"
	if item.Default {
		kind = "default hop context"
	}
	lines := []string{
		styleTitle.Render(clip(item.Name, max(16, width-4))),
		styleMuted.Render(kind),
		"",
		styleSection.Render("CONTEXT"),
		styleMuted.Render("name     ") + dashTUI(item.Name),
		styleMuted.Render("path     ") + clip(dashTUI(item.Path), max(8, width-13)),
	}
	state := "inactive"
	if item.Active {
		state = "active"
	}
	lines = append(lines, styleMuted.Render("state    ")+dashTUI(state))
	lines = append(lines, "", styleDim.Render("enter uses · e renames · E edits file · d deletes"))
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines, "\n"))
}

func (m HopContextsModel) footerView(width int) string {
	keys := [][2]string{
		{"enter", "use"}, {"a", "add"}, {"e", "rename"}, {"E", "edit file"},
		{"d", "delete"}, {"/", "filter"}, {"r", "reload"}, {"?", "help"}, {"q", "quit"},
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	footer := styleDim.Render(strings.Repeat("─", max(1, width))) + "\n" + clip(strings.Join(parts, "  "), width)
	if m.status != "" {
		footer += "\n" + clip(styleMuted.Render(m.status), width)
	} else if m.confirmDelete {
		if item, ok := m.selected(); ok {
			footer += "\n" + clip(styleWarn.Render("delete "+item.Name+"? y/enter confirm · n/esc cancel"), width)
		}
	}
	return footer
}

func (m HopContextsModel) formView() string {
	width := max(56, m.width)
	title := "add hop context"
	if m.form.original != "" {
		title = "rename hop context"
	}
	lines := []string{styleTitle.Render("hop · " + title), ""}
	lines = append(lines, formFieldLabel("name", true, true))
	lines = append(lines, m.form.input.View())
	if m.form.original != "" {
		lines = append(lines, "", styleDim.Render("renaming "+m.form.original))
	}
	if m.form.err != "" {
		lines = append(lines, "", styleErr.Render(m.form.err))
	}
	lines = append(lines, "", styleDim.Render(formSubmitHint(1, false, "save")))
	return styleBoxActive.Width(max(48, width-2)).Render(strings.Join(lines, "\n"))
}

func (m HopContextsModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · contexts"),
		"",
		styleHelpKey.Render("↑↓ / j k") + styleDim.Render("     move selection"),
		styleHelpKey.Render("enter / u") + styleDim.Render("   use the selected hop context"),
		styleHelpKey.Render("a") + styleDim.Render("           add a hop context"),
		styleHelpKey.Render("e") + styleDim.Render("           rename the selected hop context"),
		styleHelpKey.Render("E") + styleDim.Render("           edit the context config in $EDITOR"),
		styleHelpKey.Render("d") + styleDim.Render("           delete the selected hop context"),
		styleHelpKey.Render("/ or i") + styleDim.Render("      filter contexts"),
		styleHelpKey.Render("r") + styleDim.Render("           reload contexts"),
		styleHelpKey.Render("g / G") + styleDim.Render("       first / last"),
		styleHelpKey.Render("q") + styleDim.Render("           quit"),
		"",
		styleDim.Render("Contexts are YAML files next to the base config; the base config is the \"default\" context."),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}
