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

type bitbucketRemote struct {
	id      string
	apiURL  string
	groups  []string
	client  *http.Client
	headers map[string]string
}

type bitbucketRepo struct {
	UUID        string `json:"uuid"`
	Name        string `json:"name"`
	FullName    string `json:"full_name"`
	Description string `json:"description"`
	IsPrivate   bool   `json:"is_private"`
	UpdatedOn   string `json:"updated_on"`
	MainBranch  struct {
		Name string `json:"name"`
	} `json:"mainbranch"`
	Links struct {
		HTML struct {
			Href string `json:"href"`
		} `json:"html"`
		Clone []struct {
			Name string `json:"name"`
			Href string `json:"href"`
		} `json:"clone"`
	} `json:"links"`
}

type bitbucketWorkspace struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	IsPrivate bool   `json:"is_private"`
	Links     struct {
		HTML struct {
			Href string `json:"href"`
		} `json:"html"`
	} `json:"links"`
}

type bitbucketRepoPage struct {
	Values []bitbucketRepo `json:"values"`
}

type bitbucketWorkspacePage struct {
	Values []bitbucketWorkspace `json:"values"`
}

func newBitbucketRemote(id string, cfg config.ProviderConfig) (*bitbucketRemote, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = "https://bitbucket.org"
	}
	parsed, err := url.Parse(base)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("Bitbucket provider %q: invalid base_url %q", id, cfg.BaseURL)
	}
	apiURL := ""
	switch {
	case parsed.Host == "api.bitbucket.org":
		apiURL = base
	case strings.Contains(parsed.Path, "/2.0"):
		apiURL = base
	case parsed.Host == "bitbucket.org" || parsed.Host == "www.bitbucket.org":
		apiURL = "https://api.bitbucket.org/2.0"
	default:
		apiURL = base + "/2.0"
	}
	tokenEnv := strings.TrimSpace(cfg.TokenEnv)
	if tokenEnv == "" {
		tokenEnv = "BITBUCKET_TOKEN"
	}
	token, err := secret.Resolve(context.Background(), secret.Spec{
		Literal:    cfg.Token,
		Env:        tokenEnv,
		DefaultEnv: "BITBUCKET_APP_PASSWORD",
		Command:    cfg.TokenCommand,
		Timeout:    cfg.Timeout.Get(),
	})
	if err != nil {
		return nil, fmt.Errorf("Bitbucket provider %q: %w", id, err)
	}
	usernameEnv := strings.TrimSpace(cfg.UsernameEnv)
	if strings.TrimSpace(cfg.Username) == "" && usernameEnv == "" {
		usernameEnv = "BITBUCKET_USERNAME"
	}
	username, err := secret.Resolve(context.Background(), secret.Spec{
		Literal: cfg.Username,
		Env:     usernameEnv,
		Command: cfg.UsernameCommand,
		Timeout: cfg.Timeout.Get(),
	})
	if err != nil {
		return nil, fmt.Errorf("Bitbucket provider %q: %w", id, err)
	}
	headers := map[string]string{}
	switch {
	case username != "" && token != "":
		headers["Authorization"] = "Basic " + basicAuth(username, token)
	case token != "":
		headers["Authorization"] = "Bearer " + token
	}
	timeout := cfg.Timeout.Get()
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &bitbucketRemote{
		id:      id,
		apiURL:  apiURL,
		groups:  cleanRemoteList(cfg.Groups),
		client:  &http.Client{Timeout: timeout},
		headers: headers,
	}, nil
}

func (b *bitbucketRemote) SearchProjects(ctx context.Context, query string, limit int) ([]RemoteProject, error) {
	limit = clampRemoteLimit(limit, 100)
	query = strings.TrimSpace(query)
	var repos []bitbucketRepo
	if len(b.groups) > 0 {
		for _, group := range b.groups {
			items, err := b.workspaceRepos(ctx, group, limit)
			if err != nil {
				continue
			}
			repos = append(repos, items...)
		}
	} else {
		params := url.Values{}
		params.Set("role", "member")
		params.Set("pagelen", fmt.Sprint(limit))
		params.Set("sort", "-updated_on")
		var page bitbucketRepoPage
		if err := doRemoteJSON(ctx, b.client, http.MethodGet, b.apiURL+"/repositories?"+params.Encode(), b.headers, &page); err != nil {
			return nil, err
		}
		repos = page.Values
	}
	return b.projects(repos, query, limit), nil
}

