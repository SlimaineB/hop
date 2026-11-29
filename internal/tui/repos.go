package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// RepoItem is one Git repository shown by the repository manager.
type RepoItem struct {
	Name     string
	Path     string
	Branch   string
	State    string
	Commit   string
	Subject  string
	Provider string
	WebURL   string
	Remote   string
}

// RepoOptions wires the repository manager to the CLI.
type RepoOptions struct {
	Items    []RepoItem
	Initial  string
	OpenURL  func(url string) error
	CopyText func(value string) error
	OpenPath func(path string) error
	Add      func(path string, root bool) error
	Remove   func(path string) error
	Reload   func() ([]RepoItem, error)
}

type repoForm struct {
	root  bool
	input textinput.Model
	err   string
}

func newRepoForm(root bool) *repoForm {
	input := textinput.New()
	input.Prompt = ""
	if root {
		input.Placeholder = "ex: ~/dev"
	} else {
		input.Placeholder = "ex: ~/dev/hop"
	}
	input.CharLimit = 500
	input.Width = 64
	input.Focus()
	input.CursorEnd()
	return &repoForm{root: root, input: input}
}

func (f *repoForm) resize(width int) {
	f.input.Width = max(24, min(90, width-24))
}

// ReposModel is the interactive repository manager.
type ReposModel struct {
	opts RepoOptions

	all   []RepoItem
	hits  []RepoItem
	query string
	input textinput.Model

	width  int
	height int

	cursor int
	offset int

	editing       bool
	help          bool
	form          *repoForm
	confirmDelete bool
	status        string
}

