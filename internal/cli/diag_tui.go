package cli

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/diag"
	"github.com/SlimaineB/hop/internal/servers"
	"github.com/SlimaineB/hop/internal/tui"
)

func newDiagEngine(cfg *config.Config) (*diag.Engine, error) {
	engine, err := diag.NewEngine(cfg.Diagnostics)
	if err != nil {
		return nil, err
	}
	engine.SetRemote(servers.New(cfg))
	return engine, nil
}

func runDiagAppsTUI(engine *diag.Engine, cfg *config.Config, apps []config.AppConfig) error {
	program := tea.NewProgram(
		tui.NewDiagnostics(tui.DiagnosticsOptions{
			Engine:  engine,
			Apps:    apps,
			Live:    true,
			OpenLog: appLogOpener(servers.New(cfg)),
		}),
		tea.WithAltScreen(),
	)
	_, err := program.Run()
	return err
}

func appLogOpener(service *servers.Service) func(path, server string) tea.Cmd {
	return func(path, server string) tea.Cmd {
		if config.IsLocalServer(server) {
			return func() tea.Msg {
				_ = openLocalPath(path)
				return nil
			}
		}
		if service == nil {
			return func() tea.Msg {
				return tui.DiagnosticsStatusMsg{Text: "open log", Err: errors.New("server SSH runner is unavailable")}
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		invocation, err := service.SSHInvocation(ctx, server, "tail -n 200 -f -- "+remoteLogPath(path))
		cancel()
		if err != nil {
			return func() tea.Msg {
				return tui.DiagnosticsStatusMsg{Text: "open log " + server, Err: err}
			}
		}
		cmd := exec.Command(invocation.Program, invocation.Args...)
		if len(invocation.Env) > 0 {
			cmd.Env = invocation.Env
		}
		return tea.ExecProcess(cmd, func(err error) tea.Msg {
			if err != nil {
				return tui.DiagnosticsStatusMsg{Text: "log " + server, Err: err}
			}
			return tui.DiagnosticsStatusMsg{Text: "log " + server + " closed"}
		})
	}
}

func remoteLogPath(path string) string {
	if strings.ContainsAny(path, "*?[") {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", "'\\''") + "'"
}

func runManagedAppsTUI(a *App, engine *diag.Engine, apps []config.AppConfig) error {
	service := servers.New(config.Default())
	if cfg, _, err := config.Load(a.resolvedConfigPath()); err == nil {
		service = servers.New(cfg)
	}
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
			OpenLog:  appLogOpener(service),
			CopyText: actions.Copy,
		}),
		tea.WithAltScreen(),
	)
	_, err := program.Run()
	return err
}
