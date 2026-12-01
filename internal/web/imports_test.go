package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func TestConfigImportsAPI(t *testing.T) {
	dir := t.TempDir()
	sshPath := filepath.Join(dir, "ssh_config")
	if err := os.WriteFile(sshPath, []byte("Host prod-api\n  HostName 10.0.0.1\n  User deploy\n\nHost dev-api\n  HostName 10.0.0.2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	awsPath := filepath.Join(dir, "aws_config")
	if err := os.WriteFile(awsPath, []byte("[profile prod]\n[profile dev]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", awsPath)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(dir, "missing"))
	configPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(configPath, []byte("ssh_config: "+sshPath+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := New(&fakeBackend{}, Options{ConfigPath: configPath})
	if err != nil {
		t.Fatal(err)
	}

	get := httptest.NewRecorder()
	server.Handler().ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/config/imports", nil))
	if get.Code != http.StatusOK {
		t.Fatalf("get status = %d, body=%s", get.Code, get.Body.String())
	}
	var view configImportsView
	if err := json.Unmarshal(get.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.ReadOnly || len(view.SSH) != 2 || len(view.AWS) != 2 {
		t.Fatalf("view = %+v", view)
	}
	for _, item := range view.SSH {
		if !item.Selected {
			t.Fatalf("SSH hosts should be selected by default: %+v", view.SSH)
		}
	}

	post := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/config/imports", strings.NewReader(`{"ssh":["prod-api"],"aws":["prod"]}`))
	request.Header.Set("Content-Type", "application/json")
	server.Handler().ServeHTTP(post, request)
	if post.Code != http.StatusOK {
		t.Fatalf("post status = %d, body=%s", post.Code, post.Body.String())
	}
	if err := json.Unmarshal(post.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	selected := map[string]bool{}
	for _, item := range view.SSH {
		selected[item.Name] = item.Selected
	}
	if !selected["prod-api"] || selected["dev-api"] {
		t.Fatalf("SSH selection = %+v", selected)
	}
	cfg, _, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Imports.SSH.Allows("prod-api") || cfg.Imports.SSH.Allows("dev-api") {
		t.Fatalf("SSH imports = %+v", cfg.Imports.SSH)
	}
	if !cfg.Imports.AWS.AllowsProfile("prod") || cfg.Imports.AWS.AllowsProfile("dev") {
		t.Fatalf("AWS imports = %+v", cfg.Imports.AWS)
	}
}
