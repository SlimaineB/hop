package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/dashboard"
	"github.com/SlimaineB/hop/internal/diag"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/servers"
)

type appPortalPage struct {
	Name   string
	Title  string
	Script string
}

type appPortal struct {
	App       appPortalApp      `json:"app"`
	Report    *diag.Report      `json:"report,omitempty"`
	Version   string            `json:"version,omitempty"`
	Stats     appPortalStats    `json:"stats"`
	Pods      []appPortalPod    `json:"pods"`
	Servers   []appPortalServer `json:"servers"`
	Errors    []string          `json:"errors,omitempty"`
	CheckedAt time.Time         `json:"checked_at"`
}

type appPortalApp struct {
	Name          string                       `json:"name"`
	Title         string                       `json:"title,omitempty"`
	Icon          string                       `json:"icon,omitempty"`
	Description   string                       `json:"description,omitempty"`
	Env           string                       `json:"env,omitempty"`
	Host          string                       `json:"host,omitempty"`
	Port          int                          `json:"port,omitempty"`
	HealthURL     string                       `json:"health_url,omitempty"`
	MetricsURL    string                       `json:"metrics_url,omitempty"`
	Tags          []string                     `json:"tags,omitempty"`
	Links         []config.RenderedAppLink     `json:"links,omitempty"`
	Dependencies  []appPortalDependency        `json:"dependencies,omitempty"`
	Commands      []appPortalCommand           `json:"commands,omitempty"`
	LogPaths      []string                     `json:"log_paths,omitempty"`
	LogTargets    []appPortalQueryTarget       `json:"log_targets,omitempty"`
	MetricTargets []appPortalQueryTarget       `json:"metric_targets,omitempty"`
	Kubernetes    []config.AppKubeTargetConfig `json:"kubernetes,omitempty"`
	ServerNames   []string                     `json:"servers,omitempty"`
	Components    []appPortalComponent         `json:"components,omitempty"`
}

type appPortalQueryTarget struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	URL        string `json:"url,omitempty"`
	GrafanaURL string `json:"grafana_url,omitempty"`
	Query      string `json:"query,omitempty"`
	Context    string `json:"context,omitempty"`
	Namespace  string `json:"namespace,omitempty"`
}

type appPortalComponent struct {
	Index       int                          `json:"index"`
	Name        string                       `json:"name"`
	Title       string                       `json:"title,omitempty"`
	Host        string                       `json:"host,omitempty"`
	Port        int                          `json:"port,omitempty"`
	HealthURL   string                       `json:"health_url,omitempty"`
	MetricsURL  string                       `json:"metrics_url,omitempty"`
	Version     string                       `json:"version,omitempty"`
	LogPaths    []string                     `json:"log_paths,omitempty"`
	Kubernetes  []config.AppKubeTargetConfig `json:"kubernetes,omitempty"`
	ServerNames []string                     `json:"servers,omitempty"`
}

type appPortalDependency struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	Type  string `json:"type,omitempty"`
}

type appPortalCommand struct {
	Index       int    `json:"index"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Command     string `json:"command"`
	Confirm     bool   `json:"confirm,omitempty"`
}

type appPortalStats struct {
	Pods        int `json:"pods"`
	Ready       int `json:"ready"`
	NotReady    int `json:"not_ready"`
	Running     int `json:"running"`
	Pending     int `json:"pending"`
	Failed      int `json:"failed"`
	Restarts    int `json:"restarts"`
	Contexts    int `json:"contexts"`
	Namespaces  int `json:"namespaces"`
	Servers     int `json:"servers"`
	ServersDown int `json:"servers_down"`
	ServersWarn int `json:"servers_warn"`
	Probes      int `json:"probes"`
	ProbesOK    int `json:"probes_ok"`
	Findings    int `json:"findings"`
}

type appPortalPod struct {
	Context   string `json:"context"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Phase     string `json:"phase,omitempty"`
	Node      string `json:"node,omitempty"`
	App       string `json:"app,omitempty"`
	Component string `json:"component,omitempty"`
	Ready     bool   `json:"ready"`
	Restarts  int32  `json:"restarts"`
	Age       string `json:"age,omitempty"`
	URL       string `json:"url"`
}

