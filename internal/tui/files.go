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

	"github.com/SlimaineB/hop/internal/files"
)

// FileOptions wires the file browser TUI to a files.Service.
type FileOptions struct {
	Service     *files.Service
	CopyService *files.Service
	Title       string
	Initial     string
	CatCmd      func(target string) *exec.Cmd
	CopyText    func(string) error
}

type fileListMsg struct {
	seq     int
	target  string
	entries []files.Entry
	err     error
}

type fileCopyMsg struct {
	seq    int
	src    string
	dst    string
	result files.CopyResult
	err    error
}

// FileModel is an interactive local/SSH/S3 browser.
type FileModel struct {
	opts FileOptions

	target  string
	history []string
	entries []files.Entry
	hits    []files.Entry

	query string
	input textinput.Model

	spinner spinner.Model
	width   int
	height  int

	cursor int
	offset int
	seq    int

	loading    bool
	copying    bool
	copySource *files.Entry
	err        error
	editing    bool
	help       bool
	status     string
	notice     string
}

func NewFiles(opts FileOptions) FileModel {
	if opts.Title == "" {
		opts.Title = "files"
	}
	input := textinput.New()
	input.Placeholder = "filter entries"
	input.Prompt = "› "
	input.CharLimit = 200
	input.Width = 72

	model := FileModel{
		opts:    opts,
		target:  strings.TrimSpace(opts.Initial),
		input:   input,
		spinner: newSpinner(),
		width:   110,
		height:  32,
		loading: opts.Service != nil,
	}
	model.applyFilter("")
	return model
}

func (m FileModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.listCmd(m.target))
}

