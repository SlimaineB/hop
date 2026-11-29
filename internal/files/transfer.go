package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	tmtypes "github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager/types"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
)

const (
	minPartSize            = 5 << 20
	maxPartSize            = 5 << 30
	defaultPartSize        = 16 << 20
	defaultPartConcurrency = 8
	defaultConcurrency     = 16
	scpConcurrency         = 4
	maxUploadParts         = 10000
)

// maxCopyObjectSize is the largest object S3 can copy in one CopyObject call.
// It is a variable so tests can exercise the multipart copy path.
var maxCopyObjectSize int64 = 5_000_000_000

// TransferOptions tunes the parallel S3 transfer engine.
type TransferOptions struct {
	// PartSize is the multipart part size in bytes. It is raised to the S3
	// minimum (5 MiB) and to keep the object below the 10,000 part limit.
	PartSize int64
	// PartConcurrency is the number of parts transferred in parallel per object.
	PartConcurrency int
	// Concurrency is the number of objects copied in parallel for recursive
	// transfers.
	Concurrency int
	// Recursive copies every object under a prefix or directory.
	Recursive bool
}

// CopyResult summarizes a transfer. Bytes is the total copied size.
type CopyResult struct {
	Objects int
	Bytes   int64
	Errors  []error
}

// Err returns every transfer failure joined together.
func (r CopyResult) Err() error { return errors.Join(r.Errors...) }

type partRange struct {
	start int64
	end   int64
}

func (o TransferOptions) normalized(size int64) TransferOptions {
	if o.PartSize <= 0 {
		o.PartSize = defaultPartSize
	}
	if o.PartSize < minPartSize {
		o.PartSize = minPartSize
	}
	if o.PartSize > maxPartSize {
		o.PartSize = maxPartSize
	}
	if size > 0 && (size+o.PartSize-1)/o.PartSize > maxUploadParts {
		needed := (size + maxUploadParts - 1) / maxUploadParts
		o.PartSize = ((needed + (1 << 20) - 1) >> 20) << 20
		if o.PartSize < minPartSize {
			o.PartSize = minPartSize
		}
		if o.PartSize > maxPartSize {
			o.PartSize = maxPartSize
		}
	}
	if o.PartConcurrency <= 0 {
		o.PartConcurrency = defaultPartConcurrency
	}
	if o.PartConcurrency > 64 {
		o.PartConcurrency = 64
	}
	if o.Concurrency <= 0 {
		o.Concurrency = defaultConcurrency
	}
	if o.Concurrency > 128 {
		o.Concurrency = 128
	}
	return o
}

func partRanges(size, partSize int64) []partRange {
	if size <= 0 || partSize <= 0 {
		return nil
	}
	parts := make([]partRange, 0, (size+partSize-1)/partSize)
	for start := int64(0); start < size; start += partSize {
		end := start + partSize - 1
		if end >= size {
			end = size - 1
		}
		parts = append(parts, partRange{start: start, end: end})
	}
	return parts
}

func copySource(bucket, key string) string {
	return url.PathEscape(bucket + "/" + key)
}

func effectiveRegion(region string) string {
	if strings.TrimSpace(region) == "" {
		return "us-east-1"
	}
	return region
}

// sameBackend reports whether two sources use the same S3 endpoint and
// credentials, so a server-side copy can avoid moving bytes through hop.
func (s *S3) sameBackend(other *S3) bool {
	return s.endpoint == other.endpoint &&
		s.profile == other.profile &&
		effectiveRegion(s.region) == effectiveRegion(other.region)
}

func (s *S3) headSize(ctx context.Context, bucket, key string) (int64, error) {
	client, err := s.getClient()
	if err != nil {
		return 0, err
	}
	out, err := client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", s.name, err)
	}
	return aws.ToInt64(out.ContentLength), nil
}

// Copy copies one file or, when opts.Recursive is set, a directory/prefix.
func (s *Service) Copy(ctx context.Context, srcTarget, dstTarget string) (int64, error) {
	result, err := s.CopyWithOptions(ctx, srcTarget, dstTarget, TransferOptions{})
	return result.Bytes, err
}

