package repos

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/SlimaineB/hop/internal/cache"
)

func TestPathCachePersistsAndNormalizesRemotes(t *testing.T) {
	dir := t.TempDir()
	clone := filepath.Join(dir, "hop")
	if err := os.MkdirAll(clone, 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := cache.NewAt(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	cache := newPathCacheAt(store)
	cache.Remember("git@gitlab.com:group/hop.git", clone)

	if got := cache.Lookup("https://gitlab.com/group/hop.git"); got != clone {
		t.Fatalf("lookup = %q, want %q", got, clone)
	}

	reloaded := newPathCacheAt(store)
	if got := reloaded.Lookup("ssh://git@gitlab.com/group/hop.git"); got != clone {
		t.Fatalf("reloaded lookup = %q, want %q", got, clone)
	}

	missing := filepath.Join(dir, "missing")
	cache.Remember("https://gitlab.com/group/missing.git", missing)
	if got := cache.Lookup("https://gitlab.com/group/missing.git"); got != "" {
		t.Fatalf("missing lookup = %q, want empty", got)
	}
}
