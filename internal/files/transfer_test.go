package files

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeS3 struct {
	mu         sync.Mutex
	objects    map[string][]byte
	uploads    map[string]map[int][]byte
	nextUpload int
}

func newFakeS3Server(t *testing.T) (*fakeS3, *httptest.Server) {
	t.Helper()
	fake := &fakeS3{
		objects: map[string][]byte{},
		uploads: map[string]map[int][]byte{},
	}
	server := httptest.NewServer(http.HandlerFunc(fake.handle))
	t.Cleanup(server.Close)
	return fake, server
}

func (f *fakeS3) setObject(bucket, key string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects[bucket+"/"+key] = append([]byte(nil), data...)
}

func (f *fakeS3) object(bucket, key string) ([]byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, ok := f.objects[bucket+"/"+key]
	return append([]byte(nil), data...), ok
}

func (f *fakeS3) handle(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/")
	if trimmed == "" {
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><ListAllMyBucketsResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Buckets></Buckets></ListAllMyBucketsResult>`)
		return
	}
	bucket, key, _ := strings.Cut(trimmed, "/")
	query := r.URL.Query()

	switch r.Method {
	case http.MethodHead:
		f.head(w, bucket, key)
	case http.MethodGet:
		if key == "" || query.Has("list-type") {
			f.list(w, bucket, query)
			return
		}
		f.get(w, r, bucket, key)
	case http.MethodPut:
		if source := r.Header.Get("X-Amz-Copy-Source"); source != "" {
			f.copy(w, r, bucket, key, source, query)
			return
		}
		if part := query.Get("partNumber"); part != "" {
			f.putPart(w, r, query.Get("uploadId"), part)
			return
		}
		body, _ := io.ReadAll(r.Body)
		f.setObject(bucket, key, body)
		w.Header().Set("ETag", `"put"`)
		w.WriteHeader(http.StatusOK)
	case http.MethodPost:
		if query.Has("delete") {
			f.deleteObjects(w, r, bucket)
			return
		}
		if query.Has("uploads") {
			f.createUpload(w, bucket, key)
			return
		}
		if id := query.Get("uploadId"); id != "" {
			f.completeUpload(w, r, bucket, key, id)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
	case http.MethodDelete:
		if id := query.Get("uploadId"); id != "" {
			f.mu.Lock()
			delete(f.uploads, id)
			f.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		f.mu.Lock()
		delete(f.objects, bucket+"/"+key)
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (f *fakeS3) head(w http.ResponseWriter, bucket, key string) {
	data, ok := f.object(bucket, key)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Accept-Ranges", "bytes")
	w.WriteHeader(http.StatusOK)
}

func (f *fakeS3) get(w http.ResponseWriter, r *http.Request, bucket, key string) {
	data, ok := f.object(bucket, key)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if value := r.Header.Get("Range"); value != "" {
		start, end, ok := parseByteRange(value, int64(len(data)))
		if !ok {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
		w.Header().Set("Accept-Ranges", "bytes")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(data[start : end+1])
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Accept-Ranges", "bytes")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (f *fakeS3) list(w http.ResponseWriter, bucket string, query url.Values) {
	prefix := query.Get("prefix")
	delimiter := query.Get("delimiter")
	var contents strings.Builder
	var prefixes strings.Builder
	seen := map[string]bool{}

	f.mu.Lock()
	keys := make([]string, 0, len(f.objects))
	for name := range f.objects {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		b, key, _ := strings.Cut(name, "/")
		if b != bucket || !strings.HasPrefix(key, prefix) {
			continue
		}
		rest := key[len(prefix):]
		if delimiter != "" && strings.Contains(rest, delimiter) {
			common := prefix + rest[:strings.Index(rest, delimiter)+1]
			if !seen[common] {
				seen[common] = true
				fmt.Fprintf(&prefixes, "<CommonPrefixes><Prefix>%s</Prefix></CommonPrefixes>", common)
			}
			continue
		}
		fmt.Fprintf(&contents, "<Contents><Key>%s</Key><Size>%d</Size><LastModified>2024-01-02T03:04:05.000Z</LastModified><ETag>\"x\"</ETag><StorageClass>STANDARD</StorageClass></Contents>", key, len(f.objects[name]))
	}
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/xml")
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>%s</Name><Prefix>%s</Prefix><Delimiter>%s</Delimiter><IsTruncated>false</IsTruncated>%s%s</ListBucketResult>`,
		bucket, prefix, delimiter, prefixes.String(), contents.String())
}

