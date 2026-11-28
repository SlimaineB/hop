package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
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
	if source.ProxyJump != "" {
		args = append(args, "-J", source.ProxyJump)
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
	type result struct {
		entries []Entry
		err     error
	}
	results := make([]result, len(s.sources))
	var wg sync.WaitGroup
	for index, source := range s.sources {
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
	for index, result := range results {
		if result.err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", s.sources[index].Name(), result.err))
			continue
		}
		entries = append(entries, result.entries...)
	}
	sortEntries(entries)
	return entries, errs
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

// Copy streams a file between any two sources. When DST is a directory the
// source base name is appended.
func (s *Service) Copy(ctx context.Context, srcTarget, dstTarget string) (int64, error) {
	src, srcPath, err := s.Resolve(srcTarget)
	if err != nil {
		return 0, err
	}
	if src == nil {
		return 0, fmt.Errorf("copy source is required")
	}
	dst, dstPath, err := s.Resolve(dstTarget)
	if err != nil {
		return 0, err
	}
	if dst == nil {
		return 0, fmt.Errorf("copy destination is required")
	}
	if entry, err := dst.Stat(ctx, dstPath); err == nil && entry.IsDir {
		dstPath = joinPath(dstPath, path.Base(srcPath))
	}
	reader, err := src.Open(ctx, srcPath)
	if err != nil {
		return 0, err
	}
	defer reader.Close()
	writer, err := dst.Create(ctx, dstPath)
	if err != nil {
		return 0, err
	}
	written, copyErr := io.Copy(writer, reader)
	closeErr := writer.Close()
	if copyErr != nil {
		return written, copyErr
	}
	if closeErr != nil {
		return written, closeErr
	}
	return written, nil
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
