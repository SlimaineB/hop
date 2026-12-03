package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/diag"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/search"
)

type Options struct {
	Service      *app.Service
	Initial      string
	Contexts     []string
	Namespaces   []string
	Env          string
	Limit        int
	ForceRefresh bool
	OpenWeb      func(ref kube.PodRef, query string) (string, error)
	Diagnostics  *diag.Engine

	HopContext       string
	HopContexts      []string
	KubeContexts     []ContextChoice
	Environments     []string
	SaveKubeContexts func(excluded []string, env map[string]string) error
	CreateHopContext func(name string) error
}

type Model struct {
	svc  *app.Service
	opts Options

	query string
	input textinput.Model

	spinner spinner.Model
	width   int
	height  int

	result    *app.SearchResult
	hits      []app.HitView
	cursor    int
	offset    int
	loading   bool
	err       error
	timeRange *search.TimeRange
	status    string

	contextMode     bool
	contextSection  int
	contextCursor   int
	contextExcluded map[string]bool
	contextEnv      map[string]string
	contextNew      bool
	contextNewInput textinput.Model
	outcome         *Outcome

	detail        *app.Detail
	detailErr     error
	detailLoading bool
	detailID      string
	detailSeq     int

	stats           *kube.PodStats
	statsErr        error
	statsLoading    bool
	statsID         string
	statsSeq        int
	statsRxRate     float64
	statsTxRate     float64
	statsNodeRxRate float64
	statsNodeTxRate float64

	metricsMode   bool
	metricsOffset int

	logsMode    bool
	logsLoading bool
	logsErr     error
	logsID      string
	logsSeq     int
	logsOffset  int
	logs        string
	logsAt      time.Time

	searchSeq int
	localSeq  int
	editing   bool
	help      bool

	diagnostics *diag.Engine
	diagMode    bool
	diagLive    bool
	diag        *diag.Report
	diagLoading bool
	diagErr     error
	diagID      string
	diagSeq     int
	diagTickSeq int
	diagOffset  int
}

type localSearchTickMsg struct {
	seq int
}

type searchMsg struct {
	seq    int
	local  bool
	result *app.SearchResult
	err    error
}

type detailMsg struct {
	seq    int
	id     string
	detail *app.Detail
	err    error
}

type statsMsg struct {
	seq   int
	id    string
	stats *kube.PodStats
	err   error
}

type statsTickMsg struct {
	id string
}

type diagMsg struct {
	seq    int
	id     string
	report *diag.Report
	err    error
}

type diagTickMsg struct {
	seq int
}

type logsMsg struct {
	seq     int
	id      string
	content string
	err     error
	at      time.Time
}

type statusMsg struct {
	text string
	err  error
}

type actionDoneMsg struct {
	label string
	err   error
}

func New(opts Options) Model {
	input := textinput.New()
	input.Placeholder = "pod ns:dev env:prod 12h 14h"
	input.Prompt = "› "
	input.CharLimit = 256
	input.Width = 72

	newContext := textinput.New()
	newContext.Placeholder = "new context name"
	newContext.Prompt = "name › "
	newContext.CharLimit = 80
	newContext.Width = 48

	model := Model{
		svc:             opts.Service,
		opts:            opts,
		query:           strings.TrimSpace(opts.Initial),
		input:           input,
		contextNewInput: newContext,
		spinner:         newSpinner(),
		width:           120,
		height:          32,
		diagnostics:     ensureDiagEngine(opts.Diagnostics),
		diagLive:        true,
	}
	model.input.SetValue(model.query)
	model.input.CursorEnd()
	return model
}

func newSpinner() spinner.Model {
	sp := spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(stylePrompt))
	return sp
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.searchCmd(false))
}

func (m Model) searchCmd(force bool) tea.Cmd {
	if m.svc == nil {
		return nil
	}
	seq := m.searchSeq
	req := app.SearchRequest{
		Query:        m.query,
		Contexts:     m.opts.Contexts,
		Namespaces:   m.opts.Namespaces,
		Env:          m.opts.Env,
		Limit:        m.opts.Limit,
		ForceRefresh: force || m.opts.ForceRefresh,
		FullSnapshot: true,
	}
	svc := m.svc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		result, err := svc.Search(ctx, req)
		return searchMsg{seq: seq, result: result, err: err}
	}
}

