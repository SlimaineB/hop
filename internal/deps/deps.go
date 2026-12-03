package deps

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SlimaineB/hop/internal/config"
)

type Dependency struct {
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
	Ecosystem string `json:"ecosystem"`
	Language  string `json:"language,omitempty"`
	Scope     string `json:"scope,omitempty"`
	Manifest  string `json:"manifest"`
	Project   string `json:"project,omitempty"`
}

type Hit struct {
	Dependency Dependency `json:"dependency"`
	Score      int        `json:"score"`
	Percent    int        `json:"percent"`
	Reasons    []string   `json:"reasons,omitempty"`
}

type Service struct {
	roots    []string
	explicit []string
	exclude  map[string]bool
	maxDepth int
	ttl      time.Duration

	mu          sync.RWMutex
	refreshMu   sync.Mutex
	snapshot    []Dependency
	snapshotSet bool
	fetchedAt   time.Time
}

func New(cfg *config.Config) *Service {
	service := &Service{
		exclude:  map[string]bool{},
		maxDepth: 8,
		ttl:      30 * time.Second,
	}
	if cfg == nil {
		return service
	}
	service.roots = append(service.roots, cfg.Git.Roots...)
	service.explicit = append(service.explicit, cfg.Git.Repos...)
	for _, name := range cfg.Git.Exclude {
		service.exclude[strings.ToLower(strings.TrimSpace(name))] = true
	}
	if cfg.Git.CacheTTL.Get() > 0 {
		service.ttl = cfg.Git.CacheTTL.Get()
	}
	return service
}

func (s *Service) Enabled() bool {
	return s != nil && (len(s.roots) > 0 || len(s.explicit) > 0)
}

func (s *Service) Search(ctx context.Context, raw string, limit int) ([]Hit, error) {
	if !s.Enabled() {
		return nil, nil
	}
	if err := s.ensure(ctx); err != nil {
		return nil, err
	}
	return s.search(raw, limit), nil
}

func (s *Service) SearchLocal(raw string, limit int) ([]Hit, error) {
	if !s.Enabled() {
		return nil, nil
	}
	if err := s.ensure(context.Background()); err != nil {
		return nil, err
	}
	return s.search(raw, limit), nil
}

func (s *Service) Refresh(ctx context.Context) ([]Dependency, error) {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	return s.refresh(ctx)
}

func (s *Service) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.snapshot)
}

func (s *Service) ensure(ctx context.Context) error {
	s.mu.RLock()
	fresh := s.snapshotSet && time.Since(s.fetchedAt) < s.ttl
	s.mu.RUnlock()
	if fresh {
		return nil
	}
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	s.mu.RLock()
	fresh = s.snapshotSet && time.Since(s.fetchedAt) < s.ttl
	s.mu.RUnlock()
	if fresh {
		return nil
	}
	_, err := s.refresh(ctx)
	return err
}

func (s *Service) refresh(ctx context.Context) ([]Dependency, error) {
	if !s.Enabled() {
		return nil, nil
	}
	manifests := s.discover(ctx)
	items := make([]Dependency, 0, len(manifests)*4)
	seen := map[string]bool{}
	for _, path := range manifests {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, item := range parseManifest(path) {
			key := item.Ecosystem + "\x00" + item.Name + "\x00" + item.Version + "\x00" + item.Manifest
			if seen[key] {
				continue
			}
			seen[key] = true
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Ecosystem != items[j].Ecosystem {
			return items[i].Ecosystem < items[j].Ecosystem
		}
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		if items[i].Version != items[j].Version {
			return items[i].Version < items[j].Version
		}
		return items[i].Manifest < items[j].Manifest
	})
	s.mu.Lock()
	s.snapshot = items
	s.snapshotSet = true
	s.fetchedAt = time.Now()
	s.mu.Unlock()
	return append([]Dependency(nil), items...), nil
}

func (s *Service) search(raw string, limit int) []Hit {
	s.mu.RLock()
	items := append([]Dependency(nil), s.snapshot...)
	s.mu.RUnlock()
	if limit <= 0 {
		limit = 200
	}
	return rank(items, raw, limit)
}

func (s *Service) discover(ctx context.Context) []string {
	seen := map[string]bool{}
	out := make([]string, 0, 64)
	add := func(path string) {
		abs, err := filepath.Abs(path)
		if err != nil || seen[abs] || len(out) >= 20000 {
			return
		}
		seen[abs] = true
		out = append(out, abs)
	}
	for _, path := range s.explicit {
		s.walk(ctx, path, add)
	}
	for _, root := range s.roots {
		s.walk(ctx, root, add)
	}
	return out
}

