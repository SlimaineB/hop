package web

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/diag"
)

type diagnosticsData struct {
	Title    string
	Script   string
	AppCount int
}

type diagnosticAppMeta struct {
	Icon         string                       `json:"icon"`
	Title        string                       `json:"title"`
	Description  string                       `json:"description,omitempty"`
	Env          string                       `json:"env,omitempty"`
	Server       string                       `json:"server,omitempty"`
	Tags         []string                     `json:"tags,omitempty"`
	Servers      []string                     `json:"servers,omitempty"`
	Kubernetes   []config.AppKubeTargetConfig `json:"kubernetes,omitempty"`
	Links        []config.RenderedAppLink     `json:"links,omitempty"`
	LogPaths     []string                     `json:"log_paths,omitempty"`
	Dependencies []diagnosticDependency       `json:"dependencies,omitempty"`
}

type diagnosticDependency struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	s.render(w, http.StatusOK, "diagnostics.html", diagnosticsData{
		Title:    "Applications",
		Script:   "diagnostics.js",
		AppCount: len(s.options.Apps),
	})
}

func (s *Server) handleAPIDiagnosticsApps(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.diagEngine == nil {
		writeError(w, http.StatusServiceUnavailable, errText("diagnostics unavailable"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	reports := s.diagEngine.DiagnoseApps(ctx, s.options.Apps)
	sort.SliceStable(reports, func(i, j int) bool {
		left, right := diagnosticRank(reports[i].Verdict), diagnosticRank(reports[j].Verdict)
		if left != right {
			return left < right
		}
		return reports[i].Target < reports[j].Target
	})
	meta := make(map[string]diagnosticAppMeta, len(s.options.Apps))
	for _, app := range s.options.Apps {
		deps := make([]diagnosticDependency, 0, len(app.Dependencies))
		for _, dep := range app.Dependencies {
			deps = append(deps, diagnosticDependency{Name: dep.Name, Type: dep.Type})
		}
		meta[app.Name] = diagnosticAppMeta{
			Icon:         app.Icon,
			Title:        app.Title,
			Description:  app.Description,
			Env:          app.Env,
			Server:       app.Server,
			Tags:         app.Tags,
			Servers:      app.Servers,
			Kubernetes:   app.Kubernetes,
			Links:        app.RenderedLinks(),
			LogPaths:     app.LogFiles(),
			Dependencies: deps,
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"apps":       reports,
		"apps_meta":  meta,
		"configured": len(s.options.Apps),
		"checked_at": time.Now(),
		"duration":   time.Since(start),
	})
}

func diagnosticRank(severity diag.Severity) int {
	switch severity {
	case diag.SeverityCritical:
		return 0
	case diag.SeverityWarning:
		return 1
	default:
		return 2
	}
}

func (s *Server) handleAPIDiagnosticsAppLog(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("app"))
	if name == "" {
		writeError(w, http.StatusBadRequest, errText("app is required"))
		return
	}
	var app *config.AppConfig
	for i := range s.options.Apps {
		if strings.EqualFold(s.options.Apps[i].Name, name) {
			app = &s.options.Apps[i]
			break
		}
	}
	if app == nil {
		writeError(w, http.StatusNotFound, errText("app not found"))
		return
	}
	files := app.LogFiles()
	serverName := app.Server
	componentName := ""
	if raw := strings.TrimSpace(r.URL.Query().Get("component")); raw != "" {
		componentIndex, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, errText("invalid component index"))
			return
		}
		if componentIndex < 0 || componentIndex >= len(app.Components) {
			writeError(w, http.StatusNotFound, errText("component not found"))
			return
		}
		component := app.Components[componentIndex]
		files = component.LogFiles()
		serverName = component.Server
		componentName = component.Name
	}
	index, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("path")))
	if err != nil {
		index = 0
	}
	if index < 0 || index >= len(files) {
		writeError(w, http.StatusNotFound, errText("log path not found"))
		return
	}
	const tailBytes = 256 * 1024
	if !config.IsLocalServer(serverName) {
		if s.options.Servers == nil {
			writeError(w, http.StatusBadGateway, errText("server SSH runner is not available"))
			return
		}
		command := fmt.Sprintf("sh -c 'tail -c %d -- %s'", tailBytes, files[index])
		invocation, err := s.options.Servers.SSHInvocation(r.Context(), serverName, command)
		if err != nil {
			writeError(w, http.StatusBadGateway, err)
			return
		}
		cmd := exec.CommandContext(r.Context(), invocation.Program, invocation.Args...)
		if len(invocation.Env) > 0 {
			cmd.Env = invocation.Env
		}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		output, err := cmd.Output()
		if err != nil {
			detail := strings.TrimSpace(stderr.String())
			if detail == "" {
				detail = err.Error()
			}
			writeError(w, http.StatusBadGateway, errText(detail))
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Hop-Log-Path", files[index])
		w.Header().Set("X-Hop-Log-Server", serverName)
		if componentName != "" {
			w.Header().Set("X-Hop-Log-Component", componentName)
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filepath.Base(files[index])))
		_, _ = w.Write(output)
		return
	}
	matches, err := config.ExpandLogFiles([]string{files[index]})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(matches) == 0 {
		writeError(w, http.StatusNotFound, errText("no log file matches "+files[index]))
		return
	}
	logPath := matches[0]
	file, err := os.Open(logPath)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if info.Size() > tailBytes {
		if _, err := file.Seek(info.Size()-tailBytes, io.SeekStart); err != nil {
			writeError(w, http.StatusBadGateway, err)
			return
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Hop-Log-Path", logPath)
	if componentName != "" {
		w.Header().Set("X-Hop-Log-Component", componentName)
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filepath.Base(logPath)))
	_, _ = io.Copy(w, file)
}

func (s *Server) handleAPIDiagnosticsAppDependency(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("app"))
	if name == "" {
		writeError(w, http.StatusBadRequest, errText("app is required"))
		return
	}
	var app *config.AppConfig
	for i := range s.options.Apps {
		if strings.EqualFold(s.options.Apps[i].Name, name) {
			app = &s.options.Apps[i]
			break
		}
	}
	if app == nil {
		writeError(w, http.StatusNotFound, errText("app not found"))
		return
	}
	index, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("index")))
	if err != nil {
		index = 0
	}
	if index < 0 || index >= len(app.Dependencies) {
		writeError(w, http.StatusNotFound, errText("dependency not found"))
		return
	}
	dep := app.Dependencies[index]
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	dsn, err := dep.Resolve(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"app":  app.Name,
		"name": dep.Name,
		"type": dep.Type,
		"dsn":  dsn,
	})
}
