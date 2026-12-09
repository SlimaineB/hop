package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/dashboard"
	"github.com/SlimaineB/hop/internal/diag"
	"github.com/SlimaineB/hop/internal/files"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/plugin"
	containerregistry "github.com/SlimaineB/hop/internal/registry"
	"github.com/SlimaineB/hop/internal/search"
	"github.com/SlimaineB/hop/internal/servers"
	"github.com/SlimaineB/hop/internal/version"
)

//go:embed templates/*.html static/*
var content embed.FS

type Backend interface {
	Contexts(ctx context.Context) ([]kube.Context, error)
	Search(ctx context.Context, req app.SearchRequest) (*app.SearchResult, error)
	SearchLocal(req app.SearchRequest) (*app.SearchResult, error)
	Detail(ctx context.Context, ref kube.PodRef, rng *search.TimeRange) (*app.Detail, error)
	PodStats(ctx context.Context, ref kube.PodRef) (*kube.PodStats, error)
	PodLogs(ctx context.Context, ref kube.PodRef, rng *search.TimeRange) (string, error)
	Stats() app.Stats
}

// ContextInfo describes a hop context exposed by the web UI.
type ContextInfo struct {
	Name  string
	Label string
}

type contextMenuData struct {
	Active   string
	Contexts []ContextInfo
}

type Options struct {
	Bind           string
	Port           int
	Theme          string
	ConfigPath     string
	ConfigSnapshot string
	Config         *config.Config
	ContextName    string
	Contexts       []ContextInfo
	Servers        *servers.Service
	Files          *files.Service
	Packages       *containerregistry.Service
	Shortcuts      []config.ShortcutConfig
	Aliases        []config.AliasConfig
	LiveLimit      int
	Registry       *plugin.Registry
	Stats          func() app.Stats
	Dashboard      *dashboard.Service
	Apps           []config.AppConfig
	Diagnostics    config.Diagnostics
	Demo           bool
}

type Server struct {
	backend      Backend
	options      Options
	registry     *plugin.Registry
	dashboard    *dashboard.Service
	diagEngine   *diag.Engine
	tmpl         *template.Template
	mux          *http.ServeMux
	configSource configSourceInfo

	mu      sync.Mutex
	http    *http.Server
	ln      net.Listener
	started bool
}

func New(backend Backend, options Options) (*Server, error) {
	if options.Bind == "" {
		options.Bind = "127.0.0.1"
	}
	if options.Theme == "" {
		options.Theme = "dark"
	}
	var server *Server
	funcs := template.FuncMap{
		"configSource": func() configSourceInfo {
			if server == nil {
				return configSourceInfo{}
			}
			return server.configSourceView()
		},
		"age":              humanAge,
		"pct":              func(score float64) int { return int(score*100 + 0.5) },
		"statusClass":      statusClass,
		"statusText":       statusText,
		"hasLinks":         func(links config.RenderedLinks) bool { return links.HasAny() },
		"fmtTime":          formatTime,
		"version":          func() string { return version.Version },
		"json":             toJSON,
		"lower":            strings.ToLower,
		"urlquery":         url.QueryEscape,
		"keys":             sortedKeys,
		"truncate":         truncate,
		"fmtBytes":         servers.FormatBytes,
		"fmtCPU":           formatCPU,
		"fmtMem":           formatMem,
		"httpClass":        httpClass,
		"httpText":         httpText,
		"machineClass":     machineClass,
		"serverStatus":     serverStatus,
		"serverStatusText": serverStatusText,
		"networkClass":     networkClass,
		"networkText":      networkText,
		"portClass":        portClass,
		"portText":         portText,
		"usagePercent":     usagePercent,
		"loadFirst":        loadFirst,
		"loadPercent":      loadPercent,
		"tonePct":          tonePct,
		"barWidth":         barWidth,
		"dash":             dash,
		"safeURL":          safeURL,
		"contextMenu": func() contextMenuData {
			return contextMenuData{Active: options.ContextName, Contexts: options.Contexts}
		},
	}
	tmpl, err := template.New("hop").Funcs(funcs).ParseFS(content, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}

	registry := options.Registry
	if registry == nil {
		registry = plugin.NewRegistry()
	}
	diagEngine, err := diag.NewEngine(options.Diagnostics)
	if err != nil {
		return nil, fmt.Errorf("diagnostics config: %w", err)
	}
	if options.Servers != nil {
		diagEngine.SetRemote(options.Servers)
	}
	server = &Server{
		backend:      backend,
		options:      options,
		registry:     registry,
		dashboard:    options.Dashboard,
		diagEngine:   diagEngine,
		tmpl:         tmpl,
		mux:          http.NewServeMux(),
		configSource: inspectConfigSource(options.ConfigPath),
	}
	server.routes()
	return server, nil
}

