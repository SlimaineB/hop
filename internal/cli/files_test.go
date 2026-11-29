package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/SlimaineB/hop/internal/files"
)

func fileTestCommand() (*cobra.Command, *bytes.Buffer, *bytes.Buffer) {
	cmd := &cobra.Command{}
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	return cmd, &out, &errOut
}

func TestWriteFileEntriesTable(t *testing.T) {
	cmd, out, errOut := fileTestCommand()
	entries := []files.Entry{
		{Source: "local", Type: "local", Name: "build", IsDir: true, Path: "build"},
		{Source: "aws", Type: "s3", Name: "logs.txt", Size: 2048, Path: "logs.txt", ModTime: time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)},
	}
	if err := writeFileEntries(cmd, entries, []error{errors.New("slow source")}, false, 12*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"SOURCE", "local", "build/", "aws", "logs.txt", "2.0 KiB", "2026-01-02 03:04", "2 entries"} {
		if !strings.Contains(text, want) {
			t.Fatalf("table missing %q:\n%s", want, text)
		}
	}
	if !strings.Contains(errOut.String(), "slow source") {
		t.Fatalf("warning missing: %s", errOut.String())
	}
}

func TestWriteFileEntriesJSON(t *testing.T) {
	cmd, out, _ := fileTestCommand()
	entries := []files.Entry{{Source: "local", Type: "local", Name: "a.txt", Path: "a.txt", Size: 4}}
	if err := writeFileEntries(cmd, entries, []error{errors.New("boom")}, true, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Entries []files.Entry `json:"entries"`
		Errors  []string      `json:"errors"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Entries) != 1 || payload.Entries[0].Name != "a.txt" {
		t.Fatalf("entries = %+v", payload.Entries)
	}
	if len(payload.Errors) != 1 || payload.Errors[0] != "boom" {
		t.Fatalf("errors = %+v", payload.Errors)
	}
}

func TestNewFileCommandIncludesSubcommands(t *testing.T) {
	app := &App{}
	cmd := app.newFileCommand()
	if cmd.Use != "files [SOURCE[:PATH]]" {
		t.Fatalf("use = %q", cmd.Use)
	}
	aliases := map[string]bool{}
	for _, alias := range cmd.Aliases {
		aliases[alias] = true
	}
	for _, want := range []string{"file", "fs"} {
		if !aliases[want] {
			t.Fatalf("missing alias %q: %v", want, cmd.Aliases)
		}
	}
	names := map[string]bool{}
	for _, sub := range cmd.Commands() {
		names[sub.Name()] = true
	}
	for _, want := range []string{"ls", "cat", "cp", "serve"} {
		if !names[want] {
			t.Fatalf("missing subcommand %q: %v", want, names)
		}
	}
}

func TestNewS3CommandIncludesSubcommands(t *testing.T) {
	app := &App{}
	cmd := app.newS3Command()
	if cmd.Use != "s3 [SOURCE[:BUCKET[/PREFIX]]]" {
		t.Fatalf("use = %q", cmd.Use)
	}
	names := map[string]bool{}
	for _, sub := range cmd.Commands() {
		names[sub.Name()] = true
	}
	for _, want := range []string{"ls", "cat", "cp", "serve", "profiles"} {
		if !names[want] {
			t.Fatalf("missing subcommand %q: %v", want, names)
		}
	}
}
