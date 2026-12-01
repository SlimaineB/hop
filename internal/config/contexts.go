package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// EnvContext selects a hop context without changing the persisted default.
	EnvContext = "HOP_CONTEXT"

	contextDirName   = "contexts"
	contextStateName = "active-context"
	contextYAMLExt   = ".yaml"
	contextYMLExt    = ".yml"
)

// Context is a named hop configuration file. A context can represent an
// environment, a team, a set of applications, or anything else the user needs.
type Context struct {
	Name string
	Path string
}

// ContextSet is the set of hop contexts discovered next to the base config.
type ContextSet struct {
	BasePath    string
	Dir         string
	StatePath   string
	DefaultName string
	Contexts    []Context
}

// LoadContexts discovers contexts from the directory next to configPath.
//
// The base config directory (usually ~/.config/hop) is exposed as the
// "default" context when it exists. Additional contexts live in
// ~/.config/hop/contexts/<name>/ as split YAML files. The last selected context
// is persisted in ~/.config/hop/active-context.
func LoadContexts(configPath string) (*ContextSet, error) {
	configPath = ExpandPath(configPath)
	baseDir := configPath
	if info, err := os.Stat(configPath); err == nil {
		if !info.IsDir() {
			baseDir = filepath.Dir(configPath)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read hop default config %s: %w", configPath, err)
	} else if filepath.Ext(configPath) != "" {
		baseDir = filepath.Dir(configPath)
	}
	set := &ContextSet{
		BasePath:  configPath,
		Dir:       filepath.Join(baseDir, contextDirName),
		StatePath: filepath.Join(baseDir, contextStateName),
	}

	seen := map[string]string{}
	if _, err := os.Stat(configPath); err == nil {
		set.Contexts = append(set.Contexts, Context{Name: "default", Path: configPath})
		seen["default"] = configPath
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read hop default config %s: %w", configPath, err)
	}

	entries, err := os.ReadDir(set.Dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read hop contexts %s: %w", set.Dir, err)
	}
	if err == nil {
		for _, entry := range entries {
			ctx, ok, err := contextFromEntry(entry, set.Dir)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			if previous, exists := seen[ctx.Name]; exists {
				return nil, fmt.Errorf("hop context %q is defined twice: %s and %s", ctx.Name, previous, ctx.Path)
			}
			seen[ctx.Name] = ctx.Path
			set.Contexts = append(set.Contexts, ctx)
		}
	}

	sort.Slice(set.Contexts, func(i, j int) bool { return set.Contexts[i].Name < set.Contexts[j].Name })

	if active := readActiveContext(set.StatePath); active != "" {
		if _, ok := set.Find(active); ok {
			set.DefaultName = active
		}
	}
	if set.DefaultName == "" {
		if _, ok := set.Find("default"); ok {
			set.DefaultName = "default"
		} else if len(set.Contexts) > 0 {
			set.DefaultName = set.Contexts[0].Name
		}
	}
	return set, nil
}

func contextFromEntry(entry os.DirEntry, dir string) (Context, bool, error) {
	name := entry.Name()
	path := filepath.Join(dir, name)
	if entry.IsDir() {
		if !ValidContextName(name) {
			return Context{}, false, fmt.Errorf("invalid hop context name %q: use letters, digits, dot, dash or underscore", name)
		}
		return Context{Name: name, Path: path}, true, nil
	}
	ext := filepath.Ext(name)
	if !strings.EqualFold(ext, contextYAMLExt) && !strings.EqualFold(ext, contextYMLExt) {
		return Context{}, false, nil
	}
	stem := strings.TrimSuffix(name, ext)
	if !ValidContextName(stem) {
		return Context{}, false, fmt.Errorf("invalid hop context name %q: use letters, digits, dot, dash or underscore", stem)
	}
	return Context{Name: stem, Path: path}, true, nil
}

// ValidContextName reports whether name can safely be used as a context name,
// CLI value, cookie value and file name.
func ValidContextName(name string) bool {
	if name == "" || name == "." || name == ".." || name[0] == '.' {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '.', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// Find returns a context by name.
func (s *ContextSet) Find(name string) (Context, bool) {
	if s == nil {
		return Context{}, false
	}
	for _, ctx := range s.Contexts {
		if ctx.Name == name {
			return ctx, true
		}
	}
	return Context{}, false
}

// Default returns the persisted/default context, falling back to the first one.
func (s *ContextSet) Default() (Context, bool) {
	if s == nil {
		return Context{}, false
	}
	if ctx, ok := s.Find(s.DefaultName); ok {
		return ctx, true
	}
	if len(s.Contexts) == 0 {
		return Context{}, false
	}
	return s.Contexts[0], true
}

// Names returns the discovered context names.
func (s *ContextSet) Names() []string {
	if s == nil {
		return nil
	}
	names := make([]string, 0, len(s.Contexts))
	for _, ctx := range s.Contexts {
		names = append(names, ctx.Name)
	}
	return names
}

// SetDefault persists name as the default context for future launches.
func (s *ContextSet) SetDefault(name string) error {
	if _, ok := s.Find(name); !ok {
		return fmt.Errorf("unknown hop context %q", name)
	}
	if err := os.MkdirAll(filepath.Dir(s.StatePath), 0o755); err != nil {
		return fmt.Errorf("create hop context state directory: %w", err)
	}
	if err := os.WriteFile(s.StatePath, []byte(name+"\n"), 0o600); err != nil {
		return fmt.Errorf("write hop context state %s: %w", s.StatePath, err)
	}
	s.DefaultName = name
	return nil
}

// ContextPath returns the file path for a named context, even if it does not
// exist yet. It is used by commands that create a new context.
func (s *ContextSet) ContextPath(name string) (string, error) {
	if !ValidContextName(name) {
		return "", fmt.Errorf("invalid hop context name %q: use letters, digits, dot, dash or underscore", name)
	}
	if s == nil {
		return "", fmt.Errorf("hop contexts are not configured")
	}
	if ctx, ok := s.Find(name); ok {
		return ctx.Path, nil
	}
	return filepath.Join(s.Dir, name), nil
}

// Create writes a new hop context config and adds it to the set.
func (s *ContextSet) Create(name string) (Context, error) {
	name = strings.TrimSpace(name)
	if s == nil {
		return Context{}, fmt.Errorf("hop contexts are not configured")
	}
	if _, ok := s.Find(name); ok {
		return Context{}, fmt.Errorf("hop context %q already exists", name)
	}
	path, err := s.ContextPath(name)
	if err != nil {
		return Context{}, err
	}
	if _, err := os.Stat(path); err == nil {
		return Context{}, fmt.Errorf("hop context already exists: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Context{}, fmt.Errorf("check hop context %s: %w", path, err)
	}
	created, err := InitDir(path)
	if err != nil {
		return Context{}, err
	}
	ctx := Context{Name: name, Path: created}
	s.Contexts = append(s.Contexts, ctx)
	sort.Slice(s.Contexts, func(i, j int) bool { return s.Contexts[i].Name < s.Contexts[j].Name })
	if s.DefaultName == "" {
		if err := s.SetDefault(name); err != nil {
			return ctx, err
		}
	}
	return ctx, nil
}

// Rename renames a hop context config. The base "default" context cannot
// be renamed because it is the base config itself.
func (s *ContextSet) Rename(oldName, newName string) (Context, error) {
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	if s == nil {
		return Context{}, fmt.Errorf("hop contexts are not configured")
	}
	if oldName == "default" {
		return Context{}, fmt.Errorf("the default context is the base config and cannot be renamed")
	}
	ctx, ok := s.Find(oldName)
	if !ok {
		return Context{}, fmt.Errorf("unknown hop context %q", oldName)
	}
	if oldName == newName {
		return ctx, nil
	}
	if !ValidContextName(newName) {
		return Context{}, fmt.Errorf("invalid hop context name %q: use letters, digits, dot, dash or underscore", newName)
	}
	if _, ok := s.Find(newName); ok {
		return Context{}, fmt.Errorf("hop context %q already exists", newName)
	}
	newPath, err := s.ContextPath(newName)
	if err != nil {
		return Context{}, err
	}
	if _, err := os.Stat(newPath); err == nil {
		return Context{}, fmt.Errorf("hop context already exists: %s", newPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Context{}, fmt.Errorf("check hop context %s: %w", newPath, err)
	}
	if err := os.Rename(ctx.Path, newPath); err != nil {
		return Context{}, fmt.Errorf("rename hop context %s: %w", ctx.Path, err)
	}
	renamed := Context{Name: newName, Path: newPath}
	for i := range s.Contexts {
		if s.Contexts[i].Name == oldName {
			s.Contexts[i] = renamed
			break
		}
	}
	sort.Slice(s.Contexts, func(i, j int) bool { return s.Contexts[i].Name < s.Contexts[j].Name })
	if s.DefaultName == oldName {
		if err := s.SetDefault(newName); err != nil {
			return renamed, err
		}
	}
	return renamed, nil
}

// Delete removes a hop context config. The base "default" context cannot
// be deleted because it is the base config itself.
func (s *ContextSet) Delete(name string) error {
	name = strings.TrimSpace(name)
	if s == nil {
		return fmt.Errorf("hop contexts are not configured")
	}
	if name == "default" {
		return fmt.Errorf("the default context is the base config; remove %s manually", s.BasePath)
	}
	ctx, ok := s.Find(name)
	if !ok {
		return fmt.Errorf("unknown hop context %q", name)
	}
	if info, err := os.Stat(ctx.Path); err == nil && info.IsDir() {
		if err := os.RemoveAll(ctx.Path); err != nil {
			return fmt.Errorf("delete hop context %s: %w", ctx.Path, err)
		}
	} else if err := os.Remove(ctx.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete hop context %s: %w", ctx.Path, err)
	}
	kept := s.Contexts[:0]
	for _, item := range s.Contexts {
		if item.Name != name {
			kept = append(kept, item)
		}
	}
	s.Contexts = kept
	if s.DefaultName != name {
		return nil
	}
	if len(s.Contexts) == 0 {
		s.DefaultName = ""
		if err := os.Remove(s.StatePath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("clear hop context state %s: %w", s.StatePath, err)
		}
		return nil
	}
	fallback := s.Contexts[0].Name
	if _, ok := s.Find("default"); ok {
		fallback = "default"
	}
	return s.SetDefault(fallback)
}

func readActiveContext(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	name := strings.TrimSpace(string(data))
	if !ValidContextName(name) {
		return ""
	}
	return name
}
