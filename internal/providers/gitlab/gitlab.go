package gitlab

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
	issuePathPattern   = regexp.MustCompile(`^(.*)/-/issues/([0-9]+)/?$`)
)

type Provider struct {
	id         string
	baseURL    string
	token      string
	authScheme string
	keywords   []string
	projects   []string
	groups     []string
	project    string
	httpClient *http.Client
}

type issue struct {
	IID         int    `json:"iid"`
	ProjectID   int    `json:"project_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	WebURL      string `json:"web_url"`
	UpdatedAt   string `json:"updated_at"`
	References  struct {
		Short    string `json:"short"`
		Relative string `json:"relative"`
		Full     string `json:"full"`
	} `json:"references"`
}

// Project is a GitLab repository returned by the project search API.
type Project struct {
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
}

// Group is a GitLab group returned by the group search API.
type Group struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	FullPath    string `json:"full_path"`
	Description string `json:"description,omitempty"`
	WebURL      string `json:"web_url"`
	Visibility  string `json:"visibility,omitempty"`
	Provider    string `json:"provider,omitempty"`
}

func New(id string, cfg config.ProviderConfig) (providers.TicketProvider, error) {
	provider, err := NewClient(id, cfg)
	if err != nil {
		return nil, err
	}
	return provider, nil
}

// NewClient builds a GitLab provider and exposes the concrete type so callers
// can use project search in addition to ticket operations.
func NewClient(id string, cfg config.ProviderConfig) (*Provider, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("GitLab provider %q: invalid base_url %q", id, cfg.BaseURL)
	}
	tokenEnv := strings.TrimSpace(cfg.TokenEnv)
	if tokenEnv == "" {
		tokenEnv = "GITLAB_TOKEN"
	}
	token, err := secret.Resolve(context.Background(), secret.Spec{
		Literal: cfg.Token,
		Env:     tokenEnv,
		Command: cfg.TokenCommand,
		Timeout: cfg.Timeout.Get(),
	})
	if err != nil {
		return nil, fmt.Errorf("GitLab provider %q: %w", id, err)
	}
	authScheme := strings.ToLower(strings.TrimSpace(cfg.AuthScheme))
	if authScheme == "" {
		authScheme = "private-token"
	}
	switch authScheme {
	case "private-token", "private_token", "token":
		authScheme = "private-token"
	case "bearer", "oauth":
		authScheme = "bearer"
	default:
		return nil, fmt.Errorf("GitLab provider %q: auth_scheme must be private-token or bearer", id)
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
		token:      token,
		authScheme: authScheme,
		keywords:   append([]string(nil), cfg.Keywords...),
		projects:   projects,
		groups:     groups,
		project:    project,
		httpClient: &http.Client{Timeout: timeout},
	}, nil
}

func (p *Provider) ID() string         { return p.id }
func (p *Provider) Type() string       { return "gitlab" }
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
		project := strings.Trim(strings.TrimPrefix(match[1], "/"), "/")
		iid, err := strconv.Atoi(match[2])
		if err != nil || iid <= 0 || project == "" {
			return "", false
		}
		return project + "#" + strconv.Itoa(iid), true
	}
	if match := projectKeyPattern.FindStringSubmatch(value); match != nil {
		project := strings.Trim(strings.TrimSpace(match[1]), "/")
		iid, err := strconv.Atoi(match[2])
		if err != nil || iid <= 0 || project == "" {
			return "", false
		}
		return project + "#" + strconv.Itoa(iid), true
	}
	if match := relativeKeyPattern.FindStringSubmatch(value); match != nil {
		iid, err := strconv.Atoi(match[1])
		if err != nil || iid <= 0 {
			return "", false
		}
		return "#" + strconv.Itoa(iid), true
	}
	return "", false
}

func (p *Provider) URL(key string) string {
	normalized, ok := p.NormalizeKey(key)
	if !ok {
		return ""
	}
	project, iid := splitKey(normalized)
	if project == "" {
		project = p.project
	}
	if project == "" {
		return p.baseURL + "/-/issues/" + iid
	}
	return p.baseURL + "/" + escapeWebProject(project) + "/-/issues/" + iid
}

func (p *Provider) Search(ctx context.Context, query string, limit int) ([]providers.Ticket, error) {
	if limit <= 0 {
		limit = 50
	}
	params := url.Values{}
	params.Set("order_by", "updated_at")
	params.Set("sort", "desc")
	params.Set("scope", "all")
	params.Set("state", "all")
	if strings.TrimSpace(query) != "" {
		params.Set("search", strings.TrimSpace(query))
	}

	scopes := p.scopes()
	if len(scopes) == 0 {
		response, err := p.searchIssues(ctx, p.baseURL+"/api/v4/issues", params, limit)
		if err != nil {
			return nil, err
		}
		return p.tickets(response, limit), nil
	}

	seen := map[string]bool{}
	tickets := make([]providers.Ticket, 0, limit*len(scopes))
	successes := 0
	var lastErr error
	for _, scope := range scopes {
		endpoint := p.baseURL + "/api/v4/" + scope.kind + "/" + escapeProject(scope.path) + "/issues"
		response, err := p.searchIssues(ctx, endpoint, params, limit)
		if err != nil {
			lastErr = err
			continue
		}
		successes++
		for _, item := range response {
			identity := issueIdentity(item)
			if seen[identity] {
				continue
			}
			seen[identity] = true
			tickets = append(tickets, p.ticket(item))
		}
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

func (p *Provider) searchIssues(ctx context.Context, endpoint string, base url.Values, limit int) ([]issue, error) {
	issues := make([]issue, 0, limit)
	for page := 1; len(issues) < limit; page++ {
		params := url.Values{}
		for key, values := range base {
			params[key] = append([]string(nil), values...)
		}
		pageSize := min(100, limit-len(issues))
		params.Set("per_page", strconv.Itoa(pageSize))
		params.Set("page", strconv.Itoa(page))
		var response []issue
		if err := p.do(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil, &response); err != nil {
			return nil, err
		}
		issues = append(issues, response...)
		if len(response) < pageSize {
			break
		}
	}
	return issues, nil
}

// SearchProjects finds GitLab repositories. When groups are configured the
// search is scoped to them, otherwise it runs against every visible project.
func (p *Provider) SearchProjects(ctx context.Context, query string, limit int) ([]Project, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	params := url.Values{}
	params.Set("per_page", strconv.Itoa(limit))
	params.Set("order_by", "last_activity_at")
	params.Set("sort", "desc")
	params.Set("simple", "true")
	if search := strings.TrimSpace(query); search != "" {
		params.Set("search", search)
	}

	endpoints := make([]string, 0, len(p.groups)+1)
	for _, group := range p.groups {
		endpoints = append(endpoints, p.baseURL+"/api/v4/groups/"+escapeProject(group)+"/projects?"+params.Encode())
	}
	if len(endpoints) == 0 {
		endpoints = append(endpoints, p.baseURL+"/api/v4/projects?"+params.Encode())
	}

	seen := map[int]bool{}
	projects := make([]Project, 0, limit)
	successes := 0
	var lastErr error
	for _, endpoint := range endpoints {
		var response []Project
		if err := p.do(ctx, http.MethodGet, endpoint, nil, &response); err != nil {
			lastErr = err
			continue
		}
		successes++
		for _, item := range response {
			if seen[item.ID] {
				continue
			}
			seen[item.ID] = true
			item.Provider = p.id
			projects = append(projects, item)
		}
	}
	if successes == 0 && lastErr != nil {
		return nil, lastErr
	}
	sort.SliceStable(projects, func(i, j int) bool {
		return projects[i].LastActivityAt > projects[j].LastActivityAt
	})
	if len(projects) > limit {
		projects = projects[:limit]
	}
	return projects, nil
}

// SearchGroups finds GitLab groups visible to the configured token.
func (p *Provider) SearchGroups(ctx context.Context, query string, limit int) ([]Group, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	params := url.Values{}
	params.Set("per_page", strconv.Itoa(limit))
	params.Set("order_by", "name")
	params.Set("sort", "asc")
	if search := strings.TrimSpace(query); search != "" {
		params.Set("search", search)
	}
	var response []Group
	endpoint := p.baseURL + "/api/v4/groups?" + params.Encode()
	if err := p.do(ctx, http.MethodGet, endpoint, nil, &response); err != nil {
		return nil, err
	}
	for i := range response {
		response[i].Provider = p.id
	}
	if len(response) > limit {
		response = response[:limit]
	}
	return response, nil
}

// GroupProjects lists the projects of one group, including subgroups.
func (p *Provider) GroupProjects(ctx context.Context, group, query string, limit int) ([]Project, error) {
	group = strings.Trim(strings.TrimSpace(group), "/")
	if group == "" {
		return nil, fmt.Errorf("group is required")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	params := url.Values{}
	params.Set("per_page", strconv.Itoa(limit))
	params.Set("order_by", "last_activity_at")
	params.Set("sort", "desc")
	params.Set("simple", "true")
	params.Set("include_subgroups", "true")
	if search := strings.TrimSpace(query); search != "" {
		params.Set("search", search)
	}
	var response []Project
	endpoint := p.baseURL + "/api/v4/groups/" + escapeProject(group) + "/projects?" + params.Encode()
	if err := p.do(ctx, http.MethodGet, endpoint, nil, &response); err != nil {
		return nil, err
	}
	for i := range response {
		response[i].Provider = p.id
	}
	if len(response) > limit {
		response = response[:limit]
	}
	return response, nil
}

type issueScope struct {
	kind string
	path string
}

func (p *Provider) scopes() []issueScope {
	scopes := make([]issueScope, 0, len(p.projects)+len(p.groups)+1)
	for _, project := range p.projects {
		scopes = append(scopes, issueScope{kind: "projects", path: project})
	}
	for _, group := range p.groups {
		scopes = append(scopes, issueScope{kind: "groups", path: group})
	}
	if len(scopes) == 0 && p.project != "" {
		scopes = append(scopes, issueScope{kind: "projects", path: p.project})
	}
	return scopes
}

func (p *Provider) tickets(items []issue, limit int) []providers.Ticket {
	tickets := make([]providers.Ticket, 0, len(items))
	seen := map[string]bool{}
	for _, item := range items {
		identity := issueIdentity(item)
		if seen[identity] {
			continue
		}
		seen[identity] = true
		tickets = append(tickets, p.ticket(item))
	}
	if len(tickets) > limit {
		tickets = tickets[:limit]
	}
	return tickets
}

func issueIdentity(item issue) string {
	if item.WebURL != "" {
		return item.WebURL
	}
	if item.ProjectID != 0 {
		return strconv.Itoa(item.ProjectID) + "#" + strconv.Itoa(item.IID)
	}
	return item.References.Full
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

func (p *Provider) Get(ctx context.Context, key string) (providers.Ticket, error) {
	normalized, ok := p.NormalizeKey(key)
	if !ok {
		return providers.Ticket{}, fmt.Errorf("GitLab provider %q: invalid issue key %q", p.id, key)
	}
	project, iid := splitKey(normalized)
	if project == "" {
		project = p.project
	}
	if project == "" {
		return providers.Ticket{}, fmt.Errorf("GitLab provider %q: project is required (set providers.%s.projects or pass --project)", p.id, p.id)
	}
	endpoint := p.baseURL + "/api/v4/projects/" + url.PathEscape(project) + "/issues/" + iid
	var response issue
	if err := p.do(ctx, http.MethodGet, endpoint, nil, &response); err != nil {
		return providers.Ticket{}, err
	}
	return p.ticket(response), nil
}

func (p *Provider) Create(ctx context.Context, draft providers.TicketDraft) (providers.Ticket, error) {
	title := strings.TrimSpace(draft.Title)
	if title == "" {
		return providers.Ticket{}, fmt.Errorf("GitLab provider %q: title is required", p.id)
	}
	project := strings.Trim(strings.TrimSpace(draft.Fields["project"]), "/")
	if project == "" {
		project = p.project
	}
	if project == "" {
		return providers.Ticket{}, fmt.Errorf("GitLab provider %q: project is required (set providers.%s.projects or pass --project)", p.id, p.id)
	}
	payload := map[string]any{"title": title}
	if strings.TrimSpace(draft.Body) != "" {
		payload["description"] = draft.Body
	}
	var response issue
	endpoint := p.baseURL + "/api/v4/projects/" + url.PathEscape(project) + "/issues"
	if err := p.do(ctx, http.MethodPost, endpoint, payload, &response); err != nil {
		return providers.Ticket{}, err
	}
	return p.ticket(response), nil
}

func (p *Provider) ticket(item issue) providers.Ticket {
	key := strings.TrimSpace(item.References.Full)
	if key == "" {
		key = strings.TrimSpace(item.References.Relative)
	}
	if key == "" {
		if p.project != "" {
			key = p.project + "#" + strconv.Itoa(item.IID)
		} else {
			key = "#" + strconv.Itoa(item.IID)
		}
	}
	target := item.WebURL
	if target == "" {
		target = p.URL(key)
	}
	return providers.Ticket{
		Provider: p.id,
		Key:      key,
		Title:    item.Title,
		Status:   item.State,
		URL:      target,
		Updated:  item.UpdatedAt,
	}
}

func (p *Provider) do(ctx context.Context, method, endpoint string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode GitLab request: %w", err)
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return fmt.Errorf("build GitLab request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if p.token == "" {
		return fmt.Errorf("GitLab provider %q: token is not set (configure token or token_env)", p.id)
	}
	if p.authScheme == "bearer" {
		request.Header.Set("Authorization", "Bearer "+p.token)
	} else {
		request.Header.Set("PRIVATE-TOKEN", p.token)
	}
	response, err := p.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("GitLab %s %s: %w", method, endpoint, err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("GitLab %s %s: HTTP %d: %s", method, endpoint, response.StatusCode, strings.TrimSpace(string(data)))
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, response.Body)
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(out); err != nil {
		return fmt.Errorf("decode GitLab response: %w", err)
	}
	return nil
}

func splitKey(key string) (string, string) {
	project, iid, _ := strings.Cut(strings.TrimSpace(key), "#")
	return strings.Trim(project, "/"), strings.TrimSpace(iid)
}

func escapeProject(project string) string {
	return url.PathEscape(strings.Trim(project, "/"))
}

func escapeWebProject(project string) string {
	segments := strings.Split(strings.Trim(project, "/"), "/")
	for i := range segments {
		segments[i] = url.PathEscape(segments[i])
	}
	return strings.Join(segments, "/")
}
