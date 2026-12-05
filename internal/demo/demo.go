package demo

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/dashboard"
	"github.com/SlimaineB/hop/internal/glob"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/plugin"
	"github.com/SlimaineB/hop/internal/plugins"
	"github.com/SlimaineB/hop/internal/search"
	"github.com/SlimaineB/hop/internal/servers"
)

type Runtime struct {
	Config    *config.Config
	App       *app.Service
	Backend   Backend
	Servers   *servers.Service
	Registry  *plugin.Registry
	Dashboard *dashboard.Service
}

type Backend struct {
	*app.Service
}

// Options tweaks a demo runtime. The zero value matches the classic demo.
type Options struct {
	Kubeconfig string
}

func New() (*Runtime, error) {
	return NewNamed("acme", Options{})
}

// NewNamed builds the demo runtime for a named hop context. "acme" is the
// default variant; "beta" uses a smaller staging-only inventory so switching
// hop contexts visibly changes the data.
func NewNamed(name string, opts Options) (*Runtime, error) {
	cfg := ConfigFor(name, opts)
	return NewWithConfig(cfg, ProviderFor(name, cfg))
}

// ContextsFor returns the synthetic kube contexts exposed by the demo.
func ContextsFor(string) []kube.Context {
	return []kube.Context{
		{Name: "demo-prod", Cluster: "demo-prod", User: "hop"},
		{Name: "demo-staging", Cluster: "demo-staging", User: "hop"},
	}
}

// ProviderFor builds a demo provider filtered by the config's kube
// include/exclude rules, so the web context picker changes the inventory.
func ProviderFor(name string, cfg *config.Config) *Provider {
	contexts := ContextsFor(name)
	filtered := make([]kube.Context, 0, len(contexts))
	for _, context := range contexts {
		if len(cfg.Kube.IncludeContexts) > 0 && !glob.MatchAny(cfg.Kube.IncludeContexts, context.Name) {
			continue
		}
		if glob.MatchAny(cfg.Kube.ExcludeContexts, context.Name) {
			continue
		}
		filtered = append(filtered, context)
	}
	return NewProviderWithContexts(filtered)
}

// NewWithConfig builds a runtime from an explicit config and provider. It is
// used by the multi-context demo so edits saved from the web UI are honoured.
func NewWithConfig(cfg *config.Config, provider *Provider) (*Runtime, error) {
	service, err := app.NewWithProvider(cfg, provider)
	if err != nil {
		return nil, err
	}
	if _, err := service.Warm(context.Background(), app.WarmRequest{ForceRefresh: true}); err != nil {
		_ = service.Close()
		return nil, err
	}
	serverService := servers.New(cfg)
	registry := plugins.Build(cfg, plugins.Deps{
		Pods:      service,
		Servers:   serverService,
		Shortcuts: cfg.Shortcuts,
	})
	for _, source := range demoSources() {
		_ = registry.Register(source)
	}
	return &Runtime{
		Config:    cfg,
		App:       service,
		Backend:   Backend{Service: service},
		Servers:   serverService,
		Registry:  registry,
		Dashboard: dashboard.New(service, serverService, cfg),
	}, nil
}

func (r *Runtime) Close() error {
	if r == nil || r.App == nil {
		return nil
	}
	return r.App.Close()
}

func (b Backend) PodLogs(_ context.Context, ref kube.PodRef, _ *search.TimeRange) (string, error) {
	return Logs(ref), nil
}

// localDemoServer is a reachable host so the VM list shows a live status and
// real machine details. Machine checks run locally for loopback hosts.
func localDemoServer() config.ServerConfig {
	on := true
	return config.ServerConfig{
		Name:          "localhost",
		Host:          "127.0.0.1",
		User:          "local",
		Env:           "local",
		Tags:          []string{"local", "demo"},
		SSHChecks:     &on,
		NetworkChecks: &on,
	}
}

