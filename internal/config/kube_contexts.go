package config

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// UpdateKubeContexts writes kube.exclude_contexts and kube.context_env in the
// config file while preserving the rest of the document. Empty values remove
// their keys so the default (scan every context, infer the environment)
// applies again.
func UpdateKubeContexts(configPath string, excluded []string, env map[string]string) (string, error) {
	if configPath == "" {
		configPath = DefaultDir()
	}
	configPath = ExpandPath(configPath)
	doc, isNew, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	root, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	kube := mappingValue(root, "kube")
	if kube == nil {
		kube = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		root.Content = append(root.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "kube"},
			kube,
		)
	}
	if kube.Kind != yaml.MappingNode {
		return configPath, fmt.Errorf("config kube must be a mapping")
	}

	excluded = cleanList(excluded)
	if len(excluded) == 0 {
		removeMappingKey(kube, "exclude_contexts")
	} else {
		sequence := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, name := range excluded {
			sequence.Content = append(sequence.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name})
		}
		setMappingKey(kube, "exclude_contexts", sequence)
	}

	cleanedEnv := make(map[string]string, len(env))
	for name, value := range env {
		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		if name != "" && value != "" {
			cleanedEnv[name] = value
		}
	}
	if len(cleanedEnv) == 0 {
		removeMappingKey(kube, "context_env")
	} else {
		names := make([]string, 0, len(cleanedEnv))
		for name := range cleanedEnv {
			names = append(names, name)
		}
		sort.Strings(names)
		mapping := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, name := range names {
			mapping.Content = append(mapping.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name},
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: cleanedEnv[name]})
		}
		setMappingKey(kube, "context_env", mapping)
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

// UpdateKubeExclude is kept for callers that only edit the exclusion list.
// Existing per-context environment overrides are preserved.
func UpdateKubeExclude(configPath string, excluded []string) (string, error) {
	env := map[string]string(nil)
	if cfg, _, err := Load(configPath); err == nil && cfg != nil {
		env = cfg.Kube.ContextEnv
	}
	return UpdateKubeContexts(configPath, excluded, env)
}

func setMappingKey(node *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			node.Content[i+1] = value
			return
		}
	}
	node.Content = append(node.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		value,
	)
}
