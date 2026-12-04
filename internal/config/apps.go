package config

import (
	"context"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/secret"
)

const (
	defaultAppTimeout      = 8 * time.Second
	defaultAppProbeTimeout = 3 * time.Second
	defaultLogSince        = 15 * time.Minute
	defaultLogPattern      = `(?i)\b(error|exception|fatal|panic|traceback)\b`
)

type AppConfig struct {
	Name           string                `yaml:"name"`
	Title          string                `yaml:"title,omitempty"`
	Icon           string                `yaml:"icon,omitempty"`
	Description    string                `yaml:"description,omitempty"`
	Env            string                `yaml:"env,omitempty"`
	Host           string                `yaml:"host,omitempty"`
	Port           int                   `yaml:"port,omitempty"`
	HealthURL      string                `yaml:"health_url,omitempty"`
	HealthType     string                `yaml:"health_type,omitempty"`
	HealthStatus   StatusCodes           `yaml:"health_status,omitempty"`
	MetricsURL     string                `yaml:"metrics_url,omitempty"`
	Server         string                `yaml:"server,omitempty"`
	LogPath        string                `yaml:"log_path,omitempty"`
	LogPaths       []string              `yaml:"log_paths,omitempty"`
	LogPattern     string                `yaml:"log_pattern,omitempty"`
	LogKeywords    []string              `yaml:"log_keywords,omitempty"`
	LogSince       Duration              `yaml:"log_since,omitempty"`
	Timeout        Duration              `yaml:"timeout,omitempty"`
	VersionURL     string                `yaml:"version_url,omitempty"`
	VersionCommand string                `yaml:"version_command,omitempty"`
	Tags           []string              `yaml:"tags,omitempty"`
	Probes         []AppProbeConfig      `yaml:"probes,omitempty"`
	Links          []AppLinkConfig       `yaml:"links,omitempty"`
	Servers        []string              `yaml:"servers,omitempty"`
	Kubernetes     []AppKubeTargetConfig `yaml:"kubernetes,omitempty"`
	Dependencies   []AppDependencyConfig `yaml:"dependencies,omitempty"`
	Commands       []AppCommandConfig    `yaml:"commands,omitempty"`
	Components     []AppComponentConfig  `yaml:"components,omitempty"`
}

// AppComponentConfig describes one runtime component of an application. Each
// component can expose its own port, logs, version and Kubernetes or VM targets.
type AppComponentConfig struct {
	Name           string                `yaml:"name"`
	Title          string                `yaml:"title,omitempty"`
	Host           string                `yaml:"host,omitempty"`
	Port           int                   `yaml:"port,omitempty"`
	HealthURL      string                `yaml:"health_url,omitempty"`
	HealthType     string                `yaml:"health_type,omitempty"`
	HealthStatus   StatusCodes           `yaml:"health_status,omitempty"`
	MetricsURL     string                `yaml:"metrics_url,omitempty"`
	Server         string                `yaml:"server,omitempty"`
	LogPath        string                `yaml:"log_path,omitempty"`
	LogPaths       []string              `yaml:"log_paths,omitempty"`
	LogPattern     string                `yaml:"log_pattern,omitempty"`
	LogKeywords    []string              `yaml:"log_keywords,omitempty"`
	LogSince       Duration              `yaml:"log_since,omitempty"`
	Timeout        Duration              `yaml:"timeout,omitempty"`
	VersionURL     string                `yaml:"version_url,omitempty"`
	VersionCommand string                `yaml:"version_command,omitempty"`
	Servers        []string              `yaml:"servers,omitempty"`
	Kubernetes     []AppKubeTargetConfig `yaml:"kubernetes,omitempty"`
	Probes         []AppProbeConfig      `yaml:"probes,omitempty"`
}

// IsLocalServer reports whether an app target must run on the local hop host.
func IsLocalServer(value string) bool {
	value = strings.TrimSpace(value)
	return value == "" || strings.EqualFold(value, "local")
}

func (c AppComponentConfig) LogFiles() []string {
	if len(c.LogPaths) > 0 {
		return append([]string(nil), c.LogPaths...)
	}
	return normalizeLogPaths(c.LogPath, nil)
}

// AppCommandConfig is a command rendered as a button in the web app portal.
// Confirm asks the browser to require explicit confirmation before running it.
type AppCommandConfig struct {
	Name        string   `yaml:"name,omitempty"`
	Description string   `yaml:"description,omitempty"`
	Command     string   `yaml:"command"`
	Server      string   `yaml:"server,omitempty"`
	Confirm     bool     `yaml:"confirm,omitempty"`
	Timeout     Duration `yaml:"timeout,omitempty"`
}