func Config() *config.Config {
	cfg := config.Default()
	cfg.Kube.Kubeconfigs = nil
	cfg.Kube.CacheTTL = 0
	cfg.Kube.RequestTimeout = config.Duration(2 * time.Second)
	cfg.SSHConfig = filepath.Join(os.TempDir(), "hop-demo-no-ssh-config")
	cfg.Search.MinScore = 0.1
	cfg.Workspaces = []config.Workspace{
		{Name: "acme", Context: "demo-prod", Env: "prod", Display: "acme/prod", OrgID: "acme"},
		{Name: "acme", Context: "demo-staging", Env: "staging", Display: "acme/staging", OrgID: "acme"},
	}
	cfg.Links = config.Links{
		Grafana: config.Grafana{
			URL:           "https://grafana.example.com",
			DashboardURL:  "https://grafana.example.com/d/k8s/pods?var-namespace={namespace}&var-pod={pod}",
			PodURL:        "https://grafana.example.com/d/k8s/pods?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-pod={pod}",
			LogsURL:       "https://grafana.example.com/explore?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-pod={pod}",
			AppLogsURL:    "https://grafana.example.com/d/app-logs/overview?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}",
			AppMetricsURL: "https://grafana.example.com/d/app-metrics/overview?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}",
		},
		Loki: config.Loki{
			URL:           "https://grafana.example.com",
			ExploreURL:    "https://grafana.example.com/explore?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-pod={pod}",
			Query:         `{namespace="{namespace}", pod="{pod}"}`,
			AppExploreURL: "https://grafana.example.com/explore?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}",
			AppQuery:      `{namespace="{namespace}", app=~"{app}"}`,
		},
		Mimir: config.Mimir{
			URL:           "https://grafana.example.com",
			ExploreURL:    "https://grafana.example.com/explore?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-pod={pod}",
			Query:         `sum(rate(container_cpu_usage_seconds_total{namespace="{namespace}", pod="{pod}"}[5m]))`,
			AppExploreURL: "https://grafana.example.com/explore?from={from_ms}&to={to_ms}&var-namespace={namespace}&var-app={app}",
			AppQuery:      `sum(rate(container_cpu_usage_seconds_total{namespace="{namespace}", app=~"{app}"}[5m]))`,
		},
	}
	off := false
	cfg.Servers = []config.ServerConfig{
		{Name: "prod-api-01", Connection: "prod-api-access", Host: "10.20.0.11", User: "deploy", Env: "prod", Tags: []string{"api", "web", "prod"}, SSHChecks: &off, NetworkChecks: &off},
		{Name: "prod-db-01", Host: "10.20.0.12", User: "dba", Env: "prod", Tags: []string{"db", "postgres", "prod"}, SSHChecks: &off, NetworkChecks: &off},
		{Name: "prod-worker-01", Host: "10.20.0.13", User: "deploy", Env: "prod", Tags: []string{"worker", "queue", "prod"}, SSHChecks: &off, NetworkChecks: &off},
		{Name: "staging-api-01", Host: "10.30.0.11", User: "deploy", Env: "staging", Tags: []string{"api", "web", "staging"}, SSHChecks: &off, NetworkChecks: &off},
		{Name: "staging-db-01", Host: "10.30.0.12", User: "dba", Env: "staging", Tags: []string{"db", "postgres", "staging"}, SSHChecks: &off, NetworkChecks: &off},
		{Name: "bastion-01", Connection: "prod-bastion", Host: "10.10.0.5", User: "ops", Env: "shared", Tags: []string{"bastion", "ssh", "shared"}, SSHChecks: &off, NetworkChecks: &off},
		localDemoServer(),
	}
	cfg.Apps = []config.AppConfig{
		{
			Name:           "checkout-api",
			Title:          "Checkout API",
			Description:    "Customer checkout API",
			Icon:           "🛒",
			Env:            "prod",
			Host:           "127.0.0.1",
			Port:           8080,
			Tags:           []string{"payments", "api", "critical"},
			VersionCommand: "echo 1.4.2",
			Servers:        []string{"prod-api-01", "prod-worker-01"},
			Kubernetes: []config.AppKubeTargetConfig{
				{Context: "demo-prod", Namespace: "checkout", Query: "checkout-api"},
				{Context: "demo-staging", Namespace: "checkout", Query: "checkout-api"},
			},
			Dependencies: []config.AppDependencyConfig{
				{Name: "orders-db", Type: "postgres", DSN: "postgres://checkout:demo@orders-db:5432/orders"},
				{Name: "checkout-cache", Type: "redis", DSN: "redis://checkout-cache:6379/0"},
			},
			Links: []config.AppLinkConfig{
				{Name: "ui", Kind: "ui", Icon: "🌐", URL: "http://{host}:{port}", Credentials: []config.AppCredentialConfig{
					{Name: "demo user", Kind: "username", Value: "demo@acme.test"},
					{Name: "password", Kind: "password", Value: "checkout-demo", Secret: true},
				}},
				{Name: "swagger", Kind: "swagger", Icon: "📘", URL: "http://{host}:{port}/swagger"},
				{Name: "repo", Kind: "repo", Icon: "🦊", URL: "https://gitlab.example.com/acme/checkout-api"},
			},
			Probes: []config.AppProbeConfig{
				{ID: "process", Title: "Process probe", Type: "command", Command: "echo checkout-api ready", Severity: "critical"},
				{ID: "config", Title: "Config probe", Type: "command", Command: "printf 'INFO config loaded\nINFO listening on :8080\n'", Severity: "warning"},
			},
		},
		{
			Name:           "ledger-worker",
			Title:          "Ledger worker",
			Description:    "Async ledger worker",
			Icon:           "⚙️",
			Env:            "prod",
			Host:           "127.0.0.1",
			Port:           9090,
			Tags:           []string{"ledger", "worker"},
			VersionCommand: "echo 2.1.0",
			Servers:        []string{"prod-worker-01"},
			Kubernetes: []config.AppKubeTargetConfig{
				{Context: "demo-prod", Namespace: "checkout", Query: "checkout-worker"},
			},
			Dependencies: []config.AppDependencyConfig{
				{Name: "ledger-db", Type: "postgres", DSN: "postgres://ledger:demo@ledger-db:5432/ledger"},
				{Name: "retry-queue", Type: "redis", DSN: "redis://retry-queue:6379/2"},
			},
			Links: []config.AppLinkConfig{
				{Name: "repo", Kind: "repo", Icon: "🦊", URL: "https://gitlab.example.com/acme/ledger-worker", Credentials: []config.AppCredentialConfig{
					{Name: "deploy token", Kind: "token", Value: "$(echo ledger-demo-token)", Secret: true},
				}},
			},
			Probes: []config.AppProbeConfig{
				{ID: "queue", Title: "Queue probe", Type: "command", Command: "echo ledger queue healthy", Severity: "critical"},
				{ID: "retry-budget", Title: "Retry budget", Type: "command", Command: "echo retries=2/10", Severity: "warning"},
			},
		},
		{
			Name:           "notifications",
			Title:          "Notifications",
			Description:    "Notification dispatcher",
			Icon:           "✉️",
			Env:            "staging",
			Host:           "127.0.0.1",
			Port:           8081,
			Tags:           []string{"messaging", "staging"},
			VersionCommand: "echo 0.9.3",
			Servers:        []string{"staging-api-01"},
			Kubernetes: []config.AppKubeTargetConfig{
				{Context: "demo-staging", Namespace: "checkout", Query: "notifications"},
			},
			Dependencies: []config.AppDependencyConfig{
				{Name: "smtp-relay", Type: "smtp", DSN: "smtp://mailhog:1025"},
			},
			Links: []config.AppLinkConfig{
				{Name: "ui", Kind: "ui", Icon: "🌐", URL: "http://{host}:{port}", Credentials: []config.AppCredentialConfig{
					{Name: "webhook token", Kind: "token", Value: "notify-demo-token", Secret: true},
				}},
				{Name: "repo", Kind: "repo", Icon: "🦊", URL: "https://gitlab.example.com/acme/notifications"},
			},
			Probes: []config.AppProbeConfig{
				{ID: "smtp", Title: "SMTP probe", Type: "command", Command: "echo smtp queue connected", Severity: "critical"},
			},
		},
	}
	cfg.Apps = append(cfg.Apps, demoPlatformApps()...)
	cfg.Shortcuts = []config.ShortcutConfig{
		{Name: "grafana", URL: "https://grafana.example.com", Keywords: []string{"metrics", "dashboards", "observability"}, Description: "Metrics and dashboards"},
		{Name: "gitlab", URL: "https://gitlab.example.com/acme", Keywords: []string{"git", "repos", "merge requests"}, Description: "Source code and merge requests"},
		{Name: "jira", URL: "https://jira.example.com", Keywords: []string{"tickets", "issues", "sprint"}, Description: "Issue tracker"},
		{Name: "runbooks", URL: "https://wiki.example.com/runbooks", Keywords: []string{"docs", "wiki", "on-call"}, Description: "On-call runbooks"},
		{Name: "status", URL: "https://status.example.com", Keywords: []string{"incidents", "status", "uptime"}, Description: "Service status"},
	}
	cfg.Aliases = []config.AliasConfig{
		{Name: "grafana-home", Icon: "📊", URL: "https://grafana.example.com", Keywords: []string{"metrics", "dashboards"}, Description: "Open the demo Grafana home"},
		{Name: "checkout-health", Icon: "✅", Command: "printf 'checkout api: healthy\n'", Keywords: []string{"health", "checkout"}, Description: "Check the checkout API locally"},
		{Name: "restart-checkout", Icon: "🛠", Command: "systemctl restart checkout-api", Server: "prod-api-01", Keywords: []string{"restart", "checkout"}, Description: "Restart checkout on prod-api-01", Confirm: true, Timeout: config.Duration(30 * time.Second)},
	}
	cfg.Sources = config.Sources{}
	cfg.Connections = []config.ConnectionConfig{
		{Name: "prod-bastion", Type: "ssh", Host: "10.10.0.5", User: "ops", Env: "shared", IdentityFile: "~/.ssh/id_ed25519"},
		{Name: "prod-api-access", Type: "ssh", SSH: "prod-api-01", Env: "prod", ProxyJump: "bastion-01", PasswordEnv: "PROD_SSH_PASSWORD"},
		{Name: "staging-access", Type: "ssh", Host: "10.30.0.11", User: "deploy", Env: "staging", TokenEnv: "HOP_STAGING_TOKEN", TokenField: "data.token"},
	}
	cfg.Git = config.Git{Roots: []string{"~/dev", "~/src"}, CloneRoot: "~/dev", MaxDepth: 3}
	cfg.Normalize()
	return cfg
}

