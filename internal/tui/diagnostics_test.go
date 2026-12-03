package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/app"
	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/diag"
	"github.com/SlimaineB/hop/internal/kube"
	"github.com/SlimaineB/hop/internal/servers"
)

func TestPodTroubleshootKeyEntersDiagMode(t *testing.T) {
	model := New(Options{})
	model.hits = []app.HitView{{Pod: kube.Pod{Context: "prod", Namespace: "apps", Name: "api-1"}}}
	model.cursor = 0

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("t")})
	next := updated.(Model)
	if !next.diagMode {
		t.Fatal("diag mode not enabled")
	}
	view := next.View()
	if !strings.Contains(view, "pod diagnostics") || !strings.Contains(view, "prod/apps/api-1") {
		t.Fatalf("diag view missing context: %q", view)
	}
}

func TestServerTroubleshootKeyEntersDiagMode(t *testing.T) {
	model := testServerModel(t)
	model.hits = []servers.Hit{{Server: servers.Server{Name: "web01"}}}
	model.cursor = 0

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("t")})
	next := updated.(ServerModel)
	if !next.diagMode {
		t.Fatal("diag mode not enabled")
	}
	if cmd == nil {
		t.Fatal("expected a diagnostics command")
	}
	view := next.View()
	if !strings.Contains(view, "VM diagnostics") || !strings.Contains(view, "web01") {
		t.Fatalf("diag view missing server: %q", view)
	}
}

func TestDiagnosticsModelSortsBySeverity(t *testing.T) {
	bad := diag.NewReport("app", "bad-app")
	bad.Add(diag.Finding{ID: "probe-x", Severity: diag.SeverityCritical, Title: "Probe failed"})
	bad.Finish()
	good := diag.NewReport("app", "good-app")
	good.Finish()

	model := NewDiagnostics(DiagnosticsOptions{Apps: []config.AppConfig{{Name: "bad-app"}, {Name: "good-app"}}})
	model.width = 150
	model.height = 40
	model.reports = []*diag.Report{good, bad}
	sortDiagReports(model.reports)
	model.cursor = 0
	view := model.View()
	if !strings.Contains(view, "APPLICATIONS") || !strings.Contains(view, "CRITICAL") {
		t.Fatalf("view missing summary: %q", view)
	}
	if strings.Index(view, "bad-app") > strings.Index(view, "good-app") {
		t.Fatalf("critical app should be first: %q", view)
	}
}

func TestDiagnosticsInitialRunApplies(t *testing.T) {
	model := NewDiagnostics(DiagnosticsOptions{Apps: []config.AppConfig{{Name: "demo"}}})
	if !model.loading {
		t.Fatal("loading should start true when apps exist")
	}
	cmd := model.runCmd()
	if cmd == nil {
		t.Fatal("runCmd returned nil")
	}
	msg, ok := cmd().(diagRunMsg)
	if !ok {
		t.Fatalf("unexpected message %#v", msg)
	}
	if msg.seq != model.runSeq {
		t.Fatalf("seq = %d, want %d", msg.seq, model.runSeq)
	}
	updated, _ := model.Update(msg)
	next := updated.(DiagnosticsModel)
	if next.loading {
		t.Fatal("loading still true after initial run")
	}
}

func TestDiagnosticsAddAppSaves(t *testing.T) {
	var saved config.AppConfig
	model := NewDiagnostics(DiagnosticsOptions{
		Save:   func(entry config.AppConfig) error { saved = entry; return nil },
		Remove: func(string) error { return nil },
	})

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	next := updated.(DiagnosticsModel)
	if next.form == nil {
		t.Fatal("form not opened")
	}
	next.form.inputs[0].SetValue("checkout-api")
	next.form.inputs[1].SetValue("Checkout API")
	next.form.inputs[2].SetValue("🛒")
	next.form.inputs[5].SetValue("127.0.0.1")
	next.form.inputs[6].SetValue("8080")
	next.form.inputs[12].SetValue("backend, critical")

	updated, _ = next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next = updated.(DiagnosticsModel)
	if next.form != nil {
		t.Fatalf("form still open: %v", next.form.err)
	}
	if saved.Name != "checkout-api" || saved.Port != 8080 || saved.Icon != "🛒" {
		t.Fatalf("unexpected saved app: %#v", saved)
	}
	if len(saved.Tags) != 2 || saved.Tags[0] != "backend" {
		t.Fatalf("unexpected tags: %#v", saved.Tags)
	}
	if _, ok := next.appByName("checkout-api"); !ok {
		t.Fatal("saved app not added to local list")
	}
}

func TestDiagnosticsEditPreservesAdvancedFields(t *testing.T) {
	existing := config.AppConfig{
		Name:       "api",
		Title:      "old title",
		LogPattern: "level=error",
		Timeout:    config.Duration(5 * time.Second),
		Commands:   []config.AppCommandConfig{{Name: "restart", Command: "systemctl restart api", Confirm: true}},
	}
	var saved config.AppConfig
	model := NewDiagnostics(DiagnosticsOptions{
		Apps:   []config.AppConfig{existing},
		Save:   func(entry config.AppConfig) error { saved = entry; return nil },
		Remove: func(string) error { return nil },
	})
	model.reports = []*diag.Report{diag.NewReport("app", "api")}
	model.cursor = 0

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	next := updated.(DiagnosticsModel)
	if next.form == nil || next.form.originalName != "api" {
		t.Fatal("edit form not opened for api")
	}
	next.form.inputs[1].SetValue("new title")

	updated, _ = next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next = updated.(DiagnosticsModel)
	if next.form != nil {
		t.Fatalf("form still open: %v", next.form.err)
	}
	if saved.Title != "new title" {
		t.Fatalf("title = %q", saved.Title)
	}
	if saved.LogPattern != "level=error" || saved.Timeout != config.Duration(5*time.Second) {
		t.Fatalf("advanced fields lost: %#v", saved)
	}
	if len(saved.Commands) != 1 || saved.Commands[0].Name != "restart" || !saved.Commands[0].Confirm {
		t.Fatalf("commands lost: %#v", saved.Commands)
	}
}

func TestDiagnosticsDeleteApp(t *testing.T) {
	removed := ""
	model := NewDiagnostics(DiagnosticsOptions{
		Apps:   []config.AppConfig{{Name: "api"}},
		Save:   func(config.AppConfig) error { return nil },
		Remove: func(name string) error { removed = name; return nil },
	})
	model.reports = []*diag.Report{diag.NewReport("app", "api")}
	model.cursor = 0

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	next := updated.(DiagnosticsModel)
	if !next.confirmDelete {
		t.Fatal("delete confirmation not shown")
	}
	updated, _ = next.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	next = updated.(DiagnosticsModel)
	if removed != "api" {
		t.Fatalf("removed = %q", removed)
	}
	if _, ok := next.appByName("api"); ok {
		t.Fatal("app still present after delete")
	}
}
