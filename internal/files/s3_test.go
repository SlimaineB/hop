package files

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func newFakeS3(t *testing.T) *httptest.Server {
	t.Helper()
	keys := map[string]int64{
		"readme.txt": 5,
		"logs/a.txt": 12,
		"logs/b.txt": 30,
	}
	modified := "Mon, 02 Jan 2024 03:04:05 GMT"
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		trimmed := strings.Trim(r.URL.Path, "/")
		parts := strings.SplitN(trimmed, "/", 2)
		if trimmed == "" {
			w.Header().Set("Content-Type", "application/xml")
			fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<ListAllMyBucketsResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <Owner><ID>test</ID><DisplayName>test</DisplayName></Owner>
  <Buckets>
    <Bucket><Name>b1</Name><CreationDate>2024-01-02T03:04:05.000Z</CreationDate></Bucket>
  </Buckets>
</ListAllMyBucketsResult>`)
			return
		}
		bucket := parts[0]
		if bucket != "b1" {
			http.NotFound(w, r)
			return
		}
		if len(parts) == 1 {
			switch r.Method {
			case http.MethodGet:
				prefix := r.URL.Query().Get("prefix")
				delimiter := r.URL.Query().Get("delimiter")
				var contents strings.Builder
				var prefixes strings.Builder
				seenPrefix := map[string]bool{}
				for key, size := range keys {
					if !strings.HasPrefix(key, prefix) {
						continue
					}
					rest := key[len(prefix):]
					if delimiter != "" && strings.Contains(rest, delimiter) {
						common := prefix + rest[:strings.Index(rest, delimiter)+1]
						if !seenPrefix[common] {
							seenPrefix[common] = true
							prefixes.WriteString(fmt.Sprintf("<CommonPrefixes><Prefix>%s</Prefix></CommonPrefixes>", common))
						}
						continue
					}
					contents.WriteString(fmt.Sprintf(
						"<Contents><Key>%s</Key><LastModified>2024-01-02T03:04:05.000Z</LastModified><ETag>\"x\"</ETag><Size>%d</Size><StorageClass>STANDARD</StorageClass></Contents>",
						key, size))
				}
				w.Header().Set("Content-Type", "application/xml")
				fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/">
  <Name>b1</Name><Prefix>%s</Prefix><Delimiter>%s</Delimiter><IsTruncated>false</IsTruncated>
  %s%s
</ListBucketResult>`, prefix, delimiter, prefixes.String(), contents.String())
				return
			}
		}
		key := parts[1]
		switch r.Method {
		case http.MethodHead:
			size, ok := keys[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprintf("%d", size))
			w.Header().Set("Last-Modified", modified)
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			if _, ok := keys[key]; !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Length", fmt.Sprintf("%d", keys[key]))
			w.Header().Set("Last-Modified", modified)
			io.WriteString(w, strings.Repeat("a", int(keys[key])))
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			keys[key] = int64(len(body))
			w.Header().Set("ETag", "\"uploaded\"")
			w.WriteHeader(http.StatusOK)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func newTestS3Source(t *testing.T, endpoint string) *S3 {
	t.Helper()
	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	return &S3{name: "test", endpoint: endpoint, region: "us-east-1"}
}

func TestS3ListBucketsAndObjects(t *testing.T) {
	server := newFakeS3(t)
	source := newTestS3Source(t, server.URL)

	buckets, err := source.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(buckets) != 1 || buckets[0].Name != "b1" || !buckets[0].IsDir {
		t.Fatalf("buckets = %+v", buckets)
	}
	objects, err := source.List(context.Background(), "b1")
	if err != nil {
		t.Fatal(err)
	}
	if len(objects) != 2 {
		t.Fatalf("objects = %+v", objects)
	}
	if objects[0].Name != "logs" || !objects[0].IsDir {
		t.Fatalf("prefix = %+v", objects[0])
	}
	if objects[1].Name != "readme.txt" || objects[1].Size != 5 {
		t.Fatalf("object = %+v", objects[1])
	}
}

func TestS3StatObjectAndPrefix(t *testing.T) {
	server := newFakeS3(t)
	source := newTestS3Source(t, server.URL)

	file, err := source.Stat(context.Background(), "b1/logs/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if file.Name != "a.txt" || file.Size != 12 || file.IsDir {
		t.Fatalf("file = %+v", file)
	}
	dir, err := source.Stat(context.Background(), "b1/logs")
	if err != nil {
		t.Fatal(err)
	}
	if !dir.IsDir || dir.Name != "logs" {
		t.Fatalf("dir = %+v", dir)
	}
	if _, err := source.Stat(context.Background(), "b1/missing"); err == nil {
		t.Fatal("expected missing object error")
	}
}

func TestS3OpenAndCreate(t *testing.T) {
	server := newFakeS3(t)
	source := newTestS3Source(t, server.URL)

	reader, err := source.Open(context.Background(), "b1/readme.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(reader)
	reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 5 {
		t.Fatalf("read %d bytes", len(data))
	}

	writer, err := source.Create(context.Background(), "b1/uploaded.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("hello world")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	stat, err := source.Stat(context.Background(), "b1/uploaded.txt")
	if err != nil {
		t.Fatal(err)
	}
	if stat.Size != 11 {
		t.Fatalf("uploaded size = %d", stat.Size)
	}
}

func TestNewS3ServiceDefault(t *testing.T) {
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "missing"))
	cfg := &config.Config{}
	cfg.Normalize()
	service, err := NewS3(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sources := service.Sources()
	if len(sources) != 1 || sources[0].Name() != "s3" || sources[0].Type() != "s3" {
		t.Fatalf("sources = %+v", sources)
	}
	source, rel, err := service.Resolve("s3:artifacts")
	if err != nil {
		t.Fatal(err)
	}
	if source.Name() != "s3" || rel != "artifacts" {
		t.Fatalf("resolve = %s %q", source.Name(), rel)
	}
}

func TestS3DisplayPath(t *testing.T) {
	pinned := &S3{bucket: "b", prefix: "base"}
	if got := pinned.displayPath("b", "base/logs/a.txt"); got != "logs/a.txt" {
		t.Fatalf("pinned path = %q", got)
	}
	unpinned := &S3{prefix: "base"}
	if got := unpinned.displayPath("b", "base/logs/a.txt"); got != "b/logs/a.txt" {
		t.Fatalf("unpinned path = %q", got)
	}
}

func TestNewS3DiscoversProfiles(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")
	credentialsPath := filepath.Join(dir, "credentials")
	if err := os.WriteFile(configPath, []byte("[profile prod]\n[profile sandbox]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credentialsPath, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", configPath)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", credentialsPath)

	cfg := &config.Config{}
	cfg.Normalize()
	service, err := NewS3(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sources := service.Sources()
	if len(sources) != 2 || sources[0].Name() != "prod" || sources[1].Name() != "sandbox" {
		t.Fatalf("sources = %+v", sources)
	}
}

func TestNewS3ServiceMergesConfiguredWithAWSProfiles(t *testing.T) {
	dir := t.TempDir()
	awsConfig := filepath.Join(dir, "config")
	content := "[default]\nregion = us-east-1\n\n[profile prod]\nregion = eu-west-3\n"
	if err := os.WriteFile(awsConfig, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", awsConfig)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(dir, "missing"))
	cfg := &config.Config{S3: config.S3Files{Sources: []config.S3SourceConfig{
		{Name: "work", Endpoint: "http://localhost:9000", PathStyle: true},
		{Name: "prod-aws", Profile: "prod", Bucket: "artifacts"},
	}}}
	cfg.Normalize()
	service, err := NewS3(cfg)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, source := range service.Sources() {
		names[source.Name()] = true
	}
	for _, name := range []string{"work", "prod-aws", "default"} {
		if !names[name] {
			t.Fatalf("sources = %+v, missing %s", names, name)
		}
	}
	if names["prod"] {
		t.Fatalf("profile prod should be replaced by prod-aws: %+v", names)
	}
	backend, ok := service.byName["work"].(*S3)
	if !ok || !backend.pathStyle || backend.endpoint != "http://localhost:9000" {
		t.Fatalf("custom source = %+v", backend)
	}
}

func TestNewS3DiscoversProfileEnvWithSlash(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")
	if err := os.WriteFile(configPath, []byte("[profile acme/team/prod]\n[profile acme/team/shared]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", configPath)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(dir, "missing"))

	cfg := &config.Config{}
	cfg.Normalize()
	service, err := NewS3(cfg)
	if err != nil {
		t.Fatal(err)
	}
	envs := map[string]string{}
	for _, source := range service.Sources() {
		backend, ok := source.(*S3)
		if !ok {
			t.Fatalf("source %T is not *S3", source)
		}
		envs[source.Name()] = backend.Env()
	}
	if envs["acme/team/prod"] != "prod" {
		t.Fatalf("prod env = %q, sources=%+v", envs["acme/team/prod"], envs)
	}
	if envs["acme/team/shared"] != "" {
		t.Fatalf("shared env = %q, sources=%+v", envs["acme/team/shared"], envs)
	}
}

func TestNewS3FiltersDiscoveredProfiles(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")
	if err := os.WriteFile(configPath, []byte("[profile prod]\n[profile dev]\n[profile sandbox]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", configPath)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(dir, "missing"))
	cfg := &config.Config{Imports: config.Imports{AWS: config.AWSImport{IncludeProfiles: []string{"prod", "sandbox"}}}}
	cfg.Normalize()
	service, err := NewS3(cfg)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, source := range service.Sources() {
		names[source.Name()] = true
	}
	if !names["prod"] || !names["sandbox"] || names["dev"] {
		t.Fatalf("sources = %+v", names)
	}
}

func TestS3StaticBucketList(t *testing.T) {
	source := newTestS3Source(t, "http://127.0.0.1:1")
	source.buckets = []string{"artifacts", "backups"}
	entries, err := source.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name != "artifacts" || entries[1].Name != "backups" {
		t.Fatalf("entries = %+v", entries)
	}
	if !entries[0].IsDir || entries[0].Bucket != "artifacts" {
		t.Fatalf("entry = %+v", entries[0])
	}
	if got := source.Buckets(); len(got) != 2 || got[0] != "artifacts" {
		t.Fatalf("buckets = %+v", got)
	}
}
