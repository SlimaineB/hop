package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/glob"
	"gopkg.in/yaml.v3"
)

const EnvConfig = "HOP_CONFIG"

var envPatterns = []struct {
	env string
	re  *regexp.Regexp
}{
	{"preprod", regexp.MustCompile(`(?i)(^|[\s_./-])(preprod|pre-prod|pprod)([\s_./-]|$)`)},
	{"prod", regexp.MustCompile(`(?i)(^|[\s_./-])(prod|production|prd)([\s_./-]|$)`)},
	{"staging", regexp.MustCompile(`(?i)(^|[\s_./-])(staging|stage|stg)([\s_./-]|$)`)},
	{"uat", regexp.MustCompile(`(?i)(^|[\s_./-])(uat|recette)([\s_./-]|$)`)},
	{"dev", regexp.MustCompile(`(?i)(^|[\s_./-])(dev|development|develop)([\s_./-]|$)`)},
	{"test", regexp.MustCompile(`(?i)(^|[\s_./-])(test|qa)([\s_./-]|$)`)},
	{"sandbox", regexp.MustCompile(`(?i)(^|[\s_./-])(sandbox|sbx|lab)([\s_./-]|$)`)},
	{"local", regexp.MustCompile(`(?i)(^|[\s_./-])(local|kind|k3d|k3s|minikube|docker-desktop)([\s_./-]|$)`)},
}

func Default() *Config {
	return &Config{
		Kube: Kube{
			Environments:      []string{"dev", "uat", "prod"},
			Concurrency:       12,
			RequestTimeout:    Duration(10 * time.Second),
			CacheTTL:          Duration(20 * time.Second),
			MaxPods:           10000,
			MaxPodsPerContext: 1000,
		},
		UI: UI{
			Bind:  "127.0.0.1",
			Port:  0,
			Theme: "dark",
		},
		Search: Search{
			MinScore:  0.5,
			Limit:     50,
			LiveLimit: 200,
		},
		Git: Git{
			Roots:    []string{"~/dev", "~/src", "~/code", "~/projects"},
			MaxDepth: 3,
			CacheTTL: Duration(30 * time.Second),
		},
	}
}

func DefaultDir() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "hop")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "hop")
	}
	return filepath.Join(home, ".config", "hop")
}

func DefaultPath() string {
	return filepath.Join(DefaultDir(), "config.yaml")
}

func Load(explicitPath string) (*Config, string, error) {
	configPath := explicitPath
	explicit := configPath != ""
	if configPath == "" {
		configPath = os.Getenv(EnvConfig)
		explicit = configPath != ""
	}
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)

	cfg := Default()
	doc, exists, err := loadConfigDocument(configPath)
	if err != nil {
		return nil, configPath, err
	}
	if !exists {
		if explicit {
			return nil, configPath, fmt.Errorf("read config %s: %w", configPath, os.ErrNotExist)
		}
		return cfg, configPath, nil
	}
	if err := doc.Decode(cfg); err != nil {
		return nil, configPath, fmt.Errorf("parse config %s: %w", configPath, err)
	}
	cfg.Normalize()
	return cfg, configPath, nil
}

