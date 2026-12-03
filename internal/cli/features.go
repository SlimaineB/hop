package cli

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/tui"
)

var featureAliases = map[string]string{
	"kubernetes": "pods",
	"k8s":        "pods",
	"cluster":    "pods",
	"clusters":   "pods",
	"jira":       "tickets",
	"atlassian":  "tickets",
}

func canonicalFeature(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if canonical, ok := featureAliases[id]; ok {
		return canonical
	}
	return config.CanonicalSource(id)
}

func requireFeature(cfg *config.Config, id, label string) error {
	if cfg.SourceDisabled(id) {
		return fmt.Errorf("%s is disabled; enable it with: hop features enable %s", label, id)
	}
	return nil
}

func (a *App) newFeaturesCommand() *cobra.Command {
	var asJSON bool
	var asTable bool
	var asTUI bool
	cmd := &cobra.Command{
		Use:     "features [enable|disable|list] [FEATURE...]",
		Aliases: []string{"feature", "sources"},
		Short:   "List, enable or disable optional features",
		Long: `List, enable or disable optional features without deleting their configuration.

In a terminal this opens the feature manager: toggle sources with space or enter.
Otherwise it prints a table.

Features: pods (Kubernetes), servers (VMs/SSH/cloud), files (local/SSH/S3),
s3 (buckets), containers, repos (Git), packages (container images),
deps (Python/npm/Maven/Gradle), tickets
(Jira/GitLab/GitHub/Bitbucket) and shortcuts.

Examples:
  hop features
  hop features disable pods tickets
  hop features enable pods
  hop features disable jira`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, path, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			if asJSON {
				return writeSourceRows(cmd, cfg, path, true)
			}
			interactive := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
			if asTUI || (interactive && !asTable) {
				return a.runFeaturesTUI(cfg, path)
			}
			return writeSourceRows(cmd, cfg, path, false)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	cmd.Flags().BoolVar(&asTable, "table", false, "print the table instead of the TUI")
	cmd.Flags().BoolVar(&asTUI, "tui", false, "open the interactive feature manager")
	var listJSON bool
	list := &cobra.Command{
		Use:   "list",
		Short: "List optional features and their enabled state",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, path, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			return writeSourceRows(cmd, cfg, path, listJSON)
		},
	}
	list.Flags().BoolVar(&listJSON, "json", false, "JSON output")
	cmd.AddCommand(
		list,
		a.newFeaturesToggleCommand(true),
		a.newFeaturesToggleCommand(false),
	)
	return cmd
}

func (a *App) newFeaturesToggleCommand(enabled bool) *cobra.Command {
	verb := "enable"
	if !enabled {
		verb = "disable"
	}
	return &cobra.Command{
		Use:   verb + " FEATURE [FEATURE...]",
		Short: capitalize(verb) + " optional features",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			canonical := make([]string, 0, len(args))
			for _, raw := range args {
				id := canonicalFeature(raw)
				if id == "" {
					return fmt.Errorf("feature id is required")
				}
				canonical = append(canonical, id)
			}
			return a.toggleSources(cmd, canonical, enabled)
		},
	}
}

func featureItems(rows []sourceRow) []tui.FeatureItem {
	items := make([]tui.FeatureItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, tui.FeatureItem{
			ID:        row.ID,
			Title:     row.Title,
			Detail:    row.Detail,
			Selectors: row.Selectors,
			Enabled:   row.Enabled,
			Builtin:   row.Builtin,
		})
	}
	return items
}

func (a *App) runFeaturesTUI(cfg *config.Config, path string) error {
	program := tea.NewProgram(
		tui.NewFeatures(tui.FeatureOptions{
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
		}),
		tea.WithAltScreen(),
	)
	_, err := program.Run()
	return err
}
