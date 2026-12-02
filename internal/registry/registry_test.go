package registry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func TestSplitReference(t *testing.T) {
	cases := []struct {
		ref  string
		host string
		repo string
		ok   bool
	}{
		{"ghcr.io/SlimaineB/hop:latest", "ghcr.io", "SlimaineB/hop", true},
		{"registry.gitlab.com/group/project/image@sha256:deadbeef", "registry.gitlab.com", "group/project/image", true},
		{"nginx", "docker.io", "library/nginx", true},
		{"bitnami/redis:7", "docker.io", "bitnami/redis", true},
		{"localhost:5000/team/app", "localhost:5000", "team/app", true},
		{"", "", "", false},
		{"ghcr.io/", "", "", false},
	}
	for _, tc := range cases {
		host, repo, ok := splitReference(tc.ref)
		if ok != tc.ok || host != tc.host || repo != tc.repo {
			t.Fatalf("splitReference(%q) = %q %q %v, want %q %q %v",
				tc.ref, host, repo, ok, tc.host, tc.repo, tc.ok)
		}
	}
}

func TestDescribeImage(t *testing.T) {
	web, links := describeImage("ghcr.io", "SlimaineB/hop", "ghcr")
	if !strings.Contains(web, "SlimaineB") || links.Web != web {
		t.Fatalf("web=%q links=%+v", web, links)
	}
	web, _ = describeImage("registry.gitlab.com", "group/project/image", "gitlab")
	if web != "https://gitlab.com/group/project/-/container_registry" {
		t.Fatalf("web = %q", web)
	}
	if web, _ := describeImage("registry.example.com", "team/app", "registry"); web != "" {
		t.Fatalf("web = %q", web)
	}
}

func TestCandidateAndReferences(t *testing.T) {
	service := New(&config.Config{})
	service.SetImages("ghcr.io/SlimaineB/hop:main", "nginx:latest", "ghcr.io/SlimaineB/hop:main")
	refs := service.references()
	if len(refs) != 2 {
		t.Fatalf("refs = %v", refs)
	}
	candidate, ok := service.candidate("ghcr.io/SlimaineB/hop:main")
	if !ok || candidate.image.Repository != "SlimaineB/hop" || candidate.image.Provider != "ghcr" {
		t.Fatalf("candidate = %+v ok=%v", candidate, ok)
	}
	if candidate.image.WebURL == "" || candidate.image.Pull != "docker pull ghcr.io/SlimaineB/hop:main" {
		t.Fatalf("candidate = %+v", candidate)
	}
}

func TestScoreImage(t *testing.T) {
	image := candidate{image: Image{Repository: "SlimaineB/hop", Registry: "ghcr.io", Provider: "ghcr", Tags: []string{"main", "v1"}}}
	score, _, ok := scoreImage(image, nil)
	if !ok || score != 0 {
		t.Fatalf("score=%d ok=%v", score, ok)
	}
	score, reasons, ok := scoreImage(image, lowerTerms([]string{"hop"}))
	if !ok || score == 0 {
		t.Fatalf("score=%d reasons=%v ok=%v", score, reasons, ok)
	}
	if _, _, ok := scoreImage(image, lowerTerms([]string{"missing"})); ok {
		t.Fatal("missing term should not match")
	}
	if _, _, ok := scoreImage(image, lowerTerms([]string{"v1"})); !ok {
		t.Fatal("tag should match")
	}
}

func TestCheck(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	result, err := Check(context.Background(), config.RegistryConfig{Name: "local", Host: host})
	if err != nil {
		t.Fatal(err)
	}
	if result.Host != host || result.StatusCode != http.StatusOK {
		t.Fatalf("result = %+v", result)
	}
}

func TestFetchTagsBasicChallenge(t *testing.T) {
	var username, password string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/team/app/tags/list" {
			http.NotFound(w, r)
			return
		}
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Basic ") {
			w.Header().Set("WWW-Authenticate", `Basic realm="Amazon ECR"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		username, password, _ = r.BasicAuth()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"team/app","tags":["v1","v2"]}`))
	}))
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	service := &Service{
		client:   server.Client(),
		tagLimit: 50,
		registries: map[string]config.RegistryConfig{
			host: {Name: "ecr", Host: host, Type: "ecr", Username: "AWS", Token: "secret"},
		},
	}
	tags, err := service.fetchTags(context.Background(), host, "team/app")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(tags, ",") != "v2,v1" {
		t.Fatalf("tags = %v", tags)
	}
	if username != "AWS" || password != "secret" {
		t.Fatalf("basic auth = %q/%q", username, password)
	}
}

func TestECRCredentialsDefaultUsername(t *testing.T) {
	username, token, err := credentials(context.Background(), config.RegistryConfig{
		Name:  "ecr",
		Host:  "123456789012.dkr.ecr.us-east-1.amazonaws.com",
		Token: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if username != "AWS" || token != "secret" {
		t.Fatalf("credentials = %q/%q", username, token)
	}
}