func (b *bitbucketRemote) SearchGroups(ctx context.Context, query string, limit int) ([]RemoteGroup, error) {
	limit = clampRemoteLimit(limit, 100)
	params := url.Values{}
	params.Set("role", "member")
	params.Set("pagelen", "100")
	var page bitbucketWorkspacePage
	if err := doRemoteJSON(ctx, b.client, http.MethodGet, b.apiURL+"/workspaces?"+params.Encode(), b.headers, &page); err != nil {
		return nil, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	groups := make([]RemoteGroup, 0, len(page.Values))
	for _, item := range page.Values {
		if query != "" && !strings.Contains(strings.ToLower(item.Name+" "+item.Slug), query) {
			continue
		}
		visibility := remoteVisibility(item.IsPrivate)
		groups = append(groups, RemoteGroup{
			Name:       item.Name,
			Path:       item.Slug,
			FullPath:   item.Slug,
			WebURL:     item.Links.HTML.Href,
			Visibility: visibility,
			Provider:   b.id,
		})
		if len(groups) >= limit {
			break
		}
	}
	return groups, nil
}

func (b *bitbucketRemote) GroupProjects(ctx context.Context, group, query string, limit int) ([]RemoteProject, error) {
	limit = clampRemoteLimit(limit, 100)
	group = strings.Trim(strings.TrimSpace(group), "/")
	if group == "" {
		return nil, fmt.Errorf("Bitbucket provider %q: workspace is required", b.id)
	}
	repos, err := b.workspaceRepos(ctx, group, limit)
	if err != nil {
		return nil, err
	}
	return b.projects(repos, query, limit), nil
}

func (b *bitbucketRemote) workspaceRepos(ctx context.Context, workspace string, limit int) ([]bitbucketRepo, error) {
	params := url.Values{}
	params.Set("pagelen", fmt.Sprint(limit))
	params.Set("sort", "-updated_on")
	var page bitbucketRepoPage
	endpoint := b.apiURL + "/repositories/" + url.PathEscape(workspace) + "?" + params.Encode()
	if err := doRemoteJSON(ctx, b.client, http.MethodGet, endpoint, b.headers, &page); err != nil {
		return nil, err
	}
	return page.Values, nil
}

func (b *bitbucketRemote) projects(repos []bitbucketRepo, query string, limit int) []RemoteProject {
	query = strings.ToLower(strings.TrimSpace(query))
	projects := make([]RemoteProject, 0, len(repos))
	seen := map[string]bool{}
	for _, item := range repos {
		if query != "" && !strings.Contains(strings.ToLower(item.Name+" "+item.FullName+" "+item.Description), query) {
			continue
		}
		key := item.UUID
		if key == "" {
			key = item.FullName
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		cloneURL, sshURL := "", ""
		for _, link := range item.Links.Clone {
			switch link.Name {
			case "https":
				if cloneURL == "" {
					cloneURL = link.Href
				}
			case "ssh":
				if sshURL == "" {
					sshURL = link.Href
				}
			}
		}
		fullName := strings.TrimSpace(item.FullName)
		if fullName == "" {
			fullName = item.Name
		}
		projects = append(projects, RemoteProject{
			Name:              item.Name,
			Path:              item.Name,
			PathWithNamespace: fullName,
			Description:       item.Description,
			WebURL:            item.Links.HTML.Href,
			HTTPURLToRepo:     cloneURL,
			SSHURLToRepo:      sshURL,
			DefaultBranch:     item.MainBranch.Name,
			Visibility:        remoteVisibility(item.IsPrivate),
			LastActivityAt:    item.UpdatedOn,
			Provider:          b.id,
		})
		if len(projects) >= limit {
			break
		}
	}
	return projects
}
