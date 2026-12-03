package codecount

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanCountsLanguagesAndIgnoresVendor(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"main.go":           "package main\n\n// hello\nfunc main() {}\n",
		"app.py":            "# comment\ndef run():\n    return 1\n",
		"README.md":         "# Title\n\n<!-- hidden -->\ntext\n",
		"node_modules/x.js": "var x = 1;\n",
		"static/data.bin":   "\x00\x01\x02",
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Files != 3 {
		t.Fatalf("files = %d, want 3: %+v", stats.Files, stats)
	}
	if stats.Code != 6 || stats.Comments != 3 || stats.Blanks != 2 {
		t.Fatalf("stats = %+v", stats)
	}
	if len(stats.Languages) != 3 {
		t.Fatalf("languages = %+v", stats.Languages)
	}
	if stats.Languages[0].Total < stats.Languages[len(stats.Languages)-1].Total {
		t.Fatalf("languages not sorted: %+v", stats.Languages)
	}
}
