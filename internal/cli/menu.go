package cli

import (
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/tui"
)

func menuEntries() []tui.MenuEntry {
	return []tui.MenuEntry{
		{Label: "VM & server", Desc: "search, inspect, SSH", Args: []string{"vm"}},
		{Label: "Kubernetes pod", Desc: "search pods, logs, metrics, shell", Args: []string{"pod"}},
		{Label: "Application", Desc: "probe apps, add or edit them", Args: []string{"app"}},
		{Label: "Link", Desc: "open configured browser shortcuts", Args: []string{"link"}},
		{Label: "File", Desc: "browse local and SSH files", Args: []string{"file"}},
		{Label: "S3 bucket", Desc: "browse buckets and objects", Args: []string{"s3"}},
		{Label: "Login", Desc: "run cloud and provider logins", Args: []string{"login"}},
		{Label: "Diagnostic", Desc: "live application probes", Args: []string{"diag", "apps"}},
		{Label: "Container", Desc: "search, inspect, shell, logs", Args: []string{"containers"}},
		{Label: "Git", Desc: "search, add or remove Git repos", Args: []string{"git"}},
		{Label: "Package", Desc: "search, add or remove images", Args: []string{"pkg"}},
		{Label: "Ticket", Desc: "search, open or create tickets", Args: []string{"issue"}},
		{Label: "Web UI", Desc: "open the browser cockpit", Args: []string{"web"}},
		{Label: "Context", Desc: "use, add, rename or delete hop contexts", Args: []string{"contexts"}},
		{Label: "Feature", Desc: "enable or disable optional sources", Args: []string{"features"}},
		{Label: "Demo", Desc: "full local demo without Kubernetes", Args: []string{"demo", "--tui"}},
	}
}

func (a *App) runMenuTUI() error {
	executable, err := os.Executable()
	if err != nil || executable == "" {
		executable = "hop"
	}
	base := []string{}
	if a.configPath != "" {
		base = append(base, "--config", a.configPath)
	}
	program := tea.NewProgram(
		tui.NewMenu(tui.MenuOptions{
			Entries:    menuEntries(),
			Executable: executable,
			BaseArgs:   base,
		}),
		tea.WithAltScreen(),
	)
	_, err = program.Run()
	return err
}
