package cli

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/diag"
	"github.com/SlimaineB/hop/internal/tui"
)

func newDiagEngine(cfg *config.Config) (*diag.Engine, error) {
	return diag.NewEngine(cfg.Diagnostics)
}

func runDiagAppsTUI(engine *diag.Engine, apps []config.AppConfig) error {
	program := tea.NewProgram(
		tui.NewDiagnostics(tui.DiagnosticsOptions{
			Engine: engine,
			Apps:   apps,
			Live:   true,
		}),
		tea.WithAltScreen(),
	)
	_, err := program.Run()
	return err
}

func runManagedAppsTUI(a *App, engine *diag.Engine, apps []config.AppConfig) error {
	program := tea.NewProgram(
		tui.NewDiagnostics(tui.DiagnosticsOptions{
			Engine: engine,
			Apps:   apps,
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
			OpenLog: func(path string) tea.Cmd {
				return func() tea.Msg {
					_ = openLocalPath(path)
					return nil
				}
			},
			CopyText: actions.Copy,
		}),
		tea.WithAltScreen(),
	)
	_, err := program.Run()
	return err
}
