package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/diag"
)

const diagLiveInterval = 15 * time.Second

type DiagnosticsOptions struct {
	Engine *diag.Engine
	Apps   []config.AppConfig
	Live   bool

	Save     func(config.AppConfig) error
	Remove   func(string) error
	Reload   func() ([]config.AppConfig, error)
	OpenLog  func(path, server string) tea.Cmd
	CopyText func(string) error
}

var appFieldLabels = []string{
	"name", "title", "icon", "description", "env", "host", "port",
	"health_url", "metrics_url", "server / connection", "log_path", "version_url", "tags", "log_keywords",
}

type appForm struct {
	originalName string
	inputs       []textinput.Model
	focus        int
	err          string
}

func newAppForm(app *config.AppConfig) *appForm {
	values := make([]string, len(appFieldLabels))
	if app != nil {
		values[0] = app.Name
		values[1] = app.Title
		values[2] = app.Icon
		values[3] = app.Description
		values[4] = app.Env
		values[5] = app.Host
		if app.Port > 0 {
			values[6] = strconv.Itoa(app.Port)
		}
		values[7] = app.HealthURL
		values[8] = app.MetricsURL
		values[9] = app.Server
		values[10] = strings.Join(app.LogFiles(), ", ")
		values[11] = app.VersionURL
		values[12] = strings.Join(app.Tags, ", ")
		values[13] = strings.Join(app.LogKeywords, ", ")
	}
	placeholders := []string{
		"ex: checkout-api", "ex: Checkout API", "ex: 🛒 or https://example.com/icon.svg",
		"ex: Payments service", "ex: prod", "ex: 127.0.0.1", "ex: 8080",
		"ex: http://127.0.0.1:8080/healthz", "ex: http://127.0.0.1:8080/metrics",
		"ex: local (empty) or prod-api", "ex: /var/log/checkout/*.log, /var/log/checkout/worker.log",
		"ex: http://127.0.0.1:8080/version", "ex: backend, critical", "ex: timeout, connection refused, OOM",
	}
	limits := []int{80, 120, 200, 240, 40, 120, 6, 400, 400, 120, 300, 400, 200, 300}
	inputs := make([]textinput.Model, len(appFieldLabels))
	for i := range inputs {
		input := textinput.New()
		input.Prompt = ""
		input.Placeholder = placeholders[i]
		input.CharLimit = limits[i]
		input.Width = 72
		input.SetValue(values[i])
		inputs[i] = input
	}
	form := &appForm{inputs: inputs}
	if app != nil {
		form.originalName = app.Name
	}
	form.focusField(0)
	return form
}

func (f *appForm) focusField(index int) {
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

func (f *appForm) resize(width int) {
	for i := range f.inputs {
		f.inputs[i].Width = max(24, min(100, width-30))
	}
}

type DiagnosticsModel struct {
	engine *diag.Engine
	apps   []config.AppConfig

	save     func(config.AppConfig) error
	remove   func(string) error
	reload   func() ([]config.AppConfig, error)
	openLog  func(path, server string) tea.Cmd
	copyText func(string) error

	spinner spinner.Model
	width   int
	height  int

	reports  []*diag.Report
	cursor   int
	offset   int
	loading  bool
	err      error
	status   string
	help     bool
	live     bool
	lastAt   time.Time
	duration time.Duration
	runSeq   int
	tickSeq  int

	form          *appForm
	confirmDelete bool
}

type diagRunMsg struct {
	seq      int
	reports  []*diag.Report
	duration time.Duration
	err      error
}

type diagAppTickMsg struct {
	seq int
}

type diagCopyMsg struct {
	text string
	err  error
}

// DiagnosticsStatusMsg lets callers surface an action result in the TUI status
// bar without knowing model internals.
type DiagnosticsStatusMsg struct {
	Text string
	Err  error
}

func ensureDiagEngine(engine *diag.Engine) *diag.Engine {
	if engine != nil {
		return engine
	}
	fallback, _ := diag.NewEngine(config.Diagnostics{})
	return fallback
}

func NewDiagnostics(opts DiagnosticsOptions) DiagnosticsModel {
	return DiagnosticsModel{
		engine:   ensureDiagEngine(opts.Engine),
		apps:     opts.Apps,
		save:     opts.Save,
		remove:   opts.Remove,
		reload:   opts.Reload,
		openLog:  opts.OpenLog,
		copyText: opts.CopyText,
		spinner:  newSpinner(),
		width:    140,
		height:   38,
		live:     opts.Live,
		loading:  len(opts.Apps) > 0,
	}
}

func (m DiagnosticsModel) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick}
	if len(m.apps) > 0 {
		cmds = append(cmds, m.runCmd())
		if m.live {
			cmds = append(cmds, m.tickCmd())
		}
	}
	return tea.Batch(cmds...)
}

