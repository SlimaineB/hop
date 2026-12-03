package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/SlimaineB/hop/internal/configrepo"
)

func TestConfigGitCommands(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_AUTHOR_NAME", "hop test")
	t.Setenv("GIT_AUTHOR_EMAIL", "hop@example.test")
	t.Setenv("GIT_COMMITTER_NAME", "hop test")
	t.Setenv("GIT_COMMITTER_EMAIL", "hop@example.test")

	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	runTestGit(t, root, "init", "--bare", remote)
	runTestGit(t, remote, "symbolic-ref", "HEAD", "refs/heads/main")
	seed := filepath.Join(root, "seed")
	runTestGit(t, root, "init", seed)
	runTestGit(t, seed, "checkout", "-b", "main")
	if err := os.WriteFile(filepath.Join(seed, "config.yaml"), []byte("ui:\n  theme: dark\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, seed, "add", "config.yaml")
	runTestGit(t, seed, "commit", "-m", "initial config")
	runTestGit(t, seed, "remote", "add", "origin", remote)
	runTestGit(t, seed, "push", "-u", "origin", "main")

	dest := filepath.Join(t.TempDir(), "config")
	stdout, _, err := runCLI(t, "--config", dest, "config", "git", "clone", remote)
	if err != nil {
		t.Fatalf("clone: %v\n%s", err, stdout)
	}
	for _, needle := range []string{"config cloned", "remote: " + remote, "branch: main"} {
		if !strings.Contains(stdout, needle) {
			t.Fatalf("clone output missing %q:\n%s", needle, stdout)
		}
	}

	if err := os.WriteFile(filepath.Join(dest, "config.yaml"), []byte("ui:\n  theme: light\nshortcuts:\n  - name: docs\n    url: https://example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, _, err = runCLI(t, "--config", dest, "config", "git", "sync", "-m", "add docs shortcut")
	if err != nil {
		t.Fatalf("sync: %v\n%s", err, stdout)
	}
	if !strings.Contains(stdout, "config synced") || !strings.Contains(stdout, "state: clean") {
		t.Fatalf("sync output:\n%s", stdout)
	}
	remoteConfig := runTestGit(t, remote, "show", "main:config.yaml")
	if !strings.Contains(remoteConfig, "name: docs") {
		t.Fatalf("remote config = %s", remoteConfig)
	}

	stdout, _, err = runCLI(t, "--config", dest, "config", "git", "status", "--json")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, stdout)
	}
	var status configrepo.Status
	if err := json.Unmarshal([]byte(stdout), &status); err != nil {
		t.Fatal(err)
	}
	if !status.IsRepo || status.Remote != remote || status.Branch != "main" || status.Dirty {
		t.Fatalf("status = %+v", status)
	}
}

func runTestGit(t *testing.T, dir string, args ...string) string {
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

func TestAutoSyncStartupPullsGitConfig(t *testing.T) {
	remote, seed := seedConfigGitRepo(t, "git:\n  auto_sync: true\n")
	dest := filepath.Join(t.TempDir(), "config")
	if _, err := configrepo.Clone(t.Context(), dest, remote, "main"); err != nil {
		t.Fatalf("clone: %v", err)
	}

	if err := os.WriteFile(filepath.Join(seed, "config.yaml"), []byte("git:\n  auto_sync: true\nshortcuts:\n  - name: docs\n    url: https://example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, seed, "add", "config.yaml")
	runTestGit(t, seed, "commit", "-m", "remote docs shortcut")
	runTestGit(t, seed, "push")

	app := &App{configPath: dest}
	cmd := &cobra.Command{Use: "hop"}
	var stderr strings.Builder
	cmd.SetErr(&stderr)
	app.autoSyncStartup(cmd)
	if stderr.Len() != 0 {
		t.Fatalf("auto-sync stderr: %s", stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(dest, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "name: docs") {
		t.Fatalf("auto-sync did not pull remote config:\n%s", data)
	}
}

func TestAutoSyncStartupSkipsDirtyConfig(t *testing.T) {
	remote, seed := seedConfigGitRepo(t, "git:\n  auto_sync: true\n")
	dest := filepath.Join(t.TempDir(), "config")
	if _, err := configrepo.Clone(t.Context(), dest, remote, "main"); err != nil {
		t.Fatalf("clone: %v", err)
	}

	if err := os.WriteFile(filepath.Join(dest, "config.yaml"), []byte("git:\n  auto_sync: true\nui:\n  theme: light\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(seed, "config.yaml"), []byte("git:\n  auto_sync: true\nshortcuts:\n  - name: docs\n    url: https://example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, seed, "add", "config.yaml")
	runTestGit(t, seed, "commit", "-m", "remote docs shortcut")
	runTestGit(t, seed, "push")

	app := &App{configPath: dest}
	cmd := &cobra.Command{Use: "hop"}
	var stderr strings.Builder
	cmd.SetErr(&stderr)
	app.autoSyncStartup(cmd)
	if stderr.Len() != 0 {
		t.Fatalf("auto-sync stderr: %s", stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(dest, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "theme: light") || strings.Contains(string(data), "name: docs") {
		t.Fatalf("auto-sync should skip dirty config:\n%s", data)
	}
}

func seedConfigGitRepo(t *testing.T, content string) (string, string) {
	t.Helper()
	setGitTestIdentity(t)
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	runTestGit(t, root, "init", "--bare", remote)
	runTestGit(t, remote, "symbolic-ref", "HEAD", "refs/heads/main")
	seed := filepath.Join(root, "seed")
	runTestGit(t, root, "init", seed)
	runTestGit(t, seed, "checkout", "-b", "main")
	if err := os.WriteFile(filepath.Join(seed, "config.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, seed, "add", "config.yaml")
	runTestGit(t, seed, "commit", "-m", "initial config")
	runTestGit(t, seed, "remote", "add", "origin", remote)
	runTestGit(t, seed, "push", "-u", "origin", "main")
	return remote, seed
}

func setGitTestIdentity(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_AUTHOR_NAME", "hop test")
	t.Setenv("GIT_AUTHOR_EMAIL", "hop@example.test")
	t.Setenv("GIT_COMMITTER_NAME", "hop test")
	t.Setenv("GIT_COMMITTER_EMAIL", "hop@example.test")
}

func TestAutoSyncStartupCanBeDisabled(t *testing.T) {
	remote, seed := seedConfigGitRepo(t, "git:\n  auto_sync: false\n")
	dest := filepath.Join(t.TempDir(), "config")
	if _, err := configrepo.Clone(t.Context(), dest, remote, "main"); err != nil {
		t.Fatalf("clone: %v", err)
	}

	if err := os.WriteFile(filepath.Join(seed, "config.yaml"), []byte("git:\n  auto_sync: false\nshortcuts:\n  - name: docs\n    url: https://example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, seed, "add", "config.yaml")
	runTestGit(t, seed, "commit", "-m", "remote docs shortcut")
	runTestGit(t, seed, "push")

	app := &App{configPath: dest}
	cmd := &cobra.Command{Use: "hop"}
	var stderr strings.Builder
	cmd.SetErr(&stderr)
	app.autoSyncStartup(cmd)
	if stderr.Len() != 0 {
		t.Fatalf("auto-sync stderr: %s", stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(dest, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "name: docs") {
		t.Fatalf("auto-sync should be disabled:\n%s", data)
	}
}
