package tui

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SlimaineB/hop/internal/config"
)

var loginFieldLabels = []string{"name", "title", "command", "description", "tags"}

// LoginOptions wires the login TUI to the config store.
type LoginOptions struct {
	Services   []config.LoginConfig
	Configured map[string]bool
	Save       func(config.LoginConfig) error
	Remove     func(string) error
	Reload     func() ([]config.LoginConfig, map[string]bool, error)
	Run        func(config.LoginConfig) error
}

type loginForm struct {
	originalName string
	inputs       []textinput.Model
	focus        int
	err          string
}

func newLoginForm(service *config.LoginConfig) *loginForm {
	values := []string{"", "", "", "", ""}
	if service != nil {
		values[0] = service.Name
		values[1] = service.Title
		values[2] = service.Command
		values[3] = service.Description
		values[4] = strings.Join(service.Tags, ", ")
	}
	limits := []int{80, 120, 500, 240, 200}
	placeholders := []string{
		"ex: gitlab",
		"ex: GitLab",
		"ex: glab auth login",
		"ex: GitLab CLI login",
		"ex: git, ci",
	}
	inputs := make([]textinput.Model, len(loginFieldLabels))
	for i := range inputs {
		input := textinput.New()
		input.Prompt = ""
		input.Placeholder = placeholders[i]
		input.CharLimit = limits[i]
		input.Width = 72
		input.SetValue(values[i])
		inputs[i] = input
	}
	form := &loginForm{inputs: inputs}
	if service != nil {
		form.originalName = service.Name
	}
	form.focusField(0)
	return form
}

func (f *loginForm) focusField(index int) {
	if index < 0 {
		index = len(f.inputs) - 1
	}
	if index >= len(f.inputs) {
		index = 0
	}
	f.focus = index
	for i := range f.inputs {
		if i == index {
			f.inputs[i].Focus()
			f.inputs[i].CursorEnd()
		} else {
			f.inputs[i].Blur()
		}
	}
}

func (f *loginForm) resize(width int) {
	for i := range f.inputs {
		f.inputs[i].Width = max(24, min(100, width-30))
	}
}

// LoginModel is an interactive login-provider browser and editor.
type LoginModel struct {
	opts LoginOptions

	all        []config.LoginConfig
	hits       []config.LoginConfig
	configured map[string]bool
	query      string
	input      textinput.Model

	width  int
	height int

	cursor int
	offset int

	editing       bool
	help          bool
	form          *loginForm
	confirmDelete bool
	status        string
}

func NewLogins(opts LoginOptions) LoginModel {
	if opts.Configured == nil {
		opts.Configured = map[string]bool{}
	}
	input := textinput.New()
	input.Placeholder = "filter providers"
	input.Prompt = "› "
	input.CharLimit = 200
	input.Width = 72

	model := LoginModel{
		opts:       opts,
		all:        append([]config.LoginConfig(nil), opts.Services...),
		configured: opts.Configured,
		query:      "",
		input:      input,
		width:      110,
		height:     32,
	}
	model.applyFilter("")
	return model
}

func (m LoginModel) Init() tea.Cmd {
	return nil
}

func (m LoginModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(24, min(84, m.width-16))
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

func (m LoginModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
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
	case "enter", "o":
		return m, m.runCmd()
	case "a":
		m.form = newLoginForm(nil)
		m.form.resize(m.width)
		m.status = ""
	case "e":
		if service, ok := m.selected(); ok {
			copy := service
			m.form = newLoginForm(&copy)
			m.form.resize(m.width)
			m.status = ""
		}
	case "d":
		if service, ok := m.selected(); ok && m.isConfigured(service.Name) {
			m.confirmDelete = true
			m.status = ""
		} else if ok {
			m.status = "builtin provider: press a to add an override"
		}
	case "r":
		m.reload(m.selectedName())
	case "esc":
		m.status = ""
	}
	return m, nil
}

