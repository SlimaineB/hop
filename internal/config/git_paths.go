package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// AddGitPath appends a repository path to git.repos or a scan root to
// git.roots, preserving the rest of the YAML document.
func AddGitPath(configPath, path string, root bool) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return configPath, errText("path is required")
	}
	path = ExpandPath(path)
	info, err := os.Stat(path)
	if err != nil {
		return configPath, fmt.Errorf("read %s: %w", path, err)
	}
	if !info.IsDir() {
		return configPath, fmt.Errorf("%s is not a directory", path)
	}
	if !root {
		if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
			return configPath, fmt.Errorf("%s is not a Git repository", path)
		}
	}
	return updateGitList(configPath, path, root, true)
}

// RemoveGitPath removes a repository path from git.repos or a scan root from
// git.roots, preserving the rest of the YAML document.
func RemoveGitPath(configPath, path string, root bool) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return configPath, errText("path is required")
	}
	return updateGitList(configPath, ExpandPath(path), root, false)
}

func updateGitList(configPath, path string, root, add bool) (string, error) {
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)
	doc, isNew, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	cfgRoot, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	key := "repos"
	if root {
		key = "roots"
	}
	gitNode := mappingValue(cfgRoot, "git")
	if add {
		if gitNode == nil {
			gitNode = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			cfgRoot.Content = append(cfgRoot.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "git"},
				gitNode,
			)
		}
		if gitNode.Kind != yaml.MappingNode {
			return configPath, errText("config git must be a mapping")
		}
		listNode := mappingValue(gitNode, key)
		if listNode == nil {
			listNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			gitNode.Content = append(gitNode.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
				listNode,
			)
		}
		if listNode.Kind != yaml.SequenceNode {
			return configPath, fmt.Errorf("config git.%s must be a list", key)
		}
		for _, item := range listNode.Content {
			if item.Kind == yaml.ScalarNode && SamePath(item.Value, path) {
				return configPath, nil
			}
		}
		listNode.Content = append(listNode.Content, &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!str",
			Value: path,
		})
	} else {
		if gitNode == nil || gitNode.Kind != yaml.MappingNode {
			return configPath, fmt.Errorf("%s is not configured in git.%s", path, key)
		}
		listNode := mappingValue(gitNode, key)
		if listNode == nil || listNode.Kind != yaml.SequenceNode {
			return configPath, fmt.Errorf("%s is not configured in git.%s", path, key)
		}
		kept := make([]*yaml.Node, 0, len(listNode.Content))
		found := false
		for _, item := range listNode.Content {
			if item.Kind == yaml.ScalarNode && SamePath(item.Value, path) {
				found = true
				continue
			}
			kept = append(kept, item)
		}
		if !found {
			return configPath, fmt.Errorf("%s is not configured in git.%s", path, key)
		}
		listNode.Content = kept
		if len(kept) == 0 {
			removeMappingKey(gitNode, key)
		}
		if len(gitNode.Content) == 0 {
			removeMappingKey(cfgRoot, "git")
		}
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

// SetGitCloneRoot stores git.clone_root, or removes it when path is empty.
func SetGitCloneRoot(configPath, path string) (string, error) {
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)
	doc, isNew, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	cfgRoot, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	value := strings.TrimSpace(path)
	if value != "" {
		value = ExpandPath(value)
	}
	gitNode := mappingValue(cfgRoot, "git")
	if value == "" {
		if gitNode != nil && gitNode.Kind == yaml.MappingNode {
			removeMappingKey(gitNode, "clone_root")
			if len(gitNode.Content) == 0 {
				removeMappingKey(cfgRoot, "git")
			}
		}
	} else {
		if gitNode == nil {
			gitNode = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			cfgRoot.Content = append(cfgRoot.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "git"},
				gitNode,
			)
		}
		if gitNode.Kind != yaml.MappingNode {
			return configPath, errText("config git must be a mapping")
		}
		setMappingScalar(gitNode, "clone_root", value)
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

// SamePath reports whether two paths point at the same location, resolving
// symlinks when possible.
func SamePath(left, right string) bool {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	if left == "" || right == "" {
		return false
	}
	if filepath.Clean(ExpandPath(left)) == filepath.Clean(ExpandPath(right)) {
		return true
	}
	realLeft, errLeft := filepath.EvalSymlinks(ExpandPath(left))
	realRight, errRight := filepath.EvalSymlinks(ExpandPath(right))
	return errLeft == nil && errRight == nil && realLeft == realRight
}

// FindGitRoot returns the configured root that contains path, if any.
func FindGitRoot(roots []string, path string) (string, bool) {
	realPath := resolvePath(path)
	best := ""
	bestReal := ""
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		realRoot := resolvePath(root)
		if realRoot == "" || realRoot == "." {
			continue
		}
		if realPath == realRoot || strings.HasPrefix(realPath, realRoot+string(filepath.Separator)) {
			if len(realRoot) > len(bestReal) {
				best = root
				bestReal = realRoot
			}
		}
	}
	return best, best != ""
}

func resolvePath(path string) string {
	path = ExpandPath(strings.TrimSpace(path))
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(real)
	}
	return filepath.Clean(path)
}
