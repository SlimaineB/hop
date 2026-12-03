package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SlimaineB/hop/internal/config"
)

// RepoItem is one local repository, remote project or remote group shown by the manager.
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

	RemoteProject bool
	Group         bool
	CloneURL      string
	LocalPath     string
	ClonePath     string
	Language      string
	CodeLines     int
}

// RepoOptions wires the repository manager to the CLI.
type RepoOptions struct {
	Items         []RepoItem
	Initial       string
	RemoteEnabled bool
	OpenURL       func(url string) error
	CopyText      func(value string) error
	OpenPath      func(path string) error
	Add           func(path string, root bool) error
	Remove        func(path string) error
	Reload        func() ([]RepoItem, error)
	Clone         func(item RepoItem, dest string) error
	LoadGroup     func(item RepoItem) ([]RepoItem, error)
	RemoteSearch  func(query string) ([]RepoItem, error)
	SaveProvider  func(name string, provider config.ProviderConfig) error
}

type repoCloneMsg struct {
	item RepoItem
	dest string
	err  error
}

type repoGroupMsg struct {
	group RepoItem
	items []RepoItem
	err   error
}

type repoRemoteMsg struct {
	query string
	items []RepoItem
	err   error
}

type repoForm struct {
	mode   string
	labels []string
	inputs []textinput.Model
	focus  int
	err    string
	target RepoItem
}

func newRepoForm(mode string, target RepoItem) *repoForm {
	form := &repoForm{mode: mode, target: target}
	switch mode {
	case "root":
		form.labels = []string{"path"}
		form.inputs = []textinput.Model{repoInput("ex: ~/dev", "")}
	case "clone":
		form.labels = []string{"destination"}
		form.inputs = []textinput.Model{repoInput("ex: ~/dev/group/project", target.ClonePath)}
	case "provider":
		form.labels = []string{"name", "type", "base URL", "token env", "groups"}
		form.inputs = []textinput.Model{
			repoInput("github", ""),
			repoInput("github, gitlab, bitbucket…", ""),
			repoInput("https://github.com", ""),
			repoInput("GITHUB_TOKEN", ""),
			repoInput("org or workspace, …", ""),
		}
	default:
		form.mode = "repo"
		form.labels = []string{"path"}
		form.inputs = []textinput.Model{repoInput("ex: ~/dev/hop", "")}
	}
	form.focusInput(0)
	return form
}

func repoInput(placeholder, value string) textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = placeholder
	input.CharLimit = 500
	input.Width = 64
	input.SetValue(value)
	input.CursorEnd()
	return input
}

func (f *repoForm) focusInput(index int) {
	if len(f.inputs) == 0 {
		return
	}
	if index < 0 {
		index = len(f.inputs) - 1
	}
	if index >= len(f.inputs) {
		index = 0
	}
	for i := range f.inputs {
		if i == index {
			f.inputs[i].Focus()
			f.inputs[i].CursorEnd()
		} else {
			f.inputs[i].Blur()
		}
	}
	f.focus = index
}

func (f *repoForm) resize(width int) {
	for i := range f.inputs {
		f.inputs[i].Width = max(24, min(90, width-24))
	}
}

