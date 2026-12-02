package web

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/diag"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/plugin"
	"github.com/SlimaineB/hop/internal/registry"
	"github.com/SlimaineB/hop/internal/search"
)

type indexData struct {
	Title         string
	Script        string
	InitialQuery  string
	Shortcuts     []config.ShortcutConfig
	Source        string
	Providers     []string
	ShowProviders bool
	Eyebrow       string
	Heading       string
	Lede          string
	Placeholder   string
	EmptyHint     string
	ShowStats     bool
	ConfigActions []ConfigAction
}

// ConfigAction opens the inline config drawer for the sections used by a page.
type ConfigAction struct {
	Label    string
	Sections string
	Add      string
	Primary  bool
}

type podData struct {
	Title      string
	Script     string
	Detail     *app.Detail
	Diagnosis  *diag.Report
	BackQuery  string
	K9s        string
	TimeRange  *search.TimeRange
	RangeLabel string
}

type errorData struct {
	Title     string
	Script    string
	Message   string
	BackQuery string
}

type dashboardData struct {
	Title  string
	Script string
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if r.URL.Path != "/dashboard" {
		http.NotFound(w, r)
		return
	}
	if query := strings.TrimSpace(r.URL.Query().Get("q")); query != "" {
		http.Redirect(w, r, "/search?q="+url.QueryEscape(query), http.StatusTemporaryRedirect)
		return
	}
	s.render(w, http.StatusOK, "dashboard.html", dashboardData{
		Title:  "Overview",
		Script: "dashboard.js",
	})
}

func (s *Server) handleCockpit(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if r.URL.Path != "/" && r.URL.Path != "/cockpit" {
		http.NotFound(w, r)
		return
	}
	s.render(w, http.StatusOK, "cockpit.html", struct{}{})
}

func (s *Server) handleAPIDashboard(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.dashboard == nil {
		writeError(w, http.StatusServiceUnavailable, errText("dashboard unavailable"))
		return
	}
	force, _ := strconv.ParseBool(r.URL.Query().Get("refresh"))
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	overview, err := s.dashboard.Overview(ctx, force)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, overview)
}

func (s *Server) handleAPIDashboardServers(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.dashboard == nil {
		writeError(w, http.StatusServiceUnavailable, errText("dashboard unavailable"))
		return
	}
	force, _ := strconv.ParseBool(r.URL.Query().Get("refresh"))
	cards, err := s.dashboard.ServerCards(force)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": cards, "checked_at": time.Now()})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if r.URL.Path != "/search" {
		http.NotFound(w, r)
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	shortcuts := make([]config.ShortcutConfig, 0, len(s.options.Shortcuts))
	for _, shortcut := range s.options.Shortcuts {
		if safeURL(shortcut.URL) != "" {
			shortcuts = append(shortcuts, shortcut)
		}
	}
	s.render(w, http.StatusOK, "index.html", indexData{
		Title:        "Search",
		Script:       "index.js",
		InitialQuery: query,
		Shortcuts:    shortcuts,
		Eyebrow:      "Universal search",
		Heading:      "Search everything",
		Lede:         "One query across pods, VMs, containers, repositories, packages and tickets.",
		Placeholder:  "Search anything…",
		EmptyHint:    "No source matches this query. Try fewer constraints or a partial name.",
		ShowStats:    true,
		ConfigActions: []ConfigAction{
			{Label: "Configure", Sections: "shortcuts"},
			{Label: "Add shortcut", Sections: "shortcuts", Add: "shortcuts", Primary: true},
		},
	})
}