type appPortalServer struct {
	dashboard.ServerCard
	URL        string `json:"url"`
	SSHCommand string `json:"ssh_command,omitempty"`
}

func (s *Server) handleApp(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	if r.URL.Path != "/app" {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	appConfig, ok := s.findApp(name)
	if !ok {
		s.render(w, http.StatusNotFound, "error.html", errorData{
			Title:   "Application not found",
			Message: fmt.Sprintf("No application named %q is configured.", name),
		})
		return
	}
	title := appConfig.Title
	if title == "" {
		title = appConfig.Name
	}
	s.render(w, http.StatusOK, "app.html", appPortalPage{Name: appConfig.Name, Title: title, Script: "app.js"})
}

func (s *Server) handleAPIApp(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	appConfig, ok := s.findApp(name)
	if !ok {
		writeError(w, http.StatusNotFound, errText("app not found"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	portal := s.buildAppPortal(ctx, appConfig)
	writeJSON(w, http.StatusOK, portal)
}

func (s *Server) handleAPIAppCredential(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("app"))
	appConfig, ok := s.findApp(name)
	if !ok {
		writeError(w, http.StatusNotFound, errText("app not found"))
		return
	}
	linkIndex, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("link")))
	if err != nil {
		writeError(w, http.StatusBadRequest, errText("invalid link index"))
		return
	}
	credIndex, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("credential")))
	if err != nil {
		writeError(w, http.StatusBadRequest, errText("invalid credential index"))
		return
	}
	if linkIndex < 0 || linkIndex >= len(appConfig.Links) {
		writeError(w, http.StatusNotFound, errText("link not found"))
		return
	}
	link := appConfig.Links[linkIndex]
	if credIndex < 0 || credIndex >= len(link.Credentials) {
		writeError(w, http.StatusNotFound, errText("credential not found"))
		return
	}
	cred := link.Credentials[credIndex]
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	value, err := cred.Resolve(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if strings.TrimSpace(value) == "" {
		writeError(w, http.StatusBadGateway, errText("credential is empty"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"app":        appConfig.Name,
		"link":       link.Name,
		"credential": cred.Name,
		"kind":       cred.Kind,
		"secret":     cred.Secret,
		"value":      value,
	})
}

func (s *Server) findApp(name string) (config.AppConfig, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return config.AppConfig{}, false
	}
	for _, appConfig := range s.options.Apps {
		if strings.EqualFold(appConfig.Name, name) {
			return appConfig, true
		}
	}
	return config.AppConfig{}, false
}

