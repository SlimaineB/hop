package config

import (
	"path/filepath"
	"testing"
	"time"
)

func TestNormalizeFiles(t *testing.T) {
	home := ExpandPath("~")
	cfg := &Config{Files: Files{Sources: []FileSourceConfig{
		{Name: "work", Type: "fs", Root: "~/src"},
		{Name: "work", Type: "local", Root: "."},
		{Name: "logs", Type: "ssh", Server: "prod-api-01", Root: "/var/log/"},
		{Name: "bad", Type: "ftp"},
	}}}
	cfg.Normalize()
	if cfg.Files.Timeout.Get() != 8*time.Second {
		t.Fatalf("timeout = %s", cfg.Files.Timeout)
	}
	if len(cfg.Files.Sources) != 3 {
		t.Fatalf("sources = %+v", cfg.Files.Sources)
	}
	if cfg.Files.Sources[0].Type != "local" || cfg.Files.Sources[0].Root != filepath.Join(home, "src") {
		t.Fatalf("local source = %+v", cfg.Files.Sources[0])
	}
	if cfg.Files.Sources[1].Name != "work-2" {
		t.Fatalf("duplicate name = %q", cfg.Files.Sources[1].Name)
	}
	if cfg.Files.Sources[2].Type != "scp" || cfg.Files.Sources[2].Root != "/var/log" {
		t.Fatalf("scp source = %+v", cfg.Files.Sources[2])
	}
}

func TestNormalizeFilesDefaultsToLocal(t *testing.T) {
	cfg := &Config{}
	cfg.Normalize()
	if len(cfg.Files.Sources) != 1 {
		t.Fatalf("sources = %+v", cfg.Files.Sources)
	}
	source := cfg.Files.Sources[0]
	if source.Name != "local" || source.Type != "local" || source.Root != "." {
		t.Fatalf("default source = %+v", source)
	}
}
