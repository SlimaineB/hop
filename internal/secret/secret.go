package secret

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const defaultTimeout = 10 * time.Second

type Spec struct {
	Literal    string
	Env        string
	DefaultEnv string
	Command    string
	Field      string
	Timeout    time.Duration
}

func Resolve(ctx context.Context, spec Spec) (string, error) {
	value, err := resolveRaw(ctx, spec)
	if err != nil {
		return "", err
	}
	return selectField(value, spec.Field)
}

func resolveRaw(ctx context.Context, spec Spec) (string, error) {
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

func selectField(value, field string) (string, error) {
	value = strings.TrimSpace(value)
	field = strings.TrimSpace(field)
	if field == "" {
		return value, nil
	}
	path := strings.Split(field, ".")
	var root any
	if err := json.Unmarshal([]byte(value), &root); err == nil {
		if structured(root) {
			if selected, ok := walkField(root, path); ok {
				return scalarText(selected)
			}
			return "", fmt.Errorf("secret field %q not found", field)
		}
	}
	root = nil
	if err := yaml.Unmarshal([]byte(value), &root); err == nil {
		if structured(root) {
			if selected, ok := walkField(root, path); ok {
				return scalarText(selected)
			}
			return "", fmt.Errorf("secret field %q not found", field)
		}
	}
	key := path[len(path)-1]
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, raw, ok := strings.Cut(line, "=")
		if !ok {
			name, raw, ok = strings.Cut(line, ":")
		}
		if !ok || !strings.EqualFold(strings.TrimSpace(name), key) {
			continue
		}
		result := strings.TrimSpace(raw)
		result = strings.Trim(result, `"'`)
		if result == "" {
			return "", fmt.Errorf("secret field %q is empty", field)
		}
		return result, nil
	}
	return "", fmt.Errorf("secret field %q not found", field)
}

func structured(value any) bool {
	switch value.(type) {
	case map[string]any, map[any]any, []any:
		return true
	default:
		return false
	}
}

func walkField(value any, path []string) (any, bool) {
	current := value
	for _, part := range path {
		switch node := current.(type) {
		case map[string]any:
			next, ok := node[part]
			if !ok {
				return nil, false
			}
			current = next
		case map[any]any:
			next, ok := node[part]
			if !ok {
				return nil, false
			}
			current = next
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(node) {
				return nil, false
			}
			current = node[index]
		default:
			return nil, false
		}
	}
	return current, true
}

func scalarText(value any) (string, error) {
	switch node := value.(type) {
	case nil:
		return "", fmt.Errorf("secret field is null")
	case string:
		if strings.TrimSpace(node) == "" {
			return "", fmt.Errorf("secret field is empty")
		}
		return node, nil
	case bool:
		return strconv.FormatBool(node), nil
	case float64:
		return strconv.FormatFloat(node, 'f', -1, 64), nil
	case int:
		return strconv.Itoa(node), nil
	case int64:
		return strconv.FormatInt(node, 10), nil
	default:
		return "", fmt.Errorf("secret field is not a scalar value")
	}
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