func (s *Server) buildAppPortal(ctx context.Context, appConfig config.AppConfig) appPortal {
	serverNames := append([]string(nil), appConfig.Servers...)
	for _, component := range appConfig.Components {
		serverNames = append(serverNames, component.Servers...)
	}
	portal := appPortal{
		App: appPortalApp{
			Name:        appConfig.Name,
			Title:       appConfig.Title,
			Icon:        appConfig.Icon,
			Description: appConfig.Description,
			Env:         appConfig.Env,
			Host:        appConfig.Host,
			Port:        appConfig.Port,
			HealthURL:   appConfig.HealthURL,
			MetricsURL:  appConfig.MetricsURL,
			Tags:        appConfig.Tags,
			Links:       appConfig.RenderedLinks(),
			LogPaths:    appConfig.LogFiles(),
			Kubernetes:  appConfig.Kubernetes,
			ServerNames: uniqueStrings(serverNames),
		},
		CheckedAt: time.Now(),
	}
	components := make([]appPortalComponent, len(appConfig.Components))
	var versions sync.WaitGroup
	for index, component := range appConfig.Components {
		components[index] = appPortalComponent{
			Index:       index,
			Name:        component.Name,
			Title:       component.Title,
			Host:        component.Host,
			Port:        component.Port,
			HealthURL:   component.HealthURL,
			MetricsURL:  component.MetricsURL,
			LogPaths:    component.LogFiles(),
			Kubernetes:  component.Kubernetes,
			ServerNames: component.Servers,
		}
		if component.VersionURL != "" || component.VersionCommand != "" {
			versions.Add(1)
			go func(index int, component config.AppComponentConfig) {
				defer versions.Done()
				components[index].Version = s.fetchAppVersion(ctx, config.AppConfig{
					VersionURL:     component.VersionURL,
					VersionCommand: component.VersionCommand,
				})
			}(index, component)
		}
	}
	versions.Wait()
	portal.App.Components = components
	for index, dep := range appConfig.Dependencies {
		portal.App.Dependencies = append(portal.App.Dependencies, appPortalDependency{Index: index, Name: dep.Name, Type: dep.Type})
	}
	for index, command := range appConfig.Commands {
		portal.App.Commands = append(portal.App.Commands, appPortalCommand{
			Index:       index,
			Name:        command.Name,
			Description: command.Description,
			Command:     command.Command,
			Confirm:     command.Confirm,
		})
	}
	if s.diagEngine != nil {
		portal.Report = s.diagEngine.DiagnoseApp(ctx, appConfig)
		if portal.Report != nil {
			portal.Stats.Probes = len(portal.Report.Probes)
			for _, probe := range portal.Report.Probes {
				if probe.OK {
					portal.Stats.ProbesOK++
				}
			}
			portal.Stats.Findings = len(portal.Report.Findings)
		}
	}
	portal.Version = s.fetchAppVersion(ctx, appConfig)
	portal.Pods, portal.Errors = s.appPods(ctx, appConfig, portal.Errors)
	portal.App.LogTargets, portal.App.MetricTargets = s.appQueryTargets(appConfig, portal.Pods)
	s.appServers(&portal)
	for _, pod := range portal.Pods {
		portal.Stats.Pods++
		if pod.Ready {
			portal.Stats.Ready++
		} else {
			portal.Stats.NotReady++
		}
		portal.Stats.Restarts += int(pod.Restarts)
		switch pod.Phase {
		case "Running":
			portal.Stats.Running++
		case "Pending":
			portal.Stats.Pending++
		case "Failed":
			portal.Stats.Failed++
		}
	}
	portal.Stats.Contexts = uniqueCount(portal.Pods, func(pod appPortalPod) string { return pod.Context })
	portal.Stats.Namespaces = uniqueCount(portal.Pods, func(pod appPortalPod) string { return pod.Namespace })
	sort.SliceStable(portal.Pods, func(i, j int) bool {
		left, right := podRank(portal.Pods[i]), podRank(portal.Pods[j])
		if left != right {
			return left < right
		}
		if portal.Pods[i].Namespace != portal.Pods[j].Namespace {
			return portal.Pods[i].Namespace < portal.Pods[j].Namespace
		}
		return portal.Pods[i].Name < portal.Pods[j].Name
	})
	return portal
}

func (s *Server) appQueryTargets(appConfig config.AppConfig, pods []appPortalPod) ([]appPortalQueryTarget, []appPortalQueryTarget) {
	if s.options.Config == nil {
		return nil, nil
	}
	contextName, namespace := "", ""
	targets := append([]config.AppKubeTargetConfig(nil), appConfig.Kubernetes...)
	for _, component := range appConfig.Components {
		targets = append(targets, component.Kubernetes...)
	}
	for _, target := range targets {
		if contextName == "" {
			contextName = target.Context
		}
		if namespace == "" {
			namespace = target.Namespace
		}
		if contextName != "" && namespace != "" {
			break
		}
	}
	if len(pods) > 0 {
		if contextName == "" {
			contextName = pods[0].Context
		}
		if namespace == "" {
			namespace = pods[0].Namespace
		}
	}
	appLabel := appConfig.Name
	for _, pod := range pods {
		if pod.Component == "" && strings.TrimSpace(pod.App) != "" {
			appLabel = pod.App
			break
		}
	}
	resolved := s.options.Config.Resolve(contextName, contextName)
	rendered := resolved.Links.RenderApp(config.TemplateData{
		Context:   contextName,
		Cluster:   contextName,
		Env:       firstNonEmpty(appConfig.Env, resolved.Env),
		OrgID:     resolved.OrgID,
		Namespace: namespace,
		App:       appLabel,
	})
	var logTargets, metricTargets []appPortalQueryTarget
	add := func(list *[]appPortalQueryTarget, kind, name, url, grafanaURL, query string) {
		if strings.TrimSpace(url) == "" && strings.TrimSpace(grafanaURL) == "" && strings.TrimSpace(query) == "" {
			return
		}
		*list = append(*list, appPortalQueryTarget{
			Kind: kind, Name: name, URL: url, GrafanaURL: grafanaURL, Query: query,
			Context: contextName, Namespace: namespace,
		})
	}
	add(&logTargets, "loki", "Loki", rendered.LokiAppExplore, rendered.GrafanaAppLogs, rendered.LokiAppQuery)
	add(&metricTargets, "mimir", "Mimir", rendered.MimirAppExplore, rendered.GrafanaAppMetrics, rendered.MimirAppQuery)
	return logTargets, metricTargets
}