func demoPlatformApps() []config.AppConfig {
	apps := []struct {
		Name        string
		Title       string
		Description string
		Icon        string
		Env         string
		Context     string
		Server      string
		Port        int
		Version     string
	}{
		{"auth-api", "Auth API", "Sessions, SSO and access tokens", "🔐", "prod", "demo-prod", "prod-api-01", 8101, "3.2.1"},
		{"inventory-api", "Inventory API", "Stock levels and reservations", "📦", "prod", "demo-prod", "prod-api-01", 8102, "1.9.7"},
		{"pricing-api", "Pricing API", "Price books and promotions", "🏷️", "prod", "demo-prod", "prod-api-01", 8103, "2.4.0"},
		{"search-api", "Search API", "Catalog and document search", "🔎", "prod", "demo-prod", "prod-worker-01", 8104, "5.1.2"},
		{"billing-worker", "Billing worker", "Invoice and payment reconciliation", "💳", "prod", "demo-prod", "prod-worker-01", 8105, "2.0.8"},
		{"email-worker", "Email worker", "Transactional email delivery", "📨", "prod", "demo-prod", "prod-worker-01", 8106, "1.3.4"},
		{"analytics-worker", "Analytics worker", "Event rollups and daily metrics", "📈", "prod", "demo-prod", "prod-worker-01", 8107, "0.8.6"},
		{"gateway", "API gateway", "Public edge routing and rate limits", "🚪", "prod", "demo-prod", "prod-api-01", 8108, "4.6.0"},
		{"recommendations", "Recommendations", "Personalized product suggestions", "✨", "staging", "demo-staging", "staging-api-01", 8109, "0.5.2"},
		{"audit-log", "Audit log", "Immutable security audit trail", "📝", "staging", "demo-staging", "staging-api-01", 8110, "1.1.0"},
	}
	out := make([]config.AppConfig, 0, len(apps))
	for _, item := range apps {
		out = append(out, config.AppConfig{
			Name:           item.Name,
			Title:          item.Title,
			Description:    item.Description,
			Icon:           item.Icon,
			Env:            item.Env,
			Host:           "127.0.0.1",
			Port:           item.Port,
			Tags:           []string{item.Env, "platform"},
			VersionCommand: "echo " + item.Version,
			Servers:        []string{item.Server},
			Kubernetes: []config.AppKubeTargetConfig{
				{Context: item.Context, Namespace: "checkout", Query: item.Name},
			},
			Links: []config.AppLinkConfig{
				{Name: "repo", Kind: "repo", Icon: "🦊", URL: "https://gitlab.example.com/acme/" + item.Name},
				{Name: "dashboard", Kind: "grafana", Icon: "📊", URL: "https://grafana.example.com/d/platform/" + item.Name},
			},
			Probes: []config.AppProbeConfig{
				{ID: "process", Title: "Process", Type: "command", Command: "echo " + item.Name + " ready", Severity: "critical"},
			},
		})
	}
	out[3].Probes = append(out[3].Probes, config.AppProbeConfig{
		ID: "index-lag", Title: "Index lag", Type: "command", Command: "exit 2", Severity: "warning",
	})
	out[9].Probes = append(out[9].Probes, config.AppProbeConfig{
		ID: "audit-sink", Title: "Audit sink", Type: "command", Command: "exit 1", Severity: "critical",
	})
	return out
}

