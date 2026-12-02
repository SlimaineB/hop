package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// TicketItem is one ticket shown by the ticket manager.
type TicketItem struct {
	Provider    string
	Type        string
	Key         string
	Title       string
	Description string
	Status      string
	URL         string
	Updated     string
}

// TicketOptions wires the ticket manager to the CLI.
type TicketOptions struct {
	Items           []TicketItem
	Initial         string
	Providers       []string
	DefaultProvider string
	Search          func(query string) ([]TicketItem, error)
	Create          func(provider, title, body, project, issueType string) (TicketItem, error)
	OpenURL         func(url string) error
	CopyText        func(value string) error
}

type ticketsSearchedMsg struct {
	items []TicketItem
	err   error
}

type ticketCreatedMsg struct {
	item TicketItem
	err  error
}

type ticketForm struct {
	inputs []textinput.Model
	focus  int
	err    string
}

const (
	ticketFieldProvider = iota
	ticketFieldTitle
	ticketFieldBody
	ticketFieldProject
	ticketFieldType
)

func newTicketForm(defaultProvider string) *ticketForm {
	labels := []struct {
		placeholder string
	}{
		{"provider (optional)"},
		{"title"},
		{"description (optional)"},
		{"project (optional)"},
		{"type (optional)"},
	}
	inputs := make([]textinput.Model, len(labels))
	for i := range inputs {
		input := textinput.New()
		input.Placeholder = labels[i].placeholder
		input.CharLimit = 2000
		input.Width = 64
		inputs[i] = input
	}
	inputs[ticketFieldProvider].SetValue(defaultProvider)
	inputs[ticketFieldProvider].CursorEnd()
	inputs[ticketFieldTitle].Focus()
	return &ticketForm{inputs: inputs, focus: ticketFieldTitle}
}

func (f *ticketForm) resize(width int) {
	for i := range f.inputs {
		f.inputs[i].Width = max(24, min(90, width-24))
	}
}

