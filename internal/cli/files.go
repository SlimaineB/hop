package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/SlimaineB/hop/internal/actions"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/files"
	"github.com/SlimaineB/hop/internal/servers"
	"github.com/SlimaineB/hop/internal/tui"
)

type fileServiceLoader func() (*files.Service, error)
type serveDefault func(*files.Service) (files.Source, string, string, error)

type fileCommandSpec struct {
	use          string
	aliases      []string
	short        string
	long         string
	load         fileServiceLoader
	copyLoad     fileServiceLoader
	serveDefault serveDefault
}

func (a *App) loadFileService() (*files.Service, error) {
	cfg, _, err := config.Load(a.resolvedConfigPath())
	if err != nil {
		return nil, err
	}
	if err := requireFeature(cfg, "files", "Files"); err != nil {
		return nil, err
	}
	return files.NewFiles(cfg, servers.New(cfg))
}

func (a *App) loadS3Service() (*files.Service, error) {
	cfg, _, err := config.Load(a.resolvedConfigPath())
	if err != nil {
		return nil, err
	}
	if err := requireFeature(cfg, "s3", "S3"); err != nil {
		return nil, err
	}
	return files.NewS3(cfg)
}

// loadUnifiedFileService exposes local, SSH and S3 sources in one namespace.
// Buckets are simply the first path segment under an S3 source.
func (a *App) loadUnifiedFileService() (*files.Service, error) {
	cfg, _, err := config.Load(a.resolvedConfigPath())
	if err != nil {
		return nil, err
	}
	if cfg.SourceDisabled("files") && cfg.SourceDisabled("s3") {
		return nil, fmt.Errorf("files and s3 are disabled; enable one with 'hop features enable files' or 'hop features enable s3'")
	}
	return files.NewCombined(cfg, servers.New(cfg)), nil
}

// loadTransferService loads the primary backend for a copy command and merges
// the other enabled sources, so buckets, local paths and SSH hosts can all be
// used in the same SOURCE:PATH namespace.
func (a *App) loadTransferService(kind string) (*files.Service, error) {
	cfg, _, err := config.Load(a.resolvedConfigPath())
	if err != nil {
		return nil, err
	}
	if kind == "s3" {
		if err := requireFeature(cfg, "s3", "S3"); err != nil {
			return nil, err
		}
	} else if err := requireFeature(cfg, "files", "Files"); err != nil {
		return nil, err
	}
	service := files.NewCombined(cfg, servers.New(cfg))
	if kind == "s3" {
		service.AddSource(files.NewLocal("local", "."))
	}
	return service, nil
}

func (a *App) newFileCommand() *cobra.Command {
	return a.newFileLikeCommand(fileCommandSpec{
		use:     "files [SOURCE[:PATH]]",
		aliases: []string{"file", "fs"},
		short:   "Browse, copy and serve local, SSH and S3 files",
		long: `Browse local, SSH and S3 sources in one SOURCE:PATH namespace. With no target
in a terminal, an interactive browser opens: enter opens, backspace goes up,
/ filters, c marks, p pastes, y copies the target. Sources live under
'files.sources' and 's3.sources':

  - local: a directory root (default: current directory)
  - scp:   a remote directory over SSH (server: NAME reuses 'hop vm' entries)
  - s3:    a bucket source; buckets appear as directories at the source root

Examples:
  hop files                         browse every local, SSH and S3 source
  hop files ls logs:nginx           list a remote directory
  hop files ls lab:artifacts        list a bucket
  hop files cat local:README.md     stream a file to stdout
  hop files cp lab:artifacts/a.tgz vm:a.tgz
  hop files serve ./site --open     serve a directory over HTTP
  hop files serve lab:artifacts     serve a bucket over HTTP`,
		load:         a.loadUnifiedFileService,
		copyLoad:     a.loadUnifiedFileService,
		serveDefault: localServeDefault,
	})
}