func (m DiagnosticsModel) runCmd() tea.Cmd {
	if m.engine == nil {
		return func() tea.Msg { return diagRunMsg{err: errors.New("diagnostics engine unavailable")} }
	}
	if len(m.apps) == 0 {
		return func() tea.Msg { return diagRunMsg{err: errors.New("no applications configured; add an apps: section")} }
	}
	seq := m.runSeq
	engine := m.engine
	apps := append([]config.AppConfig(nil), m.apps...)
	return func() tea.Msg {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		reports := engine.DiagnoseApps(ctx, apps)
		sortDiagReports(reports)
		return diagRunMsg{seq: seq, reports: reports, duration: time.Since(start)}
	}
}

func (m *DiagnosticsModel) tickCmd() tea.Cmd {
	m.tickSeq++
	seq := m.tickSeq
	return tea.Tick(diagLiveInterval, func(time.Time) tea.Msg {
		return diagAppTickMsg{seq: seq}
	})
}

func (m DiagnosticsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case diagRunMsg:
		if msg.seq != m.runSeq {
			return m, nil
		}
		m.loading = false
		m.err = msg.err
		if msg.err == nil {
			m.reports = msg.reports
			m.duration = msg.duration
			m.lastAt = time.Now()
			if m.cursor >= len(m.reports) {
				m.cursor = max(0, len(m.reports)-1)
			}
			m.status = fmt.Sprintf("%d apps checked in %s", len(m.reports), diagDuration(msg.duration))
		} else {
			m.status = "diagnostics: " + msg.err.Error()
		}
		return m, nil
	case diagCopyMsg:
		if msg.err != nil {
			m.status = msg.text + ": " + msg.err.Error()
		} else {
			m.status = msg.text
		}
		return m, nil
	case DiagnosticsStatusMsg:
		if msg.Err != nil {
			m.status = msg.Text + ": " + msg.Err.Error()
		} else {
			m.status = msg.Text
		}
		return m, nil
	case diagAppTickMsg:
		if msg.seq != m.tickSeq || !m.live {
			return m, nil
		}
		next := m.tickCmd()
		if m.loading {
			return m, next
		}
		m.runSeq++
		m.loading = true
		m.err = nil
		return m, tea.Batch(next, m.runCmd())
	}
	return m, nil
}

