package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

func isConfigDirPath(path string) bool {
	info, err := os.Stat(path)
	if err == nil {
		return info.IsDir()
	}
	if errors.Is(err, os.ErrNotExist) {
		return filepath.Ext(path) == ""
	}
	return false
}

func isYAMLFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".yaml", ".yml":
		return true
	default:
		return false
	}
}

func newConfigDocument() *yaml.Node {
	return &yaml.Node{
		Kind:    yaml.DocumentNode,
		Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}},
	}
}

func loadConfigDocument(path string) (*yaml.Node, bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return newConfigDocument(), false, nil
		}
		return nil, false, fmt.Errorf("read config %s: %w", path, err)
	}
	if info.IsDir() {
		doc, err := loadConfigDir(path)
		if err != nil {
			return nil, false, err
		}
		return doc, true, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("read config %s: %w", path, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return newConfigDocument(), true, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, false, fmt.Errorf("parse config %s: %w", path, err)
	}
	if _, err := configMapping(&doc); err != nil {
		return nil, false, fmt.Errorf("parse config %s: %w", path, err)
	}
	return &doc, true, nil
}

func loadConfigDir(dir string) (*yaml.Node, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return newConfigDocument(), nil
		}
		return nil, fmt.Errorf("read config directory %s: %w", dir, err)
	}
	merged := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	origin := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() || !isYAMLFile(entry.Name()) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
		if len(bytes.TrimSpace(data)) == 0 {
			continue
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
		root, err := configMapping(&doc)
		if err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
		for i := 0; i+1 < len(root.Content); i += 2 {
			key := root.Content[i]
			if previous, ok := origin[key.Value]; ok {
				return nil, fmt.Errorf("config %s: key %q is defined in both %s and %s", dir, key.Value, previous, entry.Name())
			}
			origin[key.Value] = entry.Name()
			merged.Content = append(merged.Content, key, root.Content[i+1])
		}
	}
	return &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{merged}}, nil
}

func isConfigFragmentFile(name string) bool {
	switch strings.ToLower(name) {
	case "config.yaml", "kubernetes.yaml", "workspaces.yaml", "vm.yaml",
		"apps.yaml", "shortcuts.yaml", "aliases.yaml", "providers.yaml", "containers.yaml",
		"files.yaml", "s3.yaml", "cloud.yaml", "login.yaml", "git.yaml",
		"packages.yaml", "container_registries.yaml", "plugins.yaml", "links.yaml", "sources.yaml",
		"diagnostics.yaml", "imports.yaml":
		return true
	default:
		return false
	}
}

func configFragmentName(key string) string {
	switch key {
	case "kube":
		return "kubernetes.yaml"
	case "workspaces":
		return "workspaces.yaml"
	case "imports":
		return "imports.yaml"
	case "servers", "ssh_config", "identity_file":
		return "vm.yaml"
	case "apps":
		return "apps.yaml"
	case "shortcuts":
		return "shortcuts.yaml"
	case "aliases":
		return "aliases.yaml"
	case "issues", "providers":
		return "providers.yaml"
	case "containers":
		return "containers.yaml"
	case "files":
		return "files.yaml"
	case "s3":
		return "s3.yaml"
	case "cloud":
		return "cloud.yaml"
	case "login":
		return "login.yaml"
	case "git":
		return "git.yaml"
	case "packages":
		return "packages.yaml"
	case "container_registries":
		return "container_registries.yaml"
	case "plugins":
		return "plugins.yaml"
	case "links":
		return "links.yaml"
	case "sources":
		return "sources.yaml"
	case "diagnostics":
		return "diagnostics.yaml"
	default:
		return "config.yaml"
	}
}

func writeConfigDir(dir string, doc *yaml.Node, includeHeader bool) error {
	root, err := configMapping(doc)
	if err != nil {
		return err
	}
	groups := map[string][]*yaml.Node{}
	seen := map[string]bool{}
	for i := 0; i+1 < len(root.Content); i += 2 {
		key := root.Content[i]
		if seen[key.Value] {
			return fmt.Errorf("config %s: duplicate key %q", dir, key.Value)
		}
		seen[key.Value] = true
		name := configFragmentName(key.Value)
		groups[name] = append(groups[name], key, root.Content[i+1])
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config directory %s: %w", dir, err)
	}
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	written := map[string]bool{}
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := writeConfigFragment(path, groups[name], includeHeader && name == "config.yaml"); err != nil {
			return err
		}
		written[name] = true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read config directory %s: %w", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || written[entry.Name()] || !isConfigFragmentFile(entry.Name()) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove stale config %s: %w", filepath.Join(dir, entry.Name()), err)
		}
	}
	return nil
}

func writeConfigFragment(path string, content []*yaml.Node, includeHeader bool) error {
	var buf bytes.Buffer
	if includeHeader {
		buf.WriteString("# hop configuration\n")
		buf.WriteString("# Every YAML file in this directory is part of the same context.\n\n")
	}
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)
	doc := &yaml.Node{
		Kind:    yaml.DocumentNode,
		Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map", Content: content}},
	}
	if err := encoder.Encode(doc); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return err
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("write config %s: %w", path, err)
	}
	return nil
}

// ReadConfigData returns the YAML for a config file or the merged YAML of a
// config directory.
func ReadConfigData(path string) ([]byte, bool, error) {
	if isConfigDirPath(path) {
		doc, exists, err := loadConfigDocument(path)
		if err != nil || !exists {
			return nil, exists, err
		}
		root, err := configMapping(doc)
		if err != nil {
			return nil, true, err
		}
		if len(root.Content) == 0 {
			return nil, true, nil
		}
		data, err := yaml.Marshal(doc)
		if err != nil {
			return nil, true, fmt.Errorf("encode config %s: %w", path, err)
		}
		return data, true, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read config %s: %w", path, err)
	}
	return data, true, nil
}

// WriteConfigData writes a single YAML file or distributes a merged YAML
// document into the per-type files of a config directory.
func WriteConfigData(path string, data []byte) error {
	if isConfigDirPath(path) {
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("parse config: %w", err)
		}
		if _, err := configMapping(&doc); err != nil {
			return err
		}
		return writeConfigDir(path, &doc, false)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write config %s: %w", path, err)
	}
	return nil
}

// ConfigModTime returns the latest modification time of a config file or of
// the YAML files in a config directory.
func ConfigModTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	if !info.IsDir() {
		return info.ModTime()
	}
	latest := info.ModTime()
	entries, err := os.ReadDir(path)
	if err != nil {
		return latest
	}
	for _, entry := range entries {
		if entry.IsDir() || !isYAMLFile(entry.Name()) {
			continue
		}
		file, err := entry.Info()
		if err == nil && file.ModTime().After(latest) {
			latest = file.ModTime()
		}
	}
	return latest
}
