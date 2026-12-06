package doctor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SlimaineB/hop/internal/config"
)

func TestRunOffline(t *testing.T) {
	dir := t.TempDir()
	kubeconfig := filepath.Join(dir, "kubeconfig")
	if err := os.WriteFile(kubeconfig, []byte(`
apiVersion: v1
kind: Config
clusters:
  - name: dev
    cluster:
      server: https://127.0.0.1:6443
contexts:
  - name: dev
    context:
      cluster: dev
      user: dev
current-context: dev
users:
  - name: dev
    user:
      token: test
`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Kube: config.Kube{Kubeconfigs: []string{kubeconfig}},
		Apps: []config.AppConfig{{Name: "api"}},
	}
	report := Run(context.Background(), cfg, filepath.Join(dir, "config.yaml"), Options{})
	if report.Errors != 0 {
		t.Fatalf("unexpected errors: %+v", report.Checks)
	}
	if report.Warnings == 0 {
		t.Fatalf("expected an app probe warning: %+v", report.Checks)
	}
	check := findCheck(report, "kubeconfig")
	if check == nil || check.Status != OK || !strings.Contains(check.Detail, "1 context") {
		t.Fatalf("kubeconfig check = %+v", check)
	}
	if check := findCheck(report, "kubernetes-online"); check == nil || check.Status != Skip {
		t.Fatalf("online check = %+v", check)
	}
	if check := findCheck(report, "apps"); check == nil || check.Status != Warning {
		t.Fatalf("apps check = %+v", check)
	}
}

func TestRunReportsMissingKubeconfig(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	cfg := &config.Config{Kube: config.Kube{Kubeconfigs: []string{missing}}}
	report := Run(context.Background(), cfg, "", Options{})
	if report.Errors == 0 {
		t.Fatalf("expected a missing kubeconfig error: %+v", report.Checks)
	}
	check := findCheck(report, "kubeconfig")
	if check == nil || check.Status != Error || !strings.Contains(check.Detail, "missing") {
		t.Fatalf("kubeconfig check = %+v", check)
	}
}

func TestRunOnlineUsesTimeout(t *testing.T) {
	cfg := &config.Config{}
	report := Run(context.Background(), cfg, "", Options{Online: true, Timeout: 10 * time.Millisecond})
	if !report.Online {
		t.Fatal("online flag not propagated")
	}
	if check := findCheck(report, "apps-online"); check == nil || check.Status != Skip {
		t.Fatalf("apps online = %+v", check)
	}
}

func findCheck(report Report, id string) *Check {
	for i := range report.Checks {
		if report.Checks[i].ID == id {
			return &report.Checks[i]
		}
	}
	return nil
}