// CopyWithOptions copies one file or a tree using the parallel transfer engine.
func (s *Service) CopyWithOptions(ctx context.Context, srcTarget, dstTarget string, opts TransferOptions) (CopyResult, error) {
	src, srcPath, err := s.Resolve(srcTarget)
	if err != nil {
		return CopyResult{}, err
	}
	if src == nil {
		return CopyResult{}, fmt.Errorf("copy source is required")
	}
	dst, dstPath, err := s.Resolve(dstTarget)
	if err != nil {
		return CopyResult{}, err
	}
	if dst == nil {
		return CopyResult{}, fmt.Errorf("copy destination is required")
	}

	// SSH servers usually cap unauthenticated connections (MaxStartups), so
	// keep a few files in flight instead of opening one session per object.
	if src.Type() == "scp" || dst.Type() == "scp" {
		if opts.Concurrency <= 0 || opts.Concurrency > scpConcurrency {
			opts.Concurrency = scpConcurrency
		}
	}

	if _, ok := src.(*Local); ok {
		srcPath = cleanLocalPath(srcPath)
	}
	srcEntry, err := src.Stat(ctx, srcPath)
	if err != nil {
		return CopyResult{}, err
	}
	if srcEntry.IsDir {
		if !opts.Recursive {
			return CopyResult{}, fmt.Errorf("%s is a directory (use --recursive)", srcTarget)
		}
		return s.copyTree(ctx, src, srcPath, dst, dstPath, opts)
	}

	dstIsDir := strings.HasSuffix(dstPath, "/")
	if dstEntry, statErr := dst.Stat(ctx, dstPath); statErr == nil && dstEntry.IsDir {
		dstIsDir = true
	}
	if dstIsDir {
		base := path.Base(strings.TrimSuffix(srcPath, "/"))
		if base == "" || base == "." || base == "/" {
			base = srcEntry.Name
		}
		dstPath = dst.Join(dstPath, base)
	}
	written, err := copyOne(ctx, src, srcPath, dst, dstPath, opts, srcEntry.Size)
	result := CopyResult{Objects: 1, Bytes: written}
	if err != nil {
		result.Errors = append(result.Errors, err)
	}
	return result, err
}

func (s *Service) copyTree(ctx context.Context, src Source, srcPath string, dst Source, dstPath string, opts TransferOptions) (CopyResult, error) {
	opts = opts.normalized(0)
	type job struct {
		src  string
		dst  string
		size int64
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan job)
	var wg sync.WaitGroup
	var mu sync.Mutex
	result := CopyResult{}

	for i := 0; i < opts.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				written, err := copyOne(ctx, src, item.src, dst, item.dst, opts, item.size)
				mu.Lock()
				if err != nil {
					result.Errors = append(result.Errors, err)
				} else {
					result.Objects++
					result.Bytes += written
				}
				mu.Unlock()
			}
		}()
	}

	walkErr := walkSource(ctx, src, srcPath, func(file string, size int64) error {
		rel := relativePath(srcPath, file)
		select {
		case jobs <- job{src: file, dst: dst.Join(dstPath, rel), size: size}:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	close(jobs)
	wg.Wait()
	if walkErr != nil {
		result.Errors = append(result.Errors, walkErr)
	}
	return result, result.Err()
}

func walkSource(ctx context.Context, source Source, rel string, fn func(string, int64) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	entries, err := source.List(ctx, rel)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir {
			if err := walkSource(ctx, source, entry.Path, fn); err != nil {
				return err
			}
			continue
		}
		if err := fn(entry.Path, entry.Size); err != nil {
			return err
		}
	}
	return nil
}

func cleanLocalPath(rel string) string {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return "."
	}
	return filepath.Clean(rel)
}

func relativePath(base, file string) string {
	base = strings.TrimSuffix(strings.TrimSpace(base), "/")
	if base == "" || base == "." {
		return file
	}
	if strings.HasPrefix(file, base+"/") {
		return strings.TrimPrefix(file, base+"/")
	}
	return path.Base(file)
}

func copyOne(ctx context.Context, src Source, srcPath string, dst Source, dstPath string, opts TransferOptions, size int64) (int64, error) {
	switch source := src.(type) {
	case *S3:
		switch target := dst.(type) {
		case *S3:
			if source.sameBackend(target) {
				return source.serverSideCopy(ctx, srcPath, target, dstPath, opts, size)
			}
			return source.copyToS3(ctx, srcPath, target, dstPath, opts, size)
		case *Local:
			return source.downloadToLocal(ctx, srcPath, target, dstPath, opts)
		}
	case *Local:
		if target, ok := dst.(*S3); ok {
			return target.uploadFromLocal(ctx, source, srcPath, dstPath, opts, size)
		}
	}
	return streamCopy(ctx, src, srcPath, dst, dstPath)
}