type AppKubeTargetConfig struct {
	Context   string `json:"context,omitempty" yaml:"context,omitempty"`
	Namespace string `json:"namespace,omitempty" yaml:"namespace,omitempty"`
	Query     string `json:"query,omitempty" yaml:"query,omitempty"`
}

type AppDependencyConfig struct {
	Name       string `yaml:"name"`
	Type       string `yaml:"type,omitempty"`
	DSN        string `yaml:"dsn,omitempty"`
	DSNEnv     string `yaml:"dsn_env,omitempty"`
	DSNCommand string `yaml:"dsn_command,omitempty"`
}

func (d AppDependencyConfig) Resolve(ctx context.Context) (string, error) {
	return secret.Resolve(ctx, secret.Spec{
		Literal: d.DSN,
		Env:     d.DSNEnv,
		Command: d.DSNCommand,
		Timeout: 10 * time.Second,
	})
}

// AppLinkConfig is a named link shown by 'hop app' (UI, Swagger, repository…).
// A link can point to an HTTP URL, a baremetal/VM server, or Kubernetes.
type AppLinkConfig struct {
	Name        string                `yaml:"name,omitempty"`
	Kind        string                `yaml:"kind,omitempty"`
	Icon        string                `yaml:"icon,omitempty"`
	URL         string                `yaml:"url,omitempty"`
	Server      string                `yaml:"server,omitempty"`
	Context     string                `yaml:"context,omitempty"`
	Namespace   string                `yaml:"namespace,omitempty"`
	Credentials []AppCredentialConfig `yaml:"credentials,omitempty"`
}

type AppCredentialConfig struct {
	Name   string `yaml:"name,omitempty"`
	Kind   string `yaml:"kind,omitempty"`
	Value  string `yaml:"value,omitempty"`
	Field  string `yaml:"field,omitempty"`
	Secret bool   `yaml:"secret,omitempty"`
}

func (c AppCredentialConfig) Resolve(ctx context.Context) (string, error) {
	value := strings.TrimSpace(c.Value)
	if env, ok := strings.CutPrefix(value, "env:"); ok {
		return secret.Resolve(ctx, secret.Spec{
			Env:     strings.TrimSpace(env),
			Field:   strings.TrimSpace(c.Field),
			Timeout: 10 * time.Second,
		})
	}
	return secret.Resolve(ctx, secret.Spec{
		Literal: value,
		Field:   strings.TrimSpace(c.Field),
		Timeout: 10 * time.Second,
	})
}

type RenderedAppCredential struct {
	Name   string `json:"name"`
	Kind   string `json:"kind,omitempty"`
	Secret bool   `json:"secret,omitempty"`
}

// RenderedAppLink is an app link with placeholders expanded. Command is set
// for links that resolve to a local hop command (server, Kubernetes).
type RenderedAppLink struct {
	Name        string                  `json:"name"`
	Kind        string                  `json:"kind,omitempty"`
	Icon        string                  `json:"icon,omitempty"`
	URL         string                  `json:"url,omitempty"`
	Command     string                  `json:"command,omitempty"`
	Credentials []RenderedAppCredential `json:"credentials,omitempty"`
}

type AppProbeConfig struct {
	ID       string           `yaml:"id,omitempty"`
	Title    string           `yaml:"title,omitempty"`
	Type     string           `yaml:"type,omitempty"`
	Severity string           `yaml:"severity,omitempty"`
	URL      string           `yaml:"url,omitempty"`
	Host     string           `yaml:"host,omitempty"`
	Port     int              `yaml:"port,omitempty"`
	Path     string           `yaml:"path,omitempty"`
	Pattern  string           `yaml:"pattern,omitempty"`
	Server   string           `yaml:"server,omitempty"`
	Since    Duration         `yaml:"since,omitempty"`
	Command  string           `yaml:"command,omitempty"`
	Timeout  Duration         `yaml:"timeout,omitempty"`
	Expect   DiagnosticExpect `yaml:"expect,omitempty"`
	Remedy   string           `yaml:"remedy,omitempty"`
}

