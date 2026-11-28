package cli

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/demo"
)

func TestDemoContextSet(t *testing.T) {
	set, kubeconfig, cleanup, err := demoContextSet(3)
	if err != nil {
		t.Fatalf("demoContextSet: %v", err)
	}
	if len(set.Contexts) != 3 {
		t.Fatalf("contexts = %+v", set.Contexts)
	}
	if set.DefaultName != "acme" {
		t.Fatalf("default = %q", set.DefaultName)
	}
	if _, err := os.Stat(kubeconfig); err != nil {
		t.Fatalf("kubeconfig: %v", err)
	}
	beta, ok := set.Find("beta")
	if !ok {
		t.Fatal("beta context missing")
	}
	cfg, _, err := config.Load(beta.Path)
	if err != nil {
		t.Fatalf("load beta: %v", err)
	}
	if len(cfg.Kube.ExcludeContexts) != 1 || cfg.Kube.ExcludeContexts[0] != "demo-prod" {
		t.Fatalf("beta exclude = %v", cfg.Kube.ExcludeContexts)
	}
	if len(cfg.Kube.Kubeconfigs) != 1 || cfg.Kube.Kubeconfigs[0] != kubeconfig {
		t.Fatalf("beta kubeconfigs = %v", cfg.Kube.Kubeconfigs)
	}

	cleanup()
	if _, err := os.Stat(kubeconfig); !os.IsNotExist(err) {
		t.Fatalf("cleanup should remove the temp kubeconfig: %v", err)
	}
}

func TestDemoProviderHonoursExclude(t *testing.T) {
	cfg := demo.ConfigFor("acme", demo.Options{})
	cfg.Kube.ExcludeContexts = []string{"demo-prod"}

	contexts, err := demo.ProviderFor("acme", cfg).Contexts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(contexts) != 1 || contexts[0].Name != "demo-staging" {
		t.Fatalf("contexts = %+v", contexts)
	}
}

func TestDemoTUIModeValidation(t *testing.T) {
	cmd := NewRootCommand()
	cmd.SetArgs([]string{"demo", "--tui=bogus"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "--tui") {
		t.Fatalf("err = %v", err)
	}
}

func TestDemoLauncherUsesRuntime(t *testing.T) {
	runtime, err := demo.New()
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	launcher := newDemoLauncher(runtime, "")
	defer launcher.Close()
	if launcher.plugins != runtime.Registry {
		t.Fatal("launcher registry is not the demo registry")
	}
	if launcher.servers != runtime.Servers {
		t.Fatal("launcher servers are not the demo servers")
	}
	if launcher.dashboard != runtime.Dashboard {
		t.Fatal("launcher dashboard is not the demo dashboard")
	}
}
