package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestMergeLoginsOverridesBuiltin(t *testing.T) {
	merged := MergeLogins([]LoginConfig{{Name: "AWS", Command: "aws sso login --profile prod", Title: "AWS prod"}})
	var aws LoginConfig
	found := false
	for _, service := range merged {
		if strings.EqualFold(service.Name, "aws") {
			aws = service
			found = true
		}
	}
	if !found || aws.Command != "aws sso login --profile prod" || aws.Title != "AWS prod" {
		t.Fatalf("aws override = %+v", aws)
	}
	if len(merged) < len(BuiltinLogins()) {
		t.Fatalf("merged = %+v", merged)
	}
}

func TestUpsertRemoveLogin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if _, err := UpsertLogin(path, LoginConfig{Name: "gitlab", Command: "glab auth login"}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Login.Services) != 1 || cfg.Login.Services[0].Command != "glab auth login" {
		t.Fatalf("services = %+v", cfg.Login.Services)
	}
	if _, err := UpsertLogin(path, LoginConfig{Name: "gitlab", Command: "glab auth login --host x"}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Login.Services) != 1 || cfg.Login.Services[0].Command != "glab auth login --host x" {
		t.Fatalf("updated services = %+v", cfg.Login.Services)
	}
	if _, err := RemoveLogin(path, "gitlab"); err != nil {
		t.Fatal(err)
	}
	cfg, _, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Login.Services) != 0 {
		t.Fatalf("services after remove = %+v", cfg.Login.Services)
	}
}
