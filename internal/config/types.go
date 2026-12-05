package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Duration time.Duration

func (d Duration) Get() time.Duration { return time.Duration(d) }

func (d Duration) String() string { return time.Duration(d).String() }

func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode || node.Value == "" {
		*d = 0
		return nil
	}
	parsed, err := time.ParseDuration(node.Value)
	if err != nil {
		return err
	}
	*d = Duration(parsed)
	return nil
}

func (d Duration) MarshalYAML() (any, error) {
	return time.Duration(d).String(), nil
}

type StatusCodes []int

func (s *StatusCodes) UnmarshalYAML(node *yaml.Node) error {
	codes := make([]int, 0, 1)
	add := func(value string) error {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil
		}
		code, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("invalid HTTP status code %q", value)
		}
		codes = append(codes, code)
		return nil
	}
	switch node.Kind {
	case yaml.ScalarNode:
		if err := add(node.Value); err != nil {
			return err
		}
	case yaml.SequenceNode:
		for _, child := range node.Content {
			if err := add(child.Value); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("HTTP status codes must be a number or a list")
	}
	*s = StatusCodes(codes)
	return nil
}

type Config struct {
	Kube                Kube                      `yaml:"kube"`
	UI                  UI                        `yaml:"ui"`
	Search              Search                    `yaml:"search"`
	Links               Links                     `yaml:"links"`
	Workspaces          []Workspace               `yaml:"workspaces"`
	SSHConfig           string                    `yaml:"ssh_config,omitempty"`
	IdentityFile        string                    `yaml:"identity_file,omitempty"`
	Imports             Imports                   `yaml:"imports,omitempty"`
	Connections         []ConnectionConfig        `yaml:"connections,omitempty"`
	Servers             []ServerConfig            `yaml:"servers,omitempty"`
	Apps                []AppConfig               `yaml:"apps,omitempty"`
	Containers          Containers                `yaml:"containers,omitempty"`
	Shortcuts           []ShortcutConfig          `yaml:"shortcuts,omitempty"`
	Aliases             []AliasConfig             `yaml:"aliases,omitempty"`
	Issues              IssuesConfig              `yaml:"issues,omitempty"`
	Providers           map[string]ProviderConfig `yaml:"providers,omitempty"`
	Git                 Git                       `yaml:"git,omitempty"`
	Packages            Packages                  `yaml:"packages,omitempty"`
	ContainerRegistries []RegistryConfig          `yaml:"container_registries,omitempty"`
	Plugins             []PluginConfig            `yaml:"plugins,omitempty"`
	Files               Files                     `yaml:"files,omitempty"`
	S3                  S3Files                   `yaml:"s3,omitempty"`
	Cloud               Cloud                     `yaml:"cloud,omitempty"`
	Login               Login                     `yaml:"login,omitempty"`
	Sources             Sources                   `yaml:"sources,omitempty"`
	Diagnostics         Diagnostics               `yaml:"diagnostics,omitempty"`
}

type Sources struct {
	Disabled []string `yaml:"disabled,omitempty"`
}

type Packages struct {
	Images     []string         `yaml:"images,omitempty"`
	Registries []RegistryConfig `yaml:"registries,omitempty"`
	CacheTTL   Duration         `yaml:"cache_ttl,omitempty"`
	Timeout    Duration         `yaml:"timeout,omitempty"`
	TagLimit   int              `yaml:"tag_limit,omitempty"`
}

type RegistryConfig struct {
	Name            string   `yaml:"name"`
	Host            string   `yaml:"host"`
	Type            string   `yaml:"type,omitempty"`
	Username        string   `yaml:"username,omitempty"`
	UsernameEnv     string   `yaml:"username_env,omitempty"`
	UsernameCommand string   `yaml:"username_command,omitempty"`
	Token           string   `yaml:"token,omitempty"`
	TokenEnv        string   `yaml:"token_env,omitempty"`
	TokenCommand    string   `yaml:"token_command,omitempty"`
	Images          []string `yaml:"images,omitempty"`
}

type PluginConfig struct {
	ID        string            `yaml:"id"`
	Title     string            `yaml:"title,omitempty"`
	Kind      string            `yaml:"kind,omitempty"`
	Selectors []string          `yaml:"selectors,omitempty"`
	Command   string            `yaml:"command"`
	Args      []string          `yaml:"args,omitempty"`
	Env       map[string]string `yaml:"env,omitempty"`
	Timeout   Duration          `yaml:"timeout,omitempty"`
}

type Git struct {
	Roots     []string          `yaml:"roots,omitempty"`
	Repos     []string          `yaml:"repos,omitempty"`
	CloneRoot string            `yaml:"clone_root,omitempty"`
	Exclude   []string          `yaml:"exclude,omitempty"`
	Providers map[string]string `yaml:"providers,omitempty"`
	MaxDepth  int               `yaml:"max_depth,omitempty"`
	CacheTTL  Duration          `yaml:"cache_ttl,omitempty"`
	AutoSync  *bool             `yaml:"auto_sync,omitempty"`
}