func (s *Service) walk(ctx context.Context, root string, add func(string)) {
	root = filepath.Clean(root)
	info, err := os.Stat(root)
	if err != nil {
		return
	}
	if !info.IsDir() {
		if manifestKind(filepath.Base(root)) != "" {
			add(root)
		}
		return
	}
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		name := entry.Name()
		if entry.IsDir() {
			if path == root {
				return nil
			}
			if s.skipDir(name) {
				return filepath.SkipDir
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr == nil && strings.Count(rel, string(os.PathSeparator))+1 > s.maxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || manifestKind(name) == "" {
			return nil
		}
		info, err := entry.Info()
		if err != nil || info.Size() == 0 || info.Size() > 4<<20 {
			return nil
		}
		add(path)
		return nil
	})
}

func (s *Service) skipDir(name string) bool {
	lower := strings.ToLower(name)
	if s.exclude[lower] {
		return true
	}
	switch lower {
	case ".git", ".hg", ".svn", "node_modules", "vendor", "vendors", ".venv", "venv", "env",
		"dist", "build", "target", "out", "coverage", "__pycache__", ".tox", ".idea", ".next",
		".nuxt", ".cache", "bin", "obj", "pods", "deriveddata", ".terraform":
		return true
	}
	return strings.HasPrefix(lower, ".")
}

func manifestKind(name string) string {
	lower := strings.ToLower(name)
	switch lower {
	case "requirements.txt":
		return "requirements"
	case "pyproject.toml":
		return "pyproject"
	case "package.json":
		return "npm"
	case "pom.xml":
		return "maven"
	case "build.gradle", "build.gradle.kts":
		return "gradle"
	}
	if strings.HasPrefix(lower, "requirements") && strings.HasSuffix(lower, ".txt") {
		return "requirements"
	}
	return ""
}

func parseManifest(path string) []Dependency {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 || len(data) > 4<<20 {
		return nil
	}
	project := filepath.Base(filepath.Dir(path))
	switch manifestKind(filepath.Base(path)) {
	case "requirements":
		return parseRequirements(path, project, data)
	case "pyproject":
		return parsePyproject(path, project, data)
	case "npm":
		return parseNPM(path, project, data)
	case "maven":
		return parseMaven(path, project, data)
	case "gradle":
		return parseGradle(path, project, data)
	}
	return nil
}

func newDependency(path, project, ecosystem, language, scope, name, version string) Dependency {
	return Dependency{
		Name:      strings.TrimSpace(name),
		Version:   strings.TrimSpace(version),
		Ecosystem: ecosystem,
		Language:  language,
		Scope:     scope,
		Manifest:  path,
		Project:   project,
	}
}

func parseRequirements(path, project string, data []byte) []Dependency {
	text := strings.ReplaceAll(string(data), "\\\r\n", " ")
	text = strings.ReplaceAll(text, "\\\n", " ")
	items := make([]Dependency, 0, 32)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(stripComment(line))
		if line == "" || strings.HasPrefix(line, "-") {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
			strings.HasPrefix(lower, "git+") || strings.HasPrefix(lower, "file:") {
			continue
		}
		if index := strings.Index(line, ";"); index >= 0 {
			line = strings.TrimSpace(line[:index])
		}
		name, version := splitRequirement(line)
		if name == "" || strings.ContainsAny(name, " \t") {
			continue
		}
		items = append(items, newDependency(path, project, "PyPI", "Python", "runtime", name, version))
	}
	return items
}

func parsePyproject(path, project string, data []byte) []Dependency {
	lines := make([]string, 0, 128)
	for _, line := range strings.Split(string(data), "\n") {
		lines = append(lines, stripTOMLComment(line))
	}
	items := make([]Dependency, 0, 32)
	section := ""
	addRequirement := func(raw, scope string) {
		name, version := splitRequirement(strings.TrimSpace(raw))
		if name == "" || strings.ContainsAny(name, " \t") {
			return
		}
		items = append(items, newDependency(path, project, "PyPI", "Python", scope, name, version))
	}
	for index := 0; index < len(lines); index++ {
		line := strings.TrimSpace(lines[index])
		if name, ok := sectionName(line); ok {
			section = name
			continue
		}
		if line == "" {
			continue
		}
		switch {
		case section == "project":
			key, value, ok := splitKeyValue(line)
			if !ok || key != "dependencies" || !strings.HasPrefix(strings.TrimSpace(value), "[") {
				continue
			}
			value, next := collectArray(lines, index)
			for _, raw := range quotedStrings(value) {
				addRequirement(raw, "runtime")
			}
			index = next
		case section == "project.optional-dependencies":
			key, value, ok := splitKeyValue(line)
			if !ok || !strings.HasPrefix(strings.TrimSpace(value), "[") {
				continue
			}
			value, next := collectArray(lines, index)
			for _, raw := range quotedStrings(value) {
				addRequirement(raw, key)
			}
			index = next
		case section == "dependency-groups":
			key, value, ok := splitKeyValue(line)
			if !ok || !strings.HasPrefix(strings.TrimSpace(value), "[") {
				continue
			}
			value, next := collectArray(lines, index)
			for _, raw := range quotedStrings(value) {
				addRequirement(raw, key)
			}
			index = next
		case section == "tool.poetry.dependencies", section == "tool.poetry.dev-dependencies":
			scope := "runtime"
			if section == "tool.poetry.dev-dependencies" {
				scope = "dev"
			}
			if name, version, ok := parsePoetryDependency(line); ok {
				items = append(items, newDependency(path, project, "PyPI", "Python", scope, name, version))
			}
		case strings.HasPrefix(section, "tool.poetry.group.") && strings.HasSuffix(section, ".dependencies"):
			group := strings.TrimSuffix(strings.TrimPrefix(section, "tool.poetry.group."), ".dependencies")
			if name, version, ok := parsePoetryDependency(line); ok {
				items = append(items, newDependency(path, project, "PyPI", "Python", group, name, version))
			}
		}
	}
	return items
}

