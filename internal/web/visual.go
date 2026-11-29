package web

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/SlimaineB/hop/internal/config"
)

type visualField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Placeholder string `json:"placeholder,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

type visualSection struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Fields      []visualField `json:"fields"`
}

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
	return []visualSection{
		{
			ID:          "servers",
			Title:       "Servers / VMs",
			Description: "SSH inventory used by hop vm, hop ssh and file sources.",
			Fields: []visualField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "prod-api-01", Required: true},
				{Key: "ssh", Label: "SSH alias", Type: "text", Placeholder: "prod-api-01"},
				{Key: "host", Label: "Host", Type: "text", Placeholder: "10.0.0.10"},
				{Key: "user", Label: "User", Type: "text", Placeholder: "ubuntu"},
				{Key: "port", Label: "Port", Type: "number", Placeholder: "22"},
				{Key: "env", Label: "Environment", Type: "text", Placeholder: "prod"},
				{Key: "tags", Label: "Tags", Type: "list", Placeholder: "api, prod"},
			},
		},
		{
			ID:          "apps",
			Title:       "Applications",
			Description: "Health, metrics and logs for the apps shown by hop app.",
			Fields: []visualField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "checkout-api", Required: true},
				{Key: "title", Label: "Title", Type: "text", Placeholder: "Checkout API"},
				{Key: "icon", Label: "Icon", Type: "text", Placeholder: "🛒 or https://example.com/icon.svg"},
				{Key: "env", Label: "Environment", Type: "text", Placeholder: "prod"},
				{Key: "host", Label: "Host", Type: "text", Placeholder: "127.0.0.1"},
				{Key: "port", Label: "Port", Type: "number", Placeholder: "8080"},
				{Key: "health_url", Label: "Health URL", Type: "text", Placeholder: "http://127.0.0.1:8080/healthz"},
				{Key: "metrics_url", Label: "Metrics URL", Type: "text", Placeholder: "http://127.0.0.1:8080/metrics"},
				{Key: "description", Label: "Description", Type: "text", Placeholder: "Payments service"},
				{Key: "tags", Label: "Tags", Type: "list", Placeholder: "backend, critical"},
			},
		},
		{
			ID:          "shortcuts",
			Title:       "Shortcuts",
			Description: "Browser links surfaced by hop link and the cockpit.",
			Fields: []visualField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "grafana", Required: true},
				{Key: "url", Label: "URL", Type: "text", Placeholder: "https://grafana.example.com", Required: true},
				{Key: "description", Label: "Description", Type: "text", Placeholder: "Metrics dashboards"},
				{Key: "keywords", Label: "Keywords", Type: "list", Placeholder: "metrics, dashboards"},
			},
		},
	}
}

func (s *Server) loadVisualView() (visualView, error) {
	path := strings.TrimSpace(s.options.ConfigPath)
	readOnly := path == ""
	cfg := config.Default()
	if !readOnly {
		loaded, _, err := config.Load(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return visualView{}, err
			}
		} else {
			cfg = loaded
		}
	}
	sections := visualSections()
	out := make([]visualSectionView, 0, len(sections))
	for _, section := range sections {
		view := visualSectionView{visualSection: section, Items: []map[string]any{}}
		switch section.ID {
		case "servers":
			for _, item := range cfg.Servers {
				view.Items = append(view.Items, toVisualMap(item))
			}
		case "apps":
			for _, item := range cfg.Apps {
				view.Items = append(view.Items, toVisualMap(item))
			}
		case "shortcuts":
			for _, item := range cfg.Shortcuts {
				view.Items = append(view.Items, toVisualMap(item))
			}
		}
		out = append(out, view)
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
	section := strings.ToLower(strings.TrimSpace(request.Section))
	name, _ := request.Item["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		writeError(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	if existing := s.existingVisualItem(section, name); existing != nil {
		for key, value := range request.Item {
			existing[key] = value
		}
		request.Item = existing
	}
	var err error
	switch section {
	case "servers":
		var entry config.ServerConfig
		if err = fromVisualMap(request.Item, &entry); err == nil {
			if entry.SSH == "" && entry.Host == "" {
				entry.SSH = entry.Name
			}
			_, err = config.UpsertServer(path, entry)
		}
	case "apps":
		var entry config.AppConfig
		if err = fromVisualMap(request.Item, &entry); err == nil {
			_, err = config.UpsertApp(path, entry)
		}
	case "shortcuts":
		var entry config.ShortcutConfig
		if err = fromVisualMap(request.Item, &entry); err == nil {
			_, err = config.UpsertShortcut(path, entry)
		}
	default:
		writeError(w, http.StatusBadRequest, errors.New("unknown section: "+section))
		return
	}
	if err != nil {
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
	var err error
	switch section {
	case "servers":
		_, err = config.RemoveServer(path, name)
	case "apps":
		_, err = config.RemoveApp(path, name)
	case "shortcuts":
		_, err = config.RemoveShortcut(path, name)
	default:
		writeError(w, http.StatusBadRequest, errors.New("unknown section: "+section))
		return
	}
	if err != nil {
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

func (s *Server) existingVisualItem(section, name string) map[string]any {
	path := strings.TrimSpace(s.options.ConfigPath)
	if path == "" {
		return nil
	}
	cfg, _, err := config.Load(path)
	if err != nil {
		return nil
	}
	switch section {
	case "servers":
		for _, item := range cfg.Servers {
			if strings.EqualFold(item.Name, name) {
				return toVisualMap(item)
			}
		}
	case "apps":
		for _, item := range cfg.Apps {
			if strings.EqualFold(item.Name, name) {
				return toVisualMap(item)
			}
		}
	case "shortcuts":
		for _, item := range cfg.Shortcuts {
			if strings.EqualFold(item.Name, name) {
				return toVisualMap(item)
			}
		}
	}
	return nil
}

func toVisualMap(value any) map[string]any {
	data, err := yaml.Marshal(value)
	if err != nil {
		return map[string]any{}
	}
	out := map[string]any{}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func fromVisualMap(item map[string]any, out any) error {
	sanitizeVisual(item)
	data, err := yaml.Marshal(item)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(data, out)
}

func sanitizeVisual(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			typed[key] = sanitizeVisual(item)
		}
		return typed
	case []any:
		for i, item := range typed {
			typed[i] = sanitizeVisual(item)
		}
		return typed
	case float64:
		if typed == math.Trunc(typed) {
			return int(typed)
		}
		return typed
	default:
		return value
	}
}
