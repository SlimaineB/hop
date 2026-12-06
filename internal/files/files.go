package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/servers"
)

// Entry is a file, directory, bucket or object exposed by a Source.
type Entry struct {
	Source  string    `json:"source"`
	Type    string    `json:"type"`
	Path    string    `json:"path"`
	Name    string    `json:"name"`
	Size    int64     `json:"size,omitempty"`
	ModTime time.Time `json:"mod_time,omitempty"`
	IsDir   bool      `json:"is_dir"`
	Bucket  string    `json:"bucket,omitempty"`
}

// Source is a listable and streamable file backend.
type Source interface {
	Name() string
	Type() string
	Join(base, name string) string
	List(ctx context.Context, path string) ([]Entry, error)
	Stat(ctx context.Context, path string) (Entry, error)
	Open(ctx context.Context, path string) (io.ReadCloser, error)
	Create(ctx context.Context, path string) (io.WriteCloser, error)
	Delete(ctx context.Context, path string, recursive bool) error
}

// Service groups the configured sources and resolves SOURCE:PATH targets.
type Service struct {
	sources []Source
	byName  map[string]Source
	timeout time.Duration
}

// NewFiles builds the configured local and SSH file sources. SCP sources that
// reference a server use the same SSH inventory as 'hop vm'.
func NewFiles(cfg *config.Config, serverSvc *servers.Service) (*Service, error) {
	if cfg == nil {
		cfg = config.Default()
	}
	service := &Service{
		byName:  map[string]Source{},
		timeout: cfg.Files.Timeout.Get(),
	}
	if service.timeout <= 0 {
		service.timeout = 8 * time.Second
	}
	for _, source := range cfg.Files.Sources {
		var backend Source
		switch source.Type {
		case "local":
			backend = NewLocal(source.Name, source.Root)
		case "scp":
			args, err := scpArgs(source, serverSvc)
			if err != nil {
				return nil, fmt.Errorf("file source %s: %w", source.Name, err)
			}
			backend = NewSCP(source.Name, source.Root, args)
		default:
			continue
		}
		service.sources = append(service.sources, backend)
		service.byName[strings.ToLower(source.Name)] = backend
	}
	if len(service.sources) == 0 {
		local := NewLocal("local", ".")
		service.sources = append(service.sources, local)
		service.byName["local"] = local
	}
	return service, nil
}

// NewCombined builds a service over every enabled file and S3 source. It is
// used by the web UI and by cross-backend copies, so a single target namespace
// can address local files, SSH hosts and buckets.
func NewCombined(cfg *config.Config, serverSvc *servers.Service) *Service {
	if cfg == nil {
		cfg = config.Default()
	}
	service := &Service{
		byName:  map[string]Source{},
		timeout: 8 * time.Second,
	}
	if cfg.SourceEnabled("files") {
		if other, err := NewFiles(cfg, serverSvc); err == nil {
			service.merge(other)
		} else {
			for _, source := range cfg.Files.Sources {
				if source.Type == "local" {
					service.AddSource(NewLocal(source.Name, source.Root))
				}
			}
		}
	}
	if cfg.SourceEnabled("s3") {
		if other, err := NewS3(cfg); err == nil {
			service.merge(other)
		}
	}
	if len(service.sources) == 0 {
		local := NewLocal("local", ".")
		service.sources = append(service.sources, local)
		service.byName["local"] = local
	}
	return service
}

func (s *Service) merge(other *Service) {
	if other == nil {
		return
	}
	for _, source := range other.sources {
		s.AddSource(source)
	}
	if other.timeout > s.timeout {
		s.timeout = other.timeout
	}
}

func scpArgs(source config.FileSourceConfig, serverSvc *servers.Service) ([]string, error) {
	if source.Server != "" {
		if serverSvc == nil {
			return nil, fmt.Errorf("server inventory unavailable")
		}
		return serverSvc.SSHArgs(source.Server)
	}
	if source.Host == "" {
		return nil, fmt.Errorf("scp source needs server or host")
	}
	args := []string{"-o", "ConnectTimeout=10"}
	if source.Port > 0 {
		args = append(args, "-p", strconv.Itoa(source.Port))
	}
	if source.User != "" {
		args = append(args, "-l", source.User)
	}
	proxyJump := source.ProxyJump
	if proxyJump != "" && serverSvc != nil {
		proxyJump = serverSvc.ResolveProxyJump(proxyJump)
	}
	if proxyJump != "" {
		args = append(args, "-J", proxyJump)
	}
	return append(args, source.Host), nil
}

func (s *Service) Sources() []Source {
	out := make([]Source, len(s.sources))
	copy(out, s.sources)
	return out
}

func (s *Service) Names() []string {
	names := make([]string, 0, len(s.sources))
	for _, source := range s.sources {
		names = append(names, source.Name())
	}
	return names
}

// AddSource registers an extra source, for example a local working directory
// used by 'hop s3 cp' to upload and download objects.
func (s *Service) AddSource(source Source) {
	if source == nil {
		return
	}
	name := strings.ToLower(source.Name())
	if _, exists := s.byName[name]; exists {
		return
	}
	s.sources = append(s.sources, source)
	s.byName[name] = source
}

