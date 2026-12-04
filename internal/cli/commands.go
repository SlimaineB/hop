package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"

	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/diag"
	"github.com/SlimaineB/hop/internal/servers"
	"github.com/SlimaineB/hop/internal/tui"
	"github.com/SlimaineB/hop/internal/version"
)

func (a *App) newContextsCommand() *cobra.Command {
	var asJSON bool
	var asTable bool
	var asTUI bool
	cmd := &cobra.Command{
		Use:     "contexts",
		Aliases: []string{"ctx", "context"},
		Short:   "Manage hop contexts",
		Long: `Manage hop contexts. A hop context is a named config directory next to
the base config (the base config directory is the "default" context).

In a terminal this opens the context manager: use, add, rename, edit and delete
hop contexts. Otherwise it prints a table. Kubernetes contexts are managed from
the pod TUI (press c) or /kubernetes > Configure, not here.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			set, err := a.loadHopContexts()
			if err != nil {
				return err
			}
			active := a.contextName
			if active == "" {
				active = set.DefaultName
			}
			if asJSON {
				return writeHopContextsJSON(cmd, set, active)
			}
			interactive := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
			if asTUI || (interactive && !asTable) {
				return a.runHopContextsTUI(set, active)
			}
			return writeHopContextsTable(cmd, set, active)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	cmd.Flags().BoolVar(&asTable, "table", false, "print the table instead of the TUI")
	cmd.Flags().BoolVar(&asTUI, "tui", false, "open the interactive context manager")
	return cmd
}

type hopContextRow struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Default bool   `json:"default"`
	Active  bool   `json:"active"`
}

func hopContextRows(set *config.ContextSet, active string) []hopContextRow {
	rows := make([]hopContextRow, 0, len(set.Contexts))
	for _, ctx := range set.Contexts {
		rows = append(rows, hopContextRow{
			Name:    ctx.Name,
			Path:    ctx.Path,
			Default: ctx.Name == set.DefaultName,
			Active:  ctx.Name == active,
		})
	}
	return rows
}

func writeHopContextsJSON(cmd *cobra.Command, set *config.ContextSet, active string) error {
	return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{
		"default":  set.DefaultName,
		"active":   active,
		"contexts": hopContextRows(set, active),
	})
}

func writeHopContextsTable(cmd *cobra.Command, set *config.ContextSet, active string) error {
	if len(set.Contexts) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "no hop contexts configured")
		return nil
	}
	writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
	fmt.Fprintln(writer, "NAME\tDEFAULT\tACTIVE\tPATH")
	for _, row := range hopContextRows(set, active) {
		def := ""
		if row.Default {
			def = "*"
		}
		act := ""
		if row.Active {
			act = "*"
		}
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", row.Name, def, act, row.Path)
	}
	return writer.Flush()
}

func hopContextItems(set *config.ContextSet, active string) []tui.HopContextItem {
	items := make([]tui.HopContextItem, 0, len(set.Contexts))
	for _, ctx := range set.Contexts {
		items = append(items, tui.HopContextItem{
			Name:    ctx.Name,
			Path:    ctx.Path,
			Default: ctx.Name == set.DefaultName,
			Active:  ctx.Name == active,
		})
	}
	return items
}

func (a *App) runHopContextsTUI(set *config.ContextSet, active string) error {
	activeName := active
	withSet := func(fn func(*config.ContextSet) error) error {
		fresh, err := config.LoadContexts(config.DefaultDir())
		if err != nil {
			return err
		}
		if err := fn(fresh); err != nil {
			return err
		}
		a.contexts = fresh
		return nil
	}
	program := tea.NewProgram(
		tui.NewHopContexts(tui.HopContextOptions{
			Items:   hopContextItems(set, activeName),
			Default: set.DefaultName,
			Active:  activeName,
			Use: func(name string) error {
				err := withSet(func(fresh *config.ContextSet) error { return fresh.SetDefault(name) })
				if err == nil {
					activeName = name
					a.contextName = name
				}
				return err
			},
			Create: func(name string) error {
				return withSet(func(fresh *config.ContextSet) error {
					_, err := fresh.Create(name)
					return err
				})
			},
			Rename: func(oldName, newName string) error {
				err := withSet(func(fresh *config.ContextSet) error {
					_, err := fresh.Rename(oldName, newName)
					return err
				})
				if err == nil && activeName == oldName {
					activeName = newName
					a.contextName = newName
				}
				return err
			},
			Delete: func(name string) error {
				err := withSet(func(fresh *config.ContextSet) error { return fresh.Delete(name) })
				if err == nil && activeName == name {
					activeName = ""
				}
				return err
			},
			Reload: func() ([]tui.HopContextItem, string, string, error) {
				fresh, err := config.LoadContexts(config.DefaultDir())
				if err != nil {
					return nil, "", "", err
				}
				a.contexts = fresh
				if _, ok := fresh.Find(activeName); !ok {
					activeName = fresh.DefaultName
				}
				a.contextName = activeName
				return hopContextItems(fresh, activeName), fresh.DefaultName, activeName, nil
			},
		}),
		tea.WithAltScreen(),
	)
	_, err := program.Run()
	return err
}

func (a *App) newConfigCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage the hop configuration",
	}
	cmd.AddCommand(
		a.newConfigGitCommand(),
		a.newConfigContextCommand(),
		a.newConfigAppCommand(),
		a.newConfigLoginCommand(),
		a.newConfigShortcutCommand(),
		a.newConfigAliasCommand(),
		a.newConfigSourcesCommand(),
		a.newConfigToggleCommand(true),
		a.newConfigToggleCommand(false),
		&cobra.Command{
			Use:   "init",
			Short: "Create an example configuration",
			RunE: func(cmd *cobra.Command, args []string) error {
				path := a.configPath
				if path == "" {
					path = os.Getenv(config.EnvConfig)
				}
				created, err := config.Init(path)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "config created: %s\n", created)
				return nil
			},
		},
		&cobra.Command{
			Use:   "path",
			Short: "Print the effective config path",
			RunE: func(cmd *cobra.Command, args []string) error {
				fmt.Fprintln(cmd.OutOrStdout(), a.resolvedConfigPath())
				return nil
			},
		},
		&cobra.Command{
			Use:   "show",
			Short: "Print the resolved configuration",
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, _, err := config.Load(a.resolvedConfigPath())
				if err != nil {
					return err
				}
				redacted := *cfg
				redacted.Providers = make(map[string]config.ProviderConfig, len(cfg.Providers))
				for id, provider := range cfg.Providers {
					if provider.Token != "" {
						provider.Token = "***"
					}
					redacted.Providers[id] = provider
				}
				data, err := yaml.Marshal(&redacted)
				if err != nil {
					return err
				}
				_, err = cmd.OutOrStdout().Write(data)
				return err
			},
		},
		a.newConfigServerCommand(),
		&cobra.Command{
			Use:   "check",
			Short: "Validate the configuration and kubeconfigs",
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, path, err := config.Load(a.resolvedConfigPath())
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "config: %s\n", path)
				fmt.Fprintf(cmd.OutOrStdout(), "concurrency: %d · timeout: %s · cache: %s\n",
					cfg.Kube.Concurrency, cfg.Kube.RequestTimeout.Get(), cfg.Kube.CacheTTL.Get())
				warnings := 0
				if !cfg.SourceDisabled("pods") {
					for _, kubeconfig := range resolvedKubeconfigs(cfg) {
						if _, err := os.Stat(kubeconfig); err != nil {
							fmt.Fprintf(cmd.ErrOrStderr(), "warning: kubeconfig not found: %s\n", kubeconfig)
							warnings++
							continue
						}
						fmt.Fprintf(cmd.OutOrStdout(), "kubeconfig: %s\n", kubeconfig)
					}
				}
				if !cfg.SourceDisabled("tickets") {
					if cfg.Issues.DefaultProvider != "" {
						if _, ok := cfg.Providers[cfg.Issues.DefaultProvider]; !ok {
							fmt.Fprintf(cmd.ErrOrStderr(), "warning: issues.default_provider %q is not configured\n", cfg.Issues.DefaultProvider)
							warnings++
						}
					}
					for id, provider := range cfg.Providers {
						if strings.TrimSpace(provider.Type) == "" {
							fmt.Fprintf(cmd.ErrOrStderr(), "warning: provider %s has no type\n", id)
							warnings++
						}
					}
				}
				if _, err := diag.NewEngine(cfg.Diagnostics); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: diagnostics: %v\n", err)
					warnings++
				}
				for _, app := range cfg.Apps {
					if len(app.Probes) == 0 && len(app.Components) == 0 && app.Port == 0 && app.HealthURL == "" && app.MetricsURL == "" && app.LogPath == "" {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: app %s has no probe; set port, health_url, log_path or probes\n", app.Name)
						warnings++
					}
				}
				for _, shortcut := range cfg.Shortcuts {
					if strings.TrimSpace(shortcut.Name) == "" {
						fmt.Fprintln(cmd.ErrOrStderr(), "warning: shortcut without a name")
						warnings++
						continue
					}
					if !config.ValidShortcutURL(shortcut.URL) {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: shortcut %s has an invalid URL: %s\n", shortcut.Name, shortcut.URL)
						warnings++
					}
				}
				for _, alias := range cfg.Aliases {
					if strings.TrimSpace(alias.Name) == "" {
						fmt.Fprintln(cmd.ErrOrStderr(), "warning: alias without a name")
						warnings++
						continue
					}
					if alias.Kind() == "" {
						fmt.Fprintf(cmd.ErrOrStderr(), "warning: alias %s must define exactly one valid url or command\n", alias.Name)
						warnings++
					}
				}
				if warnings > 0 {
					return fmt.Errorf("%d warning(s)", warnings)
				}
				fmt.Fprintln(cmd.OutOrStdout(), "config OK")
				return nil
			},
		},
	)
	return cmd
}

func (a *App) newConfigServerCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "server",
		Short: "Manage the VM/server inventory",
	}
	var (
		sshAlias   string
		host       string
		user       string
		port       int
		env        string
		proxyJump  string
		metrics    string
		health     string
		tags       []string
		checkPorts []int
		noSSH      bool
		noNetwork  bool
		noMetrics  bool
		asJSON     bool
	)
	add := &cobra.Command{
		Use:   "add NAME [user@host] [tags...]",
		Short: "Add or update a VM/server",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			if name == "" {
				return fmt.Errorf("server name is required")
			}
			positionalTags := append([]string{}, args[1:]...)
			if len(positionalTags) > 0 && strings.Contains(positionalTags[0], "@") && host == "" && user == "" {
				parts := strings.SplitN(positionalTags[0], "@", 2)
				user = parts[0]
				host = parts[1]
				positionalTags = positionalTags[1:]
			}
			allTags := append(append([]string{}, tags...), positionalTags...)
			entry := config.ServerConfig{
				Name:           name,
				SSH:            strings.TrimSpace(sshAlias),
				Host:           strings.TrimSpace(host),
				User:           strings.TrimSpace(user),
				Port:           port,
				ProxyJump:      strings.TrimSpace(proxyJump),
				Env:            strings.TrimSpace(env),
				Tags:           allTags,
				MetricsURL:     strings.TrimSpace(metrics),
				DisableMetrics: noMetrics,
				HealthURL:      strings.TrimSpace(health),
				CheckPorts:     checkPorts,
			}
			if noSSH {
				disabled := false
				entry.SSHChecks = &disabled
			}
			if noNetwork {
				disabled := false
				entry.NetworkChecks = &disabled
			}
			if entry.SSH == "" && entry.Host == "" {
				entry.SSH = name
			}
			path, err := config.UpsertServer(a.resolvedConfigPath(), entry)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "server saved: %s (%s)\n", name, path)
			return nil
		},
	}
	add.Flags().StringVar(&sshAlias, "ssh", "", "SSH alias or target")
	add.Flags().StringVar(&host, "host", "", "hostname or IP")
	add.Flags().StringVar(&user, "user", "", "SSH user")
	add.Flags().IntVar(&port, "port", 0, "SSH port")
	add.Flags().StringVar(&env, "env", "", "environment")
	add.Flags().StringVar(&proxyJump, "proxy-jump", "", "SSH ProxyJump")
	add.Flags().StringVar(&metrics, "metrics-url", "", "Prometheus metrics URL")
	add.Flags().StringVar(&health, "health-url", "", "health endpoint URL")
	add.Flags().StringSliceVar(&tags, "tags", nil, "tags (comma separated or repeated)")
	add.Flags().IntSliceVar(&checkPorts, "check-port", nil, "TCP ports to probe (comma separated or repeated)")
	add.Flags().BoolVar(&noSSH, "no-ssh-checks", false, "disable SSH machine checks")
	add.Flags().BoolVar(&noNetwork, "no-network-checks", false, "disable ping and TCP probes")
	add.Flags().BoolVar(&noMetrics, "no-metrics", false, "disable the /metrics endpoint check")

	list := &cobra.Command{
		Use:   "list",
		Short: "List discovered VMs/servers",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			service := servers.New(cfg)
			inventory, err := service.List()
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"servers": inventory})
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(writer, "NAME\tSSH\tHOST\tUSER\tPORT\tENV\tTAGS\tSOURCE")
			for _, server := range inventory {
				sshName := server.SSH
				if sshName == "" {
					sshName = "-"
				}
				envName := server.Env
				if envName == "" {
					envName = "-"
				}
				source := server.Source
				if source == "" {
					source = "-"
				}
				tagText := "-"
				if len(server.Tags) > 0 {
					tagText = strings.Join(server.Tags, ",")
				}
				fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s\n",
					server.Name, sshName, server.Host, server.User, server.Port, envName, tagText, source)
			}
			return writer.Flush()
		},
	}
	list.Flags().BoolVar(&asJSON, "json", false, "JSON output")

	remove := &cobra.Command{
		Use:   "remove NAME",
		Short: "Remove a VM/server from the hop config",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := config.RemoveServer(a.resolvedConfigPath(), args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "server removed: %s (%s)\n", args[0], path)
			return nil
		},
	}

	cmd.AddCommand(add, list, remove)
	return cmd
}

func (a *App) newConfigAppCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "app",
		Short: "Manage the application inventory",
	}
	var (
		title       string
		icon        string
		description string
		env         string
		host        string
		port        int
		health      string
		metrics     string
		logPath     string
		logPaths    []string
		logKeywords []string
		versionURL  string
		versionCmd  string
		tags        []string
		asJSON      bool
	)
	add := &cobra.Command{
		Use:   "add NAME [url]",
		Short: "Add or update an application",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			if name == "" {
				return fmt.Errorf("app name is required")
			}
			if len(args) > 1 {
				rawURL := strings.TrimSpace(args[1])
				if health == "" {
					health = rawURL
				}
				if parsed, err := url.Parse(rawURL); err == nil {
					if host == "" {
						host = parsed.Hostname()
					}
					if port == 0 {
						if p, err := strconv.Atoi(parsed.Port()); err == nil {
							port = p
						}
					}
				}
			}
			entry := config.AppConfig{
				Name:           name,
				Title:          strings.TrimSpace(title),
				Icon:           strings.TrimSpace(icon),
				Description:    strings.TrimSpace(description),
				Env:            strings.TrimSpace(env),
				Host:           strings.TrimSpace(host),
				Port:           port,
				HealthURL:      strings.TrimSpace(health),
				MetricsURL:     strings.TrimSpace(metrics),
				LogPath:        strings.TrimSpace(logPath),
				LogPaths:       logPaths,
				LogKeywords:    logKeywords,
				VersionURL:     strings.TrimSpace(versionURL),
				VersionCommand: strings.TrimSpace(versionCmd),
				Tags:           tags,
			}
			path, err := config.UpsertApp(a.resolvedConfigPath(), entry)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "app saved: %s (%s)\n", name, path)
			return nil
		},
	}
	add.Flags().StringVar(&title, "title", "", "display title")
	add.Flags().StringVar(&icon, "icon", "", "icon emoji, text or image URL")
	add.Flags().StringVar(&description, "description", "", "short description")
	add.Flags().StringVar(&env, "env", "", "environment")
	add.Flags().StringVar(&host, "host", "", "hostname or IP")
	add.Flags().IntVar(&port, "port", 0, "port")
	add.Flags().StringVar(&health, "health-url", "", "health endpoint URL")
	add.Flags().StringVar(&metrics, "metrics-url", "", "Prometheus metrics URL")
	add.Flags().StringVar(&logPath, "log-path", "", "log file path or glob")
	add.Flags().StringSliceVar(&logPaths, "log-paths", nil, "additional log file paths or globs (comma separated or repeated)")
	add.Flags().StringSliceVar(&logKeywords, "log-keywords", nil, "log keywords that indicate a problem (comma separated or repeated)")
	add.Flags().StringVar(&versionURL, "version-url", "", "version endpoint URL")
	add.Flags().StringVar(&versionCmd, "version-command", "", "version command")
	add.Flags().StringSliceVar(&tags, "tags", nil, "tags (comma separated or repeated)")

	list := &cobra.Command{
		Use:   "list",
		Short: "List configured applications",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"apps": cfg.Apps})
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(writer, "NAME\tICON\tTITLE\tENV\tHOST\tPORT\tHEALTH\tTAGS")
			for _, app := range cfg.Apps {
				hostName := app.Host
				if hostName == "" {
					hostName = "-"
				}
				envName := app.Env
				if envName == "" {
					envName = "-"
				}
				healthURL := app.HealthURL
				if healthURL == "" {
					healthURL = "-"
				}
				iconName := app.Icon
				if iconName == "" {
					iconName = "-"
				}
				tagText := "-"
				if len(app.Tags) > 0 {
					tagText = strings.Join(app.Tags, ",")
				}
				fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\n",
					app.Name, iconName, app.Title, envName, hostName, app.Port, healthURL, tagText)
			}
			return writer.Flush()
		},
	}
	list.Flags().BoolVar(&asJSON, "json", false, "JSON output")

	remove := &cobra.Command{
		Use:   "remove NAME",
		Short: "Remove an application from the hop config",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := config.RemoveApp(a.resolvedConfigPath(), args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "app removed: %s (%s)\n", args[0], path)
			return nil
		},
	}

	cmd.AddCommand(add, list, remove)
	return cmd
}

func (a *App) newConfigLoginCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Manage login providers",
	}
	var (
		title       string
		description string
		tags        []string
		asJSON      bool
	)
	add := &cobra.Command{
		Use:   "add NAME COMMAND [args...]",
		Short: "Add or update a login provider",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			entry := config.LoginConfig{
				Name:        strings.TrimSpace(args[0]),
				Title:       strings.TrimSpace(title),
				Command:     strings.Join(args[1:], " "),
				Description: strings.TrimSpace(description),
				Tags:        tags,
			}
			path, err := config.UpsertLogin(a.resolvedConfigPath(), entry)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "login saved: %s (%s)\n", entry.Name, path)
			return nil
		},
	}
	add.Flags().StringVar(&title, "title", "", "display title")
	add.Flags().StringVar(&description, "description", "", "short description")
	add.Flags().StringSliceVar(&tags, "tags", nil, "tags (comma separated or repeated)")

	list := &cobra.Command{
		Use:   "list",
		Short: "List login providers (builtins and configured)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			configured := map[string]bool{}
			for _, service := range cfg.Login.Services {
				configured[strings.ToLower(service.Name)] = true
			}
			services := config.MergeLogins(cfg.Login.Services)
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(map[string]any{"services": services})
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(writer, "NAME\tTITLE\tCOMMAND\tSOURCE")
			for _, service := range services {
				source := "builtin"
				if configured[strings.ToLower(service.Name)] {
					source = "config"
				}
				fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", service.Name, service.Title, service.Command, source)
			}
			return writer.Flush()
		},
	}
	list.Flags().BoolVar(&asJSON, "json", false, "JSON output")

	remove := &cobra.Command{
		Use:   "remove NAME",
		Short: "Remove a configured login provider",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := config.RemoveLogin(a.resolvedConfigPath(), args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "login removed: %s (%s)\n", args[0], path)
			return nil
		},
	}

	cmd.AddCommand(add, list, remove)
	return cmd
}

func (a *App) newConfigShortcutCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "shortcut",
		Short: "Manage browser shortcuts for hop link",
	}
	var description string
	var extraKeywords []string
	add := &cobra.Command{
		Use:   "add NAME URL [keywords...]",
		Short: "Add or update a browser shortcut",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			rawURL := strings.TrimSpace(args[1])
			if !config.ValidShortcutURL(rawURL) {
				return fmt.Errorf("invalid http(s) URL: %s", rawURL)
			}
			keywords := append(append([]string{}, extraKeywords...), args[2:]...)
			path, err := config.UpsertShortcut(a.resolvedConfigPath(), config.ShortcutConfig{
				Name:        name,
				URL:         rawURL,
				Keywords:    keywords,
				Description: description,
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "shortcut saved: %s (%s)\n", name, path)
			return nil
		},
	}
	add.Flags().StringVar(&description, "description", "", "shortcut description")
	add.Flags().StringSliceVar(&extraKeywords, "keywords", nil, "keywords (comma separated or repeated)")

	list := &cobra.Command{
		Use:   "list",
		Short: "List configured browser shortcuts",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _, err := config.Load(a.resolvedConfigPath())
			if err != nil {
				return err
			}
			hits := config.MatchShortcuts(cfg.Shortcuts, nil)
			return printShortcuts(cmd, hits, false)
		},
	}
	remove := &cobra.Command{
		Use:   "remove NAME",
		Short: "Remove a browser shortcut",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := config.RemoveShortcut(a.resolvedConfigPath(), args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "shortcut removed: %s (%s)\n", args[0], path)
			return nil
		},
	}
	cmd.AddCommand(add, list, remove)
	return cmd
}

func (a *App) newCacheCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cache",
		Short: "Manage the on-disk pod snapshot cache",
	}
	cmd.AddCommand(
		&cobra.Command{
			Use:   "clear",
			Short: "Delete cached snapshots",
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, _, err := config.Load(a.resolvedConfigPath())
				if err != nil {
					return err
				}
				service, err := app.New(cfg)
				if err != nil {
					return err
				}
				defer service.Close()
				count, err := service.ClearCache()
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%d file(s) deleted in %s\n", count, service.CacheDir())
				return nil
			},
		},
		&cobra.Command{
			Use:   "dir",
			Short: "Print the cache directory",
			RunE: func(cmd *cobra.Command, args []string) error {
				cfg, _, err := config.Load(a.resolvedConfigPath())
				if err != nil {
					return err
				}
				service, err := app.New(cfg)
				if err != nil {
					return err
				}
				defer service.Close()
				dir := service.CacheDir()
				if dir == "" {
					fmt.Fprintln(cmd.OutOrStdout(), "cache disabled")
					return nil
				}
				fmt.Fprintln(cmd.OutOrStdout(), dir)
				return nil
			},
		},
	)
	return cmd
}

func (a *App) newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintln(cmd.OutOrStdout(), version.String())
		},
	}
}

func resolvedKubeconfigs(cfg *config.Config) []string {
	if len(cfg.Kube.Kubeconfigs) > 0 {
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

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