func (m DiagnosticsModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.form != nil {
		return m.handleFormKey(msg)
	}
	if m.confirmDelete {
		switch key {
		case "y", "enter":
			return m.deleteSelectedApp()
		case "n", "esc":
			m.confirmDelete = false
			m.status = ""
		}
		return m, nil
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
		return m, nil
	case "r":
		m.runSeq++
		m.loading = true
		m.err = nil
		return m, tea.Batch(m.spinner.Tick, m.runCmd())
	case "a":
		if m.save != nil {
			m.form = newAppForm(nil)
			m.form.resize(m.width)
			m.status = ""
		}
		return m, nil
	case "e":
		if m.save != nil {
			if report := m.selectedReport(); report != nil {
				if entry, ok := m.appByName(report.Target); ok {
					m.form = newAppForm(&entry)
					m.form.resize(m.width)
					m.status = ""
				}
			}
		}
		return m, nil
	case "d":
		if m.remove != nil {
			if m.selectedReport() != nil {
				m.confirmDelete = true
				m.status = ""
			}
		}
		return m, nil
	case "l":
		m.live = !m.live
		if m.live {
			m.runSeq++
			m.loading = true
			m.err = nil
			return m, tea.Batch(m.spinner.Tick, m.tickCmd(), m.runCmd())
		}
		m.tickSeq++
		m.status = "live refresh paused"
		return m, nil
	case "y":
		if m.copyText == nil {
			return m, nil
		}
		report := m.selectedReport()
		if report == nil {
			return m, nil
		}
		entry, ok := m.appByName(report.Target)
		if !ok || len(entry.Dependencies) == 0 {
			return m, nil
		}
		dep := entry.Dependencies[0]
		copyText := m.copyText
		return m, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			dsn, err := dep.Resolve(ctx)
			if err != nil {
				return diagCopyMsg{text: "copy " + dep.Name, err: err}
			}
			if err := copyText(dsn); err != nil {
				return diagCopyMsg{text: "copy " + dep.Name, err: err}
			}
			return diagCopyMsg{text: "copied " + dep.Name + " connection info"}
		}
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		if m.openLog == nil {
			return m, nil
		}
		report := m.selectedReport()
		if report == nil {
			return m, nil
		}
		entry, ok := m.appByName(report.Target)
		if !ok {
			return m, nil
		}
		files := entry.LogFiles()
		index := int(key[0] - '1')
		if index < 0 || index >= len(files) {
			return m, nil
		}
		return m, m.openLog(files[index], entry.Server)
	case "up", "k":
		return m.moveCursor(-1), nil
	case "down", "j":
		return m.moveCursor(1), nil
	case "pgup":
		m.cursor = max(0, m.cursor-m.visibleRows())
		return m, nil
	case "pgdown":
		m.cursor = min(max(0, len(m.reports)-1), m.cursor+m.visibleRows())
		return m, nil
	case "g":
		m.cursor = 0
		return m, nil
	case "G":
		m.cursor = max(0, len(m.reports)-1)
		return m, nil
	case "home":
		m.offset = 0
		return m, nil
	case "end":
		if report := m.selectedReport(); report != nil {
			m.offset = max(0, len(report.Findings)-1)
		}
		return m, nil
	}
	return m, nil
}

func (m DiagnosticsModel) handleFormKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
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
		return m.saveAppForm()
	}
	var cmd tea.Cmd
	input := m.form.inputs[m.form.focus]
	input, cmd = input.Update(msg)
	m.form.inputs[m.form.focus] = input
	m.form.err = ""
	return m, cmd
}

func (m DiagnosticsModel) saveAppForm() (tea.Model, tea.Cmd) {
	form := m.form
	name := strings.TrimSpace(form.inputs[0].Value())
	if name == "" {
		form.err = "application name is required"
		form.focusField(0)
		return m, nil
	}
	port := 0
	if raw := strings.TrimSpace(form.inputs[6].Value()); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			form.err = "port must be a positive number"
			form.focusField(6)
			return m, nil
		}
		port = value
	}
	if m.save == nil {
		form.err = "saving is not available"
		return m, nil
	}
	entry := config.AppConfig{
		Name:        name,
		Title:       strings.TrimSpace(form.inputs[1].Value()),
		Icon:        strings.TrimSpace(form.inputs[2].Value()),
		Description: strings.TrimSpace(form.inputs[3].Value()),
		Env:         strings.TrimSpace(form.inputs[4].Value()),
		Host:        strings.TrimSpace(form.inputs[5].Value()),
		Port:        port,
		HealthURL:   strings.TrimSpace(form.inputs[7].Value()),
		MetricsURL:  strings.TrimSpace(form.inputs[8].Value()),
		Server:      strings.TrimSpace(form.inputs[9].Value()),
		LogPaths:    splitLinkKeywords(form.inputs[10].Value()),
		VersionURL:  strings.TrimSpace(form.inputs[11].Value()),
		Tags:        splitLinkKeywords(form.inputs[12].Value()),
		LogKeywords: splitLinkKeywords(form.inputs[13].Value()),
	}
	if len(entry.LogPaths) > 0 {
		entry.LogPath = entry.LogPaths[0]
	}
	if form.originalName != "" {
		if existing, ok := m.appByName(form.originalName); ok {
			entry.LogPattern = existing.LogPattern
			entry.LogSince = existing.LogSince
			entry.Timeout = existing.Timeout
			entry.VersionCommand = existing.VersionCommand
			entry.HealthType = existing.HealthType
			entry.HealthStatus = existing.HealthStatus
			entry.Probes = existing.Probes
			entry.Links = existing.Links
			entry.Commands = existing.Commands
			entry.Components = existing.Components
			entry.Servers = existing.Servers
			entry.Kubernetes = existing.Kubernetes
			entry.Dependencies = existing.Dependencies
		}
	}
	if err := m.save(entry); err != nil {
		form.err = err.Error()
		return m, nil
	}
	warning := ""
	if form.originalName != "" && !strings.EqualFold(form.originalName, name) && m.remove != nil {
		if err := m.remove(form.originalName); err != nil {
			warning = "renamed, but old entry not removed: " + err.Error()
		}
	}
	m.form = nil
	m.status = "saved " + name
	if m.reload != nil {
		if apps, err := m.reload(); err == nil {
			m.apps = apps
		}
	} else {
		m.upsertLocalApp(entry)
		if form.originalName != "" && !strings.EqualFold(form.originalName, name) {
			m.removeLocalApp(form.originalName)
		}
	}
	m.runSeq++
	m.loading = true
	m.err = nil
	cmd := tea.Batch(m.spinner.Tick, m.runCmd())
	if warning != "" {
		m.status = warning
	}
	return m, cmd
}

