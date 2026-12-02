package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestUpdateKubeExcludePreservesDocument(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	original := `# keep this comment
kube:
  kubeconfigs: [~/.kube/config]
  environments: [dev, prod]
servers:
  - name: web
`
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateKubeContexts(path, []string{"prod-eu", "prod-us", "prod-eu"}, map[string]string{
		"dev-eu": " dev ",
		"":       "ignored",
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "# keep this comment") {
		t.Fatalf("comment lost:\n%s", text)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(cfg.Kube.ExcludeContexts) != 2 || cfg.Kube.ExcludeContexts[0] != "prod-eu" || cfg.Kube.ExcludeContexts[1] != "prod-us" {
		t.Fatalf("exclude = %v", cfg.Kube.ExcludeContexts)
	}
	if len(cfg.Kube.Environments) != 2 || len(cfg.Servers) != 1 {
		t.Fatalf("document not preserved: %+v", cfg)
	}
	if len(cfg.Kube.ContextEnv) != 1 || cfg.Kube.ContextEnv["dev-eu"] != "dev" {
		t.Fatalf("context env = %v", cfg.Kube.ContextEnv)
	}

	if _, err := UpdateKubeContexts(path, nil, nil); err != nil {
		t.Fatalf("clear: %v", err)
	}
	data, _ = os.ReadFile(path)
	if strings.Contains(string(data), "exclude_contexts") {
		t.Fatalf("exclude_contexts should be removed:\n%s", data)
	}
	if strings.Contains(string(data), "context_env") {
		t.Fatalf("context_env should be removed:\n%s", data)
	}
}

func TestResolveExplicitContextEnvironmentOverridesWorkspace(t *testing.T) {
	cfg := Default()
	cfg.Workspaces = []Workspace{{Name: "prod", Context: "*prod*", Env: "prod", Display: "Production"}}
	cfg.Kube.ContextEnv = map[string]string{"prod-eu": "staging"}

	resolved := cfg.Resolve("prod-eu", "c1")
	if resolved.Env != "staging" {
		t.Fatalf("env = %q, want explicit staging", resolved.Env)
	}
	if resolved.Display != "Production" {
		t.Fatalf("workspace display should still apply: %+v", resolved)
	}
	if got := cfg.Resolve("prod-us", "c1").Env; got != "prod" {
		t.Fatalf("non-overridden env = %q, want workspace prod", got)
	}
}
