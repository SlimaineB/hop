package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maxLogPatternMatches = 20

func LogPathHasGlob(path string) bool {
	return strings.ContainsAny(path, "*?[")
}

func ExpandLogFiles(patterns []string) ([]string, error) {
	out := make([]string, 0, len(patterns))
	seen := map[string]bool{}
	add := func(path string) {
		if path == "" || seen[path] {
			return
		}
		seen[path] = true
		out = append(out, path)
	}
	for _, raw := range patterns {
		pattern := ExpandPath(strings.TrimSpace(raw))
		if pattern == "" {
			continue
		}
		if !LogPathHasGlob(pattern) {
			add(pattern)
			continue
		}
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, fmt.Errorf("invalid log path pattern %q: %w", pattern, err)
		}
		sort.SliceStable(matches, func(i, j int) bool {
			left, right := logFileModTime(matches[i]), logFileModTime(matches[j])
			if !left.Equal(right) {
				return left.After(right)
			}
			return matches[i] < matches[j]
		})
		count := 0
		for _, match := range matches {
			info, err := os.Stat(match)
			if err != nil || info.IsDir() {
				continue
			}
			if count >= maxLogPatternMatches {
				break
			}
			add(match)
			count++
		}
	}
	return out, nil
}

func logFileModTime(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