func (f *repoForm) values() []string {
	out := make([]string, len(f.inputs))
	for i := range f.inputs {
		out[i] = strings.TrimSpace(f.inputs[i].Value())
	}
	return out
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
	input.Placeholder = "filter git repos"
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

	case repoCloneMsg:
		if msg.err != nil {
			m.status = "clone " + msg.item.Name + ": " + msg.err.Error()
			return m, nil
		}
		m.status = "cloned " + msg.item.Name + " → " + msg.dest
		m.reload(msg.item.Path)
		return m, nil

	case repoGroupMsg:
		if msg.err != nil {
			m.status = "group " + msg.group.Name + ": " + msg.err.Error()
			return m, nil
		}
		m.mergeRemoteAppend(msg.items)
		m.status = fmt.Sprintf("%d projects in %s", len(msg.items), msg.group.Name)
		m.applyFilter("")
		return m, nil

	case repoRemoteMsg:
		if msg.err != nil {
			m.status = "remote search: " + msg.err.Error()
			return m, nil
		}
		m.mergeRemote(msg.items)
		m.status = fmt.Sprintf("%d remote entries", len(msg.items))
		m.applyFilter("")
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
		return m.openSelected()
	case "O":
		return m, m.openPathCmd()
	case "y":
		return m, m.copyCmd()
	case "c":
		return m.cloneSelected()
	case "R":
		return m.remoteSearch()
	case "P":
		m.form = newRepoForm("provider", RepoItem{})
		m.form.resize(m.width)
		m.status = ""
	case "a":
		m.form = newRepoForm("repo", RepoItem{})
		m.form.resize(m.width)
		m.status = ""
	case "A":
		m.form = newRepoForm("root", RepoItem{})
		m.form.resize(m.width)
		m.status = ""
	case "d":
		if item, ok := m.selected(); ok {
			if item.RemoteProject || item.Group {
				m.status = "remote entries are not stored as git roots"
				return m, nil
			}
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
	case "tab", "down":
		m.form.focusInput(m.form.focus + 1)
		return m, nil
	case "shift+tab", "up":
		m.form.focusInput(m.form.focus - 1)
		return m, nil
	case "enter":
		return m.saveForm()
	}
	var cmd tea.Cmd
	index := m.form.focus
	m.form.inputs[index], cmd = m.form.inputs[index].Update(msg)
	m.form.err = ""
	return m, cmd
}

func (m ReposModel) saveForm() (tea.Model, tea.Cmd) {
	form := m.form
	values := form.values()
	switch form.mode {
	case "clone":
		return m.submitClone(form, values)
	case "provider":
		return m.submitProvider(form, values)
	default:
		return m.submitRepo(form, values)
	}
}

func (m ReposModel) submitRepo(form *repoForm, values []string) (tea.Model, tea.Cmd) {
	path := values[0]
	if path == "" {
		form.err = "path is required"
		return m, nil
	}
	if m.opts.Add == nil {
		form.err = "adding git repos is not available"
		return m, nil
	}
	if err := m.opts.Add(path, form.mode == "root"); err != nil {
		form.err = err.Error()
		return m, nil
	}
	m.form = nil
	if form.mode == "root" {
		m.status = "added root " + path
	} else {
		m.status = "added git repo " + path
	}
	m.reload(path)
	return m, nil
}

func (m ReposModel) submitClone(form *repoForm, values []string) (tea.Model, tea.Cmd) {
	dest := values[0]
	if dest == "" {
		form.err = "destination is required"
		return m, nil
	}
	if m.opts.Clone == nil {
		form.err = "cloning is not available"
		return m, nil
	}
	item := form.target
	if item.CloneURL == "" {
		form.err = "this project has no clone URL"
		return m, nil
	}
	m.form = nil
	m.status = "cloning " + item.Name + "…"
	clone := m.opts.Clone
	return m, func() tea.Msg {
		return repoCloneMsg{item: item, dest: dest, err: clone(item, dest)}
	}
}

func (m ReposModel) submitProvider(form *repoForm, values []string) (tea.Model, tea.Cmd) {
	name := strings.TrimSpace(values[0])
	if name == "" {
		form.err = "name is required"
		return m, nil
	}
	if m.opts.SaveProvider == nil {
		form.err = "saving providers is not available"
		return m, nil
	}
	providerType := strings.ToLower(strings.TrimSpace(values[1]))
	if providerType == "" {
		lower := strings.ToLower(name + " " + values[2])
		switch {
		case strings.Contains(lower, "gitlab"):
			providerType = "gitlab"
		case strings.Contains(lower, "github"):
			providerType = "github"
		case strings.Contains(lower, "bitbucket"):
			providerType = "bitbucket"
		}
	}
	provider := config.ProviderConfig{
		Type:     providerType,
		BaseURL:  strings.TrimSpace(values[2]),
		TokenEnv: strings.TrimSpace(values[3]),
		Groups:   splitRepoList(values[4]),
	}
	if err := m.opts.SaveProvider(name, provider); err != nil {
		form.err = err.Error()
		return m, nil
	}
	m.form = nil
	m.status = "saved provider " + name
	m.reload("")
	return m, nil
}

