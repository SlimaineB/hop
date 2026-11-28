package files

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"strings"
	"time"

	"github.com/SlimaineB/hop/internal/config"
)

type S3 struct {
	name     string
	command  string
	bucket   string
	prefix   string
	profile  string
	region   string
	endpoint string
}

func NewS3Source(source config.S3SourceConfig) *S3 {
	command := source.Command
	if command == "" {
		command = "aws"
	}
	return &S3{
		name:     source.Name,
		command:  command,
		bucket:   source.Bucket,
		prefix:   source.Prefix,
		profile:  source.Profile,
		region:   source.Region,
		endpoint: source.Endpoint,
	}
}

// NewS3 builds a service over the configured S3 sources. With no configuration
// it defaults to the standard aws CLI and lists every bucket.
func NewS3(cfg *config.Config) (*Service, error) {
	if cfg == nil {
		cfg = config.Default()
	}
	service := &Service{
		byName:  map[string]Source{},
		timeout: cfg.S3.Timeout.Get(),
	}
	if service.timeout <= 0 {
		service.timeout = 8 * time.Second
	}
	sources := cfg.S3.Sources
	if len(sources) == 0 {
		for _, profile := range AWSProfiles() {
			sources = append(sources, config.S3SourceConfig{Name: profile, Profile: profile, Command: "aws"})
		}
	}
	if len(sources) == 0 {
		sources = append(sources, config.S3SourceConfig{Name: "s3", Command: "aws"})
	}
	for _, source := range sources {
		backend := NewS3Source(source)
		service.sources = append(service.sources, backend)
		service.byName[strings.ToLower(source.Name)] = backend
	}
	return service, nil
}

func (s *S3) Name() string { return s.name }
func (s *S3) Type() string { return "s3" }

func (s *S3) Join(base, name string) string { return joinPath(base, name) }

func (s *S3) args(sub string, args ...string) []string {
	out := []string{sub}
	out = append(out, args...)
	if s.profile != "" {
		out = append(out, "--profile", s.profile)
	}
	if s.region != "" {
		out = append(out, "--region", s.region)
	}
	if s.endpoint != "" {
		out = append(out, "--endpoint-url", s.endpoint)
	}
	return out
}

func (s *S3) run(ctx context.Context, sub string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, s.command, s.args(sub, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, fmt.Errorf("%s: command %q not found in $PATH (install the AWS CLI or set s3.sources[].command)", s.name, s.command)
		}
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return nil, fmt.Errorf("%s: %s", s.name, message)
		}
		return nil, fmt.Errorf("%s: %w", s.name, err)
	}
	return output, nil
}

func (s *S3) displayPath(bucket, key string) string {
	prefix := strings.Trim(s.prefix, "/")
	if prefix != "" {
		if key == prefix {
			key = ""
		} else {
			key = strings.TrimPrefix(key, prefix+"/")
		}
	}
	if s.bucket != "" {
		return key
	}
	return joinPath(bucket, key)
}

func (s *S3) split(rel string) (bucket, key string, hasBucket bool) {
	rel = strings.Trim(strings.TrimSpace(rel), "/")
	if s.bucket != "" {
		return s.bucket, joinPath(s.prefix, rel), true
	}
	if rel == "" {
		return "", "", false
	}
	bucket, key, _ = strings.Cut(rel, "/")
	return bucket, joinPath(s.prefix, key), true
}

func (s *S3) List(ctx context.Context, rel string) ([]Entry, error) {
	bucket, key, hasBucket := s.split(rel)
	if !hasBucket {
		return s.listBuckets(ctx)
	}
	return s.listObjects(ctx, bucket, key)
}

