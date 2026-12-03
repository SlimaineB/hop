package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/diag"
)

type appSummary struct {
	Name        string                   `json:"name"`
	Title       string                   `json:"title,omitempty"`
	Icon        string                   `json:"icon,omitempty"`
	Description string                   `json:"description,omitempty"`
	Env         string                   `json:"env,omitempty"`
	Host        string                   `json:"host,omitempty"`
	Port        int                      `json:"port,omitempty"`
	Status      string                   `json:"status"`
	Verdict     diag.Severity            `json:"verdict"`
	Summary     string                   `json:"summary"`
	Version     string                   `json:"version,omitempty"`
	Links       []config.RenderedAppLink `json:"links,omitempty"`
	Probes      []diag.ProbeResult       `json:"probes,omitempty"`
	Components  []appComponentSummary    `json:"components,omitempty"`
	CheckedAt   time.Time                `json:"checked_at"`
}

type appComponentSummary struct {
	Name       string                       `json:"name"`
	Title      string                       `json:"title,omitempty"`
	Host       string                       `json:"host,omitempty"`
	Port       int                          `json:"port,omitempty"`
	Version    string                       `json:"version,omitempty"`
	LogPaths   []string                     `json:"log_paths,omitempty"`
	Servers    []string                     `json:"servers,omitempty"`
	Kubernetes []config.AppKubeTargetConfig `json:"kubernetes,omitempty"`
}

