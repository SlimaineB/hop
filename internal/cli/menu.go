package cli

import (
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/term"

	"github.com/SlimaineB/hop/internal/tui"
)

func terminalInteractive() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}

func menuEntries() []tui.MenuEntry {
	return []tui.MenuEntry{
		{Key: "1", Label: "VM & server", Desc: "search, inspect, SSH", Args: []string{"vm"}},
		{Key: "2", Label: "Kubernetes pod", Desc: "search pods, logs, metrics, shell", Args: []string{"pod"}},
		{Key: "3", Label: "Application", Desc: "probe apps, add or edit them", Args: []string{"app"}},
		{Key: "4", Label: "Link", Desc: "open configured browser shortcuts", Args: []string{"link"}},
		{Key: "5", Label: "File", Desc: "browse local and SSH files", Args: []string{"file"}},
		{Key: "6", Label: "S3 bucket", Desc: "browse buckets and objects", Args: []string{"s3"}},
		{Key: "7", Label: "Login", Desc: "run cloud and provider logins", Args: []string{"login"}},
		{Key: "8", Label: "Diagnostic", Desc: "live application probes", Args: []string{"diag", "apps"}},
		{Key: "9", Label: "Container", Desc: "search, inspect, shell, logs", Args: []string{"containers"}},
		{Label: "Repository", Desc: "search, add or remove repositories", Args: []string{"git"}},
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
