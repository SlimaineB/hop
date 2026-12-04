package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// OptionField describes one editable config field. Type is text, number, list
// or bool. The same schema drives the web visual editor and the TUI settings.
type OptionField struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Placeholder string   `json:"placeholder,omitempty"`
	Help        string   `json:"help,omitempty"`
	Options     []string `json:"options,omitempty"`
	Required    bool     `json:"required,omitempty"`
}

type OptionPreset struct {
	Label       string         `json:"label"`
	Description string         `json:"description,omitempty"`
	Values      map[string]any `json:"values"`
}

type OptionSection struct {
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	Immutable   bool           `json:"immutable,omitempty"`
	Fields      []OptionField  `json:"fields"`
	Presets     []OptionPreset `json:"presets,omitempty"`
}

type OptionItem struct {
	Name   string
	Values map[string]any
}

type OptionSectionView struct {
	OptionSection
	Items []OptionItem
}

func OptionSections() []OptionSection {
	return []OptionSection{
		{
			ID:          "connections",
			Title:       "Connections",
			Description: "Reusable SSH targets and credentials referenced by servers, apps, probes and commands. Declare a VM or login once, then use its name everywhere.",
			Fields: []OptionField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "prod-api", Required: true},
				{Key: "type", Label: "Type", Type: "text", Placeholder: "ssh", Help: "ssh by default. Other types can carry shared credentials."},
				{Key: "ssh", Label: "SSH alias", Type: "text", Placeholder: "prod-api"},
				{Key: "host", Label: "Host", Type: "text", Placeholder: "10.0.0.10"},
				{Key: "user", Label: "User", Type: "text", Placeholder: "ubuntu"},
				{Key: "port", Label: "Port", Type: "number", Placeholder: "22"},
				{Key: "proxy_jump", Label: "Bastion / proxy jump", Type: "text", Placeholder: "bastion or user@host:22"},
				{Key: "ssh_config", Label: "SSH config path", Type: "text", Placeholder: "~/.ssh/config"},
				{Key: "identity_file", Label: "SSH key path", Type: "text", Placeholder: "~/.ssh/id_ed25519"},
				{Key: "env", Label: "Environment", Type: "text", Placeholder: "prod"},
				{Key: "password", Label: "Password (literal)", Type: "text", Placeholder: "literal or $(command)", Help: "Avoid literals in shared configs. Prefer an environment variable or command."},
				{Key: "password_env", Label: "Password env", Type: "text", Placeholder: "PROD_SSH_PASSWORD"},
				{Key: "password_command", Label: "Password secret command", Type: "text", Placeholder: "op read op://prod/ssh/password"},
				{Key: "password_field", Label: "Password field", Type: "text", Placeholder: "password or data.password", Help: "Extract a key from JSON, YAML or KEY=VALUE secret command output."},
				{Key: "token", Label: "Token (literal)", Type: "text", Placeholder: "literal or $(command)"},
				{Key: "token_env", Label: "Token env", Type: "text", Placeholder: "PROD_TOKEN"},
				{Key: "token_command", Label: "Token secret command", Type: "text", Placeholder: "vault kv get -field=token secret/prod"},
				{Key: "token_field", Label: "Token field", Type: "text", Placeholder: "token or data.token"},
			},
		},
		{
			ID:          "servers",
			Title:       "Servers / VMs",
			Description: "SSH inventory used by hop vm, hop ssh and file sources. Empty ssh_config or identity_file inherits the global default; a value is a per-VM override.",
			Fields: []OptionField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "prod-api-01", Required: true},
				{Key: "connection", Label: "Reusable connection", Type: "text", Placeholder: "prod-ssh", Help: "Inherit host, user, port, key and proxy jump from a connection."},
				{Key: "ssh", Label: "SSH alias", Type: "text", Placeholder: "prod-api-01"},
				{Key: "identity_file", Label: "SSH key path", Type: "text", Placeholder: "~/.ssh/id_ed25519"},
				{Key: "ssh_config", Label: "SSH config path", Type: "text", Placeholder: "~/.ssh/config"},
				{Key: "host", Label: "Host", Type: "text", Placeholder: "10.0.0.10"},
				{Key: "user", Label: "User", Type: "text", Placeholder: "ubuntu"},
				{Key: "port", Label: "Port", Type: "number", Placeholder: "22"},
				{Key: "proxy_jump", Label: "Bastion / proxy jump", Type: "text", Placeholder: "bastion or user@host:22"},
				{Key: "env", Label: "Environment", Type: "text", Placeholder: "prod"},
				{Key: "metrics_url", Label: "Metrics URL", Type: "text", Placeholder: "http://host:9100/metrics"},
				{Key: "disable_metrics", Label: "Disable /metrics", Type: "bool"},
				{Key: "health_url", Label: "Health URL", Type: "text", Placeholder: "http://host:8080/healthz"},
				{Key: "tags", Label: "Tags", Type: "list", Placeholder: "api, prod"},
			},
		},
		{
			ID:          "apps",
			Title:       "Applications",
			Description: "Health, metrics and logs for the apps shown by hop app. Components are edited in the YAML tab.",
			Fields: []OptionField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "checkout-api", Required: true},
				{Key: "title", Label: "Title", Type: "text", Placeholder: "Checkout API"},
				{Key: "icon", Label: "Icon", Type: "text", Placeholder: "🛒 or https://example.com/icon.svg"},
				{Key: "env", Label: "Environment", Type: "text", Placeholder: "prod"},
				{Key: "host", Label: "Host", Type: "text", Placeholder: "127.0.0.1"},
				{Key: "port", Label: "Port", Type: "number", Placeholder: "8080"},
				{Key: "health_url", Label: "Health URL", Type: "text", Placeholder: "http://127.0.0.1:8080/healthz"},
				{Key: "health_type", Label: "Health check type", Type: "text", Placeholder: "http or tcp"},
				{Key: "health_status", Label: "Accepted HTTP codes", Type: "list", Placeholder: "200, 204, 401"},
				{Key: "metrics_url", Label: "Metrics URL", Type: "text", Placeholder: "http://127.0.0.1:8080/metrics"},
				{Key: "server", Label: "Server / VM (empty = local)", Type: "text", Placeholder: "local (empty) or prod-api-01", Help: "Run logs, commands and probes from this VM over SSH. Leave empty to run on the machine that runs hop."},
				{Key: "log_path", Label: "Log path or glob", Type: "text", Placeholder: "/var/log/checkout/*.log"},
				{Key: "log_paths", Label: "Additional log paths or globs", Type: "list", Placeholder: "/var/log/checkout/worker.log, /var/log/checkout/*.log"},
				{Key: "log_keywords", Label: "Log keywords", Type: "list", Placeholder: "timeout, connection refused, OOM"},
				{Key: "description", Label: "Description", Type: "text", Placeholder: "Payments service"},
				{Key: "servers", Label: "Associated VMs", Type: "list", Placeholder: "prod-api-01, prod-api-02"},
				{Key: "tags", Label: "Tags", Type: "list", Placeholder: "backend, critical"},
			},
		},
		{
			ID:          "shortcuts",
			Title:       "Shortcuts",
			Description: "Browser links surfaced by hop link and the cockpit.",
			Fields: []OptionField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "grafana", Required: true},
				{Key: "url", Label: "URL", Type: "text", Placeholder: "https://grafana.example.com", Required: true},
				{Key: "description", Label: "Description", Type: "text", Placeholder: "Metrics dashboards"},
				{Key: "keywords", Label: "Keywords", Type: "list", Placeholder: "metrics, dashboards"},
			},
		},
		{
			ID:          "aliases",
			Title:       "Aliases",
			Description: "Command and link aliases surfaced in the web UI, the general menu and hop alias. Define exactly one url or command per alias.",
			Fields: []OptionField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "restart-api", Required: true},
				{Key: "icon", Label: "Icon", Type: "text", Placeholder: "🛠 or https://example.com/icon.svg"},
				{Key: "url", Label: "URL", Type: "text", Placeholder: "https://grafana.example.com"},
				{Key: "command", Label: "Command", Type: "text", Placeholder: "systemctl restart checkout-api"},
				{Key: "description", Label: "Description", Type: "text", Placeholder: "Restart the checkout API"},
				{Key: "keywords", Label: "Keywords", Type: "list", Placeholder: "restart, checkout, api"},
				{Key: "server", Label: "Server / VM for command", Type: "text", Placeholder: "local (empty) or prod-api-01"},
				{Key: "confirm", Label: "Ask before running", Type: "bool"},
				{Key: "timeout", Label: "Command timeout", Type: "text", Placeholder: "5m"},
			},
		},
		{
			ID:          "providers",
			Title:       "Issue and remote providers",
			Description: "Jira, GitLab, GitHub and Bitbucket tickets plus remote repositories. Remote providers also enable project and group search in hop git.",
			Presets: []OptionPreset{
				{
					Label:       "GitLab provider",
					Description: "Search GitLab projects and groups and clone them from hop git.",
					Values: map[string]any{
						"name":        "gitlab",
						"type":        "gitlab",
						"base_url":    "https://gitlab.com",
						"token_env":   "GITLAB_TOKEN",
						"auth_scheme": "private-token",
					},
				},
				{
					Label:       "GitHub provider",
					Description: "Search GitHub repositories and organizations, work with issues, and clone them from hop git.",
					Values: map[string]any{
						"name":        "github",
						"type":        "github",
						"base_url":    "https://github.com",
						"token_env":   "GITHUB_TOKEN",
						"auth_scheme": "bearer",
					},
				},
				{
					Label:       "Bitbucket provider",
					Description: "Search Bitbucket repositories and workspaces, work with issues, and clone them from hop git.",
					Values: map[string]any{
						"name":         "bitbucket",
						"type":         "bitbucket",
						"base_url":     "https://bitbucket.org",
						"username_env": "BITBUCKET_USERNAME",
						"token_env":    "BITBUCKET_TOKEN",
					},
				},
			},
			Fields: []OptionField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "jira", Required: true},
				{Key: "type", Label: "Type", Type: "text", Placeholder: "jira, gitlab, github or bitbucket"},
				{Key: "base_url", Label: "Base URL", Type: "text", Placeholder: "https://company.atlassian.net"},
				{Key: "username", Label: "Username / email", Type: "text", Placeholder: "me@example.com"},
				{Key: "username_env", Label: "Username env", Type: "text", Placeholder: "JIRA_USER"},
				{Key: "username_command", Label: "Username command", Type: "text", Placeholder: "$(cmd) or leave empty"},
				{Key: "token", Label: "Token (literal)", Type: "text", Placeholder: "literal token or $(command)", Help: "Direct value. Takes precedence over Token env and Token command."},
				{Key: "token_env", Label: "Token env", Type: "text", Placeholder: "JIRA_TOKEN", Help: "Read the token from this environment variable. Used when Token is empty; overrides Token command."},
				{Key: "token_command", Label: "Token command", Type: "text", Placeholder: "gh auth token", Help: "Shell command whose stdout is the token. Used only when Token and Token env are empty."},
				{Key: "auth_scheme", Label: "Auth scheme", Type: "text", Placeholder: "bearer, basic or private-token"},
				{Key: "projects", Label: "Projects", Type: "list", Placeholder: "OPS, DEV or owner/repo"},
				{Key: "groups", Label: "Groups", Type: "list", Placeholder: "platform, acme"},
				{Key: "keywords", Label: "Keywords", Type: "list", Placeholder: "jira, ticket"},
				{Key: "timeout", Label: "Timeout", Type: "text", Placeholder: "10s"},
			},
		},
		{
			ID:          "login",
			Title:       "Login providers",
			Description: "Commands shown by hop login. Builtins (aws, gh, gcloud, az, docker, vault) can be overridden by a service with the same name.",
			Fields: []OptionField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "gitlab", Required: true},
				{Key: "title", Label: "Title", Type: "text", Placeholder: "GitLab"},
				{Key: "command", Label: "Command", Type: "text", Placeholder: "glab auth login", Required: true},
				{Key: "description", Label: "Description", Type: "text", Placeholder: "GitLab SSO"},
				{Key: "tags", Label: "Tags", Type: "list", Placeholder: "git, sso"},
			},
		},
		{
			ID:          "git_roots",
			Title:       "Git roots",
			Description: "Directories scanned by hop git for repositories.",
			Immutable:   true,
			Fields: []OptionField{
				{Key: "name", Label: "Path", Type: "text", Placeholder: "~/dev", Required: true},
			},
		},
		{
			ID:          "git_clone",
			Title:       "Git clone destination",
			Description: "Base directory where hop git clones remote projects. The provider project path is appended below it.",
			Fields: []OptionField{
				{Key: "name", Label: "Path", Type: "text", Placeholder: "~/dev", Required: true},
			},
		},
		{
			ID:          "git_repos",
			Title:       "Git repositories",
			Description: "Explicit repository paths shown by hop git, in addition to scanned roots.",
			Immutable:   true,
			Fields: []OptionField{
				{Key: "name", Label: "Path", Type: "text", Placeholder: "~/dev/api", Required: true},
			},
		},
		{
			ID:          "kubeconfigs",
			Title:       "Kubeconfigs",
			Description: "Extra kubeconfig files merged into the Kubernetes views.",
			Immutable:   true,
			Fields: []OptionField{
				{Key: "name", Label: "Path", Type: "text", Placeholder: "~/.kube/config", Required: true},
			},
		},
		{
			ID:          "container_registries",
			Title:       "Container registries",
			Description: "Container registries used by hop pkg for image tags. Types include ghcr, gitlab, docker and any Docker Registry v2 provider.",
			Presets: []OptionPreset{
				{
					Label:       "GitHub Container Registry",
					Description: "Search images under ghcr.io.",
					Values: map[string]any{
						"name":         "ghcr",
						"host":         "ghcr.io",
						"type":         "ghcr",
						"username_env": "GHCR_USER",
						"token_env":    "GHCR_TOKEN",
					},
				},
				{
					Label:       "GitLab Container Registry",
					Description: "Search images under registry.gitlab.com.",
					Values: map[string]any{
						"name":      "gitlab",
						"host":      "registry.gitlab.com",
						"type":      "gitlab",
						"token_env": "GITLAB_TOKEN",
					},
				},
				{
					Label:       "Docker Hub",
					Description: "Search public or private Docker Hub images.",
					Values: map[string]any{
						"name":         "docker",
						"host":         "registry-1.docker.io",
						"type":         "docker",
						"username_env": "DOCKER_USER",
						"token_env":    "DOCKER_TOKEN",
					},
				},
				{
					Label:       "Custom Docker Registry v2",
					Description: "Any registry exposing the Docker Registry v2 API.",
					Values: map[string]any{
						"name": "registry",
						"host": "registry.example.com",
						"type": "registry",
					},
				},
			},
			Fields: []OptionField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "ghcr", Required: true},
				{Key: "host", Label: "Host", Type: "text", Placeholder: "ghcr.io", Required: true},
				{Key: "type", Label: "Type", Type: "text", Placeholder: "ghcr, gitlab, docker or registry"},
				{Key: "username", Label: "Username", Type: "text", Placeholder: "me"},
				{Key: "username_env", Label: "Username env", Type: "text", Placeholder: "GHCR_USER"},
				{Key: "username_command", Label: "Username command", Type: "text", Placeholder: "$(cmd) or leave empty"},
				{Key: "token", Label: "Token (literal)", Type: "text", Placeholder: "literal token or $(command)", Help: "Direct value. Takes precedence over Token env and Token command."},
				{Key: "token_env", Label: "Token env", Type: "text", Placeholder: "GHCR_TOKEN", Help: "Read the token from this environment variable. Used when Token is empty; overrides Token command."},
				{Key: "token_command", Label: "Token command", Type: "text", Placeholder: "gh auth token", Help: "Shell command whose stdout is the token. Used only when Token and Token env are empty."},
				{Key: "images", Label: "Images", Type: "list", Placeholder: "group/app, group/api"},
			},
		},
		{
			ID:          "packages_images",
			Title:       "Container images",
			Description: "Image references pinned in packages.images and shown by hop pkg.",
			Immutable:   true,
			Fields: []OptionField{
				{Key: "name", Label: "Image", Type: "text", Placeholder: "ghcr.io/acme/api", Required: true},
			},
		},
		{
			ID:          "s3_sources",
			Title:       "S3 sources",
			Description: "AWS profiles, buckets and S3-compatible endpoints used by hop files. Use buckets for a static list, or bucket for a single pinned bucket. Environment is inferred from the profile name; set env to override it.",
			Fields: []OptionField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "lab", Required: true},
				{Key: "buckets", Label: "Buckets", Type: "list", Placeholder: "artifacts, backups", Help: "Static bucket list shown at the source root. Avoids one source per bucket and does not require ListAllMyBuckets."},
				{Key: "bucket", Label: "Single bucket (legacy)", Type: "text", Placeholder: "my-bucket", Help: "Pin exactly one bucket and show its objects directly at the source root. Prefer Buckets for new configs."},
				{Key: "prefix", Label: "Prefix", Type: "text", Placeholder: "logs/"},
				{Key: "region", Label: "Region", Type: "text", Placeholder: "us-east-1"},
				{Key: "profile", Label: "AWS profile", Type: "text", Placeholder: "default"},
				{Key: "env", Label: "Environment", Type: "text", Placeholder: "prod, staging or dev"},
				{Key: "endpoint", Label: "Endpoint", Type: "text", Placeholder: "http://localhost:4566"},
				{Key: "path_style", Label: "Force path-style addressing", Type: "bool", Placeholder: "required by most S3-compatible endpoints"},
			},
		},
		{
			ID:          "cloud_vms",
			Title:       "Live cloud VMs",
			Description: "EC2 inventories fetched live with the AWS SDK. Filters use glob patterns; tag filters accept key or key=value.",
			Fields: []OptionField{
				{Key: "name", Label: "Name", Type: "text", Placeholder: "prod-ec2", Required: true},
				{Key: "type", Label: "Type", Type: "text", Placeholder: "ec2"},
				{Key: "profile", Label: "AWS profile", Type: "text", Placeholder: "prod"},
				{Key: "region", Label: "Region", Type: "text", Placeholder: "eu-west-3"},
				{Key: "user", Label: "SSH user", Type: "text", Placeholder: "ubuntu"},
				{Key: "port", Label: "SSH port", Type: "number", Placeholder: "22"},
				{Key: "address", Label: "Address", Type: "text", Placeholder: "private_ip, public_ip, private_dns or public_dns"},
				{Key: "env", Label: "Environment", Type: "text", Placeholder: "prod"},
				{Key: "include_tags", Label: "Include tags", Type: "list", Placeholder: "env=prod, role=api"},
				{Key: "exclude_tags", Label: "Exclude tags", Type: "list", Placeholder: "role=bastion"},
				{Key: "include_names", Label: "Include names", Type: "list", Placeholder: "prod-*"},
				{Key: "exclude_names", Label: "Exclude names", Type: "list", Placeholder: "*-old"},
				{Key: "states", Label: "States", Type: "list", Placeholder: "running"},
				{Key: "tags", Label: "Extra tags", Type: "list", Placeholder: "aws, ec2"},
			},
		},
		{
			ID:          "file_sources",
			Title:       "File sources",
			Description: "Local and SSH roots shown by hop files.",
			Fields: []OptionField{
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
			Fields: []OptionField{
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
			Fields: []OptionField{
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

func LoadOptionSections(configPath string) ([]OptionSectionView, error) {
	readOnly := strings.TrimSpace(configPath) == ""
	cfg := Default()
	if !readOnly {
		loaded, _, err := Load(configPath)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		} else {
			cfg = loaded
		}
	}
	sections := OptionSections()
	out := make([]OptionSectionView, 0, len(sections))
	serverNames := make([]string, 0, len(cfg.Servers)+len(cfg.Connections))
	for _, connection := range cfg.Connections {
		if name := strings.TrimSpace(connection.Name); name != "" {
			serverNames = append(serverNames, name)
		}
	}
	for _, server := range cfg.Servers {
		if name := strings.TrimSpace(server.Name); name != "" {
			serverNames = append(serverNames, name)
		}
	}
	sort.Strings(serverNames)
	for _, section := range sections {
		if section.ID == "servers" {
			applySSHPlaceholders(&section, cfg)
		}
		if section.ID == "apps" {
			applyServerOptions(&section, serverNames)
		}
		view := OptionSectionView{OptionSection: section}
		switch section.ID {
		case "connections":
			for _, item := range cfg.Connections {
				view.Items = append(view.Items, OptionItem{Name: item.Name, Values: optionMap(item)})
			}
		case "servers":
			for _, item := range cfg.Servers {
				view.Items = append(view.Items, OptionItem{Name: item.Name, Values: optionMap(item)})
			}
		case "apps":
			for _, item := range cfg.Apps {
				view.Items = append(view.Items, OptionItem{Name: item.Name, Values: optionMap(item)})
			}
		case "shortcuts":
			for _, item := range cfg.Shortcuts {
				view.Items = append(view.Items, OptionItem{Name: item.Name, Values: optionMap(item)})
			}
		case "aliases":
			for _, item := range cfg.Aliases {
				view.Items = append(view.Items, OptionItem{Name: item.Name, Values: optionMap(item)})
			}
		case "login":
			for _, item := range cfg.Login.Services {
				view.Items = append(view.Items, OptionItem{Name: item.Name, Values: optionMap(item)})
			}
		case "providers":
			names := make([]string, 0, len(cfg.Providers))
			for name := range cfg.Providers {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				view.Items = append(view.Items, OptionItem{Name: name, Values: optionMap(cfg.Providers[name])})
			}
		case "git_roots":
			for _, root := range cfg.Git.Roots {
				view.Items = append(view.Items, OptionItem{Name: root, Values: map[string]any{"name": root}})
			}
		case "git_clone":
			if root := strings.TrimSpace(cfg.Git.CloneRoot); root != "" {
				view.Items = append(view.Items, OptionItem{Name: root, Values: map[string]any{"name": root}})
			}
		case "git_repos":
			for _, item := range cfg.Git.Repos {
				view.Items = append(view.Items, OptionItem{Name: item, Values: map[string]any{"name": item}})
			}
		case "kubeconfigs":
			for _, item := range cfg.Kube.Kubeconfigs {
				view.Items = append(view.Items, OptionItem{Name: item, Values: map[string]any{"name": item}})
			}
		case "container_registries":
			for _, item := range cfg.ContainerRegistries {
				view.Items = append(view.Items, OptionItem{Name: item.Name, Values: optionMap(item)})
			}
		case "packages_images":
			for _, item := range cfg.Packages.Images {
				view.Items = append(view.Items, OptionItem{Name: item, Values: map[string]any{"name": item}})
			}
		case "s3_sources":
			for _, item := range cfg.S3.Sources {
				view.Items = append(view.Items, OptionItem{Name: item.Name, Values: optionMap(item)})
			}
		case "cloud_vms":
			for _, item := range cfg.Cloud.Providers {
				view.Items = append(view.Items, OptionItem{Name: item.Name, Values: optionMap(item)})
			}
		case "file_sources":
			for _, item := range cfg.Files.Sources {
				view.Items = append(view.Items, OptionItem{Name: item.Name, Values: optionMap(item)})
			}
		case "workspaces":
			for _, item := range cfg.Workspaces {
				view.Items = append(view.Items, OptionItem{Name: item.Name, Values: optionMap(item)})
			}
		case "plugins":
			for _, item := range cfg.Plugins {
				view.Items = append(view.Items, OptionItem{Name: item.ID, Values: optionMap(item)})
			}
		}
		out = append(out, view)
	}
	return out, nil
}

// SaveOptionItem creates or updates one item using the same schema as the web
// visual editor.
func SaveOptionItem(configPath, section string, item map[string]any) (string, error) {
	section = strings.ToLower(strings.TrimSpace(section))
	name := strings.TrimSpace(stringValue(item["name"]))
	if name == "" {
		return configPath, errors.New("name is required")
	}
	if existing := existingOptionItem(configPath, section, name); existing != nil {
		for key, value := range item {
			existing[key] = value
		}
		item = existing
	}
	var err error
	switch section {
	case "connections":
		var entry ConnectionConfig
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertConnection(configPath, entry)
		}
	case "servers":
		var entry ServerConfig
		if err = fromOptionMap(item, &entry); err == nil {
			if entry.SSH == "" && entry.Host == "" {
				entry.SSH = entry.Name
			}
			_, err = UpsertServer(configPath, entry)
		}
	case "apps":
		var entry AppConfig
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertApp(configPath, entry)
		}
	case "shortcuts":
		var entry ShortcutConfig
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertShortcut(configPath, entry)
		}
	case "aliases":
		var entry AliasConfig
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertAlias(configPath, entry)
		}
	case "providers":
		var entry ProviderConfig
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertProvider(configPath, name, entry)
		}
	case "login":
		var entry LoginConfig
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertLogin(configPath, entry)
		}
	case "git_roots":
		_, err = AddGitPath(configPath, name, true)
	case "git_clone":
		_, err = SetGitCloneRoot(configPath, name)
	case "git_repos":
		_, err = AddGitPath(configPath, name, false)
	case "kubeconfigs":
		_, err = AddKubeconfig(configPath, name)
	case "container_registries":
		var entry RegistryConfig
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertRegistry(configPath, entry)
		}
	case "packages_images":
		_, err = AddPackageImage(configPath, name)
	case "s3_sources":
		var entry S3SourceConfig
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertS3Source(configPath, entry)
		}
	case "cloud_vms":
		var entry CloudProviderConfig
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertCloudProvider(configPath, entry)
		}
	case "file_sources":
		var entry FileSourceConfig
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertFileSource(configPath, entry)
		}
	case "workspaces":
		var entry Workspace
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertWorkspace(configPath, entry)
		}
	case "plugins":
		item["id"] = name
		delete(item, "name")
		var entry PluginConfig
		if err = fromOptionMap(item, &entry); err == nil {
			_, err = UpsertPlugin(configPath, entry)
		}
	default:
		return configPath, fmt.Errorf("unknown section: %s", section)
	}
	return configPath, err
}