func parsePoetryDependency(line string) (string, string, bool) {
	key, value, ok := splitKeyValue(line)
	if !ok {
		return "", "", false
	}
	name := strings.Trim(strings.TrimSpace(key), `"'`)
	if name == "" || strings.EqualFold(name, "python") {
		return "", "", false
	}
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "{") {
		if index := strings.Index(value, "version"); index >= 0 {
			values := quotedStrings(value[index:])
			if len(values) > 0 {
				return name, values[0], true
			}
		}
		return name, "", true
	}
	values := quotedStrings(value)
	if len(values) > 0 {
		return name, values[0], true
	}
	return name, "", true
}

func parseNPM(path, project string, data []byte) []Dependency {
	var document struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		PeerDependencies     map[string]string `json:"peerDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return nil
	}
	items := make([]Dependency, 0, len(document.Dependencies)+len(document.DevDependencies))
	appendAll := func(scope string, values map[string]string) {
		for name, version := range values {
			items = append(items, newDependency(path, project, "npm", "JavaScript", scope, name, version))
		}
	}
	appendAll("runtime", document.Dependencies)
	appendAll("dev", document.DevDependencies)
	appendAll("peer", document.PeerDependencies)
	appendAll("optional", document.OptionalDependencies)
	return items
}

func parseMaven(path, project string, data []byte) []Dependency {
	var document struct {
		Dependencies []struct {
			GroupID    string `xml:"groupId"`
			ArtifactID string `xml:"artifactId"`
			Version    string `xml:"version"`
			Scope      string `xml:"scope"`
		} `xml:"dependencies>dependency"`
	}
	if err := xml.Unmarshal(data, &document); err != nil {
		return nil
	}
	items := make([]Dependency, 0, len(document.Dependencies))
	for _, dependency := range document.Dependencies {
		name := strings.TrimSpace(dependency.GroupID)
		artifact := strings.TrimSpace(dependency.ArtifactID)
		if artifact == "" {
			continue
		}
		if name == "" {
			name = artifact
		} else {
			name += ":" + artifact
		}
		scope := strings.TrimSpace(dependency.Scope)
		if scope == "" {
			scope = "runtime"
		}
		items = append(items, newDependency(path, project, "Maven", "Java", scope, name, dependency.Version))
	}
	return items
}

var gradleDependencyPattern = regexp.MustCompile(`(?m)([A-Za-z][A-Za-z0-9_]*)\s*\(?\s*['"]([^'"]+)['"]\s*\)?`)

var gradleConfigurations = map[string]bool{
	"implementation": true, "api": true, "compileOnly": true, "runtimeOnly": true,
	"testImplementation": true, "testRuntimeOnly": true, "testCompileOnly": true,
	"annotationProcessor": true, "kapt": true, "ksp": true, "classpath": true,
	"compile": true, "runtime": true, "developmentOnly": true,
}

func parseGradle(path, project string, data []byte) []Dependency {
	matches := gradleDependencyPattern.FindAllStringSubmatch(string(data), -1)
	items := make([]Dependency, 0, len(matches))
	for _, match := range matches {
		scope := match[1]
		if !gradleConfigurations[scope] {
			continue
		}
		parts := strings.Split(strings.TrimSpace(match[2]), ":")
		if len(parts) < 2 {
			continue
		}
		name := parts[0] + ":" + parts[1]
		version := ""
		if len(parts) >= 3 {
			version = parts[2]
		}
		items = append(items, newDependency(path, project, "Gradle", "Java", scope, name, version))
	}
	return items
}

func splitRequirement(line string) (string, string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", ""
	}
	if index := strings.Index(line, " @ "); index > 0 {
		return cleanRequirementName(line[:index]), strings.TrimSpace(line[index+3:])
	}
	for _, operator := range []string{"===", "==", "~=", "!=", ">=", "<=", ">", "<"} {
		if index := strings.Index(line, operator); index > 0 {
			version := strings.TrimSpace(line[index+len(operator):])
			if cut := strings.Index(version, " --"); cut > 0 {
				version = strings.TrimSpace(version[:cut])
			}
			return cleanRequirementName(line[:index]), version
		}
	}
	return cleanRequirementName(line), ""
}

func cleanRequirementName(value string) string {
	value = strings.TrimSpace(value)
	if index := strings.Index(value, "["); index >= 0 {
		value = value[:index]
	}
	return strings.TrimSpace(value)
}

func stripComment(line string) string {
	for index := 0; index < len(line); index++ {
		if line[index] != '#' {
			continue
		}
		if index == 0 || line[index-1] == ' ' || line[index-1] == '\t' {
			return line[:index]
		}
	}
	return line
}

func stripTOMLComment(line string) string {
	quote := byte(0)
	escaped := false
	for index := 0; index < len(line); index++ {
		character := line[index]
		if quote == 0 {
			if character == '\'' || character == '"' {
				quote = character
				continue
			}
			if character == '#' {
				return line[:index]
			}
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		if character == '\\' {
			escaped = true
			continue
		}
		if character == quote {
			quote = 0
		}
	}
	return line
}

func sectionName(line string) (string, bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "[") || !strings.HasSuffix(line, "]") {
		return "", false
	}
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"))
	if name == "" || strings.HasPrefix(name, "[") {
		return "", false
	}
	return name, true
}

func splitKeyValue(line string) (string, string, bool) {
	index := strings.Index(line, "=")
	if index <= 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:index]), strings.TrimSpace(line[index+1:]), true
}

func collectArray(lines []string, start int) (string, int) {
	text := lines[start]
	open := strings.Index(text, "[")
	if open < 0 {
		return "", start
	}
	var builder strings.Builder
	builder.WriteString(text[open:])
	depth := bracketDelta(text[open:])
	index := start
	for depth > 0 && index+1 < len(lines) {
		index++
		line := lines[index]
		builder.WriteString("\n")
		builder.WriteString(line)
		depth += bracketDelta(line)
	}
	return builder.String(), index
}

func bracketDelta(text string) int {
	quote := byte(0)
	escaped := false
	depth := 0
	for index := 0; index < len(text); index++ {
		character := text[index]
		if quote == 0 {
			if character == '\'' || character == '"' {
				quote = character
				continue
			}
			if character == '[' {
				depth++
			}
			if character == ']' {
				depth--
			}
			continue
		}
		if escaped {
			escaped = false
			continue
		}
		if character == '\\' {
			escaped = true
			continue
		}
		if character == quote {
			quote = 0
		}
	}
	return depth
}

func quotedStrings(text string) []string {
	values := make([]string, 0, 8)
	quote := byte(0)
	escaped := false
	var builder strings.Builder
	for index := 0; index < len(text); index++ {
		character := text[index]
		if quote == 0 {
			if character == '\'' || character == '"' {
				quote = character
				builder.Reset()
				escaped = false
			}
			continue
		}
		if escaped {
			builder.WriteByte(character)
			escaped = false
			continue
		}
		if character == '\\' {
			escaped = true
			continue
		}
		if character == quote {
			values = append(values, builder.String())
			quote = 0
			continue
		}
		builder.WriteByte(character)
	}
	return values
}

func rank(items []Dependency, raw string, limit int) []Hit {
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	hits := make([]Hit, 0, len(items))
	for _, item := range items {
		haystack := strings.ToLower(strings.Join([]string{
			item.Name, item.Version, item.Ecosystem, item.Language, item.Scope, item.Manifest, item.Project,
		}, " "))
		score := 60
		reasons := make([]string, 0, len(terms))
		if len(terms) > 0 {
			matched := 0
			for _, term := range terms {
				if strings.Contains(haystack, term) {
					matched++
					reasons = append(reasons, term)
				}
			}
			if matched == 0 {
				continue
			}
			score = 50 + matched*15
			name := strings.ToLower(item.Name)
			for _, term := range terms {
				if name == term {
					score += 20
					break
				}
				if strings.HasPrefix(name, term) {
					score += 8
					break
				}
			}
			if score > 99 {
				score = 99
			}
		}
		hits = append(hits, Hit{Dependency: item, Score: score, Percent: score, Reasons: reasons})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		if hits[i].Dependency.Ecosystem != hits[j].Dependency.Ecosystem {
			return hits[i].Dependency.Ecosystem < hits[j].Dependency.Ecosystem
		}
		if hits[i].Dependency.Name != hits[j].Dependency.Name {
			return hits[i].Dependency.Name < hits[j].Dependency.Name
		}
		return hits[i].Dependency.Manifest < hits[j].Dependency.Manifest
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}
