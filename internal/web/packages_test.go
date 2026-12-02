package web

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	testregistry "github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/SlimaineB/hop/internal/config"
	containerregistry "github.com/SlimaineB/hop/internal/registry"
)

func TestPackagesCopyAPI(t *testing.T) {
	srcServer := httptest.NewServer(testregistry.New())
	defer srcServer.Close()
	dstServer := httptest.NewServer(testregistry.New())
	defer dstServer.Close()
	srcHost := strings.TrimPrefix(srcServer.URL, "http://")
	dstHost := strings.TrimPrefix(dstServer.URL, "http://")

	image, err := random.Image(512, 1)
	if err != nil {
		t.Fatal(err)
	}
	srcRef, err := name.ParseReference(srcHost + "/team/app:v1")
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(srcRef, image); err != nil {
		t.Fatal(err)
	}
	wantDigest, err := image.Digest()
	if err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{ContainerRegistries: []config.RegistryConfig{
		{Name: "source", Host: srcHost, Type: "registry"},
		{Name: "target", Host: dstHost, Type: "registry"},
	}}
	server, err := New(&fakeBackend{}, Options{Config: cfg, Packages: containerregistry.New(cfg)})
	if err != nil {
		t.Fatal(err)
	}

	list := httptest.NewRecorder()
	server.Handler().ServeHTTP(list, httptest.NewRequest(http.MethodGet, "/api/registries", nil))
	if list.Code != http.StatusOK {
		t.Fatalf("registries status = %d, body=%s", list.Code, list.Body.String())
	}
	for _, needle := range []string{srcHost, dstHost, `"source"`, `"target"`} {
		if !strings.Contains(list.Body.String(), needle) {
			t.Fatalf("registries body missing %q: %s", needle, list.Body.String())
		}
	}

	body := []byte(`{"source":"` + srcHost + `/team/app:v1","destination":"` + dstHost + `/mirror/app:copy"}`)
	request := httptest.NewRequest(http.MethodPost, "/api/packages/copy", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("copy status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), wantDigest.String()) {
		t.Fatalf("copy body missing digest %s: %s", wantDigest, recorder.Body.String())
	}
	dstRef, err := name.ParseReference(dstHost + "/mirror/app:copy")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := remote.Head(dstRef, remote.WithContext(context.Background())); err != nil {
		t.Fatalf("destination manifest: %v", err)
	}
}

func TestRegistriesPageIsSeparateFromPackages(t *testing.T) {
	cfg := &config.Config{ContainerRegistries: []config.RegistryConfig{{Name: "ghcr", Host: "ghcr.io", Type: "ghcr"}}}
	server, err := New(&fakeBackend{}, Options{Config: cfg, Packages: containerregistry.New(cfg)})
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/registries", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, needle := range []string{"Container registries", `data-page-config-add="container_registries"`, `data-sources="registries"`} {
		if !strings.Contains(body, needle) {
			t.Fatalf("body missing %q", needle)
		}
	}
	for _, needle := range []string{"packages_images", "package-copy-modal"} {
		if strings.Contains(body, needle) {
			t.Fatalf("registries page should not contain %q", needle)
		}
	}
}

func TestPackagesPageHasCopyModal(t *testing.T) {
	server, err := New(&fakeBackend{}, Options{Config: &config.Config{}})
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/packages", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", recorder.Code, recorder.Body.String())
	}
	for _, needle := range []string{"package-copy-modal", "package-copy-source", "package-copy-registry", "packages.css", "Copy image"} {
		if !strings.Contains(recorder.Body.String(), needle) {
			t.Fatalf("body missing %q", needle)
		}
	}
}
