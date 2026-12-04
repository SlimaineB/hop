package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/demo"
	"github.com/SlimaineB/hop/internal/web"
	"gopkg.in/yaml.v3"
)

func (a *App) newDemoCommand() *cobra.Command {
	var contextCount int
	var tuiMode string
	cmd := &cobra.Command{
		Use:     "demo",
		Aliases: []string{"showcase"},
		Short:   "Launch a full local demo with synthetic data",
		Long: `Launch a self-contained demo with synthetic pods, VMs, containers, repositories,
packages, tickets and shortcuts.

The demo does not require Kubernetes, Jira, GitLab, Docker, Podman or SSH. It
starts the web UI on a local port and opens it in your browser. By default two
hop contexts ("acme" and "beta") are exposed so the context selector, the
per-context config and the kube context picker can be tried locally.

With --tui, opens the unified cockpit TUI instead (or --tui=vm for the VM TUI).
Use --hop-context beta to preview the beta inventory.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if tuiMode != "" {
				switch tuiMode {
				case "all", "vm", "vms", "servers":
					return a.runDemoTUI(tuiMode)
				default:
					return fmt.Errorf("--tui must be all or vm")
				}
			}
			if contextCount < 1 || contextCount > 5 {
				return fmt.Errorf("--contexts must be between 1 and 5")
			}
			if contextCount == 1 {
				return a.runSingleDemo(cmd)
			}
			return a.runMultiDemo(cmd, contextCount)
		},
	}
	cmd.Flags().IntVar(&contextCount, "contexts", 2, "number of demo hop contexts (1 = single context)")
	cmd.Flags().StringVar(&tuiMode, "tui", "", "open a TUI demo instead of the web UI: all (default) or vm")
	cmd.Flags().Lookup("tui").NoOptDefVal = "all"
	addWebFlags(cmd, a)
	return cmd
}

func (a *App) runDemoTUI(mode string) error {
	dir, err := os.MkdirTemp("", "hop-demo-tui-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	kubeconfig := filepath.Join(dir, "kubeconfig.yaml")
	if err := os.WriteFile(kubeconfig, []byte(demoKubeconfig), 0o600); err != nil {
		return err
	}
	name := strings.TrimSpace(a.hopContext)
	if name == "" {
		name = "acme"
	}
	runtime, err := demo.NewNamed(name, demo.Options{Kubeconfig: kubeconfig})
	if err != nil {
		return err
	}
	defer runtime.Close()

	cfg := runtime.Config
	applyRuntimeOverrides(cfg, a.flags)
	configPath := filepath.Join(dir, "config.yaml")
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(configPath, data, 0o600); err != nil {
		return err
	}
	launcher := newDemoLauncher(runtime, configPath)
	switch mode {
	case "vm", "vms", "servers":
		return runServerTUI(runtime.Servers, launcher, "")
	default:
		return runUnifiedTUI(runtime.Registry, launcher, "", true, false)
	}
}

func newDemoLauncher(runtime *demo.Runtime, configPath string) *webLauncher {
	return &webLauncher{
		svc:        runtime.App,
		cfg:        runtime.Config,
		configPath: configPath,
		servers:    runtime.Servers,
		plugins:    runtime.Registry,
		dashboard:  runtime.Dashboard,
		stats:      runtime.App.Stats,
	}
}

func (a *App) runSingleDemo(cmd *cobra.Command) error {
	runtime, err := demo.New()
	if err != nil {
		return err
	}
	defer runtime.Close()

	cfg := runtime.Config
	applyRuntimeOverrides(cfg, a.flags)
	server, err := newDemoWebServer(runtime, "", "", nil)
	if err != nil {
		return err
	}
	if err := server.Start(); err != nil {
		return err
	}
	target := server.BaseURL()
	fmt.Fprintf(cmd.OutOrStdout(), "hop demo: %s\n", target)
	fmt.Fprintln(cmd.OutOrStdout(), "synthetic data: 12 pods, 7 VMs, 13 apps, 5 containers, 5 repos, 5 images, 8 dependencies, 5 tickets, 5 shortcuts, 2-3 aliases")
	if !a.flags.noOpen && cfg.UI.BrowserEnabled() {
		if err := actions.OpenBrowser(target); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "hop: browser unavailable: %v\n", err)
		}
	}

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}

func (a *App) runMultiDemo(cmd *cobra.Command, contextCount int) error {
	set, kubeconfig, cleanup, err := demoContextSet(contextCount)
	if err != nil {
		return err
	}
	defer cleanup()

	cfg := demo.ConfigFor("acme", demo.Options{Kubeconfig: kubeconfig})
	applyRuntimeOverrides(cfg, a.flags)

	builder := func(ctx config.Context) (*hopContextRuntime, error) {
		cfg, _, err := config.Load(ctx.Path)
		if err != nil {
			return nil, err
		}
		applyRuntimeOverrides(cfg, a.flags)
		runtime, err := demo.NewWithConfig(cfg, demo.ProviderFor(ctx.Name, cfg))
		if err != nil {
			return nil, err
		}
		server, err := newDemoWebServer(runtime, ctx.Path, ctx.Name, set.Contexts)
		if err != nil {
			runtime.Close()
			return nil, err
		}
		return &hopContextRuntime{
			handler: server.Handler(),
			closeFn: func() { runtime.Close() },
		}, nil
	}

	fmt.Fprintln(cmd.OutOrStdout(), "synthetic data: 12 pods, 7 VMs, 13 apps, 5 containers, 5 repos, 5 images, 8 dependencies, 5 tickets, 5 shortcuts, 2-3 aliases")
	return a.serveContextSet(cmd, set, "", cfg, builder, "hop demo")
}

func newDemoWebServer(runtime *demo.Runtime, configPath, contextName string, contexts []config.Context) (*web.Server, error) {
	cfg := runtime.Config
	snapshot, _ := yaml.Marshal(cfg)
	infos := make([]web.ContextInfo, 0, len(contexts))
	for _, context := range contexts {
		infos = append(infos, web.ContextInfo{Name: context.Name, Label: context.Name})
	}
	return web.New(runtime.Backend, web.Options{
		Bind:           cfg.UI.Bind,
		Port:           cfg.UI.Port,
		Theme:          cfg.UI.Theme,
		ConfigPath:     configPath,
		Config:         cfg,
		ConfigSnapshot: string(snapshot),
		ContextName:    contextName,
		Contexts:       infos,
		Servers:        runtime.Servers,
		Shortcuts:      cfg.Shortcuts,
		Aliases:        cfg.Aliases,
		LiveLimit:      cfg.Search.LiveLimit,
		Registry:       runtime.Registry,
		Stats:          runtime.App.Stats,
		Dashboard:      runtime.Dashboard,
		Apps:           cfg.Apps,
		Diagnostics:    cfg.Diagnostics,
		Demo:           true,
	})
}

func demoContextSet(contextCount int) (*config.ContextSet, string, func(), error) {
	dir, err := os.MkdirTemp("", "hop-demo-contexts-*")
	if err != nil {
		return nil, "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }

	kubeconfig := filepath.Join(dir, "kubeconfig.yaml")
	if err := os.WriteFile(kubeconfig, []byte(demoKubeconfig), 0o600); err != nil {
		cleanup()
		return nil, "", nil, err
	}

	names := make([]string, 0, contextCount)
	for i := 0; i < contextCount; i++ {
		switch i {
		case 0:
			names = append(names, "acme")
		case 1:
			names = append(names, "beta")
		default:
			names = append(names, fmt.Sprintf("ctx-%d", i+1))
		}
	}

	set := &config.ContextSet{
		Dir:         filepath.Join(dir, "contexts"),
		StatePath:   filepath.Join(dir, "active-context"),
		DefaultName: "acme",
	}
	for _, name := range names {
		path := filepath.Join(dir, name+".yaml")
		if name != "acme" {
			path = filepath.Join(set.Dir, name+".yaml")
			if err := os.MkdirAll(set.Dir, 0o755); err != nil {
				cleanup()
				return nil, "", nil, err
			}
		}
		cfg := demo.ConfigFor(name, demo.Options{Kubeconfig: kubeconfig})
		data, err := yaml.Marshal(cfg)
		if err != nil {
			cleanup()
			return nil, "", nil, err
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			cleanup()
			return nil, "", nil, err
		}
		set.Contexts = append(set.Contexts, config.Context{Name: name, Path: path})
	}
	if len(set.Contexts) > 0 {
		set.BasePath = set.Contexts[0].Path
	}
	return set, kubeconfig, cleanup, nil
}

const demoKubeconfig = `apiVersion: v1
kind: Config
clusters:
- name: demo-prod
  cluster:
    server: https://demo-prod.example.com
- name: demo-staging
  cluster:
    server: https://demo-staging.example.com
contexts:
- name: demo-prod
  context:
    cluster: demo-prod
    user: hop
- name: demo-staging
  context:
    cluster: demo-staging
    user: hop
users:
- name: hop
  user: {}
current-context: demo-prod
`
