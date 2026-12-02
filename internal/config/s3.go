package config

import (
	"strings"
	"time"
)

// S3Files configures the buckets listed by 'hop s3'. Each source talks to the
// S3 API directly through the AWS SDK (credentials/profiles from ~/.aws, env,
// SSO or instance roles) and can target one bucket or every bucket in the
// account. With no sources, hop discovers the profiles in ~/.aws and queries
// all of them.
type S3Files struct {
	Sources []S3SourceConfig `yaml:"sources,omitempty"`
	Timeout Duration         `yaml:"timeout,omitempty"`
}

type S3SourceConfig struct {
	Name      string   `yaml:"name,omitempty"`
	Bucket    string   `yaml:"bucket,omitempty"`
	Buckets   []string `yaml:"buckets,omitempty"`
	Prefix    string   `yaml:"prefix,omitempty"`
	Region    string   `yaml:"region,omitempty"`
	Profile   string   `yaml:"profile,omitempty"`
	Env       string   `yaml:"env,omitempty"`
	Endpoint  string   `yaml:"endpoint,omitempty"`
	PathStyle bool     `yaml:"path_style,omitempty"`
}

func normalizeS3(s3 *S3Files) {
	if s3.Timeout.Get() <= 0 {
		s3.Timeout = Duration(8 * time.Second)
	}
	if s3.Timeout.Get() > time.Minute {
		s3.Timeout = Duration(time.Minute)
	}

	out := make([]S3SourceConfig, 0, len(s3.Sources))
	seen := map[string]bool{}
	for _, source := range s3.Sources {
		source.Name = strings.TrimSpace(source.Name)
		source.Bucket = strings.TrimSpace(source.Bucket)
		if len(source.Buckets) > 0 {
			buckets := make([]string, 0, len(source.Buckets)+1)
			seenBuckets := map[string]bool{}
			if source.Bucket != "" {
				buckets = append(buckets, source.Bucket)
				seenBuckets[source.Bucket] = true
			}
			for _, bucket := range source.Buckets {
				bucket = strings.Trim(strings.TrimSpace(bucket), "/")
				if bucket == "" || seenBuckets[bucket] {
					continue
				}
				seenBuckets[bucket] = true
				buckets = append(buckets, bucket)
			}
			if len(buckets) > 0 {
				source.Buckets = buckets
				source.Bucket = ""
			} else {
				source.Buckets = nil
			}
		}
		source.Prefix = strings.Trim(strings.TrimSpace(source.Prefix), "/")
		source.Region = strings.TrimSpace(source.Region)
		source.Profile = strings.TrimSpace(source.Profile)
		source.Env = strings.ToLower(strings.TrimSpace(source.Env))
		if source.Env == "" {
			source.Env = InferEnv(firstNonEmpty(source.Profile, source.Name))
		}
		source.Endpoint = strings.TrimRight(strings.TrimSpace(source.Endpoint), "/")
		if source.Name == "" {
			source.Name = firstNonEmpty(source.Profile, "s3")
		}
		source.Name = uniqueSourceName(seen, source.Name)
		out = append(out, source)
	}
	s3.Sources = out
}
