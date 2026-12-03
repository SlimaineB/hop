package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/configrepo"
)

const maxConfigGitRequest = 1 << 20

const configSourceInspectTimeout = 2 * time.Second

type configSourceInfo struct {
	Label string
	Title string
	Git   bool
}

type configGitRequest struct {
	Action  string `json:"action"`
	URL     string `json:"url,omitempty"`
	Branch  string `json:"branch,omitempty"`
	Message string `json:"message,omitempty"`
}

func inspectConfigSource(path string) configSourceInfo {
	path = strings.TrimSpace(path)
	if path == "" {
		return configSourceInfo{Label: "demo", Title: "Demo or synthetic config"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), configSourceInspectTimeout)
	defer cancel()
	status, err := configrepo.Inspect(ctx, path)
	if err == nil && status.IsRepo {
		parts := []string{"Config source: Git", "Path: " + status.Path}
		if status.Remote != "" {
			parts = append(parts, "Remote: "+status.Remote)
		}
		if status.Branch != "" {
			parts = append(parts, "Branch: "+status.Branch)
		}
		return configSourceInfo{Label: "git", Title: strings.Join(parts, "\n"), Git: true}
	}
	return configSourceInfo{Label: "local", Title: "Config source: local\nPath: " + path}
}

func (s *Server) configSourceView() configSourceInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.configSource
}

func (s *Server) refreshConfigSource() {
	info := inspectConfigSource(s.options.ConfigPath)
	s.mu.Lock()
	s.configSource = info
	s.mu.Unlock()
}

func (s *Server) handleAPIConfigGit(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(s.options.ConfigPath)
	if path == "" {
		writeError(w, http.StatusConflict, errors.New("config Git is disabled for this UI instance"))
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		status, err := configrepo.Inspect(r.Context(), path)
		if err != nil {
			writeError(w, http.StatusConflict, err)
			return
		}
		writeJSON(w, http.StatusOK, status)
	case http.MethodPost:
		s.runConfigGitAction(w, r, path)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) runConfigGitAction(w http.ResponseWriter, r *http.Request, path string) {
	if !sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, errors.New("cross-origin config writes are not allowed"))
		return
	}
	if contentType := r.Header.Get("Content-Type"); contentType != "" && !strings.HasPrefix(strings.ToLower(contentType), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, errors.New("content type must be application/json"))
		return
	}
	body := http.MaxBytesReader(w, r.Body, maxConfigGitRequest)
	defer body.Close()
	var request configGitRequest
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	var status configrepo.Status
	var err error
	switch strings.ToLower(strings.TrimSpace(request.Action)) {
	case "clone":
		status, err = configrepo.Clone(r.Context(), path, request.URL, request.Branch)
	case "pull":
		status, err = configrepo.Pull(r.Context(), path)
	case "push":
		status, err = configrepo.Push(r.Context(), path)
	case "sync":
		status, err = configrepo.Sync(r.Context(), path, request.Message)
	default:
		writeError(w, http.StatusBadRequest, errors.New("action must be clone, pull, push or sync"))
		return
	}
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	s.refreshConfigSource()
	writeJSON(w, http.StatusOK, status)
}
