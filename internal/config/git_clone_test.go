package config

import (
	"path/filepath"
	"testing"
)

func TestSetGitCloneRootRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if _, err := SetGitCloneRoot(path, "~/code"); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Git.CloneRoot != ExpandPath("~/code") {
		t.Fatalf("clone root = %q", cfg.Git.CloneRoot)
	}
	if _, err := SetGitCloneRoot(path, ""); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Git.CloneRoot != "" {
		t.Fatalf("clone root after clear = %q", cfg.Git.CloneRoot)
	}
}