// Resolve parses SOURCE:PATH. A bare source name lists its root; a bare path
// falls back to the local source so 'hop file .' and 'hop file serve /tmp'
// work without a prefix.
func (s *Service) Resolve(raw string) (Source, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, "", nil
	}
	if name, rest, ok := strings.Cut(raw, ":"); ok {
		name = strings.TrimSpace(name)
		if source, exists := s.byName[strings.ToLower(name)]; exists {
			if _, isLocal := source.(*Local); isLocal {
				return source, rest, nil
			}
			return source, strings.TrimLeft(rest, "/"), nil
		}
		if name != "" && !strings.ContainsAny(name, `/\`) {
			return nil, "", fmt.Errorf("unknown source %q (configured: %s)", name, strings.Join(s.Names(), ", "))
		}
	}
	if source, exists := s.byName[strings.ToLower(raw)]; exists {
		return source, "", nil
	}
	if source, exists := s.byName["local"]; exists {
		return source, config.ExpandPath(raw), nil
	}
	if len(s.sources) == 1 {
		return s.sources[0], raw, nil
	}
	return nil, "", fmt.Errorf("unknown source %q (configured: %s)", raw, strings.Join(s.Names(), ", "))
}

// ListAll lists every source in parallel so buckets and directories appear at
// once. A slow or broken backend does not block the others.
func (s *Service) ListAll(ctx context.Context) ([]Entry, []error) {
	return s.ListAllType(ctx, "")
}

// ListAllType lists every source of the given backend type in parallel. An
// empty sourceType lists all configured sources.
func (s *Service) ListAllType(ctx context.Context, sourceType string) ([]Entry, []error) {
	sources := make([]Source, 0, len(s.sources))
	for _, source := range s.sources {
		if sourceType == "" || source.Type() == sourceType {
			sources = append(sources, source)
		}
	}
	type result struct {
		entries []Entry
		err     error
	}
	results := make([]result, len(sources))
	var wg sync.WaitGroup
	for index, source := range sources {
		wg.Add(1)
		go func(index int, source Source) {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, s.timeout)
			defer cancel()
			entries, err := source.List(cctx, "")
			results[index] = result{entries: entries, err: err}
		}(index, source)
	}
	wg.Wait()

	entries := make([]Entry, 0)
	var errs []error
	for _, result := range results {
		if result.err != nil {
			errs = append(errs, result.err)
			continue
		}
		entries = append(entries, result.entries...)
	}
	sortEntries(entries)
	return entries, errs
}

// Parent returns the target one directory above target. Local sources can walk
// above their configured root using absolute paths; other sources stay inside
// their own namespace.
func (s *Service) Parent(target string) (string, bool) {
	source, rel, err := s.Resolve(target)
	if err != nil || source == nil {
		return "", false
	}
	if parent, ok := source.(interface {
		Parent(string) (string, bool)
	}); ok {
		path, ok := parent.Parent(rel)
		if !ok {
			return "", false
		}
		return source.Name() + ":" + path, true
	}
	clean := path.Clean(strings.TrimSuffix(strings.TrimSpace(rel), "/"))
	if clean == "" || clean == "." || clean == "/" {
		return "", false
	}
	parent := path.Dir(clean)
	if parent == "." || parent == "/" {
		parent = ""
	}
	return source.Name() + ":" + parent, true
}

func (s *Service) List(ctx context.Context, target string) ([]Entry, error) {
	source, rel, err := s.Resolve(target)
	if err != nil {
		return nil, err
	}
	if source == nil {
		entries, errs := s.ListAll(ctx)
		if len(errs) > 0 {
			return entries, errors.Join(errs...)
		}
		return entries, nil
	}
	cctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	entries, err := source.List(cctx, rel)
	if err != nil {
		return nil, err
	}
	sortEntries(entries)
	return entries, nil
}

func (s *Service) Delete(ctx context.Context, target string, recursive bool) error {
	source, rel, err := s.Resolve(target)
	if err != nil {
		return err
	}
	if source == nil {
		return fmt.Errorf("target is required")
	}
	rel = strings.TrimSpace(rel)
	if rel == "" || rel == "." || rel == string(filepath.Separator) {
		return fmt.Errorf("refusing to delete a source root")
	}
	return source.Delete(ctx, rel, recursive)
}

func sortEntries(entries []Entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Source != entries[j].Source {
			return entries[i].Source < entries[j].Source
		}
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
}

func joinPath(base, name string) string {
	base = strings.Trim(strings.TrimSpace(base), "/")
	name = strings.Trim(strings.TrimSpace(name), "/")
	if base == "." {
		base = ""
	}
	if name == "." {
		name = ""
	}
	if base == "" {
		return name
	}
	if name == "" {
		return base
	}
	return base + "/" + name
}

func FormatSize(size int64) string {
	if size <= 0 {
		return "-"
	}
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(size)/float64(div), "KMGTPE"[exp])
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	safe := true
	for _, r := range value {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && !strings.ContainsRune("-_./:@%+=,~", r) {
			safe = false
			break
		}
	}
	if safe {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
