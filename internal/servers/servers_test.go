package servers

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
)

func testService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	sshPath := filepath.Join(dir, "ssh_config")
	sshConfig := `Host sup-uat-vm-01
  HostName 10.1.2.3
  User deploy
  Port 2222
  ProxyJump bastion

Host web01
  User root

Host *.internal
  User fallback
`
	if err := os.WriteFile(sshPath, []byte(sshConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		SSHConfig: sshPath,
		Servers: []config.ServerConfig{
			{Name: "app01", Host: "10.0.0.5", User: "ubuntu", Env: "prod", Tags: []string{"app", "prod"}},
		},
	}
	cfg.Normalize()
	return New(cfg)
}

func TestListMergesSSHAndConfig(t *testing.T) {
	service := testService(t)
	list, err := service.List()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Server{}
	for _, server := range list {
		byName[server.Name] = server
	}
	sup, ok := byName["sup-uat-vm-01"]
	if !ok {
		t.Fatalf("missing ssh host: %+v", list)
	}
	if sup.Host != "10.1.2.3" || sup.User != "deploy" || sup.Port != 2222 || sup.ProxyJump != "bastion" {
		t.Fatalf("ssh server = %+v", sup)
	}
	if !contains(sup.Tags, "uat") || !contains(sup.Tags, "vm") {
		t.Fatalf("ssh tags = %v", sup.Tags)
	}
	app, ok := byName["app01"]
	if !ok || app.Source != "config" || app.Env != "prod" {
		t.Fatalf("config server = %+v", app)
	}
}