func splitRepoList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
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

func (m ReposModel) openSelected() (tea.Model, tea.Cmd) {
	item, ok := m.selected()
	if !ok {
		return m, nil
	}
	if item.Group {
		return m.loadGroup(item)
	}
	return m, m.openCmd()
}

func (m ReposModel) loadGroup(item RepoItem) (tea.Model, tea.Cmd) {
	if m.opts.LoadGroup == nil {
		m.status = "loading groups is not available"
		return m, nil
	}
	load := m.opts.LoadGroup
	m.status = "loading " + item.Name + "…"
	return m, func() tea.Msg {
		items, err := load(item)
		return repoGroupMsg{group: item, items: items, err: err}
	}
}

func (m ReposModel) cloneSelected() (tea.Model, tea.Cmd) {
	item, ok := m.selected()
	if !ok {
		return m, nil
	}
	if item.Group {
		m.status = "select a project inside " + item.Name + " to clone"
		return m, nil
	}
	if !item.RemoteProject && item.Remote == "" {
		m.status = item.Name + " is already local"
		return m, nil
	}
	if item.LocalPath != "" {
		m.status = item.Name + " is already cloned at " + item.LocalPath
		return m, nil
	}
	if item.CloneURL == "" {
		m.status = item.Name + " has no clone URL"
		return m, nil
	}
	m.form = newRepoForm("clone", item)
	m.form.resize(m.width)
	m.status = ""
	return m, nil
}

func (m ReposModel) remoteSearch() (tea.Model, tea.Cmd) {
	if m.opts.RemoteSearch == nil {
		m.status = "remote search is not configured"
		return m, nil
	}
	search := m.opts.RemoteSearch
	query := m.query
	m.status = "searching remote…"
	return m, func() tea.Msg {
		items, err := search(query)
		return repoRemoteMsg{query: query, items: items, err: err}
	}
}

func (m *ReposModel) mergeRemote(items []RepoItem) {
	kept := make([]RepoItem, 0, len(m.all))
	for _, item := range m.all {
		if item.RemoteProject || item.Group {
			continue
		}
		kept = append(kept, item)
	}
	m.all = append(kept, items...)
	m.noteRemote(items)
}

func (m *ReposModel) mergeRemoteAppend(items []RepoItem) {
	seen := map[string]bool{}
	for _, item := range m.all {
		seen[repoItemKey(item)] = true
	}
	for _, item := range items {
		key := repoItemKey(item)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		m.all = append(m.all, item)
	}
	m.noteRemote(items)
}

func (m *ReposModel) noteRemote(items []RepoItem) {
	for _, item := range items {
		if item.RemoteProject || item.Group {
			m.opts.RemoteEnabled = true
			return
		}
	}
}

