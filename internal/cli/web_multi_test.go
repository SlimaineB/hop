package cli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func TestHopContextMuxCreatesContext(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(configPath, []byte("ui:\n  theme: dark\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	set, err := config.LoadContexts(configPath)
	if err != nil {
		t.Fatal(err)
	}
	mux := newHopContextMux(&App{contextName: "default"}, set)
	defer mux.Close()

	request := func(name string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, hopContextCreatePath, strings.NewReader(`{"name":"`+name+`"}`))
		req.Host = "hop.local"
		req.Header.Set("Origin", "http://hop.local")
		resp := httptest.NewRecorder()
		mux.ServeHTTP(resp, req)
		return resp
	}

	resp := request("lab")
	if resp.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", resp.Code, resp.Body.String())
	}
	var cookie *http.Cookie
	for _, item := range resp.Result().Cookies() {
		if item.Name == hopContextCookie {
			cookie = item
		}
	}
	if cookie == nil || cookie.Value != "lab" {
		t.Fatalf("context cookie = %+v", cookie)
	}
	reloaded, err := config.LoadContexts(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.Find("lab"); !ok {
		t.Fatalf("context lab was not created: %v", reloaded.Names())
	}

	if resp := request("lab"); resp.Code != http.StatusBadRequest {
		t.Fatalf("duplicate status = %d, body = %s", resp.Code, resp.Body.String())
	}
}