func normalizeConnections(connections []ConnectionConfig) []ConnectionConfig {
	out := make([]ConnectionConfig, 0, len(connections))
	seen := map[string]bool{}
	for _, connection := range connections {
		connection.Name = strings.TrimSpace(connection.Name)
		if connection.Name == "" {
			continue
		}
		key := strings.ToLower(connection.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		connection.Type = strings.ToLower(strings.TrimSpace(connection.Type))
		if connection.Type == "" {
			connection.Type = "ssh"
		}
		connection.SSH = strings.TrimSpace(connection.SSH)
		connection.Host = strings.TrimSpace(connection.Host)
		connection.User = strings.TrimSpace(connection.User)
		connection.ProxyJump = strings.TrimSpace(connection.ProxyJump)
		connection.SSHConfig = strings.TrimSpace(connection.SSHConfig)
		if connection.SSHConfig != "" {
			connection.SSHConfig = ExpandPath(connection.SSHConfig)
		}
		connection.IdentityFile = strings.TrimSpace(connection.IdentityFile)
		if connection.IdentityFile != "" {
			connection.IdentityFile = ExpandPath(connection.IdentityFile)
		}
		connection.Env = strings.TrimSpace(connection.Env)
		connection.Password = strings.TrimSpace(connection.Password)
		connection.PasswordEnv = strings.TrimSpace(connection.PasswordEnv)
		connection.PasswordCommand = strings.TrimSpace(connection.PasswordCommand)
		connection.PasswordField = strings.TrimSpace(connection.PasswordField)
		connection.Token = strings.TrimSpace(connection.Token)
		connection.TokenEnv = strings.TrimSpace(connection.TokenEnv)
		connection.TokenCommand = strings.TrimSpace(connection.TokenCommand)
		connection.TokenField = strings.TrimSpace(connection.TokenField)
		out = append(out, connection)
	}
	return out
}

func applyConnectionToServer(server *ServerConfig, connection ConnectionConfig) {
	if server.SSH == "" {
		server.SSH = connection.SSH
	}
	if server.Host == "" {
		server.Host = connection.Host
	}
	if server.User == "" {
		server.User = connection.User
	}
	if server.Port == 0 {
		server.Port = connection.Port
	}
	if server.ProxyJump == "" {
		server.ProxyJump = connection.ProxyJump
	}
	if server.SSHConfig == "" {
		server.SSHConfig = connection.SSHConfig
	}
	if server.IdentityFile == "" {
		server.IdentityFile = connection.IdentityFile
	}
	if server.Env == "" {
		server.Env = connection.Env
	}
}

func (c *Config) Normalize() {
	if c.Kube.Concurrency < 0 {
		c.Kube.Concurrency = 0
	}
	if c.Kube.Concurrency > 256 {
		c.Kube.Concurrency = 256
	}
	c.Kube.Environments = normalizeEnvironments(c.Kube.Environments)
	c.Kube.ContextEnv = normalizeContextEnv(c.Kube.ContextEnv)
	if c.Kube.RequestTimeout.Get() <= 0 {
		c.Kube.RequestTimeout = Duration(10 * time.Second)
	}
	if c.Kube.CacheTTL.Get() < 0 {
		c.Kube.CacheTTL = 0
	}
	if c.Kube.MaxPods < 0 {
		c.Kube.MaxPods = 0
	}
	if c.Kube.MaxPodsPerContext < 0 {
		c.Kube.MaxPodsPerContext = 0
	}
	if c.UI.Bind == "" {
		c.UI.Bind = "127.0.0.1"
	}
	if c.UI.Port < 0 || c.UI.Port > 65535 {
		c.UI.Port = 0
	}
	if c.UI.Theme == "" {
		c.UI.Theme = "dark"
	}
	if c.Search.MinScore <= 0 {
		c.Search.MinScore = 0.5
	}
	if c.Search.MinScore > 1 {
		c.Search.MinScore = 1
	}
	if c.Search.Limit <= 0 {
		c.Search.Limit = 50
	}
	if c.Search.LiveLimit <= 0 {
		c.Search.LiveLimit = 200
	}
	for i := range c.Kube.Kubeconfigs {
		c.Kube.Kubeconfigs[i] = ExpandPath(c.Kube.Kubeconfigs[i])
	}
	for i := range c.Workspaces {
		if c.Workspaces[i].Context == "" {
			c.Workspaces[i].Context = c.Workspaces[i].Name
		}
	}
	if c.SSHConfig != "" {
		c.SSHConfig = ExpandPath(c.SSHConfig)
	}
	c.IdentityFile = strings.TrimSpace(c.IdentityFile)
	if c.IdentityFile != "" {
		c.IdentityFile = ExpandPath(c.IdentityFile)
	}
	normalizeImports(&c.Imports)
	for i := range c.Shortcuts {
		shortcut := &c.Shortcuts[i]
		shortcut.Name = strings.TrimSpace(shortcut.Name)
		shortcut.URL = strings.TrimSpace(shortcut.URL)
		shortcut.Description = strings.TrimSpace(shortcut.Description)
		shortcut.Keywords = cleanList(shortcut.Keywords)
	}
	c.Aliases = normalizeAliases(c.Aliases)
	c.Issues.DefaultProvider = strings.ToLower(strings.TrimSpace(c.Issues.DefaultProvider))
	if c.Providers != nil {
		normalizedProviders := make(map[string]ProviderConfig, len(c.Providers))
		for id, provider := range c.Providers {
			id = strings.ToLower(strings.TrimSpace(id))
			if id == "" {
				continue
			}
			provider.Type = strings.ToLower(strings.TrimSpace(provider.Type))
			if provider.Type == "" {
				provider.Type = id
			}
			provider.BaseURL = strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
			provider.Username = strings.TrimSpace(provider.Username)
			provider.UsernameEnv = strings.TrimSpace(provider.UsernameEnv)
			provider.UsernameCommand = strings.TrimSpace(provider.UsernameCommand)
			provider.Token = strings.TrimSpace(provider.Token)
			provider.TokenEnv = strings.TrimSpace(provider.TokenEnv)
			provider.TokenCommand = strings.TrimSpace(provider.TokenCommand)
			provider.AuthScheme = strings.ToLower(strings.TrimSpace(provider.AuthScheme))
			provider.Keywords = cleanList(provider.Keywords)
			provider.Projects = cleanList(provider.Projects)
			provider.Groups = cleanList(provider.Groups)
			if provider.Defaults != nil {
				defaults := make(map[string]string, len(provider.Defaults))
				for key, value := range provider.Defaults {
					key = strings.ToLower(strings.TrimSpace(key))
					if key == "" {
						continue
					}
					defaults[key] = strings.TrimSpace(value)
				}
				provider.Defaults = defaults
			}
			if provider.Timeout.Get() <= 0 {
				provider.Timeout = Duration(15 * time.Second)
			}
			normalizedProviders[id] = provider
		}
		c.Providers = normalizedProviders
	}
	c.Connections = normalizeConnections(c.Connections)
	connections := make(map[string]ConnectionConfig, len(c.Connections))
	for _, connection := range c.Connections {
		connections[strings.ToLower(connection.Name)] = connection
	}
	for i := range c.Servers {
		server := &c.Servers[i]
		server.Name = strings.TrimSpace(server.Name)
		server.Connection = strings.TrimSpace(server.Connection)
		if server.Connection != "" {
			if connection, ok := connections[strings.ToLower(server.Connection)]; ok {
				applyConnectionToServer(server, connection)
			}
		}
		server.SSH = strings.TrimSpace(server.SSH)
		server.Host = strings.TrimSpace(server.Host)
		server.User = strings.TrimSpace(server.User)
		server.ProxyJump = strings.TrimSpace(server.ProxyJump)
		server.SSHConfig = strings.TrimSpace(server.SSHConfig)
		server.IdentityFile = strings.TrimSpace(server.IdentityFile)
		if server.SSHConfig != "" {
			server.SSHConfig = ExpandPath(server.SSHConfig)
		}
		if server.IdentityFile != "" {
			server.IdentityFile = ExpandPath(server.IdentityFile)
		}
		server.Env = strings.TrimSpace(server.Env)
		server.MetricsURL = strings.TrimSpace(server.MetricsURL)
		server.HealthURL = strings.TrimSpace(server.HealthURL)
		server.CheckPorts = cleanPorts(server.CheckPorts)
		server.Tags = cleanList(server.Tags)
	}
	for i := range c.Git.Roots {
		c.Git.Roots[i] = ExpandPath(c.Git.Roots[i])
	}
	for i := range c.Git.Repos {
		c.Git.Repos[i] = ExpandPath(c.Git.Repos[i])
	}
	c.Git.CloneRoot = strings.TrimSpace(c.Git.CloneRoot)
	if c.Git.CloneRoot != "" {
		c.Git.CloneRoot = ExpandPath(c.Git.CloneRoot)
	}
	c.Git.Roots = cleanList(c.Git.Roots)
	c.Git.Repos = cleanList(c.Git.Repos)
	c.Git.Exclude = cleanList(c.Git.Exclude)
	if c.Containers.Timeout.Get() <= 0 {
		c.Containers.Timeout = Duration(10 * time.Second)
	}
	if c.Containers.CacheTTL.Get() <= 0 {
		c.Containers.CacheTTL = Duration(15 * time.Second)
	}
	engines := make([]ContainerEngineConfig, 0, len(c.Containers.Engines))
	seenEngines := map[string]bool{}
	for _, engine := range c.Containers.Engines {
		engine.Name = strings.TrimSpace(engine.Name)
		engine.Type = strings.ToLower(strings.TrimSpace(engine.Type))
		engine.Command = strings.TrimSpace(engine.Command)
		args := make([]string, 0, len(engine.Args))
		for _, arg := range engine.Args {
			if arg = strings.TrimSpace(arg); arg != "" {
				args = append(args, arg)
			}
		}
		engine.Args = args
		if engine.Type == "" {
			engine.Type = containerEngineType(engine.Name + " " + engine.Command)
		}
		if engine.Name == "" {
			engine.Name = engine.Type
		}
		if engine.Command == "" {
			engine.Command = engine.Type
		}
		engine.Name = strings.ToLower(engine.Name)
		if engine.Name == "" || engine.Type == "" || seenEngines[engine.Name] {
			continue
		}
		seenEngines[engine.Name] = true
		engines = append(engines, engine)
	}
	c.Containers.Engines = engines
	if c.Git.MaxDepth <= 0 {
		c.Git.MaxDepth = 3
	}
	if c.Git.MaxDepth > 12 {
		c.Git.MaxDepth = 12
	}
	if c.Git.CacheTTL.Get() <= 0 {
		c.Git.CacheTTL = Duration(30 * time.Second)
	}
	if c.Git.Providers != nil {
		providers := make(map[string]string, len(c.Git.Providers))
		for host, provider := range c.Git.Providers {
			host = strings.ToLower(strings.TrimSpace(host))
			provider = strings.ToLower(strings.TrimSpace(provider))
			if host == "" || provider == "" {
				continue
			}
			providers[host] = provider
		}
		c.Git.Providers = providers
	}
	if c.Packages.CacheTTL.Get() <= 0 {
		c.Packages.CacheTTL = Duration(5 * time.Minute)
	}
	if c.Packages.Timeout.Get() <= 0 {
		c.Packages.Timeout = Duration(8 * time.Second)
	}
	if c.Packages.TagLimit <= 0 {
		c.Packages.TagLimit = 50
	}
	normalizeFiles(&c.Files)
	normalizeS3(&c.S3)
	normalizeCloud(&c.Cloud)
	normalizeLogin(&c.Login)
	c.Sources.Disabled = normalizeDisabled(c.Sources.Disabled)
	c.Apps = normalizeApps(c.Apps)
	normalizeDiagnostics(&c.Diagnostics)
	c.Packages.Images = cleanList(c.Packages.Images)
	if len(c.Packages.Registries) > 0 {
		seen := map[string]bool{}
		for _, registry := range c.ContainerRegistries {
			seen[registryKey(registry)] = true
		}
		for _, registry := range c.Packages.Registries {
			key := registryKey(registry)
			if seen[key] {
				continue
			}
			seen[key] = true
			c.ContainerRegistries = append(c.ContainerRegistries, registry)
		}
		c.Packages.Registries = nil
	}
	for i := range c.ContainerRegistries {
		registry := &c.ContainerRegistries[i]
		registry.Name = strings.TrimSpace(registry.Name)
		registry.Host = strings.ToLower(strings.TrimSpace(registry.Host))
		registry.Host = strings.TrimPrefix(registry.Host, "https://")
		registry.Host = strings.TrimPrefix(registry.Host, "http://")
		registry.Host = strings.TrimSuffix(registry.Host, "/")
		registry.Type = strings.ToLower(strings.TrimSpace(registry.Type))
		registry.Username = strings.TrimSpace(registry.Username)
		registry.UsernameEnv = strings.TrimSpace(registry.UsernameEnv)
		registry.UsernameCommand = strings.TrimSpace(registry.UsernameCommand)
		registry.Token = strings.TrimSpace(registry.Token)
		registry.TokenEnv = strings.TrimSpace(registry.TokenEnv)
		registry.TokenCommand = strings.TrimSpace(registry.TokenCommand)
		registry.Images = cleanList(registry.Images)
		if registry.Type == "" {
			lower := registry.Host
			switch {
			case strings.Contains(lower, "ghcr"):
				registry.Type = "ghcr"
			case strings.Contains(lower, "gitlab"):
				registry.Type = "gitlab"
			case strings.Contains(lower, "docker"):
				registry.Type = "docker"
			default:
				registry.Type = "registry"
			}
		}
	}
	plugins := make([]PluginConfig, 0, len(c.Plugins))
	for _, plugin := range c.Plugins {
		plugin.ID = strings.TrimSpace(plugin.ID)
		plugin.Title = strings.TrimSpace(plugin.Title)
		plugin.Kind = strings.ToLower(strings.TrimSpace(plugin.Kind))
		plugin.Command = strings.TrimSpace(plugin.Command)
		plugin.Selectors = cleanList(plugin.Selectors)
		if plugin.ID == "" || plugin.Command == "" {
			continue
		}
		if plugin.Kind == "" {
			plugin.Kind = "generic"
		}
		if plugin.Title == "" {
			plugin.Title = plugin.ID
		}
		if plugin.Timeout.Get() <= 0 {
			plugin.Timeout = Duration(5 * time.Second)
		}
		plugins = append(plugins, plugin)
	}
	c.Plugins = plugins
}

func registryKey(registry RegistryConfig) string {
	name := strings.ToLower(strings.TrimSpace(registry.Name))
	host := strings.ToLower(strings.TrimSpace(registry.Host))
	if name != "" {
		return name + "|" + host
	}
	return host
}

func containerEngineType(value string) string {
	lower := strings.ToLower(value)
	switch {
	case strings.Contains(lower, "podman"):
		return "podman"
	case strings.Contains(lower, "docker"):
		return "docker"
	default:
		return ""
	}
}

func ExpandPath(p string) string {
	if p == "" {
		return p
	}
	p = os.ExpandEnv(p)
	if p == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
	}
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func (c *Config) MatchingWorkspace(context string) *Workspace {
	var best *Workspace
	for i := range c.Workspaces {
		ws := &c.Workspaces[i]
		if ws.Context == "" {
			continue
		}
		if matchGlob(ws.Context, context) {
			if best == nil || len(ws.Context) > len(best.Context) {
				best = ws
			}
		}
	}
	return best
}

type Resolved struct {
	Context   string
	Cluster   string
	Env       string
	OrgID     string
	Display   string
	Workspace *Workspace
	Links     Links
}

func (c *Config) Resolve(context, cluster string) Resolved {
	ws := c.MatchingWorkspace(context)
	links := c.Links
	env := ""
	orgID := ""
	display := ""
	if ws != nil {
		links = MergeLinks(c.Links, ws.Links)
		env = ws.Env
		display = ws.Display
		orgID = ws.OrgID
	}
	if override := strings.TrimSpace(c.Kube.ContextEnv[context]); override != "" {
		env = override
	}
	if env == "" {
		env = InferEnv(context)
	}
	if display == "" {
		display = context
	}
	return Resolved{
		Context:   context,
		Cluster:   cluster,
		Env:       env,
		OrgID:     orgID,
		Display:   display,
		Workspace: ws,
		Links:     links,
	}
}

func (c *Config) LinksFor(context, cluster string) Links {
	return c.Resolve(context, cluster).Links
}

func MergeLinks(base, overlay Links) Links {
	return Links{
		Grafana: Grafana{
			URL:           firstNonEmpty(overlay.Grafana.URL, base.Grafana.URL),
			DashboardURL:  firstNonEmpty(overlay.Grafana.DashboardURL, base.Grafana.DashboardURL),
			PodURL:        firstNonEmpty(overlay.Grafana.PodURL, base.Grafana.PodURL),
			LogsURL:       firstNonEmpty(overlay.Grafana.LogsURL, base.Grafana.LogsURL),
			AppLogsURL:    firstNonEmpty(overlay.Grafana.AppLogsURL, base.Grafana.AppLogsURL),
			AppMetricsURL: firstNonEmpty(overlay.Grafana.AppMetricsURL, base.Grafana.AppMetricsURL),
		},
		Loki: Loki{
			URL:           firstNonEmpty(overlay.Loki.URL, base.Loki.URL),
			ExploreURL:    firstNonEmpty(overlay.Loki.ExploreURL, base.Loki.ExploreURL),
			Query:         firstNonEmpty(overlay.Loki.Query, base.Loki.Query),
			AppExploreURL: firstNonEmpty(overlay.Loki.AppExploreURL, base.Loki.AppExploreURL),
			AppQuery:      firstNonEmpty(overlay.Loki.AppQuery, base.Loki.AppQuery),
		},
		Mimir: Mimir{
			URL:           firstNonEmpty(overlay.Mimir.URL, base.Mimir.URL),
			ExploreURL:    firstNonEmpty(overlay.Mimir.ExploreURL, base.Mimir.ExploreURL),
			Query:         firstNonEmpty(overlay.Mimir.Query, base.Mimir.Query),
			AppExploreURL: firstNonEmpty(overlay.Mimir.AppExploreURL, base.Mimir.AppExploreURL),
			AppQuery:      firstNonEmpty(overlay.Mimir.AppQuery, base.Mimir.AppQuery),
		},
	}
}

func InferEnv(context string) string {
	for _, candidate := range envPatterns {
		if candidate.re.MatchString(context) {
			return candidate.env
		}
	}
	return ""
}

func (c *Config) Fingerprint() string {
	data, _ := yaml.Marshal(c)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:12]
}

