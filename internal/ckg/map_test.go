package ckg

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func indexed(t testing.TB, files map[string]string, ignores ...string) (*Orchestrator, string) {
	t.Helper()
	root := t.TempDir()
	writeProject(t, root, files)
	store, err := NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	o := NewOrchestratorWithIgnores(store, root, ignores)
	if err := o.UpdateGraph(context.Background()); err != nil {
		t.Fatal(err)
	}
	return o, root
}

func TestFolderLinks_SeeAGoImportWithoutCalls(t *testing.T) {
	o, _ := indexed(t, map[string]string{
		"go.mod":          "module x\n",
		"a/one.go":        "package a\n\nimport _ \"x/b\"\n",
		"a/two.go":        "package a\n\nimport _ \"x/b\"\nimport _ \"fmt\"\n",
		"b/b.go":          "package b\n",
		"main.go":         "package main\n\nimport _ \"x/a\"\n\nfunc main() {}\n",
		"c/x.ts":          "import \"./y\";\nimport \"react\";\nimport \"./gone\";\n",
		"c/y.ts":          "export const y = 1;\n",
		"testdata/t/t.go": "package t\n\nimport _ \"x/b\"\n",
	})
	got, err := o.FolderLinks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// The root is "."; a folder has no link to itself (c), and fixtures none.
	want := []FolderLink{{Source: ".", Target: "a", Weight: 1}, {Source: "a", Target: "b", Weight: 2}}
	if !slices.Equal(got, want) {
		t.Fatalf("folder links = %+v, want %+v", got, want)
	}

	m, err := o.FileMap(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Graph.Nodes) == 0 || !slices.Equal(m.Folders, want) {
		t.Fatalf("file map: %d nodes, links %+v", len(m.Graph.Nodes), m.Folders)
	}
}

func TestFileSizes_FollowTheDisk(t *testing.T) {
	ctx := context.Background()
	o, root := indexed(t, map[string]string{
		"a.py":   "x = 1\ny = 2\n",
		"b/b.py": "x = 1\r\ny = 2",
		"e.py":   "",
	})
	sizes := func() map[string]FileSize {
		got, err := o.FileSizes(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	want := map[string]FileSize{"a.py": {Lines: 2, Bytes: 12}, "b/b.py": {Lines: 2, Bytes: 12}, "e.py": {}}
	for range 2 { // read, then remembered
		got := sizes()
		if len(got) != len(want) {
			t.Fatalf("sizes = %+v", got)
		}
		for p, w := range want {
			if got[p] != w {
				t.Errorf("%s = %+v, want %+v", p, got[p], w)
			}
		}
	}
	writeProject(t, root, map[string]string{"a.py": "x = 1\ny = 2\nz = 3\n"})
	if err := os.Remove(filepath.Join(root, "b", "b.py")); err != nil {
		t.Fatal(err)
	}
	got := sizes() // before any pass: the graph still has both
	if got["a.py"] != (FileSize{Lines: 3, Bytes: 18}) {
		t.Errorf("a changed file = %+v", got["a.py"])
	}
	if _, there := got["b/b.py"]; there {
		t.Errorf("a file that is gone has a size: %+v", got["b/b.py"])
	}
	if n := len(o.store.sizes); n != 2 {
		t.Errorf("remembered %d files, want 2", n)
	}
}

// linkOut makes link a directory link to target, a junction on Windows.
func linkOut(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
		t.Cleanup(func() { _ = os.Remove(link) })
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestOtherFiles(t *testing.T) {
	ctx := context.Background()
	o, root := indexed(t, map[string]string{
		".gitignore":                "*.log\n",
		"README.md":                 "# x\n",
		"docs/a.yml":                "a: 1\n",
		"a.py":                      "x = 1\n",
		"big.py":                    strings.Repeat("x = 1\n", maxFileBytes/6+1),
		"testdata/t.py":             "x = 1\n",
		"run.log":                   "log",
		".git/config":               "[core]",
		".orchestra/plan.json":      "{}",
		".orchestra.env":            "KEY=1",
		"docs/.orchestra.local.yml": "key: 1",
		"node_modules/m/readme.md":  "m",
		"private/notes.md":          "n",
		"deep/er/notes.md":          "n",
	}, "private")
	outside := t.TempDir()
	writeProject(t, outside, map[string]string{"out.md": "o"})
	linkOut(t, outside, filepath.Join(root, "link"))
	// A link to a file out of the project, where links can be made.
	if err := os.Symlink(filepath.Join(outside, "out.md"), filepath.Join(root, "linked.md")); err != nil {
		t.Logf("the case of a link to a file is not checked here: %v", err)
	}

	m, err := o.FileMap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, truncated, err := o.OtherFiles(ctx, m, MaxOtherFiles)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range got {
		paths = append(paths, f.Path)
	}
	// Folder by folder from the root, so that a cut list keeps the top.
	want := []string{".gitignore", "README.md", "big.py", "docs/a.yml", "testdata/t.py", "deep/er/notes.md"}
	if truncated || !slices.Equal(paths, want) {
		t.Fatalf("other files = %v (truncated %v), want %v", paths, truncated, want)
	}
	if got[1].Bytes != 4 {
		t.Errorf("README.md = %d bytes", got[1].Bytes)
	}

	cut, truncated, err := o.OtherFiles(ctx, m, 2)
	if err != nil || !truncated || len(cut) != 2 {
		t.Fatalf("cut to 2: %d files, truncated %v, %v", len(cut), truncated, err)
	}
	all, truncated, err := o.OtherFiles(ctx, m, len(want))
	if err != nil || truncated || len(all) != len(want) {
		t.Fatalf("a list that just fits: %d files, truncated %v, %v", len(all), truncated, err)
	}
	if MaxOtherFiles != 20000 {
		t.Errorf("MaxOtherFiles = %d", MaxOtherFiles)
	}
}

// Whether there is anything to call "other" is judged with the files the list
// is judged by: a first pass that lands between the two changes neither.
func TestOtherFiles_AFirstPassAfterTheMap(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeProject(t, root, map[string]string{"a.py": "x = 1\n", "README.md": "x"})
	o := NewOrchestrator(newTestStore(t), root)
	m, err := o.FileMap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.UpdateGraph(ctx); err != nil {
		t.Fatal(err)
	}
	got, truncated, err := o.OtherFiles(ctx, m, MaxOtherFiles)
	if err != nil || truncated || len(got) != 0 {
		t.Errorf("of a map taken before the first pass: %+v, %v", got, err)
	}
}
