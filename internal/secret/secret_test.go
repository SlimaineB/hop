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

func TestResolveFieldFromStructuredSecret(t *testing.T) {
	cases := []struct {
		name  string
		value string
		field string
		want  string
	}{
		{name: "json", value: `{"username":"deploy","password":"s3cret"}`, field: "password", want: "s3cret"},
		{name: "json nested", value: `{"data":{"token":"tok-1"}}`, field: "data.token", want: "tok-1"},
		{name: "yaml", value: "user: deploy\npassword: yaml-secret\n", field: "password", want: "yaml-secret"},
		{name: "key value lines", value: "username=deploy\npassword=kv-secret\n", field: "password", want: "kv-secret"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			value, err := Resolve(context.Background(), Spec{Literal: tc.value, Field: tc.field})
			if err != nil {
				t.Fatal(err)
			}
			if value != tc.want {
				t.Fatalf("value = %q, want %q", value, tc.want)
			}
		})
	}
}

func TestResolveFieldNotFound(t *testing.T) {
	_, err := Resolve(context.Background(), Spec{Literal: `{"username":"deploy"}`, Field: "password"})
	if err == nil || !strings.Contains(err.Error(), "password") {
		t.Fatalf("err = %v, want missing field", err)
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