func NewRepos(opts RepoOptions) ReposModel {
	input := textinput.New()
	input.Placeholder = "filter repositories"
	input.Prompt = "› "
	input.CharLimit = 200
	input.Width = 64

	model := ReposModel{
		opts:   opts,
		all:    append([]RepoItem(nil), opts.Items...),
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

func (m ReposModel) Init() tea.Cmd {
	return nil
}

func (m ReposModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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

func (m ReposModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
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
		focus := m.selectedPath()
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
	case "enter", "o":
		return m, m.openCmd()
	case "O":
		return m, m.openPathCmd()
	case "y":
		return m, m.copyCmd()
	case "a":
		m.form = newRepoForm(false)
		m.form.resize(m.width)
		m.status = ""
	case "A":
		m.form = newRepoForm(true)
		m.form.resize(m.width)
		m.status = ""
	case "d":
		if _, ok := m.selected(); ok {
			m.confirmDelete = true
			m.status = ""
		}
	case "r":
		m.reload(m.selectedPath())
	case "esc":
		m.status = ""
	}
	return m, nil
}

func (m ReposModel) handleFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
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

func (m ReposModel) saveForm() (tea.Model, tea.Cmd) {
	form := m.form
	path := strings.TrimSpace(form.input.Value())
	if path == "" {
		form.err = "path is required"
		return m, nil
	}
	if m.opts.Add == nil {
		form.err = "adding repositories is not available"
		return m, nil
	}
	if err := m.opts.Add(path, form.root); err != nil {
		form.err = err.Error()
		return m, nil
	}
	m.form = nil
	if form.root {
		m.status = "added root " + path
	} else {
		m.status = "added repository " + path
	}
	m.reload(path)
	return m, nil
}

func (m ReposModel) deleteSelected() (tea.Model, tea.Cmd) {
	item, ok := m.selected()
	m.confirmDelete = false
	if !ok {
		return m, nil
	}
	if m.opts.Remove == nil {
		m.status = "remove is not available"
		return m, nil
	}
	if err := m.opts.Remove(item.Path); err != nil {
		m.status = "remove: " + err.Error()
		return m, nil
	}
	m.status = "removed " + item.Path
	m.reload("")
	return m, nil
}

func (m ReposModel) openCmd() tea.Cmd {
	item, ok := m.selected()
	if !ok {
		return nil
	}
	if item.WebURL != "" && m.opts.OpenURL != nil {
		open := m.opts.OpenURL
		url := item.WebURL
		return func() tea.Msg {
			if err := open(url); err != nil {
				return statusMsg{text: "open " + item.Name, err: err}
			}
			return statusMsg{text: "opened " + item.Name}
		}
	}
	return m.openPathCmd()
}

func (m ReposModel) openPathCmd() tea.Cmd {
	item, ok := m.selected()
	if !ok {
		return nil
	}
	if m.opts.OpenPath == nil {
		return func() tea.Msg {
			return statusMsg{text: "open " + item.Path, err: fmt.Errorf("opening folders is not available")}
		}
	}
	open := m.opts.OpenPath
	path := item.Path
	return func() tea.Msg {
		if err := open(path); err != nil {
			return statusMsg{text: "open " + path, err: err}
		}
		return statusMsg{text: "opened " + path}
	}
}

func (m ReposModel) copyCmd() tea.Cmd {
	item, ok := m.selected()
	if !ok {
		return nil
	}
	copyText := m.opts.CopyText
	return func() tea.Msg {
		if copyText == nil {
			return statusMsg{text: "copy " + item.Path, err: fmt.Errorf("copy is not available")}
		}
		if err := copyText(item.Path); err != nil {
			return statusMsg{text: "copy " + item.Path, err: err}
		}
		return statusMsg{text: "copied " + item.Path}
	}
}

func (m *ReposModel) reload(focus string) {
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

func (m *ReposModel) applyFilter(focus string) {
	terms := strings.Fields(strings.ToLower(m.query))
	m.hits = m.hits[:0]
	for _, item := range m.all {
		if matchesRepo(item, terms) {
			m.hits = append(m.hits, item)
		}
	}
	if focus != "" {
		for i, item := range m.hits {
			if item.Path == focus {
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

func matchesRepo(item RepoItem, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		item.Name, item.Path, item.Branch, item.Subject, item.Provider, item.Remote,
	}, " "))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func (m ReposModel) selected() (RepoItem, bool) {
	if m.cursor < 0 || m.cursor >= len(m.hits) {
		return RepoItem{}, false
	}
	return m.hits[m.cursor], true
}

func (m ReposModel) selectedPath() string {
	item, ok := m.selected()
	if !ok {
		return ""
	}
	return item.Path
}

func (m *ReposModel) moveCursor(delta int) {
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

func (m *ReposModel) ensureVisible() {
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

func (m ReposModel) visibleRows() int {
	return max(4, max(16, m.height)-8)
}

func (m ReposModel) View() string {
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
	bodyHeight := height - lipgloss.Height(header) - lipgloss.Height(footer) - 2
	if bodyHeight < 5 {
		bodyHeight = 5
	}
	body := m.listView(width, bodyHeight)
	return styleBox.Width(max(56, width-2)).Render(header + "\n" + body + "\n" + footer)
}

func (m ReposModel) headerView(width int) string {
	line := styleTitle.Render("hop · repositories")
	line += "  " + styleChip.Render(fmt.Sprintf("%d found", len(m.all)))
	filter := styleMuted.Render("type to filter")
	if m.editing {
		filter = m.input.View()
	} else if m.query != "" {
		filter = styleQuery.Render("› " + m.query)
	}
	return clip(line, width) + "\n" + filter
}

func (m ReposModel) listView(width, height int) string {
	content := make([]string, 0, height)
	if len(m.hits) == 0 {
		content = append(content, styleMuted.Render("  no repositories found"))
		content = append(content, styleDim.Render("  press a to add a repository path, A to add a scan root"))
	}
	start := m.offset
	if start > len(m.hits)-1 {
		start = max(0, len(m.hits)-1)
	}
	end := min(len(m.hits), start+height)
	for i := start; i < end; i++ {
		item := m.hits[i]
		marker := "  "
		if i == m.cursor {
			marker = styleCursor.Render("› ")
		}
		name := item.Name
		if i == m.cursor {
			name = styleSelected.Render(" " + name + " ")
		}
		state := item.State
		if state == "" {
			state = "clean"
		}
		line := marker + name + "  " + styleDim.Render(clip(item.Path, max(16, width-40)))
		meta := []string{}
		if item.Branch != "" {
			meta = append(meta, item.Branch)
		}
		if state != "" {
			meta = append(meta, state)
		}
		if item.Commit != "" {
			meta = append(meta, item.Commit)
		}
		if item.Provider != "" {
			meta = append(meta, item.Provider)
		}
		content = append(content, clip(line, width))
		if len(meta) > 0 {
			content = append(content, "  "+styleDim.Render(clip(strings.Join(meta, " · ")+"  "+item.Subject, width-2)))
		}
	}
	for len(content) < height {
		content = append(content, "")
	}
	if len(content) > height {
		content = content[:height]
	}
	return strings.Join(content, "\n")
}

func (m ReposModel) footerView(width int) string {
	keys := [][2]string{
		{"enter", "open"}, {"y", "copy"}, {"a", "add repo"}, {"A", "add root"},
		{"d", "remove"}, {"/", "filter"}, {"r", "reload"}, {"?", "help"}, {"q", "quit"},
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
			footer += "\n" + clip(styleWarn.Render("remove "+item.Path+" from config? y/enter confirm · n/esc cancel"), width)
		}
	}
	return footer
}

func (m ReposModel) formView() string {
	width := max(56, m.width)
	title := "add repository"
	if m.form.root {
		title = "add scan root"
	}
	lines := []string{styleTitle.Render("hop · " + title), ""}
	lines = append(lines, styleLabel.Render("path"))
	lines = append(lines, m.form.input.View())
	if m.form.root {
		lines = append(lines, "", styleDim.Render("hop scans this directory for Git repositories"))
	} else {
		lines = append(lines, "", styleDim.Render("the directory must contain a .git entry"))
	}
	if m.form.err != "" {
		lines = append(lines, "", styleErr.Render(m.form.err))
	}
	lines = append(lines, "", styleDim.Render("enter save · esc cancel"))
	return styleBoxActive.Width(max(48, width-2)).Render(strings.Join(lines, "\n"))
}

func (m ReposModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · repositories"),
		"",
		styleHelpKey.Render("↑↓ / j k") + styleDim.Render("     move selection"),
		styleHelpKey.Render("enter / o") + styleDim.Render("   open the repository web page or folder"),
		styleHelpKey.Render("O") + styleDim.Render("           open the repository folder"),
		styleHelpKey.Render("y") + styleDim.Render("           copy the repository path"),
		styleHelpKey.Render("a") + styleDim.Render("           add a repository path"),
		styleHelpKey.Render("A") + styleDim.Render("           add a scan root"),
		styleHelpKey.Render("d") + styleDim.Render("           remove the selected repository or its root"),
		styleHelpKey.Render("/ or i") + styleDim.Render("      filter repositories"),
		styleHelpKey.Render("r") + styleDim.Render("           reload repositories"),
		styleHelpKey.Render("q") + styleDim.Render("           quit"),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}
