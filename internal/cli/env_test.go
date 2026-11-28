package cli

import (
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func TestResolveEnvIsOptional(t *testing.T) {
	app := &App{}
	env, err := app.resolveEnv(config.Default(), "api")
	if err != nil {
		t.Fatal(err)
	}
	if env != "" {
		t.Fatalf("env = %q, want empty", env)
	}
}

func TestResolveEnvFromQuery(t *testing.T) {
	app := &App{}
	env, err := app.resolveEnv(config.Default(), "api env:uat")
	if err != nil {
		t.Fatal(err)
	}
	if env != "uat" {
		t.Fatalf("env = %q, want uat", env)
	}
}

func TestResolveEnvAllowsConfiguredEnv(t *testing.T) {
	app := &App{flags: runtimeFlags{env: "staging"}}
	cfg := config.Default()
	cfg.Kube.Environments = []string{"staging", "prod"}
	env, err := app.resolveEnv(cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	if env != "staging" {
		t.Fatalf("env = %q", env)
	}
}

func TestResolveEnvRejectsUnknownEnv(t *testing.T) {
	app := &App{flags: runtimeFlags{env: "qa"}}
	_, err := app.resolveEnv(config.Default(), "")
	if err == nil || !strings.Contains(err.Error(), "unknown environment") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveEnvFromSearchKeyword(t *testing.T) {
	app := &App{}
	env, err := app.resolveEnv(config.Default(), "api uat")
	if err != nil {
		t.Fatal(err)
	}
	if env != "uat" {
		t.Fatalf("env = %q, want uat", env)
	}
}

func TestResolveEnvFromMultipleSearchKeywords(t *testing.T) {
	app := &App{}
	env, err := app.resolveEnv(config.Default(), "api dev prod")
	if err != nil {
		t.Fatal(err)
	}
	if env != "dev,prod" {
		t.Fatalf("env = %q, want dev,prod", env)
	}
}