func normalizeApps(apps []AppConfig) []AppConfig {
	out := make([]AppConfig, 0, len(apps))
	seenNames := map[string]bool{}
	for _, app := range apps {
		app.Name = strings.TrimSpace(app.Name)
		if app.Name == "" || seenNames[strings.ToLower(app.Name)] {
			continue
		}
		seenNames[strings.ToLower(app.Name)] = true
		app.Title = strings.TrimSpace(app.Title)
		if app.Title == "" {
			app.Title = app.Name
		}
		app.Description = strings.TrimSpace(app.Description)
		app.Host = strings.TrimSpace(app.Host)
		if app.Host == "" {
			app.Host = "127.0.0.1"
		}
		app.Env = strings.TrimSpace(app.Env)
		if app.Env == "" {
			app.Env = InferEnv(strings.Join([]string{app.Name, app.Host, strings.Join(app.Tags, " ")}, " "))
		}
		app.Tags = cleanList(app.Tags)
		app.HealthURL = strings.TrimSpace(app.HealthURL)
		app.HealthType = normalizeHealthType(app.HealthType)
		app.HealthStatus = normalizeStatusCodes(app.HealthStatus)
		app.MetricsURL = strings.TrimSpace(app.MetricsURL)
		app.Server = strings.TrimSpace(app.Server)
		app.LogPath = strings.TrimSpace(app.LogPath)
		app.LogPaths = normalizeLogPaths(app.LogPath, app.LogPaths)
		if len(app.LogPaths) > 0 {
			app.LogPath = app.LogPaths[0]
		} else {
			app.LogPath = ""
		}
		app.LogPattern = strings.TrimSpace(app.LogPattern)
		app.LogKeywords = cleanList(app.LogKeywords)
		app.VersionURL = strings.TrimSpace(app.VersionURL)
		app.VersionCommand = strings.TrimSpace(app.VersionCommand)
		app.Links = normalizeAppLinks(app.Links)
		app.Servers = normalizeAppServers(app.Servers)
		app.Kubernetes = normalizeAppKubernetes(app.Kubernetes)
		app.Servers, app.Kubernetes = inferAppTargets(app.Servers, app.Kubernetes, app.Links)
		if app.LogPattern == "" {
			app.LogPattern = defaultLogPattern
		}
		if app.LogSince.Get() <= 0 {
			app.LogSince = Duration(defaultLogSince)
		}
		if app.Timeout.Get() <= 0 {
			app.Timeout = Duration(defaultAppTimeout)
		}
		app.Components = normalizeAppComponents(app)
		app.Probes = normalizeAppProbes(app)
		app.Dependencies = normalizeAppDependencies(app.Dependencies)
		app.Commands = normalizeAppCommands(app, app.Commands)
		out = append(out, app)
	}
	return out
}

func normalizeAppComponents(app AppConfig) []AppComponentConfig {
	out := make([]AppComponentConfig, 0, len(app.Components))
	seen := map[string]bool{}
	for _, component := range app.Components {
		component.Name = strings.TrimSpace(component.Name)
		if component.Name == "" || seen[strings.ToLower(component.Name)] {
			continue
		}
		seen[strings.ToLower(component.Name)] = true
		component.Title = strings.TrimSpace(component.Title)
		if component.Title == "" {
			component.Title = component.Name
		}
		component.Host = strings.TrimSpace(component.Host)
		if component.Host == "" {
			component.Host = app.Host
		}
		if component.Port < 0 || component.Port > 65535 {
			component.Port = 0
		}
		component.HealthURL = strings.TrimSpace(component.HealthURL)
		if strings.TrimSpace(component.HealthType) == "" {
			component.HealthType = app.HealthType
		}
		component.HealthType = normalizeHealthType(component.HealthType)
		if len(component.HealthStatus) == 0 {
			component.HealthStatus = append(StatusCodes(nil), app.HealthStatus...)
		}
		component.HealthStatus = normalizeStatusCodes(component.HealthStatus)
		component.MetricsURL = strings.TrimSpace(component.MetricsURL)
		component.Server = strings.TrimSpace(component.Server)
		if component.Server == "" {
			component.Server = app.Server
		}
		component.LogPath = strings.TrimSpace(component.LogPath)
		component.LogPaths = normalizeLogPaths(component.LogPath, component.LogPaths)
		if len(component.LogPaths) > 0 {
			component.LogPath = component.LogPaths[0]
		} else {
			component.LogPath = ""
		}
		component.LogPattern = strings.TrimSpace(component.LogPattern)
		if component.LogPattern == "" {
			component.LogPattern = app.LogPattern
		}
		component.LogKeywords = cleanList(component.LogKeywords)
		if len(component.LogKeywords) == 0 {
			component.LogKeywords = append([]string(nil), app.LogKeywords...)
		}
		if component.LogSince.Get() <= 0 {
			component.LogSince = app.LogSince
		}
		if component.Timeout.Get() <= 0 {
			component.Timeout = app.Timeout
		}
		component.VersionURL = strings.TrimSpace(component.VersionURL)
		component.VersionCommand = strings.TrimSpace(component.VersionCommand)
		component.Servers = normalizeAppServers(component.Servers)
		component.Kubernetes = normalizeAppKubernetes(component.Kubernetes)
		base := app
		base.Server = component.Server
		base.Host = component.Host
		base.Port = component.Port
		base.HealthURL = component.HealthURL
		base.MetricsURL = component.MetricsURL
		base.LogPath = component.LogPath
		base.LogPaths = component.LogPaths
		base.LogPattern = component.LogPattern
		base.LogKeywords = component.LogKeywords
		base.LogSince = component.LogSince
		base.Timeout = component.Timeout
		component.Probes = normalizeProbes(base, component.Probes)
		out = append(out, component)
	}
	return out
}

