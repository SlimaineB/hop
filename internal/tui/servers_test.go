package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/servers"
)

func testServerModel(t *testing.T) ServerModel {
	t.Helper()
	dir := t.TempDir()
	sshPath := filepath.Join(dir, "ssh_config")
	sshConfig := `Host sup-uat-vm-01
  HostName 10.1.2.3
  User deploy

Host web01
  User root
`
	if err := os.WriteFile(sshPath, []byte(sshConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{SSHConfig: sshPath}
	cfg.Normalize()
	return NewServers(ServerOptions{Service: servers.New(cfg)})
}

func TestServerViewModelRenders(t *testing.T) {
	model := testServerModel(t)
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	view := updated.View()
	if !strings.Contains(view, "hop") || !strings.Contains(view, "VMs & servers") {
		t.Fatalf("view missing title: %q", view)
	}
	if !strings.Contains(view, "SERVERS") || !strings.Contains(view, "select a server") {
		t.Fatalf("view missing panes: %q", view)
	}
}

func TestServerViewHelp(t *testing.T) {
	model := testServerModel(t)
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 100, Height: 36})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	view := updated.View()
	if !strings.Contains(view, "VMs & servers") || !strings.Contains(view, "run HTTP, ping, TCP and SSH checks") {
		t.Fatalf("help view incomplete: %q", view)
	}
}

func TestServerCheckKeyStartsCheck(t *testing.T) {
	model := testServerModel(t)
	model.hits = []servers.Hit{{Server: servers.Server{Name: "web01"}}}
	model.cursor = 0

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	if cmd == nil {
		t.Fatal("expected a check command")
	}
	next := updated.(ServerModel)
	if !next.checking || next.checkName != "web01" {
		t.Fatalf("check did not start: checking=%v name=%q", next.checking, next.checkName)
	}
	if !strings.Contains(next.status, "running checks") {
		t.Fatalf("missing progress status: %q", next.status)
	}
}

func TestServerCheckKeyWithoutSelectionReportsStatus(t *testing.T) {
	model := testServerModel(t)

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	next := updated.(ServerModel)
	if next.checking {
		t.Fatal("check started without a selected server")
	}
	if next.status != "no server selected" {
		t.Fatalf("status = %q", next.status)
	}
}

func TestServerLocalSearchFiltersWhileEditing(t *testing.T) {
	model := testServerModel(t)
	model.editing = true
	model.input.SetValue("uat")

	cmd := model.localSearchCmd()
	if cmd == nil {
		t.Fatal("localSearchCmd returned nil")
	}
	msg, ok := cmd().(serverSearchMsg)
	if !ok {
		t.Fatalf("unexpected message type %T", cmd())
	}
	if !msg.local {
		t.Fatal("expected a local search message")
	}
	if msg.err != nil {
		t.Fatalf("local search error: %v", msg.err)
	}
	if len(msg.hits) != 1 || msg.hits[0].Server.Name != "sup-uat-vm-01" {
		t.Fatalf("local hits = %+v", msg.hits)
	}
}

func TestServerViewShowsCachedStatus(t *testing.T) {
	model := testServerModel(t)
	model.hits = []servers.Hit{{Server: servers.Server{Name: "web01", Host: "10.0.0.1"}}}
	model.checks["web01"] = servers.Check{Machine: servers.MachineInfo{OK: true}}
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	view := updated.View()
	if !strings.Contains(view, "up") || !strings.Contains(view, "Online") {
		t.Fatalf("view missing status: %q", view)
	}
}

func TestServerStatusMsgCachesResult(t *testing.T) {
	model := testServerModel(t)
	updated, _ := model.Update(serverStatusMsg{
		seq:    0,
		name:   "web01",
		result: servers.Check{Machine: servers.MachineInfo{OK: true}},
	})
	next := updated.(ServerModel)
	if !next.checks["web01"].Machine.OK {
		t.Fatalf("status not cached: %+v", next.checks)
	}
}

func TestServerStatusMsgDiscardsStaleResult(t *testing.T) {
	model := testServerModel(t)
	model.statusSeq = 2
	updated, _ := model.Update(serverStatusMsg{
		seq:    1,
		name:   "web01",
		result: servers.Check{Machine: servers.MachineInfo{OK: true}},
	})
	next := updated.(ServerModel)
	if _, ok := next.checks["web01"]; ok {
		t.Fatal("stale status should be ignored")
	}
}

func TestServerCheckVisibleCmds(t *testing.T) {
	model := testServerModel(t)
	model.hits = []servers.Hit{
		{Server: servers.Server{Name: "web01"}},
		{Server: servers.Server{Name: "web02"}},
	}
	model.checks["web01"] = servers.Check{Machine: servers.MachineInfo{OK: true}}
	model.cursor = 0
	if cmd := model.checkVisibleCmds(); cmd == nil {
		t.Fatal("expected a check command for the uncached visible row")
	}
	if cmd := model.checkVisibleCmds(); cmd != nil {
		t.Fatal("pending rows should not be checked again")
	}
	model.checks["web02"] = servers.Check{Machine: servers.MachineInfo{OK: true}}
	if cmd := model.checkVisibleCmds(); cmd != nil {
		t.Fatal("cached rows should not be checked again")
	}
}

