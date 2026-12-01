package web

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/files"
)

func TestFilesPageAndAPI(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Sources.Disabled = []string{"s3"}
	cfg.Files.Sources = []config.FileSourceConfig{{Name: "work", Type: "local", Root: dir}}
	cfg.Normalize()
	service := files.NewCombined(cfg, nil)

	server, err := New(nil, Options{Files: service})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(server.Handler())
	defer httpServer.Close()

	page, err := http.Get(httpServer.URL + "/files")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	if page.StatusCode != http.StatusOK {
		t.Fatalf("files page status = %d", page.StatusCode)
	}
	body, err := io.ReadAll(page.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{"Files", "files.js", "Browse one backend at a time", "files-types", "files-copy-mode", "files-backends", "files-source-list", "current-source-a", "Search files and folders", "files-filter-input", "files-copy-here", "files-drop-overlay", "files-workbench", "detail-delete", "files-copy-modal", "files-delete-modal", "files-confirm-copy", "Don't ask again", `data-page-config="file_sources,s3_sources"`, "page-config.js"} {
		if !strings.Contains(string(body), needle) {
			t.Fatalf("files page missing %q", needle)
		}
	}

	response, err := http.Get(httpServer.URL + "/api/files/sources")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var sources struct {
		Sources []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"sources"`
	}
	if err := json.NewDecoder(response.Body).Decode(&sources); err != nil {
		t.Fatal(err)
	}
	if len(sources.Sources) != 1 || sources.Sources[0].Name != "work" || sources.Sources[0].Type != "local" {
		t.Fatalf("sources = %+v", sources.Sources)
	}

	response, err = http.Get(httpServer.URL + "/api/files/list?target=work:")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var listing filesListData
	if err := json.NewDecoder(response.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	if listing.Source != "work" || len(listing.Entries) != 1 || listing.Entries[0].Name != "hello.txt" {
		t.Fatalf("listing = %+v", listing)
	}

	response, err = http.Get(httpServer.URL + "/api/files/list?type=s3")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	listing = filesListData{}
	if err := json.NewDecoder(response.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	if len(listing.Entries) != 0 {
		t.Fatalf("s3 listing = %+v", listing)
	}

	response, err = http.Get(httpServer.URL + "/api/files/list?type=local")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	listing = filesListData{}
	if err := json.NewDecoder(response.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	if len(listing.Entries) != 1 || listing.Entries[0].Name != "hello.txt" {
		t.Fatalf("local listing = %+v", listing)
	}

	response, err = http.Get(httpServer.URL + "/api/files/stat?target=work:hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var stat filesStatData
	if err := json.NewDecoder(response.Body).Decode(&stat); err != nil {
		t.Fatal(err)
	}
	if stat.Entry.Size != 5 || stat.Entry.IsDir {
		t.Fatalf("stat = %+v", stat.Entry)
	}

	copyBody := []byte(`{"src":"work:hello.txt","dst":"work:copied.txt"}`)
	response, err = http.Post(httpServer.URL+"/api/files/copy", "application/json", bytes.NewReader(copyBody))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("copy status = %d", response.StatusCode)
	}
	var copied struct {
		Objects int      `json:"objects"`
		Bytes   int64    `json:"bytes"`
		Errors  []string `json:"errors"`
	}
	if err := json.NewDecoder(response.Body).Decode(&copied); err != nil {
		t.Fatal(err)
	}
	if copied.Objects != 1 || copied.Bytes != 5 || len(copied.Errors) != 0 {
		t.Fatalf("copy = %+v", copied)
	}
	data, err := os.ReadFile(filepath.Join(dir, "copied.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello" {
		t.Fatalf("copied data = %q", data)
	}

	response, err = http.Get(httpServer.URL + "/api/files/download?target=work:hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	downloaded, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(downloaded) != "hello" {
		t.Fatalf("downloaded = %q", downloaded)
	}

	deleteBody := []byte(`{"target":"work:copied.txt"}`)
	response, err = http.Post(httpServer.URL+"/api/files/delete", "application/json", bytes.NewReader(deleteBody))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d", response.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(dir, "copied.txt")); !os.IsNotExist(err) {
		t.Fatalf("copied.txt still exists after delete: %v", err)
	}

	response, err = http.Post(httpServer.URL+"/api/files/delete", "application/json", bytes.NewReader([]byte(`{"target":"work:","recursive":true}`)))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		t.Fatal("deleting the source root should fail")
	}
}

func TestFilesSourcesIncludeS3Env(t *testing.T) {
	cfg := config.Default()
	cfg.Sources.Disabled = []string{"s3"}
	cfg.Files.Sources = []config.FileSourceConfig{{Name: "work", Type: "local", Root: t.TempDir()}}
	cfg.Normalize()
	service := files.NewCombined(cfg, nil)
	service.AddSource(files.NewS3Source(config.S3SourceConfig{Name: "acme", Profile: "acme/team/prod"}))

	server, err := New(nil, Options{Files: service})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(server.Handler())
	defer httpServer.Close()

	response, err := http.Get(httpServer.URL + "/api/files/sources")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var sources struct {
		Sources []struct {
			Name string `json:"name"`
			Type string `json:"type"`
			Env  string `json:"env"`
		} `json:"sources"`
	}
	if err := json.NewDecoder(response.Body).Decode(&sources); err != nil {
		t.Fatal(err)
	}
	for _, source := range sources.Sources {
		if source.Name == "acme" {
			if source.Type != "s3" || source.Env != "prod" {
				t.Fatalf("s3 source = %+v", source)
			}
			return
		}
	}
	t.Fatalf("acme source missing: %+v", sources.Sources)
}
