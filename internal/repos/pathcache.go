package repos

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/SlimaineB/hop/internal/cache"
)

const repoPathCacheKey = "repo-paths"

// pathCache remembers which local checkout corresponds to a remote repository.
// It is persisted as JSON under the hop cache directory so remote project search
// can flag already-cloned repositories even when they live outside git.roots.
type pathCache struct {
	mu     sync.Mutex
	store  *cache.Store
	paths  map[string]string
	loaded bool
}

func newPathCache() *pathCache {
	store, err := cache.New()
	if err != nil {
		store = nil
	}
	return &pathCache{store: store, paths: map[string]string{}}
}

func newPathCacheAt(store *cache.Store) *pathCache {
	return &pathCache{store: store, paths: map[string]string{}}
}

func (c *pathCache) load() {
	if c == nil || c.loaded {
		return
	}
	c.loaded = true
	if c.store == nil {
		return
	}
	data := map[string]string{}
	if _, ok, err := c.store.Load(repoPathCacheKey, &data); err != nil || !ok {
		return
	}
	for raw, path := range data {
		key := repoIdentity(raw)
		path = strings.TrimSpace(path)
		if key == "" || path == "" {
			continue
		}
		c.paths[key] = filepath.Clean(expandHome(path))
	}
}

func (c *pathCache) Remember(remote, path string) {
	if c == nil {
		return
	}
	key := repoIdentity(remote)
	path = filepath.Clean(expandHome(strings.TrimSpace(path)))
	if key == "" || path == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	if c.paths[key] == path {
		return
	}
	c.paths[key] = path
	c.saveLocked()
}

func (c *pathCache) Lookup(remote string) string {
	if c == nil {
		return ""
	}
	key := repoIdentity(remote)
	if key == "" {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	path := c.paths[key]
	if path == "" || !isDir(path) {
		return ""
	}
	return path
}

func (c *pathCache) Merge(repos []Repo) {
	if c == nil || len(repos) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	changed := false
	for _, repo := range repos {
		remote := repo.Remote
		if remote == "" {
			remote = repo.WebURL
		}
		key := repoIdentity(remote)
		path := filepath.Clean(repo.Path)
		if key == "" || path == "" || c.paths[key] == path {
			continue
		}
		c.paths[key] = path
		changed = true
	}
	if changed {
		c.saveLocked()
	}
}

// All returns the known remote-to-local mappings whose checkout still exists.
func (c *pathCache) All() map[string]string {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.load()
	out := make(map[string]string, len(c.paths))
	for key, path := range c.paths {
		if isDir(path) {
			out[key] = path
		}
	}
	return out
}

func (c *pathCache) saveLocked() {
	if c.store == nil {
		return
	}
	data := make(map[string]string, len(c.paths))
	for key, path := range c.paths {
		data[key] = path
	}
	_ = c.store.Save(repoPathCacheKey, data)
}

func repoIdentity(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if host, path, _, ok := parseRemote(raw); ok {
		return strings.ToLower(host + "/" + path)
	}
	value := strings.Trim(strings.TrimSuffix(raw, ".git"), "/")
	return strings.ToLower(value)
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func expandHome(path string) string {
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}