func matchGlob(pattern, value string) bool {
	if glob.Match(pattern, value) {
		return true
	}
	// Also allow matching the pattern against each segment of a context.
	for _, segment := range strings.FieldsFunc(value, func(r rune) bool {
		return r == '/' || r == ':' || r == '@' || r == '.'
	}) {
		if segment == pattern {
			return true
		}
	}
	return false
}

func cleanPorts(values []int) []int {
	out := make([]int, 0, len(values))
	seen := map[int]bool{}
	for _, port := range values {
		if port < 1 || port > 65535 || seen[port] {
			continue
		}
		seen[port] = true
		out = append(out, port)
	}
	return out
}

func cleanList(values []string) []string {
	out := make([]string, 0, len(values))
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

func UpsertConnection(configPath string, connection ConnectionConfig) (string, error) {
	connection.Name = strings.TrimSpace(connection.Name)
	if connection.Name == "" {
		return "", fmt.Errorf("connection name is required")
	}
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)
	doc, isNew, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	root, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	connectionsNode := mappingValue(root, "connections")
	if connectionsNode == nil {
		connectionsNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "connections"},
			connectionsNode,
		)
	}
	if connectionsNode.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("config connections must be a list")
	}
	var entry yaml.Node
	if err := entry.Encode(connection); err != nil {
		return configPath, fmt.Errorf("encode connection: %w", err)
	}
	replaced := false
	for i, item := range connectionsNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if name := mappingValue(item, "name"); name != nil && name.Value == connection.Name {
			connectionsNode.Content[i] = &entry
			replaced = true
			break
		}
	}
	if !replaced {
		connectionsNode.Content = append(connectionsNode.Content, &entry)
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

func UpsertServer(configPath string, server ServerConfig) (string, error) {
	server.Name = strings.TrimSpace(server.Name)
	if server.Name == "" {
		return "", fmt.Errorf("server name is required")
	}
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)
	doc, isNew, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	root, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	serversNode := mappingValue(root, "servers")
	if serversNode == nil {
		serversNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "servers"},
			serversNode,
		)
	}
	if serversNode.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("config servers must be a list")
	}

	var entry yaml.Node
	if err := entry.Encode(server); err != nil {
		return configPath, fmt.Errorf("encode server: %w", err)
	}
	replaced := false
	for i, item := range serversNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if name := mappingValue(item, "name"); name != nil && name.Value == server.Name {
			serversNode.Content[i] = &entry
			replaced = true
			break
		}
	}
	if !replaced {
		serversNode.Content = append(serversNode.Content, &entry)
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

func UpsertApp(configPath string, app AppConfig) (string, error) {
	app.Name = strings.TrimSpace(app.Name)
	if app.Name == "" {
		return "", fmt.Errorf("app name is required")
	}
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)
	doc, isNew, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	root, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	appsNode := mappingValue(root, "apps")
	if appsNode == nil {
		appsNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "apps"},
			appsNode,
		)
	}
	if appsNode.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("config apps must be a list")
	}

	var entry yaml.Node
	if err := entry.Encode(app); err != nil {
		return configPath, fmt.Errorf("encode app: %w", err)
	}
	replaced := false
	for i, item := range appsNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if name := mappingValue(item, "name"); name != nil && name.Value == app.Name {
			appsNode.Content[i] = &entry
			replaced = true
			break
		}
	}
	if !replaced {
		appsNode.Content = append(appsNode.Content, &entry)
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

func RemoveApp(configPath, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("app name is required")
	}
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)
	doc, _, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	root, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	appsNode := mappingValue(root, "apps")
	if appsNode == nil || appsNode.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("app not found: %s", name)
	}
	for i, item := range appsNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if value := mappingValue(item, "name"); value != nil && value.Value == name {
			appsNode.Content = append(appsNode.Content[:i], appsNode.Content[i+1:]...)
			if err := writeConfigNode(configPath, doc, false); err != nil {
				return configPath, err
			}
			return configPath, nil
		}
	}
	return configPath, fmt.Errorf("app not found: %s", name)
}