func DeleteOptionItem(configPath, section, name string) (string, error) {
	section = strings.ToLower(strings.TrimSpace(section))
	name = strings.TrimSpace(name)
	if name == "" {
		return configPath, errors.New("name is required")
	}
	var err error
	switch section {
	case "connections":
		_, err = RemoveConnection(configPath, name)
	case "servers":
		_, err = RemoveServer(configPath, name)
	case "apps":
		_, err = RemoveApp(configPath, name)
	case "shortcuts":
		_, err = RemoveShortcut(configPath, name)
	case "aliases":
		_, err = RemoveAlias(configPath, name)
	case "providers":
		_, err = RemoveProvider(configPath, name)
	case "login":
		_, err = RemoveLogin(configPath, name)
	case "git_roots":
		_, err = RemoveGitPath(configPath, name, true)
	case "git_clone":
		_, err = SetGitCloneRoot(configPath, "")
	case "git_repos":
		_, err = RemoveGitPath(configPath, name, false)
	case "kubeconfigs":
		_, err = RemoveKubeconfig(configPath, name)
	case "container_registries":
		_, err = RemoveRegistry(configPath, name)
	case "packages_images":
		_, err = RemovePackageImage(configPath, name)
	case "s3_sources":
		_, err = RemoveS3Source(configPath, name)
	case "cloud_vms":
		_, err = RemoveCloudProvider(configPath, name)
	case "file_sources":
		_, err = RemoveFileSource(configPath, name)
	case "workspaces":
		_, err = RemoveWorkspace(configPath, name)
	case "plugins":
		_, err = RemovePlugin(configPath, name)
	default:
		return configPath, fmt.Errorf("unknown section: %s", section)
	}
	return configPath, err
}

