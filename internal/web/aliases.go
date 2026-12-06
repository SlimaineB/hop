package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/config"
)

const defaultAliasCommandTimeout = 5 * time.Minute

type aliasPageData struct {
	Title   string
	Script  string
	Aliases []aliasView
}

type aliasView struct {
	Name        string   `json:"name"`
	Icon        string   `json:"icon,omitempty"`
	IconIsURL   bool     `json:"-"`
	Kind        string   `json:"kind"`
	URL         string   `json:"url,omitempty"`
	Command     string   `json:"command,omitempty"`
	Description string   `json:"description,omitempty"`
	Keywords    []string `json:"keywords,omitempty"`
	Server      string   `json:"server,omitempty"`
	Confirm     bool     `json:"confirm,omitempty"`
	Timeout     string   `json:"timeout,omitempty"`
}

type aliasCommandRequest struct {
	Name string `json:"name"`
}

func buildAliasViews(aliases []config.AliasConfig) []aliasView {
	views := make([]aliasView, 0, len(aliases))
	for _, alias := range aliases {
		kind := alias.Kind()
		if kind == "" {
			continue
		}
		icon := strings.TrimSpace(alias.Icon)
		view := aliasView{
			Name:        alias.Name,
			Icon:        icon,
			IconIsURL:   config.IsIconURL(icon),
			Kind:        kind,
			Command:     strings.TrimSpace(alias.Command),
			Description: strings.TrimSpace(alias.Description),
			Keywords:    alias.Keywords,
			Server:      strings.TrimSpace(alias.Server),
			Confirm:     alias.Confirm,
		}
		if kind == "link" {
			view.URL = safeURL(alias.URL)
			view.Command = ""
		} else if timeout := alias.Timeout.Get(); timeout > 0 {
			view.Timeout = timeout.String()
		}
		views = append(views, view)
	}
	return views
}

func (s *Server) handleAliases(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if r.URL.Path != "/aliases" {
		http.NotFound(w, r)
		return
	}
	s.render(w, http.StatusOK, "aliases.html", aliasPageData{
		Title:   "Aliases",
		Script:  "aliases.js",
		Aliases: buildAliasViews(s.currentAliases()),
	})
}

func (s *Server) handleAPIAliases(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"aliases": buildAliasViews(s.currentAliases())})
}

func (s *Server) handleAPIAliasCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, errText("cross-origin alias commands are not allowed"))
		return
	}
	if contentType := r.Header.Get("Content-Type"); contentType != "" && !strings.HasPrefix(strings.ToLower(contentType), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, errText("content type must be application/json"))
		return
	}
	body := http.MaxBytesReader(w, r.Body, 1<<20)
	defer body.Close()
	var request aliasCommandRequest
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	alias, ok := s.findAlias(request.Name)
	if !ok {
		writeError(w, http.StatusNotFound, errText("alias not found"))
		return
	}
	if alias.Kind() != "command" || strings.TrimSpace(alias.Command) == "" {
		writeError(w, http.StatusBadRequest, errText("alias is not a command"))
		return
	}
	timeout := alias.Timeout.Get()
	if timeout <= 0 {
		timeout = defaultAliasCommandTimeout
	}
	s.streamCommand(w, r, alias.Name, alias.Command, alias.Server, timeout)
}

func (s *Server) currentAliases() []config.AliasConfig {
	if path := strings.TrimSpace(s.options.ConfigPath); path != "" {
		cfg, _, err := config.Load(path)
		if err == nil && cfg != nil {
			return cfg.Aliases
		}
	}
	return s.options.Aliases
}

func (s *Server) findAlias(name string) (config.AliasConfig, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return config.AliasConfig{}, false
	}
	for _, alias := range s.currentAliases() {
		if strings.EqualFold(alias.Name, name) {
			return alias, true
		}
	}
	return config.AliasConfig{}, false
}
