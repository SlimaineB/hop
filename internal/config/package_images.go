package config

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// AddPackageImage appends an image reference to packages.images.
func AddPackageImage(configPath, image string) (string, error) {
	image = strings.TrimSpace(image)
	if image == "" {
		return configPath, errText("image is required")
	}
	return updatePackageImages(configPath, image, true)
}

// RemovePackageImage removes an image reference from packages.images.
func RemovePackageImage(configPath, image string) (string, error) {
	image = strings.TrimSpace(image)
	if image == "" {
		return configPath, errText("image is required")
	}
	return updatePackageImages(configPath, image, false)
}

func updatePackageImages(configPath, image string, add bool) (string, error) {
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
	packages := mappingValue(root, "packages")
	if add {
		if packages == nil {
			packages = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			root.Content = append(root.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "packages"},
				packages,
			)
		}
		if packages.Kind != yaml.MappingNode {
			return configPath, errText("config packages must be a mapping")
		}
		images := mappingValue(packages, "images")
		if images == nil {
			images = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
			packages.Content = append(packages.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "images"},
				images,
			)
		}
		if images.Kind != yaml.SequenceNode {
			return configPath, errText("config packages.images must be a list")
		}
		for _, item := range images.Content {
			if item.Kind == yaml.ScalarNode && strings.TrimSpace(item.Value) == image {
				return configPath, nil
			}
		}
		images.Content = append(images.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: image})
	} else {
		if packages == nil || packages.Kind != yaml.MappingNode {
			return configPath, fmt.Errorf("%s is not configured in packages.images", image)
		}
		images := mappingValue(packages, "images")
		if images == nil || images.Kind != yaml.SequenceNode {
			return configPath, fmt.Errorf("%s is not configured in packages.images", image)
		}
		kept := make([]*yaml.Node, 0, len(images.Content))
		found := false
		for _, item := range images.Content {
			if item.Kind == yaml.ScalarNode && strings.TrimSpace(item.Value) == image {
				found = true
				continue
			}
			kept = append(kept, item)
		}
		if !found {
			return configPath, fmt.Errorf("%s is not configured in packages.images", image)
		}
		images.Content = kept
		if len(kept) == 0 {
			removeMappingKey(packages, "images")
		}
		if len(packages.Content) == 0 {
			removeMappingKey(root, "packages")
		}
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}