func RemoveConnection(configPath, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("connection name is required")
	}
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)
	doc, _, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	root, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	connectionsNode := mappingValue(root, "connections")
	if connectionsNode == nil || connectionsNode.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("connection not found: %s", name)
	}
	for i, item := range connectionsNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if value := mappingValue(item, "name"); value != nil && value.Value == name {
			connectionsNode.Content = append(connectionsNode.Content[:i], connectionsNode.Content[i+1:]...)
			if err := writeConfigNode(configPath, doc, false); err != nil {
				return configPath, err
			}
			return configPath, nil
		}
	}
	return configPath, fmt.Errorf("connection not found: %s", name)
}

func RemoveServer(configPath, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("server name is required")
	}
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)
	doc, _, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	root, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	serversNode := mappingValue(root, "servers")
	if serversNode == nil || serversNode.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("server not found: %s", name)
	}
	for i, item := range serversNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if value := mappingValue(item, "name"); value != nil && value.Value == name {
			serversNode.Content = append(serversNode.Content[:i], serversNode.Content[i+1:]...)
			if err := writeConfigNode(configPath, doc, false); err != nil {
				return configPath, err
			}
			return configPath, nil
		}
	}
	return configPath, fmt.Errorf("server not found: %s", name)
}

func UpsertShortcut(configPath string, shortcut ShortcutConfig) (string, error) {
	shortcut.Name = strings.TrimSpace(shortcut.Name)
	if shortcut.Name == "" {
		return "", fmt.Errorf("shortcut name is required")
	}
	if shortcut.URL == "" {
		return "", fmt.Errorf("shortcut URL is required")
	}
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)
	doc, isNew, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	root, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	shortcutsNode := mappingValue(root, "shortcuts")
	if shortcutsNode == nil {
		shortcutsNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "shortcuts"},
			shortcutsNode,
		)
	}
	if shortcutsNode.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("config shortcuts must be a list")
	}
	var entry yaml.Node
	if err := entry.Encode(shortcut); err != nil {
		return configPath, fmt.Errorf("encode shortcut: %w", err)
	}
	replaced := false
	for i, item := range shortcutsNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if name := mappingValue(item, "name"); name != nil && name.Value == shortcut.Name {
			shortcutsNode.Content[i] = &entry
			replaced = true
			break
		}
	}
	if !replaced {
		shortcutsNode.Content = append(shortcutsNode.Content, &entry)
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

func RemoveShortcut(configPath, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("shortcut name is required")
	}
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)
	doc, _, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	root, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	shortcutsNode := mappingValue(root, "shortcuts")
	if shortcutsNode == nil || shortcutsNode.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("shortcut not found: %s", name)
	}
	for i, item := range shortcutsNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if value := mappingValue(item, "name"); value != nil && value.Value == name {
			shortcutsNode.Content = append(shortcutsNode.Content[:i], shortcutsNode.Content[i+1:]...)
			if err := writeConfigNode(configPath, doc, false); err != nil {
				return configPath, err
			}
			return configPath, nil
		}
	}
	return configPath, fmt.Errorf("shortcut not found: %s", name)
}

