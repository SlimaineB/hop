package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMatchAliasesRanksCommandsAndLinks(t *testing.T) {
	aliases := []AliasConfig{
		{Name: "grafana", URL: "https://grafana.example.com", Keywords: []string{"metrics", "dashboards"}},
		{Name: "restart-api", Command: "systemctl restart checkout-api", Keywords: []string{"restart"}, Description: "Restart checkout"},
		{Name: "broken", URL: "javascript:alert(1)"},
	}
	hits := MatchAliases(aliases, []string{"restart"})
	if len(hits) != 1 || hits[0].Alias.Name != "restart-api" {
		t.Fatalf("hits = %+v", hits)
	}
	hits = MatchAliases(aliases, []string{"grafana"})
	if len(hits) != 1 || hits[0].Alias.Kind() != "link" {
		t.Fatalf("hits = %+v", hits)
	}
}

func TestNormalizeAliasesDeduplicatesAndDefaultsTimeout(t *testing.T) {
	cfg := Default()
	cfg.Aliases = []AliasConfig{
		{Name: " Restart API ", Icon: " 🛠 ", Command: " systemctl restart api ", Keywords: []string{"restart, api", "api"}},
		{Name: "restart api", Command: "ignored"},
		{Name: "", URL: "https://example.com"},
		{Name: "docs", URL: " https://example.com/docs "},
	}
	cfg.Normalize()
	if len(cfg.Aliases) != 2 {
		t.Fatalf("aliases = %+v", cfg.Aliases)
	}
	if cfg.Aliases[0].Name != "Restart API" || cfg.Aliases[0].Icon != "🛠" || cfg.Aliases[0].Command != "systemctl restart api" {
		t.Fatalf("alias = %+v", cfg.Aliases[0])
	}
	if cfg.Aliases[0].Timeout.Get() != defaultAliasTimeout {
		t.Fatalf("timeout = %s", cfg.Aliases[0].Timeout.Get())
	}
	if cfg.Aliases[1].Timeout.Get() != 0 {
		t.Fatalf("link timeout = %s", cfg.Aliases[1].Timeout.Get())
	}
}

func TestUpsertAndRemoveAlias(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("ui:\n  bind: 127.0.0.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	entry := AliasConfig{
		Name:        "grafana",
		Icon:        "📊",
		URL:         "https://grafana.example.com",
		Keywords:    []string{"metrics"},
		Description: "Metrics",
	}
	if _, err := UpsertAlias(path, entry); err != nil {
		t.Fatal(err)
	}
	entry.Name = "restart-api"
	entry.URL = ""
	entry.Command = "systemctl restart api"
	entry.Timeout = Duration(30 * time.Second)
	if _, err := UpsertAlias(path, entry); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Aliases) != 2 {
		t.Fatalf("aliases = %+v", cfg.Aliases)
	}
	if cfg.Aliases[1].Kind() != "command" || cfg.Aliases[1].Timeout.Get() != 30*time.Second {
		t.Fatalf("alias = %+v", cfg.Aliases[1])
	}
	if _, err := UpsertAlias(path, AliasConfig{Name: "ambiguous", URL: "https://example.com", Command: "true"}); err == nil {
		t.Fatal("ambiguous alias was accepted")
	}
	if _, err := RemoveAlias(path, "grafana"); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Aliases) != 1 || cfg.Aliases[0].Name != "restart-api" {
		t.Fatalf("aliases = %+v", cfg.Aliases)
	}
}

func TestSaveOptionItemAlias(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	_, err := SaveOptionItem(path, "aliases", map[string]any{
		"name":     "restart-api",
		"icon":     "🛠",
		"command":  "systemctl restart api",
		"keywords": []string{"restart", "api"},
		"server":   "prod-api-01",
		"confirm":  true,
		"timeout":  "30s",
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Aliases) != 1 {
		t.Fatalf("aliases = %+v", cfg.Aliases)
	}
	alias := cfg.Aliases[0]
	if alias.Kind() != "command" || alias.Icon != "🛠" || alias.Timeout.Get().String() != "30s" || !alias.Confirm || alias.Server != "prod-api-01" {
		t.Fatalf("alias = %+v", alias)
	}
	if _, err := DeleteOptionItem(path, "aliases", "restart-api"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	cfg, _, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Aliases) != 0 {
		t.Fatalf("aliases after delete = %+v", cfg.Aliases)
	}
}

func TestAliasConfigDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "aliases.yaml"), []byte("aliases:\n  - name: grafana\n    url: https://grafana.example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Aliases) != 1 || cfg.Aliases[0].Name != "grafana" {
		t.Fatalf("aliases = %+v", cfg.Aliases)
	}
	if _, err := UpsertAlias(dir, AliasConfig{Name: "restart-api", Command: "true"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "aliases.yaml")); err != nil {
		t.Fatalf("aliases.yaml missing: %v", err)
	}
	cfg, _, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Aliases) != 2 {
		t.Fatalf("aliases after upsert = %+v", cfg.Aliases)
	}
}
