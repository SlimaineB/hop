package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadImportsLegacyPackageRegistries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := `packages:
  registries:
    - name: artifactory
      type: artifactory
      host: artifactory.example.com
      username: deploy
      images:
        - artifactory.example.com/legacy/api:4.5.6
    - name: docker
      type: docker
      host: registry.example.com
  images:
    - artifactory.example.com/team/api:1.2.3
container_registries:
  - name: ghcr
    type: ghcr
    host: ghcr.example.com
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.ContainerRegistries) != 3 {
		t.Fatalf("registries = %+v", cfg.ContainerRegistries)
	}
	if len(cfg.Packages.Registries) != 0 {
		t.Fatalf("legacy registries were not cleared: %+v", cfg.Packages.Registries)
	}
	byName := map[string]RegistryConfig{}
	for _, registry := range cfg.ContainerRegistries {
		byName[registry.Name] = registry
	}
	if byName["artifactory"].Host != "artifactory.example.com" || byName["artifactory"].Username != "deploy" {
		t.Fatalf("artifactory = %+v", byName["artifactory"])
	}
	if len(byName["artifactory"].Images) != 1 || byName["artifactory"].Images[0] != "artifactory.example.com/legacy/api:4.5.6" {
		t.Fatalf("artifactory images = %+v", byName["artifactory"].Images)
	}
	if byName["docker"].Host != "registry.example.com" {
		t.Fatalf("docker = %+v", byName["docker"])
	}
	if len(cfg.Packages.Images) != 1 {
		t.Fatalf("images = %+v", cfg.Packages.Images)
	}
}

func TestLoadDeduplicatesLegacyRegistries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := `packages:
  registries:
    - name: ghcr
      type: ghcr
      host: ghcr.example.com
container_registries:
  - name: ghcr
    type: ghcr
    host: ghcr.example.com
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.ContainerRegistries) != 1 {
		t.Fatalf("registries = %+v", cfg.ContainerRegistries)
	}
}
