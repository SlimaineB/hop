package config

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const defaultAliasTimeout = 5 * time.Minute

type AliasHit struct {
	Alias AliasConfig `json:"alias"`
	Score int         `json:"score"`
}

func MatchAliases(aliases []AliasConfig, terms []string) []AliasHit {
	if len(aliases) == 0 {
		return nil
	}
	normalized := make([]string, 0, len(terms))
	for _, term := range terms {
		term = strings.ToLower(strings.TrimSpace(term))
		if term != "" {
			normalized = append(normalized, term)
		}
	}
	hits := make([]AliasHit, 0, len(aliases))
	for _, alias := range aliases {
		if alias.Kind() == "" {
			continue
		}
		score, ok := scoreAlias(alias, normalized)
		if !ok {
			continue
		}
		hits = append(hits, AliasHit{Alias: alias, Score: score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score == hits[j].Score {
			return strings.ToLower(hits[i].Alias.Name) < strings.ToLower(hits[j].Alias.Name)
		}
		return hits[i].Score > hits[j].Score
	})
	return hits
}

func scoreAlias(alias AliasConfig, terms []string) (int, bool) {
	name := strings.ToLower(alias.Name)
	description := strings.ToLower(alias.Description)
	rawURL := strings.ToLower(alias.URL)
	command := strings.ToLower(alias.Command)
	server := strings.ToLower(alias.Server)
	keywords := make([]string, 0, len(alias.Keywords))
	for _, keyword := range alias.Keywords {
		keywords = append(keywords, strings.ToLower(keyword))
	}
	score := 0
	for _, term := range terms {
		best := 0
		switch {
		case name == term:
			best = 100
		case keywordEquals(keywords, term):
			best = 90
		case strings.HasPrefix(name, term):
			best = 80
		case keywordPrefix(keywords, term):
			best = 70
		case strings.Contains(name, term):
			best = 60
		case keywordContains(keywords, term):
			best = 50
		case strings.Contains(description, term):
			best = 30
		case strings.Contains(rawURL, term):
			best = 20
		case strings.Contains(command, term):
			best = 15
		case strings.Contains(server, term):
			best = 10
		}
		if best == 0 {
			return 0, false
		}
		score += best
	}
	return score, true
}

func normalizeAliases(aliases []AliasConfig) []AliasConfig {
	out := make([]AliasConfig, 0, len(aliases))
	seen := map[string]bool{}
	for _, alias := range aliases {
		alias.Name = strings.TrimSpace(alias.Name)
		if alias.Name == "" {
			continue
		}
		key := strings.ToLower(alias.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		alias.Icon = strings.TrimSpace(alias.Icon)
		alias.URL = strings.TrimSpace(alias.URL)
		alias.Command = strings.TrimSpace(alias.Command)
		alias.Description = strings.TrimSpace(alias.Description)
		alias.Keywords = cleanList(alias.Keywords)
		alias.Server = strings.TrimSpace(alias.Server)
		if alias.Kind() == "command" && alias.Timeout.Get() <= 0 {
			alias.Timeout = Duration(defaultAliasTimeout)
		}
		out = append(out, alias)
	}
	return out
}

func UpsertAlias(configPath string, alias AliasConfig) (string, error) {
	alias.Name = strings.TrimSpace(alias.Name)
	alias.Icon = strings.TrimSpace(alias.Icon)
	alias.URL = strings.TrimSpace(alias.URL)
	alias.Command = strings.TrimSpace(alias.Command)
	alias.Description = strings.TrimSpace(alias.Description)
	alias.Keywords = cleanList(alias.Keywords)
	alias.Server = strings.TrimSpace(alias.Server)
	if alias.Name == "" {
		return configPath, fmt.Errorf("alias name is required")
	}
	if alias.Kind() == "" {
		return configPath, fmt.Errorf("alias %s must define exactly one valid url or command", alias.Name)
	}
	if alias.Kind() == "command" && alias.Timeout.Get() <= 0 {
		alias.Timeout = Duration(defaultAliasTimeout)
	}
	return upsertNamedList(configPath, []string{"aliases"}, "name", alias.Name, alias)
}

func RemoveAlias(configPath, name string) (string, error) {
	return removeNamedList(configPath, []string{"aliases"}, "name", name)
}
