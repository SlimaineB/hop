package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/repos"
)

type gitRemoteProject struct {
	Name              string `json:"name"`
	PathWithNamespace string `json:"path_with_namespace"`
	Provider          string `json:"provider,omitempty"`
	Description       string `json:"description,omitempty"`
	WebURL            string `json:"web_url,omitempty"`
	CloneURL          string `json:"clone_url,omitempty"`
	DefaultBranch     string `json:"default_branch,omitempty"`
	Visibility        string `json:"visibility,omitempty"`
	Status            string `json:"status"`
	LocalPath         string `json:"local_path,omitempty"`
	ClonePath         string `json:"clone_path"`
}

func (s *Server) handleAPIGitRemote(w http.ResponseWriter, r *http.Request) {
	if !onlyGET(w, r) {
		return
	}
	cfg := s.connectionsConfig()
	service := repos.New(cfg)
	values := r.URL.Query()
	query := strings.TrimSpace(values.Get("q"))
	limit := 100
	if raw := values.Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 500 {
			limit = parsed
		}
	}
	response := map[string]any{
		"remote_enabled": service.RemoteEnabled(),
		"read_only":      strings.TrimSpace(s.options.ConfigPath) == "",
		"clone_root":     repos.CloneDestination(cfg.Git.CloneRoot, cfg.Git.Roots, ""),
		"projects":       []gitRemoteProject{},
		"groups":         []repos.RemoteGroup{},
	}
	if s.options.Demo {
		response["remote_enabled"] = true
		response["projects"] = filterDemoGitProjects(demoGitProjects(cfg), query)
		writeJSON(w, http.StatusOK, response)
		return
	}
	if !service.RemoteEnabled() {
		writeJSON(w, http.StatusOK, response)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	projects, projectErr := service.SearchRemote(ctx, query, limit)
	groups, groupErr := service.SearchRemoteGroups(ctx, query, 50)
	if projectErr != nil && groupErr != nil {
		writeError(w, http.StatusBadGateway, projectErr)
		return
	}
	out := make([]gitRemoteProject, 0, len(projects))
	for _, project := range projects {
		clonePath := repos.CloneDestination(cfg.Git.CloneRoot, cfg.Git.Roots, project.PathWithNamespace)
		status := "not cloned"
		local := project.LocalPath
		if local != "" {
			status = "cloned"
		}
		out = append(out, gitRemoteProject{
			Name:              project.Name,
			PathWithNamespace: project.PathWithNamespace,
			Provider:          project.Provider,
			Description:       project.Description,
			WebURL:            project.WebURL,
			CloneURL:          projectCloneURL(project),
			DefaultBranch:     project.DefaultBranch,
			Visibility:        project.Visibility,
			Status:            status,
			LocalPath:         local,
			ClonePath:         clonePath,
		})
	}
	response["projects"] = out
	response["groups"] = groups
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleAPIGitClone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	if strings.TrimSpace(s.options.ConfigPath) == "" {
		writeError(w, http.StatusBadRequest, errors.New("demo config is read only; start hop with a config file to clone repositories"))
		return
	}
	var request struct {
		URL     string `json:"url"`
		Path    string `json:"path"`
		Project string `json:"project"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cfg := s.connectionsConfig()
	dest := strings.TrimSpace(request.Path)
	if dest == "" {
		dest = repos.CloneDestination(cfg.Git.CloneRoot, cfg.Git.Roots, request.Project)
	}
	if dest == "" {
		writeError(w, http.StatusBadRequest, errors.New("clone destination is required"))
		return
	}
	dest = config.ExpandPath(dest)
	if !gitCloneAllowed(cfg, dest) {
		writeError(w, http.StatusBadRequest, errors.New("clone destination must be inside git.clone_root or a configured git root"))
		return
	}
	service := repos.New(cfg)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	if err := service.Clone(ctx, request.URL, dest); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	if _, err := config.AddGitPath(s.options.ConfigPath, dest, false); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "cloned", "path": dest})
}

func demoGitProjects(cfg *config.Config) []gitRemoteProject {
	projects := []gitRemoteProject{
		{Name: "checkout-api", PathWithNamespace: "acme/checkout-api", Provider: "gitlab", Description: "Customer checkout API", WebURL: "https://gitlab.example.com/acme/checkout-api", CloneURL: "git@gitlab.example.com:acme/checkout-api.git", DefaultBranch: "main", Visibility: "private", Status: "cloned"},
		{Name: "checkout-web", PathWithNamespace: "acme/checkout-web", Provider: "gitlab", Description: "Storefront web app", WebURL: "https://gitlab.example.com/acme/checkout-web", CloneURL: "git@gitlab.example.com:acme/checkout-web.git", DefaultBranch: "main", Visibility: "private", Status: "cloned"},
		{Name: "payments-api", PathWithNamespace: "acme/payments-api", Provider: "gitlab", Description: "Payment provider gateway", WebURL: "https://gitlab.example.com/acme/payments-api", CloneURL: "git@gitlab.example.com:acme/payments-api.git", DefaultBranch: "fix/crashloop", Visibility: "private", Status: "cloned"},
		{Name: "platform-infra", PathWithNamespace: "acme/platform-infra", Provider: "gitlab", Description: "Terraform and cluster addons", WebURL: "https://gitlab.example.com/acme/platform-infra", CloneURL: "git@gitlab.example.com:acme/platform-infra.git", DefaultBranch: "main", Visibility: "private", Status: "cloned"},
		{Name: "hop", PathWithNamespace: "SlimaineB/hop", Provider: "github", Description: "Local dev cockpit", WebURL: "https://github.com/SlimaineB/hop", CloneURL: "git@github.com:SlimaineB/hop.git", DefaultBranch: "main", Visibility: "public", Status: "cloned"},
		{Name: "docs-site", PathWithNamespace: "acme/docs-site", Provider: "gitlab", Description: "Public documentation", WebURL: "https://gitlab.example.com/acme/docs-site", CloneURL: "git@gitlab.example.com:acme/docs-site.git", DefaultBranch: "main", Visibility: "private", Status: "not cloned"},
		{Name: "billing-api", PathWithNamespace: "acme/billing-api", Provider: "gitlab", Description: "Invoices and billing jobs", WebURL: "https://gitlab.example.com/acme/billing-api", CloneURL: "git@gitlab.example.com:acme/billing-api.git", DefaultBranch: "main", Visibility: "private", Status: "not cloned"},
		{Name: "mobile-app", PathWithNamespace: "acme/mobile-app", Provider: "gitlab", Description: "Customer mobile client", WebURL: "https://gitlab.example.com/acme/mobile-app", CloneURL: "git@gitlab.example.com:acme/mobile-app.git", DefaultBranch: "develop", Visibility: "private", Status: "not cloned"},
	}
	for i := range projects {
		destination := repos.CloneDestination(cfg.Git.CloneRoot, cfg.Git.Roots, projects[i].PathWithNamespace)
		if projects[i].ClonePath == "" {
			projects[i].ClonePath = destination
		}
		if projects[i].Status == "cloned" && projects[i].LocalPath == "" {
			projects[i].LocalPath = projects[i].ClonePath
		}
	}
	return projects
}

func filterDemoGitProjects(projects []gitRemoteProject, query string) []gitRemoteProject {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return projects
	}
	out := make([]gitRemoteProject, 0, len(projects))
	for _, project := range projects {
		haystack := strings.ToLower(strings.Join([]string{project.Name, project.PathWithNamespace, project.Description, project.Provider}, " "))
		if strings.Contains(haystack, query) {
			out = append(out, project)
		}
	}
	return out
}

func projectCloneURL(project repos.RemoteProject) string {
	if strings.TrimSpace(project.SSHURLToRepo) != "" {
		return project.SSHURLToRepo
	}
	return project.HTTPURLToRepo
}

func gitCloneAllowed(cfg *config.Config, dest string) bool {
	if cfg == nil {
		return false
	}
	clean := filepath.Clean(dest)
	bases := make([]string, 0, 1+len(cfg.Git.Roots))
	if root := strings.TrimSpace(cfg.Git.CloneRoot); root != "" {
		bases = append(bases, config.ExpandPath(root))
	}
	for _, root := range cfg.Git.Roots {
		if root = strings.TrimSpace(root); root != "" {
			bases = append(bases, config.ExpandPath(root))
		}
	}
	if len(bases) == 0 {
		home, err := os.UserHomeDir()
		if err == nil && home != "" {
			bases = append(bases, filepath.Join(home, "dev"))
		}
	}
	for _, base := range bases {
		rel, err := filepath.Rel(filepath.Clean(base), clean)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
