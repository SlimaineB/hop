package config

import (
	"testing"
)

func TestNormalizeCloud(t *testing.T) {
	cloud := Cloud{Providers: []CloudProviderConfig{{
		Profile:      " prod ",
		Address:      "PUBLIC_IP",
		IncludeTags:  []string{" env=prod ", ""},
		ExcludeNames: []string{"*-old"},
	}}}
	normalizeCloud(&cloud)
	if cloud.Timeout.Get() <= 0 {
		t.Fatal("expected default timeout")
	}
	provider := cloud.Providers[0]
	if provider.Name != "prod" || provider.Type != "ec2" || provider.Address != "public_ip" {
		t.Fatalf("provider = %+v", provider)
	}
	if len(provider.States) != 1 || provider.States[0] != "running" {
		t.Fatalf("states = %+v", provider.States)
	}
	if !provider.AllowsName("prod-api") || provider.AllowsName("prod-old") {
		t.Fatalf("name filters = %+v", provider)
	}
	if !provider.AllowsTags(map[string]string{"env": "prod"}) || provider.AllowsTags(map[string]string{"env": "dev"}) {
		t.Fatalf("tag filters = %+v", provider)
	}
}

func TestSaveCloudProviderOption(t *testing.T) {
	dir := t.TempDir()
	path := dir
	if _, err := SaveOptionItem(path, "cloud_vms", map[string]any{
		"name":         "prod-ec2",
		"type":         "ec2",
		"profile":      "prod",
		"region":       "eu-west-3",
		"include_tags": []any{"env=prod"},
	}); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Cloud.Providers) != 1 || cfg.Cloud.Providers[0].Region != "eu-west-3" {
		t.Fatalf("providers = %+v", cfg.Cloud.Providers)
	}
}
