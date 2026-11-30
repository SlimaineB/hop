package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/SlimaineB/hop/internal/config"
)

type visualField = config.OptionField
type visualPreset = config.OptionPreset
type visualSection = config.OptionSection

type visualSectionView struct {
	visualSection
	Items []map[string]any `json:"items"`
}

type visualView struct {
	Sections []visualSectionView `json:"sections"`
	ReadOnly bool                `json:"read_only"`
}

type visualSaveRequest struct {
	Section string         `json:"section"`
	Item    map[string]any `json:"item"`
}

func visualSections() []visualSection {
	return config.OptionSections()
}

func (s *Server) loadVisualView() (visualView, error) {
	path := strings.TrimSpace(s.options.ConfigPath)
	readOnly := path == ""
	views, err := config.LoadOptionSections(path)
	if err != nil {
		return visualView{}, err
	}
	out := make([]visualSectionView, 0, len(views))
	for _, loaded := range views {
		section := loaded.OptionSection
		items := make([]map[string]any, 0, len(loaded.Items))
		for _, item := range loaded.Items {
			values := item.Values
			if values == nil {
				values = map[string]any{}
			}
			values["name"] = item.Name
			items = append(items, values)
		}
		out = append(out, visualSectionView{visualSection: section, Items: items})
	}
	return visualView{Sections: out, ReadOnly: readOnly}, nil
}

func (s *Server) handleAPIConfigVisual(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		view, err := s.loadVisualView()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, view)
	case http.MethodPost:
		s.saveVisualItem(w, r)
	case http.MethodDelete:
		s.deleteVisualItem(w, r)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) saveVisualItem(w http.ResponseWriter, r *http.Request) {
	path, ok := s.configWritable(w, r)
	if !ok {
		return
	}
	body := http.MaxBytesReader(w, r.Body, maxConfigUpload)
	defer body.Close()
	var request visualSaveRequest
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := config.SaveOptionItem(path, request.Section, request.Item); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := s.loadVisualView()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) deleteVisualItem(w http.ResponseWriter, r *http.Request) {
	path, ok := s.configWritable(w, r)
	if !ok {
		return
	}
	section := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("section")))
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeError(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	if _, err := config.DeleteOptionItem(path, section, name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	view, err := s.loadVisualView()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
