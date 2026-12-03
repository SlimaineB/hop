package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SlimaineB/hop/internal/config"
	"github.com/SlimaineB/hop/internal/files"
)

func testFileModel(t *testing.T) (FileModel, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "logs", "app.log"), []byte("log"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Files.Sources = []config.FileSourceConfig{{Name: "local", Type: "local", Root: root}}
	service, err := files.NewFiles(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	return NewFiles(FileOptions{Service: service, Title: "files"}), root
}

func resolveListMsg(t *testing.T, cmd tea.Cmd) fileListMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("nil command")
	}
	msg := cmd()
	switch typed := msg.(type) {
	case fileListMsg:
		return typed
	case tea.BatchMsg:
		for _, sub := range typed {
			if sub == nil {
				continue
			}
			if list, ok := sub().(fileListMsg); ok {
				return list
			}
		}
	}
	t.Fatalf("unexpected message %#v", msg)
	return fileListMsg{}
}

func loadListing(t *testing.T, model FileModel, target string) FileModel {
	t.Helper()
	msg := resolveListMsg(t, model.listCmd(target))
	next, _ := model.Update(msg)
	return next.(FileModel)
}

func TestFileViewModelRenders(t *testing.T) {
	model, _ := testFileModel(t)
	model = loadListing(t, model, "")
	view := model.View()
	for _, needle := range []string{"hop", "files", "ENTRIES", "README.md", "logs/"} {
		if !strings.Contains(view, needle) {
			t.Fatalf("view missing %q: %q", needle, view)
		}
	}
}

func TestFileNavigateIntoDirectory(t *testing.T) {
	model, _ := testFileModel(t)
	model = loadListing(t, model, "")
	found := false
	for i, entry := range model.hits {
		if entry.IsDir && entry.Name == "logs" {
			model.cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("logs directory missing: %+v", model.hits)
	}
	opened, cmd := model.openSelected()
	msg := resolveListMsg(t, cmd)
	if !strings.Contains(msg.target, "logs") {
		t.Fatalf("target = %q", msg.target)
	}
	next, _ := opened.Update(msg)
	model = next.(FileModel)
	if len(model.hits) != 1 || model.hits[0].Name != "app.log" {
		t.Fatalf("hits = %+v", model.hits)
	}

	up, cmd := model.goUp()
	msg = resolveListMsg(t, cmd)
	next, _ = up.Update(msg)
	model = next.(FileModel)
	if model.target != "local:" {
		t.Fatalf("target after up = %q", model.target)
	}
	if len(model.hits) != 2 {
		t.Fatalf("hits after up = %+v", model.hits)
	}
}

func TestFileFilterAndEmpty(t *testing.T) {
	model, _ := testFileModel(t)
	model = loadListing(t, model, "")
	model.query = "readme"
	model.applyFilter("")
	if len(model.hits) != 1 || model.hits[0].Name != "README.md" {
		t.Fatalf("hits = %+v", model.hits)
	}
	model.query = "missing"
	model.applyFilter("")
	view := model.View()
	if !strings.Contains(view, "no entries match this filter") {
		t.Fatalf("view missing empty hint: %q", view)
	}
}

func TestFileCopyTarget(t *testing.T) {
	model, _ := testFileModel(t)
	model = loadListing(t, model, "")
	var copied string
	model.opts.CopyText = func(value string) error {
		copied = value
		return nil
	}
	for i, entry := range model.hits {
		if entry.Name == "README.md" {
			model.cursor = i
		}
	}
	cmd := model.copyCmd()
	if cmd == nil {
		t.Fatal("copyCmd returned nil")
	}
	cmd()
	if !strings.HasSuffix(copied, "README.md") || !strings.HasPrefix(copied, "local:") {
		t.Fatalf("copied = %q", copied)
	}
}

func TestFileInitialLoadApplies(t *testing.T) {
	model, _ := testFileModel(t)
	if !model.loading {
		t.Fatal("loading should start true when a service exists")
	}
	cmd := model.Init()
	if cmd == nil {
		t.Fatal("Init returned nil")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatalf("unexpected init message %#v", batch)
	}
	var list fileListMsg
	found := false
	for _, sub := range batch {
		if sub == nil {
			continue
		}
		if msg, ok := sub().(fileListMsg); ok {
			list = msg
			found = true
		}
	}
	if !found {
		t.Fatal("init did not produce a listing")
	}
	if list.seq != model.seq {
		t.Fatalf("seq = %d, want %d", list.seq, model.seq)
	}
	updated, _ := model.Update(list)
	next := updated.(FileModel)
	if next.loading {
		t.Fatal("loading still true after initial listing")
	}
	if len(next.hits) != 2 {
		t.Fatalf("hits = %+v", next.hits)
	}
}

func resolveCopyMsg(t *testing.T, cmd tea.Cmd) fileCopyMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("nil command")
	}
	msg := cmd()
	switch typed := msg.(type) {
	case fileCopyMsg:
		return typed
	case tea.BatchMsg:
		for _, sub := range typed {
			if sub == nil {
				continue
			}
			if copied, ok := sub().(fileCopyMsg); ok {
				return copied
			}
		}
	}
	t.Fatalf("unexpected message %#v", msg)
	return fileCopyMsg{}
}

