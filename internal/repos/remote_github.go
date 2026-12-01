package repos

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/secret"
)

type githubRemote struct {
	id      string
	apiURL  string
	token   string
	groups  []string
	client  *http.Client
	headers map[string]string
}

type githubRepo struct {
	ID              int    `json:"id"`
	Name            string `json:"name"`
	FullName        string `json:"full_name"`
	Description     string `json:"description"`
	HTMLURL         string `json:"html_url"`
	CloneURL        string `json:"clone_url"`
	SSHURL          string `json:"ssh_url"`
	DefaultBranch   string `json:"default_branch"`
	Visibility      string `json:"visibility"`
	Private         bool   `json:"private"`
	StargazersCount int    `json:"stargazers_count"`
	UpdatedAt       string `json:"updated_at"`
}

type githubOrg struct {
	ID          int    `json:"id"`
	Login       string `json:"login"`
	Name        string `json:"name"`
	Description string `json:"description"`
	HTMLURL     string `json:"html_url"`
}

type githubRepoSearch struct {
	Items []githubRepo `json:"items"`
}

func newGitHubRemote(id string, cfg config.ProviderConfig) (*githubRemote, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = "https://github.com"
	}
	parsed, err := url.Parse(base)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("GitHub provider %q: invalid base_url %q", id, cfg.BaseURL)
	}
	apiURL := ""
	switch {
	case parsed.Host == "api.github.com":
		apiURL = base
	case strings.Contains(parsed.Path, "/api/"):
		apiURL = base
	case parsed.Host == "github.com" || parsed.Host == "www.github.com":
		apiURL = "https://api.github.com"
	default:
		apiURL = base + "/api/v3"
	}
	tokenEnv := strings.TrimSpace(cfg.TokenEnv)
	if tokenEnv == "" {
		tokenEnv = "GITHUB_TOKEN"
	}
	token, err := secret.Resolve(context.Background(), secret.Spec{
		Literal:    cfg.Token,
		Env:        tokenEnv,
		DefaultEnv: "GH_TOKEN",
		Command:    cfg.TokenCommand,
		Timeout:    cfg.Timeout.Get(),
	})
	if err != nil {
		return nil, fmt.Errorf("GitHub provider %q: %w", id, err)
	}
	timeout := cfg.Timeout.Get()
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	headers := map[string]string{
		"X-GitHub-Api-Version": "2022-11-28",
	}
	if token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	return &githubRemote{
		id:      id,
		apiURL:  apiURL,
		token:   token,
		groups:  cleanRemoteList(cfg.Groups),
		client:  &http.Client{Timeout: timeout},
		headers: headers,
	}, nil
}

func (g *githubRemote) SearchProjects(ctx context.Context, query string, limit int) ([]RemoteProject, error) {
	limit = clampRemoteLimit(limit, 100)
	query = strings.TrimSpace(query)
	var repos []githubRepo
	switch {
	case len(g.groups) > 0:
		for _, group := range g.groups {
			items, err := g.searchOrgRepos(ctx, group, query, limit)
			if err != nil {
				continue
			}
			repos = append(repos, items...)
		}
	case query != "":
		items, err := g.searchRepos(ctx, query, limit)
		if err != nil {
			return nil, err
		}
		repos = items
	default:
		params := url.Values{}
		params.Set("per_page", fmt.Sprint(limit))
		params.Set("sort", "updated")
		params.Set("direction", "desc")
		params.Set("affiliation", "owner,collaborator,organization_member")
		var response []githubRepo
		if err := doRemoteJSON(ctx, g.client, http.MethodGet, g.apiURL+"/user/repos?"+params.Encode(), g.headers, &response); err != nil {
			return nil, err
		}
		repos = response
	}
	return g.projects(repos, limit), nil
}

