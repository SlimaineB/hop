package files

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func TestFormatSize(t *testing.T) {
	cases := map[int64]string{
		0:       "-",
		12:      "12 B",
		1024:    "1.0 KiB",
		1536:    "1.5 KiB",
		1 << 20: "1.0 MiB",
	}
	for size, want := range cases {
		if got := FormatSize(size); got != want {
			t.Fatalf("FormatSize(%d) = %q, want %q", size, got, want)
		}
	}
}

func TestLocalSourceAndCopy(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	source := NewLocal("work", dir)
	entries, err := source.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "hello.txt" || entries[0].IsDir {
		t.Fatalf("entries = %+v", entries)
	}
	entry, err := source.Stat(context.Background(), "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Size != 5 {
		t.Fatalf("size = %d", entry.Size)
	}

	other := t.TempDir()
	cfg := &config.Config{Files: config.Files{Sources: []config.FileSourceConfig{
		{Name: "work", Type: "local", Root: dir},
		{Name: "out", Type: "local", Root: other},
	}}}
	cfg.Normalize()
	service, err := NewFiles(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	written, err := service.Copy(context.Background(), "work:hello.txt", "out:copied.txt")
	if err != nil {
		t.Fatal(err)
	}
	if written != 5 {
		t.Fatalf("written = %d", written)
	}
	data, err := os.ReadFile(filepath.Join(other, "copied.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello" {
		t.Fatalf("copied data = %q", data)
	}
}

func TestResolveAndListAll(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	if err := os.WriteFile(filepath.Join(first, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(second, "b.txt"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Files: config.Files{Sources: []config.FileSourceConfig{
		{Name: "first", Type: "local", Root: first},
		{Name: "second", Type: "local", Root: second},
	}}}
	cfg.Normalize()
	service, err := NewFiles(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	entries, errs := service.ListAll(context.Background())
	if len(errs) != 0 {
		t.Fatalf("errors = %v", errs)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	source, rel, err := service.Resolve("first:a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if source.Name() != "first" || rel != "a.txt" {
		t.Fatalf("resolve = %s %q", source.Name(), rel)
	}
	if _, _, err := service.Resolve("missing:x"); err == nil {
		t.Fatal("expected unknown source error")
	}
}

func TestRemoteQuote(t *testing.T) {
	cases := map[string]string{
		"~":           "$HOME",
		"~/logs":      "$HOME/logs",
		"~/my logs":   "$HOME/'my logs'",
		"/var/log":    "/var/log",
		"/var/my log": "'/var/my log'",
	}
	for value, want := range cases {
		if got := remoteQuote(value); got != want {
			t.Fatalf("remoteQuote(%q) = %q, want %q", value, got, want)
		}
	}
}