var domainPages = map[string]struct {
	Source        string
	Title         string
	Eyebrow       string
	Heading       string
	Lede          string
	Placeholder   string
	EmptyHint     string
	ShowStats     bool
	ConfigActions []ConfigAction
}{
	"/kubernetes": {
		Source:      "pods",
		Title:       "Kubernetes",
		Eyebrow:     "Pods",
		Heading:     "Kubernetes",
		Lede:        "Pods across every context. Filter by name, namespace, environment, owner, label or image.",
		Placeholder: "Filter pods…",
		EmptyHint:   "No pod matches this filter.",
		ShowStats:   true,
		ConfigActions: []ConfigAction{
			{Label: "Configure", Sections: "kubeconfigs,kube_contexts"},
			{Label: "Add kubeconfig", Sections: "kubeconfigs", Add: "kubeconfigs", Primary: true},
		},
	},
	"/containers": {
		Source:      "containers",
		Title:       "Containers",
		Eyebrow:     "Runtime",
		Heading:     "Containers",
		Lede:        "Local Docker and Podman workloads, images and compose projects.",
		Placeholder: "Filter containers, images or projects…",
		EmptyHint:   "No container matches this filter.",
	},
	"/git": {
		Source:      "repos",
		Title:       "Git",
		Eyebrow:     "Git",
		Heading:     "Git",
		Lede:        "Local checkouts with branch, commit and remote status.",
		Placeholder: "Filter repositories, branches or commits…",
		EmptyHint:   "No Git repo matches this filter.",
		ConfigActions: []ConfigAction{
			{Label: "Configure", Sections: "git_repos,git_roots"},
			{Label: "Add repo", Sections: "git_repos", Add: "git_repos", Primary: true},
			{Label: "Add root", Sections: "git_roots", Add: "git_roots", Primary: true},
		},
	},
	"/registries": {
		Source:      "registries",
		Title:       "Registries",
		Eyebrow:     "Container",
		Heading:     "Container registries",
		Lede:        "Container registry endpoints, credentials and package images. Add a registry here, then browse images from Packages.",
		Placeholder: "Filter registries by name, host or type…",
		EmptyHint:   "No container registry matches this filter.",
		ConfigActions: []ConfigAction{
			{Label: "Configure", Sections: "container_registries"},
			{Label: "Add registry", Sections: "container_registries", Add: "container_registries", Primary: true},
		},
	},
	"/packages": {
		Source:      "packages",
		Title:       "Packages",
		Eyebrow:     "Images",
		Heading:     "Packages",
		Lede:        "Container images and tags discovered from pods and registries. Copy a tag to another configured registry.",
		Placeholder: "Filter images, registries or tags…",
		EmptyHint:   "No package matches this filter.",
		ConfigActions: []ConfigAction{
			{Label: "Configure", Sections: "packages_images"},
			{Label: "Add image", Sections: "packages_images", Add: "packages_images", Primary: true},
		},
	},
	"/tickets": {
		Source:      "tickets",
		Title:       "Tickets",
		Eyebrow:     "Issue trackers",
		Heading:     "Tickets",
		Lede:        "Search Jira, GitLab, GitHub and Bitbucket tickets by key, title or status.",
		Placeholder: "Search ticket key or title…",
		EmptyHint:   "Type a ticket key or title to search.",
		ConfigActions: []ConfigAction{
			{Label: "Configure", Sections: "providers"},
			{Label: "Add provider", Sections: "providers", Add: "providers", Primary: true},
		},
	},
}

