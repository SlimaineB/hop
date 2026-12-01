package tui

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/diag"
	"github.com/SlimaineB/hop/internal/servers"
)

type ServerOptions struct {
	Service      *servers.Service
	Initial      string
	OpenWeb      func(name, query string) (string, error)
	Diagnostics  *diag.Engine
	LoadServer   func(name string) (map[string]any, bool)
	SaveServer   func(item map[string]any) error
	DeleteServer func(name string) error
	Reload       func() (*servers.Service, error)
}

type ServerModel struct {
	svc  *servers.Service
	opts ServerOptions

	query string
	input textinput.Model

	spinner spinner.Model
	width   int
	height  int

	hits    []servers.Hit
	cursor  int
	offset  int
	loading bool
	err     error
	editing bool
	help    bool
	status  string

	detailMode   bool
	detailScroll int

	checks    map[string]servers.Check
	pending   map[string]bool
	check     *servers.Check
	checkName string
	checkErr  error
	checking  bool
	checkSeq  int
	statusSeq int
	searchSeq int
	localSeq  int

	diagnostics *diag.Engine
	diagMode    bool
	diagLive    bool
	diag        *diag.Report
	diagLoading bool
	diagErr     error
	diagName    string
	diagSeq     int
	diagTickSeq int
	diagOffset  int

	form          *settingsForm
	confirmDelete string
}

type serverSearchMsg struct {
	seq   int
	local bool
	hits  []servers.Hit
	err   error
}

type serverCheckTickMsg struct{ seq int }

type serverCheckMsg struct {
	seq    int
	name   string
	result servers.Check
	err    error
}

type serverStatusMsg struct {
	seq    int
	name   string
	result servers.Check
}

type serverDiagMsg struct {
	seq    int
	name   string
	report *diag.Report
	err    error
}

type serverDiagTickMsg struct {
	seq int
}

func NewServers(opts ServerOptions) ServerModel {
	input := textinput.New()
	input.Placeholder = "myapp uat vm"
	input.Prompt = "› "
	input.CharLimit = 256
	input.Width = 72

	model := ServerModel{
		svc:         opts.Service,
		opts:        opts,
		query:       strings.TrimSpace(opts.Initial),
		input:       input,
		spinner:     newSpinner(),
		width:       120,
		height:      32,
		checks:      map[string]servers.Check{},
		pending:     map[string]bool{},
		diagnostics: ensureDiagEngine(opts.Diagnostics),
		diagLive:    true,
	}
	model.input.SetValue(model.query)
	model.input.CursorEnd()
	return model
}

func (m ServerModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.searchCmd())
}

func (m ServerModel) searchCmd() tea.Cmd {
	if m.svc == nil {
		return nil
	}
	seq := m.searchSeq
	query := m.query
	svc := m.svc
	return func() tea.Msg {
		hits, err := svc.Search(query, 200)
		return serverSearchMsg{seq: seq, hits: hits, err: err}
	}
}

func (m ServerModel) localSearchCmd() tea.Cmd {
	if m.svc == nil {
		return nil
	}
	query := m.query
	if m.editing {
		query = strings.TrimSpace(m.input.Value())
	}
	seq := m.localSeq
	svc := m.svc
	return func() tea.Msg {
		hits, err := svc.SearchLocal(query, 200)
		return serverSearchMsg{seq: seq, local: true, hits: hits, err: err}
	}
}

func (m ServerModel) checkCmd() tea.Cmd {
	hit, ok := m.selected()
	if !ok || m.svc == nil {
		return nil
	}
	seq := m.checkSeq
	name := hit.Server.Name
	server := hit.Server
	svc := m.svc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return serverCheckMsg{seq: seq, name: name, result: svc.CheckServer(ctx, server)}
	}
}

func (m ServerModel) scheduleCheck() (ServerModel, tea.Cmd) {
	m.checkSeq++
	seq := m.checkSeq
	return m, tea.Tick(300*time.Millisecond, func(time.Time) tea.Msg {
		return serverCheckTickMsg{seq: seq}
	})
}

