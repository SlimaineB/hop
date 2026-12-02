package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/plugin"
	containerregistry "github.com/SlimaineB/hop/internal/registry"
	"github.com/SlimaineB/hop/internal/repos"
	"github.com/SlimaineB/hop/internal/tui"
)

func (a *App) newAllCommand() *cobra.Command {
	var asJSON bool
	var plain bool
	var live bool
	var tickets bool
	cmd := &cobra.Command{
		Use:     "all [terms...]",
		Aliases: []string{"cockpit", "everything"},
		Short:   "Search every configured source in one cockpit",
		Long: `Search pods, VMs, repositories, packages, tickets, shortcuts and external
plugins at once. Use selectors to focus one source: vm, git, pkg, ticket, link.

In a terminal this opens the unified cockpit TUI with live watch. Otherwise it
prints grouped results.`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			applyRuntimeOverrides(cfg, a.flags)
			service, err := app.New(cfg)
			if err != nil {
				return err
			}
			defer service.Close()

			query := strings.Join(args, " ")
			interactive := term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stdin.Fd()))
			if asJSON || plain || !interactive {
				launcher := newWebLauncher(service, cfg, a.resolvedConfigPath())
				defer launcher.Close()
				return a.printCockpit(cmd, launcher.plugins, query, asJSON, plain, tickets)
			}
			return a.runAllTUI(service, cfg, query, live, tickets)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	cmd.Flags().BoolVar(&plain, "plain", false, "one tab-separated line per result")
	cmd.Flags().BoolVar(&live, "live", true, "watch local snapshots while the TUI is open")
	cmd.Flags().BoolVar(&tickets, "tickets", false, "include network ticket searches")
	return cmd
}

func (a *App) printCockpit(cmd *cobra.Command, registry *plugin.Registry, query string, asJSON, plain, tickets bool) error {
	if registry == nil || len(registry.Sources()) == 0 {
		return fmt.Errorf("no search sources enabled; inspect with 'hop config sources'")
	}
	request := plugin.Query{
		Raw:            query,
		Limit:          60,
		IncludeNetwork: tickets || plugin.HasSelector(query, "ticket", "tickets", "issue", "issues"),
	}
	response := registry.Search(cmd.Context(), request)
	if asJSON {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(response)
	}
	if plain {
		writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
		fmt.Fprintln(writer, "SECTION\tID\tTITLE\tSUBTITLE\tURL\tCOPY")
		for _, section := range response.Sections {
			for _, item := range section.Items {
				fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\n",
					section.Kind, item.ID, item.Title, dash(item.Subtitle), dash(item.URL), dash(item.Copy))
			}
		}
		return writer.Flush()
	}
	out := cmd.OutOrStdout()
	if len(response.Sections) == 0 {
		fmt.Fprintln(out, "no results")
	}
	for _, section := range response.Sections {
		fmt.Fprintf(out, "\n%s (%d)\n", section.Title, len(section.Items))
		writer := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(writer, "  NAME\tDETAIL\tPROVIDER\tURL")
		for _, item := range section.Items {
			detail := item.Subtitle
			if detail == "" {
				detail = item.Description
			}
			fmt.Fprintf(writer, "  %s\t%s\t%s\t%s\n", item.Title, dash(detail), dash(item.Badge), dash(item.URL))
		}
		if err := writer.Flush(); err != nil {
			return err
		}
		for _, itemErr := range section.Errors {
			fmt.Fprintf(out, "  warning: %s\n", itemErr)
		}
	}
	if len(response.Errors) > 0 {
		fmt.Fprintf(cmd.ErrOrStderr(), "hop: %d source warning(s)\n", len(response.Errors))
	}
	return nil
}

func (a *App) runAllTUI(service *app.Service, cfg *config.Config, query string, live, tickets bool) error {
	launcher := newWebLauncher(service, cfg, a.resolvedConfigPath())
	launcher.setContextInfo(a.contextName, a.contextInfos())
	return runUnifiedTUI(launcher.plugins, launcher, query, live, tickets)
}

