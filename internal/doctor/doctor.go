package doctor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/containers"
	"github.com/SlimaineB/hop/internal/diag"
	"github.com/SlimaineB/hop/internal/files"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/providers/builtin"
	"github.com/SlimaineB/hop/internal/servers"
)

type Status string

const (
	OK      Status = "ok"
	Warning Status = "warning"
	Error   Status = "error"
	Skip    Status = "skip"
)

type Check struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Status   Status        `json:"status"`
	Detail   string        `json:"detail,omitempty"`
	Hint     string        `json:"hint,omitempty"`
	Duration time.Duration `json:"duration,omitempty"`
}

type Report struct {
	GeneratedAt time.Time `json:"generated_at"`
	Online      bool      `json:"online"`
	Checks      []Check   `json:"checks"`
	OK          int       `json:"ok"`
	Warnings    int       `json:"warnings"`
	Errors      int       `json:"errors"`
	Skipped     int       `json:"skipped"`
}

type Options struct {
	Online  bool
	Timeout time.Duration
}

func Run(ctx context.Context, cfg *config.Config, configPath string, opts Options) Report {
	if cfg == nil {
		cfg = config.Default()
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 8 * time.Second
	}
	report := Report{GeneratedAt: time.Now(), Online: opts.Online}
	add := func(id, title string, fn func() (Status, string, string)) {
		start := time.Now()
		status, detail, hint := fn()
		check := Check{ID: id, Title: title, Status: status, Detail: detail, Hint: hint, Duration: time.Since(start)}
		report.Checks = append(report.Checks, check)
		switch status {
		case OK:
			report.OK++
		case Warning:
			report.Warnings++
		case Error:
			report.Errors++
		default:
			report.Skipped++
		}
	}
	withTimeout := func(fn func(context.Context) (Status, string, string)) (Status, string, string) {
		checkCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
		return fn(checkCtx)
	}

	add("config", "Configuration", func() (Status, string, string) {
		detail := "loaded"
		if strings.TrimSpace(configPath) != "" {
			detail = "loaded " + configPath
		}
		if len(cfg.Sources.Disabled) > 0 {
			detail += " · disabled: " + strings.Join(cfg.Sources.Disabled, ", ")
		} else {
			detail += " · all sources enabled"
		}
		return OK, detail, ""
	})

	add("kubeconfig", "Kubernetes config", func() (Status, string, string) {
		if !cfg.SourceEnabled("pods") {
			return Skip, "pods source disabled", ""
		}
		paths := kubeconfigs(cfg)
		missing := []string{}
		for _, path := range paths {
			if _, err := os.Stat(path); err != nil {
				missing = append(missing, path)
			}
		}
		contexts, err := kube.ListAllContexts(paths)
		if err != nil {
			if len(missing) > 0 {
				return Error, fmt.Sprintf("%d kubeconfig(s) missing: %s", len(missing), strings.Join(missing, ", ")), "Set kube.kubeconfigs, KUBECONFIG, or create ~/.kube/config"
			}
			return Error, err.Error(), "Check the kubeconfig YAML and its referenced clusters/users"
		}
		detail := fmt.Sprintf("%d kubeconfig(s) · %d context(s)", len(paths), len(contexts))
		if len(missing) > 0 {
			return Warning, detail + " · missing: " + strings.Join(missing, ", "), "Remove missing paths or restore the files"
		}
		if len(contexts) == 0 {
			return Warning, detail, "Add at least one context to the kubeconfig"
		}
		return OK, detail, ""
	})

	add("kubernetes-online", "Kubernetes connectivity", func() (Status, string, string) {
		if !opts.Online {
			return Skip, "offline check", "Run with --online to test contexts"
		}
		if !cfg.SourceEnabled("pods") {
			return Skip, "pods source disabled", ""
		}
		paths := kubeconfigs(cfg)
		return withTimeout(func(checkCtx context.Context) (Status, string, string) {
			provider := kube.NewClientGo(kube.Options{
				Kubeconfigs:     paths,
				IncludeContexts: cfg.Kube.IncludeContexts,
				ExcludeContexts: cfg.Kube.ExcludeContexts,
				RequestTimeout:  opts.Timeout,
			})
			result, err := provider.ListPods(checkCtx, kube.ListOptions{
				Concurrency:       min(len(paths)+1, 4),
				Timeout:           opts.Timeout,
				MaxPodsPerContext: 1,
			})
			if err != nil {
				return Error, err.Error(), "Check kubeconfig credentials, VPN and cluster reachability"
			}
			if len(result.Errors) > 0 {
				names := make([]string, 0, len(result.Errors))
				for _, item := range result.Errors {
					names = append(names, item.Context+": "+item.Error)
				}
				return Warning, fmt.Sprintf("%d context(s) failed: %s", len(result.Errors), strings.Join(names, " · ")), "Check RBAC permissions, VPN and kubeconfig credentials"
			}
			return OK, fmt.Sprintf("%d context(s) reachable", len(result.Contexts)), ""
		})
	})

	add("ssh", "SSH inventory", func() (Status, string, string) {
		if !cfg.SourceEnabled("servers") {
			return Skip, "servers source disabled", ""
		}
		service := servers.New(cfg)
		list, err := service.List()
		if err != nil {
			return Error, err.Error(), "Fix the server or connection entry in the config"
		}
		if len(list) == 0 {
			return Skip, "no servers configured", "Add servers/connections or use hop config server add"
		}
		if _, err := exec.LookPath("ssh"); err != nil {
			return Error, "ssh binary not found in PATH", "Install OpenSSH or add it to PATH"
		}
		hints := []string{}
		if path := strings.TrimSpace(cfg.SSHConfig); path != "" {
			if _, err := os.Stat(config.ExpandPath(path)); err != nil {
				hints = append(hints, "ssh_config missing: "+path)
			}
		}
		if path := strings.TrimSpace(cfg.IdentityFile); path != "" {
			if _, err := os.Stat(config.ExpandPath(path)); err != nil {
				hints = append(hints, "identity_file missing: "+path)
			}
		}
		detail := fmt.Sprintf("%d server(s)", len(list))
		if len(hints) > 0 {
			return Warning, detail + " · " + strings.Join(hints, " · "), "Fix the SSH config or identity file paths"
		}
		return OK, detail, ""
	})

	add("ssh-online", "SSH connectivity", func() (Status, string, string) {
		if !opts.Online {
			return Skip, "offline check", "Run with --online to test servers"
		}
		if !cfg.SourceEnabled("servers") {
			return Skip, "servers source disabled", ""
		}
		service := servers.New(cfg)
		list, err := service.List()
		if err != nil || len(list) == 0 {
			return Skip, "no servers configured", ""
		}
		return withTimeout(func(checkCtx context.Context) (Status, string, string) {
			var mu sync.Mutex
			failures := []string{}
			online := 0
			sem := make(chan struct{}, 4)
			var wg sync.WaitGroup
			for _, server := range list {
				wg.Add(1)
				go func(item servers.Server) {
					defer wg.Done()
					select {
					case sem <- struct{}{}:
					case <-checkCtx.Done():
						return
					}
					defer func() { <-sem }()
					check := service.CheckServer(checkCtx, item)
					status := servers.StatusOf(&check)
					mu.Lock()
					defer mu.Unlock()
					if status.Level == "err" {
						failures = append(failures, item.Name+": "+status.Text)
					} else if status.Level == "ok" || status.Level == "warn" {
						online++
					}
				}(server)
			}
			wg.Wait()
			sort.Strings(failures)
			detail := fmt.Sprintf("%d/%d server(s) reachable", online, len(list))
			if len(failures) > 0 {
				return Warning, detail + " · " + strings.Join(failures, " · "), "Check SSH keys, ProxyJump, firewall and user/host values"
			}
			return OK, detail, ""
		})
	})

	add("git", "Git repositories", func() (Status, string, string) {
		if !cfg.SourceEnabled("repos") {
			return Skip, "repos source disabled", ""
		}
		if len(cfg.Git.Roots) == 0 && len(cfg.Git.Repos) == 0 {
			return Skip, "no git roots or repositories configured", "Set git.roots or git.repos"
		}
		if _, err := exec.LookPath("git"); err != nil {
			return Error, "git binary not found in PATH", "Install git or add it to PATH"
		}
		missing := []string{}
		for _, root := range cfg.Git.Roots {
			path := config.ExpandPath(root)
			if info, err := os.Stat(path); err != nil || !info.IsDir() {
				missing = append(missing, path)
			}
		}
		for _, repo := range cfg.Git.Repos {
			path := config.ExpandPath(repo)
			if _, err := os.Stat(path); err != nil {
				missing = append(missing, path)
			}
		}
		detail := fmt.Sprintf("%d root(s) · %d repo(s)", len(cfg.Git.Roots), len(cfg.Git.Repos))
		if len(missing) > 0 {
			return Warning, detail + " · missing: " + strings.Join(missing, ", "), "Fix git.roots/git.repos paths"
		}
		return OK, detail, ""
	})

	add("containers", "Container engines", func() (Status, string, string) {
		if !cfg.SourceEnabled("containers") {
			return Skip, "containers source disabled", ""
		}
		service := containers.New(cfg)
		engines := service.Engines()
		if len(engines) == 0 {
			return Warning, "no docker or podman engine found", "Install Docker/Podman or set containers.engines"
		}
		missing := []string{}
		names := make([]string, 0, len(engines))
		for _, engine := range engines {
			names = append(names, engine.Name)
			if _, err := exec.LookPath(engine.Command); err != nil {
				missing = append(missing, engine.Command)
			}
		}
		detail := strings.Join(names, ", ")
		if len(missing) > 0 {
			return Warning, "missing commands: " + strings.Join(missing, ", "), "Fix containers.engines command/type"
		}
		return OK, detail, ""
	})

	add("containers-online", "Container daemons", func() (Status, string, string) {
		if !opts.Online {
			return Skip, "offline check", "Run with --online to query Docker/Podman"
		}
		if !cfg.SourceEnabled("containers") {
			return Skip, "containers source disabled", ""
		}
		service := containers.New(cfg)
		if len(service.Engines()) == 0 {
			return Skip, "no container engine configured", ""
		}
		return withTimeout(func(checkCtx context.Context) (Status, string, string) {
			items, errs, err := service.List(checkCtx)
			if err != nil {
				return Warning, err.Error(), "Check Docker/Podman permissions and the socket"
			}
			detail := fmt.Sprintf("%d container(s) across %d engine(s)", len(items), len(service.Engines()))
			if len(errs) > 0 {
				return Warning, detail + " · " + strings.Join(errs, " · "), "Check Docker/Podman permissions and the socket"
			}
			return OK, detail, ""
		})
	})

	add("files", "File sources", func() (Status, string, string) {
		if !cfg.SourceEnabled("files") {
			return Skip, "files source disabled", ""
		}
		if len(cfg.Files.Sources) == 0 {
			return Skip, "no file sources configured", "Local '.' is used by default"
		}
		missing := []string{}
		for _, source := range cfg.Files.Sources {
			switch source.Type {
			case "local":
				path := config.ExpandPath(source.Root)
				if info, err := os.Stat(path); err != nil || !info.IsDir() {
					missing = append(missing, source.Name+": "+path)
				}
			case "scp":
				if strings.TrimSpace(source.Server) == "" && strings.TrimSpace(source.Host) == "" {
					missing = append(missing, source.Name+": no server or host")
				}
			}
		}
		detail := fmt.Sprintf("%d source(s)", len(cfg.Files.Sources))
		if len(missing) > 0 {
			return Warning, detail + " · " + strings.Join(missing, " · "), "Fix files.sources root/server/host"
		}
		return OK, detail, ""
	})

	add("s3", "S3 / AWS", func() (Status, string, string) {
		if !cfg.SourceEnabled("s3") {
			return Skip, "s3 source disabled", ""
		}
		configured := len(cfg.S3.Sources)
		profiles := files.AWSProfiles()
		envCreds := strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")) != "" || strings.TrimSpace(os.Getenv("AWS_PROFILE")) != ""
		if configured == 0 && len(profiles) == 0 && !envCreds {
			return Skip, "no S3 sources or AWS profiles found", "Set s3.sources, AWS_PROFILE, or ~/.aws/credentials"
		}
		detail := fmt.Sprintf("%d source(s)", configured)
		if len(profiles) > 0 {
			detail += " · " + fmt.Sprintf("%d AWS profile(s)", len(profiles))
		}
		if envCreds {
			detail += " · env credentials"
		}
		return OK, detail, ""
	})

	add("s3-online", "S3 connectivity", func() (Status, string, string) {
		if !opts.Online {
			return Skip, "offline check", "Run with --online to list buckets"
		}
		if !cfg.SourceEnabled("s3") {
			return Skip, "s3 source disabled", ""
		}
		if len(cfg.S3.Sources) == 0 && len(files.AWSProfiles()) == 0 && strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")) == "" {
			return Skip, "no S3 sources or AWS profiles found", ""
		}
		return withTimeout(func(checkCtx context.Context) (Status, string, string) {
			service, err := files.NewS3(cfg)
			if err != nil {
				return Warning, err.Error(), "Fix the s3 source or AWS profile"
			}
			entries, errs := service.ListAllType(checkCtx, "s3")
			if len(errs) > 0 {
				messages := make([]string, 0, len(errs))
				for _, item := range errs {
					messages = append(messages, item.Error())
				}
				return Warning, strings.Join(messages, " · "), "Check AWS credentials, region, bucket names and IAM permissions"
			}
			return OK, fmt.Sprintf("%d bucket(s)", len(entries)), ""
		})
	})

	add("providers", "Issue providers", func() (Status, string, string) {
		if !cfg.SourceEnabled("tickets") {
			return Skip, "tickets source disabled", ""
		}
		if len(cfg.Providers) == 0 {
			return Skip, "no issue providers configured", "Add providers.jira/gitlab/github/bitbucket"
		}
		set, err := builtin.Registry().Load(cfg)
		if err != nil {
			return Error, err.Error(), "Fix the provider type, URL or token configuration"
		}
		if cfg.Issues.DefaultProvider != "" {
			if _, ok := set.Get(cfg.Issues.DefaultProvider); !ok {
				return Warning, fmt.Sprintf("%d provider(s) · default %q is not configured", len(set.IDs()), cfg.Issues.DefaultProvider), "Set issues.default_provider to a configured provider"
			}
		}
		return OK, fmt.Sprintf("%d provider(s): %s", len(set.IDs()), strings.Join(set.IDs(), ", ")), ""
	})

	add("providers-online", "Issue provider APIs", func() (Status, string, string) {
		if !opts.Online {
			return Skip, "offline check", "Run with --online to query provider APIs"
		}
		if !cfg.SourceEnabled("tickets") || len(cfg.Providers) == 0 {
			return Skip, "no issue providers configured", ""
		}
		set, err := builtin.Registry().Load(cfg)
		if err != nil {
			return Skip, "providers failed offline validation", ""
		}
		return withTimeout(func(checkCtx context.Context) (Status, string, string) {
			var mu sync.Mutex
			failures := []string{}
			ok := 0
			for _, provider := range set.All() {
				if _, err := provider.Search(checkCtx, "hop", 1); err != nil {
					mu.Lock()
					failures = append(failures, provider.ID()+": "+err.Error())
					mu.Unlock()
					continue
				}
				mu.Lock()
				ok++
				mu.Unlock()
			}
			detail := fmt.Sprintf("%d/%d provider(s) reachable", ok, len(set.All()))
			if len(failures) > 0 {
				sort.Strings(failures)
				return Warning, detail + " · " + strings.Join(failures, " · "), "Check tokens, base URLs, scopes and network access"
			}
			return OK, detail, ""
		})
	})

	add("diagnostics", "Diagnostic engine", func() (Status, string, string) {
		if len(cfg.Diagnostics.Checks) == 0 {
			return Skip, "no custom diagnostic checks configured", "Add diagnostics.checks for pod/VM/app remedies"
		}
		if _, err := diag.NewEngine(cfg.Diagnostics); err != nil {
			return Error, err.Error(), "Fix diagnostics.checks syntax or commands"
		}
		return OK, fmt.Sprintf("%d check(s)", len(cfg.Diagnostics.Checks)), ""
	})

	add("apps", "Application probes", func() (Status, string, string) {
		if len(cfg.Apps) == 0 {
			return Skip, "no apps configured", "Add apps with health_url, port, probes or components"
		}
		withProbe := 0
		for _, app := range cfg.Apps {
			if len(app.Probes) > 0 || len(app.Components) > 0 || app.Port != 0 || app.HealthURL != "" || app.MetricsURL != "" || app.LogPath != "" {
				withProbe++
			}
		}
		detail := fmt.Sprintf("%d app(s) · %d with probes", len(cfg.Apps), withProbe)
		if withProbe < len(cfg.Apps) {
			return Warning, detail, "Some apps have no probe; set port, health_url, log_path or probes"
		}
		return OK, detail, ""
	})

	add("apps-online", "Application health", func() (Status, string, string) {
		if !opts.Online {
			return Skip, "offline check", "Run with --online to run app probes"
		}
		if len(cfg.Apps) == 0 {
			return Skip, "no apps configured", ""
		}
		engine, err := diag.NewEngine(cfg.Diagnostics)
		if err != nil {
			return Skip, "diagnostic engine unavailable", ""
		}
		return withTimeout(func(checkCtx context.Context) (Status, string, string) {
			reports := engine.DiagnoseApps(checkCtx, cfg.Apps)
			counts := map[diag.Severity]int{}
			failures := []string{}
			for _, report := range reports {
				if report == nil {
					continue
				}
				counts[report.Verdict]++
				if report.Verdict == diag.SeverityCritical {
					failures = append(failures, report.Target)
				}
			}
			detail := fmt.Sprintf("%d app(s): %d critical · %d warning", len(reports), counts[diag.SeverityCritical], counts[diag.SeverityWarning])
			if len(failures) > 0 {
				return Warning, detail + " · critical: " + strings.Join(failures, ", "), "Open /attention or run hop diag apps for remedies"
			}
			return OK, detail, ""
		})
	})

	return report
}

func kubeconfigs(cfg *config.Config) []string {
	if cfg != nil && len(cfg.Kube.Kubeconfigs) > 0 {
		return cfg.Kube.Kubeconfigs
	}
	if env := os.Getenv("KUBECONFIG"); env != "" {
		return filepath.SplitList(env)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return []string{filepath.Join(home, ".kube", "config")}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
