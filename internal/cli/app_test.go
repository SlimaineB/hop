package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/diag"
)

func TestParseAppVersion(t *testing.T) {
	cases := []struct {
		body string
		want string
	}{
		{`{"version":"1.4.2"}`, "1.4.2"},
		{`{"build":{"version":"2.0.0"}}`, "2.0.0"},
		{`{"tag":42}`, "42"},
		{"1.0.0\nbuild 2", "1.0.0"},
		{`{"foo":"bar"}`, ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := parseAppVersion([]byte(tc.body)); got != tc.want {
			t.Fatalf("parseAppVersion(%q) = %q, want %q", tc.body, got, tc.want)
		}
	}
}

func TestAppStatus(t *testing.T) {
	if got := appStatus(diag.SeverityCritical); got != "down" {
		t.Fatalf("critical status = %q", got)
	}
	if got := appStatus(diag.SeverityWarning); got != "degraded" {
		t.Fatalf("warning status = %q", got)
	}
	if got := appStatus(diag.SeverityInfo); got != "online" {
		t.Fatalf("info status = %q", got)
	}
}

func TestWriteAppSummaries(t *testing.T) {
	summary := appSummary{
		Name:    "checkout",
		Env:     "prod",
		Status:  "online",
		Summary: "2/2 probes passed",
		Version: "1.4.2",
		Links: []config.RenderedAppLink{
			{Name: "ui", Kind: "ui", URL: "http://127.0.0.1:8080"},
		},
		Probes: []diag.ProbeResult{
			{ID: "process", Title: "Process probe", OK: true},
		},
		Components: []appComponentSummary{
			{Name: "worker", Title: "Worker", Host: "127.0.0.1", Port: 9090, Version: "2.0.0"},
		},
	}
	cmd := &cobra.Command{}
	var out bytes.Buffer
	cmd.SetOut(&out)
	if err := writeAppSummaries(cmd, []appSummary{summary}, false, 12*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"checkout", "[prod]", "online", "1.4.2", "http://127.0.0.1:8080", "✓ process", "components", "worker (Worker) · 127.0.0.1:9090 · v2.0.0"} {
		if !strings.Contains(text, want) {
			t.Fatalf("output missing %q:\n%s", want, text)
		}
	}

	out.Reset()
	if err := writeAppSummaries(cmd, []appSummary{summary}, true, time.Second); err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Apps []appSummary `json:"apps"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("json output: %v\n%s", err, out.String())
	}
	if len(payload.Apps) != 1 || payload.Apps[0].Version != "1.4.2" || payload.Apps[0].Status != "online" || len(payload.Apps[0].Components) != 1 {
		t.Fatalf("json payload = %+v", payload)
	}
}

func TestFindAppLink(t *testing.T) {
	app := config.AppConfig{
		Name: "checkout",
		Host: "127.0.0.1",
		Port: 8080,
		Links: []config.AppLinkConfig{
			{Name: "ui", URL: "http://{host}:{port}"},
			{Name: "swagger", Kind: "swagger", URL: "http://{host}:{port}/swagger"},
		},
	}
	link, err := findAppLink(app, "swagger")
	if err != nil {
		t.Fatal(err)
	}
	if link.URL != "http://127.0.0.1:8080/swagger" {
		t.Fatalf("link = %+v", link)
	}
	if _, err := findAppLink(app, "missing"); err == nil {
		t.Fatal("expected an error for an unknown link")
	}
}
