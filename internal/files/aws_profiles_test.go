package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAWSProfiles(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config")
	credentialsPath := filepath.Join(dir, "credentials")
	config := `[default]
region = eu-west-3

[profile prod]
region = eu-west-3

[profile sandbox]
region = us-east-1

[sso-session corp]
sso_start_url = https://example.com
`
	credentials := `[default]
aws_access_key_id = x

[prod]
aws_access_key_id = y

[legacy]
aws_access_key_id = z
`
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credentialsPath, []byte(credentials), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", configPath)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", credentialsPath)

	profiles := AWSProfiles()
	want := []string{"default", "legacy", "prod", "sandbox"}
	if len(profiles) != len(want) {
		t.Fatalf("profiles = %v", profiles)
	}
	for index, name := range want {
		if profiles[index] != name {
			t.Fatalf("profiles = %v, want %v", profiles, want)
		}
	}
}

func TestAWSProfilesMissingFiles(t *testing.T) {
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "missing"))
	if profiles := AWSProfiles(); len(profiles) != 0 {
		t.Fatalf("profiles = %v", profiles)
	}
}