// checkVisibleCmds checks the servers currently visible in the list so each row
// can show a status. The selected server is handled by the detail check.
func (m ServerModel) checkVisibleCmds() tea.Cmd {
	if m.svc == nil || len(m.hits) == 0 {
		return nil
	}
	rows := max(1, m.visibleRows())
	start := m.offset
	if start < 0 {
		start = 0
	}
	end := start + rows
	if end > len(m.hits) {
		end = len(m.hits)
	}
	selected, _ := m.selected()
	seq := m.statusSeq
	svc := m.svc
	cmds := make([]tea.Cmd, 0, end-start)
	for i := start; i < end; i++ {
		hit := m.hits[i]
		if hit.Server.Name == selected.Server.Name {
			continue
		}
		if _, ok := m.checks[hit.Server.Name]; ok {
			continue
		}
		if m.pending != nil {
			if m.pending[hit.Server.Name] {
				continue
			}
			m.pending[hit.Server.Name] = true
		}
		server := hit.Server
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			return serverStatusMsg{seq: seq, name: server.Name, result: svc.CheckServer(ctx, server)}
		})
	}
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func (m ServerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(24, min(84, m.width-16))
		m.ensureVisible()
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case serverSearchMsg:
		if msg.local {
			if msg.seq != m.localSeq {
				return m, nil
			}
		} else {
			if msg.seq != m.searchSeq {
				return m, nil
			}
			m.loading = false
		}
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		m.hits = msg.hits
		if m.cursor >= len(m.hits) {
			m.cursor = max(0, len(m.hits)-1)
		}
		m.ensureVisible()
		m, checkCmd := m.scheduleCheck()
		return m, tea.Batch(m.spinner.Tick, checkCmd, m.checkVisibleCmds())

	case serverCheckTickMsg:
		if msg.seq != m.checkSeq {
			return m, nil
		}
		hit, ok := m.selected()
		if !ok {
			return m, nil
		}
		if cached, ok := m.checks[hit.Server.Name]; ok {
			m.check = &cached
			m.checkName = hit.Server.Name
			m.checkErr = nil
			m.checking = false
			return m, nil
		}
		m.checking = true
		m.checkErr = nil
		m.checkName = hit.Server.Name
		return m, tea.Batch(m.spinner.Tick, m.checkCmd())

	case serverDiagMsg:
		if msg.seq != m.diagSeq {
			return m, nil
		}
		m.diagLoading = false
		hit, ok := m.selected()
		if !ok || hit.Server.Name != msg.name {
			return m, nil
		}
		m.diagErr = msg.err
		m.diag = msg.report
		if msg.err != nil {
			m.status = "diagnostics: " + msg.err.Error()
		} else if msg.report != nil {
			m.status = "diagnostics: " + string(msg.report.Verdict)
		}
		return m, nil

	case serverDiagTickMsg:
		if msg.seq != m.diagTickSeq || !m.diagMode {
			return m, nil
		}
		next := m.scheduleDiagTick()
		if !m.diagLive || m.diagLoading {
			return m, next
		}
		return m, tea.Batch(next, m.startDiag())

	case serverStatusMsg:
		delete(m.pending, msg.name)
		if msg.seq != m.statusSeq {
			return m, nil
		}
		m.checks[msg.name] = msg.result
		return m, nil

	case serverCheckMsg:
		if msg.seq != m.checkSeq {
			return m, nil
		}
		hit, ok := m.selected()
		if !ok || hit.Server.Name != msg.name {
			return m, nil
		}
		m.checking = false
		if msg.err != nil {
			m.checkErr = msg.err
			m.check = nil
			m.status = "checks: " + msg.err.Error()
			return m, nil
		}
		m.checkErr = nil
		m.check = &msg.result
		m.checks[msg.name] = msg.result
		m.status = "checks complete"
		return m, nil

	case statusMsg:
		if msg.err != nil {
			m.status = msg.text + ": " + msg.err.Error()
		} else {
			m.status = msg.text
		}
		return m, nil

	case actionDoneMsg:
		if msg.err != nil {
			m.status = msg.label + ": " + msg.err.Error()
		} else {
			m.status = msg.label + " done"
		}
		return m, nil
	}
	return m, nil
}

