package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAddGitPathKeepsExistingConfig(t *testing.T) {
	repo := t.TempDir()
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := writeTestConfig(t, "features:\n  disabled:\n    - pods\n")

	if _, err := AddGitPath(path, repo, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, needle := range []string{"features:", "disabled:", "git:", "repos:", repo} {
		if !strings.Contains(text, needle) {
			t.Fatalf("config missing %q:\n%s", needle, text)
		}
	}

	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Git.Repos) != 1 || cfg.Git.Repos[0] != repo {
		t.Fatalf("repos = %+v", cfg.Git.Repos)
	}

	if _, err := AddGitPath(path, repo, false); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Git.Repos) != 1 {
		t.Fatalf("duplicate repo added: %+v", cfg.Git.Repos)
	}
}

func TestAddGitRootAndRemove(t *testing.T) {
	root := t.TempDir()
	path := writeTestConfig(t, "")

	if _, err := AddGitPath(path, root, true); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Git.Roots) != 1 || cfg.Git.Roots[0] != root {
		t.Fatalf("roots = %+v", cfg.Git.Roots)
	}

	if _, err := RemoveGitPath(path, root, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "roots:") || strings.Contains(string(data), "git:") {
		t.Fatalf("empty git section was not removed:\n%s", data)
	}
}

func TestAddGitPathRejectsNonRepository(t *testing.T) {
	dir := t.TempDir()
	path := writeTestConfig(t, "")
	if _, err := AddGitPath(path, dir, false); err == nil {
		t.Fatal("expected an error for a directory without .git")
	}
}

func TestAddPackageImageAndRemove(t *testing.T) {
	path := writeTestConfig(t, "container_registries:\n  - name: ghcr\n    host: ghcr.io\n")
	if _, err := AddPackageImage(path, "ghcr.io/acme/app:latest"); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Packages.Images) != 1 || cfg.Packages.Images[0] != "ghcr.io/acme/app:latest" {
		t.Fatalf("images = %+v", cfg.Packages.Images)
	}
	if len(cfg.ContainerRegistries) != 1 {
		t.Fatalf("registries lost: %+v", cfg.ContainerRegistries)
	}
	if _, err := RemovePackageImage(path, "ghcr.io/acme/app:latest"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "images:") {
		t.Fatalf("empty images list was not removed:\n%s", data)
	}
	if !strings.Contains(string(data), "container_registries:") {
		t.Fatalf("registries were removed:\n%s", data)
	}
}

func TestRemoveGitPathResolvesSymlinks(t *testing.T) {
	real := t.TempDir()
	if err := os.Mkdir(filepath.Join(real, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "repo-link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	path := writeTestConfig(t, "")
	if _, err := AddGitPath(path, real, false); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveGitPath(path, link, false); err != nil {
		t.Fatalf("remove through symlink: %v", err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Git.Repos) != 0 {
		t.Fatalf("repos = %+v", cfg.Git.Repos)
	}
}