func (m DiagnosticsModel) deleteSelectedApp() (tea.Model, tea.Cmd) {
	report := m.selectedReport()
	m.confirmDelete = false
	if report == nil || m.remove == nil {
		return m, nil
	}
	name := report.Target
	if err := m.remove(name); err != nil {
		m.status = "delete: " + err.Error()
		return m, nil
	}
	m.status = "deleted " + name
	if m.reload != nil {
		if apps, err := m.reload(); err == nil {
			m.apps = apps
		} else {
			m.status = "deleted; reload: " + err.Error()
		}
	} else {
		m.removeLocalApp(name)
	}
	m.runSeq++
	m.loading = true
	m.err = nil
	return m, tea.Batch(m.spinner.Tick, m.runCmd())
}

func (m DiagnosticsModel) appByName(name string) (config.AppConfig, bool) {
	for _, app := range m.apps {
		if strings.EqualFold(app.Name, name) {
			return app, true
		}
	}
	return config.AppConfig{}, false
}

func (m *DiagnosticsModel) upsertLocalApp(entry config.AppConfig) {
	for i := range m.apps {
		if strings.EqualFold(m.apps[i].Name, entry.Name) {
			m.apps[i] = entry
			return
		}
	}
	m.apps = append(m.apps, entry)
}

func (m *DiagnosticsModel) removeLocalApp(name string) {
	for i := range m.apps {
		if strings.EqualFold(m.apps[i].Name, name) {
			m.apps = append(m.apps[:i], m.apps[i+1:]...)
			return
		}
	}
}

func (m DiagnosticsModel) emptyHint() string {
	if m.save != nil {
		return "\n\nPress a to add one."
	}
	return ""
}

func (m DiagnosticsModel) formView() string {
	width := max(70, m.width)
	title := "add application"
	if m.form.originalName != "" {
		title = "edit " + m.form.originalName
	}
	lines := []string{styleTitle.Render("hop · " + title), ""}
	for i, label := range appFieldLabels {
		lines = append(lines, formFieldLabel(label, i == 0, i == m.form.focus))
		lines = append(lines, m.form.inputs[i].View())
	}
	if m.form.err != "" {
		lines = append(lines, "", styleErr.Render(m.form.err))
	}
	lines = append(lines, "", styleDim.Render(formSubmitHint(len(appFieldLabels), false, "save")))
	return styleBoxActive.Width(max(70, min(150, width-4))).Render(strings.Join(lines, "\n"))
}

