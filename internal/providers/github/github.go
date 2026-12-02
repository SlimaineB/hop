package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/providers"
	"github.com/SlimaineB/hop/internal/secret"
)

var (
	relativeKeyPattern = regexp.MustCompile(`^#?([0-9]+)$`)
	projectKeyPattern  = regexp.MustCompile(`^([^#\s]+)#([0-9]+)$`)
	issuePathPattern   = regexp.MustCompile(`^(.*)/issues/([0-9]+)/?$`)
)

type Provider struct {
	id         string
	baseURL    string
	apiURL     string
	token      string
	keywords   []string
	projects   []string
	groups     []string
	project    string
	httpClient *http.Client
}

type issue struct {
	Number        int             `json:"number"`
	Title         string          `json:"title"`
	Body          string          `json:"body"`
	State         string          `json:"state"`
	HTMLURL       string          `json:"html_url"`
	UpdatedAt     string          `json:"updated_at"`
	RepositoryURL string          `json:"repository_url"`
	PullRequest   json.RawMessage `json:"pull_request,omitempty"`
}

type issueSearch struct {
	Items []issue `json:"items"`
}

func New(id string, cfg config.ProviderConfig) (providers.TicketProvider, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://github.com"
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("GitHub provider %q: invalid base_url %q", id, cfg.BaseURL)
	}
	apiURL := ""
	switch {
	case parsed.Host == "api.github.com":
		apiURL = baseURL
	case strings.Contains(parsed.Path, "/api/"):
		apiURL = baseURL
	case parsed.Host == "github.com" || parsed.Host == "www.github.com":
		apiURL = "https://api.github.com"
	default:
		apiURL = baseURL + "/api/v3"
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
	projects := cleanProjects(cfg.Projects)
	groups := cleanProjects(cfg.Groups)
	project := strings.Trim(strings.TrimSpace(cfg.Defaults["project"]), "/")
	if project == "" && len(projects) == 1 {
		project = projects[0]
	}
	return &Provider{
		id:         id,
		baseURL:    baseURL,
		apiURL:     apiURL,
		token:      token,
		keywords:   append([]string(nil), cfg.Keywords...),
		projects:   projects,
		groups:     groups,
		project:    project,
		httpClient: &http.Client{Timeout: timeout},
	}, nil
}

func (p *Provider) ID() string         { return p.id }
func (p *Provider) Type() string       { return "github" }
func (p *Provider) Keywords() []string { return append([]string(nil), p.keywords...) }

func (p *Provider) IsKey(value string) bool {
	_, ok := p.NormalizeKey(value)
	return ok
}

func (p *Provider) NormalizeKey(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	if parsed, err := url.Parse(value); err == nil && parsed.Scheme != "" && parsed.Host != "" {
		match := issuePathPattern.FindStringSubmatch(strings.TrimRight(parsed.Path, "/"))
		if match == nil {
			return "", false
		}
		segments := strings.Split(strings.Trim(match[1], "/"), "/")
		if len(segments) < 2 {
			return "", false
		}
		project := segments[len(segments)-2] + "/" + segments[len(segments)-1]
		number, err := strconv.Atoi(match[2])
		if err != nil || number <= 0 {
			return "", false
		}
		return project + "#" + strconv.Itoa(number), true
	}
	if match := projectKeyPattern.FindStringSubmatch(value); match != nil {
		project := strings.Trim(strings.TrimSpace(match[1]), "/")
		number, err := strconv.Atoi(match[2])
		if err != nil || number <= 0 || !strings.Contains(project, "/") {
			return "", false
		}
		return project + "#" + strconv.Itoa(number), true
	}
	if match := relativeKeyPattern.FindStringSubmatch(value); match != nil {
		number, err := strconv.Atoi(match[1])
		if err != nil || number <= 0 {
			return "", false
		}
		if p.project == "" {
			return "#" + strconv.Itoa(number), true
		}
		return p.project + "#" + strconv.Itoa(number), true
	}
	return "", false
}

