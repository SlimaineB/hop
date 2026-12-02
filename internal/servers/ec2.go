package servers

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"

	"github.com/SlimaineB/hop/internal/config"
)

func (s *Service) cloudServers() ([]Server, error) {
	var out []Server
	for _, provider := range s.cfg.Cloud.Providers {
		if provider.Type != "ec2" {
			continue
		}
		servers, err := ec2Servers(provider, s.cfg.Cloud.Timeout.Get())
		if err != nil {
			return nil, fmt.Errorf("cloud provider %s: %w", provider.Name, err)
		}
		out = append(out, servers...)
	}
	return out, nil
}

// CheckCloudProvider verifies that the provider credentials can list EC2
// instances. It returns the number of instances visible to the profile.
func CheckCloudProvider(provider config.CloudProviderConfig, timeout time.Duration) (int, error) {
	if provider.Type != "" && provider.Type != "ec2" {
		return 0, fmt.Errorf("unsupported cloud provider type %q", provider.Type)
	}
	servers, err := ec2Servers(provider, timeout)
	if err != nil {
		return 0, err
	}
	return len(servers), nil
}

func ec2Servers(provider config.CloudProviderConfig, timeout time.Duration) ([]Server, error) {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	opts := []func(*awsconfig.LoadOptions) error{}
	if provider.Profile != "" {
		opts = append(opts, awsconfig.WithSharedConfigProfile(provider.Profile))
	}
	if provider.Region != "" {
		opts = append(opts, awsconfig.WithRegion(provider.Region))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, err
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	client := ec2.NewFromConfig(cfg, func(o *ec2.Options) {
		if provider.Endpoint != "" {
			o.BaseEndpoint = aws.String(provider.Endpoint)
		}
	})
	input := &ec2.DescribeInstancesInput{
		Filters: []ec2types.Filter{{
			Name:   aws.String("instance-state-name"),
			Values: provider.States,
		}},
	}
	var out []Server
	paginator := ec2.NewDescribeInstancesPaginator(client, input)
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, reservation := range page.Reservations {
			for _, instance := range reservation.Instances {
				server, ok := serverFromEC2(provider, instance)
				if ok {
					out = append(out, server)
				}
			}
		}
	}
	return out, nil
}

func serverFromEC2(provider config.CloudProviderConfig, instance ec2types.Instance) (Server, bool) {
	tags := ec2Tags(instance.Tags)
	name := firstNonEmpty(tags["name"], tags["Name"], aws.ToString(instance.InstanceId))
	if name == "" {
		return Server{}, false
	}
	if !provider.AllowsName(name) || !provider.AllowsTags(tags) {
		return Server{}, false
	}
	host := ec2Address(instance, provider.Address)
	if host == "" {
		return Server{}, false
	}
	server := Server{
		Name:          name,
		SSH:           name,
		Host:          host,
		User:          provider.User,
		Port:          provider.Port,
		Env:           provider.Env,
		Source:        "ec2:" + provider.Name,
		SSHChecks:     true,
		NetworkChecks: true,
	}
	if server.Port == 0 {
		server.Port = 22
	}
	tagValues := make([]string, 0, len(tags)+2)
	for key, value := range tags {
		if value == "" {
			continue
		}
		tagValues = append(tagValues, key+"="+value)
	}
	if id := aws.ToString(instance.InstanceId); id != "" {
		tagValues = append(tagValues, "instance-id="+id)
	}
	tagValues = append(tagValues, "cloud="+provider.Name)
	server.Tags = mergeTags(append(append([]string{}, provider.Tags...), tagValues...), aliasTokens(name))
	if server.Env == "" {
		server.Env = strings.ToLower(firstNonEmpty(tags["env"], tags["environment"]))
	}
	if server.Env == "" {
		server.Env = config.InferEnv(strings.Join(append([]string{name}, server.Tags...), " "))
	}
	server.MetricsURL = defaultMetricsURL(server)
	return server, true
}

func ec2Tags(values []ec2types.Tag) map[string]string {
	out := make(map[string]string, len(values))
	for _, tag := range values {
		key := strings.ToLower(strings.TrimSpace(aws.ToString(tag.Key)))
		if key == "" {
			continue
		}
		out[key] = strings.TrimSpace(aws.ToString(tag.Value))
	}
	return out
}

func ec2Address(instance ec2types.Instance, preference string) string {
	privateIP := aws.ToString(instance.PrivateIpAddress)
	publicIP := aws.ToString(instance.PublicIpAddress)
	privateDNS := aws.ToString(instance.PrivateDnsName)
	publicDNS := aws.ToString(instance.PublicDnsName)
	switch strings.ToLower(strings.TrimSpace(preference)) {
	case "public_ip":
		return firstNonEmpty(publicIP, publicDNS, privateIP, privateDNS)
	case "public_dns":
		return firstNonEmpty(publicDNS, publicIP, privateDNS, privateIP)
	case "private_dns":
		return firstNonEmpty(privateDNS, privateIP, publicDNS, publicIP)
	default:
		return firstNonEmpty(privateIP, privateDNS, publicIP, publicDNS)
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