func (m DiagnosticsModel) moveCursor(delta int) DiagnosticsModel {
	if len(m.reports) == 0 {
		return m
	}
	next := m.cursor + delta
	if next < 0 {
		next = 0
	}
	if next >= len(m.reports) {
		next = len(m.reports) - 1
	}
	m.cursor = next
	m.offset = 0
	return m
}

func (m DiagnosticsModel) visibleRows() int {
	return max(4, m.height-10)
}

func (m DiagnosticsModel) selectedReport() *diag.Report {
	if m.cursor < 0 || m.cursor >= len(m.reports) {
		return nil
	}
	return m.reports[m.cursor]
}

func (m DiagnosticsModel) View() string {
	if m.form != nil {
		return m.formView()
	}
	if m.help {
		return m.helpView()
	}
	width := max(80, m.width)
	height := max(24, m.height)
	header := m.headerView(width)
	footer := m.footerView(width)
	bodyHeight := height - lipgloss.Height(header) - lipgloss.Height(footer) - 1
	if bodyHeight < 8 {
		bodyHeight = 8
	}
	if len(m.apps) == 0 {
		body := styleBox.Width(width - 2).Height(bodyHeight).Render(styleMuted.Render(
			"No applications configured.\n\nAdd an apps: section with a name, port, health_url or log_path:\n\n  apps:\n    - name: checkout-api\n      port: 8080\n      log_path: /var/log/checkout/app.log" + m.emptyHint()))
		return strings.Join([]string{header, body, footer}, "\n")
	}
	listWidth := 52
	if width < 120 {
		listWidth = max(38, width*42/100)
	}
	panelWidth := width - listWidth - 1
	if panelWidth < 42 {
		panelWidth = 42
		listWidth = max(30, width-panelWidth-1)
	}
	var links []config.RenderedAppLink
	var logPaths []string
	var dependencies []config.AppDependencyConfig
	if report := m.selectedReport(); report != nil {
		if entry, ok := m.appByName(report.Target); ok {
			links = entry.RenderedLinks()
			logPaths = entry.LogFiles()
			dependencies = entry.Dependencies
		}
	}
	body := lipgloss.JoinHorizontal(lipgloss.Top, m.listView(listWidth, bodyHeight), " ", diagPanelView(m.selectedReport(), m.loading, m.err, links, logPaths, dependencies, panelWidth, bodyHeight, m.offset))
	return strings.Join([]string{header, body, footer}, "\n")
}

func (m DiagnosticsModel) headerView(width int) string {
	title := styleTitle.Render("hop") + styleSubtitle.Render("  ·  application diagnostics")
	parts := []string{fmt.Sprintf("%d apps", len(m.apps))}
	if m.loading {
		parts = append(parts, m.spinner.View()+" running probes")
	} else if m.err != nil {
		parts = append(parts, styleErr.Render("error"))
	} else {
		critical, warning, healthy := diagCounts(m.reports)
		if critical > 0 {
			parts = append(parts, styleErr.Render(fmt.Sprintf("%d critical", critical)))
		}
		if warning > 0 {
			parts = append(parts, styleWarn.Render(fmt.Sprintf("%d warning", warning)))
		}
		if healthy > 0 {
			parts = append(parts, styleOK.Render(fmt.Sprintf("%d ok", healthy)))
		}
	}
	if m.live {
		parts = append(parts, styleChipOK.Render("live "+diagLiveInterval.String()))
	} else {
		parts = append(parts, styleDim.Render("paused"))
	}
	if m.confirmDelete {
		name := ""
		if report := m.selectedReport(); report != nil {
			name = report.Target
		}
		parts = append(parts, styleWarn.Render("delete "+name+"? y/N"))
	}
	if !m.lastAt.IsZero() {
		parts = append(parts, styleDim.Render("checked "+m.lastAt.Local().Format("15:04:05")+" · "+diagDuration(m.duration)))
	}
	if m.status != "" {
		parts = append(parts, styleDim.Render(clip(m.status, max(20, width/3))))
	}
	return strings.Join([]string{title, strings.Join(parts, styleDim.Render("  ·  "))}, "\n")
}