func (s *Server) appPods(ctx context.Context, appConfig config.AppConfig, errors []string) ([]appPortalPod, []string) {
	if s.backend == nil {
		return nil, errors
	}
	type kubeTarget struct {
		target    config.AppKubeTargetConfig
		query     string
		component string
	}
	targets := make([]kubeTarget, 0, len(appConfig.Kubernetes))
	for _, target := range appConfig.Kubernetes {
		targets = append(targets, kubeTarget{target: target, query: appConfig.Name})
	}
	for _, component := range appConfig.Components {
		for _, target := range component.Kubernetes {
			targets = append(targets, kubeTarget{target: target, query: component.Name, component: component.Name})
		}
	}
	seen := map[string]bool{}
	var pods []appPortalPod
	for _, item := range targets {
		query := strings.TrimSpace(item.target.Query)
		if query == "" {
			query = item.query
		}
		req := app.SearchRequest{
			Query:      query,
			Contexts:   nonEmptyList(item.target.Context),
			Namespaces: nonEmptyList(item.target.Namespace),
			Limit:      200,
		}
		searchCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		result, err := s.backend.Search(searchCtx, req)
		cancel()
		if err != nil {
			errors = append(errors, fmt.Sprintf("pods %s/%s: %v", item.target.Context, item.target.Namespace, err))
			continue
		}
		if result == nil {
			continue
		}
		for _, meta := range result.Meta.Errors {
			errors = append(errors, meta.Context+": "+meta.Error)
		}
		hits := result.Hits
		if strings.TrimSpace(item.target.Query) == "" {
			if matched := filterAppPods(hits, query); len(matched) > 0 {
				hits = matched
			}
		}
		for _, hit := range hits {
			pod := hit.Pod
			key := pod.Context + "/" + pod.Namespace + "/" + pod.Name
			if seen[key] {
				continue
			}
			seen[key] = true
			age := ""
			if !pod.StartTime.IsZero() {
				age = humanAge(pod.StartTime)
			}
			pods = append(pods, appPortalPod{
				Context:   pod.Context,
				Namespace: pod.Namespace,
				Name:      pod.Name,
				Phase:     pod.Phase,
				Node:      pod.Node,
				App:       podAppName(pod),
				Component: item.component,
				Ready:     pod.Ready,
				Restarts:  pod.Restarts,
				Age:       age,
				URL:       "/pod?context=" + urlQuery(pod.Context) + "&namespace=" + urlQuery(pod.Namespace) + "&name=" + urlQuery(pod.Name),
			})
		}
	}
	return pods, errors
}

func filterAppPods(hits []app.HitView, name string) []app.HitView {
	needle := strings.ToLower(strings.TrimSpace(name))
	if needle == "" {
		return nil
	}
	out := make([]app.HitView, 0, len(hits))
	for _, hit := range hits {
		pod := hit.Pod
		values := []string{pod.Workload, pod.OwnerName, pod.Labels["app.kubernetes.io/name"], pod.Labels["app"], pod.Labels["k8s-app"], pod.Labels["service"]}
		for _, value := range values {
			value = strings.ToLower(strings.TrimSpace(value))
			if value == "" {
				continue
			}
			if value == needle || strings.Contains(value, needle) || strings.Contains(needle, value) {
				out = append(out, hit)
				break
			}
		}
	}
	return out
}