func loadConfigNode(configPath string) (*yaml.Node, bool, error) {
	doc, exists, err := loadConfigDocument(configPath)
	if err != nil {
		return nil, false, err
	}
	if !exists {
		return doc, true, nil
	}
	root, err := configMapping(doc)
	if err != nil {
		return nil, false, err
	}
	return doc, len(root.Content) == 0, nil
}

func configMapping(doc *yaml.Node) (*yaml.Node, error) {
	if doc.Kind == yaml.DocumentNode {
		if len(doc.Content) == 0 {
			doc.Content = []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}
		}
		doc = doc.Content[0]
	}
	if doc.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("config root must be a mapping")
	}
	return doc, nil
}

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func setMappingScalar(mapping *yaml.Node, key, value string) {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			node := mapping.Content[i+1]
			node.Kind = yaml.ScalarNode
			node.Tag = "!!str"
			node.Value = value
			node.Content = nil
			return
		}
	}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value},
	)
}

func writeConfigNode(configPath string, doc *yaml.Node, includeHeader bool) error {
	if isConfigDirPath(configPath) {
		return writeConfigDir(configPath, doc, includeHeader)
	}
	var buf bytes.Buffer
	if includeHeader {
		buf.WriteString("# hop configuration\n")
		buf.WriteString("# VM/server inventory can be added with: hop config server add NAME [user@host] [tags...]\n\n")
	}
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)
	if err := encoder.Encode(doc); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(configPath, buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("write config %s: %w", configPath, err)
	}
	return nil
}

