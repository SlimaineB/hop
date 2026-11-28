package files

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// AWSProfiles returns the profile names found in the AWS config and shared
// credentials files. It understands both [profile name] and [name] sections
// and ignores non-profile sections such as sso-session.
func AWSProfiles() []string {
	paths := awsProfilePaths()
	seen := map[string]bool{}
	var profiles []string
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			name, ok := awsSectionName(scanner.Text())
			if !ok || seen[name] {
				continue
			}
			seen[name] = true
			profiles = append(profiles, name)
		}
		_ = file.Close()
	}
	sort.Strings(profiles)
	return profiles
}

func awsProfilePaths() []string {
	var paths []string
	if path := strings.TrimSpace(os.Getenv("AWS_CONFIG_FILE")); path != "" {
		paths = append(paths, path)
	} else if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".aws", "config"))
	}
	if path := strings.TrimSpace(os.Getenv("AWS_SHARED_CREDENTIALS_FILE")); path != "" {
		paths = append(paths, path)
	} else if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".aws", "credentials"))
	}
	return paths
}

func awsSectionName(line string) (string, bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "[") || !strings.HasSuffix(line, "]") {
		return "", false
	}
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"))
	if strings.HasPrefix(name, "profile ") {
		name = strings.TrimSpace(strings.TrimPrefix(name, "profile "))
	}
	if name == "" || strings.HasPrefix(name, "sso-session ") || strings.HasPrefix(name, "services ") || name == "plugins" {
		return "", false
	}
	return name, true
}