func (s *Server) routes() {
	staticFS, err := fs.Sub(content, "static")
	if err != nil {
		panic(err)
	}
	staticHandler := http.FileServer(http.FS(staticFS))

	s.mux.HandleFunc("/", s.handleCockpit)
	s.mux.HandleFunc("/dashboard", s.handleDashboard)
	s.mux.HandleFunc("/attention", s.handleAttention)
	s.mux.HandleFunc("/doctor", s.handleDoctor)
	s.mux.HandleFunc("/aliases", s.handleAliases)
	s.mux.HandleFunc("/cockpit", s.handleCockpit)
	s.mux.HandleFunc("/config", s.handleConfig)
	s.mux.HandleFunc("/kubernetes", s.handleDomain)
	s.mux.HandleFunc("/containers", s.handleDomain)
	s.mux.HandleFunc("/git", s.handleDomain)
	s.mux.HandleFunc("/images", s.handleDomain)
	s.mux.HandleFunc("/packages", s.handleDomain)
	s.mux.HandleFunc("/tickets", s.handleDomain)
	s.mux.HandleFunc("/search", s.handleIndex)
	s.mux.HandleFunc("/pods", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/kubernetes", http.StatusMovedPermanently)
	})
	s.mux.HandleFunc("/pod", s.handlePod)
	s.mux.HandleFunc("/server", s.handleServer)
	s.mux.HandleFunc("/servers", s.handleServers)
	s.mux.HandleFunc("/connections", s.handleConnections)
	s.mux.HandleFunc("/files", s.handleFiles)
	s.mux.HandleFunc("/diagnostics", s.handleDiagnostics)
	s.mux.HandleFunc("/app", s.handleApp)
	s.mux.Handle("/static/", http.StripPrefix("/static/", staticHandler))
	s.mux.HandleFunc("/api/config", s.handleAPIConfig)
	s.mux.HandleFunc("/api/config/git", s.handleAPIConfigGit)
	s.mux.HandleFunc("/api/config/logins", s.handleAPIConfigLogins)
	s.mux.HandleFunc("/api/config/visual", s.handleAPIConfigVisual)
	s.mux.HandleFunc("/api/config/test", s.handleAPIConfigTest)
	s.mux.HandleFunc("/api/config/imports", s.handleAPIConfigImports)
	s.mux.HandleFunc("/api/dashboard", s.handleAPIDashboard)
	s.mux.HandleFunc("/api/attention", s.handleAPIAttention)
	s.mux.HandleFunc("/api/doctor", s.handleAPIDoctor)
	s.mux.HandleFunc("/api/dashboard/servers", s.handleAPIDashboardServers)
	s.mux.HandleFunc("/api/diagnostics/apps", s.handleAPIDiagnosticsApps)
	s.mux.HandleFunc("/api/diagnostics/app/logs", s.handleAPIDiagnosticsAppLog)
	s.mux.HandleFunc("/api/diagnostics/app/dependency", s.handleAPIDiagnosticsAppDependency)
	s.mux.HandleFunc("/api/app", s.handleAPIApp)
	s.mux.HandleFunc("/api/app/credential", s.handleAPIAppCredential)
	s.mux.HandleFunc("/api/app/command", s.handleAPIAppCommand)
	s.mux.HandleFunc("/api/aliases", s.handleAPIAliases)
	s.mux.HandleFunc("/api/alias/command", s.handleAPIAliasCommand)
	s.mux.HandleFunc("/api/search", s.handleAPISearch)
	s.mux.HandleFunc("/api/unified", s.handleAPIUnified)
	s.mux.HandleFunc("/api/pod", s.handleAPIPod)
	s.mux.HandleFunc("/api/pod/diag", s.handleAPIPodDiag)
	s.mux.HandleFunc("/api/pod/stats", s.handleAPIPodStats)
	s.mux.HandleFunc("/api/pod/logs", s.handleAPIPodLogs)
	s.mux.HandleFunc("/api/git/remote", s.handleAPIGitRemote)
	s.mux.HandleFunc("/api/git/clone", s.handleAPIGitClone)
	s.mux.HandleFunc("/api/servers", s.handleAPIServers)
	s.mux.HandleFunc("/api/server", s.handleAPIServer)
	s.mux.HandleFunc("/api/files/sources", s.handleAPIFilesSources)
	s.mux.HandleFunc("/api/files/list", s.handleAPIFilesList)
	s.mux.HandleFunc("/api/files/stat", s.handleAPIFilesStat)
	s.mux.HandleFunc("/api/files/copy", s.handleAPIFilesCopy)
	s.mux.HandleFunc("/api/files/delete", s.handleAPIFilesDelete)
	s.mux.HandleFunc("/api/files/download", s.handleAPIFilesDownload)
	s.mux.HandleFunc("/api/registries", s.handleAPIPackagesRegistries)
	s.mux.HandleFunc("/api/packages/registries", s.handleAPIPackagesRegistries)
	s.mux.HandleFunc("/api/packages/copy", s.handleAPIPackagesCopy)
	s.mux.HandleFunc("/api/contexts", s.handleAPIContexts)
	s.mux.HandleFunc("/api/kube-contexts", s.handleAPIKubeContexts)
	s.mux.HandleFunc("/api/stats", s.handleAPIStats)
	s.mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	s.mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
}

