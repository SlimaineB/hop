package config

import (
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/glob"
)

// Cloud configures live VM inventories from cloud providers.
type Cloud struct {
	Providers []CloudProviderConfig `yaml:"providers,omitempty"`
	Timeout   Duration              `yaml:"timeout,omitempty"`
}

type CloudProviderConfig struct {
	Name         string   `yaml:"name,omitempty"`
	Type         string   `yaml:"type,omitempty"`
	Profile      string   `yaml:"profile,omitempty"`
	Region       string   `yaml:"region,omitempty"`
	Endpoint     string   `yaml:"endpoint,omitempty"`
	User         string   `yaml:"user,omitempty"`
	Port         int      `yaml:"port,omitempty"`
	Address      string   `yaml:"address,omitempty"`
	Env          string   `yaml:"env,omitempty"`
	Tags         []string `yaml:"tags,omitempty"`
	IncludeTags  []string `yaml:"include_tags,omitempty"`
	ExcludeTags  []string `yaml:"exclude_tags,omitempty"`
	IncludeNames []string `yaml:"include_names,omitempty"`
	ExcludeNames []string `yaml:"exclude_names,omitempty"`
	States       []string `yaml:"states,omitempty"`
}

func normalizeCloud(cloud *Cloud) {
	if len(cloud.Providers) == 0 {
		cloud.Timeout = 0
		return
	}
	if cloud.Timeout.Get() <= 0 {
		cloud.Timeout = Duration(15 * time.Second)
	}
	if cloud.Timeout.Get() > 2*time.Minute {
		cloud.Timeout = Duration(2 * time.Minute)
	}
	out := make([]CloudProviderConfig, 0, len(cloud.Providers))
	seen := map[string]bool{}
	for _, provider := range cloud.Providers {
		provider.Name = strings.TrimSpace(provider.Name)
		provider.Type = strings.ToLower(strings.TrimSpace(provider.Type))
		if provider.Type == "" {
			provider.Type = "ec2"
		}
		provider.Profile = strings.TrimSpace(provider.Profile)
		provider.Region = strings.TrimSpace(provider.Region)
		provider.Endpoint = strings.TrimRight(strings.TrimSpace(provider.Endpoint), "/")
		provider.User = strings.TrimSpace(provider.User)
		provider.Address = strings.ToLower(strings.TrimSpace(provider.Address))
		if provider.Address == "" {
			provider.Address = "private_ip"
		}
		provider.Env = strings.ToLower(strings.TrimSpace(provider.Env))
		provider.Tags = cleanList(provider.Tags)
		provider.IncludeTags = cleanList(provider.IncludeTags)
		provider.ExcludeTags = cleanList(provider.ExcludeTags)
		provider.IncludeNames = cleanList(provider.IncludeNames)
		provider.ExcludeNames = cleanList(provider.ExcludeNames)
		provider.States = cleanList(provider.States)
		if len(provider.States) == 0 {
			provider.States = []string{"running"}
		}
		for i := range provider.States {
			provider.States[i] = strings.ToLower(provider.States[i])
		}
		if provider.Name == "" {
			provider.Name = provider.Profile
		}
		if provider.Name == "" {
			provider.Name = "ec2"
		}
		provider.Name = uniqueSourceName(seen, provider.Name)
		if provider.Port < 1 || provider.Port > 65535 {
			provider.Port = 0
		}
		out = append(out, provider)
	}
	cloud.Providers = out
}

func (p CloudProviderConfig) AllowsName(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	if len(p.IncludeNames) > 0 && !matchImportPatterns(p.IncludeNames, name) {
		return false
	}
	return !matchImportPatterns(p.ExcludeNames, name)
}

func (p CloudProviderConfig) AllowsTags(tags map[string]string) bool {
	if !matchTagFilter(p.IncludeTags, tags, true) {
		return false
	}
	return !matchTagFilter(p.ExcludeTags, tags, false)
}

func matchTagFilter(filters []string, tags map[string]string, include bool) bool {
	if len(filters) == 0 {
		return include
	}
	for _, filter := range filters {
		key, value, hasValue := strings.Cut(strings.TrimSpace(filter), "=")
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.ToLower(strings.TrimSpace(value))
		for tagKey, tagValue := range tags {
			if !strings.EqualFold(tagKey, key) {
				continue
			}
			if !hasValue || value == "" || glob.Match(value, strings.ToLower(tagValue)) {
				return true
			}
		}
	}
	return false
}
