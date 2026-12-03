package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/configrepo"
)

func TestConfigGitAPI(t *testing.T) {
	requireGitWeb(t)
	setGitWebIdentity(t)
	remote, _ := seedWebConfigRepo(t, "ui:\n  theme: dark\n")

	path := filepath.Join(t.TempDir(), "hop")
	server, err := New(&fakeBackend{}, Options{ConfigPath: path})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	status := getConfigGitStatus(t, server)
	if status.IsRepo || status.Path != path {
		t.Fatalf("initial status = %+v", status)
	}
	page := httptest.NewRecorder()
	server.Handler().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/config", nil))
	for _, needle := range []string{"config-git-card", "config-source-badge", ">local</strong>", "Clone config"} {
		if !strings.Contains(page.Body.String(), needle) {
			t.Fatalf("config page missing %q", needle)
		}
	}

	status = postConfigGit(t, server, `{"action":"clone","url":"`+remote+`","branch":"main"}`, "")
	if !status.IsRepo || status.Path != path || status.Remote != remote || status.Branch != "main" {
		t.Fatalf("clone status = %+v", status)
	}
	page = httptest.NewRecorder()
	server.Handler().ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/config", nil))
	for _, needle := range []string{">git</strong>", "config-git-actions", "config-git-sync"} {
		if !strings.Contains(page.Body.String(), needle) {
			t.Fatalf("git config page missing %q", needle)
		}
	}

	if err := os.WriteFile(filepath.Join(path, "config.yaml"), []byte("ui:\n  theme: light\nshortcuts:\n  - name: docs\n    url: https://example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	status = postConfigGit(t, server, `{"action":"sync","message":"add docs shortcut"}`, "")
	if status.Dirty || status.Ahead != 0 || status.Behind != 0 {
		t.Fatalf("sync status = %+v", status)
	}
	remoteConfig := runWebGit(t, remote, "show", "main:config.yaml")
	if !strings.Contains(remoteConfig, "name: docs") {
		t.Fatalf("remote config = %s", remoteConfig)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/config/git", strings.NewReader(`{"action":"pull"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://evil.example")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status = %d, body=%s", response.Code, response.Body.String())
	}
}

func TestConfigGitAPIReadOnly(t *testing.T) {
	server, err := New(&fakeBackend{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/config/git", nil))
	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
}

func getConfigGitStatus(t *testing.T, server *Server) configrepo.Status {
	t.Helper()
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/config/git", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("GET status = %d, body=%s", response.Code, response.Body.String())
	}
	var status configrepo.Status
	if err := json.NewDecoder(response.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func postConfigGit(t *testing.T, server *Server, body, origin string) configrepo.Status {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/api/config/git", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("POST status = %d, body=%s", response.Code, response.Body.String())
	}
	var status configrepo.Status
	if err := json.NewDecoder(response.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

func seedWebConfigRepo(t *testing.T, content string) (string, string) {
	t.Helper()
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	runWebGit(t, root, "init", "--bare", remote)
	runWebGit(t, remote, "symbolic-ref", "HEAD", "refs/heads/main")
	seed := filepath.Join(root, "seed")
	runWebGit(t, root, "init", seed)
	runWebGit(t, seed, "checkout", "-b", "main")
	if err := os.WriteFile(filepath.Join(seed, "config.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	runWebGit(t, seed, "add", "config.yaml")
	runWebGit(t, seed, "commit", "-m", "initial config")
	runWebGit(t, seed, "remote", "add", "origin", remote)
	runWebGit(t, seed, "push", "-u", "origin", "main")
	return remote, seed
}

func requireGitWeb(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

func setGitWebIdentity(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_AUTHOR_NAME", "hop test")
	t.Setenv("GIT_AUTHOR_EMAIL", "hop@example.test")
	t.Setenv("GIT_COMMITTER_NAME", "hop test")
	t.Setenv("GIT_COMMITTER_EMAIL", "hop@example.test")
}

func runWebGit(t *testing.T, dir string, args ...string) string {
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