func (m DiagnosticsModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("APPLICATIONS  %d", len(m.reports)), width-4))}
	if len(m.reports) == 0 {
		if m.loading {
			content = append(content, styleMuted.Render("  running probes in parallel…"))
		} else if m.err != nil {
			content = append(content, styleErr.Render("  "+clip(m.err.Error(), width-6)))
		} else {
			content = append(content, styleMuted.Render("  no report"))
		}
	}
	for i, report := range m.reports {
		if len(content) >= rows+1 {
			break
		}
		okProbes := 0
		for _, probe := range report.Probes {
			if probe.OK {
				okProbes++
			}
		}
		name := clip(report.Target, 22)
		if entry, ok := m.appByName(report.Target); ok {
			if icon := strings.TrimSpace(entry.Icon); icon != "" {
				name = clip(icon+" "+name, 24)
			}
		}
		line := fmt.Sprintf("%s  %-24s %-8s %d/%d probes %d findings %s",
			diagSeverityChip(report.Verdict), name, dashTUI(report.Env),
			okProbes, len(report.Probes), len(report.Findings), diagDuration(report.Duration))
		line = clip(line, width-6)
		if i == m.cursor {
			content = append(content, styleCursor.Render("▸ ")+styleSelected.Render(line))
		} else {
			content = append(content, "  "+line)
		}
	}
	for len(content) < rows {
		content = append(content, "")
	}
	return styleBox.Width(width - 2).Height(height).Render(strings.Join(content, "\n"))
}

func (m DiagnosticsModel) footerView(width int) string {
	keys := [][2]string{
		{"↑↓", "select"}, {"r", "run probes"}, {"l", "live on/off"},
	}
	if m.save != nil {
		keys = append(keys, [2]string{"a", "add"}, [2]string{"e", "edit"})
	}
	if m.remove != nil {
		keys = append(keys, [2]string{"d", "delete"})
	}
	if m.openLog != nil {
		keys = append(keys, [2]string{"1-9", "open log"})
	}
	if m.copyText != nil {
		keys = append(keys, [2]string{"y", "copy dependency"})
	}
	keys = append(keys,
		[2]string{"pgup/pgdn", "scroll findings"}, [2]string{"g/G", "first/last"},
		[2]string{"?", "help"}, [2]string{"q", "quit"},
	)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	return styleDim.Render(strings.Repeat("─", max(1, width-2))) + "\n" + clip(strings.Join(parts, "  "), width-2)
}

func (m DiagnosticsModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · application diagnostics"),
		"",
		styleSection.Render("RUN"),
		"  probes run in parallel goroutines for every configured app",
		"  HTTP, TCP, log and command probes are merged with custom diagnostic checks",
		"",
		styleSection.Render("KEYS"),
		"  " + styleHelpKey.Render(padRight("↑↓ / j k", 12)) + " select an app",
		"  " + styleHelpKey.Render(padRight("r", 12)) + " run all probes now",
		"  " + styleHelpKey.Render(padRight("l", 12)) + " toggle live refresh every " + diagLiveInterval.String(),
		"  " + styleHelpKey.Render(padRight("pgup/pgdn", 12)) + " scroll findings in the selected report",
		"  " + styleHelpKey.Render(padRight("1-9", 12)) + " open a local log, or stream a remote log over SSH",
		"  " + styleHelpKey.Render(padRight("y", 12)) + " copy the first dependency connection info",
		"  " + styleHelpKey.Render(padRight("q", 12)) + " quit",
	}
	if m.save != nil || m.remove != nil {
		lines = append(lines, "", styleSection.Render("MANAGE"))
		if m.save != nil {
			lines = append(lines,
				"  "+styleHelpKey.Render(padRight("a", 12))+" add an application",
				"  "+styleHelpKey.Render(padRight("e", 12))+" edit the selected application",
			)
		}
		if m.remove != nil {
			lines = append(lines, "  "+styleHelpKey.Render(padRight("d", 12))+" delete the selected application")
		}
	}
	lines = append(lines,
		"",
		styleDim.Render("Reports are sorted by severity: critical, warning, then healthy."),
	)
	return styleBox.Width(max(70, m.width-2)).Render(strings.Join(lines, "\n"))
}
