package deps

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseManifests(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "requirements.txt"), "requests>=2.31\nfastapi[standard]==0.115.0\n-r base.txt\n")
	writeTestFile(t, filepath.Join(root, "pyproject.toml"), `[project]
dependencies = [
  "pydantic>=2.8",
  "httpx; python_version >= \"3.10\"",
]
[project.optional-dependencies]
test = ["pytest>=8"]
[tool.poetry.dependencies]
python = "^3.12"
rich = "^13.7"
[tool.poetry.group.dev.dependencies]
ruff = "^0.6"
`)
	writeTestFile(t, filepath.Join(root, "package.json"), `{"dependencies":{"react":"^18.3.1"},"devDependencies":{"vite":"^5.4.0"}}`)
	writeTestFile(t, filepath.Join(root, "pom.xml"), `<project><dependencies><dependency><groupId>org.springframework</groupId><artifactId>spring-core</artifactId><version>6.1.0</version></dependency></dependencies></project>`)
	writeTestFile(t, filepath.Join(root, "build.gradle"), `dependencies { implementation 'com.google.guava:guava:33.2.0-jre' testImplementation("org.junit.jupiter:junit-jupiter:5.10.2") }`)

	cfg := &config.Config{Git: config.Git{Roots: []string{root}}}
	service := New(cfg)
	items, err := service.Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, item := range items {
		got[item.Ecosystem+":"+item.Name] = item.Version
	}
	want := map[string]string{
		"PyPI:requests":                          "2.31",
		"PyPI:fastapi":                           "0.115.0",
		"PyPI:pydantic":                          "2.8",
		"PyPI:httpx":                             "",
		"PyPI:pytest":                            "8",
		"PyPI:rich":                              "^13.7",
		"PyPI:ruff":                              "^0.6",
		"npm:react":                              "^18.3.1",
		"npm:vite":                               "^5.4.0",
		"Maven:org.springframework:spring-core":  "6.1.0",
		"Gradle:com.google.guava:guava":          "33.2.0-jre",
		"Gradle:org.junit.jupiter:junit-jupiter": "5.10.2",
	}
	for key, version := range want {
		if got[key] != version {
			t.Fatalf("%s = %q, want %q (all=%v)", key, got[key], version, got)
		}
	}
	if _, ok := got["PyPI:python"]; ok {
		t.Fatal("poetry python constraint should be ignored")
	}
}

func TestSearchAndSkipVendor(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "api", "requirements.txt"), "Django==5.0.7\n")
	writeTestFile(t, filepath.Join(root, "node_modules", "pkg", "package.json"), `{"dependencies":{"left-pad":"1.3.0"}}`)
	writeTestFile(t, filepath.Join(root, "web", "package.json"), `{"dependencies":{"@tanstack/react-query":"^5.51.0"}}`)

	service := New(&config.Config{Git: config.Git{Roots: []string{root}}})
	hits, err := service.Search(context.Background(), "react", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Dependency.Name != "@tanstack/react-query" {
		t.Fatalf("hits = %+v", hits)
	}
	if hits[0].Dependency.Project != "web" {
		t.Fatalf("project = %q", hits[0].Dependency.Project)
	}
	hits, err = service.SearchLocal("left-pad", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("node_modules should be skipped: %+v", hits)
	}
}

func TestDisabledWithoutRoots(t *testing.T) {
	service := New(&config.Config{})
	if service.Enabled() {
		t.Fatal("service should be disabled without git roots or repos")
	}
	hits, err := service.Search(context.Background(), "react", 10)
	if err != nil || len(hits) != 0 {
		t.Fatalf("hits=%+v err=%v", hits, err)
	}
}