func (g Git) AutoSyncEnabled() bool {
	return g.AutoSync == nil || *g.AutoSync
}

type IssuesConfig struct {
	DefaultProvider string `yaml:"default_provider,omitempty"`
}

type ProviderConfig struct {
	Type            string            `yaml:"type,omitempty"`
	BaseURL         string            `yaml:"base_url,omitempty"`
	Username        string            `yaml:"username,omitempty"`
	UsernameEnv     string            `yaml:"username_env,omitempty"`
	UsernameCommand string            `yaml:"username_command,omitempty"`
	Token           string            `yaml:"token,omitempty"`
	TokenEnv        string            `yaml:"token_env,omitempty"`
	TokenCommand    string            `yaml:"token_command,omitempty"`
	AuthScheme      string            `yaml:"auth_scheme,omitempty"`
	Keywords        []string          `yaml:"keywords,omitempty"`
	Projects        []string          `yaml:"projects,omitempty"`
	Groups          []string          `yaml:"groups,omitempty"`
	Defaults        map[string]string `yaml:"defaults,omitempty"`
	Timeout         Duration          `yaml:"timeout,omitempty"`
}

type ShortcutConfig struct {
	Name        string   `yaml:"name"`
	URL         string   `yaml:"url"`
	Keywords    []string `yaml:"keywords,omitempty"`
	Description string   `yaml:"description,omitempty"`
}

type AliasConfig struct {
	Name        string   `yaml:"name" json:"name"`
	Icon        string   `yaml:"icon,omitempty" json:"icon,omitempty"`
	URL         string   `yaml:"url,omitempty" json:"url,omitempty"`
	Command     string   `yaml:"command,omitempty" json:"command,omitempty"`
	Description string   `yaml:"description,omitempty" json:"description,omitempty"`
	Keywords    []string `yaml:"keywords,omitempty" json:"keywords,omitempty"`
	Server      string   `yaml:"server,omitempty" json:"server,omitempty"`
	Confirm     bool     `yaml:"confirm,omitempty" json:"confirm,omitempty"`
	Timeout     Duration `yaml:"timeout,omitempty" json:"timeout,omitempty"`
}

func (a AliasConfig) Kind() string {
	rawURL := strings.TrimSpace(a.URL)
	command := strings.TrimSpace(a.Command)
	switch {
	case rawURL != "" && command != "":
		return ""
	case ValidShortcutURL(rawURL):
		return "link"
	case rawURL != "":
		return ""
	case command != "":
		return "command"
	default:
		return ""
	}
}

type Containers struct {
	Engines  []ContainerEngineConfig `yaml:"engines,omitempty"`
	Timeout  Duration                `yaml:"timeout,omitempty"`
	CacheTTL Duration                `yaml:"cache_ttl,omitempty"`
}

type ContainerEngineConfig struct {
	Name    string   `yaml:"name"`
	Type    string   `yaml:"type,omitempty"`
	Command string   `yaml:"command,omitempty"`
	Args    []string `yaml:"args,omitempty"`
}

// ConnectionConfig is a reusable SSH or credential target. Servers, apps,
// probes and commands reference it by name so VM details are declared once.
// Passwords and tokens resolve from a literal, an environment variable, or a
// command such as a secret manager CLI.
type ConnectionConfig struct {
	Name            string `yaml:"name" json:"name"`
	Type            string `yaml:"type,omitempty" json:"type,omitempty"`
	SSH             string `yaml:"ssh,omitempty" json:"ssh,omitempty"`
	Host            string `yaml:"host,omitempty" json:"host,omitempty"`
	User            string `yaml:"user,omitempty" json:"user,omitempty"`
	Port            int    `yaml:"port,omitempty" json:"port,omitempty"`
	ProxyJump       string `yaml:"proxy_jump,omitempty" json:"proxy_jump,omitempty"`
	SSHConfig       string `yaml:"ssh_config,omitempty" json:"ssh_config,omitempty"`
	IdentityFile    string `yaml:"identity_file,omitempty" json:"identity_file,omitempty"`
	Env             string `yaml:"env,omitempty" json:"env,omitempty"`
	Password        string `yaml:"password,omitempty" json:"password,omitempty"`
	PasswordEnv     string `yaml:"password_env,omitempty" json:"password_env,omitempty"`
	PasswordCommand string `yaml:"password_command,omitempty" json:"password_command,omitempty"`
	PasswordField   string `yaml:"password_field,omitempty" json:"password_field,omitempty"`
	Token           string `yaml:"token,omitempty" json:"token,omitempty"`
	TokenEnv        string `yaml:"token_env,omitempty" json:"token_env,omitempty"`
	TokenCommand    string `yaml:"token_command,omitempty" json:"token_command,omitempty"`
	TokenField      string `yaml:"token_field,omitempty" json:"token_field,omitempty"`
}

