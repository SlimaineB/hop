package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/servers"
)

func (a *App) newAliasCommand() *cobra.Command {
	var listOnly bool
	var printOnly bool
	var copyOnly bool
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "alias [terms...]",
		Aliases: []string{"aliases"},
		Short:   "Run or open a configured command or link alias",
		Long: `Run or open an alias from the hop config.

Aliases are stored under 'aliases:' and can either define a browser URL or a
shell command. They are matched by name, keywords, description, target and
server. Configured aliases also appear at the top of the general TUI menu.

Examples:
  hop alias
  hop alias restart-api
  hop alias --list
  hop alias --print grafana
  hop alias --copy restart-api`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			if len(args) == 0 || listOnly {
				return printAliases(cmd, config.MatchAliases(cfg.Aliases, args), asJSON)
			}
			hits := config.MatchAliases(cfg.Aliases, args)
			if len(hits) == 0 {
				return fmt.Errorf("no alias matches %q; run 'hop alias --list'", strings.Join(args, " "))
			}
			selected := hits[0]
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(selected)
			}
			alias := selected.Alias
			target := alias.URL
			if alias.Kind() == "command" {
				target = alias.Command
			}
			if copyOnly {
				if err := actions.Copy(target); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "copied %s: %s\n", alias.Name, target)
				return nil
			}
			if printOnly {
				fmt.Fprintln(cmd.OutOrStdout(), target)
				return nil
			}
			if alias.Kind() == "link" {
				if err := actions.OpenBrowser(alias.URL); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "opened %s: %s\n", alias.Name, alias.URL)
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "running %s: %s\n", alias.Name, alias.Command)
			return runAliasCommand(cmd, cfg, alias)
		},
	}
	cmd.Flags().BoolVar(&listOnly, "list", false, "list matching aliases")
	cmd.Flags().BoolVar(&printOnly, "print", false, "print the URL or command instead of running it")
	cmd.Flags().BoolVar(&copyOnly, "copy", false, "copy the URL or command to the clipboard")
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	return cmd
}

func runAliasCommand(cmd *cobra.Command, cfg *config.Config, alias config.AliasConfig) error {
	timeout := alias.Timeout.Get()
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), timeout)
	defer cancel()

	var run *exec.Cmd
	if config.IsLocalServer(alias.Server) {
		run = exec.CommandContext(ctx, "sh", "-c", alias.Command)
	} else {
		service := servers.New(cfg)
		invocation, err := service.SSHInvocation(ctx, alias.Server, alias.Command)
		if err != nil {
			return err
		}
		run = exec.CommandContext(ctx, invocation.Program, invocation.Args...)
		if len(invocation.Env) > 0 {
			run.Env = invocation.Env
		}
	}
	run.Stdin = cmd.InOrStdin()
	run.Stdout = cmd.OutOrStdout()
	run.Stderr = cmd.ErrOrStderr()
	err := run.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("alias %s timed out after %s", alias.Name, timeout)
	}
	if err != nil {
		return fmt.Errorf("alias %s: %w", alias.Name, err)
	}
	return nil
}

func printAliases(cmd *cobra.Command, hits []config.AliasHit, asJSON bool) error {
	if asJSON {
		if hits == nil {
			hits = []config.AliasHit{}
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"aliases": hits})
	}
	if len(hits) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "no aliases match")
		return nil
	}
	writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
	fmt.Fprintln(writer, "NAME\tICON\tKIND\tTARGET\tKEYWORDS\tDESCRIPTION")
	for _, hit := range hits {
		alias := hit.Alias
		target := alias.URL
		if alias.Kind() == "command" {
			target = alias.Command
			if alias.Server != "" && !strings.EqualFold(alias.Server, "local") {
				target = alias.Server + ": " + target
			}
		}
		keywords := strings.Join(alias.Keywords, ",")
		if keywords == "" {
			keywords = "-"
		}
		description := alias.Description
		if description == "" {
			description = "-"
		}
		icon := alias.Icon
		if icon == "" {
			icon = "-"
		}
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\n", alias.Name, icon, alias.Kind(), target, keywords, description)
	}
	return writer.Flush()
}

func (a *App) newConfigAliasCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "alias",
		Short: "Manage command and link aliases",
	}
	var icon string
	var rawURL string
	var command string
	var description string
	var server string
	var extraKeywords []string
	var confirm bool
	var timeout time.Duration
	add := &cobra.Command{
		Use:   "add NAME [keywords...]",
		Short: "Add or update an alias",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			keywords := append(append([]string{}, extraKeywords...), args[1:]...)
			path, err := config.UpsertAlias(a.resolvedConfigPath(), config.AliasConfig{
				Name:        args[0],
				Icon:        icon,
				URL:         rawURL,
				Command:     command,
				Description: description,
				Keywords:    keywords,
				Server:      server,
				Confirm:     confirm,
				Timeout:     config.Duration(timeout),
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "alias saved: %s (%s)\n", args[0], path)
			return nil
		},
	}
	add.Flags().StringVar(&icon, "icon", "", "icon emoji, text or image URL")
	add.Flags().StringVar(&rawURL, "url", "", "browser URL")
	add.Flags().StringVar(&command, "command", "", "shell command to run")
	add.Flags().StringVar(&description, "description", "", "alias description")
	add.Flags().StringSliceVar(&extraKeywords, "keywords", nil, "keywords (comma separated or repeated)")
	add.Flags().StringVar(&server, "server", "", "run the command on a configured server")
	add.Flags().BoolVar(&confirm, "confirm", false, "ask before running in the web UI")
	add.Flags().DurationVar(&timeout, "timeout", 0, "command timeout")

	list := &cobra.Command{
		Use:   "list",
		Short: "List configured aliases",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			return printAliases(cmd, config.MatchAliases(cfg.Aliases, nil), false)
		},
	}
	remove := &cobra.Command{
		Use:   "remove NAME",
		Short: "Remove an alias",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := config.RemoveAlias(a.resolvedConfigPath(), args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "alias removed: %s (%s)\n", args[0], path)
			return nil
		},
	}
	cmd.AddCommand(add, list, remove)
	return cmd
}
