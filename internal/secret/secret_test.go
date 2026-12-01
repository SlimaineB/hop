package secret

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestResolvePrecedence(t *testing.T) {
	t.Setenv("HOP_SECRET_TEST", "from-env")
	value, err := Resolve(context.Background(), Spec{Literal: " literal ", Env: "HOP_SECRET_TEST", Command: "echo from-command"})
	if err != nil {
		t.Fatal(err)
	}
	if value != "literal" {
		t.Fatalf("value = %q, want literal", value)
	}

	value, err = Resolve(context.Background(), Spec{Env: "HOP_SECRET_TEST", Command: "echo from-command"})
	if err != nil {
		t.Fatal(err)
	}
	if value != "from-env" {
		t.Fatalf("value = %q, want from-env", value)
	}

	value, err = Resolve(context.Background(), Spec{Env: "HOP_SECRET_MISSING", Command: "echo from-command"})
	if err != nil {
		t.Fatal(err)
	}
	if value != "from-command" {
		t.Fatalf("value = %q, want from-command", value)
	}
}

func TestResolveCommandFailure(t *testing.T) {
	_, err := Resolve(context.Background(), Spec{Command: "echo nope >&2; exit 3"})
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("err = %v, want stderr", err)
	}
}

func TestResolveCommandEmpty(t *testing.T) {
	_, err := Resolve(context.Background(), Spec{Command: "printf '  '"})
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("err = %v, want empty value error", err)
	}
}

func TestResolveCommandTimeout(t *testing.T) {
	_, err := Resolve(context.Background(), Spec{Command: "sleep 2", Timeout: 50 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want timeout", err)
	}
}

func TestResolveLiteralCommandSubstitution(t *testing.T) {
	value, err := Resolve(context.Background(), Spec{Literal: "$(printf 'tok-%s' en)"})
	if err != nil {
		t.Fatal(err)
	}
	if value != "tok-en" {
		t.Fatalf("value = %q, want tok-en", value)
	}
}
