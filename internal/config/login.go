package config

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Login configures the services shown by 'hop login'. Each entry maps a short
// name (aws, gh, gcloud, ...) to a shell command that performs the login.
type Login struct {
	Services []LoginConfig `yaml:"services,omitempty"`
}

type LoginConfig struct {
	Name        string   `yaml:"name"`
	Title       string   `yaml:"title,omitempty"`
	Command     string   `yaml:"command"`
	Description string   `yaml:"description,omitempty"`
	Tags        []string `yaml:"tags,omitempty"`
}

// BuiltinLogins are ready-to-use providers available without configuration.
// They can be overridden by a login service with the same name.
func BuiltinLogins() []LoginConfig {
	return []LoginConfig{
		{Name: "aws", Title: "AWS", Command: "aws sso login", Description: "AWS SSO / Identity Center login"},
		{Name: "az", Title: "Azure", Command: "az login", Description: "Azure CLI login"},
		{Name: "docker", Title: "Docker", Command: "docker login", Description: "Docker registry login"},
		{Name: "gcloud", Title: "Google Cloud", Command: "gcloud auth login", Description: "Google Cloud SDK login"},
		{Name: "gh", Title: "GitHub", Command: "gh auth login", Description: "GitHub CLI login"},
		{Name: "vault", Title: "Vault", Command: "vault login", Description: "HashiCorp Vault login"},
	}
}

// MergeLogins returns the builtin providers overridden by configured ones,
// sorted by name.
func MergeLogins(configured []LoginConfig) []LoginConfig {
	byName := map[string]LoginConfig{}
	for _, service := range BuiltinLogins() {
		byName[strings.ToLower(service.Name)] = service
	}
	for _, service := range configured {
		name := strings.ToLower(strings.TrimSpace(service.Name))
		if name == "" {
			continue
		}
		byName[name] = service
	}
	out := make([]LoginConfig, 0, len(byName))
	for _, service := range byName {
		out = append(out, service)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func normalizeLogin(login *Login) {
	out := make([]LoginConfig, 0, len(login.Services))
	seen := map[string]bool{}
	for _, service := range login.Services {
		service.Name = strings.TrimSpace(service.Name)
		service.Title = strings.TrimSpace(service.Title)
		service.Command = strings.TrimSpace(service.Command)
		service.Description = strings.TrimSpace(service.Description)
		service.Tags = cleanList(service.Tags)
		if service.Name == "" || service.Command == "" {
			continue
		}
		key := strings.ToLower(service.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		if service.Title == "" {
			service.Title = service.Name
		}
		out = append(out, service)
	}
	login.Services = out
}

func UpsertLogin(configPath string, service LoginConfig) (string, error) {
	service.Name = strings.TrimSpace(service.Name)
	service.Command = strings.TrimSpace(service.Command)
	if service.Name == "" {
		return "", fmt.Errorf("login name is required")
	}
	if service.Command == "" {
		return "", fmt.Errorf("login command is required")
	}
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
	loginNode := mappingValue(root, "login")
	if loginNode == nil {
		loginNode = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		root.Content = append(root.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "login"},
			loginNode,
		)
	}
	if loginNode.Kind != yaml.MappingNode {
		return configPath, fmt.Errorf("config login must be a mapping")
	}
	servicesNode := mappingValue(loginNode, "services")
	if servicesNode == nil {
		servicesNode = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		loginNode.Content = append(loginNode.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "services"},
			servicesNode,
		)
	}
	if servicesNode.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("config login.services must be a list")
	}

	var entry yaml.Node
	if err := entry.Encode(service); err != nil {
		return configPath, fmt.Errorf("encode login: %w", err)
	}
	replaced := false
	for i, item := range servicesNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if name := mappingValue(item, "name"); name != nil && strings.EqualFold(name.Value, service.Name) {
			servicesNode.Content[i] = &entry
			replaced = true
			break
		}
	}
	if !replaced {
		servicesNode.Content = append(servicesNode.Content, &entry)
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

func RemoveLogin(configPath, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("login name is required")
	}
	if configPath == "" {
		configPath = DefaultPath()
	}
	configPath = ExpandPath(configPath)
	doc, _, err := loadConfigNode(configPath)
	if err != nil {
		return configPath, err
	}
	root, err := configMapping(doc)
	if err != nil {
		return configPath, err
	}
	loginNode := mappingValue(root, "login")
	if loginNode == nil || loginNode.Kind != yaml.MappingNode {
		return configPath, fmt.Errorf("login not found: %s", name)
	}
	servicesNode := mappingValue(loginNode, "services")
	if servicesNode == nil || servicesNode.Kind != yaml.SequenceNode {
		return configPath, fmt.Errorf("login not found: %s", name)
	}
	for i, item := range servicesNode.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if value := mappingValue(item, "name"); value != nil && strings.EqualFold(value.Value, name) {
			servicesNode.Content = append(servicesNode.Content[:i], servicesNode.Content[i+1:]...)
			if err := writeConfigNode(configPath, doc, false); err != nil {
				return configPath, err
			}
			return configPath, nil
		}
	}
	return configPath, fmt.Errorf("login not found: %s", name)
}