func streamCopy(ctx context.Context, src Source, srcPath string, dst Source, dstPath string) (int64, error) {
	reader, err := src.Open(ctx, srcPath)
	if err != nil {
		return 0, err
	}
	defer reader.Close()
	writer, err := dst.Create(ctx, dstPath)
	if err != nil {
		return 0, err
	}
	written, copyErr := io.Copy(writer, reader)
	closeErr := writer.Close()
	if copyErr != nil {
		return written, copyErr
	}
	if closeErr != nil {
		return written, closeErr
	}
	return written, nil
}

func (s *S3) transferClient(opts TransferOptions) (*transfermanager.Client, error) {
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	return transfermanager.New(client, func(o *transfermanager.Options) {
		o.PartSizeBytes = opts.PartSize
		o.Concurrency = opts.PartConcurrency
		o.GetObjectType = tmtypes.GetObjectRanges
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	}), nil
}

func (s *S3) uploadFromLocal(ctx context.Context, local *Local, srcPath, dstPath string, opts TransferOptions, size int64) (int64, error) {
	opts = opts.normalized(size)
	bucket, key, ok := s.split(dstPath)
	if !ok || key == "" {
		return 0, fmt.Errorf("%s: object path is required", s.name)
	}
	file, err := os.Open(local.resolve(srcPath))
	if err != nil {
		return 0, err
	}
	defer file.Close()
	client, err := s.transferClient(opts)
	if err != nil {
		return 0, err
	}
	if _, err := client.UploadObject(ctx, &transfermanager.UploadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   file,
	}); err != nil {
		return 0, fmt.Errorf("%s: %w", s.name, err)
	}
	return size, nil
}

func (s *S3) downloadToLocal(ctx context.Context, srcPath string, local *Local, dstPath string, opts TransferOptions) (int64, error) {
	opts = opts.normalized(0)
	bucket, key, ok := s.split(srcPath)
	if !ok || key == "" {
		return 0, fmt.Errorf("%s: object path is required", s.name)
	}
	target := local.resolve(dstPath)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".hop-download-*")
	if err != nil {
		return 0, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	client, err := s.transferClient(opts)
	if err != nil {
		tmp.Close()
		return 0, err
	}
	out, err := client.DownloadObject(ctx, &transfermanager.DownloadObjectInput{
		Bucket:   aws.String(bucket),
		Key:      aws.String(key),
		WriterAt: tmp,
	})
	if err != nil {
		tmp.Close()
		return 0, fmt.Errorf("%s: %w", s.name, err)
	}
	size := aws.ToInt64(out.ContentLength)
	if size > 0 {
		if err := tmp.Truncate(size); err != nil {
			tmp.Close()
			return 0, err
		}
	} else if info, statErr := tmp.Stat(); statErr == nil {
		size = info.Size()
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return 0, err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return 0, err
	}
	return size, nil
}

