package config

import (
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestNormalizeAppsAndProbes(t *testing.T) {
	raw := `
apps:
  - name: Checkout
    tags: [api, prod]
    port: 8080
    log_path: /tmp/checkout.log
    probes:
      - id: queue
        type: command
        command: "systemctl is-active checkout"
      - type: tcp
        port: 5432
diagnostics:
  checks:
    - id: app-probe
      kinds: [applications]
      when:
        field: app.failed_probe_count
        op: eq
        value: 0
`
	var cfg Config
	if err := yaml.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Normalize()
	if len(cfg.Apps) != 1 {
		t.Fatalf("apps = %d, want 1", len(cfg.Apps))
	}
	app := cfg.Apps[0]
	if app.Host != "127.0.0.1" || app.Env != "prod" {
		t.Fatalf("app defaults = host %q env %q", app.Host, app.Env)
	}
	if app.LogPattern == "" || app.LogSince.Get() != 15*time.Minute {
		t.Fatalf("log defaults = pattern %q since %s", app.LogPattern, app.LogSince.Get())
	}
	if len(app.Probes) != 2 {
		t.Fatalf("probes = %d, want 2: %+v", len(app.Probes), app.Probes)
	}
	if app.Probes[0].ID != "queue" || app.Probes[0].Severity != "warning" {
		t.Fatalf("explicit probe = %+v", app.Probes[0])
	}
	if app.Probes[1].ID != "tcp" || app.Probes[1].Port != 5432 {
		t.Fatalf("inferred tcp probe = %+v", app.Probes[1])
	}
	if len(cfg.Diagnostics.Checks) != 1 || len(cfg.Diagnostics.Checks[0].Kinds) != 1 || cfg.Diagnostics.Checks[0].Kinds[0] != "app" {
		t.Fatalf("diagnostic kinds = %+v", cfg.Diagnostics.Checks)
	}
}

func TestNormalizeAppLinksAndVersion(t *testing.T) {
	raw := `
apps:
  - name: checkout
    host: 127.0.0.1
    port: 8080
    version_url: " http://127.0.0.1:8080/version "
    version_command: " checkout --version "
    commands:
      - name: " Restart worker "
        description: " Restart the worker process "
        command: " systemctl restart checkout-worker "
        confirm: true
        timeout: 30s
      - command: "echo fallback name"
      - name: restart worker
        command: "duplicate"
    links:
      - name: UI
        kind: ui
        icon: " http://cdn.example.com/{name}.svg "
        url: " http://{host}:{port} "
      - url: https://gitlab.example.com/acme/checkout
      - name: ui
        kind: swagger
        url: "http://{host}:{port}/swagger"
`
	var cfg Config
	if err := yaml.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Normalize()
	app := cfg.Apps[0]
	if app.VersionURL != "http://127.0.0.1:8080/version" {
		t.Fatalf("version_url = %q", app.VersionURL)
	}
	if app.VersionCommand != "checkout --version" {
		t.Fatalf("version_command = %q", app.VersionCommand)
	}
	if len(app.Commands) != 2 {
		t.Fatalf("commands = %+v", app.Commands)
	}
	if app.Commands[0].Name != "Restart worker" || app.Commands[0].Command != "systemctl restart checkout-worker" || !app.Commands[0].Confirm || app.Commands[0].Timeout.Get() != 30*time.Second {
		t.Fatalf("first command = %+v", app.Commands[0])
	}
	if app.Commands[1].Name != "Command 2" || app.Commands[1].Command != "echo fallback name" {
		t.Fatalf("fallback command = %+v", app.Commands[1])
	}
	if len(app.Links) != 3 {
		t.Fatalf("links = %d, want 3: %+v", len(app.Links), app.Links)
	}
	if app.Links[0].Name != "UI" || app.Links[0].Kind != "ui" || app.Links[0].Icon != "http://cdn.example.com/{name}.svg" {
		t.Fatalf("first link = %+v", app.Links[0])
	}
	if app.Links[1].Name != "link" {
		t.Fatalf("unnamed link = %+v", app.Links[1])
	}
	if app.Links[2].Name != "ui-2" || app.Links[2].Kind != "swagger" {
		t.Fatalf("duplicate link = %+v", app.Links[2])
	}
	rendered := app.RenderedLinks()
	if rendered[0].URL != "http://127.0.0.1:8080" || rendered[0].Icon != "http://cdn.example.com/checkout.svg" {
		t.Fatalf("rendered ui = %+v", rendered[0])
	}
	if rendered[2].URL != "http://127.0.0.1:8080/swagger" {
		t.Fatalf("rendered swagger = %q", rendered[2].URL)
	}
}

func TestDecodeAppCommandsFromVisualEditor(t *testing.T) {
	item := map[string]any{
		"name": "checkout",
		"commands": []any{
			map[string]any{
				"name":        "Restart worker",
				"description": "Restart the worker",
				"command":     "systemctl restart checkout-worker",
				"confirm":     true,
				"timeout":     "30s",
			},
		},
	}
	var app AppConfig
	if err := DecodeOptionValues(item, &app); err != nil {
		t.Fatal(err)
	}
	if len(app.Commands) != 1 {
		t.Fatalf("commands = %+v", app.Commands)
	}
	command := app.Commands[0]
	if command.Name != "Restart worker" || command.Command != "systemctl restart checkout-worker" || !command.Confirm || command.Timeout.Get() != 30*time.Second {
		t.Fatalf("command = %+v", command)
	}
}

func TestRenderedAppHostingLinks(t *testing.T) {
	app := AppConfig{
		Name: "checkout",
		Links: []AppLinkConfig{
			{Name: "vm", Kind: "server", Server: "prod-api-01"},
			{Name: "kube", Kind: "kubernetes", Context: "prod-eu", Namespace: "payments"},
		},
	}
	links := app.RenderedLinks()
	if len(links) != 2 {
		t.Fatalf("links = %+v", links)
	}
	if links[0].URL != "/server?name=prod-api-01" || links[0].Command != "hop server prod-api-01" {
		t.Fatalf("server link = %+v", links[0])
	}
	if links[1].URL != "/kubernetes?q=context%3Aprod-eu+namespace%3Apayments" {
		t.Fatalf("kube url = %q", links[1].URL)
	}
	if links[1].Command != "hop pod --context prod-eu --namespace payments" {
		t.Fatalf("kube command = %q", links[1].Command)
	}
}

func TestNormalizeAppLogsKeywordsAndDependencies(t *testing.T) {
	t.Setenv("ORDERS_DSN", "postgres://orders")
	raw := `
apps:
  - name: checkout
    log_path: /tmp/app.log
    log_paths: ["/tmp/worker.log", "/tmp/app.log"]
    log_keywords: ["connection refused", "OOM"]
    dependencies:
      - name: orders-db
        type: Postgres
        dsn_env: ORDERS_DSN
      - name: cache
        dsn: redis://cache:6379
      - name: orders-db
        type: postgres
        dsn: postgres://duplicate
`
	var cfg Config
	if err := yaml.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Normalize()
	app := cfg.Apps[0]
	if got := app.LogFiles(); len(got) != 2 || got[0] != "/tmp/app.log" || got[1] != "/tmp/worker.log" {
		t.Fatalf("log files = %+v", got)
	}
	pattern := app.LogPatternWithKeywords()
	for _, want := range []string{"error", "connection refused", "OOM"} {
		if !strings.Contains(pattern, want) {
			t.Fatalf("pattern %q missing %q", pattern, want)
		}
	}
	if len(app.Dependencies) != 2 {
		t.Fatalf("dependencies = %+v", app.Dependencies)
	}
	if app.Dependencies[0].Type != "postgres" {
		t.Fatalf("dependency type = %q", app.Dependencies[0].Type)
	}
	dsn, err := app.Dependencies[0].Resolve(t.Context())
	if err != nil || dsn != "postgres://orders" {
		t.Fatalf("resolve = %q, %v", dsn, err)
	}
	if app.Dependencies[1].Name != "cache" || app.Dependencies[1].Type != "cache" {
		t.Fatalf("dependency defaults = %+v", app.Dependencies[1])
	}
}

func TestNormalizeAppTargetsAndCredentials(t *testing.T) {
	t.Setenv("ADMIN_PASSWORD", "s3cret")
	raw := `
apps:
  - name: checkout
    servers: [prod-api-01, PROD-API-01, ""]
    kubernetes:
      - context: prod-eu
        namespace: payments
      - context: prod-eu
        namespace: payments
    links:
      - name: UI
        url: https://checkout.example.com
        credentials:
          - name: admin
            kind: Password
            value: env:ADMIN_PASSWORD
          - name: admin
            value: duplicate
      - name: primary-vm
        kind: server
        server: prod-api-02
      - name: canary
        kind: kubernetes
        context: prod-us
        namespace: checkout
`
	var cfg Config
	if err := yaml.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Normalize()
	app := cfg.Apps[0]
	if len(app.Servers) != 2 || app.Servers[0] != "prod-api-01" || app.Servers[1] != "prod-api-02" {
		t.Fatalf("servers = %+v", app.Servers)
	}
	if len(app.Kubernetes) != 2 {
		t.Fatalf("kubernetes = %+v", app.Kubernetes)
	}
	if app.Kubernetes[1].Context != "prod-us" || app.Kubernetes[1].Namespace != "checkout" {
		t.Fatalf("inferred kubernetes = %+v", app.Kubernetes[1])
	}
	creds := app.Links[0].Credentials
	if len(creds) != 2 {
		t.Fatalf("credentials = %+v", creds)
	}
	if creds[0].Name != "admin" || creds[0].Kind != "password" || creds[1].Name != "admin-2" {
		t.Fatalf("normalized credentials = %+v", creds)
	}
	value, err := creds[0].Resolve(t.Context())
	if err != nil || value != "s3cret" {
		t.Fatalf("resolve = %q, %v", value, err)
	}
	rendered := app.RenderedLinks()
	if len(rendered[0].Credentials) != 2 || rendered[0].Credentials[0].Name != "admin" {
		t.Fatalf("rendered credentials = %+v", rendered[0].Credentials)
	}
	if strings.Contains(strings.Join([]string{rendered[0].Credentials[0].Name, rendered[0].Credentials[0].Kind}, " "), "s3cret") {
		t.Fatal("rendered credentials leaked the secret value")
	}
}

func TestAppCredentialResolveValue(t *testing.T) {
	t.Setenv("APP_CREDENTIAL_TOKEN", "from-env")
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{name: "literal", value: "plain-secret", want: "plain-secret"},
		{name: "env", value: "env:APP_CREDENTIAL_TOKEN", want: "from-env"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (AppCredentialConfig{Value: tc.value}).Resolve(t.Context())
			if err != nil || got != tc.want {
				t.Fatalf("resolve = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestNormalizeAppComponents(t *testing.T) {
	raw := `
apps:
  - name: checkout
    host: 10.0.0.10
    log_pattern: 'boom'
    log_keywords: [timeout]
    log_since: 5m
    timeout: 2s
    components:
      - name: worker
        port: 9090
        log_path: /tmp/worker-*.log
        log_paths: [/tmp/worker.log]
        servers: [prod-worker-01]
        kubernetes:
          - context: prod-eu
            namespace: payments
        probes:
          - id: ready
            type: command
            command: echo ready
`
	var cfg Config
	if err := yaml.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Normalize()
	app := cfg.Apps[0]
	if len(app.Components) != 1 {
		t.Fatalf("components = %+v", app.Components)
	}
	component := app.Components[0]
	if component.Title != "worker" || component.Host != "10.0.0.10" || component.Port != 9090 {
		t.Fatalf("component = %+v", component)
	}
	if got := component.LogFiles(); len(got) != 2 || got[0] != "/tmp/worker-*.log" || got[1] != "/tmp/worker.log" {
		t.Fatalf("log files = %+v", got)
	}
	if component.LogPattern != "boom" || len(component.LogKeywords) != 1 || component.LogKeywords[0] != "timeout" {
		t.Fatalf("log defaults = %+v", component)
	}
	if component.LogSince.Get() != 5*time.Minute || component.Timeout.Get() != 2*time.Second {
		t.Fatalf("timeouts = %+v", component)
	}
	if len(component.Servers) != 1 || component.Servers[0] != "prod-worker-01" {
		t.Fatalf("servers = %+v", component.Servers)
	}
	if len(component.Kubernetes) != 1 || component.Kubernetes[0].Namespace != "payments" {
		t.Fatalf("kubernetes = %+v", component.Kubernetes)
	}
	if len(component.Probes) != 1 || component.Probes[0].ID != "ready" {
		t.Fatalf("probes = %+v", component.Probes)
	}
}