func (a *App) newAppCommand() *cobra.Command {
	var asJSON bool
	var linkName string
	var openLink bool
	var useTUI bool
	var table bool
	cmd := &cobra.Command{
		Use:     "app [NAME]",
		Aliases: []string{"apps", "application", "applications"},
		Short:   "Show application status, links and version",
		Long: `Run the configured probes for one or every application and print a
compact status with its configured links (UI, Swagger, repository…) and the
version exposed by version_url or version_command.

In a terminal, running 'hop app' with no argument opens a live TUI with the
probe results for every app. Use --table to print the table instead.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			interactive := term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stdin.Fd()))
			tuiAllowed := !asJSON && linkName == "" && !table && (useTUI || (len(args) == 0 && interactive))
			if len(cfg.Apps) == 0 && !tuiAllowed {
				return fmt.Errorf("no applications configured; add an apps: section to %s", a.resolvedConfigPath())
			}
			apps := cfg.Apps
			if len(args) > 0 {
				selected, err := selectApp(cfg.Apps, args[0])
				if err != nil {
					return err
				}
				apps = []config.AppConfig{selected}
			}
			if openLink && linkName == "" {
				return fmt.Errorf("--open requires --link NAME")
			}
			if linkName != "" {
				if len(apps) != 1 {
					return fmt.Errorf("specify one application to use --link")
				}
				link, err := findAppLink(apps[0], linkName)
				if err != nil {
					return err
				}
				if openLink {
					if !isBrowserURL(link.URL) {
						return fmt.Errorf("link %q is internal; run: %s", link.Name, link.Command)
					}
					if err := actions.OpenBrowser(link.URL); err != nil {
						return err
					}
					fmt.Fprintf(cmd.OutOrStdout(), "opened %s: %s\n", link.Name, link.URL)
					return nil
				}
				if link.Command != "" {
					fmt.Fprintln(cmd.OutOrStdout(), link.Command)
					return nil
				}
				fmt.Fprintln(cmd.OutOrStdout(), link.URL)
				return nil
			}
			engine, err := newDiagEngine(cfg)
			if err != nil {
				return err
			}
			if tuiAllowed {
				return runManagedAppsTUI(a, engine, apps)
			}

			start := time.Now()
			reports := engine.DiagnoseApps(cmd.Context(), apps)
			versions := make([]string, len(apps))
			components := make([][]appComponentSummary, len(apps))
			var wg sync.WaitGroup
			for index := range apps {
				wg.Add(1)
				go func(index int) {
					defer wg.Done()
					versions[index] = fetchAppVersion(cmd.Context(), apps[index])
					components[index] = summarizeAppComponents(cmd.Context(), apps[index].Components)
				}(index)
			}
			wg.Wait()

			summaries := make([]appSummary, len(apps))
			for index, app := range apps {
				report := reports[index]
				summaries[index] = appSummary{
					Name:        app.Name,
					Title:       app.Title,
					Icon:        app.Icon,
					Description: app.Description,
					Env:         app.Env,
					Host:        app.Host,
					Port:        app.Port,
					Status:      appStatus(report.Verdict),
					Verdict:     report.Verdict,
					Summary:     report.Summary,
					Version:     versions[index],
					Links:       app.RenderedLinks(),
					Probes:      report.Probes,
					Components:  components[index],
					CheckedAt:   report.CheckedAt,
				}
			}
			return writeAppSummaries(cmd, summaries, asJSON, time.Since(start))
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	cmd.Flags().BoolVar(&useTUI, "tui", false, "open the interactive app TUI (default with no args in a terminal)")
	cmd.Flags().BoolVar(&table, "table", false, "print the table instead of opening the TUI")
	cmd.Flags().StringVar(&linkName, "link", "", "print the URL of a named app link (ui, swagger, repo…)")
	cmd.Flags().BoolVar(&openLink, "open", false, "open the --link URL in the browser")
	return cmd
}

func isBrowserURL(raw string) bool {
	return strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://")
}

func findAppLink(app config.AppConfig, name string) (config.RenderedAppLink, error) {
	links := app.RenderedLinks()
	name = strings.TrimSpace(name)
	for _, link := range links {
		if strings.EqualFold(link.Name, name) || strings.EqualFold(link.Kind, name) {
			return link, nil
		}
	}
	names := make([]string, 0, len(links))
	for _, link := range links {
		names = append(names, link.Name)
	}
	if len(names) == 0 {
		return config.RenderedAppLink{}, fmt.Errorf("no links configured for %s", app.Name)
	}
	return config.RenderedAppLink{}, fmt.Errorf("unknown link %q for %s; available: %s", name, app.Name, strings.Join(names, ", "))
}

func appStatus(verdict diag.Severity) string {
	switch verdict {
	case diag.SeverityCritical:
		return "down"
	case diag.SeverityWarning:
		return "degraded"
	default:
		return "online"
	}
}

func writeAppSummaries(cmd *cobra.Command, summaries []appSummary, asJSON bool, duration time.Duration) error {
	out := cmd.OutOrStdout()
	if asJSON {
		payload := struct {
			Apps       []appSummary `json:"apps"`
			DurationMS int64        `json:"duration_ms"`
		}{Apps: summaries, DurationMS: duration.Milliseconds()}
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(payload)
	}
	for index, summary := range summaries {
		if index > 0 {
			fmt.Fprintln(out)
		}
		name := summary.Name
		if summary.Icon != "" {
			name = summary.Icon + " " + name
		}
		fmt.Fprintf(out, "%s  %s  %s\n", name, appEnvLabel(summary.Env), summary.Status)
		if summary.Title != "" && summary.Title != summary.Name {
			fmt.Fprintf(out, "  %s\n", summary.Title)
		}
		if summary.Description != "" {
			fmt.Fprintf(out, "  %s\n", summary.Description)
		}
		if summary.Host != "" {
			fmt.Fprintf(out, "  host     %s\n", appAddress(summary))
		}
		if summary.Version != "" {
			fmt.Fprintf(out, "  version  %s\n", summary.Version)
		}
		if summary.Summary != "" {
			fmt.Fprintf(out, "  status   %s\n", summary.Summary)
		}
		if len(summary.Components) > 0 {
			fmt.Fprintln(out, "  components")
			for _, component := range summary.Components {
				address := component.Host
				if component.Port > 0 {
					address = fmt.Sprintf("%s:%d", component.Host, component.Port)
				}
				line := component.Name
				if component.Title != "" && component.Title != component.Name {
					line += " (" + component.Title + ")"
				}
				if address != "" {
					line += " · " + address
				}
				if component.Version != "" {
					line += " · v" + component.Version
				}
				fmt.Fprintf(out, "    %s\n", line)
			}
		}
		if len(summary.Links) > 0 {
			fmt.Fprintln(out, "  links")
			for _, link := range summary.Links {
				name := link.DisplayName()
				if link.Kind != "" && link.Kind != link.Name {
					name = name + " (" + link.Kind + ")"
				}
				value := link.URL
				if link.Command != "" {
					value = link.Command
				}
				fmt.Fprintf(out, "    %-12s %s\n", name, value)
			}
		}
		if len(summary.Probes) > 0 {
			fmt.Fprintln(out, "  probes")
			for _, probe := range summary.Probes {
				mark := "✓"
				if !probe.OK {
					mark = "✗"
				}
				line := probe.Title
				if probe.Summary != "" {
					line += " · " + probe.Summary
				}
				if probe.Error != "" {
					line += " · " + probe.Error
				}
				fmt.Fprintf(out, "    %s %-18s %s\n", mark, probe.ID, line)
			}
		}
	}
	fmt.Fprintf(out, "\n%d applications checked in %s\n", len(summaries), duration.Round(time.Millisecond))
	return nil
}

func summarizeAppComponents(ctx context.Context, configured []config.AppComponentConfig) []appComponentSummary {
	if len(configured) == 0 {
		return nil
	}
	out := make([]appComponentSummary, len(configured))
	var wg sync.WaitGroup
	for index, component := range configured {
		out[index] = appComponentSummary{
			Name:       component.Name,
			Title:      component.Title,
			Host:       component.Host,
			Port:       component.Port,
			LogPaths:   component.LogFiles(),
			Servers:    component.Servers,
			Kubernetes: component.Kubernetes,
		}
		if component.VersionURL == "" && component.VersionCommand == "" {
			continue
		}
		wg.Add(1)
		go func(index int, component config.AppComponentConfig) {
			defer wg.Done()
			out[index].Version = fetchAppVersion(ctx, config.AppConfig{
				VersionURL:     component.VersionURL,
				VersionCommand: component.VersionCommand,
			})
		}(index, component)
	}
	wg.Wait()
	return out
}

func appEnvLabel(env string) string {
	if env == "" {
		return "[app]"
	}
	return "[" + env + "]"
}

func appAddress(summary appSummary) string {
	if summary.Port > 0 {
		return fmt.Sprintf("%s:%d", summary.Host, summary.Port)
	}
	return summary.Host
}

func fetchAppVersion(ctx context.Context, app config.AppConfig) string {
	if app.VersionCommand != "" {
		cmdCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		output, err := exec.CommandContext(cmdCtx, "sh", "-c", app.VersionCommand).Output()
		if err != nil {
			return ""
		}
		return firstNonEmptyLine(string(output))
	}
	if app.VersionURL == "" {
		return ""
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(reqCtx, http.MethodGet, app.VersionURL, nil)
	if err != nil {
		return ""
	}
	response, err := (&http.Client{Timeout: 3 * time.Second}).Do(request)
	if err != nil {
		return ""
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 400 {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if err != nil {
		return ""
	}
	return parseAppVersion(body)
}

func parseAppVersion(body []byte) string {
	text := strings.TrimSpace(string(body))
	if text == "" {
		return ""
	}
	var data any
	if err := json.Unmarshal(body, &data); err == nil {
		return versionFromJSON(data)
	}
	return firstNonEmptyLine(text)
}

func versionFromJSON(data any) string {
	switch value := data.(type) {
	case map[string]any:
		for _, key := range []string{"version", "build", "tag", "release", "git_commit", "commit"} {
			if nested, ok := value[key]; ok {
				if text := versionFromJSON(nested); text != "" {
					return text
				}
			}
		}
	case []any:
		if len(value) > 0 {
			return versionFromJSON(value[0])
		}
	case string:
		return truncateVersion(strings.TrimSpace(value))
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	return ""
}

func firstNonEmptyLine(value string) string {
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return truncateVersion(line)
		}
	}
	return ""
}

func truncateVersion(value string) string {
	const max = 80
	if len(value) <= max {
		return value
	}
	return value[:max-1] + "…"
}
