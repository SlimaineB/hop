package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	smithy "github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"github.com/SlimaineB/hop/internal/config"
)

// S3 is a source backed by the AWS S3 API through the official Go SDK. It reads
// credentials and profiles from the standard AWS files (~/.aws/config,
// ~/.aws/credentials), environment variables, SSO or instance roles, so no
// external "aws" CLI binary is required.
type S3 struct {
	name      string
	bucket    string
	buckets   []string
	prefix    string
	profile   string
	env       string
	region    string
	endpoint  string
	pathStyle bool

	client    *s3.Client
	clientErr error
}

func NewS3Source(source config.S3SourceConfig) *S3 {
	return &S3{
		name:      source.Name,
		bucket:    source.Bucket,
		buckets:   append([]string(nil), source.Buckets...),
		prefix:    source.Prefix,
		profile:   source.Profile,
		env:       s3SourceEnv(source),
		region:    source.Region,
		endpoint:  source.Endpoint,
		pathStyle: source.PathStyle,
	}
}

func s3SourceEnv(source config.S3SourceConfig) string {
	if env := strings.ToLower(strings.TrimSpace(source.Env)); env != "" {
		return env
	}
	name := strings.TrimSpace(source.Profile)
	if name == "" {
		name = strings.TrimSpace(source.Name)
	}
	return config.InferEnv(name)
}

// NewS3 builds a service over the configured S3 sources. With no configuration
// it discovers every AWS profile and queries each one in parallel.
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
	for _, source := range mergeS3Sources(cfg.S3.Sources, cfg.Imports.AWS) {
		backend := NewS3Source(source)
		service.sources = append(service.sources, backend)
		service.byName[strings.ToLower(source.Name)] = backend
	}
	return service, nil
}

// mergeS3Sources combines explicit sources with the AWS profiles discovered in
// ~/.aws. A configured source that reuses a profile (or name) replaces the
// discovered entry instead of hiding every other profile.
func mergeS3Sources(configured []config.S3SourceConfig, imports config.AWSImport) []config.S3SourceConfig {
	out := make([]config.S3SourceConfig, 0, len(configured))
	seenName := map[string]bool{}
	seenProfile := map[string]bool{}
	for _, source := range configured {
		out = append(out, source)
		if source.Name != "" {
			seenName[strings.ToLower(source.Name)] = true
		}
		if source.Profile != "" {
			seenProfile[strings.ToLower(source.Profile)] = true
		}
	}
	for _, profile := range AWSProfiles() {
		if !imports.AllowsProfile(profile) {
			continue
		}
		key := strings.ToLower(profile)
		if seenName[key] || seenProfile[key] {
			continue
		}
		out = append(out, config.S3SourceConfig{
			Name:    profile,
			Profile: profile,
			Env:     config.InferEnv(profile),
		})
	}
	if len(out) == 0 {
		out = append(out, config.S3SourceConfig{Name: "s3"})
	}
	return out
}

func (s *S3) Name() string { return s.name }
func (s *S3) Type() string { return "s3" }

// Env returns the environment explicitly configured for the source or inferred
// from its profile/name.
func (s *S3) Env() string { return s.env }

// Bucket returns the pinned bucket, or an empty string when the source uses a
// static bucket list or lists every bucket in the account.
func (s *S3) Bucket() string { return s.bucket }

// Buckets returns the configured static bucket list, if any.
func (s *S3) Buckets() []string { return append([]string(nil), s.buckets...) }

func (s *S3) Join(base, name string) string { return joinPath(base, name) }

func (s *S3) getClient() (*s3.Client, error) {
	if s.client != nil {
		return s.client, nil
	}
	if s.clientErr != nil {
		return nil, s.clientErr
	}
	client, err := s.buildClient()
	if err != nil {
		s.clientErr = fmt.Errorf("%s: %w", s.name, err)
		return nil, s.clientErr
	}
	s.client = client
	return s.client, nil
}

