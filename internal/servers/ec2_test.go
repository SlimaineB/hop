package servers

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"

	"github.com/SlimaineB/hop/internal/config"
)

func TestServerFromEC2(t *testing.T) {
	provider := config.CloudProviderConfig{
		Name:        "prod",
		Type:        "ec2",
		User:        "ubuntu",
		Address:     "private_ip",
		IncludeTags: []string{"env=prod"},
		Tags:        []string{"aws"},
	}
	instance := ec2types.Instance{
		InstanceId:       aws.String("i-123"),
		PrivateIpAddress: aws.String("10.0.0.5"),
		PublicIpAddress:  aws.String("203.0.113.5"),
		Tags: []ec2types.Tag{
			{Key: aws.String("Name"), Value: aws.String("prod-api")},
			{Key: aws.String("env"), Value: aws.String("prod")},
		},
	}
	server, ok := serverFromEC2(provider, instance)
	if !ok {
		t.Fatal("expected instance to match")
	}
	if server.Name != "prod-api" || server.Host != "10.0.0.5" || server.User != "ubuntu" {
		t.Fatalf("server = %+v", server)
	}
	if server.Env != "prod" || server.Source != "ec2:prod" || server.Port != 22 {
		t.Fatalf("server = %+v", server)
	}
	if !contains(server.Tags, "aws") || !contains(server.Tags, "env=prod") || !contains(server.Tags, "instance-id=i-123") {
		t.Fatalf("tags = %+v", server.Tags)
	}

	provider.ExcludeNames = []string{"prod-*"}
	if _, ok := serverFromEC2(provider, instance); ok {
		t.Fatal("excluded name should not match")
	}
	provider.ExcludeNames = nil
	provider.IncludeTags = []string{"env=dev"}
	if _, ok := serverFromEC2(provider, instance); ok {
		t.Fatal("non-matching tag filter should not match")
	}
}

func TestEC2AddressPreference(t *testing.T) {
	instance := ec2types.Instance{
		PrivateIpAddress: aws.String("10.0.0.5"),
		PublicIpAddress:  aws.String("203.0.113.5"),
		PublicDnsName:    aws.String("ec2.example.com"),
	}
	if got := ec2Address(instance, "public_ip"); got != "203.0.113.5" {
		t.Fatalf("public ip = %q", got)
	}
	if got := ec2Address(instance, "public_dns"); got != "ec2.example.com" {
		t.Fatalf("public dns = %q", got)
	}
	if got := ec2Address(instance, ""); got != "10.0.0.5" {
		t.Fatalf("default = %q", got)
	}
}
