package repos

import (
	"context"
	"sort"
	"strings"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/providers/gitlab"
)

// RemoteProject is a GitLab repository that is not necessarily cloned locally.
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
		if providerCfg.Type != "gitlab" {
			continue
		}
		client, err := gitlab.NewClient(id, providerCfg)
		if err != nil {
			continue
		}
		s.remotes = append(s.remotes, client)
	}
}

// RemoteEnabled reports whether a GitLab provider is configured for remote
// repository search.
func (s *Service) RemoteEnabled() bool {
	return s != nil && len(s.remotes) > 0
}

// SearchRemote finds GitLab projects matching the query and marks the ones that
// already exist in the local inventory.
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
		for _, item := range items {
			key := item.WebURL
			if key == "" {
				key = item.PathWithNamespace
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			project := RemoteProject{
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
				Provider:          item.Provider,
			}
			if path, ok := local[strings.ToLower(item.PathWithNamespace)]; ok {
				project.LocalPath = path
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

func (s *Service) localIndex() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	index := make(map[string]string, len(s.snapshot))
	for _, repo := range s.snapshot {
		if repo.WebURL == "" {
			continue
		}
		if _, path, _, ok := parseRemote(repo.WebURL); ok {
			index[strings.ToLower(path)] = repo.Path
		}
	}
	return index
}