func TestServerSSHConfigAndIdentityOverrides(t *testing.T) {
	dir := t.TempDir()
	globalPath := filepath.Join(dir, "ssh_config")
	if err := os.WriteFile(globalPath, []byte("Host alias\n  User global\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	overridePath := filepath.Join(dir, "ssh_config_override")
	overrideConfig := `Host alias
  HostName 10.9.9.9
  User override
  Port 2200
`
	if err := os.WriteFile(overridePath, []byte(overrideConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(dir, "id_override")
	cfg := &config.Config{
		SSHConfig: globalPath,
		Servers: []config.ServerConfig{{
			Name:         "override",
			SSH:          "alias",
			SSHConfig:    overridePath,
			IdentityFile: keyPath,
		}},
	}
	cfg.Normalize()
	service := New(cfg)

	server, err := service.Find("override")
	if err != nil {
		t.Fatal(err)
	}
	if server.Host != "10.9.9.9" || server.User != "override" || server.Port != 2200 {
		t.Fatalf("server overrides not applied: %+v", server)
	}
	if server.SSHConfig != overridePath || server.IdentityFile != keyPath {
		t.Fatalf("server paths = %+v", server)
	}

	args, err := service.SSHArgs("override")
	if err != nil {
		t.Fatal(err)
	}
	if len(args) < 2 || args[0] != "-F" || args[1] != overridePath {
		t.Fatalf("args = %v, want -F %s", args, overridePath)
	}
	if !contains(args, "-i") || !contains(args, keyPath) {
		t.Fatalf("args = %v, want -i %s", args, keyPath)
	}
}

func TestServerDisableMetrics(t *testing.T) {
	cfg := &config.Config{
		Servers: []config.ServerConfig{{
			Name:           "db",
			Host:           "10.0.0.9",
			DisableMetrics: true,
		}},
	}
	cfg.Normalize()
	service := New(cfg)
	server, err := service.Find("db")
	if err != nil {
		t.Fatal(err)
	}
	if server.MetricsURL != "" || !server.MetricsDisabled {
		t.Fatalf("metrics = %q disabled=%t, want disabled", server.MetricsURL, server.MetricsDisabled)
	}
}

func TestServerIdentityFallsBackToGlobal(t *testing.T) {
	dir := t.TempDir()
	globalKey := filepath.Join(dir, "id_global")
	cfg := &config.Config{
		IdentityFile: globalKey,
		Servers:      []config.ServerConfig{{Name: "web", Host: "10.0.0.5", User: "ubuntu"}},
	}
	cfg.Normalize()
	service := New(cfg)

	args, err := service.SSHArgs("web")
	if err != nil {
		t.Fatal(err)
	}
	if !contains(args, "-i") || !contains(args, globalKey) {
		t.Fatalf("args = %v, want global -i %s", args, globalKey)
	}
}

func TestSearchTagsAndVMSelector(t *testing.T) {
	service := testService(t)
	hits, err := service.Search("myapp uat vm", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("unexpected hits for missing tag: %+v", hits)
	}
	hits, err = service.Search("uat vm", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Server.Name != "sup-uat-vm-01" {
		t.Fatalf("hits = %+v", hits)
	}
	hits, err = service.Search("tag:prod", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Server.Name != "app01" {
		t.Fatalf("tag hits = %+v", hits)
	}
	hits, err = service.Search("vm", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) < 3 {
		t.Fatalf("vm selector should list all servers, got %d", len(hits))
	}
}

func TestSSHCommandAndMachineParsing(t *testing.T) {
	service := testService(t)
	command, err := service.SSHCommand("sup-uat-vm-01")
	if err != nil {
		t.Fatal(err)
	}
	if command == "" {
		t.Fatal("empty ssh command")
	}
	info := parseMachineOutput(`@@HOSTNAME
vm01
@@OS
Ubuntu 24.04
@@KERNEL
6.8.0
@@UPTIME
up 3 days
@@LOAD
0.10 0.20 0.30
@@CPU
4
@@MEM
1000 400 500
@@DISK
2000 1000 900 50%
@@FAILED
`)
	if info.Hostname != "vm01" || info.CPUs != 4 || info.MemoryTotal != 1000 || info.DiskPercent != "50" {
		t.Fatalf("machine = %+v", info)
	}
}

func TestParsePingLatency(t *testing.T) {
	cases := []struct {
		output string
		want   int64
		ok     bool
	}{
		{"64 bytes from 10.0.0.1: icmp_seq=1 ttl=64 time=1.23 ms", 1, true},
		{"64 bytes from 10.0.0.1: icmp_seq=1 ttl=64 time<1 ms", 1, true},
		{"Reply from 10.0.0.1: bytes=32 time=5ms TTL=64", 5, true},
		{"Request timeout for icmp_seq 0", 0, false},
	}
	for _, tc := range cases {
		got, ok := parsePingLatency(tc.output)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Fatalf("parsePingLatency(%q) = %d,%v; want %d,%v", tc.output, got, ok, tc.want, tc.ok)
		}
	}
}

func TestNetworkPortsIncludeSSHAndConfigured(t *testing.T) {
	ports := networkPorts(Server{Port: 2222, CheckPorts: []int{443, 22, 443, 70000}})
	want := []int{443, 22, 2222}
	if len(ports) != len(want) {
		t.Fatalf("ports = %v, want %v", ports, want)
	}
	for i := range want {
		if ports[i] != want[i] {
			t.Fatalf("ports = %v, want %v", ports, want)
		}
	}
}

func TestCheckTCPOpen(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	port := listener.Addr().(*net.TCPAddr).Port
	result := checkTCP(context.Background(), "127.0.0.1", port)
	if !result.Open || result.State != "open" {
		t.Fatalf("port check = %+v", result)
	}
}

func TestHTTPCheck(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	check := checkHTTP(context.Background(), server.Client(), server.URL)
	if !check.OK || check.StatusCode != 200 {
		t.Fatalf("check = %+v", check)
	}
	missing := checkHTTP(context.Background(), server.Client(), "")
	if missing.Error != "not configured" {
		t.Fatalf("missing = %+v", missing)
	}
}

func TestSearchLocalUsesSnapshotUntilRefresh(t *testing.T) {
	service := testService(t)
	all, err := service.Search("", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatal("expected servers in the snapshot")
	}

	file, err := os.OpenFile(service.cfg.SSHConfig, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("\nHost newvm\n  HostName 10.9.9.9\n"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	local, err := service.SearchLocal("newvm", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(local) != 0 {
		t.Fatalf("snapshot should not see the new host yet: %+v", local)
	}

	service.Refresh()
	local, err = service.SearchLocal("newvm", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(local) != 1 || local[0].Server.Name != "newvm" {
		t.Fatalf("after refresh hits = %+v", local)
	}
}

func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func TestSSHArgsIncludeProxyJumpWithAlias(t *testing.T) {
	service := testService(t)
	args, err := service.SSHArgs("sup-uat-vm-01")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"-J bastion", "-l deploy", "-p 2222", "sup-uat-vm-01"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args = %v, missing %q", args, want)
		}
	}
}

func TestSearchIncludesResolvedProxyJumpCommand(t *testing.T) {
	dir := t.TempDir()
	sshPath := filepath.Join(dir, "ssh_config")
	if err := os.WriteFile(sshPath, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		SSHConfig: sshPath,
		Servers: []config.ServerConfig{
			{Name: "bastion-01", Host: "10.10.0.5", User: "ops"},
			{Name: "jump.eu", Host: "10.10.0.6", User: "ops"},
			{Name: "prod-api-01", Host: "10.0.0.21", User: "deploy", ProxyJump: "bastion-01"},
		},
	}
	cfg.Normalize()
	service := New(cfg)

	hits, err := service.Search("prod-api-01", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits = %+v", hits)
	}
	hit := hits[0]
	if hit.Server.ProxyJump != "bastion-01" {
		t.Fatalf("raw proxy jump = %q", hit.Server.ProxyJump)
	}
	if !strings.Contains(hit.SSHCommand, "-J ops@10.10.0.5") {
		t.Fatalf("ssh command = %q, want resolved jump", hit.SSHCommand)
	}
	if strings.Contains(hit.SSHCommand, "-J bastion-01") {
		t.Fatalf("ssh command = %q, still uses raw jump", hit.SSHCommand)
	}
	if got := service.ResolveProxyJump("bastion-01"); got != "ops@10.10.0.5" {
		t.Fatalf("ResolveProxyJump = %q", got)
	}
	if got := service.ResolveProxyJump("jump.eu"); got != "ops@10.10.0.6" {
		t.Fatalf("ResolveProxyJump(dotted alias) = %q", got)
	}
	if got := service.ResolveProxyJump("ops@10.10.0.5"); got != "ops@10.10.0.5" {
		t.Fatalf("ResolveProxyJump(explicit) = %q", got)
	}
}

func TestSSHImportFilters(t *testing.T) {
	dir := t.TempDir()
	sshPath := filepath.Join(dir, "ssh_config")
	sshConfig := `Host prod-api
  HostName 10.0.0.1

Host prod-db
  HostName 10.0.0.2

Host dev-api
  HostName 10.0.0.3
`
	if err := os.WriteFile(sshPath, []byte(sshConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{SSHConfig: sshPath, Imports: config.Imports{SSH: config.SSHImport{Include: []string{"prod-*"}}}}
	cfg.Normalize()
	list, err := New(cfg).List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("list = %+v", list)
	}
	for _, server := range list {
		if server.Name == "dev-api" {
			t.Fatalf("dev-api should not be imported: %+v", list)
		}
	}
	inventory := SSHInventory(cfg)
	if len(inventory) != 3 {
		t.Fatalf("inventory should ignore filters: %+v", inventory)
	}
}

func TestWithoutBatchModeRemovesSSHOption(t *testing.T) {
	args := []string{"-F", "config", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "host", "true"}
	got := withoutBatchMode(args)
	want := []string{"-F", "config", "-o", "ConnectTimeout=5", "host", "true"}
	if len(got) != len(want) {
		t.Fatalf("args = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("args = %+v, want %+v", got, want)
		}
	}
}
