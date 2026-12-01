package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImportFilters(t *testing.T) {
	ssh := SSHImport{Include: []string{"prod-*", "web01"}, Exclude: []string{"prod-old"}}
	if !ssh.Allows("prod-api") || !ssh.Allows("WEB01") {
		t.Fatalf("expected included hosts: %+v", ssh)
	}
	if ssh.Allows("prod-old") || ssh.Allows("dev-api") || ssh.Allows("web02") {
		t.Fatalf("expected filtered hosts: %+v", ssh)
	}
	disabled := false
	ssh.Enabled = &disabled
	if ssh.Allows("prod-api") {
		t.Fatal("disabled SSH import should allow nothing")
	}

	aws := AWSImport{IncludeProfiles: []string{"prod-*"}, ExcludeProfiles: []string{"prod-legacy"}}
	if !aws.AllowsProfile("prod-admin") || aws.AllowsProfile("prod-legacy") || aws.AllowsProfile("dev") {
		t.Fatalf("unexpected AWS profile filter result: %+v", aws)
	}
}

func TestSaveImportSelection(t *testing.T) {
	dir := t.TempDir()
	if _, err := SaveImportSelection(dir, []string{"web01", "prod-api"}, []string{"prod"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "imports.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("empty imports.yaml")
	}
	cfg, _, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Imports.SSH.Include) != 2 || !cfg.Imports.SSH.Allows("web01") || cfg.Imports.SSH.Allows("dev01") {
		t.Fatalf("ssh imports = %+v", cfg.Imports.SSH)
	}
	if len(cfg.Imports.AWS.IncludeProfiles) != 1 || !cfg.Imports.AWS.AllowsProfile("prod") || cfg.Imports.AWS.AllowsProfile("dev") {
		t.Fatalf("aws imports = %+v", cfg.Imports.AWS)
	}

	if _, err := SaveImportSelection(dir, nil, nil); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Imports.SSH.Allows("web01") || cfg.Imports.AWS.AllowsProfile("prod") {
		t.Fatalf("empty selection should disable imports: %+v", cfg.Imports)
	}
}