func (a *App) newS3Command() *cobra.Command {
	cmd := a.newFileLikeCommand(fileCommandSpec{
		use:     "s3 [SOURCE[:BUCKET[/PREFIX]]]",
		aliases: []string{"buckets", "bucket"},
		short:   "S3-focused browse, copy and bucket administration",
		long: `Browse S3 buckets and objects with SOURCE:BUCKET/PREFIX. For a unified
browser over local, SSH and S3 sources, use 'hop files'; buckets appear there
as directories. This command stays S3-focused and keeps 'profiles'. With no
's3.sources', hop discovers the profiles in ~/.aws and queries all of them in
parallel. Sources can pin a profile, region, endpoint, one bucket, or a static bucket list.

Examples:
  hop s3                              list every profile and bucket
  hop s3 profiles                     show discovered AWS profiles
  hop s3 ls aws:artifacts             list one bucket
  hop s3 ls aws:artifacts/2026        list a prefix
  hop s3 cat aws:artifacts/build.tgz  stream an object
  hop s3 cp aws:artifacts/a.tgz backup:a.tgz
  hop s3 serve aws:artifacts --open   browse a bucket over HTTP`,
		load: a.loadS3Service,
		copyLoad: func() (*files.Service, error) {
			return a.loadTransferService("s3")
		},
		serveDefault: s3ServeDefault,
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "profiles",
		Short: "List AWS profiles discovered from ~/.aws",
		Long: `List the profiles found in ~/.aws/config and ~/.aws/credentials.

The ENV column uses an explicit s3.sources entry when one matches the profile or
source name, otherwise it infers the environment from the profile name. Set
env: explicitly when a profile name is ambiguous.

When 's3.sources' is empty, 'hop s3' queries every profile in parallel.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			profiles := files.AWSProfiles()
			if len(profiles) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no AWS profiles found in ~/.aws/config or ~/.aws/credentials")
				return nil
			}
			envs := map[string]string{}
			if cfg, _, err := config.Load(a.resolvedConfigPath()); err == nil && cfg != nil {
				for _, source := range cfg.S3.Sources {
					env := strings.ToLower(strings.TrimSpace(source.Env))
					if env == "" {
						continue
					}
					if source.Profile != "" {
						envs[strings.ToLower(source.Profile)] = env
					}
					if source.Name != "" {
						envs[strings.ToLower(source.Name)] = env
					}
				}
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(writer, "PROFILE\tENV")
			for _, profile := range profiles {
				env := envs[strings.ToLower(profile)]
				if env == "" {
					env = config.InferEnv(profile)
				}
				if env == "" {
					env = "-"
				}
				fmt.Fprintf(writer, "%s\t%s\n", profile, env)
			}
			return writer.Flush()
		},
	})
	return cmd
}

func (a *App) newFileLikeCommand(spec fileCommandSpec) *cobra.Command {
	var asJSON bool
	var useTUI bool
	cmd := &cobra.Command{
		Use:     spec.use,
		Aliases: spec.aliases,
		Short:   spec.short,
		Long:    spec.long,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := spec.load()
			if err != nil {
				return err
			}
			target := ""
			if len(args) > 0 {
				target = args[0]
			}
			interactive := term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stdin.Fd()))
			if !asJSON && (useTUI || (len(args) == 0 && interactive)) {
				return a.runFileTUI(spec, service, target)
			}
			return runFileList(cmd, service, target, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	cmd.Flags().BoolVar(&useTUI, "tui", false, "open the interactive browser (default with no target in a terminal)")
	copyLoad := spec.copyLoad
	if copyLoad == nil {
		copyLoad = spec.load
	}
	cmd.AddCommand(
		a.newFileListCommand(spec.load),
		a.newFileCatCommand(spec.load),
		a.newFileCopyCommand(copyLoad),
		a.newFileServeCommand(spec.load, spec.serveDefault),
	)
	return cmd
}

func (a *App) runFileTUI(spec fileCommandSpec, service *files.Service, target string) error {
	kind := strings.Fields(spec.use)[0]
	title := "files"
	if kind == "s3" {
		title = "s3 buckets"
	}
	copyService := service
	if kind == "s3" {
		if combined, err := a.loadTransferService("s3"); err == nil {
			copyService = combined
		}
	}
	executable, err := os.Executable()
	if err != nil || executable == "" {
		executable = "hop"
	}
	prefix := []string{}
	if a.configPath != "" {
		prefix = append(prefix, "--config", a.configPath)
	}
	program := tea.NewProgram(
		tui.NewFiles(tui.FileOptions{
			Service:     service,
			CopyService: copyService,
			Title:       title,
			Initial:     target,
			CatCmd: func(entry string) *exec.Cmd {
				args := append(append([]string{}, prefix...), kind, "cat", entry)
				return exec.Command(executable, args...)
			},
			CopyText: actions.Copy,
		}),
		tea.WithAltScreen(),
	)
	_, err = program.Run()
	return err
}

func (a *App) newFileListCommand(load fileServiceLoader) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "ls [TARGET]",
		Aliases: []string{"list"},
		Short:   "List configured sources or a target",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := load()
			if err != nil {
				return err
			}
			target := ""
			if len(args) > 0 {
				target = args[0]
			}
			return runFileList(cmd, service, target, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "JSON output")
	return cmd
}

func (a *App) newFileCatCommand(load fileServiceLoader) *cobra.Command {
	return &cobra.Command{
		Use:   "cat TARGET",
		Short: "Stream a file to stdout",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := load()
			if err != nil {
				return err
			}
			source, filePath, err := service.Resolve(args[0])
			if err != nil {
				return err
			}
			if source == nil {
				return fmt.Errorf("specify a file as SOURCE:PATH")
			}
			entry, err := source.Stat(cmd.Context(), filePath)
			if err != nil {
				return err
			}
			if entry.IsDir {
				return fmt.Errorf("%s is a directory", args[0])
			}
			reader, err := source.Open(cmd.Context(), filePath)
			if err != nil {
				return err
			}
			defer reader.Close()
			_, err = io.Copy(cmd.OutOrStdout(), reader)
			return err
		},
	}
}

func (a *App) newFileCopyCommand(load fileServiceLoader) *cobra.Command {
	var recursive bool
	var concurrency int
	var partConcurrency int
	var partSizeMiB int64
	cmd := &cobra.Command{
		Use:     "cp SRC DST",
		Aliases: []string{"copy"},
		Short:   "Copy a file or prefix between sources",
		Long: `Copy a file between sources. S3 sources use the AWS SDK v2 transfer
manager: multipart uploads/downloads and concurrent parts. Copies between two
sources on the same S3 endpoint use server-side copy so bytes never pass
through hop. With '--recursive', every object under a prefix or directory is
copied with several objects in flight.

Copy commands can mix buckets, local paths and SSH hosts, for example
'hop s3 cp lab:artifacts/build.tgz vm:build.tgz'.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := load()
			if err != nil {
				return err
			}
			opts := files.TransferOptions{
				PartSize:        partSizeMiB << 20,
				PartConcurrency: partConcurrency,
				Concurrency:     concurrency,
				Recursive:       recursive,
			}
			result, err := service.CopyWithOptions(cmd.Context(), args[0], args[1], opts)
			if result.Objects > 0 || result.Bytes > 0 {
				if recursive {
					fmt.Fprintf(cmd.OutOrStdout(), "copied %d objects (%s) %s -> %s\n",
						result.Objects, files.FormatSize(result.Bytes), args[0], args[1])
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "copied %s -> %s (%s)\n",
						args[0], args[1], files.FormatSize(result.Bytes))
				}
			}
			return err
		},
	}
	cmd.Flags().BoolVarP(&recursive, "recursive", "r", false, "copy directories or prefixes recursively")
	cmd.Flags().IntVar(&concurrency, "concurrency", 16, "number of objects copied in parallel")
	cmd.Flags().IntVar(&partConcurrency, "part-concurrency", 8, "number of parts transferred in parallel per object")
	cmd.Flags().Int64Var(&partSizeMiB, "part-size", 16, "multipart part size in MiB")
	return cmd
}

