package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func TestAliasCommandListsAndRunsCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := `aliases:
  - name: grafana
    icon: "📊"
    url: https://grafana.example.com
    keywords: [metrics]
  - name: hello
    command: printf hello
    keywords: [greet]
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	app := &App{configPath: path}
	list := app.newAliasCommand()
	var out bytes.Buffer
	list.SetOut(&out)
	list.SetArgs([]string{"--list"})
	if err := list.Execute(); err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, want := range []string{"grafana", "📊", "hello", "https://grafana.example.com", "printf hello"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("list output missing %q: %q", want, out.String())
		}
	}

	run := app.newAliasCommand()
	var runOut bytes.Buffer
	run.SetOut(&runOut)
	run.SetArgs([]string{"hello"})
	if err := run.Execute(); err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(runOut.String(), "running hello: printf hello") || !strings.Contains(runOut.String(), "hello") {
		t.Fatalf("run output = %q", runOut.String())
	}
}

func TestConfigAliasAdd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	app := &App{configPath: path}
	cmd := app.newConfigAliasCommand()
	cmd.SetArgs([]string{"add", "restart-api", "restart", "--command", "systemctl restart api", "--timeout", "30s"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("add: %v", err)
	}
	cfg, _, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Aliases) != 1 || cfg.Aliases[0].Kind() != "command" {
		t.Fatalf("aliases = %+v", cfg.Aliases)
	}
	if cfg.Aliases[0].Keywords[0] != "restart" || cfg.Aliases[0].Timeout.Get().String() != "30s" {
		t.Fatalf("alias = %+v", cfg.Aliases[0])
	}
}

func TestAliasMenuEntries(t *testing.T) {
	entries := aliasMenuEntries([]config.AliasConfig{
		{Name: "grafana", URL: "https://grafana.example.com"},
		{Name: "restart", Command: "true", Description: "Restart API"},
		{Name: "broken", URL: "javascript:alert(1)"},
	})
	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[0].Label != "grafana" || entries[1].Args[0] != "alias" || entries[1].Args[1] != "restart" {
		t.Fatalf("entries = %+v", entries)
	}
}
