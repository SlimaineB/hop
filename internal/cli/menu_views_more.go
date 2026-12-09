package cli

import (
	"context"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/containers"
	"github.com/SlimaineB/hop/internal/files"
	"github.com/SlimaineB/hop/internal/providers"
	containerregistry "github.com/SlimaineB/hop/internal/registry"
	"github.com/SlimaineB/hop/internal/servers"
	"github.com/SlimaineB/hop/internal/tui"
)

func (a *App) menuContainersView(args []string) (*tui.ViewSession, error) {
	load := func() ([]tui.ContainerItem, error) {
		cfg, _, err := config.Load(a.resolvedConfigPath())
		if err != nil {
			return nil, err
		}
		if err := requireFeature(cfg, "containers", "containers"); err != nil {
			return nil, err
		}
		service := containers.New(cfg)
		if !service.Enabled() {
			return nil, nil
		}
		hits, _, err := service.Search(context.Background(), "", 200)
		if err != nil {
			return nil, err
		}
		return containerItems(hits), nil
	}
	items, loadErr := load()
	cfg, _, err := config.Load(a.resolvedConfigPath())
	if err != nil {
		return nil, err
	}
	service := containers.New(cfg)
	hint := ""
	if loadErr != nil {
		hint = loadErr.Error()
	} else if !service.Enabled() {
		hint = "no Docker or Podman engine found; install one or configure containers.engines"
	}
	find := func(item tui.ContainerItem) (containers.Container, error) {
		return service.Find(context.Background(), item.Engine, item.Name)
	}
	model := tui.NewContainers(tui.ContainerOptions{
		Items:     items,
		Initial:   strings.Join(args, " "),
		EmptyHint: hint,
		Reload:    load,
		Logs: func(item tui.ContainerItem, follow bool) (*exec.Cmd, error) {
			container, err := find(item)
			if err != nil {
				return nil, err
			}
			return service.LogsCommand(context.Background(), container, follow, 200)
		},
		Shell: func(item tui.ContainerItem) (*exec.Cmd, error) {
			container, err := find(item)
			if err != nil {
				return nil, err
			}
			return service.ShellCommand(context.Background(), container, true, nil)
		},
		Inspect: func(item tui.ContainerItem) (*exec.Cmd, error) {
			container, err := find(item)
			if err != nil {
				return nil, err
			}
			return service.CommandContext(context.Background(), container, "inspect", container.ID)
		},
		Stats: func(item tui.ContainerItem) (*exec.Cmd, error) {
			container, err := find(item)
			if err != nil {
				return nil, err
			}
			return service.StatsCommand(context.Background(), container, false)
		},
		CopyText: actions.Copy,
	})
	return &tui.ViewSession{Model: model, Title: "containers"}, nil
}

func (a *App) menuPackagesView(args []string) (*tui.ViewSession, error) {
	loadConfig := func() (*config.Config, error) {
		cfg, _, err := config.Load(a.resolvedConfigPath())
		return cfg, err
	}
	cfg, err := loadConfig()
	if err != nil {
		return nil, err
	}
	service := containerregistry.New(cfg)
	service.SetImages(a.discoverPackageImages(context.Background(), cfg)...)
	explicit := map[string]bool{}
	for _, image := range cfg.Packages.Images {
		explicit[strings.TrimSpace(image)] = true
	}
	items, _, err := service.SearchLocal("", 200)
	if err != nil {
		return nil, err
	}
	load := func() ([]tui.PackageItem, error) {
		cfg, err := loadConfig()
		if err != nil {
			return nil, err
		}
		service := containerregistry.New(cfg)
		service.SetImages(a.discoverPackageImages(context.Background(), cfg)...)
		hits, _, err := service.Search(context.Background(), "", 200)
		if err != nil {
			return nil, err
		}
		explicit := map[string]bool{}
		for _, image := range cfg.Packages.Images {
			explicit[strings.TrimSpace(image)] = true
		}
		return packageItems(hits, explicit), nil
	}
	model := tui.NewPackages(tui.PackageOptions{
		Items:    packageItems(items, explicit),
		Initial:  strings.Join(args, " "),
		OpenURL:  actions.OpenBrowser,
		CopyText: actions.Copy,
		Add: func(image string) error {
			_, err := config.AddPackageImage(a.resolvedConfigPath(), image)
			return err
		},
		Remove: func(image string) error {
			_, err := config.RemovePackageImage(a.resolvedConfigPath(), image)
			return err
		},
		Reload: load,
	})
	return &tui.ViewSession{Model: model, Title: "images"}, nil
}