func runUnifiedTUI(registry *plugin.Registry, launcher *webLauncher, query string, live, tickets bool) error {
	if registry == nil || len(registry.Sources()) == 0 {
		return fmt.Errorf("no search sources enabled; inspect with 'hop config sources'")
	}
	defer launcher.Close()
	program := tea.NewProgram(
		tui.NewUnified(tui.UnifiedOptions{
			Registry: registry,
			Initial:  query,
			Limit:    80,
			Live:     live,
			Tickets:  tickets,
			OpenWeb:  launcher.OpenQuery,
		}),
		tea.WithAltScreen(),
	)
	_, err := program.Run()
	return err
}

func (a *App) newGitCommand() *cobra.Command {
	var asJSON bool
	var asTable bool
	var asTUI bool
	var refresh bool
	var links bool
	cmd := &cobra.Command{
		Use:     "git [terms...]",
		Aliases: []string{"repos", "repo", "repository", "repositories"},
		Short:   "Search, clone and manage Git repositories",
		Long: `Search local Git repositories discovered under the configured roots.

When a GitLab, GitHub or Bitbucket provider is configured, remote projects and
groups are searched too and shown in the same list. Local clones are remembered in the hop cache so
already-cloned projects are flagged. In a terminal this opens the interactive
manager: c clones a project, enter expands a group and P adds any provider.
Use --table or --json for non-interactive output.`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			if err := requireFeature(cfg, "repos", "Git repositories"); err != nil {
				return err
			}
			query := strings.Join(args, " ")
			interactive := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
			if (asTUI || interactive) && !asJSON && !asTable && !links && !refresh {
				return a.runReposTUI(query)
			}
			service := repos.New(cfg)
			if !service.Enabled() && !service.RemoteEnabled() {
				return fmt.Errorf("no Git roots or remote provider configured; add git.roots or a GitLab, GitHub or Bitbucket provider to %s", a.resolvedConfigPath())
			}
			if refresh && service.Enabled() {
				if _, err := service.Refresh(cmd.Context()); err != nil {
					return err
				}
			}
			var hits []repos.Hit
			if service.Enabled() {
				hits, err = service.Search(cmd.Context(), query, 200)
				if err != nil {
					return err
				}
			}
			var remoteHits []repos.RemoteProject
			var groups []repos.RemoteGroup
			if service.RemoteEnabled() {
				if remoteHits, err = service.SearchRemote(cmd.Context(), query, 200); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: remote projects: %v\n", err)
				}
				if groups, err = service.SearchRemoteGroups(cmd.Context(), query, 100); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: remote groups: %v\n", err)
				}
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{
					"repos":         hits,
					"remote_repos":  remoteHits,
					"remote_groups": groups,
				})
			}
			out := cmd.OutOrStdout()
			if len(hits) == 0 && len(remoteHits) == 0 && len(groups) == 0 {
				fmt.Fprintln(out, "no repositories found")
				return nil
			}
			if len(hits) > 0 {
				writer := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
				fmt.Fprintln(writer, "NAME\tBRANCH\tSTATE\tCOMMIT\tSUBJECT\tPROVIDER\tPATH")
				for _, hit := range hits {
					state := "clean"
					if hit.Repo.Dirty {
						state = fmt.Sprintf("%d changed", hit.Repo.Changed)
					}
					if hit.Repo.Ahead > 0 {
						state += fmt.Sprintf(" +%d", hit.Repo.Ahead)
					}
					if hit.Repo.Behind > 0 {
						state += fmt.Sprintf(" -%d", hit.Repo.Behind)
					}
					fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
						hit.Repo.Name, dash(hit.Repo.Branch), state, dash(hit.Repo.CommitShort),
						dash(hit.Repo.Subject), dash(hit.Repo.Provider), hit.Repo.Path)
				}
				if err := writer.Flush(); err != nil {
					return err
				}
				if links {
					for _, hit := range hits {
						fmt.Fprintf(out, "\n%s\n", hit.Repo.Path)
						fmt.Fprintf(out, "  repo:   %s\n", dash(hit.Repo.Links.Repo))
						fmt.Fprintf(out, "  branch: %s\n", dash(hit.Repo.Links.Branch))
						fmt.Fprintf(out, "  commit: %s\n", dash(hit.Repo.Links.Commit))
						fmt.Fprintf(out, "  MRs:    %s\n", dash(hit.Repo.Links.MergeRequests))
						fmt.Fprintf(out, "  new MR: %s\n", dash(hit.Repo.Links.NewMergeRequest))
					}
				}
			}
			if len(groups) > 0 {
				if len(hits) > 0 {
					fmt.Fprintln(out)
				}
				writer := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
				fmt.Fprintln(writer, "GROUP\tFULL PATH\tVISIBILITY\tPROVIDER\tWEB")
				for _, group := range groups {
					fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\n",
						group.Name, group.FullPath, dash(group.Visibility), dash(group.Provider), dash(group.WebURL))
				}
				if err := writer.Flush(); err != nil {
					return err
				}
			}
			if len(remoteHits) > 0 {
				if len(hits) > 0 || len(groups) > 0 {
					fmt.Fprintln(out)
				}
				writer := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
				fmt.Fprintln(writer, "NAME\tPATH\tVISIBILITY\tUPDATED\tLOCAL\tCLONE")
				for _, project := range remoteHits {
					clone := project.SSHURLToRepo
					if clone == "" {
						clone = project.HTTPURLToRepo
					}
					local := project.LocalPath
					if local == "" {
						local = "-"
					}
					fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\n",
						project.Name, project.PathWithNamespace, dash(project.Visibility),
						dash(shortTimestamp(project.LastActivityAt)), local, dash(clone))
				}
				if err := writer.Flush(); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	cmd.Flags().BoolVar(&asTable, "table", false, "print a table instead of the TUI")
	cmd.Flags().BoolVar(&asTUI, "tui", false, "open the interactive repository manager")
	cmd.Flags().BoolVar(&refresh, "refresh", false, "rescan Git roots before searching")
	cmd.Flags().BoolVar(&links, "links", false, "print repository, branch, commit and MR links")
	return cmd
}

