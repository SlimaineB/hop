package cli

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/tui"
)

func (a *App) newSettingsCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "settings",
		Aliases: []string{"options", "config-tui"},
		Short:   "Edit hop configuration in a TUI",
		Long: `Open a TUI for almost every configuration option: servers/VMs, apps,
shortcuts, Jira/GitLab/GitHub/Bitbucket providers, Git roots, kubeconfigs, image registries, S3 and
file sources, and plugins.

The same schema drives the web config UI, so both stay consistent. Press a to
add (for example a VM), enter to edit, d to delete, and p to use a preset such
as the GitLab, GitHub and Bitbucket provider presets.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runSettingsTUI()
		},
	}
}

func (a *App) runSettingsTUI() error {
	path := a.resolvedConfigPath()
	load := func() ([]config.OptionSectionView, error) {
		return config.LoadOptionSections(path)
	}
	sections, err := load()
	if err != nil {
		return err
	}
	sections = visibleSettingsSections(sections)
	model := tui.NewSettings(tui.SettingsOptions{
		Sections: sections,
		Save: func(section string, item map[string]any) error {
			_, err := config.SaveOptionItem(path, section, item)
			return err
		},
		Delete: func(section, name string) error {
			_, err := config.DeleteOptionItem(path, section, name)
			return err
		},
		Reload: func() ([]config.OptionSectionView, error) {
			sections, err := load()
			return visibleSettingsSections(sections), err
		},
	})
	_, err = tea.NewProgram(model, tea.WithAltScreen()).Run()
	return err
}

func visibleSettingsSections(sections []config.OptionSectionView) []config.OptionSectionView {
	out := make([]config.OptionSectionView, 0, len(sections))
	for _, section := range sections {
		if section.ID == "workspaces" {
			continue
		}
		out = append(out, section)
	}
	return out
}
