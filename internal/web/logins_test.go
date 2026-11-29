package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoginProvidersAPI(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("login:\n  services: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server, err := New(&fakeBackend{}, Options{ConfigPath: path})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	get := func() loginsView {
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/config/logins", nil))
		if response.Code != http.StatusOK {
			t.Fatalf("GET status = %d, body=%s", response.Code, response.Body.String())
		}
		var view loginsView
		if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
			t.Fatal(err)
		}
		return view
	}

	view := get()
	if len(view.Services) < len(loginNames()) {
		t.Fatalf("builtins missing: %+v", view.Services)
	}

	body := `{"name":"gitlab","title":"GitLab","command":"glab auth login"}`
	request := httptest.NewRequest(http.MethodPost, "/api/config/logins", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("POST status = %d, body=%s", response.Code, response.Body.String())
	}
	var after loginsView
	if err := json.NewDecoder(response.Body).Decode(&after); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, service := range after.Services {
		if service.Name == "gitlab" && service.Source == "config" {
			found = true
		}
	}
	if !found {
		t.Fatalf("gitlab not added: %+v", after.Services)
	}

	request = httptest.NewRequest(http.MethodDelete, "/api/config/logins?name=gitlab", nil)
	response = httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d, body=%s", response.Code, response.Body.String())
	}
	for _, service := range get().Services {
		if service.Name == "gitlab" && service.Source == "config" {
			t.Fatalf("gitlab not removed: %+v", service)
		}
	}
}

func loginNames() []string {
	return []string{"aws", "az", "docker", "gcloud", "gh", "vault"}
}