func (m ServerModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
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
	if m.form != nil {
		return m.handleFormKey(msg)
	}
	if m.confirmDelete != "" {
		return m.handleDeleteKey(key)
	}
	if m.diagMode {
		return m.handleDiagKey(key)
	}
	if m.detailMode {
		return m.handleDetailKey(key)
	}
	if m.editing {
		switch key {
		case "enter", "tab":
			m.editing = false
			m.query = strings.TrimSpace(m.input.Value())
			m.input.SetValue(m.query)
			m.localSeq++
			m.searchSeq++
			m.loading = true
			m.status = ""
			return m, tea.Batch(m.spinner.Tick, m.searchCmd())
		case "esc":
			m.editing = false
			m.input.SetValue(m.query)
			m.input.CursorEnd()
			m.localSeq++
			return m, m.localSearchCmd()
		}
		before := m.input.Value()
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != before {
			m.localSeq++
			return m, tea.Batch(cmd, m.localSearchCmd())
		}
		return m, cmd
	}

	switch key {
	case "a":
		return m.openServerForm("")
	case "e":
		hit, ok := m.selected()
		if !ok {
			m.status = "no server selected"
			return m, nil
		}
		return m.openServerForm(hit.Server.Name)
	case "D":
		hit, ok := m.selected()
		if !ok {
			m.status = "no server selected"
			return m, nil
		}
		m.confirmDelete = hit.Server.Name
		m.status = "delete " + hit.Server.Name + "? y/n"
		return m, nil
	case "q":
		return m, tea.Quit
	case "?":
		m.help = true
		return m, nil
	case "/", "i":
		m.editing = true
		m.input.Focus()
		m.input.SetValue(m.query)
		m.input.CursorEnd()
		return m, nil
	case "up", "k":
		return m.moveCursor(-1)
	case "down", "j":
		return m.moveCursor(1)
	case "pgup":
		return m.moveCursor(-m.visibleRows())
	case "pgdown":
		return m.moveCursor(m.visibleRows())
	case "g":
		m.cursor = 0
		m.ensureVisible()
		m, checkCmd := m.scheduleCheck()
		return m, tea.Batch(checkCmd, m.checkVisibleCmds())
	case "G":
		m.cursor = max(0, len(m.hits)-1)
		m.ensureVisible()
		m, checkCmd := m.scheduleCheck()
		return m, tea.Batch(checkCmd, m.checkVisibleCmds())
	case "d":
		hit, ok := m.selected()
		if !ok {
			m.status = "no server selected"
			return m, nil
		}
		m.detailMode = true
		m.detailScroll = 0
		if _, cached := m.checks[hit.Server.Name]; cached || m.checking {
			return m, nil
		}
		m, checkCmd := m.scheduleCheck()
		return m, checkCmd
	case "enter", "o":
		return m, m.openCmd()
	case "s":
		hit, ok := m.selected()
		if !ok {
			return m, nil
		}
		args, err := m.svc.SSHArgs(hit.Server.Name)
		if err != nil {
			m.status = "ssh: " + err.Error()
			return m, nil
		}
		process := exec.Command("ssh", args...)
		return m, tea.ExecProcess(process, func(err error) tea.Msg {
			return actionDoneMsg{label: "ssh", err: err}
		})
	case "t":
		if _, ok := m.selected(); !ok {
			m.status = "no server selected"
			return m, nil
		}
		m.enterDiagMode()
		return m, tea.Batch(m.spinner.Tick, m.startDiag(), m.scheduleDiagTick())
	case "c":
		return m.startCheck()
	case "y":
		hit, ok := m.selected()
		if !ok {
			return m, nil
		}
		command, err := m.svc.SSHCommand(hit.Server.Name)
		if err != nil {
			m.status = "copy: " + err.Error()
			return m, nil
		}
		return m, func() tea.Msg {
			if err := actions.Copy(command); err != nil {
				return statusMsg{text: "copy", err: err}
			}
			return statusMsg{text: "ssh command copied"}
		}
	case "r":
		if m.svc != nil {
			m.svc.Refresh()
		}
		m.searchSeq++
		m.localSeq++
		m.statusSeq++
		m.checks = map[string]servers.Check{}
		m.pending = map[string]bool{}
		m.loading = true
		m.status = ""
		return m, tea.Batch(m.spinner.Tick, m.searchCmd())
	case "esc":
		m.status = ""
	}
	return m, nil
}

func serverOptionSection() (config.OptionSection, bool) {
	for _, section := range config.OptionSections() {
		if section.ID == "servers" {
			return section, true
		}
	}
	return config.OptionSection{}, false
}

func (m ServerModel) openServerForm(name string) (tea.Model, tea.Cmd) {
	section, ok := serverOptionSection()
	if !ok {
		m.status = "server form unavailable"
		return m, nil
	}
	var values map[string]any
	if name != "" {
		if m.opts.LoadServer == nil {
			m.status = "editing is not configured"
			return m, nil
		}
		loaded, ok := m.opts.LoadServer(name)
		if !ok {
			m.status = "server " + name + " not found"
			return m, nil
		}
		values = loaded
	}
	m.form = newSettingsForm(section, values, name)
	m.form.resize(m.width)
	m.status = ""
	return m, nil
}