func normalizeHealthType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "http":
		return "http"
	case "https":
		return "https"
	case "tcp":
		return "tcp"
	default:
		return "http"
	}
}

func normalizeStatusCodes(codes StatusCodes) StatusCodes {
	out := make(StatusCodes, 0, len(codes))
	seen := map[int]bool{}
	for _, code := range codes {
		if code < 100 || code > 599 || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	sort.Ints(out)
	return out
}

func normalizeAppCommands(app AppConfig, commands []AppCommandConfig) []AppCommandConfig {
	out := make([]AppCommandConfig, 0, len(commands))
	seen := map[string]bool{}
	for _, command := range commands {
		command.Server = strings.TrimSpace(command.Server)
		if command.Server == "" {
			command.Server = app.Server
		}
		command.Name = strings.TrimSpace(command.Name)
		command.Description = strings.TrimSpace(command.Description)
		command.Command = strings.TrimSpace(command.Command)
		if command.Command == "" {
			continue
		}
		if command.Name == "" {
			command.Name = "Command " + strconv.Itoa(len(out)+1)
		}
		key := strings.ToLower(command.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, command)
	}
	return out
}

func normalizeAppServers(servers []string) []string {
	servers = cleanList(servers)
	seen := map[string]bool{}
	out := make([]string, 0, len(servers))
	for _, server := range servers {
		key := strings.ToLower(server)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, server)
	}
	return out
}

func normalizeAppKubernetes(targets []AppKubeTargetConfig) []AppKubeTargetConfig {
	out := make([]AppKubeTargetConfig, 0, len(targets))
	seen := map[string]bool{}
	for _, target := range targets {
		target.Context = strings.TrimSpace(target.Context)
		target.Namespace = strings.TrimSpace(target.Namespace)
		target.Query = strings.TrimSpace(target.Query)
		if target.Context == "" && target.Namespace == "" && target.Query == "" {
			continue
		}
		key := strings.ToLower(target.Context + "\x1f" + target.Namespace + "\x1f" + target.Query)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, target)
	}
	return out
}

func inferAppTargets(servers []string, targets []AppKubeTargetConfig, links []AppLinkConfig) ([]string, []AppKubeTargetConfig) {
	seenServers := map[string]bool{}
	for _, server := range servers {
		seenServers[strings.ToLower(server)] = true
	}
	seenTargets := map[string]bool{}
	seenScopes := map[string]bool{}
	for _, target := range targets {
		seenTargets[strings.ToLower(target.Context+"\x1f"+target.Namespace+"\x1f"+target.Query)] = true
		seenScopes[strings.ToLower(target.Context+"\x1f"+target.Namespace)] = true
	}
	for _, link := range links {
		switch link.Kind {
		case "server", "vm", "ssh", "baremetal":
			server := strings.TrimSpace(link.Server)
			if server == "" {
				server = strings.TrimSpace(link.URL)
			}
			if server == "" || strings.Contains(server, "://") {
				continue
			}
			key := strings.ToLower(server)
			if !seenServers[key] {
				seenServers[key] = true
				servers = append(servers, server)
			}
		case "kube", "kubernetes", "pod", "cluster":
			if link.Context == "" && link.Namespace == "" {
				continue
			}
			target := AppKubeTargetConfig{Context: link.Context, Namespace: link.Namespace}
			key := strings.ToLower(target.Context + "\x1f" + target.Namespace + "\x1f")
			scope := strings.ToLower(target.Context + "\x1f" + target.Namespace)
			if !seenTargets[key] && !seenScopes[scope] {
				seenTargets[key] = true
				seenScopes[scope] = true
				targets = append(targets, target)
			}
		}
	}
	return servers, targets
}

