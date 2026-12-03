package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExpandLogFilesGlobNewestFirst(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "app-1.log")
	newPath := filepath.Join(dir, "app-2.log")
	if err := os.WriteFile(oldPath, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := os.Chtimes(oldPath, now.Add(-time.Hour), now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(newPath, now, now); err != nil {
		t.Fatal(err)
	}
	files, err := ExpandLogFiles([]string{filepath.Join(dir, "*.log")})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0] != newPath || files[1] != oldPath {
		t.Fatalf("files = %+v", files)
	}
}

func TestExpandLogFilesKeepsLiteralPath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.log")
	files, err := ExpandLogFiles([]string{missing})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0] != missing {
		t.Fatalf("files = %+v", files)
	}
}

func TestExpandLogFilesRejectsInvalidGlob(t *testing.T) {
	if _, err := ExpandLogFiles([]string{"/tmp/["}); err == nil {
		t.Fatal("expected invalid glob error")
	}
}
