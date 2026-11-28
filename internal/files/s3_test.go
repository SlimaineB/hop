package files

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func TestParseBuckets(t *testing.T) {
	data := []byte(`{"Buckets":[{"Name":"logs","CreationDate":"2024-01-02T03:04:05Z"}]}`)
	buckets, err := parseBuckets(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(buckets) != 1 || buckets[0].Name != "logs" || buckets[0].Created != "2024-01-02T03:04:05Z" {
		t.Fatalf("buckets = %+v", buckets)
	}
}

func TestParseObjects(t *testing.T) {
	data := []byte(`{"CommonPrefixes":[{"Prefix":"logs/"}],"Contents":[{"Key":"logs/a.txt","Size":12,"LastModified":"2024-01-02T03:04:05Z"}]}`)
	page, err := parseObjects(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Prefixes) != 1 || page.Prefixes[0] != "logs/" {
		t.Fatalf("prefixes = %+v", page.Prefixes)
	}
	if len(page.Contents) != 1 || page.Contents[0].Key != "logs/a.txt" || page.Contents[0].Size != 12 {
		t.Fatalf("contents = %+v", page.Contents)
	}
}

func TestS3ListBucketsAndObjects(t *testing.T) {
	script := filepath.Join(t.TempDir(), "aws")
	content := `#!/bin/sh
case "$1 $2" in
  "s3api list-buckets")
    echo '{"Buckets":[{"Name":"b1","CreationDate":"2024-01-02T03:04:05Z"}]}'
    ;;
  "s3api list-objects-v2")
    echo '{"CommonPrefixes":[{"Prefix":"logs/"}],"Contents":[{"Key":"logs/a.txt","Size":12,"LastModified":"2024-01-02T03:04:05Z"}]}'
    ;;
  *)
    echo "unexpected: $@" >&2
    exit 1
    ;;
esac
`
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	source := &S3{name: "test", command: script}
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
	if objects[1].Name != "a.txt" || objects[1].Size != 12 {
		t.Fatalf("object = %+v", objects[1])
	}
}

func TestS3StatNotFound(t *testing.T) {
	script := filepath.Join(t.TempDir(), "aws")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := &S3{name: "test", command: script}
	if _, err := source.Stat(context.Background(), "b1/missing"); err == nil {
		t.Fatal("expected missing object error")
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