func (m FileModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(24, min(84, m.width-16))
		m.ensureVisible()
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		if m.loading || m.copying {
			return m, cmd
		}
		return m, nil

	case fileListMsg:
		if msg.seq != m.seq {
			return m, nil
		}
		m.loading = false
		m.err = msg.err
		m.target = msg.target
		m.entries = msg.entries
		m.cursor = 0
		m.offset = 0
		m.applyFilter("")
		if msg.err != nil {
			m.status = "list: " + msg.err.Error()
			m.notice = ""
		} else if m.notice != "" {
			m.status = m.notice
			m.notice = ""
		} else {
			m.status = fmt.Sprintf("%d entries", len(msg.entries))
		}
		return m, nil

	case fileCopyMsg:
		m.copying = false
		if msg.err != nil {
			m.status = "copy " + msg.src + ": " + msg.err.Error()
			return m, nil
		}
		if err := msg.result.Err(); err != nil {
			m.status = "copy " + msg.src + ": " + err.Error()
			return m, nil
		}
		m.notice = fmt.Sprintf("copied %d object(s) (%s) → %s", msg.result.Objects, humanSize(msg.result.Bytes), msg.dst)
		m.status = m.notice
		if msg.seq != m.seq {
			return m, nil
		}
		m.seq++
		m.loading = true
		m.err = nil
		return m, tea.Batch(m.spinner.Tick, m.listCmd(m.target))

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

func (m FileModel) listCmd(target string) tea.Cmd {
	if m.opts.Service == nil {
		return func() tea.Msg {
			return fileListMsg{err: fmt.Errorf("file service unavailable")}
		}
	}
	seq := m.seq
	service := m.opts.Service
	if target == "" {
		if entries := fileSourceEntries(service); len(entries) > 0 {
			return func() tea.Msg {
				return fileListMsg{seq: seq, target: "", entries: entries}
			}
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		entries, err := service.List(ctx, target)
		return fileListMsg{seq: seq, target: target, entries: entries, err: err}
	}
}

func fileSourceEntries(service *files.Service) []files.Entry {
	if service == nil {
		return nil
	}
	sources := service.Sources()
	if len(sources) < 2 {
		return nil
	}
	entries := make([]files.Entry, 0, len(sources))
	for _, source := range sources {
		entries = append(entries, files.Entry{
			Source: source.Name(),
			Type:   source.Type(),
			Name:   source.Name(),
			Path:   "",
			IsDir:  true,
		})
	}
	return entries
}

func (m FileModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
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
		focus := m.selectedTarget()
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
	case "backspace", "left", "h":
		return m.goUp()
	case "r":
		m.seq++
		m.loading = true
		m.err = nil
		m.status = "refreshing " + m.location()
		return m, tea.Batch(m.spinner.Tick, m.listCmd(m.target))
	case "c":
		return m.markCopy()
	case "p":
		return m.pasteCopy()
	case "y":
		return m, m.copyCmd()
	case "esc":
		m.status = ""
		m.copySource = nil
	}
	return m, nil
}

func (m FileModel) openSelected() (tea.Model, tea.Cmd) {
	entry, ok := m.selected()
	if !ok {
		return m, nil
	}
	target := fileEntryTarget(entry)
	if entry.IsDir {
		if m.target != "" {
			m.history = append(m.history, m.target)
		}
		m.seq++
		m.loading = true
		m.err = nil
		return m, tea.Batch(m.spinner.Tick, m.listCmd(target))
	}
	if m.opts.CatCmd == nil {
		m.status = "open: no command configured"
		return m, nil
	}
	command := m.opts.CatCmd(target)
	if command == nil {
		m.status = "open: no command configured"
		return m, nil
	}
	name := entry.Name
	return m, tea.ExecProcess(command, func(err error) tea.Msg {
		if err != nil {
			return statusMsg{text: "open " + name, err: err}
		}
		return statusMsg{text: "opened " + name}
	})
}

func (m FileModel) goUp() (tea.Model, tea.Cmd) {
	if len(m.history) > 0 {
		previous := m.history[len(m.history)-1]
		m.history = m.history[:len(m.history)-1]
		m.seq++
		m.loading = true
		m.err = nil
		return m, tea.Batch(m.spinner.Tick, m.listCmd(previous))
	}
	parent := ""
	if resolved, ok := m.parentTarget(); ok {
		parent = resolved
	}
	if m.target != "" || parent != "" {
		m.seq++
		m.loading = true
		m.err = nil
		return m, tea.Batch(m.spinner.Tick, m.listCmd(parent))
	}
	return m, nil
}

func (m FileModel) parentTarget() (string, bool) {
	if m.opts.Service == nil {
		return "", false
	}
	target := m.target
	if target == "" {
		sources := m.opts.Service.Sources()
		if len(sources) != 1 {
			return "", false
		}
		target = sources[0].Name() + ":"
	}
	return m.opts.Service.Parent(target)
}

func (m FileModel) markCopy() (tea.Model, tea.Cmd) {
	entry, ok := m.selected()
	if !ok {
		m.status = "copy: select an entry first"
		return m, nil
	}
	if entry.Path == "" {
		m.status = "copy: open a source before marking it"
		return m, nil
	}
	target := fileEntryTarget(entry)
	if m.copySource != nil && fileEntryTarget(*m.copySource) == target {
		m.copySource = nil
		m.status = "copy mark cleared"
		return m, nil
	}
	copyEntry := entry
	m.copySource = &copyEntry
	m.status = "marked " + target + " · navigate then p"
	return m, nil
}

func (m FileModel) pasteCopy() (tea.Model, tea.Cmd) {
	if m.copySource == nil {
		m.status = "copy: press c on a file or folder first"
		return m, nil
	}
	if m.target == "" {
		m.status = "copy: open a target folder first"
		return m, nil
	}
	if m.copying {
		m.status = "copy: already running"
		return m, nil
	}
	entry := *m.copySource
	src := fileEntryTarget(entry)
	name := entry.Name
	if name == "" {
		name = entry.Path
	}
	dst := joinFileTarget(m.target, name)
	if src == dst {
		m.status = "copy: source and destination are the same"
		return m, nil
	}
	if entry.IsDir && isFileTargetAncestor(src, dst) {
		m.status = "copy: cannot copy a folder into itself"
		return m, nil
	}
	service := m.opts.CopyService
	if service == nil {
		service = m.opts.Service
	}
	if service == nil {
		m.status = "copy: file service unavailable"
		return m, nil
	}
	m.copying = true
	m.status = "copying " + src + " → " + dst
	return m, tea.Batch(m.spinner.Tick, m.copyFileCmd(service, m.seq, src, dst, entry.IsDir))
}

func (m FileModel) copyFileCmd(service *files.Service, seq int, src, dst string, recursive bool) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		result, err := service.CopyWithOptions(ctx, src, dst, files.TransferOptions{Recursive: recursive})
		return fileCopyMsg{seq: seq, src: src, dst: dst, result: result, err: err}
	}
}

func joinFileTarget(base, name string) string {
	if base == "" {
		return name
	}
	if strings.HasSuffix(base, ":") {
		return base + name
	}
	return strings.TrimRight(base, "/") + "/" + name
}

func isFileTargetAncestor(src, dst string) bool {
	base := strings.TrimRight(src, "/")
	return dst == base || strings.HasPrefix(dst, base+"/")
}