func existingOptionItem(configPath, section, name string) map[string]any {
	views, err := LoadOptionSections(configPath)
	if err != nil {
		return nil
	}
	for _, view := range views {
		if view.ID != section {
			continue
		}
		for _, item := range view.Items {
			if strings.EqualFold(item.Name, name) {
				return item.Values
			}
		}
	}
	return nil
}

func applyServerOptions(section *OptionSection, names []string) {
	for i := range section.Fields {
		if section.Fields[i].Key == "server" {
			section.Fields[i].Options = append([]string(nil), names...)
			if len(names) > 0 {
				section.Fields[i].Placeholder = "local (empty) or " + names[0]
			}
		}
	}
}

func applySSHPlaceholders(section *OptionSection, cfg *Config) {
	sshConfig := optionDisplayPath(cfg.SSHConfig)
	identity := optionDisplayPath(cfg.IdentityFile)
	for i := range section.Fields {
		switch section.Fields[i].Key {
		case "ssh_config":
			if sshConfig != "" {
				section.Fields[i].Placeholder = sshConfig
			}
		case "identity_file":
			if identity != "" {
				section.Fields[i].Placeholder = identity
			}
		}
	}
}

func optionDisplayPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" || home == "/" {
		return path
	}
	if path == home {
		return "~"
	}
	if strings.HasPrefix(path, home+string(os.PathSeparator)) {
		return "~/" + filepath.ToSlash(strings.TrimPrefix(path, home+string(os.PathSeparator)))
	}
	return path
}

func optionMap(value any) map[string]any {
	data, err := yaml.Marshal(value)
	if err != nil {
		return map[string]any{}
	}
	out := map[string]any{}
	if err := yaml.Unmarshal(data, &out); err != nil {
		return map[string]any{}
	}
	if out == nil {
		out = map[string]any{}
	}
	return out
}

func fromOptionMap(item map[string]any, out any) error {
	sanitizeOption(item)
	data, err := yaml.Marshal(item)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(data, out)
}

// DecodeOptionValues converts one visual-editor item into a config struct.
// It lets callers test draft values without writing them to disk first.
func DecodeOptionValues(item map[string]any, out any) error {
	return fromOptionMap(item, out)
}

func sanitizeOption(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			typed[key] = sanitizeOption(item)
		}
		return typed
	case []any:
		for i, item := range typed {
			typed[i] = sanitizeOption(item)
		}
		return typed
	case []string:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = item
		}
		return out
	default:
		return value
	}
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case nil:
		return ""
	default:
		return fmt.Sprint(typed)
	}
}