// ConfigFor returns the demo config for a named hop context.
func ConfigFor(name string, opts Options) *config.Config {
	cfg := Config()
	if opts.Kubeconfig != "" {
		cfg.Kube.Kubeconfigs = []string{opts.Kubeconfig}
	}
	if name != "beta" {
		return cfg
	}

	off := false
	cfg.UI.Theme = "light"
	cfg.Workspaces = []config.Workspace{
		{Name: "beta", Context: "demo-prod", Env: "prod", Display: "beta/prod", OrgID: "beta"},
		{Name: "beta", Context: "demo-staging", Env: "staging", Display: "beta/staging", OrgID: "beta"},
	}
	cfg.Servers = []config.ServerConfig{
		{Name: "beta-edge-01", Host: "10.40.0.11", User: "deploy", Env: "beta", Tags: []string{"edge", "beta"}, SSHChecks: &off, NetworkChecks: &off},
		{Name: "beta-edge-02", Host: "10.40.0.12", User: "deploy", Env: "beta", Tags: []string{"edge", "beta"}, SSHChecks: &off, NetworkChecks: &off},
		localDemoServer(),
	}
	cfg.Shortcuts = []config.ShortcutConfig{
		{Name: "beta-status", URL: "https://status.example.com/beta", Keywords: []string{"status", "beta"}, Description: "Beta service status"},
		{Name: "beta-runbooks", URL: "https://wiki.example.com/beta", Keywords: []string{"docs", "beta"}, Description: "Beta on-call runbooks"},
	}
	cfg.Aliases = []config.AliasConfig{
		{Name: "beta-status", Icon: "📡", URL: "https://status.example.com/beta", Keywords: []string{"status", "beta"}, Description: "Open beta service status"},
		{Name: "beta-cache-flush", Icon: "🧹", Command: "printf 'beta cache flushed\n'", Keywords: []string{"cache", "flush", "beta"}, Description: "Flush the beta cache locally", Confirm: false},
	}
	cfg.Kube.ExcludeContexts = []string{"demo-prod"}
	cfg.Connections = []config.ConnectionConfig{
		{Name: "prod-bastion", Type: "ssh", Host: "10.10.0.5", User: "ops", Env: "shared", IdentityFile: "~/.ssh/id_ed25519"},
		{Name: "prod-api-access", Type: "ssh", SSH: "prod-api-01", Env: "prod", ProxyJump: "bastion-01", PasswordEnv: "PROD_SSH_PASSWORD"},
		{Name: "staging-access", Type: "ssh", Host: "10.30.0.11", User: "deploy", Env: "staging", TokenEnv: "HOP_STAGING_TOKEN", TokenField: "data.token"},
	}
	cfg.Git = config.Git{Roots: []string{"~/dev", "~/src"}, CloneRoot: "~/dev", MaxDepth: 3}
	cfg.Normalize()
	return cfg
}

