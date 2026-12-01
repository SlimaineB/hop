package config

import "testing"

func TestEnvironmentDefaults(t *testing.T) {
	cfg := Default()
	want := []string{"dev", "uat", "prod"}
	got := cfg.Kube.EnvironmentList()
	if len(got) != len(want) {
		t.Fatalf("environments = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("environments = %v, want %v", got, want)
		}
	}
}

func TestInferEnvUAT(t *testing.T) {
	if got := InferEnv("uat-cluster"); got != "uat" {
		t.Fatalf("InferEnv = %q, want uat", got)
	}
}

func TestInferEnvSlashProfile(t *testing.T) {
	cases := map[string]string{
		"acme/prod":         "prod",
		"acme/dev/api":      "dev",
		"acme/team/staging": "staging",
		"acme/team/preprod": "preprod",
		"acme/sandbox":      "sandbox",
		"acme/shared":       "",
	}
	for name, want := range cases {
		if got := InferEnv(name); got != want {
			t.Fatalf("InferEnv(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestEnvironmentNormalization(t *testing.T) {
	cfg := Default()
	cfg.Kube.Environments = []string{" DEV ", "dev", "UAT", "", "prod"}
	cfg.Normalize()
	got := cfg.Kube.EnvironmentList()
	want := []string{"DEV", "UAT", "prod"}
	if len(got) != len(want) {
		t.Fatalf("environments = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("environments = %v, want %v", got, want)
		}
	}
	if !cfg.Kube.HasEnvironment("uat") {
		t.Fatal("HasEnvironment should be case-insensitive")
	}
}