func repoItemKey(item RepoItem) string {
	if item.Group {
		return "group:" + item.Path
	}
	if item.RemoteProject {
		if item.WebURL != "" {
			return "remote:" + item.WebURL
		}
		return "remote:" + item.Path
	}
	return "local:" + item.Path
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
	path := item.LocalPath
	if path == "" {
		path = item.Path
	}
	if item.RemoteProject && item.LocalPath == "" {
		return func() tea.Msg {
			return statusMsg{text: item.Name, err: fmt.Errorf("not cloned yet; press c to clone it")}
		}
	}
	open := m.opts.OpenPath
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
	value := item.Path
	if item.RemoteProject {
		if item.LocalPath != "" {
			value = item.LocalPath
		} else if item.CloneURL != "" {
			value = item.CloneURL
		}
	}
	copyText := m.opts.CopyText
	return func() tea.Msg {
		if copyText == nil {
			return statusMsg{text: "copy " + value, err: fmt.Errorf("copy is not available")}
		}
		if err := copyText(value); err != nil {
			return statusMsg{text: "copy " + value, err: err}
		}
		return statusMsg{text: "copied " + value}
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
	m.noteRemote(items)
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
		item.LocalPath, item.CloneURL,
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

func (m ReposModel) headerView(width int) string {
	line := styleTitle.Render("hop · git")
	local, remote := 0, 0
	for _, item := range m.hits {
		if item.RemoteProject || item.Group {
			remote++
		} else {
			local++
		}
	}
	line += "  " + styleChip.Render(fmt.Sprintf("%d local", local))
	if remote > 0 {
		line += " " + styleChip.Render(fmt.Sprintf("%d remote", remote))
	}
	filter := styleMuted.Render("type to filter")
	if m.editing {
		filter = m.input.View()
	} else if m.query != "" {
		filter = styleQuery.Render("› " + m.query)
	}
	return clip(line, width) + "\n" + filter
}

func (m ReposModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("REPOSITORIES  %d", len(m.hits)), width-4))}
	if len(m.hits) == 0 {
		content = append(content, styleMuted.Render("  no git repos found"))
		hint := "  press a to add a git repo, A to add a scan root"
		if m.opts.RemoteEnabled {
			hint += ", R to search remote"
		}
		hint += ", P to add a provider"
		content = append(content, styleDim.Render(clip(hint, width-4)))
	}
	offset := m.offset
	if offset > len(m.hits) {
		offset = len(m.hits)
	}
	for i := offset; i < len(m.hits) && len(content) < rows+1; i++ {
		item := m.hits[i]
		badge := styleDim.Render("●")
		meta := ""
		switch {
		case item.Group:
			badge = styleQuery.Render("▸")
			meta = "group"
		case item.RemoteProject && item.LocalPath != "":
			badge = styleOK.Render("✓")
			meta = "cloned · " + item.LocalPath
		case item.RemoteProject:
			badge = styleQuery.Render("↗")
			meta = "not cloned · " + item.ClonePath
		case item.Branch != "":
			meta = item.Branch
		case item.State != "":
			meta = item.State
		}
		if item.Provider != "" && (item.RemoteProject || item.Group) {
			meta += " · " + item.Provider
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
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(content, "\n"))
}

func (m ReposModel) previewView(width, height int) string {
	item, ok := m.selected()
	if !ok {
		return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a repository"))
	}
	kind := "local repository"
	switch {
	case item.Group:
		kind = "remote group"
	case item.RemoteProject && item.LocalPath != "":
		kind = "remote project · cloned locally"
	case item.RemoteProject:
		kind = "remote project"
	}
	lines := []string{
		styleTitle.Render(item.Name),
		styleMuted.Render(kind),
		"",
	}
	switch {
	case item.Group:
		lines = append(lines,
			styleSection.Render("GROUP"),
			styleMuted.Render("path    ")+dashTUI(item.Path),
			styleMuted.Render("web     ")+dashTUI(item.WebURL),
			styleMuted.Render("provider ")+dashTUI(item.Provider),
			"",
			styleDim.Render("enter expands the group into projects"),
		)
	case item.RemoteProject:
		status := "not cloned"
		path := item.ClonePath
		if item.LocalPath != "" {
			status = "cloned"
			path = item.LocalPath
		}
		lines = append(lines,
			styleSection.Render("REMOTE"),
			styleMuted.Render("project ")+dashTUI(item.Path),
			styleMuted.Render("status  ")+dashTUI(status),
			styleMuted.Render("path    ")+dashTUI(path),
			styleMuted.Render("web     ")+dashTUI(item.WebURL),
			styleMuted.Render("clone   ")+dashTUI(item.CloneURL),
			styleMuted.Render("branch  ")+dashTUI(item.Branch),
			styleMuted.Render("provider ")+dashTUI(item.Provider),
		)
		if item.LocalPath != "" {
			lines = append(lines, "", styleDim.Render("enter opens · y copies the local path · O opens the folder"))
		} else {
			lines = append(lines, "", styleDim.Render("enter opens · c clones to "+path+" · y copies the clone URL"))
		}
	default:
		lines = append(lines,
			styleSection.Render("LOCAL"),
			styleMuted.Render("path     ")+dashTUI(item.Path),
			styleMuted.Render("branch   ")+dashTUI(item.Branch),
			styleMuted.Render("state    ")+dashTUI(item.State),
			styleMuted.Render("commit   ")+dashTUI(item.Commit),
			styleMuted.Render("language ")+dashTUI(item.Language),
			styleMuted.Render("loc      ")+dashTUI(fmt.Sprintf("%d", item.CodeLines)),
		)
		if item.Subject != "" {
			lines = append(lines, styleMuted.Render("subject ")+clip(item.Subject, max(8, width-12)))
		}
		if item.WebURL != "" {
			lines = append(lines, styleMuted.Render("web     ")+clip(item.WebURL, max(8, width-12)))
		}
		if item.Remote != "" {
			lines = append(lines, styleMuted.Render("remote  ")+clip(item.Remote, max(8, width-12)))
		}
		lines = append(lines, "", styleDim.Render("enter opens · y copies · O opens the folder · c clones"))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines, "\n"))
}

