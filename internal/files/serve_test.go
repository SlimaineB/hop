package files

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTTPHandlerListsAndStreams(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a b.txt"), []byte("space"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "nested.txt"), []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}

	handler := NewHTTPHandler(NewLocal("test", dir), "")
	index := httptest.NewRecorder()
	handler.ServeHTTP(index, httptest.NewRequest(http.MethodGet, "/", nil))
	if index.Code != http.StatusOK {
		t.Fatalf("index status = %d", index.Code)
	}
	body := index.Body.String()
	for _, want := range []string{"hello.txt", "sub/", "a%20b.txt"} {
		if !strings.Contains(body, want) {
			t.Fatalf("index missing %q: %s", want, body)
		}
	}

	file := httptest.NewRecorder()
	handler.ServeHTTP(file, httptest.NewRequest(http.MethodGet, "/hello.txt", nil))
	if file.Code != http.StatusOK || file.Body.String() != "hello" {
		t.Fatalf("file = %d %q", file.Code, file.Body.String())
	}

	sub := httptest.NewRecorder()
	handler.ServeHTTP(sub, httptest.NewRequest(http.MethodGet, "/sub/", nil))
	if !strings.Contains(sub.Body.String(), "nested.txt") {
		t.Fatalf("sub index = %s", sub.Body.String())
	}

	traversal := httptest.NewRecorder()
	handler.ServeHTTP(traversal, httptest.NewRequest(http.MethodGet, "/../etc/passwd", nil))
	if traversal.Code != http.StatusNotFound {
		t.Fatalf("traversal status = %d", traversal.Code)
	}

	head := httptest.NewRecorder()
	handler.ServeHTTP(head, httptest.NewRequest(http.MethodHead, "/hello.txt", nil))
	if head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Fatalf("head = %d %q", head.Code, head.Body.String())
	}
	if head.Header().Get("Content-Length") != "5" {
		t.Fatalf("content-length = %q", head.Header().Get("Content-Length"))
	}
}