func normalizeAppCredentials(creds []AppCredentialConfig) []AppCredentialConfig {
	out := make([]AppCredentialConfig, 0, len(creds))
	seen := map[string]bool{}
	for _, cred := range creds {
		cred.Name = strings.TrimSpace(cred.Name)
		cred.Kind = strings.ToLower(strings.TrimSpace(cred.Kind))
		cred.Value = strings.TrimSpace(cred.Value)
		cred.Field = strings.TrimSpace(cred.Field)
		if cred.Name == "" {
			cred.Name = cred.Kind
		}
		if cred.Kind == "" {
			cred.Kind = cred.Name
		}
		if cred.Name == "" {
			cred.Name = "credential"
			cred.Kind = "credential"
		}
		key := strings.ToLower(cred.Name)
		if seen[key] {
			for i := 2; ; i++ {
				candidate := key + "-" + strconv.Itoa(i)
				if !seen[candidate] {
					cred.Name = cred.Name + "-" + strconv.Itoa(i)
					key = candidate
					break
				}
			}
		}
		seen[key] = true
		out = append(out, cred)
	}
	return out
}

func normalizeAppDependencies(deps []AppDependencyConfig) []AppDependencyConfig {
	out := make([]AppDependencyConfig, 0, len(deps))
	seen := map[string]bool{}
	for _, dep := range deps {
		dep.Name = strings.TrimSpace(dep.Name)
		dep.Type = strings.ToLower(strings.TrimSpace(dep.Type))
		dep.DSN = strings.TrimSpace(dep.DSN)
		dep.DSNEnv = strings.TrimSpace(dep.DSNEnv)
		dep.DSNCommand = strings.TrimSpace(dep.DSNCommand)
		if dep.Type == "" {
			dep.Type = dep.Name
		}
		if dep.Name == "" {
			dep.Name = dep.Type
		}
		if dep.Name == "" {
			continue
		}
		key := strings.ToLower(dep.Name) + "\x1f" + dep.Type
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, dep)
	}
	return out
}

func normalizeLogPaths(legacy string, paths []string) []string {
	out := make([]string, 0, len(paths)+1)
	seen := map[string]bool{}
	add := func(value string) {
		value = ExpandPath(strings.TrimSpace(value))
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		out = append(out, value)
	}
	add(legacy)
	for _, path := range paths {
		add(path)
	}
	return out
}

func (a AppConfig) LogPatternWithKeywords() string {
	return logPatternWithKeywords(a.LogPattern, a.LogKeywords)
}

func (c AppComponentConfig) LogPatternWithKeywords() string {
	return logPatternWithKeywords(c.LogPattern, c.LogKeywords)
}

func logPatternWithKeywords(pattern string, keywords []string) string {
	patterns := make([]string, 0, len(keywords)+1)
	if pattern != "" {
		patterns = append(patterns, pattern)
	}
	for _, keyword := range keywords {
		keyword = strings.TrimSpace(keyword)
		if keyword != "" {
			patterns = append(patterns, regexp.QuoteMeta(keyword))
		}
	}
	if len(patterns) == 0 {
		return defaultLogPattern
	}
	if len(patterns) == 1 {
		return patterns[0]
	}
	return "(?i)(?:" + strings.Join(patterns, "|") + ")"
}

func (a AppConfig) LogFiles() []string {
	if len(a.LogPaths) > 0 {
		return append([]string(nil), a.LogPaths...)
	}
	return normalizeLogPaths(a.LogPath, nil)
}