func (a *App) newFileServeCommand(load fileServiceLoader, fallback serveDefault) *cobra.Command {
	var bind string
	var port int
	var open bool
	cmd := &cobra.Command{
		Use:   "serve [TARGET]",
		Short: "Serve a directory over HTTP",
		Long: `Serve a directory over HTTP. Files are streamed through the source, so
remote backends work without a local mount. With no target, 'hop file' serves
the current directory and 'hop s3' serves the first configured bucket source.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := load()
			if err != nil {
				return err
			}
			var source files.Source
			var root, label string
			if len(args) > 0 {
				label = args[0]
				source, root, err = service.Resolve(label)
				if err != nil {
					return err
				}
			} else {
				source, root, label, err = fallback(service)
				if err != nil {
					return err
				}
			}
			if source == nil {
				return fmt.Errorf("specify a directory as SOURCE:PATH")
			}
			entry, err := source.Stat(cmd.Context(), root)
			if err != nil {
				return err
			}
			if !entry.IsDir {
				return fmt.Errorf("%s is not a directory", label)
			}
			listener, err := net.Listen("tcp", net.JoinHostPort(bind, strconv.Itoa(port)))
			if err != nil {
				return err
			}
			url := "http://" + listener.Addr().String() + "/"
			fmt.Fprintf(cmd.OutOrStdout(), "serving %s at %s\n", label, url)
			if open {
				if err := actions.OpenBrowser(url); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "open browser: %v\n", err)
				}
			}
			server := &http.Server{
				Handler:           files.NewHTTPHandler(source, root),
				ReadHeaderTimeout: 10 * time.Second,
			}
			go func() {
				<-cmd.Context().Done()
				shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = server.Shutdown(shutdownCtx)
			}()
			err = server.Serve(listener)
			if err == http.ErrServerClosed {
				return nil
			}
			return err
		},
	}
	cmd.Flags().StringVar(&bind, "bind", "127.0.0.1", "bind address")
	cmd.Flags().IntVar(&port, "port", 8080, "listen port (0 = random)")
	cmd.Flags().BoolVar(&open, "open", false, "open the URL in the browser")
	return cmd
}

func localServeDefault(*files.Service) (files.Source, string, string, error) {
	return files.NewLocal("local", "."), "", "local:.", nil
}

func s3ServeDefault(service *files.Service) (files.Source, string, string, error) {
	sources := service.Sources()
	if len(sources) == 0 {
		return nil, "", "", fmt.Errorf("no S3 sources configured")
	}
	source := sources[0]
	return source, "", source.Name() + ":", nil
}

func runFileList(cmd *cobra.Command, service *files.Service, target string, asJSON bool) error {
	start := time.Now()
	if target == "" {
		entries, errs := service.ListAll(cmd.Context())
		return writeFileEntries(cmd, entries, errs, asJSON, time.Since(start))
	}
	entries, err := service.List(cmd.Context(), target)
	if err != nil {
		return err
	}
	return writeFileEntries(cmd, entries, nil, asJSON, time.Since(start))
}

func writeFileEntries(cmd *cobra.Command, entries []files.Entry, errs []error, asJSON bool, duration time.Duration) error {
	out := cmd.OutOrStdout()
	if asJSON {
		payload := struct {
			Entries    []files.Entry `json:"entries"`
			Errors     []string      `json:"errors,omitempty"`
			DurationMS int64         `json:"duration_ms"`
		}{Entries: entries, DurationMS: duration.Milliseconds()}
		for _, err := range errs {
			payload.Errors = append(payload.Errors, err.Error())
		}
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(payload)
	}
	if len(entries) > 0 {
		writer := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(writer, "SOURCE\tTYPE\tNAME\tSIZE\tMODIFIED\tPATH")
		for _, entry := range entries {
			name := entry.Name
			if entry.IsDir {
				name += "/"
			}
			modified := "-"
			if !entry.ModTime.IsZero() {
				modified = entry.ModTime.Format("2006-01-02 15:04")
			}
			fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\n",
				entry.Source, entry.Type, name, files.FormatSize(entry.Size), modified, dash(entry.Path))
		}
		if err := writer.Flush(); err != nil {
			return err
		}
	}
	for _, err := range errs {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: %v\n", err)
	}
	if len(entries) == 0 && len(errs) > 0 {
		return errors.Join(errs...)
	}
	if len(entries) == 0 {
		fmt.Fprintln(out, "no files found")
		return nil
	}
	fmt.Fprintf(out, "\n%d entries in %s\n", len(entries), duration.Round(time.Millisecond))
	return nil
}
