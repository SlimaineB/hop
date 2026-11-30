package web

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"sort"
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
	Immutable   bool          `json:"immutable,omitempty"`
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
		{
			ID:          "providers",
			Title:       "Issue providers",
			Description: "Jira and GitLab tickets used by hop issue and the Tickets view.",
			Fields: []visualField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "jira", Required: true},
				{Key: "type", Label: "Type", Type: "text", Placeholder: "jira or gitlab"},
				{Key: "base_url", Label: "Base URL", Type: "text", Placeholder: "https://company.atlassian.net"},
				{Key: "username", Label: "Username / email", Type: "text", Placeholder: "me@example.com"},
				{Key: "username_env", Label: "Username env", Type: "text", Placeholder: "JIRA_USER"},
				{Key: "token", Label: "Token", Type: "text", Placeholder: "token or leave empty"},
				{Key: "token_env", Label: "Token env", Type: "text", Placeholder: "JIRA_TOKEN"},
				{Key: "auth_scheme", Label: "Auth scheme", Type: "text", Placeholder: "bearer, basic or private-token"},
				{Key: "projects", Label: "Projects", Type: "list", Placeholder: "OPS, DEV"},
				{Key: "groups", Label: "Groups", Type: "list", Placeholder: "platform"},
				{Key: "keywords", Label: "Keywords", Type: "list", Placeholder: "jira, ticket"},
				{Key: "timeout", Label: "Timeout", Type: "text", Placeholder: "10s"},
			},
		},
		{
			ID:          "git_roots",
			Title:       "Git roots",
			Description: "Directories scanned by hop git for repositories.",
			Immutable:   true,
			Fields: []visualField{
				{Key: "name", Label: "Path", Type: "text", Placeholder: "~/dev", Required: true},
			},
		},
		{
			ID:          "kubeconfigs",
			Title:       "Kubeconfigs",
			Description: "Extra kubeconfig files merged into the Kubernetes views.",
			Immutable:   true,
			Fields: []visualField{
				{Key: "name", Label: "Path", Type: "text", Placeholder: "~/.kube/config", Required: true},
			},
		},
		{
			ID:          "registries",
			Title:       "Container registries",
			Description: "Registries used by hop packages for image tags.",
			Fields: []visualField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "ghcr", Required: true},
				{Key: "host", Label: "Host", Type: "text", Placeholder: "ghcr.io", Required: true},
				{Key: "type", Label: "Type", Type: "text", Placeholder: "ghcr or gitlab"},
				{Key: "username", Label: "Username", Type: "text", Placeholder: "me"},
				{Key: "username_env", Label: "Username env", Type: "text", Placeholder: "GHCR_USER"},
				{Key: "token_env", Label: "Token env", Type: "text", Placeholder: "GHCR_TOKEN"},
				{Key: "images", Label: "Images", Type: "list", Placeholder: "group/app, group/api"},
			},
		},
		{
			ID:          "s3_sources",
			Title:       "S3 sources",
			Description: "AWS profiles, buckets and S3-compatible endpoints used by hop files.",
			Fields: []visualField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "lab", Required: true},
				{Key: "bucket", Label: "Bucket", Type: "text", Placeholder: "my-bucket"},
				{Key: "prefix", Label: "Prefix", Type: "text", Placeholder: "logs/"},
				{Key: "region", Label: "Region", Type: "text", Placeholder: "us-east-1"},
				{Key: "profile", Label: "AWS profile", Type: "text", Placeholder: "default"},
				{Key: "endpoint", Label: "Endpoint", Type: "text", Placeholder: "http://localhost:4566"},
			},
		},
		{
			ID:          "file_sources",
			Title:       "File sources",
			Description: "Local and SSH roots shown by hop files.",
			Fields: []visualField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "prod", Required: true},
				{Key: "type", Label: "Type", Type: "text", Placeholder: "local or ssh", Required: true},
				{Key: "root", Label: "Root", Type: "text", Placeholder: "/var/log"},
				{Key: "server", Label: "Server", Type: "text", Placeholder: "prod-api-01"},
				{Key: "host", Label: "Host", Type: "text", Placeholder: "10.0.0.10"},
				{Key: "user", Label: "User", Type: "text", Placeholder: "ubuntu"},
				{Key: "port", Label: "Port", Type: "number", Placeholder: "22"},
				{Key: "proxy_jump", Label: "Proxy jump", Type: "text", Placeholder: "bastion"},
			},
		},
		{
			ID:          "workspaces",
			Title:       "Workspaces",
			Description: "Context patterns and links shown by the cockpit.",
			Fields: []visualField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "prod", Required: true},
				{Key: "context", Label: "Context pattern", Type: "text", Placeholder: "*-prod-*", Required: true},
				{Key: "env", Label: "Environment", Type: "text", Placeholder: "prod"},
				{Key: "display", Label: "Display", Type: "text", Placeholder: "Production"},
				{Key: "org_id", Label: "Org ID", Type: "text", Placeholder: "org_123"},
			},
		},
		{
			ID:          "plugins",
			Title:       "Plugins",
			Description: "External command sources used by search.",
			Fields: []visualField{
				{Key: "name", Label: "ID", Type: "text", Placeholder: "jira-search", Required: true},
				{Key: "title", Label: "Title", Type: "text", Placeholder: "Jira search"},
				{Key: "kind", Label: "Kind", Type: "text", Placeholder: "ticket"},
				{Key: "selectors", Label: "Selectors", Type: "list", Placeholder: "jira, ticket"},
				{Key: "command", Label: "Command", Type: "text", Placeholder: "/usr/local/bin/jira-search"},
				{Key: "args", Label: "Arguments", Type: "list", Placeholder: "--json, --limit=20"},
				{Key: "timeout", Label: "Timeout", Type: "text", Placeholder: "10s"},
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
		case "providers":
			names := make([]string, 0, len(cfg.Providers))
			for name := range cfg.Providers {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				item := toVisualMap(cfg.Providers[name])
				item["name"] = name
				view.Items = append(view.Items, item)
			}
		case "git_roots":
			for _, root := range cfg.Git.Roots {
				view.Items = append(view.Items, map[string]any{"name": root})
			}
		case "registries":
			for _, item := range cfg.Packages.Registries {
				view.Items = append(view.Items, toVisualMap(item))
			}
		case "s3_sources":
			for _, item := range cfg.S3.Sources {
				view.Items = append(view.Items, toVisualMap(item))
			}
		case "file_sources":
			for _, item := range cfg.Files.Sources {
				view.Items = append(view.Items, toVisualMap(item))
			}
		case "workspaces":
			for _, item := range cfg.Workspaces {
				view.Items = append(view.Items, toVisualMap(item))
			}
		case "kubeconfigs":
			for _, item := range cfg.Kube.Kubeconfigs {
				view.Items = append(view.Items, map[string]any{"name": item})
			}
		case "plugins":
			for _, item := range cfg.Plugins {
				visual := toVisualMap(item)
				visual["name"] = item.ID
				view.Items = append(view.Items, visual)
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
	case "providers":
		var entry config.ProviderConfig
		if err = fromVisualMap(request.Item, &entry); err == nil {
			_, err = config.UpsertProvider(path, name, entry)
		}
	case "git_roots":
		_, err = config.AddGitPath(path, name, true)
	case "registries":
		var entry config.RegistryConfig
		if err = fromVisualMap(request.Item, &entry); err == nil {
			_, err = config.UpsertRegistry(path, entry)
		}
	case "s3_sources":
		var entry config.S3SourceConfig
		if err = fromVisualMap(request.Item, &entry); err == nil {
			_, err = config.UpsertS3Source(path, entry)
		}
	case "file_sources":
		var entry config.FileSourceConfig
		if err = fromVisualMap(request.Item, &entry); err == nil {
			_, err = config.UpsertFileSource(path, entry)
		}
	case "workspaces":
		var entry config.Workspace
		if err = fromVisualMap(request.Item, &entry); err == nil {
			_, err = config.UpsertWorkspace(path, entry)
		}
	case "kubeconfigs":
		_, err = config.AddKubeconfig(path, name)
	case "plugins":
		request.Item["id"] = name
		delete(request.Item, "name")
		var entry config.PluginConfig
		if err = fromVisualMap(request.Item, &entry); err == nil {
			_, err = config.UpsertPlugin(path, entry)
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
	case "providers":
		_, err = config.RemoveProvider(path, name)
	case "git_roots":
		_, err = config.RemoveGitPath(path, name, true)
	case "registries":
		_, err = config.RemoveRegistry(path, name)
	case "s3_sources":
		_, err = config.RemoveS3Source(path, name)
	case "file_sources":
		_, err = config.RemoveFileSource(path, name)
	case "workspaces":
		_, err = config.RemoveWorkspace(path, name)
	case "kubeconfigs":
		_, err = config.RemoveKubeconfig(path, name)
	case "plugins":
		_, err = config.RemovePlugin(path, name)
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
	case "providers":
		for providerName, item := range cfg.Providers {
			if strings.EqualFold(providerName, name) {
				visual := toVisualMap(item)
				visual["name"] = providerName
				return visual
			}
		}
	case "git_roots":
		for _, item := range cfg.Git.Roots {
			if strings.EqualFold(item, name) {
				return map[string]any{"name": item}
			}
		}
	case "registries":
		for _, item := range cfg.Packages.Registries {
			if strings.EqualFold(item.Name, name) {
				return toVisualMap(item)
			}
		}
	case "s3_sources":
		for _, item := range cfg.S3.Sources {
			if strings.EqualFold(item.Name, name) {
				return toVisualMap(item)
			}
		}
	case "file_sources":
		for _, item := range cfg.Files.Sources {
			if strings.EqualFold(item.Name, name) {
				return toVisualMap(item)
			}
		}
	case "workspaces":
		for _, item := range cfg.Workspaces {
			if strings.EqualFold(item.Name, name) {
				return toVisualMap(item)
			}
		}
	case "kubeconfigs":
		for _, item := range cfg.Kube.Kubeconfigs {
			if strings.EqualFold(item, name) {
				return map[string]any{"name": item}
			}
		}
	case "plugins":
		for _, item := range cfg.Plugins {
			if strings.EqualFold(item.ID, name) {
				visual := toVisualMap(item)
				visual["name"] = item.ID
				return visual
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