func (f *fakeS3) deleteObjects(w http.ResponseWriter, r *http.Request, bucket string) {
	var payload struct {
		Objects []struct {
			Key string `xml:"Key"`
		} `xml:"Object"`
	}
	_ = xml.NewDecoder(r.Body).Decode(&payload)
	f.mu.Lock()
	for _, object := range payload.Objects {
		delete(f.objects, bucket+"/"+object.Key)
	}
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/xml")
	fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?><DeleteResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"></DeleteResult>`)
}

func (f *fakeS3) putPart(w http.ResponseWriter, r *http.Request, uploadID, part string) {
	number, _ := strconv.Atoi(part)
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	parts := f.uploads[uploadID]
	if parts != nil {
		parts[number] = body
	}
	f.mu.Unlock()
	if parts == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("ETag", fmt.Sprintf("\"part-%d\"", number))
	w.WriteHeader(http.StatusOK)
}

func (f *fakeS3) createUpload(w http.ResponseWriter, bucket, key string) {
	f.mu.Lock()
	f.nextUpload++
	id := fmt.Sprintf("upload-%d", f.nextUpload)
	f.uploads[id] = map[int][]byte{}
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/xml")
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><InitiateMultipartUploadResult><Bucket>%s</Bucket><Key>%s</Key><UploadId>%s</UploadId></InitiateMultipartUploadResult>`, bucket, key, id)
}

func (f *fakeS3) completeUpload(w http.ResponseWriter, r *http.Request, bucket, key, uploadID string) {
	var payload struct {
		Parts []struct {
			ETag       string `xml:"ETag"`
			PartNumber int    `xml:"PartNumber"`
		} `xml:"Part"`
	}
	_ = xml.NewDecoder(r.Body).Decode(&payload)

	f.mu.Lock()
	parts := f.uploads[uploadID]
	numbers := make([]int, 0, len(parts))
	for number := range parts {
		numbers = append(numbers, number)
	}
	sort.Ints(numbers)
	var data []byte
	for _, number := range numbers {
		data = append(data, parts[number]...)
	}
	delete(f.uploads, uploadID)
	f.objects[bucket+"/"+key] = data
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/xml")
	fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><CompleteMultipartUploadResult><Bucket>%s</Bucket><Key>%s</Key><ETag>"complete"</ETag></CompleteMultipartUploadResult>`, bucket, key)
}

func (f *fakeS3) copy(w http.ResponseWriter, r *http.Request, dstBucket, dstKey, copySource string, query url.Values) {
	decoded, _ := url.PathUnescape(copySource)
	srcBucket, srcKey, _ := strings.Cut(strings.TrimPrefix(decoded, "/"), "/")
	data, ok := f.object(srcBucket, srcKey)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if part := query.Get("partNumber"); part != "" {
		start, end, ok := parseByteRange(r.Header.Get("X-Amz-Copy-Source-Range"), int64(len(data)))
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		number, _ := strconv.Atoi(part)
		f.mu.Lock()
		if parts := f.uploads[query.Get("uploadId")]; parts != nil {
			parts[number] = append([]byte(nil), data[start:end+1]...)
		}
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprintf(w, `<CopyPartResult><ETag>"part-%d"</ETag><LastModified>2024-01-02T03:04:05.000Z</LastModified></CopyPartResult>`, number)
		return
	}
	f.setObject(dstBucket, dstKey, data)
	w.Header().Set("Content-Type", "application/xml")
	fmt.Fprint(w, `<CopyObjectResult><ETag>"copy"</ETag><LastModified>2024-01-02T03:04:05.000Z</LastModified></CopyObjectResult>`)
}