func (a *App) runReposTUI(initial string) error {
	load := func() ([]tui.RepoItem, error) {
		cfg, _, err := config.Load(a.resolvedConfigPath())
		if err != nil {
			return nil, err
		}
		service := repos.New(cfg)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var items []tui.RepoItem
		if service.Enabled() {
			hits, err := service.Search(ctx, "", 500)
			if err != nil {
				return nil, err
			}
			items = append(items, repoItems(hits)...)
		}
		if service.RemoteEnabled() {
			projects, _ := service.SearchRemote(ctx, "", 200)
			items = append(items, remoteProjectItems(projects, cfg.Git.Roots)...)
			groups, _ := service.SearchRemoteGroups(ctx, "", 100)
			items = append(items, remoteGroupItems(groups)...)
		}
		return items, nil
	}
	cfg, _, err := config.Load(a.resolvedConfigPath())
	if err != nil {
		return err
	}
	remoteEnabled := repos.New(cfg).RemoteEnabled()
	items, err := load()
	if err != nil {
		return err
	}
	model := tui.NewRepos(tui.RepoOptions{
		Items:         items,
		Initial:       initial,
		RemoteEnabled: remoteEnabled,
		OpenURL:       actions.OpenBrowser,
		CopyText:      actions.Copy,
		OpenPath:      openLocalPath,
		Add: func(path string, root bool) error {
			_, err := config.AddGitPath(a.resolvedConfigPath(), path, root)
			return err
		},
		Remove: a.removeGitPath,
		Reload: load,
		Clone: func(item tui.RepoItem, dest string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			service := repos.New(cfg)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			if err := service.Clone(ctx, item.CloneURL, dest); err != nil {
				return err
			}
			if _, err := config.AddGitPath(a.resolvedConfigPath(), dest, false); err != nil {
				return fmt.Errorf("cloned to %s but could not add it to git.repos: %w", dest, err)
			}
			return nil
		},
		LoadGroup: func(item tui.RepoItem) ([]tui.RepoItem, error) {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return nil, err
			}
			service := repos.New(cfg)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			projects, err := service.SearchRemoteGroupProjects(ctx, item.Path, "", 200)
			if err != nil {
				return nil, err
			}
			return remoteProjectItems(projects, cfg.Git.Roots), nil
		},
		RemoteSearch: func(query string) ([]tui.RepoItem, error) {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return nil, err
			}
			service := repos.New(cfg)
			if !service.RemoteEnabled() {
				return nil, fmt.Errorf("no remote provider configured; press P to add one")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			projects, projectErr := service.SearchRemote(ctx, query, 200)
			groups, groupErr := service.SearchRemoteGroups(ctx, query, 100)
			if projectErr != nil && groupErr != nil {
				return nil, projectErr
			}
			items := remoteGroupItems(groups)
			items = append(items, remoteProjectItems(projects, cfg.Git.Roots)...)
			return items, nil
		},
		SaveProvider: func(name string, provider config.ProviderConfig) error {
			_, err := config.UpsertProvider(a.resolvedConfigPath(), name, provider)
			return err
		},
	})
	_, err = tea.NewProgram(model, tea.WithAltScreen()).Run()
	return err
}