func Logs(ref kube.PodRef) string {
	now := time.Now()
	lines := []string{
		fmt.Sprintf("%s INFO  %s starting request processing namespace=%s pod=%s", now.Add(-28*time.Second).Format(time.RFC3339), ref.Name, ref.Namespace, ref.Name),
		fmt.Sprintf("%s INFO  cache warmup complete entries=1842 duration=42ms", now.Add(-24*time.Second).Format(time.RFC3339)),
		fmt.Sprintf("%s INFO  GET /healthz status=200 latency=1.8ms", now.Add(-19*time.Second).Format(time.RFC3339)),
		fmt.Sprintf("%s WARN  downstream payments-api timeout after 900ms retry=1/2", now.Add(-13*time.Second).Format(time.RFC3339)),
		fmt.Sprintf("%s INFO  GET /v1/checkout status=200 latency=118ms trace=7f3c9a2e", now.Add(-8*time.Second).Format(time.RFC3339)),
		fmt.Sprintf("%s INFO  GET /v1/checkout status=200 latency=96ms trace=8b1d4c7f", now.Add(-4*time.Second).Format(time.RFC3339)),
		fmt.Sprintf("%s INFO  metrics flushed samples=212 queue_depth=0", now.Add(-1*time.Second).Format(time.RFC3339)),
	}
	return strings.Join(lines, "\n") + "\n"
}
