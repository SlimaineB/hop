package diag

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/servers"
)

func TestLookupFactDottedKey(t *testing.T) {
	facts := map[string]any{
		"pod": map[string]any{
			"labels": map[string]any{"app.kubernetes.io/name": "checkout"},
		},
	}
	value, ok := lookupFact(facts, "pod.labels.app.kubernetes.io/name")
	if !ok || value != "checkout" {
		t.Fatalf("lookup = %v, %v", value, ok)
	}
}

func TestEngineCustomDeclarativeCheck(t *testing.T) {
	cfg := config.Config{
		Diagnostics: config.Diagnostics{Checks: []config.DiagnosticCheckConfig{{
			ID:       "restart-budget",
			Title:    "Restart budget exceeded",
			Kinds:    []string{"pod"},
			Severity: "critical",
			When: &config.DiagnosticCondition{
				Field: "pod.restarts",
				Op:    "gt",
				Value: 3,
			},
			Facts:  []string{"pod.restarts"},
			Remedy: "Inspect the crash loop.",
		}}},
	}
	cfg.Normalize()
	engine, err := NewEngine(cfg.Diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	detail := kube.PodDetail{Pod: kube.Pod{
		Context:   "prod",
		Namespace: "payments",
		Name:      "api",
		Phase:     "Running",
		Ready:     true,
		Restarts:  7,
	}}
	report := engine.DiagnosePod(context.Background(), detail, nil)
	assertFinding(t, report, "custom-restart-budget")
}

func TestEngineCustomCommandCheck(t *testing.T) {
	cfg := config.Config{
		Diagnostics: config.Diagnostics{Checks: []config.DiagnosticCheckConfig{{
			ID:       "disk-guard",
			Title:    "Disk guard",
			Kinds:    []string{"vm"},
			Severity: "warning",
			Command:  "df -h /",
			Expect:   config.DiagnosticExpect{StdoutContains: "enough"},
		}}},
	}
	cfg.Normalize()
	engine, err := NewEngine(cfg.Diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	server := servers.Server{Name: "vm-1", SSHChecks: true}
	runner := fakeRunner{result: servers.CommandResult{ExitCode: 1, Stderr: "no space left"}}
	report := engine.DiagnoseServer(context.Background(), server, servers.Check{Server: "vm-1"}, runner)
	assertFinding(t, report, "custom-disk-guard")
}

func TestEngineDisabledCustomCheck(t *testing.T) {
	cfg := config.Config{
		Diagnostics: config.Diagnostics{
			Disabled: []string{"custom-restart-budget"},
			Checks: []config.DiagnosticCheckConfig{{
				ID:    "restart-budget",
				Title: "Restart budget exceeded",
				Kinds: []string{"pod"},
				When:  &config.DiagnosticCondition{Field: "pod.restarts", Op: "gt", Value: 3},
			}},
		},
	}
	cfg.Normalize()
	engine, err := NewEngine(cfg.Diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	detail := kube.PodDetail{Pod: kube.Pod{Context: "prod", Namespace: "payments", Name: "api", Phase: "Running", Ready: true, Restarts: 7}}
	report := engine.DiagnosePod(context.Background(), detail, nil)
	for _, finding := range report.Findings {
		if finding.ID == "custom-restart-budget" {
			t.Fatalf("disabled finding still present: %+v", report.Findings)
		}
	}
}

func TestAppDiagnosticsRunsProbesInParallel(t *testing.T) {
	cfg := config.Config{Apps: []config.AppConfig{{
		Name: "checkout",
		Env:  "prod",
		Probes: []config.AppProbeConfig{
			{ID: "ok", Title: "OK probe", Type: "command", Command: "echo ready", Severity: "warning"},
			{ID: "bad", Title: "Bad probe", Type: "command", Command: "echo broken >&2; exit 2", Severity: "critical", Expect: config.DiagnosticExpect{ExitCode: intPtr(0)}},
		},
	}}}
	cfg.Normalize()
	engine, err := NewEngine(cfg.Diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	report := engine.DiagnoseApp(context.Background(), cfg.Apps[0])
	if len(report.Probes) != 2 {
		t.Fatalf("probes = %d, want 2", len(report.Probes))
	}
	if report.Verdict != SeverityCritical {
		t.Fatalf("verdict = %s, want critical: %+v", report.Verdict, report.Findings)
	}
	assertFinding(t, report, "probe-bad")
}

func TestAppLogProbe(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	line := time.Now().Format(time.RFC3339) + " ERROR database unavailable\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Apps: []config.AppConfig{{
		Name:    "checkout",
		LogPath: path,
	}}}
	cfg.Normalize()
	engine, err := NewEngine(cfg.Diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	report := engine.DiagnoseApp(context.Background(), cfg.Apps[0])
	assertFinding(t, report, "probe-logs")
}

func TestAppCustomDeclarativeCheck(t *testing.T) {
	cfg := config.Config{
		Apps: []config.AppConfig{{
			Name: "checkout",
			Probes: []config.AppProbeConfig{{
				ID: "ok", Title: "OK probe", Type: "command", Command: "echo ready",
			}},
		}},
		Diagnostics: config.Diagnostics{Checks: []config.DiagnosticCheckConfig{{
			ID:       "probe-inventory",
			Title:    "Probe inventory",
			Kinds:    []string{"app"},
			Severity: "info",
			When:     &config.DiagnosticCondition{Field: "app.probe_count", Op: "gte", Value: 1},
			Facts:    []string{"app.probe_count"},
		}}},
	}
	cfg.Normalize()
	engine, err := NewEngine(cfg.Diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	report := engine.DiagnoseApp(context.Background(), cfg.Apps[0])
	assertFinding(t, report, "custom-probe-inventory")
}

type fakeRunner struct {
	result servers.CommandResult
}

func (f fakeRunner) RunCommand(context.Context, servers.Server, string) (servers.CommandResult, error) {
	return f.result, nil
}

func (f fakeRunner) Find(name string) (*servers.Server, error) {
	server := servers.Server{Name: name, SSHChecks: true}
	return &server, nil
}

func intPtr(value int) *int { return &value }

func TestAppRemoteProbesUseConfiguredServer(t *testing.T) {
	cfg := config.Config{Apps: []config.AppConfig{{
		Name:   "checkout",
		Server: "prod-api",
		Probes: []config.AppProbeConfig{
			{ID: "remote-command", Title: "Remote command", Type: "command", Command: "true", Severity: "warning"},
			{ID: "remote-http", Title: "Remote HTTP", Type: "http", URL: "http://127.0.0.1:8080/healthz", Severity: "critical"},
			{ID: "remote-log", Title: "Remote log", Type: "log", Path: "/var/log/checkout/*.log", Pattern: "ready", Severity: "warning"},
		},
	}}}
	cfg.Normalize()
	engine, err := NewEngine(cfg.Diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	engine.SetRemote(&scriptedRemote{})
	report := engine.DiagnoseApp(context.Background(), cfg.Apps[0])
	results := map[string]ProbeResult{}
	for _, probe := range report.Probes {
		results[probe.ID] = probe
	}
	if probe := results["remote-command"]; !probe.OK {
		t.Fatalf("remote command probe = %+v", probe)
	}
	if probe := results["remote-http"]; !probe.OK || !strings.Contains(probe.Summary, "HTTP 200 from prod-api") {
		t.Fatalf("remote http probe = %+v", probe)
	}
	if probe := results["remote-log"]; probe.OK || !strings.Contains(probe.Summary, "1 matching log line") {
		t.Fatalf("remote log probe = %+v", probe)
	}
	if report.Verdict != SeverityWarning {
		t.Fatalf("verdict = %s, want warning: %+v", report.Verdict, report.Findings)
	}
}

type scriptedRemote struct{}

func (r *scriptedRemote) Find(name string) (*servers.Server, error) {
	server := servers.Server{Name: name, SSHChecks: true}
	return &server, nil
}

func (r *scriptedRemote) RunCommand(_ context.Context, _ servers.Server, command string) (servers.CommandResult, error) {
	switch {
	case strings.Contains(command, "__HOP_HTTP_META__"):
		return servers.CommandResult{Stdout: "ok\n__HOP_HTTP_META__200 0.125"}, nil
	case strings.Contains(command, "tail -c"):
		return servers.CommandResult{Stdout: "__HOP_FILE__/var/log/checkout/app.log\n" + time.Now().Format(time.RFC3339) + " INFO ready\n"}, nil
	default:
		return servers.CommandResult{ExitCode: 0}, nil
	}
}

func TestAppLogKeywordsAcrossMultipleFiles(t *testing.T) {
	dir := t.TempDir()
	appLog := filepath.Join(dir, "app.log")
	workerLog := filepath.Join(dir, "worker.log")
	if err := os.WriteFile(appLog, []byte(time.Now().Format(time.RFC3339)+" INFO ready\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(workerLog, []byte(time.Now().Format(time.RFC3339)+" WARN pool exhausted\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Apps: []config.AppConfig{{
		Name:        "checkout",
		LogPath:     appLog,
		LogPaths:    []string{workerLog},
		LogKeywords: []string{"pool exhausted"},
	}}}
	cfg.Normalize()
	engine, err := NewEngine(cfg.Diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	report := engine.DiagnoseApp(context.Background(), cfg.Apps[0])
	assertFinding(t, report, "probe-logs-2")
}

func TestAppComponentLogGlobProbes(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "worker-1.log")
	second := filepath.Join(dir, "worker-2.log")
	if err := os.WriteFile(first, []byte(time.Now().Format(time.RFC3339)+" ERROR first failure\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte(time.Now().Format(time.RFC3339)+" ERROR second failure\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Apps: []config.AppConfig{{
		Name: "checkout",
		Components: []config.AppComponentConfig{{
			Name:    "worker",
			LogPath: filepath.Join(dir, "worker-*.log"),
		}},
	}}}
	cfg.Normalize()
	engine, err := NewEngine(cfg.Diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	report := engine.DiagnoseApp(context.Background(), cfg.Apps[0])
	assertFinding(t, report, "probe-worker-logs")
	if len(report.Probes) != 1 || report.Probes[0].ID != "worker-logs" {
		t.Fatalf("probes = %+v", report.Probes)
	}
	if !strings.Contains(report.Probes[0].Error, "across 2 files") {
		t.Fatalf("probe = %+v", report.Probes[0])
	}
}

func TestAppComponentLogGlobNoMatch(t *testing.T) {
	cfg := config.Config{Apps: []config.AppConfig{{
		Name: "checkout",
		Components: []config.AppComponentConfig{{
			Name:    "worker",
			LogPath: filepath.Join(t.TempDir(), "missing-*.log"),
		}},
	}}}
	cfg.Normalize()
	engine, err := NewEngine(cfg.Diagnostics)
	if err != nil {
		t.Fatal(err)
	}
	report := engine.DiagnoseApp(context.Background(), cfg.Apps[0])
	finding := assertFinding(t, report, "probe-worker-logs")
	if !strings.Contains(finding.Detail, "no log file matches") {
		t.Fatalf("finding = %+v", finding)
	}
}
