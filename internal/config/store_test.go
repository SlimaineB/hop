package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfigDirectoryMergesFragments(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "kubernetes.yaml"), []byte("kube:\n  concurrency: 4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vm.yaml"), []byte("servers:\n  - name: db01\n    host: 10.0.0.10\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("ui:\n  theme: light\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, path, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if path != dir {
		t.Fatalf("path = %q, want %q", path, dir)
	}
	if cfg.Kube.Concurrency != 4 || cfg.UI.Theme != "light" {
		t.Fatalf("config = %+v", cfg)
	}
	if len(cfg.Servers) != 1 || cfg.Servers[0].Name != "db01" {
		t.Fatalf("servers = %+v", cfg.Servers)
	}
}

func TestLoadConfigDirectoryRejectsDuplicateKey(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.yaml"), []byte("ui:\n  theme: dark\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.yaml"), []byte("ui:\n  theme: light\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(dir); err == nil {
		t.Fatal("expected duplicate key error")
	}
}

func TestUpsertServerSplitsLegacyConfig(t *testing.T) {
	dir := t.TempDir()
	legacy := "kube:\n  concurrency: 3\nui:\n  theme: dark\n"
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := UpsertServer(dir, ServerConfig{Name: "db01", SSH: "db01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "kubernetes.yaml")); err != nil {
		t.Fatalf("kubernetes.yaml: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vm.yaml")); err != nil {
		t.Fatalf("vm.yaml: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "kube:") || strings.Contains(string(data), "servers:") {
		t.Fatalf("legacy keys were not moved:\n%s", data)
	}
	cfg, _, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Kube.Concurrency != 3 || len(cfg.Servers) != 1 || cfg.Servers[0].Name != "db01" {
		t.Fatalf("config = %+v servers=%+v", cfg, cfg.Servers)
	}
}

func TestInitDirCreatesSplitConfig(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "context")
	created, err := InitDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if created != dir {
		t.Fatalf("created = %q", created)
	}
	for _, name := range []string{"config.yaml", "kubernetes.yaml", "vm.yaml", "apps.yaml", "files.yaml", "s3.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	cfg, _, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Kube.Concurrency != 12 || cfg.Files.Timeout.Get() == 0 {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestWriteConfigDataDistributesAndRemovesStaleFragments(t *testing.T) {
	dir := t.TempDir()
	custom := filepath.Join(dir, "notes.yaml")
	if err := os.WriteFile(custom, []byte("owner: platform\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	data := []byte("kube:\n  concurrency: 7\nservers:\n  - name: db01\ncontainer_registries:\n  - name: ghcr\n    host: ghcr.io\n")
	if err := WriteConfigData(dir, data); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vm.yaml")); err != nil {
		t.Fatalf("vm.yaml: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "container_registries.yaml")); err != nil {
		t.Fatalf("container_registries.yaml: %v", err)
	}
	merged, exists, err := ReadConfigData(dir)
	if err != nil || !exists {
		t.Fatalf("read = %v exists=%v", err, exists)
	}
	if !strings.Contains(string(merged), "db01") || !strings.Contains(string(merged), "concurrency: 7") || !strings.Contains(string(merged), "ghcr.io") {
		t.Fatalf("merged:\n%s", merged)
	}
	if err := WriteConfigData(dir, []byte("kube:\n  concurrency: 8\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vm.yaml")); !os.IsNotExist(err) {
		t.Fatalf("stale vm.yaml still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "container_registries.yaml")); !os.IsNotExist(err) {
		t.Fatalf("stale container_registries.yaml still exists: %v", err)
	}
	if data, err := os.ReadFile(custom); err != nil || !strings.Contains(string(data), "platform") {
		t.Fatalf("custom yaml should be preserved: %v %s", err, data)
	}
}