func (p *Provider) URL(key string) string {
	normalized, ok := p.NormalizeKey(key)
	if !ok {
		return ""
	}
	project, number := splitKey(normalized)
	if project == "" {
		project = p.project
	}
	if project == "" {
		return ""
	}
	return p.baseURL + "/" + escapeProject(project) + "/issues/" + number
}

func (p *Provider) Search(ctx context.Context, query string, limit int) ([]providers.Ticket, error) {
	if limit <= 0 {
		limit = 50
	}
	query = strings.TrimSpace(query)
	seen := map[string]bool{}
	tickets := make([]providers.Ticket, 0, limit)
	successes := 0
	var lastErr error
	add := func(items []issue, fallbackProject string) {
		for _, item := range items {
			if len(item.PullRequest) > 0 {
				continue
			}
			ticket := p.ticket(item, fallbackProject)
			key := ticket.Provider + "|" + ticket.Key
			if seen[key] {
				continue
			}
			seen[key] = true
			tickets = append(tickets, ticket)
		}
	}

	switch {
	case len(p.projects) > 0:
		for _, project := range p.projects {
			items, err := p.searchScope(ctx, "repo:"+project, query, limit)
			if err != nil {
				lastErr = err
				continue
			}
			successes++
			add(items, project)
		}
	case len(p.groups) > 0:
		for _, group := range p.groups {
			items, err := p.searchScope(ctx, "org:"+group, query, limit)
			if err != nil {
				lastErr = err
				continue
			}
			successes++
			add(items, "")
		}
	default:
		items, err := p.searchScope(ctx, "", query, limit)
		if err != nil {
			return nil, err
		}
		successes++
		add(items, "")
	}
	if successes == 0 && lastErr != nil {
		return nil, lastErr
	}
	sort.SliceStable(tickets, func(i, j int) bool {
		return tickets[i].Updated > tickets[j].Updated
	})
	if len(tickets) > limit {
		tickets = tickets[:limit]
	}
	return tickets, nil
}

func (p *Provider) searchScope(ctx context.Context, scope, query string, limit int) ([]issue, error) {
	issues := make([]issue, 0, limit)
	for page := 1; len(issues) < limit; page++ {
		pageSize := min(100, limit-len(issues))
		if query != "" || scope != "" {
			parts := []string{"is:issue"}
			if scope != "" {
				parts = append(parts, scope)
			}
			if query != "" {
				parts = append(parts, query)
			}
			params := url.Values{}
			params.Set("q", strings.Join(parts, " "))
			params.Set("sort", "updated")
			params.Set("order", "desc")
			params.Set("per_page", strconv.Itoa(pageSize))
			params.Set("page", strconv.Itoa(page))
			var response issueSearch
			if err := p.do(ctx, http.MethodGet, p.apiURL+"/search/issues?"+params.Encode(), nil, &response); err != nil {
				return nil, err
			}
			issues = append(issues, response.Items...)
			if len(response.Items) < pageSize {
				break
			}
			continue
		}
		params := url.Values{}
		params.Set("filter", "all")
		params.Set("state", "all")
		params.Set("sort", "updated")
		params.Set("direction", "desc")
		params.Set("per_page", strconv.Itoa(pageSize))
		params.Set("page", strconv.Itoa(page))
		var response []issue
		if err := p.do(ctx, http.MethodGet, p.apiURL+"/issues?"+params.Encode(), nil, &response); err != nil {
			return nil, err
		}
		issues = append(issues, response...)
		if len(response) < pageSize {
			break
		}
	}
	return issues, nil
}

