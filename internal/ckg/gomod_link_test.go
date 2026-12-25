package ckg

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A go.mod that is a link out of the project is not read: the folder is one
// without a go.mod, and the pass goes on. One that leads to a file of the
// project counts.
func TestUpdateGraph_AGoModThatIsALink(t *testing.T) {
	outside, root := t.TempDir(), t.TempDir()
	writeTree(t, outside, map[string]string{"go.mod": "module ex.com/outside\n"})
	writeTree(t, root, map[string]string{
		"go.mod":      "module ex.com/m\n",
		"out/o.go":    "package o\n",
		"in/i.go":     "package i\n",
		"in/real.mod": "module ex.com/in\n",
	})
	for link, to := range map[string]string{
		"out/go.mod": filepath.Join(outside, "go.mod"),
		"in/go.mod":  filepath.Join(root, "in", "real.mod"),
	} {
		if err := os.Symlink(to, filepath.Join(root, filepath.FromSlash(link))); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	orch := NewOrchestrator(store, root)
	update(t, orch)
	files, err := orch.ProjectFiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range files {
		got[f.Path] = f.Module
	}
	if len(got) != 2 || got["out/o.go"] != "ex.com/m" || got["in/i.go"] != "ex.com/in" {
		t.Errorf("%v", got)
	}
}