func (m Model) localSearchCmd() tea.Cmd {
	if m.svc == nil {
		return nil
	}
	query := m.query
	if m.editing {
		query = strings.TrimSpace(m.input.Value())
	}
	seq := m.localSeq
	req := app.SearchRequest{
		Query:      query,
		Contexts:   m.opts.Contexts,
		Namespaces: m.opts.Namespaces,
		Env:        m.opts.Env,
		Limit:      m.opts.Limit,
	}
	svc := m.svc
	return func() tea.Msg {
		result, err := svc.SearchLocal(req)
		if errors.Is(err, app.ErrNotReady) {
			return nil
		}
		return searchMsg{seq: seq, local: true, result: result, err: err}
	}
}

func (m *Model) loadDetail() tea.Cmd {
	hit, ok := m.selected()
	if !ok {
		m.detail = nil
		m.detailErr = nil
		m.detailLoading = false
		m.detailID = ""
		return nil
	}
	if m.svc == nil {
		return nil
	}
	id := podKey(hit.Pod)
	m.detailSeq++
	seq := m.detailSeq
	m.detailID = id
	m.detailLoading = true
	m.detail = nil
	m.detailErr = nil
	ref := hit.Pod.Ref()
	rng := m.timeRange
	svc := m.svc
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		detail, err := svc.Detail(ctx, ref, rng)
		return detailMsg{seq: seq, id: id, detail: detail, err: err}
	}
}

func (m *Model) loadStatsCmd() tea.Cmd {
	hit, ok := m.selected()
	if !ok || m.svc == nil {
		m.stats = nil
		m.statsErr = nil
		m.statsLoading = false
		m.statsID = ""
		return nil
	}
	id := podKey(hit.Pod)
	if m.statsID != id {
		m.stats = nil
		m.statsErr = nil
		m.statsRxRate = 0
		m.statsTxRate = 0
		m.statsNodeRxRate = 0
		m.statsNodeTxRate = 0
	}
	m.statsSeq++
	seq := m.statsSeq
	m.statsID = id
	m.statsLoading = true
	svc := m.svc
	ref := hit.Pod.Ref()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		stats, err := svc.PodStats(ctx, ref)
		return statsMsg{seq: seq, id: id, stats: stats, err: err}
	}
}

func (m *Model) applyStats(msg statsMsg) {
	if msg.seq != m.statsSeq || msg.id != m.statsID {
		return
	}
	m.statsLoading = false
	if msg.err != nil {
		m.statsErr = msg.err
		return
	}
	m.statsErr = nil
	if msg.stats == nil {
		return
	}
	if m.stats != nil && m.statsID == msg.id && !m.stats.FetchedAt.IsZero() {
		elapsed := msg.stats.FetchedAt.Sub(m.stats.FetchedAt).Seconds()
		if elapsed > 0.1 {
			m.statsRxRate = float64(deltaUint(msg.stats.Network.RxBytes, m.stats.Network.RxBytes)) / elapsed
			m.statsTxRate = float64(deltaUint(msg.stats.Network.TxBytes, m.stats.Network.TxBytes)) / elapsed
			if m.stats.Node != nil && msg.stats.Node != nil {
				m.statsNodeRxRate = float64(deltaUint(msg.stats.Node.Network.RxBytes, m.stats.Node.Network.RxBytes)) / elapsed
				m.statsNodeTxRate = float64(deltaUint(msg.stats.Node.Network.TxBytes, m.stats.Node.Network.TxBytes)) / elapsed
			}
		}
	}
	m.stats = msg.stats
}

func deltaUint(next, previous uint64) uint64 {
	if next < previous {
		return 0
	}
	return next - previous
}

func (m *Model) loadLogsCmd() tea.Cmd {
	hit, ok := m.selected()
	if !ok || m.svc == nil {
		return nil
	}
	id := podKey(hit.Pod)
	m.logsSeq++
	seq := m.logsSeq
	m.logsID = id
	m.logsLoading = true
	m.logsErr = nil
	pod := hit.Pod
	opts := m.svc.ActionOptionsFor(m.timeRange)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		content, err := actions.TailLogs(ctx, pod, opts, 500)
		return logsMsg{seq: seq, id: id, content: content, err: err, at: time.Now()}
	}
}

func (m *Model) toggleLogs() tea.Cmd {
	if m.logsMode {
		m.logsMode = false
		return nil
	}
	m.logsMode = true
	m.metricsMode = false
	m.logsOffset = 0
	return m.loadLogsCmd()
}

func (m *Model) toggleMetrics() tea.Cmd {
	if m.metricsMode {
		m.metricsMode = false
		return nil
	}
	m.metricsMode = true
	m.logsMode = false
	m.metricsOffset = 0
	if !m.statsLoading {
		return m.loadStatsCmd()
	}
	return nil
}