func (a *App) menuTicketsView(args []string) (*tui.ViewSession, error) {
	cfg, err := a.menuConfig()
	if err != nil {
		return nil, err
	}
	set, err := loadProviderSet(cfg)
	if err != nil {
		return nil, err
	}
	list := set.All()
	ids := make([]string, 0, len(list))
	for _, provider := range list {
		ids = append(ids, provider.ID())
	}
	sort.Strings(ids)
	model := tui.NewTickets(tui.TicketOptions{
		Initial:         strings.Join(args, " "),
		Providers:       ids,
		DefaultProvider: cfg.Issues.DefaultProvider,
		Search: func(query string) ([]tui.TicketItem, error) {
			return searchTicketItems(context.Background(), list, query, 200)
		},
		Create: func(providerID, title, body, project, issueType string) (tui.TicketItem, error) {
			provider, err := ticketProviderForCreate(set, cfg, providerID)
			if err != nil {
				return tui.TicketItem{}, err
			}
			fields := map[string]string{}
			if project != "" {
				fields["project"] = project
			}
			if issueType != "" {
				fields["type"] = issueType
			}
			ticket, err := provider.Create(context.Background(), providers.TicketDraft{
				Title:  title,
				Body:   body,
				Fields: fields,
			})
			if err != nil {
				return tui.TicketItem{}, err
			}
			url := ticket.URL
			if url == "" {
				url = provider.URL(ticket.Key)
			}
			return tui.TicketItem{
				Provider:    ticket.Provider,
				Type:        provider.Type(),
				Key:         ticket.Key,
				Title:       ticket.Title,
				Description: ticket.Description,
				Status:      ticket.Status,
				URL:         url,
				Updated:     ticket.Updated,
			}, nil
		},
		OpenURL:  actions.OpenBrowser,
		CopyText: actions.Copy,
	})
	return &tui.ViewSession{Model: model, Title: "tickets"}, nil
}

func (a *App) menuFilesView(args []string) (*tui.ViewSession, error) {
	return a.menuFileView("files", args, a.loadUnifiedFileService, a.loadUnifiedFileService, "files")
}

func (a *App) menuS3View(args []string) (*tui.ViewSession, error) {
	copyLoad := func() (*files.Service, error) {
		return a.loadTransferService("s3")
	}
	return a.menuFileView("s3", args, a.loadS3Service, copyLoad, "s3 buckets")
}

func (a *App) menuFileView(kind string, args []string, load, copyLoad fileServiceLoader, title string) (*tui.ViewSession, error) {
	service, err := load()
	if err != nil {
		return nil, err
	}
	copyService, copyErr := copyLoad()
	if copyErr != nil {
		copyService = service
	}
	executable, err := os.Executable()
	if err != nil || executable == "" {
		executable = "hop"
	}
	prefix := []string{}
	if a.configPath != "" {
		prefix = append(prefix, "--config", a.configPath)
	}
	target := ""
	if len(args) > 0 {
		target = args[0]
	}
	model := tui.NewFiles(tui.FileOptions{
		Service:     service,
		CopyService: copyService,
		Title:       title,
		Initial:     target,
		CatCmd: func(entry string) *exec.Cmd {
			commandArgs := append(append([]string{}, prefix...), kind, "cat", entry)
			return exec.Command(executable, commandArgs...)
		},
		CopyText: actions.Copy,
	})
	return &tui.ViewSession{Model: model, Title: title}, nil
}

func (a *App) menuLinksView(args []string) (*tui.ViewSession, error) {
	cfg, err := a.menuConfig()
	if err != nil {
		return nil, err
	}
	path := a.resolvedConfigPath()
	model := tui.NewLinks(tui.LinkOptions{
		Shortcuts: cfg.Shortcuts,
		Initial:   strings.Join(args, " "),
		OpenURL:   actions.OpenBrowser,
		CopyText:  actions.Copy,
		Save: func(shortcut config.ShortcutConfig) error {
			_, err := config.UpsertShortcut(path, shortcut)
			return err
		},
		Remove: func(name string) error {
			_, err := config.RemoveShortcut(path, name)
			return err
		},
		Reload: func() ([]config.ShortcutConfig, error) {
			cfg, _, err := config.Load(path)
			if err != nil {
				return nil, err
			}
			return cfg.Shortcuts, nil
		},
	})
	return &tui.ViewSession{Model: model, Title: "links"}, nil
}

func (a *App) menuLoginView(args []string) (*tui.ViewSession, error) {
	cfg, err := a.menuConfig()
	if err != nil {
		return nil, err
	}
	configured := map[string]bool{}
	for _, service := range cfg.Login.Services {
		configured[strings.ToLower(service.Name)] = true
	}
	path := a.resolvedConfigPath()
	model := tui.NewLogins(tui.LoginOptions{
		Services:   config.MergeLogins(cfg.Login.Services),
		Configured: configured,
		Save: func(service config.LoginConfig) error {
			_, err := config.UpsertLogin(path, service)
			return err
		},
		Remove: func(name string) error {
			_, err := config.RemoveLogin(path, name)
			return err
		},
		Reload: func() ([]config.LoginConfig, map[string]bool, error) {
			cfg, _, err := config.Load(path)
			if err != nil {
				return nil, nil, err
			}
			names := map[string]bool{}
			for _, service := range cfg.Login.Services {
				names[strings.ToLower(service.Name)] = true
			}
			return config.MergeLogins(cfg.Login.Services), names, nil
		},
	})
	return &tui.ViewSession{Model: model, Title: "logins"}, nil
}