func repoItems(hits []repos.Hit) []tui.RepoItem {
	items := make([]tui.RepoItem, 0, len(hits))
	for _, hit := range hits {
		repo := hit.Repo
		state := "clean"
		if repo.Dirty {
			state = fmt.Sprintf("%d changed", repo.Changed)
		}
		if repo.Ahead > 0 {
			state += fmt.Sprintf(" +%d", repo.Ahead)
		}
		if repo.Behind > 0 {
			state += fmt.Sprintf(" -%d", repo.Behind)
		}
		url := repo.WebURL
		if url == "" {
			url = repo.Links.Repo
		}
		items = append(items, tui.RepoItem{
			Name:     repo.Name,
			Path:     repo.Path,
			Branch:   repo.Branch,
			State:    state,
			Commit:   repo.CommitShort,
			Subject:  repo.Subject,
			Provider: repo.Provider,
			WebURL:   url,
			Remote:   repo.Remote,
		})
	}
	return items
}

func remoteProjectItems(projects []repos.RemoteProject, roots []string) []tui.RepoItem {
	items := make([]tui.RepoItem, 0, len(projects))
	for _, project := range projects {
		clone := project.SSHURLToRepo
		if clone == "" {
			clone = project.HTTPURLToRepo
		}
		state := "remote"
		if project.LocalPath != "" {
			state = "cloned"
		}
		items = append(items, tui.RepoItem{
			Name:          project.Name,
			Path:          project.PathWithNamespace,
			Branch:        project.DefaultBranch,
			State:         state,
			Subject:       project.Description,
			Provider:      project.Provider,
			WebURL:        project.WebURL,
			Remote:        clone,
			RemoteProject: true,
			CloneURL:      clone,
			LocalPath:     project.LocalPath,
			ClonePath:     cloneDestination(roots, project.PathWithNamespace),
		})
	}
	return items
}

func remoteGroupItems(groups []repos.RemoteGroup) []tui.RepoItem {
	items := make([]tui.RepoItem, 0, len(groups))
	for _, group := range groups {
		items = append(items, tui.RepoItem{
			Name:     group.Name,
			Path:     group.FullPath,
			State:    "group",
			Subject:  group.Description,
			Provider: group.Provider,
			WebURL:   group.WebURL,
			Group:    true,
		})
	}
	return items
}

