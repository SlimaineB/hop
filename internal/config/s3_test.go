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
	if cfg.S3.Sources[0].Name != "aws" || cfg.S3.Sources[0].Command != "aws" || cfg.S3.Sources[0].Profile != "prod" {
		t.Fatalf("s3 source = %+v", cfg.S3.Sources[0])
	}
	if cfg.S3.Sources[1].Name != "prod" {
		t.Fatalf("profile name = %+v", cfg.S3.Sources[1])
	}
	if cfg.S3.Sources[2].Name != "aws-2" || cfg.S3.Sources[2].Bucket != "artifacts" || cfg.S3.Sources[2].Prefix != "logs" || cfg.S3.Sources[2].Endpoint != "https://minio.example.com" {
		t.Fatalf("duplicate source = %+v", cfg.S3.Sources[2])
	}
	if cfg.S3.Sources[3].Name != "s3" || cfg.S3.Sources[3].Command != "aws" {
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
