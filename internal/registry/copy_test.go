package registry

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/name"
	testregistry "github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/SlimaineB/hop/internal/config"
)

func TestCopyBetweenRegistries(t *testing.T) {
	srcServer := httptest.NewServer(testregistry.New())
	defer srcServer.Close()
	dstServer := httptest.NewServer(testregistry.New())
	defer dstServer.Close()
	srcHost := strings.TrimPrefix(srcServer.URL, "http://")
	dstHost := strings.TrimPrefix(dstServer.URL, "http://")

	image, err := random.Image(1024, 2)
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

	service := New(&config.Config{ContainerRegistries: []config.RegistryConfig{
		{Name: "source", Host: srcHost, Type: "registry"},
		{Name: "target", Host: dstHost, Type: "registry"},
	}})
	result, err := service.Copy(context.Background(), srcHost+"/team/app:v1", dstHost+"/mirror/app:copy")
	if err != nil {
		t.Fatal(err)
	}
	if result.Digest != wantDigest.String() {
		t.Fatalf("digest = %q, want %q", result.Digest, wantDigest)
	}
	if result.Source != srcRef.Name() || result.Destination != dstHost+"/mirror/app:copy" {
		t.Fatalf("result = %+v", result)
	}
	registries := service.Registries()
	if len(registries) != 2 || registries[0].Name != "source" || registries[1].Name != "target" {
		t.Fatalf("registries = %+v", registries)
	}
}

func TestCopyRejectsSameReference(t *testing.T) {
	service := New(&config.Config{})
	_, err := service.Copy(context.Background(), "ghcr.io/team/app:v1", "ghcr.io/team/app:v1")
	if err == nil || !strings.Contains(err.Error(), "same image") {
		t.Fatalf("err = %v", err)
	}
}

func TestCopyRejectsDestinationDigest(t *testing.T) {
	service := New(&config.Config{})
	digest := "sha256:" + strings.Repeat("a", 64)
	_, err := service.Copy(context.Background(), "ghcr.io/team/app:v1", "ghcr.io/team/app@"+digest)
	if err == nil || !strings.Contains(err.Error(), "must include a tag") {
		t.Fatalf("err = %v", err)
	}
}
