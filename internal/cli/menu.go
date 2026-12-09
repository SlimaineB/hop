package cli

import (
	"errors"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/tui"
)

func menuEntries() []tui.MenuEntry {
	return []tui.MenuEntry{
		{Label: "All sources", Desc: "search pods, VMs, repos, images, tickets", Section: "SEARCH", Aliases: []string{"all", "cockpit", "everything"}, Args: []string{"all"}},
		{Label: "Kubernetes pod", Desc: "search pods, logs, metrics, shell", Section: "KUBERNETES", Aliases: []string{"pod", "pods", "kube", "k8s"}, Args: []string{"pod"}},
		{Label: "VM & server", Desc: "search, inspect, SSH", Section: "SERVERS", Aliases: []string{"vm", "vms", "server", "servers", "ssh"}, Args: []string{"vm"}},
		{Label: "Application", Desc: "probe apps, add or edit them", Section: "APPS", Aliases: []string{"app", "apps"}, Args: []string{"app"}},
		{Label: "Git", Desc: "search, clone, add or remove repos", Section: "CODE", Aliases: []string{"git", "repo", "repos", "repository"}, Args: []string{"git"}},
		{Label: "Package", Desc: "search, add or remove images", Section: "CODE", Aliases: []string{"pkg", "pkgs", "package", "packages", "image", "images"}, Args: []string{"pkg"}},
		{Label: "Ticket", Desc: "search, open or create tickets", Section: "WORK", Aliases: []string{"ticket", "tickets", "issue", "issues"}, Args: []string{"issue"}},
		{Label: "Container", Desc: "search, inspect, shell, logs", Section: "OPS", Aliases: []string{"container", "containers", "ctr"}, Args: []string{"containers"}},
		{Label: "Diagnostic", Desc: "live application probes", Section: "OPS", Aliases: []string{"diag", "diagnostic", "diagnostics"}, Args: []string{"diag", "apps"}},
		{Label: "File", Desc: "browse local, SSH and S3 files", Section: "FILES", Aliases: []string{"file", "files", "fs"}, Args: []string{"file"}},
		{Label: "S3 bucket", Desc: "browse buckets and objects", Section: "CLOUD", Aliases: []string{"s3", "bucket", "buckets"}, Args: []string{"s3"}},
		{Label: "Login", Desc: "run cloud and provider logins", Section: "CLOUD", Aliases: []string{"login", "logins"}, Args: []string{"login"}},
		{Label: "Link", Desc: "open configured browser shortcuts", Section: "WEB", Aliases: []string{"link", "links"}, Args: []string{"link"}},
		{Label: "Web UI", Desc: "open the browser cockpit", Section: "WEB", Aliases: []string{"web", "ui"}, Args: []string{"web"}},
		{Label: "Alias", Desc: "run command or link aliases", Section: "SYSTEM", Aliases: []string{"alias", "aliases"}, Args: []string{"alias", "--list"}},
		{Label: "Context", Desc: "use, add, rename or delete hop contexts", Section: "SYSTEM", Aliases: []string{"context", "contexts", "ctx"}, Args: []string{"contexts"}},
		{Label: "Feature", Desc: "enable or disable optional sources", Section: "SYSTEM", Aliases: []string{"feature", "features"}, Args: []string{"features"}},
		{Label: "Settings", Desc: "add or edit every config option", Section: "SYSTEM", Aliases: []string{"settings", "config", "cfg"}, Args: []string{"settings"}},
		{Label: "Demo", Desc: "full local demo without Kubernetes", Section: "SYSTEM", Aliases: []string{"demo", "showcase"}, Args: []string{"demo", "--tui"}},
	}
}

func aliasMenuEntries(aliases []config.AliasConfig) []tui.MenuEntry {
	out := make([]tui.MenuEntry, 0, len(aliases))
	for _, alias := range aliases {
		kind := alias.Kind()
		if kind == "" {
			continue
		}
		desc := "alias · " + kind
		if alias.Description != "" {
			desc += " · " + alias.Description
		}
		label := alias.Name
		if alias.Icon != "" && !config.IsIconURL(alias.Icon) {
			label = alias.Icon + " " + label
		}
		out = append(out, tui.MenuEntry{Label: label, Desc: desc, Section: "ALIASES", Aliases: []string{alias.Name}, Args: []string{"alias", alias.Name}})
	}
	return out
}

func (a *App) runMenuTUI() error {
	configPath := a.resolvedConfigPath()
	if _, err := os.Stat(configPath); errors.Is(err, os.ErrNotExist) {
		created, err := a.runInitTUI(configPath)
		if err != nil {
			return err
		}
		if !created {
			return nil
		}
	}
	executable, err := os.Executable()
	if err != nil || executable == "" {
		executable = "hop"
	}
	baseArgs := func() []string {
		if a.configPath == "" {
			return nil
		}
		return []string{"--config", a.configPath}
	}
	entries := a.menuEntries()
	if cfg, _, err := config.Load(configPath); err == nil {
		entries = append(aliasMenuEntries(cfg.Aliases), entries...)
	}
	program := tea.NewProgram(
		tui.NewMenu(tui.MenuOptions{
			Entries:    entries,
			Executable: executable,
			BaseArgsFn: baseArgs,
		}),
		tea.WithAltScreen(),
	)
	final, err := program.Run()
	if menu, ok := final.(tui.MenuModel); ok {
		menu.Close()
	}
	return err
}

func (a *App) runInitTUI(path string) (bool, error) {
	model := tui.NewInit(tui.InitOptions{
		Path: path,
		Create: func() (string, error) {
			return config.Init(path)
		},
	})
	final, err := tea.NewProgram(model, tea.WithAltScreen()).Run()
	if err != nil {
		return false, err
	}
	if created, ok := final.(tui.InitModel); ok {
		return created.Created(), nil
	}
	return false, nil
}