func normalizeContextEnv(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	out := make(map[string]string, len(values))
	for name, env := range values {
		name = strings.TrimSpace(name)
		env = strings.TrimSpace(env)
		if name == "" || env == "" {
			continue
		}
		out[name] = env
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeEnvironments(values []string) []string {
	if len(values) == 0 {
		return []string{"dev", "uat", "prod"}
	}
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, value)
	}
	if len(out) == 0 {
		return []string{"dev", "uat", "prod"}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

const initTemplate = `# hop configuration
# Search pods across every kubeconfig context, then jump to Grafana / k9s.
#
# Placeholders available in every URL/query template:
#   {context} {cluster} {env} {namespace} {pod} {container} {owner} {from} {to}
#   {from_unix} {to_unix} (secondes) · {from_ms} {to_ms} (millisecondes, Grafana)
#   {grafana} {loki} {mimir}
#   URL-encoded variants: {context_q} {cluster_q} {env_q} {namespace_q} {pod_q} {container_q} {owner_q}
#
# {from}/{to} are RFC3339 timestamps. Default: last hour.
# Tokens like 12h 14h, -2h, from:... to:... restrict this range.

kube:
  # Empty = use $KUBECONFIG or ~/.kube/config. List every file you want to merge.
  kubeconfigs: []
  include_contexts: []      # glob patterns, empty = all contexts
  exclude_contexts: []      # e.g. ["*-readonly", "old-*"]
  environments: [dev, uat, prod] # values accepted by --env / env: filters
  concurrency: 12           # max contexts scanned at once (0 = all, risky)
  request_timeout: 10s
  cache_ttl: 20s            # repeat searches are instant within this window
  all_namespaces: true
  namespaces: []            # restrict listing, e.g. ["apps", "observability"]
  exclude_namespaces: []    # e.g. ["kube-system"]
  resolve_owners: false     # extra calls to resolve ReplicaSet -> Deployment
  max_pods: 10000           # global pod cap; 0 = unlimited
  max_pods_per_context: 1000 # per-cluster listing cap; 0 = unlimited

ui:
  bind: 127.0.0.1
  port: 0                   # 0 = random free port
  open_browser: true
  theme: dark

# SSH aliases from this file are discovered automatically. Add servers entries
# to attach tags, metrics URLs and explicit SSH settings. 'hop vm myapp uat'
# searches VMs only and skips Kubernetes when the vm selector is present.
ssh_config: ""              # default: ~/.ssh/config
identity_file: ""           # global SSH key; default: ssh-agent / ~/.ssh defaults
# Import filters written by Config -> Import config. Empty include = all.
# imports:
#   ssh:
#     include: [prod-*, bastion] # glob patterns, case-insensitive
#   aws:
#     include_profiles: [prod, sandbox]
servers: []
#  - name: sup-uat-01
#    ssh: sup-uat-01
#    # Per-VM overrides; omit to inherit ssh_config and identity_file above.
#    ssh_config: "~/.ssh/config-sup"
#    identity_file: "~/.ssh/id_ed25519_sup"
#    tags: [myapp, uat, vm]
#    metrics_url: "http://sup-uat-01:9100/metrics"
#    disable_metrics: true    # skip the default :9100/metrics check
#    health_url: "http://sup-uat-01:8080/healthz"

# Live cloud VMs are fetched with the AWS SDK and merged into hop vm/servers.
# cloud:
#   timeout: 15s
#   providers:
#     - name: prod-ec2
#       type: ec2
#       profile: prod
#       region: eu-west-3
#       user: ubuntu
#       address: private_ip    # private_ip, public_ip, private_dns, public_dns
#       include_tags: ["env=prod"]  # key or key=value, glob values
#       exclude_names: ["*-old"]
#       tags: [aws, ec2]

# Application diagnostics. hop derives probes from port/health_url/log_path and
# runs every app and probe in parallel. Add explicit probes for custom checks.
apps: []
#  - name: checkout-api
#    title: Checkout API
#    icon: "🛒"                # emoji or image URL
#    env: prod
#    host: 127.0.0.1
#    port: 8080
#    health_url: "http://127.0.0.1:8080/healthz"
#    health_type: http          # http (default) or tcp; tcp checks host/port only
#    health_status: [200, 204]  # accepted HTTP codes, defaults to 200-399
#    log_path: /var/log/checkout/app.log    # file or glob such as /tmp/checkout-*.log
#    log_paths:                                      # extra files/globs, opened with 1-9 / web links
#      - /var/log/checkout/worker.log
#    log_pattern: '(?i)\b(error|exception|fatal|panic)\b'
#    log_keywords: [timeout, "connection refused", OOM]  # literal words added to the log pattern
#    log_since: 15m
#    components:                # optional runtime parts with their own port/logs/targets
#      - name: worker
#        title: Checkout worker
#        host: 127.0.0.1
#        port: 9090
#        log_path: /var/log/checkout/worker-*.log
#        servers: [prod-worker-01]
#        kubernetes:
#          - context: prod-eu
#            namespace: payments
#            query: checkout-worker
#    version_url: "http://127.0.0.1:8080/version"  # JSON {version} or plain text
#    version_command: "checkout-api --version"
#    servers: [prod-api-01, prod-api-02]  # VMs shown in the app portal
#    kubernetes:                # pods shown in the app portal
#      - context: prod-eu
#        namespace: payments
#        query: checkout-api    # optional, defaults to the app name
#    dependencies:              # connection info via literal, env or command
#      - name: orders-db
#        type: postgres
#        dsn_env: ORDERS_DATABASE_URL
#      - name: cache
#        type: redis
#        dsn_command: "aws secretsmanager get-secret-value --secret-id cache --query SecretString --output text"
#    commands:                 # buttons in the web app portal
#      - name: Restart worker
#        description: Restart the background worker
#        command: "systemctl restart checkout-worker"
#        confirm: true          # ask before running
#        timeout: 30s
#    links:                    # shown by 'hop app' and the app portal
#      - name: ui
#        icon: "🛒"               # emoji or image URL
#        url: "http://{host}:{port}"
#        credentials:          # resolved on click, never written to the page
#          - name: admin
#            value: env:CHECKOUT_ADMIN_PASSWORD
#            secret: true
#          - name: api token
#            value: "$(vault kv get -field=token secret/checkout)"
#            secret: true
#      - name: swagger
#        kind: swagger
#        icon: "https://cdn.example.com/swagger.svg"
#        url: "http://{host}:{port}/swagger"
#      - name: repo
#        kind: repo
#        icon: "https://cdn.example.com/gitlab.svg"
#        url: "https://gitlab.example.com/acme/checkout-api"
#    probes:
#      - id: queue
#        type: command
#        title: Worker queue
#        command: "systemctl is-active checkout-worker"
#        severity: critical
#        expect:
#          exit_code: 0
#        remedy: "Restart checkout-worker and check its logs."

# Browser shortcuts for 'hop link'. Keywords are matched against the command
# arguments, so 'hop link jira' or 'hop link ticket' opens the same URL.
shortcuts:
  - name: grafana
    keywords: [grafana, metrics, dashboards]
    url: "https://grafana.example.com"
  - name: swagger
    keywords: [swagger, api, openapi]
    url: "https://api.example.com/swagger"
  - name: jira
    keywords: [jira, ticket, bug]
    url: "https://jira.example.com"

# Aliases are quick actions surfaced by 'hop alias', the general TUI menu and
# the web palette. Set exactly one of url or command per alias. Commands run
# locally unless server points at a configured VM/connection.
aliases:
  - name: grafana
    icon: "📊"
    keywords: [grafana, metrics]
    url: "https://grafana.example.com"
  - name: restart-api
    icon: "🛠"
    keywords: [restart, api]
    command: "systemctl restart checkout-api"
    server: "prod-api-01"
    confirm: true
    timeout: 30s

# Issue and remote providers. 'hop issue OPS-123' opens a ticket, 'hop issue
# new' creates one. GitLab, GitHub and Bitbucket providers also enable remote
# repository search in 'hop git'. Only base_url and token are required; type
# and auth are inferred from the provider id. Jira Cloud also needs your
# account email in username.
issues:
  default_provider: ""
providers: {}
#  jira:
#    base_url: "https://company.atlassian.net"
#    username: "me@example.com"   # omit for a Server/DC PAT
#    token: "..."                 # or token_env: JIRA_TOKEN
#    projects: [OPS, DEV]
#  gitlab:
#    base_url: "https://gitlab.example.com"
#    token: "..."                 # or token_env: GITLAB_TOKEN
#    projects: [group/app, group/api]
#    groups: [platform]           # optional: all projects in a group
#  github:
#    type: github
#    base_url: "https://github.com"  # or your GitHub Enterprise URL
#    token_env: GITHUB_TOKEN
#    groups: [acme]               # optional: organizations
#  bitbucket:
#    type: bitbucket
#    base_url: "https://bitbucket.org"
#    username_env: BITBUCKET_USERNAME
#    token_env: BITBUCKET_TOKEN
#    groups: [acme]               # optional: workspaces

# Local Docker/Podman containers for 'hop containers' and the cockpit source.
# Empty engines = auto-detect installed 'docker' and 'podman' commands.
containers:
  timeout: 10s
  cache_ttl: 15s
  engines: []
#  engines:
#    - name: docker
#      type: docker
#    - name: podman
#      type: podman
#      command: podman

# File sources for 'hop file'. Types: local and scp (over SSH, optionally
# referencing a servers entry). An empty list lists the current directory.
files:
  timeout: 8s
  sources: []
#  sources:
#    - name: local
#      type: local
#      root: "~"
#    - name: logs
#      type: scp
#      server: prod-api-01                     # or host/user/port
#      root: /var/log

# S3 sources for 'hop s3'. Each source talks to the S3 API through the AWS SDK;
# use buckets for a static bucket list, bucket for one pinned bucket, or neither
# to list every bucket. Sources declared here are merged with the profiles
# discovered in ~/.aws (falling back to default credentials).
s3:
  timeout: 8s
  sources: []
#  sources:
#    - name: prod
#      profile: prod
#      env: prod                              # inferred from profile when omitted
#      region: eu-west-3
#      # endpoint: "https://minio.example.com"   # S3-compatible storage
#      # path_style: true                       # force path-style addressing
#      # buckets: [artifacts, backups, logs]    # optional: static bucket list
#      # bucket: artifacts                     # optional: pin one bucket
#    - name: backup
#      profile: backup
#      bucket: backups

# Login providers for 'hop login'. Builtins (aws, az, docker, gcloud, gh, vault)
# are always available and can be overridden by a service with the same name.
login:
  services: []
#  services:
#    - name: aws
#      title: AWS prod
#      command: aws sso login --profile prod
#    - name: gitlab
#      command: glab auth login --hostname gitlab.example.com

search:
  min_score: 0.5   # hide weak matches; override with --min-score
  limit: 50
  live_limit: 200

# Default observability endpoints. Per-workspace blocks override these.
links:
  grafana:
    url: "https://grafana.example.com"
    pod_url: "{grafana}/d/k8s/pods?from={from_ms}&to={to_ms}&var-cluster={cluster}&var-namespace={namespace}&var-pod={pod}"
    logs_url: "{grafana}/explore?from={from_ms}&to={to_ms}&left={grafana}&var-namespace={namespace}&var-pod={pod}"
    app_logs_url: "{grafana}/d/app-logs/overview?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}"
    app_metrics_url: "{grafana}/d/app-metrics/overview?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}"
    dashboard_url: "{grafana}/d/k8s/overview?from={from_ms}&to={to_ms}&var-cluster={cluster}&var-namespace={namespace}"
  loki:
    url: "https://loki.example.com"
    query: '{namespace="{namespace}", pod="{pod}"}'
    explore_url: "{grafana}/explore?from={from_ms}&to={to_ms}&left={namespace}&var-pod={pod}"
    app_query: '{namespace="{namespace}", app=~"{app}"}'
    app_explore_url: "{grafana}/explore?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}"
  mimir:
    url: "https://mimir.example.com"
    query: 'sum(rate(container_cpu_usage_seconds_total{namespace="{namespace}", pod="{pod}"}[5m]))'
    app_query: 'sum(rate(container_cpu_usage_seconds_total{namespace="{namespace}", app=~"{app}"}[5m]))'
    explore_url: "{grafana}/explore?from={from_ms}&to={to_ms}&left={namespace}&var-pod={pod}"
    app_explore_url: "{grafana}/explore?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}"

workspaces:
  - context: "*-prod-*"
    env: prod
    display: "PRODUCTION"
    links:
      grafana:
        url: "https://grafana.prod.example.com"
      loki:
        url: "https://loki.prod.example.com"
  - context: "*-uat-*"
    env: uat
    display: "UAT"
  - context: "*-dev-*"
    env: dev
    display: "DEV"
`

func Init(configPath string) (string, error) {
	if configPath == "" {
		return InitDir(DefaultDir())
	}
	configPath = ExpandPath(configPath)
	if isConfigDirPath(configPath) {
		return InitDir(configPath)
	}
	if _, err := os.Stat(configPath); err == nil {
		return configPath, fmt.Errorf("config already exists: %s", configPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return configPath, fmt.Errorf("check config %s: %w", configPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		return configPath, err
	}
	if err := os.WriteFile(configPath, []byte(initTemplate), 0o600); err != nil {
		return configPath, err
	}
	return configPath, nil
}

// InitDir creates a split config directory with one YAML file per domain.
func InitDir(dir string) (string, error) {
	dir = ExpandPath(dir)
	if _, err := os.Stat(dir); err == nil {
		return dir, fmt.Errorf("config already exists: %s", dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return dir, fmt.Errorf("check config %s: %w", dir, err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(initTemplate), &doc); err != nil {
		return dir, fmt.Errorf("parse init template: %w", err)
	}
	if _, err := configMapping(&doc); err != nil {
		return dir, fmt.Errorf("parse init template: %w", err)
	}
	if err := writeConfigDir(dir, &doc, true); err != nil {
		return dir, err
	}
	return dir, nil
}
