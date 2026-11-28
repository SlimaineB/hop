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
	if _, err := UpdateKubeExclude(path, []string{"prod-eu", "prod-us", "prod-eu"}); err != nil {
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

	if _, err := UpdateKubeExclude(path, nil); err != nil {
		t.Fatalf("clear: %v", err)
	}
	data, _ = os.ReadFile(path)
	if strings.Contains(string(data), "exclude_contexts") {
		t.Fatalf("exclude_contexts should be removed:\n%s", data)
	}
}