func (m *Model) applyResult(result *app.SearchResult) {
	m.result = result
	m.hits = result.Hits
	m.timeRange = result.Query.TimeRange
	if m.cursor >= len(m.hits) {
		m.cursor = max(0, len(m.hits)-1)
	}
	if len(m.hits) == 0 {
		m.detail = nil
		m.detailErr = nil
		m.detailLoading = false
		m.detailID = ""
	}
	m.ensureVisible()
}

func (m Model) selected() (app.HitView, bool) {
	if m.cursor < 0 || m.cursor >= len(m.hits) {
		return app.HitView{}, false
	}
	return m.hits[m.cursor], true
}

func (m Model) selectedKey() string {
	hit, ok := m.selected()
	if !ok {
		return ""
	}
	return podKey(hit.Pod)
}

func (m Model) actionOptions() (app.HitView, bool, bool) {
	hit, ok := m.selected()
	if !ok || m.svc == nil {
		return app.HitView{}, false, false
	}
	return hit, true, true
}

func (m Model) visibleRows() int {
	rows := m.height - 12
	if rows < 3 {
		rows = 3
	}
	return rows
}

func (m *Model) ensureVisible() {
	rows := m.visibleRows()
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

func (m *Model) moveCursor(delta int) tea.Cmd {
	if len(m.hits) == 0 {
		return nil
	}
	next := m.cursor + delta
	if next < 0 {
		next = 0
	}
	if next >= len(m.hits) {
		next = len(m.hits) - 1
	}
	if next == m.cursor {
		return nil
	}
	m.cursor = next
	m.ensureVisible()
	return tea.Batch(m.loadDetail(), m.loadStatsCmd())
}

func (m *Model) startEditing() {
	m.editing = true
	m.input.SetValue(m.query)
	m.input.CursorEnd()
	m.input.Focus()
}

func (m *Model) cancelEditing() tea.Cmd {
	m.editing = false
	m.input.Blur()
	m.input.SetValue(m.query)
	m.localSeq++
	return m.localSearchCmd()
}

func (m *Model) commitEditing() tea.Cmd {
	m.query = strings.TrimSpace(m.input.Value())
	m.input.SetValue(m.query)
	m.input.Blur()
	m.editing = false
	m.loading = true
	m.status = ""
	m.searchSeq++
	m.localSeq++
	return m.searchCmd(false)
}

func (m Model) openWebCmd() tea.Cmd {
	hit, ok := m.selected()
	if !ok {
		return nil
	}
	if m.opts.OpenWeb == nil {
		return func() tea.Msg {
			return statusMsg{text: "web launch not configured"}
		}
	}
	open := m.opts.OpenWeb
	ref := hit.Pod.Ref()
	query := m.query
	return func() tea.Msg {
		target, err := open(ref, query)
		if err != nil {
			if target != "" {
				return statusMsg{text: "web: " + target, err: err}
			}
			return statusMsg{text: "web", err: err}
		}
		if target != "" {
			return statusMsg{text: "web: " + target}
		}
		return statusMsg{text: "web opened"}
	}
}

func (m Model) refreshCmd() tea.Cmd {
	m.loading = true
	m.status = ""
	m.searchSeq++
	m.localSeq++
	return m.searchCmd(true)
}

func podKey(pod kube.Pod) string {
	return pod.Context + "\x1f" + pod.Namespace + "\x1f" + pod.Name
}

func (m Model) logsVisibleRows() int {
	height := max(20, m.height)
	return max(3, height-6)
}

func (m Model) metricsMaxOffset() int {
	width := max(60, m.width)
	return max(0, len(m.metricsContent(width-4))-m.metricsBodyHeight())
}

func (m Model) logsLineCount() int {
	content := strings.TrimRight(m.logs, "\n")
	if content == "" {
		return 0
	}
	return strings.Count(content, "\n") + 1
}

func rangeText(rng *search.TimeRange) string {
	if rng == nil || rng.From.IsZero() || rng.To.IsZero() {
		return ""
	}
	from := rng.From.Local()
	to := rng.To.Local()
	if from.Year() == to.Year() && from.YearDay() == to.YearDay() {
		return from.Format("15:04") + " → " + to.Format("15:04")
	}
	return from.Format("02/01 15:04") + " → " + to.Format("02/01 15:04")
}

func shortDuration(value time.Duration) string {
	if value <= 0 {
		return "0ms"
	}
	if value < time.Second {
		return fmt.Sprintf("%dms", value.Milliseconds())
	}
	return fmt.Sprintf("%.1fs", value.Seconds())
}
