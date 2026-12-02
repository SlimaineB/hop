package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/glob"
	"github.com/SlimaineB/hop/internal/kube"
)

type kubeContextItem struct {
	Name        string `json:"name"`
	Cluster     string `json:"cluster,omitempty"`
	Env         string `json:"env,omitempty"`
	EnvOverride string `json:"env_override,omitempty"`
	Display     string `json:"display,omitempty"`
	Included    bool   `json:"included"`
}

type kubeContextsView struct {
	ConfigPath   string            `json:"config_path"`
	ReadOnly     bool              `json:"read_only"`
	Include      []string          `json:"include"`
	Exclude      []string          `json:"exclude"`
	Environments []string          `json:"environments"`
	Contexts     []kubeContextItem `json:"contexts"`
	Error        string            `json:"error,omitempty"`
}

func (s *Server) handleAPIKubeContexts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		s.loadKubeContexts(w)
	case http.MethodPost:
		s.saveKubeContexts(w, r)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) kubeConfig() *config.Config {
	if path := strings.TrimSpace(s.options.ConfigPath); path != "" {
		if cfg, _, err := config.Load(path); err == nil {
			return cfg
		}
	}
	return s.options.Config
}

func (s *Server) loadKubeContexts(w http.ResponseWriter) {
	cfg := s.kubeConfig()
	path := strings.TrimSpace(s.options.ConfigPath)
	view := kubeContextsView{ConfigPath: path, ReadOnly: path == "" || cfg == nil}
	if cfg == nil {
		view.Error = "no config available"
		writeJSON(w, http.StatusOK, view)
		return
	}
	view.Include = append([]string(nil), cfg.Kube.IncludeContexts...)
	view.Exclude = append([]string(nil), cfg.Kube.ExcludeContexts...)
	view.Environments = append([]string(nil), cfg.Kube.EnvironmentList()...)

	contexts, err := kube.ListAllContexts(cfg.Kube.Kubeconfigs)
	if err != nil {
		view.Error = err.Error()
		writeJSON(w, http.StatusOK, view)
		return
	}
	view.Contexts = make([]kubeContextItem, 0, len(contexts))
	for _, context := range contexts {
		resolved := cfg.Resolve(context.Name, context.Cluster)
		included := (len(cfg.Kube.IncludeContexts) == 0 || glob.MatchAny(cfg.Kube.IncludeContexts, context.Name)) &&
			!glob.MatchAny(cfg.Kube.ExcludeContexts, context.Name)
		view.Contexts = append(view.Contexts, kubeContextItem{
			Name:        context.Name,
			Cluster:     context.Cluster,
			Env:         resolved.Env,
			EnvOverride: cfg.Kube.ContextEnv[context.Name],
			Display:     resolved.Display,
			Included:    included,
		})
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) saveKubeContexts(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(s.options.ConfigPath)
	if path == "" {
		writeError(w, http.StatusConflict, errors.New("context editing is disabled for this UI instance"))
		return
	}
	if !sameOriginRequest(r) {
		writeError(w, http.StatusForbidden, errors.New("cross-origin config writes are not allowed"))
		return
	}
	if contentType := r.Header.Get("Content-Type"); contentType != "" && !strings.HasPrefix(strings.ToLower(contentType), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, errors.New("content type must be application/json"))
		return
	}

	body := http.MaxBytesReader(w, r.Body, maxConfigUpload)
	defer body.Close()
	var request struct {
		Exclude []string           `json:"exclude"`
		Env     *map[string]string `json:"env"`
	}
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("decode request: "+err.Error()))
		return
	}
	env := map[string]string(nil)
	if request.Env != nil {
		env = *request.Env
	} else if cfg := s.kubeConfig(); cfg != nil {
		env = cfg.Kube.ContextEnv
	}
	if _, err := config.UpdateKubeContexts(path, request.Exclude, env); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.loadKubeContexts(w)
}
