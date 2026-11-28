package config

import (
	"fmt"
	"strings"
	"time"
)

// Files configures the local and SSH backends used by 'hop file'.
type Files struct {
	Sources []FileSourceConfig `yaml:"sources,omitempty"`
	Timeout Duration           `yaml:"timeout,omitempty"`
}

type FileSourceConfig struct {
	Name      string `yaml:"name"`
	Type      string `yaml:"type"`
	Root      string `yaml:"root,omitempty"`
	Server    string `yaml:"server,omitempty"`
	Host      string `yaml:"host,omitempty"`
	User      string `yaml:"user,omitempty"`
	Port      int    `yaml:"port,omitempty"`
	ProxyJump string `yaml:"proxy_jump,omitempty"`
}

func normalizeFiles(files *Files) {
	if files.Timeout.Get() <= 0 {
		files.Timeout = Duration(8 * time.Second)
	}
	if files.Timeout.Get() > time.Minute {
		files.Timeout = Duration(time.Minute)
	}

	out := make([]FileSourceConfig, 0, len(files.Sources))
	seen := map[string]bool{}
	for _, source := range files.Sources {
		source.Name = strings.TrimSpace(source.Name)
		source.Type = strings.ToLower(strings.TrimSpace(source.Type))
		if source.Type == "" {
			source.Type = strings.ToLower(strings.TrimSpace(source.Name))
		}
		source.Root = strings.TrimSpace(source.Root)
		source.Server = strings.TrimSpace(source.Server)
		source.Host = strings.TrimSpace(source.Host)
		source.User = strings.TrimSpace(source.User)
		source.ProxyJump = strings.TrimSpace(source.ProxyJump)
		if source.Port < 0 || source.Port > 65535 {
			source.Port = 0
		}

		switch source.Type {
		case "local", "fs", "file", "dir":
			source.Type = "local"
			if source.Root == "" {
				source.Root = "."
			}
			source.Root = ExpandPath(source.Root)
			if source.Name == "" {
				source.Name = "local"
			}
		case "scp", "ssh", "remote", "sftp":
			source.Type = "scp"
			if source.Root == "" {
				source.Root = "~"
			}
			source.Root = strings.TrimRight(source.Root, "/")
			if source.Name == "" {
				source.Name = firstNonEmpty(source.Server, source.Host, "scp")
			}
		default:
			continue
		}

		if source.Name == "" {
			source.Name = source.Type
		}
		source.Name = uniqueSourceName(seen, source.Name)
		out = append(out, source)
	}
	if len(out) == 0 {
		out = append(out, FileSourceConfig{Name: "local", Type: "local", Root: "."})
	}
	files.Sources = out
}

func uniqueSourceName(seen map[string]bool, name string) string {
	if name == "" {
		name = "source"
	}
	base := name
	for index := 2; seen[strings.ToLower(name)]; index++ {
		name = fmt.Sprintf("%s-%d", base, index)
	}
	seen[strings.ToLower(name)] = true
	return name
}
