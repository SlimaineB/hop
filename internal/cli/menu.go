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
		{Label: "VM & server", Desc: "search, inspect, SSH", Args: []string{"vm"}},
		{Label: "Kubernetes pod", Desc: "search pods, logs, metrics, shell", Args: []string{"pod"}},
		{Label: "Application", Desc: "probe apps, add or edit them", Args: []string{"app"}},
		{Label: "Link", Desc: "open configured browser shortcuts", Args: []string{"link"}},
		{Label: "Alias", Desc: "run command or link aliases", Args: []string{"alias", "--list"}},
		{Label: "File", Desc: "browse local, SSH and S3 files", Args: []string{"file"}},
		{Label: "S3 bucket", Desc: "browse buckets and objects", Args: []string{"s3"}},
		{Label: "Login", Desc: "run cloud and provider logins", Args: []string{"login"}},
		{Label: "Diagnostic", Desc: "live application probes", Args: []string{"diag", "apps"}},
		{Label: "Container", Desc: "search, inspect, shell, logs", Args: []string{"containers"}},
		{Label: "Git", Desc: "search, clone, add or remove repos", Args: []string{"git"}},
		{Label: "Package", Desc: "search, add or remove images", Args: []string{"pkg"}},
		{Label: "Ticket", Desc: "search, open or create tickets", Args: []string{"issue"}},
		{Label: "Web UI", Desc: "open the browser cockpit", Args: []string{"web"}},
		{Label: "Context", Desc: "use, add, rename or delete hop contexts", Args: []string{"contexts"}},
		{Label: "Feature", Desc: "enable or disable optional sources", Args: []string{"features"}},
		{Label: "Settings", Desc: "add or edit every config option", Args: []string{"settings"}},
		{Label: "Demo", Desc: "full local demo without Kubernetes", Args: []string{"demo", "--tui"}},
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
		out = append(out, tui.MenuEntry{Label: label, Desc: desc, Args: []string{"alias", alias.Name}})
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
	base := []string{}
	if a.configPath != "" {
		base = append(base, "--config", a.configPath)
	}
	entries := menuEntries()
	if cfg, _, err := config.Load(configPath); err == nil {
		entries = append(aliasMenuEntries(cfg.Aliases), entries...)
	}
	program := tea.NewProgram(
		tui.NewMenu(tui.MenuOptions{
			Entries:    entries,
			Executable: executable,
			BaseArgs:   base,
		}),
		tea.WithAltScreen(),
	)
	_, err = program.Run()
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
