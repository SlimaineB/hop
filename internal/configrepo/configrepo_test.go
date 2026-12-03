package configrepo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestClonePullAndSync(t *testing.T) {
	requireGit(t)
	remote, seed := seedConfigRepo(t, "ui:\n  theme: dark\n")
	t.Setenv("GIT_AUTHOR_NAME", "hop test")
	t.Setenv("GIT_AUTHOR_EMAIL", "hop@example.test")
	t.Setenv("GIT_COMMITTER_NAME", "hop test")
	t.Setenv("GIT_COMMITTER_EMAIL", "hop@example.test")

	dest := filepath.Join(t.TempDir(), "config")
	status, err := Clone(context.Background(), dest, remote, "")
	if err != nil {
		t.Fatalf("clone: %v", err)
	}
	if !status.IsRepo || status.Branch != "main" || status.Remote != remote {
		t.Fatalf("clone status = %+v", status)
	}
	data, err := os.ReadFile(filepath.Join(dest, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "theme: dark") {
		t.Fatalf("cloned config = %s", data)
	}

	writeFile(t, filepath.Join(seed, "config.yaml"), "ui:\n  theme: light\n")
	git(t, seed, "add", "config.yaml")
	git(t, seed, "commit", "-m", "remote update")
	git(t, seed, "push")
	pulled, err := Pull(context.Background(), dest)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	if pulled.Behind != 0 || pulled.Ahead != 0 {
		t.Fatalf("pull status = %+v", pulled)
	}
	data, err = os.ReadFile(filepath.Join(dest, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "theme: light") {
		t.Fatalf("pulled config = %s", data)
	}

	writeFile(t, filepath.Join(dest, "config.yaml"), "ui:\n  theme: light\nshortcuts:\n  - name: docs\n    url: https://example.com\n")
	synced, err := Sync(context.Background(), dest, "add docs shortcut")
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if synced.Dirty || synced.Ahead != 0 || synced.Behind != 0 {
		t.Fatalf("sync status = %+v", synced)
	}
	remoteConfig := git(t, remote, "show", "main:config.yaml")
	if !strings.Contains(remoteConfig, "name: docs") {
		t.Fatalf("remote config = %s", remoteConfig)
	}
}

func TestSyncRequiresMessageForLocalChanges(t *testing.T) {
	requireGit(t)
	remote, _ := seedConfigRepo(t, "ui:\n  theme: dark\n")
	dest := filepath.Join(t.TempDir(), "config")
	if _, err := Clone(context.Background(), dest, remote, "main"); err != nil {
		t.Fatalf("clone: %v", err)
	}
	writeFile(t, filepath.Join(dest, "config.yaml"), "ui:\n  theme: light\n")
	if _, err := Sync(context.Background(), dest, ""); err == nil || !strings.Contains(err.Error(), "--message") {
		t.Fatalf("sync error = %v", err)
	}
}

func TestCloneRejectsExistingConfig(t *testing.T) {
	requireGit(t)
	remote, _ := seedConfigRepo(t, "ui:\n  theme: dark\n")
	dest := t.TempDir()
	writeFile(t, filepath.Join(dest, "config.yaml"), "ui:\n  theme: dark\n")
	if _, err := Clone(context.Background(), dest, remote, ""); err == nil || !strings.Contains(err.Error(), "already contains hop YAML") {
		t.Fatalf("clone error = %v", err)
	}
}

func TestSyncYMLConfig(t *testing.T) {
	requireGit(t)
	t.Setenv("GIT_AUTHOR_NAME", "hop test")
	t.Setenv("GIT_AUTHOR_EMAIL", "hop@example.test")
	t.Setenv("GIT_COMMITTER_NAME", "hop test")
	t.Setenv("GIT_COMMITTER_EMAIL", "hop@example.test")
	remote, _ := seedConfigRepoFile(t, "config.yml", "ui:\n  theme: dark\n")
	dest := filepath.Join(t.TempDir(), "config")
	if _, err := Clone(context.Background(), dest, remote, "main"); err != nil {
		t.Fatalf("clone: %v", err)
	}
	writeFile(t, filepath.Join(dest, "config.yml"), "ui:\n  theme: light\n")
	if _, err := Sync(context.Background(), dest, "change theme"); err != nil {
		t.Fatalf("sync: %v", err)
	}
	remoteConfig := git(t, remote, "show", "main:config.yml")
	if !strings.Contains(remoteConfig, "theme: light") {
		t.Fatalf("remote config = %s", remoteConfig)
	}
}

func seedConfigRepo(t *testing.T, content string) (string, string) {
	t.Helper()
	return seedConfigRepoFile(t, "config.yaml", content)
}

func seedConfigRepoFile(t *testing.T, name, content string) (string, string) {
	t.Helper()
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	git(t, root, "init", "--bare", remote)
	git(t, remote, "symbolic-ref", "HEAD", "refs/heads/main")
	seed := filepath.Join(root, "seed")
	git(t, root, "init", seed)
	git(t, seed, "checkout", "-b", "main")
	writeFile(t, filepath.Join(seed, name), content)
	git(t, seed, "add", name)
	git(t, seed, "commit", "-m", "initial config")
	git(t, seed, "remote", "add", "origin", remote)
	git(t, seed, "push", "-u", "origin", "main")
	return remote, seed
}

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=hop test",
		"GIT_AUTHOR_EMAIL=hop@example.test",
		"GIT_COMMITTER_NAME=hop test",
		"GIT_COMMITTER_EMAIL=hop@example.test",
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, output)
	}
	return strings.TrimSpace(string(output))
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
