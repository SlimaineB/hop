package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/SlimaineB/hop/internal/config"
)

type loginProviderView struct {
	Name        string   `json:"name"`
	Title       string   `json:"title,omitempty"`
	Command     string   `json:"command"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Source      string   `json:"source"`
}

type loginsView struct {
	Services []loginProviderView `json:"services"`
	ReadOnly bool                `json:"read_only"`
}

type loginSaveRequest struct {
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Command     string   `json:"command"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

func (s *Server) loadLoginsView() (loginsView, error) {
	path := strings.TrimSpace(s.options.ConfigPath)
	if path == "" {
		services := config.MergeLogins(nil)
		out := make([]loginProviderView, 0, len(services))
		for _, service := range services {
			out = append(out, loginView(service, "builtin"))
		}
		return loginsView{Services: out, ReadOnly: true}, nil
	}
	cfg, _, err := config.Load(path)
	if err != nil {
		return loginsView{}, err
	}
	configured := map[string]bool{}
	for _, service := range cfg.Login.Services {
		configured[strings.ToLower(service.Name)] = true
	}
	merged := config.MergeLogins(cfg.Login.Services)
	out := make([]loginProviderView, 0, len(merged))
	for _, service := range merged {
		source := "builtin"
		if configured[strings.ToLower(service.Name)] {
			source = "config"
		}
		out = append(out, loginView(service, source))
	}
	return loginsView{Services: out}, nil
}

func loginView(service config.LoginConfig, source string) loginProviderView {
	return loginProviderView{
		Name:        service.Name,
		Title:       service.Title,
		Command:     service.Command,
		Description: service.Description,
		Tags:        service.Tags,
		Source:      source,
	}
}

func (s *Server) handleAPIConfigLogins(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		view, err := s.loadLoginsView()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	case http.MethodPost:
		s.saveLogin(w, r)
	case http.MethodDelete:
		s.deleteLogin(w, r)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) configWritable(w http.ResponseWriter, r *http.Request) (string, bool) {
	path := strings.TrimSpace(s.options.ConfigPath)
	if path == "" {
		writeError(w, http.StatusConflict, errors.New("config editing is disabled for this UI instance"))
		return "", false
	}
	if !sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, errors.New("cross-origin config writes are not allowed"))
		return "", false
	}
	return path, true
}

func (s *Server) saveLogin(w http.ResponseWriter, r *http.Request) {
	path, ok := s.configWritable(w, r)
	if !ok {
		return
	}
	if contentType := r.Header.Get("Content-Type"); contentType != "" && !strings.HasPrefix(strings.ToLower(contentType), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, errors.New("content type must be application/json"))
		return
	}
	body := http.MaxBytesReader(w, r.Body, maxConfigUpload)
	defer body.Close()
	var request loginSaveRequest
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	entry := config.LoginConfig{
		Name:        strings.TrimSpace(request.Name),
		Title:       strings.TrimSpace(request.Title),
		Command:     strings.TrimSpace(request.Command),
		Description: strings.TrimSpace(request.Description),
		Tags:        request.Tags,
	}
	if entry.Name == "" || entry.Command == "" {
		writeError(w, http.StatusBadRequest, errors.New("name and command are required"))
		return
	}
	if _, err := config.UpsertLogin(path, entry); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := s.loadLoginsView()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) deleteLogin(w http.ResponseWriter, r *http.Request) {
	path, ok := s.configWritable(w, r)
	if !ok {
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeError(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	if _, err := config.RemoveLogin(path, name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := s.loadLoginsView()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
