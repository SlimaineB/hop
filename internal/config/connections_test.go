package config

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeConnectionInheritedByServer(t *testing.T) {
	cfg := Config{
		Connections: []ConnectionConfig{{
			Name:         "prod-ssh",
			Host:         "10.0.0.10",
			User:         "deploy",
			Port:         2222,
			IdentityFile: "~/.ssh/prod",
			PasswordEnv:  "PROD_SSH_PASSWORD",
		}, {
			Name: "prod-ssh",
			Host: "duplicate",
		}},
		Servers: []ServerConfig{{
			Name:       "api-01",
			Connection: "prod-ssh",
		}},
	}
	cfg.Normalize()
	if len(cfg.Connections) != 1 {
		t.Fatalf("connections = %d, want 1", len(cfg.Connections))
	}
	connection := cfg.Connections[0]
	if connection.Type != "ssh" || connection.PasswordEnv != "PROD_SSH_PASSWORD" {
		t.Fatalf("connection = %+v", connection)
	}
	server := cfg.Servers[0]
	if server.Host != "10.0.0.10" || server.User != "deploy" || server.Port != 2222 {
		t.Fatalf("server did not inherit connection: %+v", server)
	}
	if server.IdentityFile == "~/.ssh/prod" || server.IdentityFile == "" {
		t.Fatalf("identity_file not expanded: %q", server.IdentityFile)
	}
}

func TestAppCredentialResolvesSecretField(t *testing.T) {
	cred := AppCredentialConfig{Value: `{"username":"deploy","password":"s3cret"}`, Field: "password"}
	value, err := cred.Resolve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if value != "s3cret" {
		t.Fatalf("value = %q, want s3cret", value)
	}
}

func TestOptionSectionsIncludeConnectionsInTargets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	content := []byte("connections:\n  - name: prod-ssh\nservers:\n  - name: api-01\napps:\n  - name: checkout\n    server: prod-ssh\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	views, err := LoadOptionSections(path)
	if err != nil {
		t.Fatal(err)
	}
	var appSection *OptionSectionView
	for i := range views {
		if views[i].ID == "apps" {
			appSection = &views[i]
			break
		}
	}
	if appSection == nil {
		t.Fatal("apps section not found")
	}
	var options []string
	for _, field := range appSection.Fields {
		if field.Key == "server" {
			options = field.Options
		}
	}
	if len(options) != 2 || options[0] != "api-01" || options[1] != "prod-ssh" {
		t.Fatalf("server options = %+v", options)
	}
}
