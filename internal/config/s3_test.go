package config

import (
	"testing"
	"time"
)

func TestNormalizeS3(t *testing.T) {
	cfg := &Config{S3: S3Files{Sources: []S3SourceConfig{
		{Name: "aws", Profile: "prod"},
		{Profile: "prod"},
		{Name: "aws", Bucket: "artifacts", Prefix: "/logs/", Endpoint: "https://minio.example.com/"},
		{},
	}}}
	cfg.Normalize()
	if cfg.S3.Timeout.Get() != 8*time.Second {
		t.Fatalf("timeout = %s", cfg.S3.Timeout)
	}
	if len(cfg.S3.Sources) != 4 {
		t.Fatalf("sources = %+v", cfg.S3.Sources)
	}
	if cfg.S3.Sources[0].Name != "aws" || cfg.S3.Sources[0].Profile != "prod" {
		t.Fatalf("s3 source = %+v", cfg.S3.Sources[0])
	}
	if cfg.S3.Sources[1].Name != "prod" {
		t.Fatalf("profile name = %+v", cfg.S3.Sources[1])
	}
	if cfg.S3.Sources[2].Name != "aws-2" || cfg.S3.Sources[2].Bucket != "artifacts" || cfg.S3.Sources[2].Prefix != "logs" || cfg.S3.Sources[2].Endpoint != "https://minio.example.com" {
		t.Fatalf("duplicate source = %+v", cfg.S3.Sources[2])
	}
	if cfg.S3.Sources[3].Name != "s3" {
		t.Fatalf("default source = %+v", cfg.S3.Sources[3])
	}
}

func TestNormalizeS3LeavesEmptyForDiscovery(t *testing.T) {
	cfg := &Config{}
	cfg.Normalize()
	if len(cfg.S3.Sources) != 0 {
		t.Fatalf("sources = %+v", cfg.S3.Sources)
	}
	if cfg.S3.Timeout.Get() != 8*time.Second {
		t.Fatalf("timeout = %s", cfg.S3.Timeout)
	}
}

func TestNormalizeS3Env(t *testing.T) {
	cfg := &Config{S3: S3Files{Sources: []S3SourceConfig{
		{Name: "aws", Profile: "prod"},
		{Name: "slash", Profile: "acme/team/prod"},
		{Name: "manual", Profile: "acme/team/shared", Env: " STAGING "},
		{Name: "unknown", Profile: "acme/team/shared2"},
	}}}
	cfg.Normalize()

	want := []string{"prod", "prod", "staging", ""}
	for i, env := range want {
		if cfg.S3.Sources[i].Env != env {
			t.Fatalf("source %d env = %q, want %q", i, cfg.S3.Sources[i].Env, env)
		}
	}
}

func TestNormalizeS3Buckets(t *testing.T) {
	cfg := &Config{S3: S3Files{Sources: []S3SourceConfig{
		{Name: "static", Buckets: []string{" artifacts ", "/backups/", "artifacts", ""}},
		{Name: "mixed", Bucket: "legacy", Buckets: []string{"next"}},
	}}}
	cfg.Normalize()
	if got := cfg.S3.Sources[0].Buckets; len(got) != 2 || got[0] != "artifacts" || got[1] != "backups" {
		t.Fatalf("buckets = %+v", got)
	}
	if cfg.S3.Sources[0].Bucket != "" {
		t.Fatalf("bucket = %q", cfg.S3.Sources[0].Bucket)
	}
	mixed := cfg.S3.Sources[1]
	if mixed.Bucket != "" || len(mixed.Buckets) != 2 || mixed.Buckets[0] != "legacy" || mixed.Buckets[1] != "next" {
		t.Fatalf("mixed = %+v", mixed)
	}
}
