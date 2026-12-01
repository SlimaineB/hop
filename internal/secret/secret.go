package secret

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const defaultTimeout = 10 * time.Second

type Spec struct {
	Literal    string
	Env        string
	DefaultEnv string
	Command    string
	Timeout    time.Duration
}

func Resolve(ctx context.Context, spec Spec) (string, error) {
	if value := strings.TrimSpace(spec.Literal); value != "" {
		if inner, ok := commandSubstitution(value); ok {
			return run(ctx, inner, spec.Timeout)
		}
		return value, nil
	}
	env := strings.TrimSpace(spec.Env)
	if env == "" {
		env = strings.TrimSpace(spec.DefaultEnv)
	}
	if env != "" {
		if value := strings.TrimSpace(os.Getenv(env)); value != "" {
			return value, nil
		}
	}
	command := strings.TrimSpace(spec.Command)
	if command == "" {
		return "", nil
	}
	return run(ctx, command, spec.Timeout)
}

func commandSubstitution(value string) (string, bool) {
	if !strings.HasPrefix(value, "$(") || !strings.HasSuffix(value, ")") {
		return "", false
	}
	inner := strings.TrimSpace(value[2 : len(value)-1])
	if inner == "" {
		return "", false
	}
	return inner, true
}

func run(ctx context.Context, command string, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(runCtx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(runCtx, "sh", "-c", command)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if runCtx.Err() != nil {
			return "", fmt.Errorf("secret command timed out: %w", runCtx.Err())
		}
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = strings.TrimSpace(stdout.String())
		}
		if message != "" {
			return "", fmt.Errorf("secret command failed: %s", truncate(message))
		}
		return "", fmt.Errorf("secret command failed: %w", err)
	}
	value := strings.TrimSpace(stdout.String())
	if value == "" {
		return "", fmt.Errorf("secret command returned an empty value")
	}
	return value, nil
}

func truncate(value string) string {
	const limit = 240
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "..."
}