func (g *githubRemote) searchRepos(ctx context.Context, query string, limit int) ([]githubRepo, error) {
	params := url.Values{}
	params.Set("q", query)
	params.Set("sort", "updated")
	params.Set("order", "desc")
	params.Set("per_page", fmt.Sprint(limit))
	var response githubRepoSearch
	if err := doRemoteJSON(ctx, g.client, http.MethodGet, g.apiURL+"/search/repositories?"+params.Encode(), g.headers, &response); err != nil {
		return nil, err
	}
	return response.Items, nil
}

func (g *githubRemote) searchOrgRepos(ctx context.Context, group, query string, limit int) ([]githubRepo, error) {
	if query != "" {
		return g.searchRepos(ctx, "org:"+group+" "+query, limit)
	}
	params := url.Values{}
	params.Set("per_page", fmt.Sprint(limit))
	params.Set("sort", "updated")
	params.Set("direction", "desc")
	params.Set("type", "all")
	var response []githubRepo
	if err := doRemoteJSON(ctx, g.client, http.MethodGet, g.apiURL+"/orgs/"+url.PathEscape(group)+"/repos?"+params.Encode(), g.headers, &response); err != nil {
		return nil, err
	}
	return response, nil
}

func (g *githubRemote) SearchGroups(ctx context.Context, query string, limit int) ([]RemoteGroup, error) {
	limit = clampRemoteLimit(limit, 100)
	params := url.Values{}
	params.Set("per_page", "100")
	var response []githubOrg
	if err := doRemoteJSON(ctx, g.client, http.MethodGet, g.apiURL+"/user/orgs?"+params.Encode(), g.headers, &response); err != nil {
		return nil, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	groups := make([]RemoteGroup, 0, len(response))
	for _, item := range response {
		if query != "" && !strings.Contains(strings.ToLower(item.Login+" "+item.Name+" "+item.Description), query) {
			continue
		}
		groups = append(groups, RemoteGroup{
			ID:          item.ID,
			Name:        item.Name,
			Path:        item.Login,
			FullPath:    item.Login,
			Description: item.Description,
			WebURL:      item.HTMLURL,
			Provider:    g.id,
		})
		if len(groups) >= limit {
			break
		}
	}
	return groups, nil
}

func (g *githubRemote) GroupProjects(ctx context.Context, group, query string, limit int) ([]RemoteProject, error) {
	limit = clampRemoteLimit(limit, 100)
	group = strings.Trim(strings.TrimSpace(group), "/")
	if group == "" {
		return nil, fmt.Errorf("GitHub provider %q: organization is required", g.id)
	}
	repos, err := g.searchOrgRepos(ctx, group, "", limit)
	if err != nil {
		return nil, err
	}
	if query = strings.TrimSpace(query); query != "" {
		lower := strings.ToLower(query)
		filtered := repos[:0]
		for _, item := range repos {
			if strings.Contains(strings.ToLower(item.Name+" "+item.FullName+" "+item.Description), lower) {
				filtered = append(filtered, item)
			}
		}
		repos = filtered
	}
	return g.projects(repos, limit), nil
}

func (g *githubRemote) projects(repos []githubRepo, limit int) []RemoteProject {
	projects := make([]RemoteProject, 0, len(repos))
	seen := map[int]bool{}
	for _, item := range repos {
		if seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		visibility := strings.TrimSpace(item.Visibility)
		if visibility == "" {
			visibility = remoteVisibility(item.Private)
		}
		fullName := strings.TrimSpace(item.FullName)
		if fullName == "" {
			fullName = item.Name
		}
		projects = append(projects, RemoteProject{
			ID:                item.ID,
			Name:              item.Name,
			Path:              item.Name,
			PathWithNamespace: fullName,
			Description:       item.Description,
			WebURL:            item.HTMLURL,
			HTTPURLToRepo:     item.CloneURL,
			SSHURLToRepo:      item.SSHURL,
			DefaultBranch:     item.DefaultBranch,
			Visibility:        visibility,
			StarCount:         item.StargazersCount,
			LastActivityAt:    item.UpdatedAt,
			Provider:          g.id,
		})
		if len(projects) >= limit {
			break
		}
	}
	return projects
}
