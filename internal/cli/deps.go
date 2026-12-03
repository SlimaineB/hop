package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/deps"
)

func (a *App) newDepsCommand() *cobra.Command {
	var asJSON bool
	var refresh bool
	cmd := &cobra.Command{
		Use:     "deps [terms...]",
		Aliases: []string{"dependencies", "dependency"},
		Short:   "Search project dependencies",
		Long: `Search Python, npm, Maven and Gradle dependencies in local projects under
the configured git.roots and git.repos. Supported manifests are requirements*.txt,
pyproject.toml, package.json, pom.xml, build.gradle and build.gradle.kts.`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			if err := requireFeature(cfg, "deps", "Packages"); err != nil {
				return err
			}
			service := deps.New(cfg)
			if !service.Enabled() {
				return fmt.Errorf("no Git roots or repos configured; add git.roots or git.repos to %s", a.resolvedConfigPath())
			}
			if refresh {
				if _, err := service.Refresh(cmd.Context()); err != nil {
					return err
				}
			}
			hits, err := service.Search(cmd.Context(), strings.Join(args, " "), 500)
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"dependencies": hits})
			}
			if len(hits) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no packages found")
				return nil
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(writer, "PACKAGE\tVERSION\tECOSYSTEM\tSCOPE\tMANIFEST")
			for _, hit := range hits {
				item := hit.Dependency
				fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\n",
					item.Name, dash(item.Version), item.Ecosystem, dash(item.Scope), item.Manifest)
			}
			return writer.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "rescan manifests before searching")
	return cmd
}
