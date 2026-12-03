// Package codecount counts source lines, comments and blank lines by language.
package codecount

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// LanguageStats is the line count for one detected language.
type LanguageStats struct {
	Name     string `json:"name"`
	Files    int    `json:"files"`
	Code     int    `json:"code"`
	Comments int    `json:"comments"`
	Blanks   int    `json:"blanks"`
	Total    int    `json:"total"`
}

// Stats is the aggregate line count of a directory tree.
type Stats struct {
	Files     int             `json:"files"`
	Code      int             `json:"code"`
	Comments  int             `json:"comments"`
	Blanks    int             `json:"blanks"`
	Total     int             `json:"total"`
	Languages []LanguageStats `json:"languages,omitempty"`
}

// Scan walks root and counts known source files. Vendored and generated folders
// are ignored so the result reflects the project code.
func Scan(root string) (Stats, error) {
	var stats Stats
	byLanguage := map[string]*LanguageStats{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path != root && skipDir(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil || info.Size() == 0 || info.Size() > 4<<20 {
			return nil
		}
		name := entry.Name()
		language, comments, block := detectLanguage(name)
		if language == "" {
			return nil
		}
		code, commentLines, blanks, ok := countFile(path, comments, block)
		if !ok {
			return nil
		}
		item := byLanguage[language]
		if item == nil {
			item = &LanguageStats{Name: language}
			byLanguage[language] = item
		}
		item.Files++
		item.Code += code
		item.Comments += commentLines
		item.Blanks += blanks
		item.Total += code + commentLines + blanks
		return nil
	})
	if err != nil {
		return Stats{}, err
	}
	languages := make([]LanguageStats, 0, len(byLanguage))
	for _, item := range byLanguage {
		languages = append(languages, *item)
		stats.Files += item.Files
		stats.Code += item.Code
		stats.Comments += item.Comments
		stats.Blanks += item.Blanks
		stats.Total += item.Total
	}
	sort.Slice(languages, func(i, j int) bool {
		if languages[i].Total == languages[j].Total {
			return languages[i].Name < languages[j].Name
		}
		return languages[i].Total > languages[j].Total
	})
	stats.Languages = languages
	return stats, nil
}

func skipDir(name string) bool {
	switch strings.ToLower(name) {
	case ".git", ".hg", ".svn", "node_modules", "vendor", "vendors", ".venv", "venv",
		"dist", "build", "target", "coverage", "__pycache__", ".tox", ".idea", ".next",
		".nuxt", ".cache", "bin", "obj", "pods", "deriveddata", ".terraform":
		return true
	}
	return strings.HasPrefix(name, ".") && name != ".github"
}

type commentStyle struct {
	line  []string
	block [][2]string
}

func countFile(path string, lineComments []string, blocks [][2]string) (int, int, int, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, 0, false
	}
	if isBinary(data) {
		return 0, 0, 0, false
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var code, comments, blanks int
	inBlock := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if inBlock != "" {
			comments++
			if strings.Contains(trimmed, inBlock) {
				inBlock = ""
			}
			continue
		}
		if trimmed == "" {
			blanks++
			continue
		}
		if matchesPrefix(trimmed, lineComments) {
			comments++
			continue
		}
		if block, end, ok := startsBlock(trimmed, blocks); ok {
			comments++
			if !strings.Contains(trimmed[len(block):], end) {
				inBlock = end
			}
			continue
		}
		code++
	}
	return code, comments, blanks, true
}

func isBinary(data []byte) bool {
	limit := len(data)
	if limit > 8000 {
		limit = 8000
	}
	for i := 0; i < limit; i++ {
		if data[i] == 0 {
			return true
		}
	}
	return false
}

