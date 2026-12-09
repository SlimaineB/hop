package cli

import (
	"errors"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/servers"
	"github.com/SlimaineB/hop/internal/tui"
)

var errNoSources = errors.New("no search sources enabled; inspect with 'hop config sources'")

func (a *App) menuEntries() []tui.MenuEntry {
	entries := menuEntries()
	for i := range entries {
		switch strings.Join(entries[i].Args, " ") {
		case "all":
			entries[i].View = a.menuAllView
		case "pod":
			entries[i].View = a.menuPodView
		case "vm":
			entries[i].View = a.menuServerView
		case "containers":
			entries[i].View = a.menuContainersView
		case "git":
			entries[i].View = a.menuGitView
		case "pkg":
			entries[i].View = a.menuPackagesView
		case "issue":
			entries[i].View = a.menuTicketsView
		case "file":
			entries[i].View = a.menuFilesView
		case "s3":
			entries[i].View = a.menuS3View
		case "link":
			entries[i].View = a.menuLinksView
		case "login":
			entries[i].View = a.menuLoginView
		case "settings":
			entries[i].View = a.menuSettingsView
		case "features":
			entries[i].View = a.menuFeaturesView
		case "contexts":
			entries[i].View = a.menuContextsView
		case "diag apps":
			entries[i].View = a.menuDiagnosticsView
		}
	}
	return entries
}

func (a *App) menuConfig() (*config.Config, error) {
	cfg, _, err := config.Load(a.resolvedConfigPath())
	if err != nil {
		return nil, err
	}
	applyRuntimeOverrides(cfg, a.flags)
	return cfg, nil
}

func (a *App) menuAllView(args []string) (*tui.ViewSession, error) {
	cfg, err := a.menuConfig()
	if err != nil {
		return nil, err
	}
	service, err := app.New(cfg)
	if err != nil {
		return nil, err
	}
	launcher := newWebLauncher(service, cfg, a.resolvedConfigPath())
	launcher.setContextInfo(a.contextName, a.contextInfos())
	if launcher.plugins == nil || len(launcher.plugins.Sources()) == 0 {
		launcher.Close()
		_ = service.Close()
		return nil, errNoSources
	}
	model := tui.NewUnified(tui.UnifiedOptions{
		Registry: launcher.plugins,
		Initial:  strings.Join(args, " "),
		Limit:    80,
		Live:     true,
		OpenWeb:  launcher.OpenQuery,
	})
	return &tui.ViewSession{
		Model: model,
		Title: "all sources",
		Close: func() {
			launcher.Close()
			_ = service.Close()
		},
	}, nil
}

func (a *App) menuPodView(args []string) (*tui.ViewSession, error) {
	cfg, err := a.menuConfig()
	if err != nil {
		return nil, err
	}
	if err := requireFeature(cfg, "pods", "Kubernetes pods"); err != nil {
		return nil, err
	}
	query := strings.Join(args, " ")
	if _, err := a.resolveEnv(cfg, query); err != nil {
		return nil, err
	}
	service, err := app.New(cfg)
	if err != nil {
		return nil, err
	}
	launcher := newWebLauncher(service, cfg, a.resolvedConfigPath())
	launcher.setContextInfo(a.contextName, a.contextInfos())
	engine, err := newDiagEngine(cfg)
	if err != nil {
		launcher.Close()
		_ = service.Close()
		return nil, err
	}
	hopContexts, kubeContexts := a.tuiContexts(cfg)
	model := tui.New(tui.Options{
		Service:          service,
		Initial:          query,
		Contexts:         splitList(a.flags.contexts),
		Namespaces:       splitList(a.flags.namespaces),
		Env:              a.flags.env,
		Limit:            a.flags.limit,
		ForceRefresh:     a.flags.refresh,
		OpenWeb:          launcher.OpenPod,
		Diagnostics:      engine,
		HopContext:       a.contextName,
		HopContexts:      hopContexts,
		KubeContexts:     kubeContexts,
		Environments:     kubeEnvironments(cfg, kubeContexts),
		SaveKubeContexts: a.saveKubeContexts,
		CreateHopContext: a.createHopContext,
	})
	return &tui.ViewSession{
		Model: model,
		Title: "pods",
		Close: func() {
			launcher.Close()
			_ = service.Close()
		},
		OnQuit: func(final tea.Model) (*tui.ViewSession, error) {
			podModel, ok := final.(tui.Model)
			if !ok {
				return nil, nil
			}
			outcome := podModel.Outcome()
			if outcome == nil {
				return nil, nil
			}
			if outcome.HopContext != "" {
				if err := a.selectHopContext(outcome.HopContext); err != nil {
					return nil, err
				}
			}
			return a.menuPodView(nil)
		},
	}, nil
}

func (a *App) menuServerView(args []string) (*tui.ViewSession, error) {
	cfg, err := a.menuConfig()
	if err != nil {
		return nil, err
	}
	service := servers.New(cfg)
	launcher := newWebLauncher(nil, cfg, a.resolvedConfigPath())
	engine, err := newDiagEngine(cfg)
	if err != nil {
		launcher.Close()
		return nil, err
	}
	opts := tui.ServerOptions{
		Service:     service,
		Initial:     strings.Join(args, " "),
		OpenWeb:     launcher.OpenServer,
		Diagnostics: engine,
	}
	if launcher.configPath != "" && launcher.svc == nil {
		path := launcher.configPath
		opts.LoadServer = func(name string) (map[string]any, bool) {
			views, err := config.LoadOptionSections(path)
			if err != nil {
				return nil, false
			}
			for _, view := range views {
				if view.ID != "servers" {
					continue
				}
				for _, item := range view.Items {
					if item.Name == name {
						return item.Values, true
					}
				}
			}
			return nil, false
		}
		opts.SaveServer = func(item map[string]any) error {
			_, err := config.SaveOptionItem(path, "servers", item)
			return err
		}
		opts.DeleteServer = func(name string) error {
			_, err := config.DeleteOptionItem(path, "servers", name)
			return err
		}
		opts.Reload = func() (*servers.Service, error) {
			cfg, _, err := config.Load(path)
			if err != nil {
				return nil, err
			}
			launcher.cfg = cfg
			launcher.servers = servers.New(cfg)
			return launcher.servers, nil
		}
	}
	model := tui.NewServers(opts)
	return &tui.ViewSession{
		Model: model,
		Title: "servers",
		Close: launcher.Close,
	}, nil
}
