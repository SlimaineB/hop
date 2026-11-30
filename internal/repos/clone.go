package repos

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Clone checks out remote into dest and remembers the mapping so later remote
// searches flag the project as already cloned.
func (s *Service) Clone(ctx context.Context, remote, dest string) error {
	remote = strings.TrimSpace(remote)
	dest = filepath.Clean(expandHome(strings.TrimSpace(dest)))
	if remote == "" {
		return errors.New("clone URL is required")
	}
	if dest == "" || dest == "." {
		return errors.New("destination is required")
	}
	if s.gitPath == "" {
		return errors.New("git is not installed")
	}
	if entries, err := os.ReadDir(dest); err == nil && len(entries) > 0 {
		return fmt.Errorf("destination %s already exists and is not empty", dest)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, s.gitPath, "clone", remote, dest)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		message := strings.TrimSpace(string(out))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("git clone: %s", message)
	}
	s.paths.Remember(remote, dest)
	return nil
}
