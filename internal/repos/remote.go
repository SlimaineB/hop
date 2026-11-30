package repos

import (
	"context"
	"sort"
	"strings"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/providers/gitlab"
)

// RemoteGroup is a group, organization or workspace returned by a remote
// provider.
type RemoteGroup struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	FullPath    string `json:"full_path"`
	Description string `json:"description,omitempty"`
	WebURL      string `json:"web_url"`
	Visibility  string `json:"visibility,omitempty"`
	Provider    string `json:"provider,omitempty"`
}

// RemoteProject is a repository returned by a remote provider that is not
// necessarily cloned locally.
type RemoteProject struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	Path              string `json:"path"`
	PathWithNamespace string `json:"path_with_namespace"`
	Description       string `json:"description,omitempty"`
	WebURL            string `json:"web_url"`
	HTTPURLToRepo     string `json:"http_url_to_repo"`
	SSHURLToRepo      string `json:"ssh_url_to_repo"`
	DefaultBranch     string `json:"default_branch,omitempty"`
	Visibility        string `json:"visibility,omitempty"`
	StarCount         int    `json:"star_count,omitempty"`
	LastActivityAt    string `json:"last_activity_at,omitempty"`
	Provider          string `json:"provider,omitempty"`
	LocalPath         string `json:"local_path,omitempty"`
}

type remoteClient interface {
	SearchProjects(ctx context.Context, query string, limit int) ([]RemoteProject, error)
	SearchGroups(ctx context.Context, query string, limit int) ([]RemoteGroup, error)
	GroupProjects(ctx context.Context, group, query string, limit int) ([]RemoteProject, error)
}

type gitlabRemote struct {
	id     string
	client *gitlab.Provider
}

