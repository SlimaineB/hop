package config

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// UpdateKubeExclude writes kube.exclude_contexts in the config file while
// preserving the rest of the document. An empty list removes the key so the
// default (scan every context) applies again.
func UpdateKubeExclude(configPath string, excluded []string) (string, error) {
	if configPath == "" {
		configPath = DefaultPath()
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
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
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