func cloneDestination(roots []string, pathWithNamespace string) string {
	base := ""
	if len(roots) > 0 {
		base = strings.TrimSpace(config.ExpandPath(roots[0]))
	}
	if base == "" {
		if home, err := os.UserHomeDir(); err == nil {
			base = home
		}
	}
	path := filepath.FromSlash(strings.Trim(strings.TrimSpace(pathWithNamespace), "/"))
	if base == "" {
		return path
	}
	return filepath.Join(base, path)
}

func (a *App) removeGitPath(path string) error {
	cfg, _, err := config.Load(a.resolvedConfigPath())
	if err != nil {
		return err
	}
	for _, repo := range cfg.Git.Repos {
		if config.SamePath(repo, path) {
			_, err := config.RemoveGitPath(a.resolvedConfigPath(), path, false)
			return err
		}
	}
	if root, ok := config.FindGitRoot(cfg.Git.Roots, path); ok {
		_, err := config.RemoveGitPath(a.resolvedConfigPath(), root, true)
		return err
	}
	return fmt.Errorf("%s is not configured in git.repos or git.roots", path)
}

func shortTimestamp(value string) string {
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(value))
	if err != nil {
		return value
	}
	return shortAge(time.Since(parsed))
}

func (a *App) newPkgCommand() *cobra.Command {
	var asJSON bool
	var asTable bool
	var asTUI bool
	cmd := &cobra.Command{
		Use:     "pkg [terms...]",
		Aliases: []string{"packages", "package"},
		Short:   "Search container images and packages",
		Long: `Search container images in GHCR, GitLab, Docker Hub and custom registries,
plus images detected in your pods. Tags are fetched on demand. Container
registry endpoints are managed separately with hop registries.`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			if err := requireFeature(cfg, "packages", "packages"); err != nil {
				return err
			}
			query := strings.Join(args, " ")
			interactive := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
			if (asTUI || interactive) && !asJSON && !asTable {
				return a.runPackagesTUI(query)
			}
			service := containerregistry.New(cfg)
			hits, warnings, err := service.Search(cmd.Context(), query, 100)
			if err != nil {
				return err
			}
			for _, warning := range warnings {
				fmt.Fprintf(cmd.ErrOrStderr(), "hop: warning: %s\n", warning)
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{
					"packages": hits,
					"warnings": warnings,
				})
			}
			if len(hits) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no packages found")
				return nil
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(writer, "IMAGE\tREGISTRY\tTYPE\tPROVIDER\tTAGS\tPULL")
			for _, hit := range hits {
				fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\n",
					hit.Image.Repository, hit.Image.Registry, dash(hit.Image.Type), dash(hit.Image.Provider),
					dash(strings.Join(hit.Image.Tags, ",")), dash(hit.Image.Pull))
			}
			return writer.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	cmd.Flags().BoolVar(&asTable, "table", false, "print a table instead of the TUI")
	cmd.Flags().BoolVar(&asTUI, "tui", false, "open the interactive package manager")
	return cmd
}