func (s *Server) handleDomain(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	page, ok := domainPages[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.render(w, http.StatusOK, "index.html", indexData{
		Title:         page.Title,
		Script:        "index.js",
		InitialQuery:  strings.TrimSpace(r.URL.Query().Get("q")),
		Source:        page.Source,
		Providers:     s.domainProviders(page.Source),
		ShowProviders: page.Source == "repos" || page.Source == "packages" || page.Source == "tickets",
		Eyebrow:       page.Eyebrow,
		Heading:       page.Heading,
		Lede:          page.Lede,
		Placeholder:   page.Placeholder,
		EmptyHint:     page.EmptyHint,
		ShowStats:     page.ShowStats,
		ConfigActions: page.ConfigActions,
	})
}

func (s *Server) domainProviders(source string) []string {
	cfg := s.options.Config
	if cfg == nil {
		return nil
	}
	switch source {
	case "tickets":
		providers := make([]string, 0, len(cfg.Providers))
		for id := range cfg.Providers {
			id = strings.ToLower(strings.TrimSpace(id))
			if id != "" {
				providers = append(providers, id)
			}
		}
		sort.Strings(providers)
		return providers
	case "packages":
		if len(cfg.ContainerRegistries) == 0 {
			return []string{"ghcr", "gitlab"}
		}
		seen := make(map[string]bool, len(cfg.ContainerRegistries))
		providers := make([]string, 0, len(cfg.ContainerRegistries))
		for _, entry := range cfg.ContainerRegistries {
			if strings.TrimSpace(entry.Host) == "" {
				continue
			}
			provider := strings.ToLower(strings.TrimSpace(entry.Type))
			if provider == "" {
				provider = registry.ProviderFor(entry.Host)
			}
			if provider == "" || seen[provider] {
				continue
			}
			seen[provider] = true
			providers = append(providers, provider)
		}
		sort.Strings(providers)
		return providers
	case "repos":
		seen := make(map[string]bool, len(cfg.Git.Providers))
		providers := make([]string, 0, len(cfg.Git.Providers))
		for _, value := range cfg.Git.Providers {
			provider := strings.ToLower(strings.TrimSpace(value))
			if provider == "" || seen[provider] {
				continue
			}
			seen[provider] = true
			providers = append(providers, provider)
		}
		sort.Strings(providers)
		return providers
	}
	return nil
}

func (s *Server) handlePod(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.backend == nil {
		s.render(w, http.StatusServiceUnavailable, "error.html", errorData{
			Title:   "Pod search unavailable",
			Message: "This UI instance only serves the VM/server inventory.",
		})
		return
	}
	values := r.URL.Query()
	ref := kube.PodRef{
		Context:   values.Get("context"),
		Namespace: values.Get("namespace"),
		Name:      values.Get("name"),
	}
	if ref.Context == "" || ref.Namespace == "" || ref.Name == "" {
		s.render(w, http.StatusBadRequest, "error.html", errorData{
			Title:   "Invalid pod link",
			Message: "Missing parameters: context, namespace, and name are required.",
		})
		return
	}
	query := search.Parse(values.Get("q"))
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	detail, err := s.backend.Detail(ctx, ref, query.TimeRange)
	if err != nil {
		status := http.StatusBadGateway
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			status = http.StatusNotFound
		}
		s.render(w, status, "error.html", errorData{
			Title:     "Unable to load pod",
			Message:   err.Error(),
			BackQuery: values.Get("q"),
		})
		return
	}
	k9sCommand := ""
	for _, command := range detail.Commands {
		if command.ID == "k9s" {
			k9sCommand = command.Command
			break
		}
	}
	statsCtx, statsCancel := context.WithTimeout(ctx, 5*time.Second)
	stats, _ := s.backend.PodStats(statsCtx, ref)
	statsCancel()
	s.render(w, http.StatusOK, "pod.html", podData{
		Title:      ref.Name,
		Script:     "pod.js",
		Detail:     detail,
		Diagnosis:  s.diagEngine.DiagnosePod(ctx, detail.Pod, stats),
		BackQuery:  values.Get("q"),
		K9s:        k9sCommand,
		TimeRange:  query.TimeRange,
		RangeLabel: rangeLabel(query.TimeRange),
	})
}

