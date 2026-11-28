package servers

import (
	"context"
	"runtime"
	"testing"
)

func TestStatusOf(t *testing.T) {
	cases := []struct {
		name  string
		check *Check
		level string
		text  string
	}{
		{name: "nil", check: nil, level: "muted", text: "Unknown"},
		{
			name:  "machine ok",
			check: &Check{Machine: MachineInfo{OK: true}},
			level: "ok", text: "Online",
		},
		{
			name:  "ping ok despite metrics down",
			check: &Check{Metrics: HTTPCheck{URL: "http://host:9100/metrics"}, Network: NetworkInfo{Checked: true, Reachable: true}},
			level: "ok", text: "Online",
		},
		{
			name:  "health failure wins",
			check: &Check{Health: HTTPCheck{URL: "http://host/health", OK: false}, Machine: MachineInfo{OK: true}},
			level: "err", text: "Down",
		},
		{
			name:  "failed units warn",
			check: &Check{Machine: MachineInfo{OK: true, FailedUnits: []string{"api.service"}}},
			level: "warn", text: "Warning",
		},
		{
			name:  "metrics only failure is down",
			check: &Check{Metrics: HTTPCheck{URL: "http://host:9100/metrics", OK: false}},
			level: "err", text: "Down",
		},
		{
			name:  "unreachable network is down",
			check: &Check{Network: NetworkInfo{Checked: true, Reachable: false}},
			level: "err", text: "Down",
		},
		{
			name:  "disabled ssh is unknown",
			check: &Check{Machine: MachineInfo{Error: "SSH checks disabled"}},
			level: "muted", text: "Unknown",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := StatusOf(tc.check)
			if status.Level != tc.level || status.Text != tc.text {
				t.Fatalf("StatusOf = %+v, want level %q text %q", status, tc.level, tc.text)
			}
		})
	}
}

func TestIsLocalHost(t *testing.T) {
	cases := map[string]bool{
		"localhost":   true,
		"LOCALHOST":   true,
		"127.0.0.1":   true,
		"127.0.0.2":   true,
		"::1":         true,
		"[::1]":       true,
		"10.0.0.1":    false,
		"example.com": false,
		"":            false,
	}
	for host, want := range cases {
		if got := isLocalHost(host); got != want {
			t.Fatalf("isLocalHost(%q) = %t, want %t", host, got, want)
		}
	}
}

func TestCheckMachineLocal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("local machine checks require sh")
	}
	svc := New(nil)
	info := svc.checkMachine(context.Background(), Server{Name: "localhost", Host: "127.0.0.1", SSHChecks: true})
	if !info.OK {
		t.Fatalf("checkMachine = %+v", info)
	}
	if info.Hostname == "" {
		t.Fatalf("checkMachine returned no hostname: %+v", info)
	}
	if info.OS == "" {
		t.Fatalf("checkMachine returned no OS: %+v", info)
	}
	if info.CPUs <= 0 {
		t.Fatalf("checkMachine returned %d CPUs: %+v", info.CPUs, info)
	}
	if info.MemoryTotal == 0 {
		t.Fatalf("checkMachine returned no memory: %+v", info)
	}
	if info.DiskTotal == 0 {
		t.Fatalf("checkMachine returned no disk: %+v", info)
	}
}