func normalizeAppLinks(links []AppLinkConfig) []AppLinkConfig {
	out := make([]AppLinkConfig, 0, len(links))
	seen := map[string]bool{}
	for _, link := range links {
		link.Name = strings.TrimSpace(link.Name)
		link.Kind = strings.ToLower(strings.TrimSpace(link.Kind))
		link.Icon = strings.TrimSpace(link.Icon)
		link.URL = strings.TrimSpace(link.URL)
		link.Server = strings.TrimSpace(link.Server)
		link.Context = strings.TrimSpace(link.Context)
		link.Namespace = strings.TrimSpace(link.Namespace)
		link.Credentials = normalizeAppCredentials(link.Credentials)
		if link.Kind == "" {
			switch {
			case link.Server != "":
				link.Kind = "server"
			case link.Context != "" || link.Namespace != "":
				link.Kind = "kubernetes"
			default:
				link.Kind = "link"
			}
		}
		if link.URL == "" && link.Server == "" && link.Context == "" && link.Namespace == "" {
			continue
		}
		if link.Name == "" {
			switch link.Kind {
			case "server", "vm", "ssh", "baremetal":
				link.Name = link.Server
			case "kube", "kubernetes", "pod", "cluster":
				link.Name = link.Context
			}
		}
		if link.Name == "" {
			link.Name = link.Kind
		}
		if link.Name == "" {
			link.Name = "link"
		}
		key := strings.ToLower(link.Name)
		if seen[key] {
			for i := 2; ; i++ {
				candidate := key + "-" + strconv.Itoa(i)
				if !seen[candidate] {
					link.Name = link.Name + "-" + strconv.Itoa(i)
					key = candidate
					break
				}
			}
		}
		seen[key] = true
		out = append(out, link)
	}
	return out
}

// RenderedLinks expands {name}, {title}, {env}, {host} and {port} in app links.
// Server and Kubernetes links are resolved to a local web path and CLI command.
func (a AppConfig) RenderedLinks() []RenderedAppLink {
	out := make([]RenderedAppLink, 0, len(a.Links))
	for _, link := range a.Links {
		rendered := RenderedAppLink{Name: link.Name, Kind: link.Kind, Icon: renderAppURL(link.Icon, a)}
		for _, cred := range link.Credentials {
			rendered.Credentials = append(rendered.Credentials, RenderedAppCredential{
				Name:   cred.Name,
				Kind:   cred.Kind,
				Secret: cred.Secret,
			})
		}
		switch link.Kind {
		case "server", "vm", "ssh", "baremetal":
			server := link.Server
			if server == "" {
				server = link.URL
			}
			if server == "" {
				continue
			}
			rendered.URL = "/server?name=" + url.QueryEscape(server)
			rendered.Command = "hop server " + shellArg(server)
			if rendered.Name == "" {
				rendered.Name = server
			}
		case "kube", "kubernetes", "pod", "cluster":
			if link.Context == "" && link.Namespace == "" {
				rendered.URL = renderAppURL(link.URL, a)
				if rendered.URL == "" {
					continue
				}
				break
			}
			query := make([]string, 0, 2)
			if link.Context != "" {
				query = append(query, "context:"+link.Context)
			}
			if link.Namespace != "" {
				query = append(query, "namespace:"+link.Namespace)
			}
			rendered.URL = "/kubernetes?q=" + url.QueryEscape(strings.Join(query, " "))
			rendered.Command = "hop pod"
			if link.Context != "" {
				rendered.Command += " --context " + shellArg(link.Context)
			}
			if link.Namespace != "" {
				rendered.Command += " --namespace " + shellArg(link.Namespace)
			}
			if rendered.Name == "" {
				rendered.Name = "kubernetes"
			}
		default:
			rendered.URL = renderAppURL(link.URL, a)
			if rendered.URL == "" {
				continue
			}
		}
		if rendered.Kind == "" {
			rendered.Kind = "link"
		}
		out = append(out, rendered)
	}
	return out
}

func (l RenderedAppLink) DisplayName() string {
	name := l.Name
	if name == "" {
		name = l.Kind
	}
	if name == "" {
		name = "link"
	}
	icon := strings.TrimSpace(l.Icon)
	if icon != "" && !IsIconURL(icon) {
		name = icon + " " + name
	}
	return name
}

func IsIconURL(icon string) bool {
	lower := strings.ToLower(icon)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "//") || strings.HasPrefix(lower, "/") || strings.HasPrefix(lower, "data:image/")
}

