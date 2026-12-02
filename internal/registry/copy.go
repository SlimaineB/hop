package registry

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/crane"
	"github.com/google/go-containerregistry/pkg/name"

	"github.com/SlimaineB/hop/internal/config"
)

// RegistryInfo describes a configured registry for the copy destination picker.
type RegistryInfo struct {
	Name string `json:"name"`
	Host string `json:"host"`
	Type string `json:"type,omitempty"`
}

// CopyResult describes a completed image copy.
type CopyResult struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Digest      string `json:"digest,omitempty"`
}

// Registries returns the configured registries in a stable order.
func (s *Service) Registries() []RegistryInfo {
	if s == nil {
		return nil
	}
	out := make([]RegistryInfo, 0, len(s.registries))
	for host, entry := range s.registries {
		name := strings.TrimSpace(entry.Name)
		if name == "" {
			name = host
		}
		out = append(out, RegistryInfo{Name: name, Host: host, Type: entry.Type})
	}
	sort.Slice(out, func(i, j int) bool {
		left, right := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if left == right {
			return out[i].Host < out[j].Host
		}
		return left < right
	})
	return out
}

// Copy copies an image or index from one registry to another.
func (s *Service) Copy(ctx context.Context, source, destination string) (CopyResult, error) {
	source = strings.TrimSpace(source)
	destination = strings.TrimSpace(destination)
	if source == "" || destination == "" {
		return CopyResult{}, errors.New("source and destination are required")
	}
	srcRef, err := name.ParseReference(source)
	if err != nil {
		return CopyResult{}, fmt.Errorf("parse source: %w", err)
	}
	dstRef, err := name.ParseReference(destination)
	if err != nil {
		return CopyResult{}, fmt.Errorf("parse destination: %w", err)
	}
	if _, ok := dstRef.(name.Tag); !ok {
		return CopyResult{}, errors.New("destination must include a tag")
	}
	if srcRef.Name() == dstRef.Name() {
		return CopyResult{}, errors.New("source and destination are the same image")
	}
	keychain := &copyKeychain{service: s, ctx: ctx, cache: map[string]authn.Authenticator{}}
	options := []crane.Option{
		crane.WithContext(ctx),
		crane.WithAuthFromKeychain(keychain),
	}
	if err := crane.Copy(srcRef.Name(), dstRef.Name(), options...); err != nil {
		return CopyResult{}, fmt.Errorf("copy image: %w", err)
	}
	result := CopyResult{Source: srcRef.Name(), Destination: dstRef.Name()}
	if digest, err := crane.Digest(dstRef.Name(), options...); err == nil {
		result.Digest = digest
	}
	return result, nil
}

type copyKeychain struct {
	service *Service
	ctx     context.Context

	mu    sync.Mutex
	cache map[string]authn.Authenticator
}

func (k *copyKeychain) Resolve(target authn.Resource) (authn.Authenticator, error) {
	host := normalizeHost(target.RegistryStr())
	k.mu.Lock()
	if auth, ok := k.cache[host]; ok {
		k.mu.Unlock()
		return auth, nil
	}
	k.mu.Unlock()

	entry, ok := k.service.registryConfig(host)
	if !ok {
		return authn.Anonymous, nil
	}
	username, token, err := credentials(k.ctx, entry)
	if err != nil {
		return nil, err
	}
	var auth authn.Authenticator = authn.Anonymous
	if token != "" {
		auth = &authn.Basic{Username: username, Password: token}
	}
	k.mu.Lock()
	k.cache[host] = auth
	k.mu.Unlock()
	return auth, nil
}

func (s *Service) registryConfig(host string) (config.RegistryConfig, bool) {
	host = normalizeHost(host)
	if entry, ok := s.registries[host]; ok {
		return entry, true
	}
	switch host {
	case "index.docker.io", "registry-1.docker.io":
		if entry, ok := s.registries["docker.io"]; ok {
			return entry, true
		}
	case "docker.io":
		for _, alias := range []string{"index.docker.io", "registry-1.docker.io"} {
			if entry, ok := s.registries[alias]; ok {
				return entry, true
			}
		}
	}
	return config.RegistryConfig{}, false
}