func (s *Server) handleAPISearch(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.backend == nil {
		writeError(w, http.StatusServiceUnavailable, errText("pod search unavailable"))
		return
	}
	values := r.URL.Query()
	limit := 100
	if raw := values.Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 2000 {
			limit = parsed
		}
	}
	refresh, _ := strconv.ParseBool(values.Get("refresh"))
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	result, err := s.backend.Search(ctx, app.SearchRequest{
		Query:        strings.TrimSpace(values.Get("q")),
		Contexts:     parseMulti(values["context"]),
		Namespaces:   parseMulti(values["namespace"]),
		Env:          strings.TrimSpace(values.Get("env")),
		Limit:        limit,
		ForceRefresh: refresh,
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleAPIUnified(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	values := r.URL.Query()
	limit := 100
	if raw := values.Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 2000 {
			limit = parsed
		}
	}
	refresh, _ := strconv.ParseBool(values.Get("refresh"))
	live, _ := strconv.ParseBool(values.Get("live"))
	if !live {
		live, _ = strconv.ParseBool(values.Get("local"))
	}
	tickets, _ := strconv.ParseBool(values.Get("tickets"))
	raw := strings.TrimSpace(values.Get("q"))
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	sources := append(parseMulti(values["source"]), parseMulti(values["sources"])...)
	result := s.registry.Search(ctx, plugin.Query{
		Raw:            raw,
		Parsed:         search.Parse(raw),
		Contexts:       parseMulti(values["context"]),
		Namespaces:     parseMulti(values["namespace"]),
		Env:            strings.TrimSpace(values.Get("env")),
		Limit:          limit,
		ForceRefresh:   refresh,
		Local:          live,
		IncludeNetwork: tickets && !live,
		Sources:        sources,
	})
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleAPIPod(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.backend == nil {
		writeError(w, http.StatusServiceUnavailable, errText("pod search unavailable"))
		return
	}
	values := r.URL.Query()
	ref := kube.PodRef{
		Context:   values.Get("context"),
		Namespace: values.Get("namespace"),
		Name:      values.Get("name"),
	}
	if ref.Context == "" || ref.Namespace == "" || ref.Name == "" {
		writeError(w, http.StatusBadRequest, errText("context, namespace and name are required"))
		return
	}
	query := search.Parse(values.Get("q"))
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	detail, err := s.backend.Detail(ctx, ref, query.TimeRange)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleAPIPodDiag(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.backend == nil {
		writeError(w, http.StatusServiceUnavailable, errText("pod search unavailable"))
		return
	}
	values := r.URL.Query()
	ref := kube.PodRef{
		Context:   values.Get("context"),
		Namespace: values.Get("namespace"),
		Name:      values.Get("name"),
	}
	if ref.Context == "" || ref.Namespace == "" || ref.Name == "" {
		writeError(w, http.StatusBadRequest, errText("context, namespace and name are required"))
		return
	}
	query := search.Parse(values.Get("q"))
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	detail, err := s.backend.Detail(ctx, ref, query.TimeRange)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	statsCtx, statsCancel := context.WithTimeout(ctx, 8*time.Second)
	stats, _ := s.backend.PodStats(statsCtx, ref)
	statsCancel()
	writeJSON(w, http.StatusOK, s.diagEngine.DiagnosePod(ctx, detail.Pod, stats))
}

func (s *Server) handleAPIPodStats(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.backend == nil {
		writeError(w, http.StatusServiceUnavailable, errText("pod search unavailable"))
		return
	}
	values := r.URL.Query()
	ref := kube.PodRef{
		Context:   values.Get("context"),
		Namespace: values.Get("namespace"),
		Name:      values.Get("name"),
	}
	if ref.Context == "" || ref.Namespace == "" || ref.Name == "" {
		writeError(w, http.StatusBadRequest, errText("context, namespace and name are required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	stats, err := s.backend.PodStats(ctx, ref)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) handleAPIPodLogs(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.backend == nil {
		writeError(w, http.StatusServiceUnavailable, errText("pod search unavailable"))
		return
	}
	values := r.URL.Query()
	ref := kube.PodRef{
		Context:   values.Get("context"),
		Namespace: values.Get("namespace"),
		Name:      values.Get("name"),
	}
	if ref.Context == "" || ref.Namespace == "" || ref.Name == "" {
		writeError(w, http.StatusBadRequest, errText("context, namespace and name are required"))
		return
	}
	query := search.Parse(values.Get("q"))
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	logs, err := s.backend.PodLogs(ctx, ref, query.TimeRange)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs, "at": time.Now(), "range": rangeLabel(query.TimeRange)})
}

func (s *Server) handleAPIContexts(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.backend == nil {
		writeJSON(w, http.StatusOK, map[string]any{"contexts": []any{}, "error": ""})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	contexts, err := s.backend.Contexts(ctx)
	if err != nil && len(contexts) == 0 {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"contexts": contexts, "error": errorString(err)})
}

func (s *Server) handleAPIStats(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if s.options.Stats != nil {
		writeJSON(w, http.StatusOK, s.options.Stats())
		return
	}
	if s.backend == nil {
		writeJSON(w, http.StatusOK, map[string]any{})
		return
	}
	writeJSON(w, http.StatusOK, s.backend.Stats())
}

func parseMulti(values []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part == "" || seen[part] {
				continue
			}
			seen[part] = true
			out = append(out, part)
		}
	}
	return out
}

type errText string

func (e errText) Error() string { return string(e) }

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