func podAppName(pod kube.Pod) string {
	for _, key := range []string{"app.kubernetes.io/name", "app", "k8s-app", "k8s-app-name", "service"} {
		if value := strings.TrimSpace(pod.Labels[key]); value != "" {
			return value
		}
	}
	if pod.Workload != "" {
		return pod.Workload
	}
	if pod.OwnerName != "" {
		return pod.OwnerName
	}
	return ""
}

func (s *Server) appServers(portal *appPortal) {
	if len(portal.App.ServerNames) == 0 {
		return
	}
	cards := []dashboard.ServerCard(nil)
	if s.dashboard != nil {
		cards, _ = s.dashboard.ServerCards(false)
	}
	byName := map[string]dashboard.ServerCard{}
	for _, card := range cards {
		byName[strings.ToLower(card.Name)] = card
	}
	inventory := map[string]servers.Server{}
	if s.options.Servers != nil {
		if list, err := s.options.Servers.List(); err == nil {
			for _, server := range list {
				inventory[strings.ToLower(server.Name)] = server
			}
		}
	}
	for _, name := range portal.App.ServerNames {
		key := strings.ToLower(name)
		card, ok := byName[key]
		if !ok {
			if server, found := inventory[key]; found {
				card = dashboard.ServerCard{Name: server.Name, Env: server.Env, Host: server.Host, User: server.User, MetricsURL: server.MetricsURL, HealthURL: server.HealthURL, Status: "unknown", Source: server.Source, Tags: server.Tags}
			} else {
				card = dashboard.ServerCard{Name: name, Status: "unknown"}
			}
		}
		item := appPortalServer{ServerCard: card, URL: "/server?name=" + urlQuery(name)}
		if s.options.Servers != nil {
			item.SSHCommand, _ = s.options.Servers.SSHCommand(name)
		}
		portal.Servers = append(portal.Servers, item)
		switch card.Status {
		case "down":
			portal.Stats.ServersDown++
		case "warn":
			portal.Stats.ServersWarn++
		}
	}
	portal.Stats.Servers = len(portal.Servers)
}

func (s *Server) fetchAppVersion(ctx context.Context, appConfig config.AppConfig) string {
	if appConfig.VersionCommand != "" {
		cmdCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		output, err := exec.CommandContext(cmdCtx, "sh", "-c", appConfig.VersionCommand).Output()
		if err != nil {
			return ""
		}
		return firstLine(string(output))
	}
	if appConfig.VersionURL == "" {
		return ""
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(reqCtx, http.MethodGet, appConfig.VersionURL, nil)
	if err != nil {
		return ""
	}
	response, err := (&http.Client{Timeout: 3 * time.Second}).Do(request)
	if err != nil {
		return ""
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 400 {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if err != nil {
		return ""
	}
	return appVersionFromBody(body)
}

func appVersionFromBody(body []byte) string {
	text := strings.TrimSpace(string(body))
	if text == "" {
		return ""
	}
	var data any
	if err := json.Unmarshal(body, &data); err == nil {
		return appVersionFromJSON(data)
	}
	return firstLine(text)
}

func appVersionFromJSON(data any) string {
	switch value := data.(type) {
	case map[string]any:
		for _, key := range []string{"version", "build", "tag", "release", "git_commit", "commit"} {
			if nested, ok := value[key]; ok {
				if text := appVersionFromJSON(nested); text != "" {
					return text
				}
			}
		}
	case []any:
		for _, item := range value {
			if text := appVersionFromJSON(item); text != "" {
				return text
			}
		}
	case string:
		return strings.TrimSpace(value)
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	return ""
}

func firstLine(value string) string {
	for _, line := range strings.Split(value, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

func podRank(pod appPortalPod) int {
	switch {
	case pod.Phase == "Failed":
		return 0
	case !pod.Ready:
		return 1
	case pod.Restarts >= 10:
		return 2
	default:
		return 3
	}
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func uniqueCount[T any](items []T, key func(T) string) int {
	seen := map[string]bool{}
	for _, item := range items {
		if value := key(item); value != "" {
			seen[value] = true
		}
	}
	return len(seen)
}

func nonEmptyList(value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return []string{value}
}

func urlQuery(value string) string {
	return url.QueryEscape(value)
}