func (m FileModel) copyCmd() tea.Cmd {
	entry, ok := m.selected()
	if !ok {
		return nil
	}
	target := fileEntryTarget(entry)
	if m.opts.CopyText == nil {
		return func() tea.Msg { return statusMsg{text: "copy " + target, err: fmt.Errorf("clipboard unavailable")} }
	}
	copyText := m.opts.CopyText
	return func() tea.Msg {
		if err := copyText(target); err != nil {
			return statusMsg{text: "copy " + target, err: err}
		}
		return statusMsg{text: "copied " + target}
	}
}

func (m *FileModel) applyFilter(focus string) {
	terms := strings.Fields(strings.ToLower(m.query))
	m.hits = m.hits[:0]
	for _, entry := range m.entries {
		if fileEntryMatches(entry, terms) {
			m.hits = append(m.hits, entry)
		}
	}
	if focus != "" {
		for i, entry := range m.hits {
			if fileEntryTarget(entry) == focus {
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

func fileEntryMatches(entry files.Entry, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{entry.Name, entry.Path, entry.Source, entry.Type}, " "))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func fileEntryTarget(entry files.Entry) string {
	if entry.Source == "" {
		return entry.Path
	}
	return entry.Source + ":" + entry.Path
}

func (m FileModel) selected() (files.Entry, bool) {
	if m.cursor < 0 || m.cursor >= len(m.hits) {
		return files.Entry{}, false
	}
	return m.hits[m.cursor], true
}

func (m FileModel) selectedTarget() string {
	entry, ok := m.selected()
	if !ok {
		return ""
	}
	return fileEntryTarget(entry)
}

func (m *FileModel) moveCursor(delta int) {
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

func (m *FileModel) ensureVisible() {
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

func (m FileModel) visibleRows() int {
	return max(4, max(20, m.height)-8)
}

func (m FileModel) location() string {
	if m.target == "" {
		return "all sources"
	}
	return m.target
}

func (m FileModel) View() string {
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
	listWidth := width * 58 / 100
	if listWidth < 46 {
		listWidth = 46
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

func (m FileModel) headerView(width int) string {
	title := styleTitle.Render("hop") + styleSubtitle.Render("  ·  "+m.opts.Title)
	var queryLine string
	switch {
	case m.editing:
		queryLine = m.input.View()
	case m.query == "":
		queryLine = stylePrompt.Render("› ") + styleMuted.Render(m.location()) + styleDim.Render("   / to filter")
	default:
		queryLine = stylePrompt.Render("› ") + styleQuery.Render(clip(m.query, max(8, width-28))) + styleDim.Render("   / to filter")
	}
	parts := []string{fmt.Sprintf("%d/%d entries", len(m.hits), len(m.entries))}
	if m.loading {
		parts = append(parts, m.spinner.View()+" loading")
	}
	if m.copying {
		parts = append(parts, m.spinner.View()+" copying")
	}
	if m.copySource != nil {
		parts = append(parts, styleDim.Render("copy ")+styleQuery.Render(clip(fileEntryTarget(*m.copySource), 44)))
	}
	if m.status != "" {
		parts = append(parts, styleDim.Render(clip(m.status, max(24, width/2))))
	}
	if len(parts) == 0 {
		parts = append(parts, styleDim.Render("ready"))
	}
	return strings.Join([]string{title, queryLine, strings.Join(parts, styleDim.Render("  ·  "))}, "\n")
}

func (m FileModel) listView(width, height int) string {
	rows := max(1, height-2)
	content := []string{styleSection.Render(clip(fmt.Sprintf("ENTRIES  %d", len(m.hits)), width-4))}
	if len(m.hits) == 0 {
		switch {
		case m.loading:
			content = append(content, styleMuted.Render("  loading…"))
		case m.err != nil:
			content = append(content, styleErr.Render("  "+clip(m.err.Error(), width-6)))
		case m.query != "":
			content = append(content, styleMuted.Render("  no entries match this filter"))
		default:
			content = append(content, styleMuted.Render("  empty directory"))
		}
	}
	offset := m.offset
	if offset > len(m.hits) {
		offset = len(m.hits)
	}
	nameWidth := max(14, width*45/100)
	for i := offset; i < len(m.hits) && len(content) < rows; i++ {
		entry := m.hits[i]
		marker := "  "
		if i == m.cursor {
			marker = styleCursor.Render("▸ ")
		}
		name := entry.Name
		if entry.IsDir {
			name += "/"
		}
		meta := entry.Source
		if entry.Type != "" && entry.Type != "local" {
			meta = entry.Source + " · " + entry.Type
		}
		if !entry.IsDir && entry.Size > 0 {
			meta += " · " + humanSize(entry.Size)
		}
		meta = clip(meta, max(8, width-nameWidth-6))
		label := padRight(clip(name, nameWidth), nameWidth)
		if i == m.cursor {
			plain := marker + label + " " + meta
			content = append(content, styleSelected.Render(" "+clip(plain, width-5)))
		} else {
			line := marker + label + " " + styleMuted.Render(meta)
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

func (m FileModel) previewView(width, height int) string {
	rows := max(1, height-2)
	entry, ok := m.selected()
	if !ok {
		content := []string{
			styleSection.Render(clip("DETAILS", width-4)),
			styleMuted.Render("  select an entry with ↑↓ / j k"),
			styleDim.Render("  enter opens directories"),
			styleDim.Render("  backspace goes up"),
		}
		for len(content) < rows {
			content = append(content, "")
		}
		return styleBox.Width(width - 2).Height(rows).Render(strings.Join(content, "\n"))
	}
	kind := "file"
	if entry.IsDir {
		kind = "directory"
	}
	modified := "-"
	if !entry.ModTime.IsZero() {
		modified = entry.ModTime.Local().Format("2006-01-02 15:04")
	}
	size := "-"
	if entry.Size > 0 {
		size = humanSize(entry.Size)
	}
	source := entry.Source
	if source == "" {
		source = "-"
	}
	content := []string{
		styleSection.Render(clip("DETAILS", width-4)),
		styleTitle.Render(clip(entry.Name, width-4)),
		"",
		styleMuted.Render("target  ") + styleQuery.Render(clip(fileEntryTarget(entry), max(10, width-12))),
		styleMuted.Render("kind    ") + clip(kind, max(10, width-12)),
		styleMuted.Render("source  ") + clip(source, max(10, width-12)),
		styleMuted.Render("size    ") + clip(size, max(10, width-12)),
		styleMuted.Render("updated ") + clip(modified, max(10, width-12)),
		"",
		styleDim.Render("enter open · c mark · p paste · backspace up"),
	}
	for len(content) < rows {
		content = append(content, "")
	}
	if len(content) > rows {
		content = content[:rows]
	}
	return styleBox.Width(width - 2).Height(rows).Render(strings.Join(content, "\n"))
}

func (m FileModel) footerView(width int) string {
	keys := [][2]string{
		{"↑↓", "move"}, {"/", "filter"}, {"enter", "open"}, {"backspace", "up"},
		{"c", "mark"}, {"p", "paste"}, {"y", "clipboard"}, {"r", "refresh"}, {"?", "help"}, {"q", "quit"},
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, styleHelpKey.Render(key[0])+" "+styleDim.Render(key[1]))
	}
	footer := strings.Join(parts, "  ")
	return styleDim.Render(strings.Repeat("─", max(1, width))) + "\n" + lipgloss.NewStyle().MaxWidth(max(1, width)).Render(footer)
}

func (m FileModel) helpView() string {
	lines := []string{
		styleTitle.Render("hop · " + m.opts.Title),
		"",
		styleHelpKey.Render("↑↓ / j k") + styleDim.Render("     move selection"),
		styleHelpKey.Render("/ or i") + styleDim.Render("      filter entries"),
		styleHelpKey.Render("enter / o") + styleDim.Render("   open a directory or stream a file"),
		styleHelpKey.Render("backspace / h") + styleDim.Render("  go up one level"),
		styleHelpKey.Render("c") + styleDim.Render("           mark the selected file or folder for copy"),
		styleHelpKey.Render("p") + styleDim.Render("           paste the marked entry into the current folder"),
		styleHelpKey.Render("y") + styleDim.Render("           copy SOURCE:PATH to the clipboard"),
		styleHelpKey.Render("esc") + styleDim.Render("         clear the copy mark and status"),
		styleHelpKey.Render("r") + styleDim.Render("           refresh the current listing"),
		styleHelpKey.Render("g / G") + styleDim.Render("       first / last"),
		styleHelpKey.Render("q") + styleDim.Render("           quit"),
		"",
		styleDim.Render("Targets use SOURCE:PATH, for example local:README.md or aws:bucket/key."),
	}
	return styleBox.Width(max(60, m.width-2)).Render(strings.Join(lines, "\n"))
}

func humanSize(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(size)/float64(div), "KMGTPE"[exp])
}