func (m LoginModel) handleFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.form = nil
		m.status = ""
		return m, nil
	case "tab", "down":
		m.form.focusField(m.form.focus + 1)
		return m, nil
	case "shift+tab", "up":
		m.form.focusField(m.form.focus - 1)
		return m, nil
	case "enter":
		return m.saveForm()
	}
	var cmd tea.Cmd
	input := m.form.inputs[m.form.focus]
	input, cmd = input.Update(msg)
	m.form.inputs[m.form.focus] = input
	m.form.err = ""
	return m, cmd
}

func (m LoginModel) saveForm() (tea.Model, tea.Cmd) {
	form := m.form
	name := strings.TrimSpace(form.inputs[0].Value())
	command := strings.TrimSpace(form.inputs[2].Value())
	if name == "" {
		form.err = "provider name is required"
		form.focusField(0)
		return m, nil
	}
	if command == "" {
		form.err = "login command is required"
		form.focusField(2)
		return m, nil
	}
	if m.opts.Save == nil {
		form.err = "saving is not available"
		return m, nil
	}
	service := config.LoginConfig{
		Name:        name,
		Title:       strings.TrimSpace(form.inputs[1].Value()),
		Command:     command,
		Description: strings.TrimSpace(form.inputs[3].Value()),
		Tags:        splitLinkKeywords(form.inputs[4].Value()),
	}
	if err := m.opts.Save(service); err != nil {
		form.err = err.Error()
		return m, nil
	}
	warning := ""
	if form.originalName != "" && !strings.EqualFold(form.originalName, name) {
		if m.opts.Remove != nil {
			if err := m.opts.Remove(form.originalName); err != nil {
				warning = "renamed, but old entry not removed: " + err.Error()
			}
		}
	}
	m.form = nil
	m.status = "saved " + name
	if m.opts.Reload == nil {
		m.upsertLocal(service)
		if form.originalName != "" && !strings.EqualFold(form.originalName, name) {
			m.removeLocal(form.originalName)
		}
		m.configured[strings.ToLower(name)] = true
	}
	m.reload(name)
	if warning != "" {
		m.status = warning
	}
	return m, nil
}

func (m LoginModel) deleteSelected() (tea.Model, tea.Cmd) {
	service, ok := m.selected()
	m.confirmDelete = false
	if !ok {
		return m, nil
	}
	name := service.Name
	if m.opts.Remove == nil {
		m.status = "delete is not available"
		return m, nil
	}
	if err := m.opts.Remove(name); err != nil {
		m.status = "delete: " + err.Error()
		return m, nil
	}
	m.status = "deleted " + name + " (builtin restored)"
	if m.opts.Reload == nil {
		delete(m.configured, strings.ToLower(name))
		m.reload(name)
		return m, nil
	}
	m.reload("")
	return m, nil
}

func (m LoginModel) runCmd() tea.Cmd {
	service, ok := m.selected()
	if !ok {
		return nil
	}
	if m.opts.Run != nil {
		run := m.opts.Run
		return func() tea.Msg {
			if err := run(service); err != nil {
				return statusMsg{text: "login " + service.Name, err: err}
			}
			return statusMsg{text: "ran " + service.Name}
		}
	}
	command := exec.Command("sh", "-c", service.Command)
	name := service.Name
	return tea.ExecProcess(command, func(err error) tea.Msg {
		if err != nil {
			return statusMsg{text: "login " + name, err: err}
		}
		return statusMsg{text: "ran " + name}
	})
}

func (m *LoginModel) reload(focus string) {
	if m.opts.Reload == nil {
		m.applyFilter(focus)
		return
	}
	services, configured, err := m.opts.Reload()
	if err != nil {
		m.status = "reload: " + err.Error()
		m.applyFilter(focus)
		return
	}
	m.all = services
	if configured != nil {
		m.configured = configured
	}
	m.applyFilter(focus)
}

func (m *LoginModel) upsertLocal(service config.LoginConfig) {
	for i := range m.all {
		if strings.EqualFold(m.all[i].Name, service.Name) {
			m.all[i] = service
			return
		}
	}
	m.all = append(m.all, service)
}

