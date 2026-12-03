// Package configrepo manages a hop configuration directory backed by Git.
package configrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/SlimaineB/hop/internal/config"
)

const configPathspec = ":(top,glob)*.y*ml"

// Status describes the Git state of a configuration directory.
type Status struct {
	Path     string `json:"path"`
	IsRepo   bool   `json:"is_repo"`
	Remote   string `json:"remote,omitempty"`
	Branch   string `json:"branch,omitempty"`
	Upstream string `json:"upstream,omitempty"`
	Dirty    bool   `json:"dirty"`
	Changes  int    `json:"changes"`
	Ahead    int    `json:"ahead"`
	Behind   int    `json:"behind"`
}

// Dir resolves configPath to the directory that contains the hop YAML files.
func Dir(configPath string) (string, error) {
	configPath = strings.TrimSpace(configPath)
	if configPath == "" {
		configPath = config.DefaultDir()
	}
	configPath = config.ExpandPath(configPath)
	info, err := os.Stat(configPath)
	if err == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("config Git requires a config directory, %s is a file", configPath)
		}
		return configPath, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("read config directory %s: %w", configPath, err)
	}
	if filepath.Ext(configPath) != "" {
		return "", fmt.Errorf("config Git requires a config directory, %s looks like a file", configPath)
	}
	return configPath, nil
}

