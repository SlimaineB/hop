package files

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/servers"
)

func TestFormatSize(t *testing.T) {
	cases := map[int64]string{
		0:       "-",
		12:      "12 B",
		1024:    "1.0 KiB",
		1536:    "1.5 KiB",
		1 << 20: "1.0 MiB",
	}
	for size, want := range cases {
		if got := FormatSize(size); got != want {
			t.Fatalf("FormatSize(%d) = %q, want %q", size, got, want)
		}
	}
}

func TestSCPArgsResolveProxyJumpAlias(t *testing.T) {
	dir := t.TempDir()
	sshPath := filepath.Join(dir, "ssh_config")
	if err := os.WriteFile(sshPath, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		SSHConfig: sshPath,
		Servers: []config.ServerConfig{
			{Name: "bastion-01", Host: "10.10.0.5", User: "ops"},
		},
	}
	cfg.Normalize()
	serverSvc := servers.New(cfg)

	args, err := scpArgs(config.FileSourceConfig{
		Name:      "web",
		Type:      "scp",
		Host:      "10.0.0.21",
		User:      "deploy",
		ProxyJump: "bastion-01",
	}, serverSvc)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-J ops@10.10.0.5") {
		t.Fatalf("args = %v, want resolved jump", args)
	}
	if strings.Contains(joined, "-J bastion-01") {
		t.Fatalf("args = %v, still uses raw jump", args)
	}
}

func TestLocalSourceAndCopy(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	source := NewLocal("work", dir)
	entries, err := source.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "hello.txt" || entries[0].IsDir {
		t.Fatalf("entries = %+v", entries)
	}
	entry, err := source.Stat(context.Background(), "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Size != 5 {
		t.Fatalf("size = %d", entry.Size)
	}

	other := t.TempDir()
	cfg := &config.Config{Files: config.Files{Sources: []config.FileSourceConfig{
		{Name: "work", Type: "local", Root: dir},
		{Name: "out", Type: "local", Root: other},
	}}}
	cfg.Normalize()
	service, err := NewFiles(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	written, err := service.Copy(context.Background(), "work:hello.txt", "out:copied.txt")
	if err != nil {
		t.Fatal(err)
	}
	if written != 5 {
		t.Fatalf("written = %d", written)
	}
	data, err := os.ReadFile(filepath.Join(other, "copied.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello" {
		t.Fatalf("copied data = %q", data)
	}

	if err := service.Delete(context.Background(), "out:copied.txt", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(other, "copied.txt")); !os.IsNotExist(err) {
		t.Fatalf("copied.txt still exists after delete: %v", err)
	}

	tree := filepath.Join(dir, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "nested.txt"), []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(context.Background(), "work:tree", false); err == nil {
		t.Fatal("deleting a directory without recursive should fail")
	}
	if err := service.Delete(context.Background(), "work:tree", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Fatalf("tree still exists after recursive delete: %v", err)
	}
	if err := service.Delete(context.Background(), "work:", true); err == nil {
		t.Fatal("deleting a source root should fail")
	}
}

func TestResolveAndListAll(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	if err := os.WriteFile(filepath.Join(first, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(second, "b.txt"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Files: config.Files{Sources: []config.FileSourceConfig{
		{Name: "first", Type: "local", Root: first},
		{Name: "second", Type: "local", Root: second},
	}}}
	cfg.Normalize()
	service, err := NewFiles(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	entries, errs := service.ListAll(context.Background())
	if len(errs) != 0 {
		t.Fatalf("errors = %v", errs)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	localEntries, errs := service.ListAllType(context.Background(), "local")
	if len(errs) != 0 || len(localEntries) != 2 {
		t.Fatalf("local entries = %+v, errors = %v", localEntries, errs)
	}
	s3Entries, errs := service.ListAllType(context.Background(), "s3")
	if len(errs) != 0 || len(s3Entries) != 0 {
		t.Fatalf("s3 entries = %+v, errors = %v", s3Entries, errs)
	}
	source, rel, err := service.Resolve("first:a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if source.Name() != "first" || rel != "a.txt" {
		t.Fatalf("resolve = %s %q", source.Name(), rel)
	}
	if _, _, err := service.Resolve("missing:x"); err == nil {
		t.Fatal("expected unknown source error")
	}
}

func TestJoinRemotePath(t *testing.T) {
	cases := []struct {
		base string
		name string
		want string
	}{
		{"/home/hop", "README.txt", "/home/hop/README.txt"},
		{"/var/log", "", "/var/log"},
		{"~", "nginx", "~/nginx"},
		{"", "foo", "foo"},
		{"/home/hop", "dir/file.txt", "/home/hop/dir/file.txt"},
	}
	for _, tc := range cases {
		if got := joinRemotePath(tc.base, tc.name); got != tc.want {
			t.Fatalf("joinRemotePath(%q, %q) = %q, want %q", tc.base, tc.name, got, tc.want)
		}
	}
	if got := NewSCP("vm", "/home/hop", nil).remote("README.txt"); got != "/home/hop/README.txt" {
		t.Fatalf("SCP.remote = %q", got)
	}
}

func TestRemoteQuote(t *testing.T) {
	cases := map[string]string{
		"~":           "$HOME",
		"~/logs":      "$HOME/logs",
		"~/my logs":   "$HOME/'my logs'",
		"/var/log":    "/var/log",
		"/var/my log": "'/var/my log'",
	}
	for value, want := range cases {
		if got := remoteQuote(value); got != want {
			t.Fatalf("remoteQuote(%q) = %q, want %q", value, got, want)
		}
	}
}
