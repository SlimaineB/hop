package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestPrepareHopContextDiscoversAndSelects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOP_CONFIG", "")
	t.Setenv("HOP_CONTEXT", "")

	hopDir := filepath.Join(home, ".config", "hop")
	if err := os.MkdirAll(filepath.Join(hopDir, "contexts"), 0o755); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(hopDir, "config.yaml")
	if err := os.WriteFile(base, []byte("ui:\n  theme: dark\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(hopDir, "contexts", "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "ui.yaml"), []byte("ui:\n  theme: light\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	a := &App{}
	cmd := &cobra.Command{Use: "hop"}
	if err := a.prepareHopContext(cmd); err != nil {
		t.Fatal(err)
	}
	if !a.multiContexts() {
		t.Fatal("expected multiple contexts")
	}
	if a.contextName != "default" || a.configPath != hopDir {
		t.Fatalf("active context = %q %q", a.contextName, a.configPath)
	}

	a = &App{hopContext: "work"}
	if err := a.prepareHopContext(cmd); err != nil {
		t.Fatal(err)
	}
	if a.contextName != "work" || a.configPath != work {
		t.Fatalf("active context = %q %q", a.contextName, a.configPath)
	}

	a = &App{hopContext: "missing"}
	if err := a.prepareHopContext(cmd); err == nil {
		t.Fatal("expected unknown context error")
	}
}

func TestCommandUsesHopContext(t *testing.T) {
	for _, name := range []string{"version", "demo", "completion", "help"} {
		if commandUsesHopContext(&cobra.Command{Use: name}) {
			t.Fatalf("command %q should not use hop contexts", name)
		}
	}
	if !commandUsesHopContext(&cobra.Command{Use: "web"}) {
		t.Fatal("web should use hop contexts")
	}
}

func TestContextsCommandListsHopContextsOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOP_CONFIG", "")
	t.Setenv("HOP_CONTEXT", "")

	hopDir := filepath.Join(home, ".config", "hop")
	if err := os.MkdirAll(filepath.Join(hopDir, "contexts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hopDir, "config.yaml"), []byte("sources:\n  disabled: [pods]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"work", "lab"} {
		if err := os.WriteFile(filepath.Join(hopDir, "contexts", name+".yaml"), []byte("ui:\n  theme: dark\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(hopDir, "active-context"), []byte("work\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	a := &App{}
	cmd := a.newContextsCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, needle := range []string{"NAME", "default", "work", "lab", "DEFAULT", "ACTIVE"} {
		if !strings.Contains(got, needle) {
			t.Fatalf("output missing %q:\n%s", needle, got)
		}
	}
	if strings.Contains(got, "KUBE") || strings.Contains(got, "kubeconfig") {
		t.Fatalf("output should only list hop contexts:\n%s", got)
	}
}

func TestContextsCommandJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOP_CONFIG", "")
	t.Setenv("HOP_CONTEXT", "")

	hopDir := filepath.Join(home, ".config", "hop")
	if err := os.MkdirAll(filepath.Join(hopDir, "contexts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hopDir, "config.yaml"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hopDir, "contexts", "work.yaml"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	a := &App{}
	cmd := a.newContextsCommand()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--json"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Default  string          `json:"default"`
		Active   string          `json:"active"`
		Contexts []hopContextRow `json:"contexts"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if len(payload.Contexts) != 2 {
		t.Fatalf("contexts = %+v", payload.Contexts)
	}
	if payload.Contexts[1].Name != "work" || payload.Contexts[1].Active {
		t.Fatalf("work row = %+v", payload.Contexts[1])
	}
}