func matchesPrefix(text string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

func startsBlock(text string, blocks [][2]string) (string, string, bool) {
	for _, block := range blocks {
		if strings.HasPrefix(text, block[0]) {
			return block[0], block[1], true
		}
	}
	return "", "", false
}

func detectLanguage(name string) (string, []string, [][2]string) {
	lower := strings.ToLower(name)
	switch lower {
	case "makefile", "gnumakefile":
		return "Makefile", []string{"#"}, nil
	case "dockerfile":
		return "Dockerfile", []string{"#"}, nil
	case "go.mod", "go.sum":
		return "Go", []string{"//"}, nil
	case "cmakelists.txt":
		return "CMake", []string{"#"}, nil
	}
	ext := strings.ToLower(filepath.Ext(name))
	language := languages[ext]
	if language == "" {
		return "", nil, nil
	}
	style := commentStyles[language]
	if style.line == nil && style.block == nil {
		style = commentStyles["c"]
	}
	return language, style.line, style.block
}

var languages = map[string]string{
	".go": "Go", ".c": "C", ".h": "C", ".cc": "C++", ".cpp": "C++", ".cxx": "C++",
	".hpp": "C++", ".hh": "C++", ".m": "Objective-C", ".mm": "Objective-C",
	".cs": "C#", ".java": "Java", ".kt": "Kotlin", ".kts": "Kotlin",
	".scala": "Scala", ".swift": "Swift", ".rs": "Rust", ".dart": "Dart",
	".js": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript", ".jsx": "JavaScript",
	".ts": "TypeScript", ".tsx": "TypeScript", ".vue": "Vue", ".svelte": "Svelte",
	".py": "Python", ".pyw": "Python", ".rb": "Ruby", ".php": "PHP", ".pl": "Perl",
	".pm": "Perl", ".lua": "Lua", ".r": "R", ".jl": "Julia", ".sh": "Shell",
	".bash": "Shell", ".zsh": "Shell", ".fish": "Shell", ".ps1": "PowerShell",
	".sql": "SQL", ".html": "HTML", ".htm": "HTML", ".xml": "XML", ".css": "CSS",
	".scss": "SCSS", ".sass": "Sass", ".less": "Less", ".md": "Markdown",
	".markdown": "Markdown", ".rst": "reStructuredText", ".tex": "TeX",
	".yaml": "YAML", ".yml": "YAML", ".json": "JSON", ".toml": "TOML",
	".ini": "INI", ".cfg": "INI", ".conf": "Config", ".tf": "Terraform",
	".hcl": "HCL", ".proto": "Protocol Buffers", ".graphql": "GraphQL",
	".ex": "Elixir", ".exs": "Elixir", ".erl": "Erlang", ".hrl": "Erlang",
	".hs": "Haskell", ".clj": "Clojure", ".cljs": "Clojure", ".elm": "Elm",
	".sol": "Solidity", ".asm": "Assembly", ".s": "Assembly",
}

func style(line []string, blocks ...[2]string) commentStyle {
	return commentStyle{line: line, block: blocks}
}

var commentStyles = map[string]commentStyle{
	"c":                style([]string{"//"}, [2]string{"/*", "*/"}),
	"Go":               style([]string{"//"}, [2]string{"/*", "*/"}),
	"C":                style([]string{"//"}, [2]string{"/*", "*/"}),
	"C++":              style([]string{"//"}, [2]string{"/*", "*/"}),
	"Objective-C":      style([]string{"//"}, [2]string{"/*", "*/"}),
	"C#":               style([]string{"//"}, [2]string{"/*", "*/"}),
	"Java":             style([]string{"//"}, [2]string{"/*", "*/"}),
	"Kotlin":           style([]string{"//"}, [2]string{"/*", "*/"}),
	"Scala":            style([]string{"//"}, [2]string{"/*", "*/"}),
	"Swift":            style([]string{"//"}, [2]string{"/*", "*/"}),
	"Rust":             style([]string{"//"}, [2]string{"/*", "*/"}),
	"Dart":             style([]string{"//"}, [2]string{"/*", "*/"}),
	"JavaScript":       style([]string{"//"}, [2]string{"/*", "*/"}),
	"TypeScript":       style([]string{"//"}, [2]string{"/*", "*/"}),
	"Vue":              style([]string{"//"}, [2]string{"/*", "*/"}, [2]string{"<!--", "-->"}),
	"Svelte":           style([]string{"//"}, [2]string{"/*", "*/"}, [2]string{"<!--", "-->"}),
	"PHP":              style([]string{"//", "#"}, [2]string{"/*", "*/"}),
	"CSS":              style(nil, [2]string{"/*", "*/"}),
	"SCSS":             style([]string{"//"}, [2]string{"/*", "*/"}),
	"Sass":             style([]string{"//"}, [2]string{"/*", "*/"}),
	"Less":             style([]string{"//"}, [2]string{"/*", "*/"}),
	"Python":           style([]string{"#"}),
	"Ruby":             style([]string{"#"}),
	"Shell":            style([]string{"#"}),
	"PowerShell":       style([]string{"#"}, [2]string{"<#", "#>"}),
	"Perl":             style([]string{"#"}),
	"R":                style([]string{"#"}),
	"Julia":            style([]string{"#"}, [2]string{"#=", "=#"}),
	"Elixir":           style([]string{"#"}),
	"Erlang":           style([]string{"%"}),
	"Terraform":        style([]string{"#", "//"}, [2]string{"/*", "*/"}),
	"HCL":              style([]string{"#", "//"}, [2]string{"/*", "*/"}),
	"YAML":             style([]string{"#"}),
	"TOML":             style([]string{"#"}),
	"INI":              style([]string{";", "#"}),
	"Config":           style([]string{"#", ";"}),
	"Makefile":         style([]string{"#"}),
	"Dockerfile":       style([]string{"#"}),
	"CMake":            style([]string{"#"}),
	"SQL":              style([]string{"--"}, [2]string{"/*", "*/"}),
	"Lua":              style([]string{"--"}, [2]string{"--[[", "]]"}),
	"Haskell":          style([]string{"--"}, [2]string{"{-", "-}"}),
	"Elm":              style([]string{"--"}, [2]string{"{-", "-}"}),
	"Clojure":          style([]string{";"}),
	"Assembly":         style([]string{";", "#"}),
	"HTML":             style(nil, [2]string{"<!--", "-->"}),
	"XML":              style(nil, [2]string{"<!--", "-->"}),
	"Markdown":         style(nil, [2]string{"<!--", "-->"}),
	"reStructuredText": style(nil),
	"TeX":              style([]string{"%"}, [2]string{"\\begin{comment}", "\\end{comment}"}),
	"JSON":             style(nil),
	"Protocol Buffers": style([]string{"//"}, [2]string{"/*", "*/"}),
	"GraphQL":          style([]string{"#"}),
	"Solidity":         style([]string{"//"}, [2]string{"/*", "*/"}),
}