func (a *App) menuSettingsView(args []string) (*tui.ViewSession, error) {
	path := a.resolvedConfigPath()
	load := func() ([]config.OptionSectionView, error) {
		return config.LoadOptionSections(path)
	}
	sections, err := load()
	if err != nil {
		return nil, err
	}
	model := tui.NewSettings(tui.SettingsOptions{
		Sections: visibleSettingsSections(sections),
		Initial:  strings.Join(args, " "),
		Save: func(section string, item map[string]any) error {
			_, err := config.SaveOptionItem(path, section, item)
			return err
		},
		Delete: func(section, name string) error {
			_, err := config.DeleteOptionItem(path, section, name)
			return err
		},
		Reload: func() ([]config.OptionSectionView, error) {
			sections, err := load()
			return visibleSettingsSections(sections), err
		},
	})
	return &tui.ViewSession{Model: model, Title: "settings"}, nil
}

func (a *App) menuFeaturesView(args []string) (*tui.ViewSession, error) {
	cfg, err := a.menuConfig()
	if err != nil {
		return nil, err
	}
	path := a.resolvedConfigPath()
	model := tui.NewFeatures(tui.FeatureOptions{
		Items: featureItems(sourceRows(cfg)),
		Save: func(id string, enabled bool) error {
			_, err := config.UpdateSourceEnabled(path, id, enabled)
			return err
		},
		Reload: func() ([]tui.FeatureItem, error) {
			next, _, err := config.Load(path)
			if err != nil {
				return nil, err
			}
			return featureItems(sourceRows(next)), nil
		},
	})
	return &tui.ViewSession{Model: model, Title: "features"}, nil
}

func (a *App) menuContextsView(args []string) (*tui.ViewSession, error) {
	set, err := a.loadHopContexts()
	if err != nil {
		return nil, err
	}
	activeName := a.contextName
	if activeName == "" {
		activeName = set.DefaultName
	}
	withSet := func(fn func(*config.ContextSet) error) error {
		fresh, err := config.LoadContexts(config.DefaultDir())
		if err != nil {
			return err
		}
		if err := fn(fresh); err != nil {
			return err
		}
		a.contexts = fresh
		return nil
	}
	model := tui.NewHopContexts(tui.HopContextOptions{
		Items:   hopContextItems(set, activeName),
		Default: set.DefaultName,
		Active:  activeName,
		Use: func(name string) error {
			err := withSet(func(fresh *config.ContextSet) error { return fresh.SetDefault(name) })
			if err == nil {
				activeName = name
				a.contextName = name
			}
			return err
		},
		Create: func(name string) error {
			return withSet(func(fresh *config.ContextSet) error {
				_, err := fresh.Create(name)
				return err
			})
		},
		Rename: func(oldName, newName string) error {
			err := withSet(func(fresh *config.ContextSet) error {
				_, err := fresh.Rename(oldName, newName)
				return err
			})
			if err == nil && activeName == oldName {
				activeName = newName
				a.contextName = newName
			}
			return err
		},
		Delete: func(name string) error {
			err := withSet(func(fresh *config.ContextSet) error { return fresh.Delete(name) })
			if err == nil && activeName == name {
				activeName = ""
			}
			return err
		},
		Reload: func() ([]tui.HopContextItem, string, string, error) {
			fresh, err := config.LoadContexts(config.DefaultDir())
			if err != nil {
				return nil, "", "", err
			}
			a.contexts = fresh
			if _, ok := fresh.Find(activeName); !ok {
				activeName = fresh.DefaultName
			}
			a.contextName = activeName
			return hopContextItems(fresh, activeName), fresh.DefaultName, activeName, nil
		},
	})
	return &tui.ViewSession{Model: model, Title: "contexts"}, nil
}

func (a *App) menuDiagnosticsView(args []string) (*tui.ViewSession, error) {
	cfg, err := a.menuConfig()
	if err != nil {
		return nil, err
	}
	engine, err := newDiagEngine(cfg)
	if err != nil {
		return nil, err
	}
	service := servers.New(cfg)
	model := tui.NewDiagnostics(tui.DiagnosticsOptions{
		Engine: engine,
		Apps:   cfg.Apps,
		Live:   true,
		Save: func(entry config.AppConfig) error {
			_, err := config.UpsertApp(a.resolvedConfigPath(), entry)
			return err
		},
		Remove: func(name string) error {
			_, err := config.RemoveApp(a.resolvedConfigPath(), name)
			return err
		},
		Reload: func() ([]config.AppConfig, error) {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return nil, err
			}
			return cfg.Apps, nil
		},
		OpenLog:  appLogOpener(service),
		CopyText: actions.Copy,
	})
	return &tui.ViewSession{Model: model, Title: "diagnostics"}, nil
}
