package repos

import (
	"path/filepath"
	"testing"
)

func TestCloneDestinationPrefersCloneRoot(t *testing.T) {
	root := t.TempDir()
	got := CloneDestination(root, []string{"/scan"}, "group/project")
	want := filepath.Join(root, "group", "project")
	if got != want {
		t.Fatalf("destination = %q, want %q", got, want)
	}
	if got := CloneDestination("", []string{root}, "group/project"); got != want {
		t.Fatalf("root fallback = %q, want %q", got, want)
	}
}