func (s *S3) copyToS3(ctx context.Context, srcPath string, dst *S3, dstPath string, opts TransferOptions, size int64) (int64, error) {
	opts = opts.normalized(size)
	srcBucket, srcKey, ok := s.split(srcPath)
	if !ok || srcKey == "" {
		return 0, fmt.Errorf("%s: object path is required", s.name)
	}
	dstBucket, dstKey, ok := dst.split(dstPath)
	if !ok || dstKey == "" {
		return 0, fmt.Errorf("%s: object path is required", dst.name)
	}
	tmp, err := os.CreateTemp("", "hop-s3-copy-*")
	if err != nil {
		return 0, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	defer tmp.Close()

	srcClient, err := s.transferClient(opts)
	if err != nil {
		return 0, err
	}
	out, err := srcClient.DownloadObject(ctx, &transfermanager.DownloadObjectInput{
		Bucket:   aws.String(srcBucket),
		Key:      aws.String(srcKey),
		WriterAt: tmp,
	})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", s.name, err)
	}
	size = aws.ToInt64(out.ContentLength)
	if size > 0 {
		if err := tmp.Truncate(size); err != nil {
			return 0, err
		}
	} else if info, statErr := tmp.Stat(); statErr == nil {
		size = info.Size()
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	dstClient, err := dst.transferClient(opts)
	if err != nil {
		return 0, err
	}
	if _, err := dstClient.UploadObject(ctx, &transfermanager.UploadObjectInput{
		Bucket: aws.String(dstBucket),
		Key:    aws.String(dstKey),
		Body:   tmp,
	}); err != nil {
		return 0, fmt.Errorf("%s: %w", dst.name, err)
	}
	return size, nil
}

func (s *S3) serverSideCopy(ctx context.Context, srcPath string, dst *S3, dstPath string, opts TransferOptions, size int64) (int64, error) {
	srcBucket, srcKey, ok := s.split(srcPath)
	if !ok || srcKey == "" {
		return 0, fmt.Errorf("%s: object path is required", s.name)
	}
	dstBucket, dstKey, ok := dst.split(dstPath)
	if !ok || dstKey == "" {
		return 0, fmt.Errorf("%s: object path is required", dst.name)
	}
	if size <= 0 {
		var err error
		size, err = s.headSize(ctx, srcBucket, srcKey)
		if err != nil {
			return 0, err
		}
	}
	client, err := dst.getClient()
	if err != nil {
		return 0, err
	}
	if size <= maxCopyObjectSize {
		if _, err := client.CopyObject(ctx, &s3.CopyObjectInput{
			Bucket:     aws.String(dstBucket),
			Key:        aws.String(dstKey),
			CopySource: aws.String(copySource(srcBucket, srcKey)),
		}); err != nil {
			return 0, fmt.Errorf("%s: %w", dst.name, err)
		}
		return size, nil
	}
	return dst.multipartCopy(ctx, client, srcBucket, srcKey, dstBucket, dstKey, size, opts)
}

func (s *S3) multipartCopy(ctx context.Context, client *s3.Client, srcBucket, srcKey, dstBucket, dstKey string, size int64, opts TransferOptions) (int64, error) {
	opts = opts.normalized(size)
	create, err := client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket: aws.String(dstBucket),
		Key:    aws.String(dstKey),
	})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", s.name, err)
	}
	uploadID := aws.ToString(create.UploadId)
	if uploadID == "" {
		return 0, fmt.Errorf("%s: empty multipart upload id", s.name)
	}

	parts := partRanges(size, opts.PartSize)
	completed := make([]s3types.CompletedPart, len(parts))
	err = runParts(ctx, len(parts), opts.PartConcurrency, func(ctx context.Context, index int) error {
		part := parts[index]
		out, err := client.UploadPartCopy(ctx, &s3.UploadPartCopyInput{
			Bucket:          aws.String(dstBucket),
			Key:             aws.String(dstKey),
			UploadId:        aws.String(uploadID),
			PartNumber:      aws.Int32(int32(index + 1)),
			CopySource:      aws.String(copySource(srcBucket, srcKey)),
			CopySourceRange: aws.String(fmt.Sprintf("bytes=%d-%d", part.start, part.end)),
		})
		if err != nil {
			return err
		}
		etag := ""
		if out.CopyPartResult != nil {
			etag = aws.ToString(out.CopyPartResult.ETag)
		}
		completed[index] = s3types.CompletedPart{
			ETag:       aws.String(etag),
			PartNumber: aws.Int32(int32(index + 1)),
		}
		return nil
	})
	if err != nil {
		_, _ = client.AbortMultipartUpload(context.Background(), &s3.AbortMultipartUploadInput{
			Bucket:   aws.String(dstBucket),
			Key:      aws.String(dstKey),
			UploadId: aws.String(uploadID),
		})
		return 0, fmt.Errorf("%s: %w", s.name, err)
	}
	if _, err := client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket:   aws.String(dstBucket),
		Key:      aws.String(dstKey),
		UploadId: aws.String(uploadID),
		MultipartUpload: &s3types.CompletedMultipartUpload{
			Parts: completed,
		},
	}); err != nil {
		return 0, fmt.Errorf("%s: %w", s.name, err)
	}
	return size, nil
}

func runParts(ctx context.Context, count, concurrency int, fn func(context.Context, int) error) error {
	if count <= 0 {
		return nil
	}
	if concurrency <= 0 {
		concurrency = 1
	}
	if concurrency > count {
		concurrency = count
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				if err := fn(ctx, index); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
						cancel()
					}
					mu.Unlock()
					return
				}
			}
		}()
	}

send:
	for index := 0; index < count; index++ {
		select {
		case jobs <- index:
		case <-ctx.Done():
			break send
		}
	}
	close(jobs)
	wg.Wait()
	return firstErr
}