func (m ServerModel) handleFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.form = nil
		m.status = ""
		return m, nil
	case "tab":
		m.form.focusField(m.form.focus + 1)
		return m, nil
	case "shift+tab":
		m.form.focusField(m.form.focus - 1)
		return m, nil
	case "enter":
		return m.saveServerForm()
	}
	index := m.form.focus
	if m.form.fields[index].field.Type == "bool" {
		if key == " " {
			m.form.fields[index].checked = !m.form.fields[index].checked
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.form.fields[index].input, cmd = m.form.fields[index].input.Update(msg)
	m.form.err = ""
	return m, cmd
}

func (m ServerModel) saveServerForm() (tea.Model, tea.Cmd) {
	form := m.form
	item, err := form.values()
	if err != nil {
		form.err = err.Error()
		return m, nil
	}
	if m.opts.SaveServer == nil {
		form.err = "saving is not configured"
		return m, nil
	}
	if err := m.opts.SaveServer(item); err != nil {
		form.err = err.Error()
		return m, nil
	}
	name := settingsString(item["name"])
	m.form = nil
	m.status = "saved " + name
	return m.afterServerChange()
}

func (m ServerModel) handleDeleteKey(key string) (tea.Model, tea.Cmd) {
	name := m.confirmDelete
	switch key {
	case "y", "Y":
		m.confirmDelete = ""
		if m.opts.DeleteServer == nil {
			m.status = "deleting is not configured"
			return m, nil
		}
		if err := m.opts.DeleteServer(name); err != nil {
			m.status = "delete: " + err.Error()
			return m, nil
		}
		m.status = "deleted " + name
		return m.afterServerChange()
	case "n", "N", "esc", "q":
		m.confirmDelete = ""
		m.status = ""
		return m, nil
	default:
		return m, nil
	}
}

func (m ServerModel) afterServerChange() (tea.Model, tea.Cmd) {
	if m.opts.Reload != nil {
		svc, err := m.opts.Reload()
		if err != nil {
			m.status = "reload: " + err.Error()
			return m, nil
		}
		m.svc = svc
		m.opts.Service = svc
	}
	m.searchSeq++
	m.localSeq++
	m.checks = map[string]servers.Check{}
	m.pending = map[string]bool{}
	m.cursor = 0
	m.offset = 0
	m.loading = true
	return m, tea.Batch(m.spinner.Tick, m.searchCmd())
}

func (m ServerModel) formView() string {
	width := max(60, m.width)
	action := "add VM"
	if m.form.original != "" {
		action = "edit " + m.form.original
	}
	lines := []string{
		styleTitle.Render("hop · VMs & servers"),
		styleMuted.Render(action),
		"",
	}
	for i := range m.form.fields {
		entry := &m.form.fields[i]
		label := entry.field.Label
		if entry.field.Required {
			label += " *"
		}
		if i == m.form.focus {
			label = styleSelected.Render(" " + label + " ")
		} else {
			label = styleLabel.Render(label)
		}
		lines = append(lines, label)
		if entry.field.Type == "bool" {
			box := "[ ]"
			if entry.checked {
				box = "[x]"
			}
			lines = append(lines, "  "+styleQuery.Render(box)+" "+styleDim.Render(entry.field.Placeholder))
		} else {
			lines = append(lines, entry.input.View())
		}
	}
	if m.form.err != "" {
		lines = append(lines, "", styleErr.Render(m.form.err))
	}
	lines = append(lines, "", styleDim.Render("tab next · space toggles options · enter save · esc cancel"))
	return styleBoxActive.Width(max(56, width-2)).Render(strings.Join(lines, "\n"))
}

func (m ServerModel) startCheck() (tea.Model, tea.Cmd) {
	hit, ok := m.selected()
	if !ok {
		m.status = "no server selected"
		return m, nil
	}
	if m.svc == nil {
		m.status = "server inventory unavailable"
		return m, nil
	}
	m.checkSeq++
	m.checking = true
	m.checkErr = nil
	m.checkName = hit.Server.Name
	m.status = "running checks…"
	cmd := m.checkCmd()
	if cmd == nil {
		m.checking = false
		m.status = "checks unavailable"
		return m, nil
	}
	return m, tea.Batch(m.spinner.Tick, cmd)
}

func (m ServerModel) handleDetailKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc", "d":
		m.detailMode = false
		m.detailScroll = 0
		return m, nil
	case "q":
		return m, tea.Quit
	case "up", "k":
		if m.detailScroll > 0 {
			m.detailScroll--
		}
		return m, nil
	case "down", "j":
		m.detailScroll++
		return m, nil
	case "pgup":
		m.detailScroll = max(0, m.detailScroll-m.visibleRows())
		return m, nil
	case "pgdown":
		m.detailScroll += m.visibleRows()
		return m, nil
	case "c":
		return m.startCheck()
	}
	return m, nil
}