type ServerConfig struct {
	Name           string   `yaml:"name"`
	Connection     string   `yaml:"connection,omitempty"`
	SSH            string   `yaml:"ssh,omitempty"`
	Host           string   `yaml:"host,omitempty"`
	User           string   `yaml:"user,omitempty"`
	Port           int      `yaml:"port,omitempty"`
	ProxyJump      string   `yaml:"proxy_jump,omitempty"`
	SSHConfig      string   `yaml:"ssh_config,omitempty"`
	IdentityFile   string   `yaml:"identity_file,omitempty"`
	Env            string   `yaml:"env,omitempty"`
	Tags           []string `yaml:"tags,omitempty"`
	MetricsURL     string   `yaml:"metrics_url,omitempty"`
	DisableMetrics bool     `yaml:"disable_metrics,omitempty"`
	HealthURL      string   `yaml:"health_url,omitempty"`
	SSHChecks      *bool    `yaml:"ssh_checks,omitempty"`
	NetworkChecks  *bool    `yaml:"network_checks,omitempty"`
	CheckPorts     []int    `yaml:"check_ports,omitempty"`
}

type Kube struct {
	Kubeconfigs       []string          `yaml:"kubeconfigs"`
	IncludeContexts   []string          `yaml:"include_contexts"`
	ExcludeContexts   []string          `yaml:"exclude_contexts"`
	ContextEnv        map[string]string `yaml:"context_env,omitempty"`
	Environments      []string          `yaml:"environments"`
	Concurrency       int               `yaml:"concurrency"`
	RequestTimeout    Duration          `yaml:"request_timeout"`
	CacheTTL          Duration          `yaml:"cache_ttl"`
	AllNamespaces     *bool             `yaml:"all_namespaces"`
	Namespaces        []string          `yaml:"namespaces"`
	ExcludeNamespaces []string          `yaml:"exclude_namespaces"`
	ResolveOwners     bool              `yaml:"resolve_owners"`
	MaxPods           int               `yaml:"max_pods,omitempty"`
	MaxPodsPerContext int               `yaml:"max_pods_per_context,omitempty"`
}

func (k Kube) ListAllNamespaces() bool {
	return k.AllNamespaces == nil || *k.AllNamespaces
}

func (k Kube) EnvironmentList() []string {
	if len(k.Environments) > 0 {
		return k.Environments
	}
	return []string{"dev", "uat", "prod"}
}

func (k Kube) HasEnvironment(value string) bool {
	_, ok := k.MatchEnvironment(value)
	return ok
}

func (k Kube) MatchEnvironment(value string) (string, bool) {
	for _, env := range k.EnvironmentList() {
		if strings.EqualFold(strings.TrimSpace(env), strings.TrimSpace(value)) {
			return env, true
		}
	}
	return "", false
}

type UI struct {
	Bind        string `yaml:"bind"`
	Port        int    `yaml:"port"`
	OpenBrowser *bool  `yaml:"open_browser"`
	Theme       string `yaml:"theme"`
}

func (u UI) BrowserEnabled() bool {
	return u.OpenBrowser == nil || *u.OpenBrowser
}

type Search struct {
	MinScore  float64 `yaml:"min_score"`
	Limit     int     `yaml:"limit"`
	LiveLimit int     `yaml:"live_limit"`
}

type Links struct {
	Grafana Grafana `yaml:"grafana"`
	Loki    Loki    `yaml:"loki"`
	Mimir   Mimir   `yaml:"mimir"`
}

type Grafana struct {
	URL           string `yaml:"url"`
	DashboardURL  string `yaml:"dashboard_url"`
	PodURL        string `yaml:"pod_url"`
	LogsURL       string `yaml:"logs_url"`
	AppLogsURL    string `yaml:"app_logs_url"`
	AppMetricsURL string `yaml:"app_metrics_url"`
}

type Loki struct {
	URL           string `yaml:"url"`
	ExploreURL    string `yaml:"explore_url"`
	Query         string `yaml:"query"`
	AppExploreURL string `yaml:"app_explore_url"`
	AppQuery      string `yaml:"app_query"`
}

type Mimir struct {
	URL           string `yaml:"url"`
	ExploreURL    string `yaml:"explore_url"`
	Query         string `yaml:"query"`
	AppExploreURL string `yaml:"app_explore_url"`
	AppQuery      string `yaml:"app_query"`
}

type Workspace struct {
	Name    string `yaml:"name"`
	Context string `yaml:"context"`
	Env     string `yaml:"env"`
	Display string `yaml:"display"`
	OrgID   string `yaml:"org_id"`
	Links   Links  `yaml:"links"`
}
