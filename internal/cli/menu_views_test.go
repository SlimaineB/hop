package cli

import (
	"strings"
	"testing"
)

func TestMenuEntriesWireEmbeddedViews(t *testing.T) {
	a := &App{}
	entries := a.menuEntries()
	want := map[string]bool{
		"all":        false,
		"pod":        false,
		"vm":         false,
		"git":        false,
		"pkg":        false,
		"issue":      false,
		"containers": false,
		"diag apps":  false,
		"file":       false,
		"s3":         false,
		"login":      false,
		"link":       false,
		"settings":   false,
		"features":   false,
		"contexts":   false,
	}
	for _, entry := range entries {
		key := strings.Join(entry.Args, " ")
		if _, ok := want[key]; !ok {
			continue
		}
		if entry.View == nil {
			t.Fatalf("entry %q has no embedded view", entry.Label)
		}
		want[key] = true
	}
	for key, found := range want {
		if !found {
			t.Fatalf("missing menu entry for %q", key)
		}
	}
}
