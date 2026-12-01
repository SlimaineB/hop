package config

import (
	"strings"

	"github.com/SlimaineB/hop/internal/glob"
	"gopkg.in/yaml.v3"
)

// Imports controls which discovered local configuration is exposed to a hop
// context. Empty include lists mean every discovered entry is imported.
type Imports struct {
	SSH SSHImport `yaml:"ssh,omitempty"`
	AWS AWSImport `yaml:"aws,omitempty"`
}

type SSHImport struct {
	Enabled *bool    `yaml:"enabled,omitempty"`
	Config  string   `yaml:"config,omitempty"`
	Include []string `yaml:"include,omitempty"`
	Exclude []string `yaml:"exclude,omitempty"`
}

type AWSImport struct {
	Enabled         *bool    `yaml:"enabled,omitempty"`
	IncludeProfiles []string `yaml:"include_profiles,omitempty"`
	ExcludeProfiles []string `yaml:"exclude_profiles,omitempty"`
}

func (i SSHImport) Allows(name string) bool {
	if i.Enabled != nil && !*i.Enabled {
		return false
	}
	return importMatches(i.Include, i.Exclude, name)
}

func (i AWSImport) AllowsProfile(name string) bool {
	if i.Enabled != nil && !*i.Enabled {
		return false
	}
	return importMatches(i.IncludeProfiles, i.ExcludeProfiles, name)
}

func importMatches(include, exclude []string, value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(include) > 0 && !matchImportPatterns(include, value) {
		return false
	}
	return !matchImportPatterns(exclude, value)
}

func matchImportPatterns(patterns []string, value string) bool {
	for _, pattern := range patterns {
		pattern = strings.ToLower(strings.TrimSpace(pattern))
		if pattern != "" && glob.Match(pattern, value) {
			return true
		}
	}
	return false
}

func normalizeImports(imports *Imports) {
	imports.SSH.Config = strings.TrimSpace(imports.SSH.Config)
	if imports.SSH.Config != "" {
		imports.SSH.Config = ExpandPath(imports.SSH.Config)
	}
	imports.SSH.Include = cleanList(imports.SSH.Include)
	imports.SSH.Exclude = cleanList(imports.SSH.Exclude)
	imports.AWS.IncludeProfiles = cleanList(imports.AWS.IncludeProfiles)
	imports.AWS.ExcludeProfiles = cleanList(imports.AWS.ExcludeProfiles)
}

// SaveImportSelection stores the checked SSH aliases and AWS profiles for a
// context. An empty selection disables that importer so it does not silently
// fall back to importing everything on the next load.
func SaveImportSelection(configPath string, sshNames, awsProfiles []string) (string, error) {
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
	imports, err := ensureMappingPath(root, []string{"imports"})
	if err != nil {
		return configPath, err
	}
	sshNames = cleanList(sshNames)
	awsProfiles = cleanList(awsProfiles)
	ssh, err := ensureMappingPath(imports, []string{"ssh"})
	if err != nil {
		return configPath, err
	}
	setImportEnabled(ssh, len(sshNames) > 0)
	if len(sshNames) > 0 {
		setMappingKey(ssh, "include", stringSequence(sshNames))
	} else {
		removeMappingKey(ssh, "include")
	}
	aws, err := ensureMappingPath(imports, []string{"aws"})
	if err != nil {
		return configPath, err
	}
	setImportEnabled(aws, len(awsProfiles) > 0)
	if len(awsProfiles) > 0 {
		setMappingKey(aws, "include_profiles", stringSequence(awsProfiles))
	} else {
		removeMappingKey(aws, "include_profiles")
	}
	if len(ssh.Content) == 0 && len(aws.Content) == 0 {
		removeMappingKey(imports, "ssh")
		removeMappingKey(imports, "aws")
	}
	if len(imports.Content) == 0 {
		removeMappingKey(root, "imports")
	}
	if err := writeConfigNode(configPath, doc, isNew); err != nil {
		return configPath, err
	}
	return configPath, nil
}

func setImportEnabled(mapping *yaml.Node, enabled bool) {
	setMappingKey(mapping, "enabled", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: boolString(enabled)})
}

func stringSequence(values []string) *yaml.Node {
	sequence := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, value := range values {
		sequence.Content = append(sequence.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
	}
	return sequence
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