func TestServerDetailKeyShowsMachineInfo(t *testing.T) {
	model := testServerModel(t)
	model.hits = []servers.Hit{{Server: servers.Server{Name: "web01", Host: "10.0.0.1", SSH: "web01"}}}
	model.checks["web01"] = servers.Check{
		Machine: servers.MachineInfo{
			OK: true, OS: "Debian 12", Hostname: "web01", CPUs: 8,
			MemoryUsed: 2 << 30, MemoryTotal: 8 << 30,
			DiskUsed: 10 << 30, DiskTotal: 40 << 30, DiskPercent: "25",
		},
		Network: servers.NetworkInfo{Checked: true, Reachable: true, Target: "10.0.0.1"},
	}
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	next := updated.(ServerModel)
	if !next.detailMode {
		t.Fatal("detail mode not enabled")
	}
	view := next.View()
	for _, want := range []string{"details", "MACHINE", "Debian 12", "cpus", "ram", "disk", "NETWORK", "HTTP", "SSH"} {
		if !strings.Contains(view, want) {
			t.Fatalf("detail view missing %q: %q", want, view)
		}
	}
}

func TestServerDetailModeScrollsAndCloses(t *testing.T) {
	model := testServerModel(t)
	model.hits = []servers.Hit{{Server: servers.Server{Name: "web01", Host: "10.0.0.1"}}}
	model.checks["web01"] = servers.Check{Machine: servers.MachineInfo{OK: true, OS: "Debian", CPUs: 2}}
	model.detailMode = true
	model.height = 20

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
	next := updated.(ServerModel)
	if next.detailScroll != 1 {
		t.Fatalf("detailScroll = %d", next.detailScroll)
	}
	updated, _ = next.Update(tea.KeyMsg{Type: tea.KeyEsc})
	next = updated.(ServerModel)
	if next.detailMode {
		t.Fatal("detail mode did not close")
	}
	if next.detailScroll != 0 {
		t.Fatalf("detailScroll = %d", next.detailScroll)
	}
}

func TestServerDetailKeyWithoutSelectionReportsStatus(t *testing.T) {
	model := testServerModel(t)
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	next := updated.(ServerModel)
	if next.detailMode {
		t.Fatal("detail mode opened without a selected server")
	}
	if next.status != "no server selected" {
		t.Fatalf("status = %q", next.status)
	}
}

func TestScheduleCheckPersistsSequence(t *testing.T) {
	model := testServerModel(t)
	model.checkSeq = 3
	next, cmd := model.scheduleCheck()
	if next.checkSeq != 4 {
		t.Fatalf("checkSeq = %d, want 4", next.checkSeq)
	}
	if cmd == nil {
		t.Fatal("scheduleCheck returned no command")
	}
}

func TestServerCheckTickStartsCheck(t *testing.T) {
	model := testServerModel(t)
	model.hits = []servers.Hit{{Server: servers.Server{Name: "web01"}}}
	model.cursor = 0
	model, _ = model.scheduleCheck()
	updated, cmd := model.Update(serverCheckTickMsg{seq: model.checkSeq})
	if cmd == nil {
		t.Fatal("expected a check command")
	}
	next := updated.(ServerModel)
	if !next.checking || next.checkName != "web01" {
		t.Fatalf("check did not start: checking=%v name=%q", next.checking, next.checkName)
	}
}

func TestServerAddVMForm(t *testing.T) {
	var saved map[string]any
	model := NewServers(ServerOptions{
		SaveServer: func(item map[string]any) error {
			saved = item
			return nil
		},
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	updated, _ = updated.Update(keyRunes("a"))
	next := updated.(ServerModel)
	if next.form == nil {
		t.Fatal("a did not open the VM form")
	}
	next.form.fields[0].input.SetValue("db01")
	next.form.fields[4].input.SetValue("10.0.0.12")
	next.form.fields[5].input.SetValue("deploy")
	next.form.fields[10].checked = true
	next.form.fields[12].input.SetValue("db, prod")
	updated, _ = next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next = updated.(ServerModel)
	if next.form != nil {
		t.Fatalf("form still open: %s", next.form.err)
	}
	if saved["name"] != "db01" || saved["host"] != "10.0.0.12" || saved["disable_metrics"] != true {
		t.Fatalf("saved = %+v", saved)
	}
}

func TestServerDeleteConfirmation(t *testing.T) {
	var deleted string
	model := NewServers(ServerOptions{
		DeleteServer: func(name string) error {
			deleted = name
			return nil
		},
	})
	model.hits = []servers.Hit{{Server: servers.Server{Name: "web01"}}}
	updated, _ := model.Update(keyRunes("D"))
	next := updated.(ServerModel)
	if next.confirmDelete != "web01" {
		t.Fatalf("confirmDelete = %q", next.confirmDelete)
	}
	updated, _ = next.Update(keyRunes("y"))
	next = updated.(ServerModel)
	if deleted != "web01" || next.confirmDelete != "" {
		t.Fatalf("deleted=%q confirm=%q", deleted, next.confirmDelete)
	}
}

func TestServerFormNavigatesWithArrows(t *testing.T) {
	model := NewServers(ServerOptions{})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	updated, _ = updated.Update(keyRunes("a"))
	server := updated.(ServerModel)
	if server.form == nil || server.form.focus != 0 {
		t.Fatalf("form focus = %+v", server.form)
	}
	updated, _ = server.Update(tea.KeyMsg{Type: tea.KeyDown})
	server = updated.(ServerModel)
	if server.form.focus != 1 {
		t.Fatalf("down focus = %d", server.form.focus)
	}
	updated, _ = server.Update(tea.KeyMsg{Type: tea.KeyUp})
	server = updated.(ServerModel)
	if server.form.focus != 0 {
		t.Fatalf("up focus = %d", server.form.focus)
	}
}
