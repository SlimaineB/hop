package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/repos"
	"github.com/SlimaineB/hop/internal/tui"
)

func (a *App) menuGitView(args []string) (*tui.ViewSession, error) {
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
			items = append(items, remoteProjectItems(projects, cfg.Git.Roots, cfg.Git.CloneRoot)...)
			groups, _ := service.SearchRemoteGroups(ctx, "", 100)
			items = append(items, remoteGroupItems(groups)...)
		}
		return items, nil
	}
	cfg, err := a.menuConfig()
	if err != nil {
		return nil, err
	}
	remoteEnabled := repos.New(cfg).RemoteEnabled()
	items, err := load()
	if err != nil {
		return nil, err
	}
	model := tui.NewRepos(tui.RepoOptions{
		Items:         items,
		Initial:       strings.Join(args, " "),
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
			return remoteProjectItems(projects, cfg.Git.Roots, cfg.Git.CloneRoot), nil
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
			items = append(items, remoteProjectItems(projects, cfg.Git.Roots, cfg.Git.CloneRoot)...)
			return items, nil
		},
		SaveProvider: func(name string, provider config.ProviderConfig) error {
			_, err := config.UpsertProvider(a.resolvedConfigPath(), name, provider)
			return err
		},
	})
	return &tui.ViewSession{Model: model, Title: "git"}, nil
}
