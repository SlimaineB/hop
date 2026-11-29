package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"text/tabwriter"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/tui"
)

func (a *App) newLoginCommand() *cobra.Command {
	var (
		list      bool
		asJSON    bool
		printOnly bool
		useTUI    bool
	)
	cmd := &cobra.Command{
		Use:   "login [SERVICE] [args...]",
		Short: "Run a login command for AWS, GitHub, GCloud, Azure, Docker, Vault or a custom service",
		Long: "Run the login command for a service. With no argument an interactive " +
			"menu opens in a terminal so you can browse, run, add, edit and remove " +
			"providers. Builtins (aws, az, docker, gcloud, gh, vault) work out of " +
			"the box and can be overridden in login.services.",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			services := config.MergeLogins(cfg.Login.Services)
			interactive := term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stdin.Fd()))
			if len(args) == 0 && !list && !asJSON && !printOnly {
				if useTUI || interactive {
					return a.runLoginTUI(cfg.Login.Services)
				}
			}
			if list || len(args) == 0 {
				return printLogins(cmd, services, asJSON)
			}
			service, ok := findLogin(services, args[0])
			if !ok {
				names := make([]string, 0, len(services))
				for _, item := range services {
					names = append(names, item.Name)
				}
				return fmt.Errorf("unknown login service %q (available: %s)", args[0], strings.Join(names, ", "))
			}
			extra := args[1:]
			full := service.Command
			if len(extra) > 0 {
				full += " " + shellJoin(extra)
			}
			if printOnly {
				fmt.Fprintln(cmd.OutOrStdout(), full)
				return nil
			}
			return runLoginCommand(cmd, service, full)
		},
	}
	cmd.Flags().BoolVar(&list, "list", false, "list available login services")
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output for --list")
	cmd.Flags().BoolVar(&printOnly, "print", false, "print the command instead of running it")
	cmd.Flags().BoolVar(&useTUI, "tui", false, "open the interactive login TUI (default with no args in a terminal)")
	return cmd
}

func (a *App) runLoginTUI(configured []config.LoginConfig) error {
	configuredNames := map[string]bool{}
	for _, service := range configured {
		configuredNames[strings.ToLower(service.Name)] = true
	}
	program := tea.NewProgram(
		tui.NewLogins(tui.LoginOptions{
			Services:   config.MergeLogins(configured),
			Configured: configuredNames,
			Save: func(service config.LoginConfig) error {
				_, err := config.UpsertLogin(a.resolvedConfigPath(), service)
				return err
			},
			Remove: func(name string) error {
				_, err := config.RemoveLogin(a.resolvedConfigPath(), name)
				return err
			},
			Reload: func() ([]config.LoginConfig, map[string]bool, error) {
				cfg, _, err := config.Load(a.resolvedConfigPath())
				if err != nil {
					return nil, nil, err
				}
				names := map[string]bool{}
				for _, service := range cfg.Login.Services {
					names[strings.ToLower(service.Name)] = true
				}
				return config.MergeLogins(cfg.Login.Services), names, nil
			},
		}),
		tea.WithAltScreen(),
	)
	_, err := program.Run()
	return err
}

func printLogins(cmd *cobra.Command, services []config.LoginConfig, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"services": services})
	}
	writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
	fmt.Fprintln(writer, "NAME\tTITLE\tCOMMAND\tDESCRIPTION")
	for _, service := range services {
		description := service.Description
		if description == "" {
			description = "-"
		}
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", service.Name, service.Title, service.Command, description)
	}
	return writer.Flush()
}

func findLogin(services []config.LoginConfig, name string) (config.LoginConfig, bool) {
	for _, service := range services {
		if strings.EqualFold(service.Name, name) {
			return service, true
		}
	}
	return config.LoginConfig{}, false
}

func runLoginCommand(cmd *cobra.Command, service config.LoginConfig, full string) error {
	process := exec.CommandContext(cmd.Context(), "sh", "-c", full)
	process.Stdin = os.Stdin
	process.Stdout = os.Stdout
	process.Stderr = os.Stderr
	if err := process.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 127 {
			return fmt.Errorf("login %s: command not found — install it or edit login.services[].command", service.Name)
		}
		return fmt.Errorf("login %s: %w", service.Name, err)
	}
	return nil
}

func shellJoin(args []string) string {
	parts := make([]string, len(args))
	for i, arg := range args {
		parts[i] = shellQuote(arg)
	}
	return strings.Join(parts, " ")
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	if !strings.ContainsAny(value, " \t\n'\"\\$`&|;<>()*?[]#~") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