func shellArg(value string) string {
	if value == "" {
		return "''"
	}
	if !strings.ContainsAny(value, " \t'\"") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func renderAppURL(raw string, app AppConfig) string {
	replacements := []struct {
		key   string
		value string
	}{
		{"{name}", app.Name},
		{"{title}", app.Title},
		{"{env}", app.Env},
		{"{host}", app.Host},
		{"{port}", strconv.Itoa(app.Port)},
	}
	out := raw
	for _, replacement := range replacements {
		out = strings.ReplaceAll(out, replacement.key, replacement.value)
	}
	return out
}

func normalizeAppProbes(app AppConfig) []AppProbeConfig {
	return normalizeProbes(app, app.Probes)
}

func normalizeProbes(app AppConfig, configured []AppProbeConfig) []AppProbeConfig {
	probes := make([]AppProbeConfig, 0, len(configured))
	seen := map[string]bool{}
	for index, probe := range configured {
		probe.Type = strings.ToLower(strings.TrimSpace(probe.Type))
		if probe.Type == "" {
			probe.Type = inferProbeType(probe)
		}
		switch probe.Type {
		case "http", "https", "tcp", "log", "command":
		default:
			continue
		}
		probe.ID = strings.ToLower(strings.TrimSpace(probe.ID))
		if probe.ID == "" {
			probe.ID = probe.Type
			if probe.ID == "" {
				probe.ID = "probe"
			}
		}
		if seen[probe.ID] {
			probe.ID = probe.ID + "-" + itoa(index+1)
		}
		seen[probe.ID] = true
		probe.Title = strings.TrimSpace(probe.Title)
		if probe.Title == "" {
			probe.Title = strings.ToUpper(probe.Type[:1]) + probe.Type[1:] + " probe"
		}
		probe.Severity = normalizeSeverity(probe.Severity)
		probe.Server = strings.TrimSpace(probe.Server)
		if probe.Server == "" {
			probe.Server = app.Server
		}
		probe.URL = strings.TrimSpace(probe.URL)
		probe.Host = strings.TrimSpace(probe.Host)
		if probe.Host == "" {
			probe.Host = app.Host
		}
		probe.Path = strings.TrimSpace(probe.Path)
		if probe.Path == "" {
			probe.Path = app.LogPath
		}
		probe.Pattern = strings.TrimSpace(probe.Pattern)
		if probe.Pattern == "" {
			probe.Pattern = app.LogPattern
		}
		if probe.Since.Get() <= 0 {
			probe.Since = app.LogSince
		}
		probe.Command = strings.TrimSpace(probe.Command)
		probe.Remedy = strings.TrimSpace(probe.Remedy)
		if probe.Timeout.Get() <= 0 {
			probe.Timeout = Duration(defaultAppProbeTimeout)
			if app.Timeout.Get() > 0 {
				probe.Timeout = app.Timeout
			}
		}
		if (probe.Type == "http" || probe.Type == "https") && probe.URL == "" && probe.Port > 0 {
			probe.URL = probe.Type + "://" + probe.Host + ":" + itoa(probe.Port)
		}
		if probe.Type == "tcp" && probe.Port == 0 {
			probe.Port = app.Port
		}
		if probe.Type == "log" && probe.Path == "" {
			continue
		}
		if probe.Type == "command" && probe.Command == "" {
			continue
		}
		if probe.Type == "http" && probe.URL == "" {
			continue
		}
		if probe.Type == "tcp" && probe.Port <= 0 {
			continue
		}
		probe.Expect.StatusCodes = normalizeStatusCodes(probe.Expect.StatusCodes)
		probe.Expect.StdoutContains = strings.TrimSpace(probe.Expect.StdoutContains)
		probe.Expect.StdoutNotContains = strings.TrimSpace(probe.Expect.StdoutNotContains)
		probe.Expect.StdoutMatches = strings.TrimSpace(probe.Expect.StdoutMatches)
		probe.Expect.StderrContains = strings.TrimSpace(probe.Expect.StderrContains)
		probe.Expect.StderrNotContains = strings.TrimSpace(probe.Expect.StderrNotContains)
		probe.Expect.StderrMatches = strings.TrimSpace(probe.Expect.StderrMatches)
		probes = append(probes, probe)
	}
	return probes
}

func inferProbeType(probe AppProbeConfig) string {
	switch {
	case probe.URL != "":
		return "http"
	case probe.Command != "":
		return "command"
	case probe.Path != "" || probe.Pattern != "":
		return "log"
	case probe.Port > 0:
		return "tcp"
	default:
		return ""
	}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits [20]byte
	i := len(digits)
	for value > 0 {
		i--
		digits[i] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		i--
		digits[i] = '-'
	}
	return string(digits[i:])
}