func (g *gitlabRemote) SearchProjects(ctx context.Context, query string, limit int) ([]RemoteProject, error) {
	items, err := g.client.SearchProjects(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	projects := make([]RemoteProject, 0, len(items))
	for _, item := range items {
		provider := item.Provider
		if provider == "" {
			provider = g.id
		}
		projects = append(projects, RemoteProject{
			ID:                item.ID,
			Name:              item.Name,
			Path:              item.Path,
			PathWithNamespace: item.PathWithNamespace,
			Description:       item.Description,
			WebURL:            item.WebURL,
			HTTPURLToRepo:     item.HTTPURLToRepo,
			SSHURLToRepo:      item.SSHURLToRepo,
			DefaultBranch:     item.DefaultBranch,
			Visibility:        item.Visibility,
			StarCount:         item.StarCount,
			LastActivityAt:    item.LastActivityAt,
			Provider:          provider,
		})
	}
	return projects, nil
}

func (g *gitlabRemote) SearchGroups(ctx context.Context, query string, limit int) ([]RemoteGroup, error) {
	items, err := g.client.SearchGroups(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	groups := make([]RemoteGroup, 0, len(items))
	for _, item := range items {
		provider := item.Provider
		if provider == "" {
			provider = g.id
		}
		groups = append(groups, RemoteGroup{
			ID:          item.ID,
			Name:        item.Name,
			Path:        item.Path,
			FullPath:    item.FullPath,
			Description: item.Description,
			WebURL:      item.WebURL,
			Visibility:  item.Visibility,
			Provider:    provider,
		})
	}
	return groups, nil
}

func (g *gitlabRemote) GroupProjects(ctx context.Context, group, query string, limit int) ([]RemoteProject, error) {
	items, err := g.client.GroupProjects(ctx, group, query, limit)
	if err != nil {
		return nil, err
	}
	projects := make([]RemoteProject, 0, len(items))
	for _, item := range items {
		provider := item.Provider
		if provider == "" {
			provider = g.id
		}
		projects = append(projects, RemoteProject{
			ID:                item.ID,
			Name:              item.Name,
			Path:              item.Path,
			PathWithNamespace: item.PathWithNamespace,
			Description:       item.Description,
			WebURL:            item.WebURL,
			HTTPURLToRepo:     item.HTTPURLToRepo,
			SSHURLToRepo:      item.SSHURLToRepo,
			DefaultBranch:     item.DefaultBranch,
			Visibility:        item.Visibility,
			StarCount:         item.StarCount,
			LastActivityAt:    item.LastActivityAt,
			Provider:          provider,
		})
	}
	return projects, nil
}

func (s *Service) loadRemotes(cfg *config.Config) {
	if cfg == nil {
		return
	}
	ids := make([]string, 0, len(cfg.Providers))
	for id := range cfg.Providers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		providerCfg := cfg.Providers[id]
		switch providerCfg.Type {
		case "gitlab":
			client, err := gitlab.NewClient(id, providerCfg)
			if err == nil {
				s.remotes = append(s.remotes, &gitlabRemote{id: id, client: client})
			}
		case "github", "gh":
			client, err := newGitHubRemote(id, providerCfg)
			if err == nil {
				s.remotes = append(s.remotes, client)
			}
		case "bitbucket", "bb":
			client, err := newBitbucketRemote(id, providerCfg)
			if err == nil {
				s.remotes = append(s.remotes, client)
			}
		}
	}
}

// RemoteEnabled reports whether at least one remote provider is configured.
func (s *Service) RemoteEnabled() bool {
	return s != nil && len(s.remotes) > 0
}

// SearchRemote finds remote repositories matching the query and marks the ones
// that already exist in the local inventory.
func (s *Service) SearchRemote(ctx context.Context, query string, limit int) ([]RemoteProject, error) {
	if !s.RemoteEnabled() {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	local := s.localIndex()
	projects := make([]RemoteProject, 0, limit)
	seen := map[string]bool{}
	successes := 0
	var lastErr error
	for _, client := range s.remotes {
		items, err := client.SearchProjects(ctx, query, limit)
		if err != nil {
			lastErr = err
			continue
		}
		successes++
		for _, project := range items {
			key := project.WebURL
			if key == "" {
				key = project.Provider + "/" + project.PathWithNamespace
			}
			if key == "" || key == project.Provider+"/" {
				key = project.Provider + "/" + project.Name
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			if project.LocalPath == "" {
				if path, ok := local[repoIdentity(project.WebURL)]; ok {
					project.LocalPath = path
				}
			}
			projects = append(projects, project)
		}
	}
	if successes == 0 && lastErr != nil {
		return nil, lastErr
	}
	sort.SliceStable(projects, func(i, j int) bool {
		if projects[i].LastActivityAt == projects[j].LastActivityAt {
			return strings.ToLower(projects[i].PathWithNamespace) < strings.ToLower(projects[j].PathWithNamespace)
		}
		return projects[i].LastActivityAt > projects[j].LastActivityAt
	})
	if len(projects) > limit {
		projects = projects[:limit]
	}
	return projects, nil
}

// SearchRemoteGroups finds remote groups, organizations or workspaces matching
// the query.
func (s *Service) SearchRemoteGroups(ctx context.Context, query string, limit int) ([]RemoteGroup, error) {
	if !s.RemoteEnabled() {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	groups := make([]RemoteGroup, 0, limit)
	seen := map[string]bool{}
	successes := 0
	var lastErr error
	for _, client := range s.remotes {
		items, err := client.SearchGroups(ctx, query, limit)
		if err != nil {
			lastErr = err
			continue
		}
		successes++
		for _, group := range items {
			key := group.WebURL
			if key == "" {
				key = group.Provider + "/" + group.FullPath
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			groups = append(groups, group)
		}
	}
	if successes == 0 && lastErr != nil {
		return nil, lastErr
	}
	sort.SliceStable(groups, func(i, j int) bool {
		return strings.ToLower(groups[i].FullPath) < strings.ToLower(groups[j].FullPath)
	})
	if len(groups) > limit {
		groups = groups[:limit]
	}
	return groups, nil
}

// SearchRemoteGroupProjects lists the projects of a remote group.
func (s *Service) SearchRemoteGroupProjects(ctx context.Context, group, query string, limit int) ([]RemoteProject, error) {
	if !s.RemoteEnabled() {
		return nil, nil
	}
	if limit <= 0 {
		limit = 100
	}
	local := s.localIndex()
	projects := make([]RemoteProject, 0, limit)
	seen := map[string]bool{}
	successes := 0
	var lastErr error
	for _, client := range s.remotes {
		items, err := client.GroupProjects(ctx, group, query, limit)
		if err != nil {
			lastErr = err
			continue
		}
		successes++
		for _, project := range items {
			key := project.WebURL
			if key == "" {
				key = project.Provider + "/" + project.PathWithNamespace
			}
			if key == "" || key == project.Provider+"/" {
				key = project.Provider + "/" + project.Name
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			if project.LocalPath == "" {
				if path, ok := local[repoIdentity(project.WebURL)]; ok {
					project.LocalPath = path
				}
			}
			projects = append(projects, project)
		}
	}
	if successes == 0 && lastErr != nil {
		return nil, lastErr
	}
	if len(projects) > limit {
		projects = projects[:limit]
	}
	return projects, nil
}

func (s *Service) localIndex() map[string]string {
	index := map[string]string{}
	if s.paths != nil {
		for key, path := range s.paths.All() {
			index[key] = path
		}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, repo := range s.snapshot {
		remote := repo.WebURL
		if remote == "" {
			remote = repo.Remote
		}
		if key := repoIdentity(remote); key != "" {
			index[key] = repo.Path
		}
	}
	return index
}