func (m ServerModel) moveCursor(delta int) (tea.Model, tea.Cmd) {
	if len(m.hits) == 0 {
		return m, nil
	}
	next := m.cursor + delta
	if next < 0 {
		next = 0
	}
	if next >= len(m.hits) {
		next = len(m.hits) - 1
	}
	if next == m.cursor {
		return m, nil
	}
	m.cursor = next
	m.ensureVisible()
	m, checkCmd := m.scheduleCheck()
	return m, tea.Batch(checkCmd, m.checkVisibleCmds())
}

func (m *ServerModel) ensureVisible() {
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

func (m ServerModel) visibleRows() int {
	height := max(20, m.height)
	return max(4, height-8)
}

func (m ServerModel) selected() (servers.Hit, bool) {
	if m.cursor < 0 || m.cursor >= len(m.hits) {
		return servers.Hit{}, false
	}
	return m.hits[m.cursor], true
}

func (m ServerModel) openCmd() tea.Cmd {
	hit, ok := m.selected()
	if !ok {
		return nil
	}
	if m.opts.OpenWeb == nil {
		m.checkSeq++
		m.checking = true
		return tea.Batch(m.spinner.Tick, m.checkCmd())
	}
	name := hit.Server.Name
	query := m.query
	open := m.opts.OpenWeb
	return func() tea.Msg {
		_, err := open(name, query)
		return actionDoneMsg{label: "web", err: err}
	}
}

func (m ServerModel) View() string {
	if m.help {
		return m.helpView()
	}
	if m.diagMode {
		return m.diagView()
	}
	if m.form != nil {
		return m.formView()
	}
	width := max(60, m.width)
	height := max(20, m.height)
	header := m.headerView(width)
	footer := m.footerView(width)
	bodyHeight := height - lipgloss.Height(header) - lipgloss.Height(footer) - 1
	if bodyHeight < 6 {
		bodyHeight = 6
	}
	if m.detailMode {
		return strings.Join([]string{header, m.detailView(width, bodyHeight), footer}, "\n")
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

func (m ServerModel) headerView(width int) string {
	title := styleTitle.Render("hop") + styleSubtitle.Render("  ·  VMs & servers")
	var queryLine string
	if m.editing {
		queryLine = m.input.View()
	} else if m.query == "" {
		queryLine = stylePrompt.Render("› ") + styleMuted.Render("(all servers)") + styleDim.Render("   / to edit")
	} else {
		queryLine = stylePrompt.Render("› ") + styleQuery.Render(clip(m.query, max(8, width-26))) + styleDim.Render("   / to edit")
	}
	parts := []string{}
	switch {
	case m.err != nil:
		parts = append(parts, styleErr.Render("error: "+clip(m.err.Error(), max(24, width/2))))
	case m.loading:
		parts = append(parts, m.spinner.View()+" searching")
	default:
		parts = append(parts, fmt.Sprintf("%d servers", len(m.hits)))
	}
	if m.checking {
		parts = append(parts, m.spinner.View()+styleDim.Render(" checks…"))
	}
	if m.status != "" {
		parts = append(parts, styleDim.Render(clip(m.status, max(18, width/3))))
	}
	return strings.Join([]string{title, queryLine, strings.Join(parts, styleDim.Render("  ·  "))}, "\n")
}

func (m ServerModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("SERVERS  %d", len(m.hits)), width-4))}
	if len(m.hits) == 0 {
		if m.loading {
			content = append(content, styleMuted.Render("  searching..."))
		} else {
			content = append(content, styleMuted.Render("  no servers found"))
		}
	}
	offset := m.offset
	if offset > len(m.hits) {
		offset = len(m.hits)
	}
	for i := offset; i < len(m.hits) && len(content) < rows+1; i++ {
		hit := m.hits[i]
		server := hit.Server
		status := m.serverStatusFor(server.Name)
		badge := statusMarker(status) + " " + statusWord(status)
		nameWidth := max(10, width/3-4)
		line := badge + " " + padRight(clip(server.Name, nameWidth), nameWidth)
		meta := server.Env
		if meta == "" {
			meta = server.Host
		}
		line += " " + styleMuted.Render(clip(meta, max(6, width/3-6)))
		tags := strings.Join(server.Tags, ",")
		if tags != "" {
			remaining := width - 4 - lipgloss.Width(line) - 2
			if remaining > 4 {
				line += " " + styleDim.Render(clip(tags, remaining))
			}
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

func (m ServerModel) previewView(width, height int) string {
	hit, ok := m.selected()
	if !ok {
		return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a server"))
	}
	server := hit.Server
	status := m.serverStatusFor(server.Name)
	statusLine := styleMuted.Render("status  ") + statusMarker(status) + " " + statusText(status)
	if check, ok := m.checks[server.Name]; ok {
		statusLine += styleDim.Render("  " + check.CheckedAt.Format("15:04:05"))
	} else if m.checking && m.checkName == server.Name {
		statusLine += styleDim.Render("  checking…")
	} else {
		statusLine += styleDim.Render("  auto-check…")
	}
	lines := []string{
		styleTitle.Render(server.Name) + " " + styleDim.Render("· "+dashTUI(server.Source)),
		styleMuted.Render("env " + dashTUI(server.Env) + "  ·  host " + dashTUI(server.Host)),
		statusLine,
		"",
		styleSection.Render("SSH"),
		styleMuted.Render("target  ") + dashTUI(server.SSH),
		styleMuted.Render("host    ") + dashTUI(server.Host) + styleDim.Render(fmt.Sprintf(":%d", server.Port)),
		styleMuted.Render("user    ") + dashTUI(server.User),
		styleMuted.Render("bastion ") + dashTUI(server.ProxyJump),
		styleMuted.Render("command ") + styleQuery.Render(fmt.Sprintf("ssh %s", dashTUI(server.SSH))),
		"",
		styleSection.Render("TAGS"),
		dashTUI(strings.Join(server.Tags, " · ")),
		"",
		styleSection.Render("CHECKS"),
	}
	if m.checkErr != nil {
		lines = append(lines, styleErr.Render("error: "+clip(m.checkErr.Error(), width-6)))
	} else if m.checking {
		lines = append(lines, m.spinner.View()+" running HTTP, ping, TCP and SSH checks…")
	} else if m.check == nil || m.checkName != server.Name {
		lines = append(lines, styleDim.Render("press c to run checks"))
	} else {
		lines = append(lines,
			metricsLine(server, m.check.Metrics, width-6),
			checkLine("health ", m.check.Health, width-6),
		)
		info := m.check.Machine
		if info.Error != "" && !info.OK {
			lines = append(lines, styleErr.Render("machine: "+clip(info.Error, width-8)))
		} else if info.OK {
			machine := fmt.Sprintf("%s · %s · load %s", dashTUI(info.OS), dashTUI(info.Uptime), dashTUI(info.Load))
			lines = append(lines, styleMuted.Render("machine  ")+clip(machine, width-10))
			lines = append(lines, resourceLine("ram", servers.FormatBytes(uint64(info.MemoryUsed)), int64(info.MemoryUsed), int64(info.MemoryTotal), "", func(v int64) string { return servers.FormatBytes(uint64(v)) }, width-6))
			lines = append(lines, resourceLine("disk", servers.FormatBytes(uint64(info.DiskUsed)), int64(info.DiskUsed), int64(info.DiskTotal), "", func(v int64) string { return servers.FormatBytes(uint64(v)) }, width-6))
			if len(info.FailedUnits) > 0 {
				lines = append(lines, styleWarn.Render("failed   ")+clip(strings.Join(info.FailedUnits, ", "), width-10))
			}
		}
		network := m.check.Network
		if network.Checked {
			ping := "no response"
			if network.Ping.OK {
				ping = fmt.Sprintf("%dms", network.Ping.LatencyMS)
			} else if network.Reachable {
				ping = "tcp only"
			}
			ports := make([]string, 0, len(network.Ports))
			for _, port := range network.Ports {
				state := "closed"
				if port.Open {
					state = "open"
				} else if port.State != "" {
					state = port.State
				}
				ports = append(ports, fmt.Sprintf("%d %s", port.Port, state))
			}
			line := "network  " + ping
			if len(ports) > 0 {
				line += " · " + strings.Join(ports, " · ")
			}
			style := styleMuted
			if !network.Reachable {
				style = styleErr
			}
			lines = append(lines, style.Render(clip(line, width-4)))
		}
	}
	lines = append(lines, "")
	lines = append(lines, styleDim.Render("enter web · s ssh · c checks · d details · y copy · / search"))
	for len(lines) < height {
		lines = append(lines, "")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines, "\n"))
}

func (m ServerModel) detailView(width, height int) string {
	hit, ok := m.selected()
	if !ok {
		return styleBox.Width(width - 2).Height(height).Render(styleMuted.Render("select a server"))
	}
	server := hit.Server
	check, checked := m.checks[server.Name]
	status := m.serverStatusFor(server.Name)
	lines := []string{
		styleTitle.Render(server.Name) + styleDim.Render("  ·  details"),
		styleMuted.Render("env " + dashTUI(server.Env) + "  ·  host " + dashTUI(server.Host) + "  ·  source " + dashTUI(server.Source)),
		styleMuted.Render("status  ") + statusMarker(status) + " " + statusText(status) + detailCheckStamp(check, checked),
		"",
		styleSection.Render("MACHINE"),
	}
	info := check.Machine
	switch {
	case !checked:
		if m.checking && m.checkName == server.Name {
			lines = append(lines, m.spinner.View()+" checking…")
		} else {
			lines = append(lines, styleDim.Render("no check yet · press c"))
		}
	case info.Error != "" && !info.OK:
		lines = append(lines, styleErr.Render("error    "+clip(info.Error, width-12)))
	case info.OK:
		lines = append(lines,
			detailKV("os", clip(dashTUI(info.OS), width-12)),
			detailKV("hostname", clip(dashTUI(info.Hostname), width-12)),
			detailKV("kernel", clip(dashTUI(info.Kernel), width-12)),
			detailKV("uptime", clip(dashTUI(info.Uptime), width-12)),
			detailKV("load", clip(dashTUI(info.Load), width-12)),
			detailKV("cpus", fmt.Sprintf("%d", info.CPUs)),
			resourceLine("ram", servers.FormatBytes(uint64(info.MemoryUsed)), int64(info.MemoryUsed), int64(info.MemoryTotal), "", func(v int64) string { return servers.FormatBytes(uint64(v)) }, width-4),
			resourceLine("disk", servers.FormatBytes(uint64(info.DiskUsed)), int64(info.DiskUsed), int64(info.DiskTotal), "", func(v int64) string { return servers.FormatBytes(uint64(v)) }, width-4),
		)
		if len(info.FailedUnits) > 0 {
			lines = append(lines, styleWarn.Render(fmt.Sprintf("%-9s", "failed"))+clip(strings.Join(info.FailedUnits, ", "), width-12))
		}
	default:
		lines = append(lines, styleDim.Render("no machine data"))
	}

	lines = append(lines, "", styleSection.Render("NETWORK"))
	network := check.Network
	switch {
	case !checked:
		lines = append(lines, styleDim.Render("waiting for checks…"))
	case !network.Checked:
		lines = append(lines, styleDim.Render("disabled"))
	default:
		ping := "no response"
		if network.Ping.OK {
			ping = fmt.Sprintf("%dms", network.Ping.LatencyMS)
		} else if network.Reachable {
			ping = "tcp only"
		}
		lines = append(lines,
			detailKV("target", clip(dashTUI(network.Target), width-12)),
			detailKV("ping", ping),
			detailKV("reachable", fmt.Sprintf("%t", network.Reachable)),
		)
		for _, port := range network.Ports {
			state := "closed"
			if port.Open {
				state = "open"
			} else if port.State != "" {
				state = port.State
			}
			lines = append(lines, detailKV(fmt.Sprintf("port %d", port.Port), state))
		}
	}

	lines = append(lines, "", styleSection.Render("HTTP"))
	if checked {
		lines = append(lines, metricsLine(server, check.Metrics, width-6), checkLine("health ", check.Health, width-6))
	} else {
		lines = append(lines, styleDim.Render("waiting for checks…"))
	}

	lines = append(lines, "", styleSection.Render("SSH"))
	lines = append(lines,
		detailKV("target", clip(dashTUI(server.SSH), width-12)),
		detailKV("user", clip(dashTUI(server.User), width-12)),
		detailKV("bastion", clip(dashTUI(server.ProxyJump), width-12)),
		detailKV("command", clip("ssh "+dashTUI(server.SSH), width-12)),
	)
	if len(server.Tags) > 0 {
		lines = append(lines, "", styleSection.Render("TAGS"), clip(dashTUI(strings.Join(server.Tags, " · ")), width-4))
	}
	lines = append(lines, "", styleDim.Render("↑↓ scroll · c checks · esc/d close"))

	visible := max(1, height)
	maxScroll := max(0, len(lines)-visible)
	start := min(m.detailScroll, maxScroll)
	end := min(len(lines), start+visible)
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(lines[start:end], "\n"))
}

func detailCheckStamp(check servers.Check, checked bool) string {
	if !checked {
		return ""
	}
	return styleDim.Render("  " + check.CheckedAt.Format("2006-01-02 15:04:05"))
}

func detailKV(key, value string) string {
	return styleMuted.Render(fmt.Sprintf("%-10s", key)) + value
}

func metricsLine(server servers.Server, check servers.HTTPCheck, width int) string {
	if server.MetricsDisabled {
		return styleMuted.Render("metrics ") + styleDim.Render("disabled")
	}
	return checkLine("metrics", check, width)
}

func checkLine(label string, check servers.HTTPCheck, width int) string {
	value := "not configured"
	style := styleDim
	if check.URL != "" {
		if check.OK {
			value = fmt.Sprintf("ok %d · %dms", check.StatusCode, check.LatencyMS)
			style = styleOK
		} else {
			value = check.Error
			if value == "" {
				value = fmt.Sprintf("error %d · %dms", check.StatusCode, check.LatencyMS)
			}
			style = styleErr
		}
	}
	value = clip(value, max(10, width-len(label)-4))
	return styleMuted.Render(label+" ") + style.Render(value)
}

func (m ServerModel) footerView(width int) string {
	keys := [][2]string{
		{"↑↓", "move"}, {"/", "search"}, {"enter", "web"}, {"s", "ssh"},
		{"a", "add"}, {"e", "edit"}, {"D", "delete"}, {"c", "checks"}, {"d", "details"},
		{"t", "troubleshoot"}, {"y", "copy"}, {"r", "reload"}, {"?", "help"}, {"q", "quit"},
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	return styleDim.Render(strings.Repeat("─", max(1, width))) + "\n" + clip(strings.Join(parts, "  "), width)
}

func (m ServerModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · VMs & servers"),
		"",
		styleHelpKey.Render("↑↓ / j k") + styleDim.Render("     move selection"),
		styleHelpKey.Render("/ or i") + styleDim.Render("      edit search tags"),
		styleHelpKey.Render("enter / o") + styleDim.Render("   open the unified web UI"),
		styleHelpKey.Render("s") + styleDim.Render("           open SSH"),
		styleHelpKey.Render("c") + styleDim.Render("           run HTTP, ping, TCP and SSH checks"),
		styleHelpKey.Render("d") + styleDim.Render("           full machine, network and HTTP details"),
		styleHelpKey.Render("t") + styleDim.Render("           open live diagnostics for the selected VM"),
		styleHelpKey.Render("a") + styleDim.Render("           add a VM"),
		styleHelpKey.Render("e") + styleDim.Render("           edit the selected VM"),
		styleHelpKey.Render("D") + styleDim.Render("           delete the selected VM"),
		styleHelpKey.Render("y") + styleDim.Render("           copy the SSH command"),
		styleHelpKey.Render("r") + styleDim.Render("           reload the inventory"),
		styleHelpKey.Render("g / G") + styleDim.Render("       first / last"),
		styleHelpKey.Render("q") + styleDim.Render("           quit"),
		"",
		styleDim.Render("The vm tag is treated as a selector: it switches to server mode."),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}

func (m ServerModel) serverStatusFor(name string) servers.Status {
	if check, ok := m.checks[name]; ok {
		return servers.StatusOf(&check)
	}
	return servers.StatusOf(nil)
}

func statusMarker(status servers.Status) string {
	switch status.Level {
	case "ok":
		return styleOK.Render("●")
	case "warn":
		return styleWarn.Render("●")
	case "err":
		return styleErr.Render("●")
	default:
		return styleDim.Render("○")
	}
}

func statusText(status servers.Status) string {
	switch status.Level {
	case "ok":
		return styleOK.Render(status.Text)
	case "warn":
		return styleWarn.Render(status.Text)
	case "err":
		return styleErr.Render(status.Text)
	default:
		return styleDim.Render(status.Text)
	}
}

func statusWord(status servers.Status) string {
	switch status.Level {
	case "ok":
		return styleOK.Render(fmt.Sprintf("%-4s", "up"))
	case "warn":
		return styleWarn.Render(fmt.Sprintf("%-4s", "warn"))
	case "err":
		return styleErr.Render(fmt.Sprintf("%-4s", "down"))
	default:
		return styleDim.Render(fmt.Sprintf("%-4s", "?"))
	}
}

func dashTUI(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}