func (f *ticketForm) focusField(index int) {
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

func (f *ticketForm) value(index int) string {
	return strings.TrimSpace(f.inputs[index].Value())
}

// TicketsModel is the interactive ticket manager.
type TicketsModel struct {
	opts TicketOptions

	all   []TicketItem
	hits  []TicketItem
	query string
	input textinput.Model

	width  int
	height int

	cursor int
	offset int

	editing   bool
	help      bool
	form      *ticketForm
	searching bool
	saving    bool
	status    string
}

func NewTickets(opts TicketOptions) TicketsModel {
	input := textinput.New()
	input.Placeholder = "search tickets"
	input.Prompt = "› "
	input.CharLimit = 200
	input.Width = 64

	model := TicketsModel{
		opts:   opts,
		all:    append([]TicketItem(nil), opts.Items...),
		query:  strings.TrimSpace(opts.Initial),
		input:  input,
		width:  110,
		height: 30,
	}
	model.input.SetValue(model.query)
	model.input.CursorEnd()
	model.applyFilter("")
	if opts.Search != nil && len(model.hits) == 0 {
		model.searching = true
		model.status = ticketSearchStatus(model.query)
	}
	return model
}

func (m TicketsModel) Init() tea.Cmd {
	if m.opts.Search != nil {
		return m.searchCmd()
	}
	return nil
}

func (m TicketsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
	case ticketsSearchedMsg:
		m.searching = false
		if msg.err != nil {
			m.status = "search: " + msg.err.Error()
			return m, nil
		}
		m.all = msg.items
		m.hits = append(m.hits[:0], msg.items...)
		m.cursor = 0
		m.offset = 0
		m.ensureVisible()
		if len(msg.items) == 0 {
			if strings.TrimSpace(m.query) == "" {
				m.status = "no recent tickets found"
			} else {
				m.status = "no tickets found for " + m.query
			}
		} else {
			m.status = ""
		}
		return m, nil
	case ticketCreatedMsg:
		m.saving = false
		if msg.err != nil {
			if m.form != nil {
				m.form.err = msg.err.Error()
			} else {
				m.status = "create: " + msg.err.Error()
			}
			return m, nil
		}
		m.form = nil
		m.status = "created " + msg.item.Key
		if !containsTicket(m.all, msg.item) {
			m.all = append([]TicketItem{msg.item}, m.all...)
		}
		m.applyFilter(msg.item.Key)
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

func (m TicketsModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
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
	if m.editing {
		switch key {
		case "enter", "tab":
			m.editing = false
			m.input.Blur()
			m.query = strings.TrimSpace(m.input.Value())
			m.input.SetValue(m.query)
			m.searching = true
			m.status = ticketSearchStatus(m.query)
			return m, m.searchCmd()
		case "esc":
			m.editing = false
			m.input.Blur()
			m.input.SetValue(m.query)
			m.applyFilter("")
			return m, nil
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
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
	case "y":
		return m, m.copyCmd()
	case "n", "a":
		provider := m.opts.DefaultProvider
		if provider == "" && len(m.opts.Providers) == 1 {
			provider = m.opts.Providers[0]
		}
		m.form = newTicketForm(provider)
		m.form.resize(m.width)
		m.status = ""
	case "r":
		if m.opts.Search == nil {
			m.status = "press / to search tickets"
			return m, nil
		}
		m.searching = true
		m.status = ticketSearchStatus(m.query)
		return m, m.searchCmd()
	case "esc":
		m.status = ""
	}
	return m, nil
}

func (m TicketsModel) handleFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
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
	m.form.inputs[m.form.focus], cmd = m.form.inputs[m.form.focus].Update(msg)
	m.form.err = ""
	return m, cmd
}

func (m TicketsModel) saveForm() (tea.Model, tea.Cmd) {
	form := m.form
	title := form.value(ticketFieldTitle)
	if title == "" {
		form.err = "title is required"
		form.focusField(ticketFieldTitle)
		return m, nil
	}
	if m.opts.Create == nil {
		form.err = "creating tickets is not available"
		return m, nil
	}
	m.saving = true
	provider := form.value(ticketFieldProvider)
	body := form.value(ticketFieldBody)
	project := form.value(ticketFieldProject)
	issueType := form.value(ticketFieldType)
	create := m.opts.Create
	return m, func() tea.Msg {
		item, err := create(provider, title, body, project, issueType)
		return ticketCreatedMsg{item: item, err: err}
	}
}

func (m TicketsModel) searchCmd() tea.Cmd {
	search := m.opts.Search
	query := m.query
	if search == nil {
		return func() tea.Msg { return ticketsSearchedMsg{} }
	}
	return func() tea.Msg {
		items, err := search(query)
		return ticketsSearchedMsg{items: items, err: err}
	}
}

func (m TicketsModel) openCmd() tea.Cmd {
	item, ok := m.selected()
	if !ok || item.URL == "" || m.opts.OpenURL == nil {
		return nil
	}
	open := m.opts.OpenURL
	url := item.URL
	return func() tea.Msg {
		if err := open(url); err != nil {
			return statusMsg{text: "open " + item.Key, err: err}
		}
		return statusMsg{text: "opened " + item.Key}
	}
}

func (m TicketsModel) copyCmd() tea.Cmd {
	item, ok := m.selected()
	if !ok {
		return nil
	}
	value := item.Key
	if value == "" {
		value = item.URL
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

func (m *TicketsModel) applyFilter(focus string) {
	terms := strings.Fields(strings.ToLower(m.query))
	m.hits = m.hits[:0]
	for _, item := range m.all {
		if matchesTicket(item, terms) {
			m.hits = append(m.hits, item)
		}
	}
	if focus != "" {
		for i, item := range m.hits {
			if item.Key == focus {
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

func matchesTicket(item TicketItem, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		item.Provider, item.Key, item.Title, item.Description, item.Status, item.Updated,
	}, " "))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func containsTicket(items []TicketItem, target TicketItem) bool {
	for _, item := range items {
		if item.Provider == target.Provider && item.Key == target.Key {
			return true
		}
	}
	return false
}

func (m TicketsModel) selected() (TicketItem, bool) {
	if m.cursor < 0 || m.cursor >= len(m.hits) {
		return TicketItem{}, false
	}
	return m.hits[m.cursor], true
}

func (m *TicketsModel) moveCursor(delta int) {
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

func (m *TicketsModel) ensureVisible() {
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

func (m TicketsModel) visibleRows() int { return max(4, max(16, m.height)-8) }

func (m TicketsModel) View() string {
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

func (m TicketsModel) headerView(width int) string {
	line := styleTitle.Render("hop · tickets") + "  " + styleChip.Render(fmt.Sprintf("%d found", len(m.all)))
	filter := styleMuted.Render("press / to search")
	if m.editing {
		filter = m.input.View()
	} else if m.query != "" {
		filter = styleQuery.Render("› " + m.query)
	}
	if m.searching {
		filter += " " + styleMuted.Render("searching…")
	}
	return clip(line, width) + "\n" + filter
}

func (m TicketsModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("TICKETS  %d", len(m.hits)), width-4))}
	if len(m.hits) == 0 {
		switch {
		case len(m.opts.Providers) == 0:
			content = append(content, styleMuted.Render("  no ticket providers configured"))
			content = append(content, styleDim.Render(clip("  add providers.jira, providers.gitlab or providers.github to your hop config", width-4)))
		case m.searching:
			content = append(content, styleMuted.Render("  searching…"))
		default:
			content = append(content, styleMuted.Render("  no tickets loaded"))
			content = append(content, styleDim.Render("  press n to create a ticket, / to search"))
		}
	}
	start := m.offset
	if start > len(m.hits) {
		start = len(m.hits)
	}
	for i := start; i < len(m.hits) && len(content) < rows+1; i++ {
		item := m.hits[i]
		badge := styleDim.Render("●")
		if item.Status != "" {
			badge = styleQuery.Render("●")
		}
		keyWidth := max(12, width/3-2)
		line := badge + " " + padRight(clip(item.Key, keyWidth), keyWidth)
		remaining := width - 4 - lipgloss.Width(line) - 2
		if remaining > 4 {
			line += " " + styleMuted.Render(clip(item.Title, remaining))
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

func (m TicketsModel) previewView(width, height int) string {
	item, ok := m.selected()
	if !ok {
		return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a ticket"))
	}
	lines := []string{
		styleTitle.Render(item.Key),
		styleMuted.Render("ticket"),
		"",
		styleSection.Render("DETAIL"),
		ticketDetailLine("provider", item.Provider),
		ticketDetailLine("status", item.Status),
		ticketDetailLine("updated", item.Updated),
		"",
		styleSection.Render("TITLE"),
	}
	for _, line := range wrapTicketText(item.Title, max(16, width-4)) {
		lines = append(lines, line)
	}
	if strings.TrimSpace(item.Description) != "" {
		lines = append(lines, "", styleSection.Render("DESCRIPTION"))
		for _, line := range wrapTicketText(item.Description, max(16, width-4)) {
			lines = append(lines, line)
		}
	}
	if item.URL != "" {
		lines = append(lines, "", styleSection.Render("URL"), styleMuted.Render(clip(item.URL, max(16, width-4))))
	}
	lines = append(lines, "", styleDim.Render("enter opens · y copies the key · n creates a ticket"))
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines, "\n"))
}

func (m TicketsModel) footerView(width int) string {
	keys := [][2]string{
		{"enter", "open"}, {"n", "new"}, {"y", "copy key"}, {"/", "search"},
		{"r", "refresh"}, {"?", "help"}, {"q", "quit"},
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

func (m TicketsModel) formView() string {
	width := max(60, m.width)
	lines := []string{styleTitle.Render("hop · new ticket"), ""}
	labels := []string{"provider", "title", "description", "project", "type"}
	for i, label := range labels {
		lines = append(lines, formFieldLabel(label, i == ticketFieldTitle, i == m.form.focus))
		lines = append(lines, m.form.inputs[i].View())
	}
	if m.form.err != "" {
		lines = append(lines, "", styleErr.Render(m.form.err))
	}
	status := formSubmitHint(len(labels), false, "create")
	if m.saving {
		status = "creating…"
	}
	lines = append(lines, "", styleDim.Render(status))
	return styleBoxActive.Width(max(56, width-2)).Render(strings.Join(lines, "\n"))
}

func (m TicketsModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · tickets"),
		"",
		ticketHelpLine("↑↓ / j k", "move selection"),
		ticketHelpLine("enter / o", "open the ticket in the browser"),
		ticketHelpLine("n or a", "create a new ticket"),
		ticketHelpLine("y", "copy the ticket key"),
		ticketHelpLine("/ or i", "search tickets"),
		ticketHelpLine("r", "reload recent tickets or repeat the search"),
		ticketHelpLine("q", "quit"),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}

func ticketHelpLine(key, description string) string {
	return styleHelpKey.Render(padRight(key, 12)) + styleDim.Render(description)
}

func ticketSearchStatus(query string) string {
	if strings.TrimSpace(query) == "" {
		return "loading recent tickets…"
	}
	return "searching " + query + "…"
}

func ticketDetailLine(label, value string) string {
	return styleMuted.Render(padRight(label, 9)) + dashTUI(value)
}

func wrapTicketText(value string, width int) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return []string{dashTUI("")}
	}
	words := strings.Fields(value)
	lines := make([]string, 0, len(words)/4+1)
	current := ""
	for _, word := range words {
		if current == "" {
			current = word
			continue
		}
		if lipgloss.Width(current)+1+lipgloss.Width(word) > width {
			lines = append(lines, clip(current, width))
			current = word
			continue
		}
		current += " " + word
	}
	if current != "" {
		lines = append(lines, clip(current, width))
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	return lines
}
