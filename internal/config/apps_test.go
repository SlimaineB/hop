package config

import (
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
    links:
      - name: UI
        kind: ui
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
	if len(app.Links) != 3 {
		t.Fatalf("links = %d, want 3: %+v", len(app.Links), app.Links)
	}
	if app.Links[0].Name != "UI" || app.Links[0].Kind != "ui" {
		t.Fatalf("first link = %+v", app.Links[0])
	}
	if app.Links[1].Name != "link" {
		t.Fatalf("unnamed link = %+v", app.Links[1])
	}
	if app.Links[2].Name != "ui-2" || app.Links[2].Kind != "swagger" {
		t.Fatalf("duplicate link = %+v", app.Links[2])
	}
	rendered := app.RenderedLinks()
	if rendered[0].URL != "http://127.0.0.1:8080" {
		t.Fatalf("rendered ui = %q", rendered[0].URL)
	}
	if rendered[2].URL != "http://127.0.0.1:8080/swagger" {
		t.Fatalf("rendered swagger = %q", rendered[2].URL)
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