// Status inspects the repository without contacting the remote.
func Inspect(ctx context.Context, configPath string) (Status, error) {
	dir, err := Dir(configPath)
	if err != nil {
		return Status{}, err
	}
	status := Status{Path: dir}
	if !isRepo(dir) {
		return status, nil
	}
	status.IsRepo = true
	if remote, err := runGit(ctx, dir, "remote", "get-url", "origin"); err == nil {
		status.Remote = remote
	}
	if branch, err := runGit(ctx, dir, "symbolic-ref", "--short", "HEAD"); err == nil {
		status.Branch = branch
	}
	if changes, err := runGit(ctx, dir, "status", "--porcelain", "--", configPathspec); err == nil {
		for _, line := range strings.Split(changes, "\n") {
			if strings.TrimSpace(line) != "" {
				status.Changes++
			}
		}
	}
	status.Dirty = status.Changes > 0
	if upstream, err := runGit(ctx, dir, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil {
		status.Upstream = upstream
		if counts, err := runGit(ctx, dir, "rev-list", "--left-right", "--count", upstream+"...HEAD"); err == nil {
			fields := strings.Fields(counts)
			if len(fields) == 2 {
				status.Behind, _ = strconv.Atoi(fields[0])
				status.Ahead, _ = strconv.Atoi(fields[1])
			}
		}
	}
	return status, nil
}

// Clone initializes configPath from a remote Git repository. The repository
// must keep its hop YAML files at the root of the worktree.
func Clone(ctx context.Context, configPath, remote, branch string) (Status, error) {
	if err := ensureGit(); err != nil {
		return Status{}, err
	}
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return Status{}, errors.New("repository URL is required")
	}
	if strings.HasPrefix(remote, "-") {
		return Status{}, errors.New("repository URL cannot start with '-'")
	}
	branch = strings.TrimSpace(branch)
	if branch != "" {
		if err := validateBranch(ctx, branch); err != nil {
			return Status{}, err
		}
	}
	dir, err := Dir(configPath)
	if err != nil {
		return Status{}, err
	}
	if isRepo(dir) {
		return Status{}, fmt.Errorf("%s is already a Git repository; use 'hop config git sync'", dir)
	}
	if hasConfigYAML(dir) {
		return Status{}, fmt.Errorf("%s already contains hop YAML; move it aside or use an empty config directory", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Status{}, fmt.Errorf("create config directory %s: %w", dir, err)
	}
	if _, err := runGit(ctx, dir, "init"); err != nil {
		return Status{}, err
	}
	if _, err := runGit(ctx, dir, "remote", "add", "origin", remote); err != nil {
		return Status{}, err
	}
	if branch == "" {
		branch, err = remoteHeadBranch(ctx, dir)
		if err != nil {
			return Status{}, err
		}
	}
	if _, err := runGit(ctx, dir, "fetch", "origin", branch); err != nil {
		return Status{}, err
	}
	upstream := "origin/" + branch
	if _, err := runGit(ctx, dir, "checkout", "-B", branch, upstream); err != nil {
		return Status{}, err
	}
	if _, err := runGit(ctx, dir, "branch", "--set-upstream-to="+upstream, branch); err != nil {
		return Status{}, err
	}
	return Inspect(ctx, dir)
}

// Pull fetches and rebases the local configuration on its upstream branch.
func Pull(ctx context.Context, configPath string) (Status, error) {
	status, err := Inspect(ctx, configPath)
	if err != nil {
		return Status{}, err
	}
	if !status.IsRepo {
		return Status{}, fmt.Errorf("%s is not a Git repository; run 'hop config git clone URL'", status.Path)
	}
	if status.Remote == "" {
		return Status{}, errors.New("config repository has no origin remote")
	}
	if _, err := runGit(ctx, status.Path, "fetch", "origin"); err != nil {
		return Status{}, err
	}
	if status.Upstream == "" {
		if status.Branch == "" {
			return Status{}, errors.New("config repository has no current branch")
		}
		upstream := "origin/" + status.Branch
		if _, err := runGit(ctx, status.Path, "branch", "--set-upstream-to="+upstream, status.Branch); err != nil {
			return Status{}, err
		}
	}
	if _, err := runGit(ctx, status.Path, "pull", "--rebase", "--autostash"); err != nil {
		return Status{}, err
	}
	return Inspect(ctx, status.Path)
}

// Push sends local configuration commits to the upstream branch.
func Push(ctx context.Context, configPath string) (Status, error) {
	status, err := Inspect(ctx, configPath)
	if err != nil {
		return Status{}, err
	}
	if !status.IsRepo {
		return Status{}, fmt.Errorf("%s is not a Git repository; run 'hop config git clone URL'", status.Path)
	}
	if status.Upstream == "" {
		if status.Remote == "" || status.Branch == "" {
			return Status{}, errors.New("config repository has no origin remote or current branch")
		}
		if _, err := runGit(ctx, status.Path, "push", "-u", "origin", status.Branch); err != nil {
			return Status{}, err
		}
	} else if _, err := runGit(ctx, status.Path, "push"); err != nil {
		return Status{}, err
	}
	return Inspect(ctx, status.Path)
}

// Sync commits local YAML changes when message is set, then pulls and pushes.
func Sync(ctx context.Context, configPath, message string) (Status, error) {
	status, err := Inspect(ctx, configPath)
	if err != nil {
		return Status{}, err
	}
	if !status.IsRepo {
		return Status{}, fmt.Errorf("%s is not a Git repository; run 'hop config git clone URL'", status.Path)
	}
	if status.Dirty {
		if strings.TrimSpace(message) == "" {
			return Status{}, errors.New("local config changes are not committed; pass -m/--message to commit and sync them")
		}
		if _, err := runGit(ctx, status.Path, "add", "-A", "--", configPathspec); err != nil {
			return Status{}, err
		}
		if _, err := runGit(ctx, status.Path, "commit", "-m", strings.TrimSpace(message), "--", configPathspec); err != nil {
			return Status{}, err
		}
	}
	if _, err := Pull(ctx, status.Path); err != nil {
		return Status{}, err
	}
	return Push(ctx, status.Path)
}

func isRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func hasConfigYAML(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".yaml", ".yml":
			return true
		}
	}
	return false
}

func remoteHeadBranch(ctx context.Context, dir string) (string, error) {
	output, err := runGit(ctx, dir, "ls-remote", "--symref", "origin", "HEAD")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[0] == "ref:" && strings.HasPrefix(fields[1], "refs/heads/") && fields[2] == "HEAD" {
			return strings.TrimPrefix(fields[1], "refs/heads/"), nil
		}
	}
	return "", errors.New("could not detect the repository default branch; pass --branch")
}

func validateBranch(ctx context.Context, branch string) error {
	cmd := exec.CommandContext(ctx, "git", "check-ref-format", "--branch", branch)
	if output, err := cmd.CombinedOutput(); err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("invalid branch %q: %s", branch, message)
	}
	return nil
}

func ensureGit() error {
	if _, err := exec.LookPath("git"); err != nil {
		return errors.New("git is required for config Git support")
	}
	return nil
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	if err := ensureGit(); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	output, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(output))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), text)
	}
	return text, nil
}
