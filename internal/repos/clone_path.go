package repos

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/SlimaineB/hop/internal/config"
)

// CloneDestination returns the local directory where a remote project is
// cloned. An explicit clone_root wins; otherwise the first git root is used and
// finally ~/dev. The project path is appended to the base directory.
func CloneDestination(cloneRoot string, roots []string, pathWithNamespace string) string {
	base := strings.TrimSpace(cloneRoot)
	if base == "" && len(roots) > 0 {
		base = strings.TrimSpace(roots[0])
	}
	if base == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			base = filepath.Join(home, "dev")
		}
	}
	if base != "" {
		base = config.ExpandPath(base)
	}
	path := filepath.FromSlash(strings.Trim(strings.TrimSpace(pathWithNamespace), "/"))
	if base == "" {
		return path
	}
	return filepath.Join(base, path)
}