func (s *S3) listBuckets(ctx context.Context) ([]Entry, error) {
	output, err := s.run(ctx, "s3api", "list-buckets", "--output", "json")
	if err != nil {
		return nil, err
	}
	buckets, err := parseBuckets(output)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(buckets))
	for _, bucket := range buckets {
		entry := Entry{
			Source: s.name,
			Type:   s.Type(),
			Path:   bucket.Name,
			Name:   bucket.Name,
			IsDir:  true,
			Bucket: bucket.Name,
		}
		if bucket.Created != "" {
			if created, err := time.Parse(time.RFC3339, bucket.Created); err == nil {
				entry.ModTime = created
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (s *S3) listObjects(ctx context.Context, bucket, prefix string) ([]Entry, error) {
	prefix = strings.TrimLeft(prefix, "/")
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	args := []string{"list-objects-v2", "--bucket", bucket, "--delimiter", "/", "--output", "json"}
	if prefix != "" {
		args = append(args, "--prefix", prefix)
	}
	output, err := s.run(ctx, "s3api", args...)
	if err != nil {
		return nil, err
	}
	objects, err := parseObjects(output)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(objects.Prefixes)+len(objects.Contents))
	seen := map[string]bool{}
	for _, item := range objects.Prefixes {
		key := strings.TrimSuffix(item, "/")
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		entries = append(entries, Entry{
			Source: s.name,
			Type:   s.Type(),
			Path:   s.displayPath(bucket, key),
			Name:   path.Base(key),
			IsDir:  true,
			Bucket: bucket,
		})
	}
	for _, item := range objects.Contents {
		if item.Key == "" || strings.HasSuffix(item.Key, "/") || seen[item.Key] {
			continue
		}
		seen[item.Key] = true
		entry := Entry{
			Source: s.name,
			Type:   s.Type(),
			Path:   s.displayPath(bucket, item.Key),
			Name:   path.Base(item.Key),
			Size:   item.Size,
			Bucket: bucket,
		}
		if item.LastModified != "" {
			if modified, err := time.Parse(time.RFC3339, item.LastModified); err == nil {
				entry.ModTime = modified
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (s *S3) Stat(ctx context.Context, rel string) (Entry, error) {
	bucket, key, hasBucket := s.split(rel)
	if !hasBucket {
		return Entry{Source: s.name, Type: s.Type(), Name: s.name, IsDir: true}, nil
	}
	if key == "" {
		return Entry{Source: s.name, Type: s.Type(), Path: bucket, Name: bucket, IsDir: true, Bucket: bucket}, nil
	}
	output, headErr := s.run(ctx, "s3api", "head-object", "--bucket", bucket, "--key", key, "--output", "json")
	if headErr == nil {
		var head struct {
			ContentLength int64  `json:"ContentLength"`
			LastModified  string `json:"LastModified"`
		}
		if json.Unmarshal(output, &head) == nil {
			entry := Entry{
				Source: s.name,
				Type:   s.Type(),
				Path:   s.displayPath(bucket, key),
				Name:   path.Base(key),
				Size:   head.ContentLength,
				Bucket: bucket,
			}
			if head.LastModified != "" {
				if modified, err := time.Parse(time.RFC3339, head.LastModified); err == nil {
					entry.ModTime = modified
				}
			}
			return entry, nil
		}
	}
	entries, listErr := s.listObjects(ctx, bucket, key)
	if listErr == nil && len(entries) > 0 {
		return Entry{
			Source: s.name,
			Type:   s.Type(),
			Path:   s.displayPath(bucket, key),
			Name:   path.Base(strings.TrimSuffix(key, "/")),
			IsDir:  true,
			Bucket: bucket,
		}, nil
	}
	if headErr != nil {
		return Entry{}, headErr
	}
	if listErr != nil {
		return Entry{}, listErr
	}
	return Entry{}, fmt.Errorf("s3: object not found: %s", rel)
}

func (s *S3) Open(ctx context.Context, rel string) (io.ReadCloser, error) {
	bucket, key, ok := s.split(rel)
	if !ok || key == "" {
		return nil, fmt.Errorf("s3: file path is required")
	}
	cmd := exec.CommandContext(ctx, s.command, s.args("s3", "cp", "s3://"+bucket+"/"+key, "-", "--only-show-errors")...)
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &commandReader{ReadCloser: stdout, cmd: cmd, stderr: stderr}, nil
}

func (s *S3) Create(ctx context.Context, rel string) (io.WriteCloser, error) {
	bucket, key, ok := s.split(rel)
	if !ok || key == "" {
		return nil, fmt.Errorf("s3: file path is required")
	}
	cmd := exec.CommandContext(ctx, s.command, s.args("s3", "cp", "-", "s3://"+bucket+"/"+key, "--only-show-errors")...)
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &commandWriter{WriteCloser: stdin, cmd: cmd, stderr: stderr}, nil
}

type bucketInfo struct {
	Name    string
	Created string
}

type objectInfo struct {
	Key          string
	Size         int64
	LastModified string
}

type objectPage struct {
	Prefixes []string
	Contents []objectInfo
}

func parseBuckets(data []byte) ([]bucketInfo, error) {
	var payload struct {
		Buckets []struct {
			Name         string `json:"Name"`
			CreationDate string `json:"CreationDate"`
		} `json:"Buckets"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("parse s3 buckets: %w", err)
	}
	buckets := make([]bucketInfo, 0, len(payload.Buckets))
	for _, bucket := range payload.Buckets {
		buckets = append(buckets, bucketInfo{Name: bucket.Name, Created: bucket.CreationDate})
	}
	return buckets, nil
}

func parseObjects(data []byte) (objectPage, error) {
	var payload struct {
		CommonPrefixes []struct {
			Prefix string `json:"Prefix"`
		} `json:"CommonPrefixes"`
		Contents []struct {
			Key          string `json:"Key"`
			Size         int64  `json:"Size"`
			LastModified string `json:"LastModified"`
		} `json:"Contents"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return objectPage{}, fmt.Errorf("parse s3 objects: %w", err)
	}
	page := objectPage{
		Prefixes: make([]string, 0, len(payload.CommonPrefixes)),
		Contents: make([]objectInfo, 0, len(payload.Contents)),
	}
	for _, prefix := range payload.CommonPrefixes {
		page.Prefixes = append(page.Prefixes, prefix.Prefix)
	}
	for _, item := range payload.Contents {
		page.Contents = append(page.Contents, objectInfo{Key: item.Key, Size: item.Size, LastModified: item.LastModified})
	}
	return page, nil
}
