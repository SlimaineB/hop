package config

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// UpsertProvider adds or replaces a named issue provider.
func UpsertProvider(configPath, name string, provider ProviderConfig) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return configPath, fmt.Errorf("provider name is required")
	}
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
	providers := mappingValue(root, "providers")
	if providers == nil {
		providers = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		root.Content = append(root.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "providers"},
			providers,
		)
	}
	if providers.Kind != yaml.MappingNode {
		return configPath, fmt.Errorf("config providers must be a mapping")
	}
	var entry yaml.Node
	if err := entry.Encode(provider); err != nil {
		return configPath, fmt.Errorf("encode provider: %w", err)
	}
	replaced := false
	for i := 0; i+1 < len(providers.Content); i += 2 {
		if strings.EqualFold(providers.Content[i].Value, name) {
			providers.Content[i+1] = &entry
			replaced = true
			break
		}
	}
	if !replaced {
		providers.Content = append(providers.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name},
			&entry,
		)
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

// RemoveProvider deletes a named issue provider.
func RemoveProvider(configPath, name string) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return configPath, fmt.Errorf("provider name is required")
	}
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
	providers := mappingValue(root, "providers")
	if providers == nil || providers.Kind != yaml.MappingNode {
		return configPath, fmt.Errorf("provider not found: %s", name)
	}
	found := false
	for i := 0; i+1 < len(providers.Content); i += 2 {
		if strings.EqualFold(providers.Content[i].Value, name) {
			providers.Content = append(providers.Content[:i], providers.Content[i+2:]...)
			found = true
			break
		}
	}
	if !found {
		return configPath, fmt.Errorf("provider not found: %s", name)
	}
	if len(providers.Content) == 0 {
		removeMappingKey(root, "providers")
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

// UpsertRegistry adds or replaces a container registry.
func UpsertRegistry(configPath string, registry RegistryConfig) (string, error) {
	return upsertNamedList(configPath, []string{"packages", "registries"}, "name", registry.Name, registry)
}

// RemoveRegistry deletes a container registry.
func RemoveRegistry(configPath, name string) (string, error) {
	return removeNamedList(configPath, []string{"packages", "registries"}, "name", name)
}

// UpsertS3Source adds or replaces an S3 source.
func UpsertS3Source(configPath string, source S3SourceConfig) (string, error) {
	return upsertNamedList(configPath, []string{"s3", "sources"}, "name", source.Name, source)
}

// RemoveS3Source deletes an S3 source.
func RemoveS3Source(configPath, name string) (string, error) {
	return removeNamedList(configPath, []string{"s3", "sources"}, "name", name)
}

// UpsertCloudProvider adds or replaces a live cloud VM provider.
func UpsertCloudProvider(configPath string, provider CloudProviderConfig) (string, error) {
	return upsertNamedList(configPath, []string{"cloud", "providers"}, "name", provider.Name, provider)
}

// RemoveCloudProvider deletes a live cloud VM provider.
func RemoveCloudProvider(configPath, name string) (string, error) {
	return removeNamedList(configPath, []string{"cloud", "providers"}, "name", name)
}

// UpsertFileSource adds or replaces a file source.
func UpsertFileSource(configPath string, source FileSourceConfig) (string, error) {
	source.Type = strings.ToLower(strings.TrimSpace(source.Type))
	if source.Type == "" {
		return configPath, fmt.Errorf("file source type is required")
	}
	return upsertNamedList(configPath, []string{"files", "sources"}, "name", source.Name, source)
}

// RemoveFileSource deletes a file source.
func RemoveFileSource(configPath, name string) (string, error) {
	return removeNamedList(configPath, []string{"files", "sources"}, "name", name)
}

// UpsertWorkspace adds or replaces a workspace.
func UpsertWorkspace(configPath string, workspace Workspace) (string, error) {
	return upsertNamedList(configPath, []string{"workspaces"}, "name", workspace.Name, workspace)
}

// RemoveWorkspace deletes a workspace.
func RemoveWorkspace(configPath, name string) (string, error) {
	return removeNamedList(configPath, []string{"workspaces"}, "name", name)
}

// UpsertPlugin adds or replaces an external command plugin.
func UpsertPlugin(configPath string, plugin PluginConfig) (string, error) {
	return upsertNamedList(configPath, []string{"plugins"}, "id", plugin.ID, plugin)
}

// RemovePlugin deletes an external command plugin.
func RemovePlugin(configPath, name string) (string, error) {
	return removeNamedList(configPath, []string{"plugins"}, "id", name)
}

// AddKubeconfig appends an extra kubeconfig file.
func AddKubeconfig(configPath, kubeconfig string) (string, error) {
	kubeconfig = ExpandPath(strings.TrimSpace(kubeconfig))
	if kubeconfig == "" {
		return configPath, fmt.Errorf("kubeconfig path is required")
	}
	return addStringList(configPath, []string{"kube", "kubeconfigs"}, kubeconfig)
}

// RemoveKubeconfig deletes an extra kubeconfig file.
func RemoveKubeconfig(configPath, kubeconfig string) (string, error) {
	kubeconfig = ExpandPath(strings.TrimSpace(kubeconfig))
	if kubeconfig == "" {
		return configPath, fmt.Errorf("kubeconfig path is required")
	}
	return removeStringList(configPath, []string{"kube", "kubeconfigs"}, kubeconfig)
}

func addStringList(configPath string, path []string, value string) (string, error) {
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
	parent, err := ensureMappingPath(root, path[:len(path)-1])
	if err != nil {
		return configPath, err
	}
	listKey := path[len(path)-1]
	list := mappingValue(parent, listKey)
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		parent.Content = append(parent.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: listKey},
			list,
		)
	}
	if list.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("config %s must be a list", strings.Join(path, "."))
	}
	for _, item := range list.Content {
		if item.Value == value {
			return configPath, nil
		}
	}
	list.Content = append(list.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

func removeStringList(configPath string, path []string, value string) (string, error) {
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
	parent := lookupMappingPath(root, path[:len(path)-1])
	if parent == nil {
		return configPath, fmt.Errorf("%s not found: %s", strings.Join(path, "."), value)
	}
	listKey := path[len(path)-1]
	list := mappingValue(parent, listKey)
	if list == nil || list.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("%s not found: %s", strings.Join(path, "."), value)
	}
	kept := make([]*yaml.Node, 0, len(list.Content))
	found := false
	for _, item := range list.Content {
		if item.Value == value {
			found = true
			continue
		}
		kept = append(kept, item)
	}
	if !found {
		return configPath, fmt.Errorf("%s not found: %s", strings.Join(path, "."), value)
	}
	list.Content = kept
	if len(kept) == 0 {
		removeMappingKey(parent, listKey)
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

func upsertNamedList(configPath string, path []string, nameKey, name string, value any) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return configPath, fmt.Errorf("%s name is required", strings.Join(path, "."))
	}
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
	parent, err := ensureMappingPath(root, path[:len(path)-1])
	if err != nil {
		return configPath, err
	}
	listKey := path[len(path)-1]
	list := mappingValue(parent, listKey)
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		parent.Content = append(parent.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: listKey},
			list,
		)
	}
	if list.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("config %s must be a list", strings.Join(path, "."))
	}
	var entry yaml.Node
	if err := entry.Encode(value); err != nil {
		return configPath, fmt.Errorf("encode %s: %w", strings.Join(path, "."), err)
	}
	replaced := false
	for i, item := range list.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if key := mappingValue(item, nameKey); key != nil && key.Value == name {
			list.Content[i] = &entry
			replaced = true
			break
		}
	}
	if !replaced {
		list.Content = append(list.Content, &entry)
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

func removeNamedList(configPath string, path []string, nameKey, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return configPath, fmt.Errorf("%s name is required", strings.Join(path, "."))
	}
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
	parent := lookupMappingPath(root, path[:len(path)-1])
	if parent == nil {
		return configPath, fmt.Errorf("%s not found: %s", strings.Join(path, "."), name)
	}
	listKey := path[len(path)-1]
	list := mappingValue(parent, listKey)
	if list == nil || list.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("%s not found: %s", strings.Join(path, "."), name)
	}
	kept := make([]*yaml.Node, 0, len(list.Content))
	found := false
	for _, item := range list.Content {
		if item.Kind == yaml.MappingNode {
			if key := mappingValue(item, nameKey); key != nil && key.Value == name {
				found = true
				continue
			}
		}
		kept = append(kept, item)
	}
	if !found {
		return configPath, fmt.Errorf("%s not found: %s", strings.Join(path, "."), name)
	}
	list.Content = kept
	if len(kept) == 0 {
		removeMappingKey(parent, listKey)
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

func ensureMappingPath(root *yaml.Node, path []string) (*yaml.Node, error) {
	node := root
	for _, key := range path {
		if node.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("config %s must be a mapping", key)
		}
		child := mappingValue(node, key)
		if child == nil {
			child = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			node.Content = append(node.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
				child,
			)
		}
		if child.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("config %s must be a mapping", key)
		}
		node = child
	}
	return node, nil
}

func lookupMappingPath(root *yaml.Node, path []string) *yaml.Node {
	node := root
	for _, key := range path {
		node = mappingValue(node, key)
		if node == nil {
			return nil
		}
	}
	return node
}