func (a *App) runPackagesTUI(initial string) error {
	loadConfig := func() (*config.Config, error) {
		cfg, _, err := config.Load(a.resolvedConfigPath())
		return cfg, err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	service := containerregistry.New(cfg)
	explicit := map[string]bool{}
	for _, image := range cfg.Packages.Images {
		explicit[strings.TrimSpace(image)] = true
	}
	items, _, err := service.SearchLocal("", 200)
	if err != nil {
		return err
	}
	load := func() ([]tui.PackageItem, error) {
		cfg, err := loadConfig()
		if err != nil {
			return nil, err
		}
		service := containerregistry.New(cfg)
		hits, _, err := service.Search(context.Background(), "", 200)
		if err != nil {
			return nil, err
		}
		explicit := map[string]bool{}
		for _, image := range cfg.Packages.Images {
			explicit[strings.TrimSpace(image)] = true
		}
		return packageItems(hits, explicit), nil
	}
	model := tui.NewPackages(tui.PackageOptions{
		Items:        packageItems(items, explicit),
		Initial:      initial,
		PackagesOnly: true,
		OpenURL:      actions.OpenBrowser,
		CopyText:     actions.Copy,
		Add: func(image string) error {
			_, err := config.AddPackageImage(a.resolvedConfigPath(), image)
			return err
		},
		Remove: func(image string) error {
			_, err := config.RemovePackageImage(a.resolvedConfigPath(), image)
			return err
		},
		Reload: load,
	})
	_, err = tea.NewProgram(model, tea.WithAltScreen()).Run()
	return err
}

func (a *App) newRegistriesCommand() *cobra.Command {
	var asJSON bool
	var asTable bool
	var asTUI bool
	cmd := &cobra.Command{
		Use:     "registries",
		Aliases: []string{"registry", "container-registries"},
		Short:   "Manage container registry endpoints",
		Long: `List, add, edit and remove container registry endpoints from
container_registries. In a terminal this opens a dedicated registry manager;
package search stays in hop pkg.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			if err := requireFeature(cfg, "packages", "packages"); err != nil {
				return err
			}
			interactive := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
			if (asTUI || interactive) && !asJSON && !asTable {
				return a.runRegistriesTUI()
			}
			items := packageRegistries(cfg)
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"registries": items})
			}
			if len(items) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no container registries configured")
				return nil
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(writer, "NAME\tHOST\tTYPE\tUSERNAME\tTOKEN_ENV\tIMAGES")
			for _, item := range items {
				fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\n",
					dash(item.Name), dash(item.Host), dash(item.Type), dash(item.Username),
					dash(item.TokenEnv), dash(strings.Join(item.Images, ",")))
			}
			return writer.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	cmd.Flags().BoolVar(&asTable, "table", false, "print a table instead of the TUI")
	cmd.Flags().BoolVar(&asTUI, "tui", false, "open the interactive registry manager")
	return cmd
}

func (a *App) runRegistriesTUI() error {
	loadConfig := func() (*config.Config, error) {
		cfg, _, err := config.Load(a.resolvedConfigPath())
		return cfg, err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	model := tui.NewRegistries(tui.PackageOptions{
		Registries: packageRegistries(cfg),
		SaveRegistry: func(item map[string]any) error {
			_, err := config.SaveOptionItem(a.resolvedConfigPath(), "container_registries", item)
			return err
		},
		DeleteRegistry: func(name string) error {
			_, err := config.DeleteOptionItem(a.resolvedConfigPath(), "container_registries", name)
			return err
		},
		ReloadRegistries: func() ([]tui.RegistryItem, error) {
			cfg, err := loadConfig()
			if err != nil {
				return nil, err
			}
			return packageRegistries(cfg), nil
		},
	})
	_, err = tea.NewProgram(model, tea.WithAltScreen()).Run()
	return err
}

func packageRegistries(cfg *config.Config) []tui.RegistryItem {
	if cfg == nil {
		return nil
	}
	items := make([]tui.RegistryItem, 0, len(cfg.ContainerRegistries))
	for _, registry := range cfg.ContainerRegistries {
		items = append(items, tui.RegistryItem{
			Name:        registry.Name,
			Host:        registry.Host,
			Type:        registry.Type,
			Username:    registry.Username,
			UsernameEnv: registry.UsernameEnv,
			TokenEnv:    registry.TokenEnv,
			Images:      append([]string(nil), registry.Images...),
		})
	}
	return items
}

func packageItems(hits []containerregistry.Hit, explicit map[string]bool) []tui.PackageItem {
	items := make([]tui.PackageItem, 0, len(hits))
	for _, hit := range hits {
		image := hit.Image
		url := image.WebURL
		if url == "" {
			url = image.Links.Web
		}
		items = append(items, tui.PackageItem{
			Image:      image.Reference,
			Registry:   image.Registry,
			Repository: image.Repository,
			Type:       image.Type,
			Provider:   image.Provider,
			Tags:       strings.Join(image.Tags, ", "),
			Pull:       image.Pull,
			WebURL:     url,
			Explicit:   explicit[strings.TrimSpace(image.Reference)],
		})
	}
	return items
}
