package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveOptionItemServerUpdateAndDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if _, err := SaveOptionItem(path, "servers", map[string]any{
		"name":            "db01",
		"host":            "10.0.0.12",
		"user":            "deploy",
		"port":            22,
		"disable_metrics": true,
		"tags":            []string{"db", "prod"},
	}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Servers) != 1 {
		t.Fatalf("servers = %+v", cfg.Servers)
	}
	server := cfg.Servers[0]
	if server.Name != "db01" || server.Host != "10.0.0.12" || !server.DisableMetrics {
		t.Fatalf("server = %+v", server)
	}
	if len(server.Tags) != 2 {
		t.Fatalf("tags = %v", server.Tags)
	}

	if _, err := SaveOptionItem(path, "servers", map[string]any{
		"name":            "db01",
		"host":            "10.0.0.13",
		"disable_metrics": false,
	}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Servers) != 1 || cfg.Servers[0].Host != "10.0.0.13" || cfg.Servers[0].DisableMetrics {
		t.Fatalf("updated server = %+v", cfg.Servers)
	}

	if _, err := DeleteOptionItem(path, "servers", "db01"); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Servers) != 0 {
		t.Fatalf("servers after delete = %+v", cfg.Servers)
	}
}

func TestSaveOptionItemPresetProvider(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	section := OptionSections()
	var values map[string]any
	for _, item := range section {
		if item.ID != "providers" || len(item.Presets) == 0 {
			continue
		}
		values = item.Presets[0].Values
	}
	if values == nil {
		t.Fatal("GitLab preset missing")
	}
	if _, err := SaveOptionItem(path, "providers", values); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	provider, ok := cfg.Providers["gitlab"]
	if !ok || provider.Type != "gitlab" || provider.TokenEnv != "GITLAB_TOKEN" {
		t.Fatalf("provider = %+v", cfg.Providers)
	}
}

func TestSaveOptionItemLogin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if _, err := SaveOptionItem(path, "login", map[string]any{
		"name":        "gitlab",
		"title":       "GitLab",
		"command":     "glab auth login",
		"description": "GitLab SSO",
		"tags":        []string{"git", "sso"},
	}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Login.Services) != 1 {
		t.Fatalf("login services = %+v", cfg.Login.Services)
	}
	service := cfg.Login.Services[0]
	if service.Name != "gitlab" || service.Command != "glab auth login" || len(service.Tags) != 2 {
		t.Fatalf("service = %+v", service)
	}
	views, err := LoadOptionSections(path)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, view := range views {
		if view.ID == "login" && len(view.Items) == 1 && view.Items[0].Name == "gitlab" {
			found = true
		}
	}
	if !found {
		t.Fatal("login section missing from shared option schema")
	}
	if _, err := DeleteOptionItem(path, "login", "gitlab"); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Login.Services) != 0 {
		t.Fatalf("login services after delete = %+v", cfg.Login.Services)
	}
}

func TestSaveOptionItemGitRepoAndPackageImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveOptionItem(path, "git_repos", map[string]any{"name": repo}); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveOptionItem(path, "packages_images", map[string]any{"name": "ghcr.io/acme/api"}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Git.Repos) != 1 || cfg.Git.Repos[0] != repo {
		t.Fatalf("git repos = %+v", cfg.Git.Repos)
	}
	if len(cfg.Packages.Images) != 1 || cfg.Packages.Images[0] != "ghcr.io/acme/api" {
		t.Fatalf("package images = %+v", cfg.Packages.Images)
	}
	views, err := LoadOptionSections(path)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, view := range views {
		if view.ID == "git_repos" || view.ID == "packages_images" {
			found[view.ID] = len(view.Items) == 1
		}
	}
	if !found["git_repos"] || !found["packages_images"] {
		t.Fatalf("new sections missing from shared option schema: %+v", found)
	}
	if _, err := DeleteOptionItem(path, "git_repos", repo); err != nil {
		t.Fatal(err)
	}
	if _, err := DeleteOptionItem(path, "packages_images", "ghcr.io/acme/api"); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Git.Repos) != 0 || len(cfg.Packages.Images) != 0 {
		t.Fatalf("after delete repos=%+v images=%+v", cfg.Git.Repos, cfg.Packages.Images)
	}
}

func TestSaveOptionItemS3Env(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if _, err := SaveOptionItem(path, "s3_sources", map[string]any{
		"name":    "acme",
		"profile": "acme/team/shared",
		"env":     "STAGING",
	}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.S3.Sources) != 1 {
		t.Fatalf("sources = %+v", cfg.S3.Sources)
	}
	source := cfg.S3.Sources[0]
	if source.Name != "acme" || source.Profile != "acme/team/shared" || source.Env != "staging" {
		t.Fatalf("source = %+v", source)
	}
}