func (s *S3) buildClient() (*s3.Client, error) {
	opts := []func(*awsconfig.LoadOptions) error{}
	if s.profile != "" {
		opts = append(opts, awsconfig.WithSharedConfigProfile(s.profile))
	}
	if s.region != "" {
		opts = append(opts, awsconfig.WithRegion(s.region))
	}
	cfg, err := awsconfig.LoadDefaultConfig(context.Background(), opts...)
	if err != nil {
		return nil, err
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	cfg.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	cfg.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenSupported
	s3Opts := []func(*s3.Options){
		func(o *s3.Options) {
			o.DisableLogOutputChecksumValidationSkipped = true
		},
	}
	if s.endpoint != "" {
		cfg.BaseEndpoint = aws.String(s.endpoint)
	}
	if s.endpoint != "" || s.pathStyle {
		s3Opts = append(s3Opts, func(o *s3.Options) {
			o.UsePathStyle = true
			if s.endpoint != "" {
				o.BaseEndpoint = aws.String(s.endpoint)
			}
		})
	}
	return s3.NewFromConfig(cfg, s3Opts...), nil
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
	if len(s.buckets) > 0 {
		entries := make([]Entry, 0, len(s.buckets))
		for _, name := range s.buckets {
			entries = append(entries, Entry{
				Source: s.name,
				Type:   s.Type(),
				Path:   name,
				Name:   name,
				IsDir:  true,
				Bucket: name,
			})
		}
		return entries, nil
	}
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	out, err := client.ListBuckets(ctx, &s3.ListBucketsInput{})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.name, err)
	}
	entries := make([]Entry, 0, len(out.Buckets))
	for _, bucket := range out.Buckets {
		name := aws.ToString(bucket.Name)
		if name == "" {
			continue
		}
		entry := Entry{
			Source: s.name,
			Type:   s.Type(),
			Path:   name,
			Name:   name,
			IsDir:  true,
			Bucket: name,
		}
		if bucket.CreationDate != nil {
			entry.ModTime = *bucket.CreationDate
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (s *S3) listObjects(ctx context.Context, bucket, prefix string) ([]Entry, error) {
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	prefix = strings.TrimLeft(prefix, "/")
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	input := &s3.ListObjectsV2Input{
		Bucket:    aws.String(bucket),
		Delimiter: aws.String("/"),
	}
	if prefix != "" {
		input.Prefix = aws.String(prefix)
	}
	entries := make([]Entry, 0)
	seen := map[string]bool{}
	paginator := s3.NewListObjectsV2Paginator(client, input)
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.name, err)
		}
		for _, prefixEntry := range page.CommonPrefixes {
			key := strings.TrimSuffix(aws.ToString(prefixEntry.Prefix), "/")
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
		for _, object := range page.Contents {
			key := aws.ToString(object.Key)
			if key == "" || strings.HasSuffix(key, "/") || seen[key] {
				continue
			}
			seen[key] = true
			entry := Entry{
				Source: s.name,
				Type:   s.Type(),
				Path:   s.displayPath(bucket, key),
				Name:   path.Base(key),
				Size:   aws.ToInt64(object.Size),
				Bucket: bucket,
			}
			if object.LastModified != nil {
				entry.ModTime = *object.LastModified
			}
			entries = append(entries, entry)
		}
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
	client, err := s.getClient()
	if err != nil {
		return Entry{}, err
	}
	head, headErr := client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if headErr == nil {
		entry := Entry{
			Source: s.name,
			Type:   s.Type(),
			Path:   s.displayPath(bucket, key),
			Name:   path.Base(key),
			Size:   aws.ToInt64(head.ContentLength),
			Bucket: bucket,
		}
		if head.LastModified != nil {
			entry.ModTime = *head.LastModified
		}
		return entry, nil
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
	if isNotFound(headErr) {
		return Entry{}, fmt.Errorf("%s: object not found: %s", s.name, rel)
	}
	return Entry{}, fmt.Errorf("%s: %w", s.name, headErr)
}

func (s *S3) Open(ctx context.Context, rel string) (io.ReadCloser, error) {
	bucket, key, ok := s.split(rel)
	if !ok || key == "" {
		return nil, fmt.Errorf("s3: file path is required")
	}
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	out, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.name, err)
	}
	return out.Body, nil
}

func (s *S3) Delete(ctx context.Context, rel string, recursive bool) error {
	bucket, key, hasBucket := s.split(rel)
	if !hasBucket || bucket == "" {
		return fmt.Errorf("%s: bucket is required", s.name)
	}
	if key == "" {
		return fmt.Errorf("%s: refusing to delete a bucket; open it and delete its objects instead", s.name)
	}
	client, err := s.getClient()
	if err != nil {
		return err
	}
	if !recursive {
		if _, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
		}); err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		return nil
	}

	prefix := strings.TrimSuffix(key, "/") + "/"
	paginator := s3.NewListObjectsV2Paginator(client, &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(prefix),
	})
	ids := make([]types.ObjectIdentifier, 0, 1000)
	var errs []error
	flush := func() error {
		if len(ids) == 0 {
			return nil
		}
		out, err := client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: aws.String(bucket),
			Delete: &types.Delete{Objects: ids, Quiet: aws.Bool(true)},
		})
		if err != nil {
			return err
		}
		for _, item := range out.Errors {
			errs = append(errs, fmt.Errorf("%s: delete %s: %s", s.name, aws.ToString(item.Key), aws.ToString(item.Message)))
		}
		ids = ids[:0]
		return nil
	}
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		for _, object := range page.Contents {
			objectKey := aws.ToString(object.Key)
			if objectKey == "" {
				continue
			}
			ids = append(ids, types.ObjectIdentifier{Key: aws.String(objectKey)})
			if len(ids) >= 1000 {
				if err := flush(); err != nil {
					return fmt.Errorf("%s: %w", s.name, err)
				}
			}
		}
	}
	if err := flush(); err != nil {
		return fmt.Errorf("%s: %w", s.name, err)
	}
	if _, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}); err != nil {
		errs = append(errs, fmt.Errorf("%s: delete %s: %w", s.name, key, err))
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

func (s *S3) Create(ctx context.Context, rel string) (io.WriteCloser, error) {
	bucket, key, ok := s.split(rel)
	if !ok || key == "" {
		return nil, fmt.Errorf("s3: file path is required")
	}
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp("", "hop-s3-upload-*")
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.name, err)
	}
	return &s3UploadWriter{
		file:   tmp,
		client: client,
		bucket: bucket,
		key:    key,
		ctx:    ctx,
	}, nil
}

type s3UploadWriter struct {
	file   *os.File
	client *s3.Client
	bucket string
	key    string
	ctx    context.Context
	closed bool
}

func (w *s3UploadWriter) Write(p []byte) (int, error) { return w.file.Write(p) }

func (w *s3UploadWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	name := w.file.Name()
	defer os.Remove(name)
	if err := w.file.Close(); err != nil {
		return err
	}
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = w.client.PutObject(w.ctx, &s3.PutObjectInput{
		Bucket: aws.String(w.bucket),
		Key:    aws.String(w.key),
		Body:   f,
	})
	if err != nil {
		return fmt.Errorf("s3: %w", err)
	}
	return nil
}

func isNotFound(err error) bool {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NotFound", "NoSuchKey", "NoSuchBucket", "404":
			return true
		}
	}
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound {
		return true
	}
	return false
}