func (s *Server) Handler() http.Handler { return s.withSecurity(s.mux) }

func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return nil
	}
	address := net.JoinHostPort(s.options.Bind, strconv.Itoa(s.options.Port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	s.ln = listener
	s.http = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	s.started = true
	go func() {
		_ = s.http.Serve(listener)
	}()
	return nil
}

func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln == nil {
		return net.JoinHostPort(s.options.Bind, strconv.Itoa(s.options.Port))
	}
	return s.ln.Addr().String()
}

func (s *Server) BaseURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	host := s.options.Bind
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	port := s.options.Port
	if s.ln != nil {
		if tcp, ok := s.ln.Addr().(*net.TCPAddr); ok {
			port = tcp.Port
		}
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(port))
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	server := s.http
	s.mu.Unlock()
	if server == nil {
		return nil
	}
	return server.Shutdown(ctx)
}

func (s *Server) withSecurity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		frameAncestors := "frame-ancestors 'none'"
		if r.URL.Query().Get("embed") == "1" {
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
			frameAncestors = "frame-ancestors 'self'"
		} else {
			w.Header().Set("X-Frame-Options", "DENY")
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'self'; "+frameAncestors)
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/pod" || r.URL.Path == "/" || r.URL.Path == "/config" {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) render(w http.ResponseWriter, status int, name string, data any) {
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func onlyGET(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	return true
}

func safeURL(value string) string {
	parsed, err := url.Parse(value)
	if err != nil {
		return ""
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return value
}

func httpClass(check servers.HTTPCheck) string {
	if strings.TrimSpace(check.URL) == "" {
		return "muted"
	}
	if check.OK {
		return "ok"
	}
	return "err"
}

func httpText(check servers.HTTPCheck) string {
	if strings.TrimSpace(check.URL) == "" {
		return "not configured"
	}
	if check.OK {
		return "ok " + strconv.Itoa(check.StatusCode) + " · " + strconv.FormatInt(check.LatencyMS, 10) + "ms"
	}
	if check.Error != "" {
		return check.Error
	}
	return "error " + strconv.Itoa(check.StatusCode) + " · " + strconv.FormatInt(check.LatencyMS, 10) + "ms"
}

func machineClass(info servers.MachineInfo) string {
	if info.OK {
		return "ok"
	}
	return "err"
}

func serverStatus(check *servers.Check) string {
	return servers.StatusOf(check).Level
}

func serverStatusText(check *servers.Check) string {
	return servers.StatusOf(check).Text
}

func networkClass(info servers.NetworkInfo) string {
	if !info.Checked {
		return "muted"
	}
	if info.Reachable {
		return "ok"
	}
	return "err"
}

func networkText(info servers.NetworkInfo) string {
	if !info.Checked {
		return "disabled"
	}
	if info.Reachable {
		return "reachable"
	}
	return "unreachable"
}

func portClass(port servers.PortCheck) string {
	if port.Open {
		return "ok"
	}
	if port.State == "filtered" {
		return "warn"
	}
	return "err"
}

func portText(port servers.PortCheck) string {
	if port.Open {
		return "open"
	}
	if port.State == "" {
		return "closed"
	}
	return port.State
}

func usagePercent(used, total uint64) int {
	if total == 0 {
		return 0
	}
	percent := int((used*100 + total/2) / total)
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

func loadFirst(load string) string {
	fields := strings.Fields(load)
	if len(fields) == 0 {
		return "—"
	}
	return fields[0]
}

func loadPercent(load string, cpus int) int {
	if cpus <= 0 {
		return 0
	}
	value, err := strconv.ParseFloat(loadFirst(load), 64)
	if err != nil || value < 0 {
		return 0
	}
	percent := int(value/float64(cpus)*100 + 0.5)
	if percent > 100 {
		return 100
	}
	return percent
}

func tonePct(percent int) string {
	switch {
	case percent >= 90:
		return "err"
	case percent >= 75:
		return "warn"
	default:
		return "ok"
	}
}

func barWidth(percent int) int {
	switch {
	case percent <= 0:
		return 0
	case percent < 2:
		return 2
	case percent > 100:
		return 100
	default:
		return percent
	}
}

func dash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return value
}

func humanAge(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := time.Since(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	default:
		return fmt.Sprintf("%dmo", int(d.Hours()/24/30))
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func formatCPU(milli int64) string {
	if milli >= 1000 {
		return fmt.Sprintf("%.2fc", float64(milli)/1000)
	}
	return fmt.Sprintf("%dm", milli)
}

func formatMem(value int64) string {
	if value <= 0 {
		return "—"
	}
	return servers.FormatBytes(uint64(value))
}

func rangeLabel(rng *search.TimeRange) string {
	if rng == nil || rng.From.IsZero() || rng.To.IsZero() {
		return ""
	}
	return rng.From.Local().Format("02/01 15:04") + " → " + rng.To.Local().Format("02/01 15:04")
}

func statusClass(pod kube.Pod) string {
	switch {
	case pod.Phase == "Running" && pod.Ready:
		return "ok"
	case pod.Phase == "Failed":
		return "err"
	case pod.Phase == "Succeeded":
		return "muted"
	case pod.Phase == "Pending" || !pod.Ready:
		return "warn"
	default:
		return "muted"
	}
}

func statusText(pod kube.Pod) string {
	if pod.Reason != "" {
		return pod.Reason
	}
	return pod.Phase
}

func toJSON(value any) template.JS {
	data, err := json.Marshal(value)
	if err != nil {
		return template.JS("null")
	}
	return template.JS(data)
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit || limit <= 0 {
		return value
	}
	return string(runes[:limit-1]) + "…"
}
