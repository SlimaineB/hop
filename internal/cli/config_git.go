package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/configrepo"
)

func (a *App) newConfigGitCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "git",
		Short: "Clone or sync the configuration from a Git repository",
		Long: `Keep the current hop config directory in a Git repository.

The repository must store its hop YAML files at the root. Clone it into the
current config directory (or the --config directory), then use sync after local
config changes to commit the YAML, rebase on the remote and push.`,
	}
	var cloneBranch string
	clone := &cobra.Command{
		Use:     "clone URL",
		Aliases: []string{"set"},
		Short:   "Clone a config repository into the current config directory",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			status, err := configrepo.Clone(cmd.Context(), a.resolvedConfigPath(), args[0], cloneBranch)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "config cloned: %s\n", status.Path)
			return writeConfigGitStatus(cmd, status)
		},
	}
	clone.Flags().StringVar(&cloneBranch, "branch", "", "branch to check out (default: repository HEAD)")

	var syncMessage string
	sync := &cobra.Command{
		Use:   "sync",
		Short: "Commit local YAML, pull and push the config repository",
		Long: `Synchronize the config repository in both directions.

Uncommitted YAML changes require -m/--message; hop commits them before pulling
with rebase and pushing the result. Without local changes, sync only pulls and
pushes already committed work.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			status, err := configrepo.Sync(cmd.Context(), a.resolvedConfigPath(), syncMessage)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "config synced: %s\n", status.Path)
			return writeConfigGitStatus(cmd, status)
		},
	}
	sync.Flags().StringVarP(&syncMessage, "message", "m", "", "commit message for local config changes")

	pull := &cobra.Command{
		Use:   "pull",
		Short: "Fetch and rebase the local config on the remote",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			status, err := configrepo.Pull(cmd.Context(), a.resolvedConfigPath())
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "config updated: %s\n", status.Path)
			return writeConfigGitStatus(cmd, status)
		},
	}
	push := &cobra.Command{
		Use:   "push",
		Short: "Push local config commits to the remote",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			status, err := configrepo.Push(cmd.Context(), a.resolvedConfigPath())
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "config pushed: %s\n", status.Path)
			return writeConfigGitStatus(cmd, status)
		},
	}
	var asJSON bool
	statusCommand := &cobra.Command{
		Use:   "status",
		Short: "Show the config repository state",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			status, err := configrepo.Inspect(cmd.Context(), a.resolvedConfigPath())
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(status)
			}
			if !status.IsRepo {
				fmt.Fprintf(cmd.OutOrStdout(), "%s is not a Git repository\n", status.Path)
				return nil
			}
			return writeConfigGitStatus(cmd, status)
		},
	}
	statusCommand.Flags().BoolVar(&asJSON, "json", false, "JSON output")

	cmd.AddCommand(clone, sync, pull, push, statusCommand)
	return cmd
}

func writeConfigGitStatus(cmd *cobra.Command, status configrepo.Status) error {
	if !status.IsRepo {
		fmt.Fprintf(cmd.OutOrStdout(), "path: %s\n", status.Path)
		return nil
	}
	state := "clean"
	if status.Dirty {
		state = fmt.Sprintf("%d changed YAML file", status.Changes)
		if status.Changes != 1 {
			state += "s"
		}
	}
	parts := []string{state}
	if status.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("%d ahead", status.Ahead))
	}
	if status.Behind > 0 {
		parts = append(parts, fmt.Sprintf("%d behind", status.Behind))
	}
	fmt.Fprintf(cmd.OutOrStdout(), "path: %s\n", status.Path)
	fmt.Fprintf(cmd.OutOrStdout(), "remote: %s\n", firstNonEmptyString(status.Remote, "none"))
	fmt.Fprintf(cmd.OutOrStdout(), "branch: %s\n", firstNonEmptyString(status.Branch, "unknown"))
	fmt.Fprintf(cmd.OutOrStdout(), "state: %s\n", strings.Join(parts, " · "))
	return nil
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

const configGitAutoSyncTimeout = 15 * time.Second

func (a *App) autoSyncStartup(cmd *cobra.Command) {
	if cmd.Parent() != nil && cmd.Name() != "web" && cmd.Name() != "all" {
		return
	}
	cfg, _, err := config.Load(a.resolvedConfigPath())
	if err != nil || !cfg.Git.AutoSyncEnabled() {
		return
	}
	base := cmd.Context()
	if base == nil {
		base = context.Background()
	}
	ctx, cancel := context.WithTimeout(base, configGitAutoSyncTimeout)
	defer cancel()
	status, err := configrepo.Inspect(ctx, a.resolvedConfigPath())
	if err != nil || !status.IsRepo || status.Dirty || status.Remote == "" {
		return
	}
	if _, err := configrepo.Sync(ctx, a.resolvedConfigPath(), ""); err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "hop: warning: config Git auto-sync: %v\n", err)
	}
}