func TestFileMarkAndPasteCopies(t *testing.T) {
	model, root := testFileModel(t)
	model = loadListing(t, model, "")
	for i, entry := range model.hits {
		if entry.Name == "README.md" {
			model.cursor = i
			break
		}
	}
	marked, _ := model.markCopy()
	model = marked.(FileModel)
	if model.copySource == nil {
		t.Fatal("copy source was not marked")
	}

	model = loadListing(t, model, "local:logs")
	pasted, cmd := model.pasteCopy()
	model = pasted.(FileModel)
	if !model.copying {
		t.Fatal("copying should be true")
	}
	msg := resolveCopyMsg(t, cmd)
	if msg.err != nil {
		t.Fatalf("copy: %v", msg.err)
	}
	if msg.result.Objects != 1 || msg.result.Bytes != 5 {
		t.Fatalf("result = %+v", msg.result)
	}
	next, _ := model.Update(msg)
	model = next.(FileModel)
	if model.copying {
		t.Fatal("copying should be false")
	}
	data, err := os.ReadFile(filepath.Join(root, "logs", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello" {
		t.Fatalf("copied data = %q", data)
	}
}

func TestFilePasteRequiresMarkAndTarget(t *testing.T) {
	model, _ := testFileModel(t)
	model = loadListing(t, model, "")
	next, _ := model.pasteCopy()
	model = next.(FileModel)
	if !strings.Contains(model.status, "press c") {
		t.Fatalf("status = %q", model.status)
	}
}

func TestFileRootShowsSourcesWhenMultiple(t *testing.T) {
	first := t.TempDir()
	second := t.TempDir()
	if err := os.WriteFile(filepath.Join(first, "one.txt"), []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(second, "two.txt"), []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Files.Sources = []config.FileSourceConfig{
		{Name: "first", Type: "local", Root: first},
		{Name: "second", Type: "local", Root: second},
	}
	service, err := files.NewFiles(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	model := NewFiles(FileOptions{Service: service, Title: "files"})
	model = loadListing(t, model, "")
	if len(model.hits) != 2 {
		t.Fatalf("root hits = %+v", model.hits)
	}
	for _, entry := range model.hits {
		if !entry.IsDir || fileEntryTarget(entry) != entry.Name+":" {
			t.Fatalf("source entry = %+v", entry)
		}
	}

	model.cursor = 0
	opened, cmd := model.openSelected()
	msg := resolveListMsg(t, cmd)
	if msg.target != "first:" && msg.target != "second:" {
		t.Fatalf("target = %q", msg.target)
	}
	next, _ := opened.Update(msg)
	model = next.(FileModel)
	if len(model.hits) != 1 || !strings.HasSuffix(model.hits[0].Name, ".txt") {
		t.Fatalf("source hits = %+v", model.hits)
	}
}

func TestFileGoUpPastLocalRoot(t *testing.T) {
	model, root := testFileModel(t)
	model = loadListing(t, model, "")
	up, cmd := model.goUp()
	msg := resolveListMsg(t, cmd)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	next, _ := up.Update(msg)
	model = next.(FileModel)
	want := filepath.Dir(root)
	if model.target != "local:"+filepath.ToSlash(want) {
		t.Fatalf("target after up = %q, want local:%s", model.target, filepath.ToSlash(want))
	}
	if len(model.hits) == 0 {
		t.Fatal("expected parent directory entries")
	}
}