func (m ReposModel) footerView(width int) string {
	keys := [][2]string{
		{"enter", "open"}, {"c", "clone"}, {"y", "copy"}, {"a", "add git"},
		{"A", "add root"}, {"d", "remove"}, {"/", "filter"}, {"R", "remote"},
		{"P", "provider"}, {"r", "reload"}, {"?", "help"}, {"q", "quit"},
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
	title := "add git repo"
	hint := "the directory must contain a .git entry"
	switch m.form.mode {
	case "root":
		title = "add scan root"
		hint = "hop scans this directory for Git repos"
	case "clone":
		title = "clone " + m.form.target.Name
		hint = "empty directory; the clone URL is " + m.form.target.CloneURL
	case "provider":
		title = "add provider"
		hint = "any provider; gitlab, github or bitbucket enables remote project search"
	}
	lines := []string{styleTitle.Render("hop · " + title), ""}
	for i := range m.form.inputs {
		lines = append(lines, formFieldLabel(m.form.labels[i], i == 0, i == m.form.focus))
		lines = append(lines, m.form.inputs[i].View())
	}
	lines = append(lines, "", styleDim.Render(hint))
	if m.form.err != "" {
		lines = append(lines, "", styleErr.Render(m.form.err))
	}
	lines = append(lines, "", styleDim.Render(formSubmitHint(len(m.form.inputs), false, "save")))
	return styleBoxActive.Width(max(48, width-2)).Render(strings.Join(lines, "\n"))
}

func (m ReposModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · git"),
		"",
		styleHelpKey.Render("↑↓ / j k") + styleDim.Render("     move selection"),
		styleHelpKey.Render("enter / o") + styleDim.Render("   open a repo, or expand a remote group"),
		styleHelpKey.Render("O") + styleDim.Render("           open the local folder"),
		styleHelpKey.Render("y") + styleDim.Render("           copy the local path or clone URL"),
		styleHelpKey.Render("c") + styleDim.Render("           clone the selected remote project"),
		styleHelpKey.Render("R") + styleDim.Render("           search remote projects for the current filter"),
		styleHelpKey.Render("P") + styleDim.Render("           add a provider (GitLab, GitHub, Bitbucket, Jira, …)"),
		styleHelpKey.Render("a") + styleDim.Render("           add a git repo path"),
		styleHelpKey.Render("A") + styleDim.Render("           add a scan root"),
		styleHelpKey.Render("d") + styleDim.Render("           remove a local git repo or its root"),
		styleHelpKey.Render("/ or i") + styleDim.Render("      filter local and remote repos"),
		styleHelpKey.Render("r") + styleDim.Render("           reload local and remote repos"),
		styleHelpKey.Render("q") + styleDim.Render("           quit"),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}