func (p *Provider) Get(ctx context.Context, key string) (providers.Ticket, error) {
	normalized, ok := p.NormalizeKey(key)
	if !ok {
		return providers.Ticket{}, fmt.Errorf("GitHub provider %q: invalid issue key %q", p.id, key)
	}
	project, number := splitKey(normalized)
	if project == "" {
		project = p.project
	}
	if project == "" {
		return providers.Ticket{}, fmt.Errorf("GitHub provider %q: repository is required (set providers.%s.projects or pass --project)", p.id, p.id)
	}
	var response issue
	endpoint := p.apiURL + "/repos/" + escapeProject(project) + "/issues/" + number
	if err := p.do(ctx, http.MethodGet, endpoint, nil, &response); err != nil {
		return providers.Ticket{}, err
	}
	return p.ticket(response, project), nil
}

func (p *Provider) Create(ctx context.Context, draft providers.TicketDraft) (providers.Ticket, error) {
	title := strings.TrimSpace(draft.Title)
	if title == "" {
		return providers.Ticket{}, fmt.Errorf("GitHub provider %q: title is required", p.id)
	}
	project := strings.Trim(strings.TrimSpace(draft.Fields["project"]), "/")
	if project == "" {
		project = p.project
	}
	if project == "" {
		return providers.Ticket{}, fmt.Errorf("GitHub provider %q: repository is required (set providers.%s.projects or pass --project)", p.id, p.id)
	}
	payload := map[string]any{"title": title}
	if body := strings.TrimSpace(draft.Body); body != "" {
		payload["body"] = body
	}
	var response issue
	endpoint := p.apiURL + "/repos/" + escapeProject(project) + "/issues"
	if err := p.do(ctx, http.MethodPost, endpoint, payload, &response); err != nil {
		return providers.Ticket{}, err
	}
	return p.ticket(response, project), nil
}

func (p *Provider) ticket(item issue, fallbackProject string) providers.Ticket {
	project := fallbackProject
	if project == "" {
		project = projectFromRepositoryURL(item.RepositoryURL)
	}
	key := ""
	if project != "" && item.Number > 0 {
		key = project + "#" + strconv.Itoa(item.Number)
	}
	if key == "" {
		key = "#" + strconv.Itoa(item.Number)
	}
	target := item.HTMLURL
	if target == "" && project != "" {
		target = p.baseURL + "/" + escapeProject(project) + "/issues/" + strconv.Itoa(item.Number)
	}
	return providers.Ticket{
		Provider:    p.id,
		Key:         key,
		Title:       item.Title,
		Description: strings.TrimSpace(item.Body),
		Status:      item.State,
		URL:         target,
		Updated:     item.UpdatedAt,
	}
}

func (p *Provider) do(ctx context.Context, method, endpoint string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode GitHub request: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return fmt.Errorf("build GitHub request: %w", err)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if p.token != "" {
		request.Header.Set("Authorization", "Bearer "+p.token)
	}
	response, err := p.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("GitHub %s %s: %w", method, endpoint, err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("GitHub %s %s: HTTP %d: %s", method, endpoint, response.StatusCode, strings.TrimSpace(string(data)))
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, response.Body)
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(out); err != nil {
		return fmt.Errorf("decode GitHub response: %w", err)
	}
	return nil
}

func splitKey(key string) (string, string) {
	project, number, _ := strings.Cut(strings.TrimSpace(key), "#")
	return strings.Trim(project, "/"), strings.TrimSpace(number)
}

func projectFromRepositoryURL(value string) string {
	parsed, err := url.Parse(value)
	if err != nil {
		return ""
	}
	path := strings.Trim(parsed.Path, "/")
	if idx := strings.Index(path, "repos/"); idx >= 0 {
		path = path[idx+len("repos/"):]
	}
	segments := strings.Split(path, "/")
	if len(segments) < 2 {
		return ""
	}
	return segments[len(segments)-2] + "/" + segments[len(segments)-1]
}

func escapeProject(project string) string {
	segments := strings.Split(strings.Trim(project, "/"), "/")
	for i := range segments {
		segments[i] = url.PathEscape(segments[i])
	}
	return strings.Join(segments, "/")
}

func cleanProjects(values []string) []string {
	projects := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.Trim(strings.TrimSpace(value), "/")
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		projects = append(projects, value)
	}
	return projects
}