func parseByteRange(value string, size int64) (int64, int64, bool) {
	value = strings.TrimSpace(strings.TrimPrefix(value, "bytes="))
	if value == "" || size <= 0 {
		return 0, 0, false
	}
	startText, endText, ok := strings.Cut(value, "-")
	if !ok {
		return 0, 0, false
	}
	start, err := strconv.ParseInt(startText, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	end := size - 1
	if endText != "" {
		end, err = strconv.ParseInt(endText, 10, 64)
		if err != nil {
			return 0, 0, false
		}
	}
	if start < 0 || start >= size || end < start {
		return 0, 0, false
	}
	if end >= size {
		end = size - 1
	}
	return start, end, true
}

func testTransferService(t *testing.T, sources ...Source) *Service {
	t.Helper()
	service := &Service{
		byName:  map[string]Source{},
		timeout: 10 * time.Second,
	}
	for _, source := range sources {
		service.AddSource(source)
	}
	return service
}

func TestPartRangesAndOptions(t *testing.T) {
	parts := partRanges(11, 4)
	if len(parts) != 3 {
		t.Fatalf("parts = %+v", parts)
	}
	want := []partRange{{0, 3}, {4, 7}, {8, 10}}
	for i, part := range parts {
		if part != want[i] {
			t.Fatalf("part %d = %+v, want %+v", i, part, want[i])
		}
	}

	opts := TransferOptions{PartSize: 1, PartConcurrency: 0, Concurrency: 0}.normalized(0)
	if opts.PartSize != minPartSize || opts.PartConcurrency != defaultPartConcurrency || opts.Concurrency != defaultConcurrency {
		t.Fatalf("normalized = %+v", opts)
	}

	huge := TransferOptions{PartSize: minPartSize}.normalized(int64(maxUploadParts+1) * minPartSize)
	if huge.PartSize <= minPartSize {
		t.Fatalf("huge part size = %d", huge.PartSize)
	}
}

func TestS3UploadAndDownloadMultipart(t *testing.T) {
	fake, server := newFakeS3Server(t)
	source := newTestS3Source(t, server.URL)
	source.name = "test"
	local := NewLocal("local", t.TempDir())

	data := bytes.Repeat([]byte("0123456789abcdef"), (12<<20)/16)
	sourceFile := filepath.Join(local.root, "big.bin")
	if err := os.WriteFile(sourceFile, data, 0o644); err != nil {
		t.Fatal(err)
	}

	service := testTransferService(t, source, local)
	opts := TransferOptions{PartSize: 5 << 20, PartConcurrency: 4}

	result, err := service.CopyWithOptions(context.Background(), "local:"+sourceFile, "test:b1/big.bin", opts)
	if err != nil {
		t.Fatal(err)
	}
	if result.Objects != 1 || result.Bytes != int64(len(data)) {
		t.Fatalf("result = %+v", result)
	}
	uploaded, ok := fake.object("b1", "big.bin")
	if !ok || !bytes.Equal(uploaded, data) {
		t.Fatalf("uploaded object mismatch: ok=%v len=%d", ok, len(uploaded))
	}

	downloadedFile := filepath.Join(local.root, "down.bin")
	result, err = service.CopyWithOptions(context.Background(), "test:b1/big.bin", "local:"+downloadedFile, opts)
	if err != nil {
		t.Fatal(err)
	}
	if result.Bytes != int64(len(data)) {
		t.Fatalf("download result = %+v", result)
	}
	downloaded, err := os.ReadFile(downloadedFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(downloaded, data) {
		t.Fatalf("downloaded object mismatch: len=%d", len(downloaded))
	}
}

func TestS3ServerSideCopy(t *testing.T) {
	fake, server := newFakeS3Server(t)
	data := bytes.Repeat([]byte("server-side-copy-"), (12<<20)/16)
	fake.setObject("b1", "src.bin", data)
	fake.setObject("b1", "small.bin", []byte("small"))

	src := newTestS3Source(t, server.URL)
	src.name = "src"
	dst := newTestS3Source(t, server.URL)
	dst.name = "dst"
	service := testTransferService(t, src, dst)
	opts := TransferOptions{PartSize: 5 << 20, PartConcurrency: 4}

	oldLimit := maxCopyObjectSize
	maxCopyObjectSize = 1 << 20
	t.Cleanup(func() { maxCopyObjectSize = oldLimit })

	result, err := service.CopyWithOptions(context.Background(), "src:b1/src.bin", "dst:b1/dst.bin", opts)
	if err != nil {
		t.Fatal(err)
	}
	if result.Bytes != int64(len(data)) {
		t.Fatalf("result = %+v", result)
	}
	copied, ok := fake.object("b1", "dst.bin")
	if !ok || !bytes.Equal(copied, data) {
		t.Fatalf("multipart copy mismatch: ok=%v len=%d", ok, len(copied))
	}

	maxCopyObjectSize = oldLimit
	if _, err := service.CopyWithOptions(context.Background(), "src:b1/small.bin", "dst:b1/small-copy.bin", opts); err != nil {
		t.Fatal(err)
	}
	copied, ok = fake.object("b1", "small-copy.bin")
	if !ok || string(copied) != "small" {
		t.Fatalf("small copy = %q ok=%v", copied, ok)
	}
}

func TestS3DeleteObjectAndPrefix(t *testing.T) {
	fake, server := newFakeS3Server(t)
	fake.setObject("b1", "file.txt", []byte("file"))
	fake.setObject("b1", "tree/a.txt", []byte("a"))
	fake.setObject("b1", "tree/sub/b.txt", []byte("b"))

	source := newTestS3Source(t, server.URL)
	source.name = "test"
	service := testTransferService(t, source)

	if err := service.Delete(context.Background(), "test:b1/file.txt", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.object("b1", "file.txt"); ok {
		t.Fatal("file.txt still exists after delete")
	}

	if err := service.Delete(context.Background(), "test:b1/tree", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.object("b1", "tree/a.txt"); ok {
		t.Fatal("tree/a.txt still exists after recursive delete")
	}
	if _, ok := fake.object("b1", "tree/sub/b.txt"); ok {
		t.Fatal("tree/sub/b.txt still exists after recursive delete")
	}

	if err := service.Delete(context.Background(), "test:b1", true); err == nil {
		t.Fatal("deleting a bucket root should fail")
	}
}

func TestS3RecursiveCopy(t *testing.T) {
	fake, server := newFakeS3Server(t)
	fake.setObject("b1", "tree/a.txt", []byte("a"))
	fake.setObject("b1", "tree/sub/b.txt", []byte("b"))

	source := newTestS3Source(t, server.URL)
	source.name = "test"
	local := NewLocal("local", t.TempDir())
	service := testTransferService(t, source, local)
	opts := TransferOptions{PartSize: 5 << 20, PartConcurrency: 2, Concurrency: 4, Recursive: true}

	result, err := service.CopyWithOptions(context.Background(), "test:b1/tree", "local:out", opts)
	if err != nil {
		t.Fatal(err)
	}
	if result.Objects != 2 {
		t.Fatalf("result = %+v", result)
	}
	if data, err := os.ReadFile(filepath.Join(local.root, "out", "a.txt")); err != nil || string(data) != "a" {
		t.Fatalf("a.txt = %q err=%v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(local.root, "out", "sub", "b.txt")); err != nil || string(data) != "b" {
		t.Fatalf("b.txt = %q err=%v", data, err)
	}

	localTree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(localTree, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localTree, "one.txt"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localTree, "nested", "two.txt"), []byte("2"), 0o644); err != nil {
		t.Fatal(err)
	}
	uploadLocal := NewLocal("upload", localTree)
	uploadService := testTransferService(t, source, uploadLocal)
	if _, err := uploadService.CopyWithOptions(context.Background(), "upload:.", "test:b1/uploaded", opts); err != nil {
		t.Fatal(err)
	}
	if data, ok := fake.object("b1", "uploaded/one.txt"); !ok || string(data) != "1" {
		t.Fatalf("uploaded one = %q ok=%v", data, ok)
	}
	if data, ok := fake.object("b1", "uploaded/nested/two.txt"); !ok || string(data) != "2" {
		t.Fatalf("uploaded two = %q ok=%v", data, ok)
	}
}
