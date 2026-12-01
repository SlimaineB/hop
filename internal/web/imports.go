package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/files"
	"github.com/SlimaineB/hop/internal/servers"
)

type configImportItem struct {
	Name     string `json:"name"`
	Label    string `json:"label,omitempty"`
	Meta     string `json:"meta,omitempty"`
	Selected bool   `json:"selected"`
}

type configImportsView struct {
	SSH      []configImportItem `json:"ssh"`
	AWS      []configImportItem `json:"aws"`
	ReadOnly bool               `json:"read_only"`
}

type configImportsRequest struct {
	SSH []string `json:"ssh"`
	AWS []string `json:"aws"`
}

func (s *Server) loadConfigImportsView() (configImportsView, error) {
	path := strings.TrimSpace(s.options.ConfigPath)
	readOnly := path == ""
	cfg := s.options.Config
	if path != "" {
		loaded, _, err := config.Load(path)
		if err != nil {
			return configImportsView{}, err
		}
		cfg = loaded
	}
	if cfg == nil {
		cfg = config.Default()
	}
	view := configImportsView{ReadOnly: readOnly}
	for _, host := range servers.SSHInventory(cfg) {
		label := host.Name
		if host.Host != "" && host.Host != host.Name {
			label = host.Name
		}
		meta := []string{}
		if host.Host != "" {
			meta = append(meta, host.Host)
		}
		if host.User != "" {
			meta = append(meta, host.User+"@"+host.Host)
		}
		if host.Port > 0 {
			meta = append(meta, fmt.Sprintf("port %d", host.Port))
		}
		view.SSH = append(view.SSH, configImportItem{
			Name:     host.Name,
			Label:    label,
			Meta:     strings.Join(meta, " · "),
			Selected: cfg.Imports.SSH.Allows(host.Name),
		})
	}
	for _, profile := range files.AWSProfiles() {
		view.AWS = append(view.AWS, configImportItem{
			Name:     profile,
			Label:    profile,
			Meta:     "AWS profile",
			Selected: cfg.Imports.AWS.AllowsProfile(profile),
		})
	}
	return view, nil
}

func (s *Server) handleAPIConfigImports(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		view, err := s.loadConfigImportsView()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	case http.MethodPost:
		s.saveConfigImports(w, r)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) saveConfigImports(w http.ResponseWriter, r *http.Request) {
	path, ok := s.configWritable(w, r)
	if !ok {
		return
	}
	if !sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, errors.New("cross-origin config writes are not allowed"))
		return
	}
	body := http.MaxBytesReader(w, r.Body, maxConfigUpload)
	defer body.Close()
	var request configImportsRequest
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("decode request: %w", err))
		return
	}
	if _, err := config.SaveImportSelection(path, request.SSH, request.AWS); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := s.loadConfigImportsView()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
