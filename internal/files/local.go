package files

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/SlimaineB/hop/internal/config"
)

type Local struct {
	name string
	root string
}

func NewLocal(name, root string) *Local {
	return &Local{name: name, root: root}
}

func (l *Local) Name() string { return l.name }
func (l *Local) Type() string { return "local" }

func (l *Local) Join(base, name string) string {
	if base == "" {
		return name
	}
	return filepath.ToSlash(filepath.Join(base, filepath.FromSlash(name)))
}

func (l *Local) resolve(rel string) string {
	rel = config.ExpandPath(strings.TrimSpace(rel))
	if filepath.IsAbs(rel) {
		return filepath.Clean(rel)
	}
	return filepath.Join(l.root, filepath.FromSlash(rel))
}

func (l *Local) List(ctx context.Context, rel string) ([]Entry, error) {
	dir := l.resolve(rel)
	items, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", l.name, err)
	}
	entries := make([]Entry, 0, len(items))
	for _, item := range items {
		entry := Entry{
			Source: l.name,
			Type:   l.Type(),
			Path:   l.Join(rel, item.Name()),
			Name:   item.Name(),
			IsDir:  item.IsDir(),
		}
		if info, err := item.Info(); err == nil {
			entry.Size = info.Size()
			entry.ModTime = info.ModTime()
			entry.IsDir = info.IsDir()
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (l *Local) Stat(ctx context.Context, rel string) (Entry, error) {
	target := l.resolve(rel)
	info, err := os.Stat(target)
	if err != nil {
		return Entry{}, err
	}
	name := info.Name()
	if rel == "" || rel == "." {
		name = filepath.Base(target)
	}
	return Entry{
		Source:  l.name,
		Type:    l.Type(),
		Path:    rel,
		Name:    name,
		Size:    info.Size(),
		ModTime: info.ModTime(),
		IsDir:   info.IsDir(),
	}, nil
}

func (l *Local) Open(ctx context.Context, rel string) (io.ReadCloser, error) {
	return os.Open(l.resolve(rel))
}

func (l *Local) Create(ctx context.Context, rel string) (io.WriteCloser, error) {
	target := l.resolve(rel)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, err
	}
	return os.Create(target)
}

func (l *Local) Delete(ctx context.Context, rel string, recursive bool) error {
	target := l.resolve(rel)
	if target == "" || target == "." || target == string(filepath.Separator) || target == filepath.Clean(l.root) {
		return fmt.Errorf("%s: refusing to delete the source root", l.name)
	}
	info, err := os.Lstat(target)
	if err != nil {
		return fmt.Errorf("%s: %w", l.name, err)
	}
	if info.IsDir() {
		if !recursive {
			return fmt.Errorf("%s: %s is a directory (recursive delete required)", l.name, rel)
		}
		if err := os.RemoveAll(target); err != nil {
			return fmt.Errorf("%s: %w", l.name, err)
		}
		return nil
	}
	if err := os.Remove(target); err != nil {
		return fmt.Errorf("%s: %w", l.name, err)
	}
	return nil
}