func (m *LoginModel) removeLocal(name string) {
	for i := range m.all {
		if strings.EqualFold(m.all[i].Name, name) {
			m.all = append(m.all[:i], m.all[i+1:]...)
			return
		}
	}
}

func (m *LoginModel) applyFilter(focus string) {
	terms := strings.Fields(strings.ToLower(m.query))
	m.hits = m.hits[:0]
	for _, service := range m.all {
		if loginMatches(service, terms) {
			m.hits = append(m.hits, service)
		}
	}
	if focus != "" {
		for i, service := range m.hits {
			if strings.EqualFold(service.Name, focus) {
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

func loginMatches(service config.LoginConfig, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		service.Name,
		service.Title,
		service.Command,
		service.Description,
		strings.Join(service.Tags, " "),
	}, " "))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func (m LoginModel) selected() (config.LoginConfig, bool) {
	if m.cursor < 0 || m.cursor >= len(m.hits) {
		return config.LoginConfig{}, false
	}
	return m.hits[m.cursor], true
}

func (m LoginModel) selectedName() string {
	service, ok := m.selected()
	if !ok {
		return ""
	}
	return service.Name
}

func (m LoginModel) isConfigured(name string) bool {
	return m.configured[strings.ToLower(name)]
}

func (m *LoginModel) moveCursor(delta int) {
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

func (m *LoginModel) ensureVisible() {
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

func (m LoginModel) visibleRows() int {
	return max(4, max(20, m.height)-8)
}

func (m LoginModel) View() string {
	if m.form != nil {
		return m.formView()
	}
	if m.help {
		return m.helpView()
	}
	width := max(60, m.width)
	height := max(20, m.height)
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

func (m LoginModel) headerView(width int) string {
	title := styleTitle.Render("hop") + styleSubtitle.Render("  ·  login providers")
	var queryLine string
	switch {
	case m.editing:
		queryLine = m.input.View()
	case m.query == "":
		queryLine = stylePrompt.Render("› ") + styleMuted.Render("(all providers)") + styleDim.Render("   / to filter")
	default:
		queryLine = stylePrompt.Render("› ") + styleQuery.Render(clip(m.query, max(8, width-28))) + styleDim.Render("   / to filter")
	}
	parts := []string{fmt.Sprintf("%d/%d providers", len(m.hits), len(m.all))}
	if m.confirmDelete {
		parts = append(parts, styleWarn.Render("delete "+m.selectedName()+"? y/N"))
	}
	if m.status != "" {
		parts = append(parts, styleDim.Render(clip(m.status, max(24, width/2))))
	}
	if len(parts) == 0 {
		parts = append(parts, styleDim.Render("ready"))
	}
	return strings.Join([]string{title, queryLine, strings.Join(parts, styleDim.Render("  ·  "))}, "\n")
}

func (m LoginModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("PROVIDERS  %d", len(m.hits)), width-4))}
	if len(m.hits) == 0 {
		if m.query == "" {
			content = append(content,
				styleMuted.Render("  no providers"),
				styleDim.Render("  press a to add one"),
			)
		} else {
			content = append(content, styleMuted.Render("  no providers match this filter"))
		}
	}
	offset := m.offset
	if offset > len(m.hits) {
		offset = len(m.hits)
	}
	nameWidth := max(12, width*35/100)
	for i := offset; i < len(m.hits) && len(content) < rows; i++ {
		service := m.hits[i]
		marker := "  "
		if i == m.cursor {
			marker = styleCursor.Render("▸ ")
		}
		source := "builtin"
		if m.isConfigured(service.Name) {
			source = "custom"
		}
		meta := service.Title
		if meta == "" {
			meta = service.Command
		}
		meta = clip(meta, max(8, width-nameWidth-12))
		label := padRight(clip(service.Name, nameWidth), nameWidth)
		if i == m.cursor {
			plain := marker + label + " " + meta + " " + source
			content = append(content, styleSelected.Render(" "+clip(plain, width-5)))
		} else {
			sourceStyle := styleDim
			if source == "custom" {
				sourceStyle = styleChipInfo
			}
			line := marker + label + " " + styleMuted.Render(meta) + " " + sourceStyle.Render(source)
			content = append(content, " "+line)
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

func (m LoginModel) previewView(width, height int) string {
	rows := max(1, height-2)
	service, ok := m.selected()
	if !ok {
		content := []string{
			styleSection.Render(clip("PREVIEW", width-4)),
			styleMuted.Render("  select a provider with ↑↓ / j k"),
			styleDim.Render("  a adds a custom provider"),
		}
		for len(content) < rows {
			content = append(content, "")
		}
		return styleBox.Width(width - 2).Height(rows).Render(strings.Join(content, "\n"))
	}
	title := service.Title
	if title == "" {
		title = service.Name
	}
	description := service.Description
	if description == "" {
		description = "-"
	}
	tags := strings.Join(service.Tags, " · ")
	if tags == "" {
		tags = "-"
	}
	source := "builtin"
	if m.isConfigured(service.Name) {
		source = "custom (overrides builtin)"
	}
	content := []string{
		styleSection.Render(clip("PREVIEW", width-4)),
		styleTitle.Render(clip(title, width-4)),
		styleMuted.Render(clip(service.Name, width-4)),
		"",
		styleMuted.Render("command ") + styleQuery.Render(clip(service.Command, max(10, width-12))),
		styleMuted.Render("about   ") + clip(description, max(10, width-12)),
		styleMuted.Render("tags    ") + clip(tags, max(10, width-12)),
		styleMuted.Render("source  ") + clip(source, max(10, width-12)),
		"",
		styleDim.Render("enter run · e edit · d delete · a add"),
	}
	for len(content) < rows {
		content = append(content, "")
	}
	if len(content) > rows {
		content = content[:rows]
	}
	return styleBox.Width(width - 2).Height(rows).Render(strings.Join(content, "\n"))
}

func (m LoginModel) footerView(width int) string {
	keys := [][2]string{
		{"↑↓", "move"}, {"/", "filter"}, {"enter", "run"}, {"e", "edit"},
		{"a", "add"}, {"d", "delete"}, {"r", "reload"}, {"?", "help"}, {"q", "quit"},
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	footer := strings.Join(parts, "  ")
	return styleDim.Render(strings.Repeat("─", max(1, width))) + "\n" + lipgloss.NewStyle().MaxWidth(max(1, width)).Render(footer)
}

func (m LoginModel) formView() string {
	width := max(60, m.width)
	title := "add login provider"
	if m.form.originalName != "" {
		title = "edit " + m.form.originalName
	}
	lines := []string{styleTitle.Render("hop · " + title), ""}
	for i, label := range loginFieldLabels {
		marker := "  "
		labelStyle := styleMuted
		if i == m.form.focus {
			marker = "› "
			labelStyle = styleQuery
		}
		lines = append(lines, labelStyle.Render(marker+padRight(label, 12))+" "+m.form.inputs[i].View())
	}
	if m.form.err != "" {
		lines = append(lines, "", styleErr.Render(m.form.err))
	}
	lines = append(lines, "", styleDim.Render("tab next · shift+tab previous · enter save · esc cancel"))
	return styleBox.Width(max(60, min(140, width-4))).Render(strings.Join(lines, "\n"))
}

func (m LoginModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · login providers"),
		"",
		styleHelpKey.Render("↑↓ / j k") + styleDim.Render("     move selection"),
		styleHelpKey.Render("/ or i") + styleDim.Render("      filter providers"),
		styleHelpKey.Render("enter / o") + styleDim.Render("   run the selected login command"),
		styleHelpKey.Render("e") + styleDim.Render("           edit the selected provider"),
		styleHelpKey.Render("a") + styleDim.Render("           add a custom provider"),
		styleHelpKey.Render("d") + styleDim.Render("           delete a custom provider (builtin returns)"),
		styleHelpKey.Render("r") + styleDim.Render("           reload the config"),
		styleHelpKey.Render("g / G") + styleDim.Render("       first / last"),
		styleHelpKey.Render("q") + styleDim.Render("           quit"),
		"",
		styleDim.Render("Providers are stored in the hop config under 'login.services'."),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}
