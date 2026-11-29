package files

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"
)

type SCP struct {
	name    string
	root    string
	sshArgs []string
}

func NewSCP(name, root string, sshArgs []string) *SCP {
	return &SCP{name: name, root: root, sshArgs: append([]string{}, sshArgs...)}
}

func (s *SCP) Name() string { return s.name }
func (s *SCP) Type() string { return "scp" }

func (s *SCP) Join(base, name string) string { return joinRemotePath(base, name) }

func (s *SCP) remote(rel string) string {
	return joinRemotePath(s.root, rel)
}

// joinRemotePath keeps absolute roots absolute. The S3 joinPath helper trims
// slashes because object keys are relative, but SSH paths must preserve a
// leading '/' or '~'.
func joinRemotePath(base, name string) string {
	base = strings.TrimSpace(base)
	name = strings.TrimSpace(name)
	if base == "" {
		base = "."
	}
	if name == "" {
		return base
	}
	return path.Join(base, name)
}

func (s *SCP) ssh(ctx context.Context, command string) *exec.Cmd {
	args := append([]string{}, s.sshArgs...)
	args = append(args, command)
	return exec.CommandContext(ctx, "ssh", args...)
}

func (s *SCP) List(ctx context.Context, rel string) ([]Entry, error) {
	remote := s.remote(rel)
	cmd := s.ssh(ctx, "ls -1Ap -- "+remoteQuote(remote))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return nil, fmt.Errorf("%s: %s", s.name, message)
		}
		return nil, fmt.Errorf("%s: %w", s.name, err)
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	entries := make([]Entry, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		isDir := strings.HasSuffix(line, "/")
		name := strings.TrimSuffix(line, "/")
		if name == "" {
			continue
		}
		entries = append(entries, Entry{
			Source: s.name,
			Type:   s.Type(),
			Path:   joinPath(rel, name),
			Name:   name,
			IsDir:  isDir,
		})
	}
	return entries, nil
}

func (s *SCP) Stat(ctx context.Context, rel string) (Entry, error) {
	if rel == "" || rel == "." || rel == s.root {
		return Entry{Source: s.name, Type: s.Type(), Name: s.name, IsDir: true}, nil
	}
	remote := s.remote(rel)
	cmd := s.ssh(ctx, "stat -c '%F\t%s\t%Y' -- "+remoteQuote(remote))
	if output, err := cmd.Output(); err == nil {
		fields := strings.Split(strings.TrimSpace(string(output)), "\t")
		if len(fields) >= 3 {
			entry := Entry{
				Source: s.name,
				Type:   s.Type(),
				Path:   rel,
				Name:   path.Base(rel),
				IsDir:  strings.Contains(strings.ToLower(fields[0]), "directory"),
			}
			if !entry.IsDir {
				if size, parseErr := strconv.ParseInt(fields[1], 10, 64); parseErr == nil {
					entry.Size = size
				}
			}
			if seconds, parseErr := strconv.ParseInt(fields[2], 10, 64); parseErr == nil && seconds > 0 {
				entry.ModTime = time.Unix(seconds, 0)
			}
			return entry, nil
		}
	}

	parent := path.Dir(rel)
	if parent == "." {
		parent = ""
	}
	entries, err := s.List(ctx, parent)
	if err != nil {
		return Entry{}, err
	}
	name := path.Base(rel)
	for _, entry := range entries {
		if entry.Name == name {
			return entry, nil
		}
	}
	return Entry{}, os.ErrNotExist
}

func (s *SCP) Open(ctx context.Context, rel string) (io.ReadCloser, error) {
	remote := s.remote(rel)
	cmd := s.ssh(ctx, "cat -- "+remoteQuote(remote))
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &commandReader{ReadCloser: stdout, cmd: cmd, stderr: stderr}, nil
}

func remoteQuote(value string) string {
	if value == "~" {
		return "$HOME"
	}
	if strings.HasPrefix(value, "~/") {
		return "$HOME/" + shellQuote(strings.TrimPrefix(value, "~/"))
	}
	return shellQuote(value)
}

func (s *SCP) Delete(ctx context.Context, rel string, recursive bool) error {
	if strings.TrimSpace(rel) == "" || rel == "." {
		return fmt.Errorf("%s: refusing to delete the source root", s.name)
	}
	command := "rm -f -- " + remoteQuote(s.remote(rel))
	if recursive {
		command = "rm -rf -- " + remoteQuote(s.remote(rel))
	}
	cmd := s.ssh(ctx, command)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return fmt.Errorf("%s: %s", s.name, message)
		}
		return fmt.Errorf("%s: %w", s.name, err)
	}
	return nil
}

func (s *SCP) Create(ctx context.Context, rel string) (io.WriteCloser, error) {
	remote := s.remote(rel)
	parent := path.Dir(remote)
	command := "cat > " + remoteQuote(remote)
	if parent != "" && parent != "." {
		command = "mkdir -p " + remoteQuote(parent) + " && " + command
	}
	cmd := s.ssh(ctx, command)
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &commandWriter{WriteCloser: stdin, cmd: cmd, stderr: stderr}, nil
}
