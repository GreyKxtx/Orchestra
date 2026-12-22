package ckg

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeTree writes files (slash-separated paths) under root.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// scanned is what a first scan of root would index.
func scanned(t *testing.T, root string, exclude ...string) []string {
	t.Helper()
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	res, err := NewScannerWithIgnores(store, root, exclude).ScanChanges(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return res.ToParse
}

func indexedFiles(t *testing.T, store *Store) []string {
	t.Helper()
	files, err := store.GetAllFiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for p := range files {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

// Seen live: a workspace holding a Next.js project had 205 of its 411 indexed
// files, 92% of the nodes, from .next — the project's own .gitignore names it,
// and only the workspace root's was read.
func TestScan_BuildOutputIsNotIndexed(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"app/.gitignore":                 "/generated/\n*.gen.js\n",
		"app/page.js":                    "export function page() {}\n",
		"app/.next/server/chunk.js":      "function chunk() {}\n",
		"app/generated/api.js":           "function api() {}\n",
		"app/lib/generated/kept.js":      "function kept() {}\n",
		"app/lib/types.gen.js":           "function types() {}\n",
		"svc/target/debug/build.rs":      "fn build() {}\n",
		"svc/src/main.rs":                "fn main() {}\n",
		"ml/.venv/lib/site.py":           "def site(): pass\n",
		"ml/venv/lib/site.py":            "def site(): pass\n",
		"ml/__pycache__/x.py":            "def x(): pass\n",
		"ml/model.py":                    "def model(): pass\n",
		"web/.svelte-kit/generated/a.js": "function a() {}\n",
		"web/.nuxt/b.ts":                 "function b() {}\n",
		"android/.gradle/c.kt":           "fun c() {}\n",
	})
	want := []string{"app/lib/generated/kept.js", "app/page.js", "ml/model.py", "svc/src/main.rs"}
	if got := scanned(t, root); !slices.Equal(got, want) {
		t.Fatalf("indexed %v\nwant %v", got, want)
	}
}

// Orchestra's own .gitignore says "/orchestra", the binary beside it; the
// anchor was dropped, and cmd/orchestra was missing from the graph.
func TestScan_AnAnchoredPatternNamesOnePlace(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".gitignore":            "/orchestra\n",
		"cmd/orchestra/main.go": "package main\n\nfunc main() {}\n",
		"orchestra/x.go":        "package x\n",
	})
	if got, want := scanned(t, root), []string{"cmd/orchestra/main.go"}; !slices.Equal(got, want) {
		t.Fatalf("indexed %v, want %v", got, want)
	}
}

// A project whose source lives in a directory named like build output says so.
func TestScan_AProjectCanTakeADefaultBack(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".gitignore":      "!target/\n",
		"target/aim.go":   "package target\n",
		".next/server.js": "function server() {}\n",
	})
	if got, want := scanned(t, root), []string{"target/aim.go"}; !slices.Equal(got, want) {
		t.Fatalf("indexed %v, want %v", got, want)
	}
	// exclude_dirs is the user's own word and stays the last.
	if got := scanned(t, root, "target"); len(got) != 0 {
		t.Fatalf("indexed %v, want nothing: exclude_dirs names target", got)
	}
}

func TestScan_AFileOverTheSizeLimitIsNotIndexed(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"small.js":  "function small() {}\n",
		"bundle.js": "function bundle() {}\n" + strings.Repeat("// padding\n", maxFileBytes/11+1),
	})
	if got, want := scanned(t, root), []string{"small.js"}; !slices.Equal(got, want) {
		t.Fatalf("indexed %v, want %v", got, want)
	}
}

// A file that grew past the limit, or that an ignore file came to name, is no
// file of the graph any more — found by a walk and by a change feed alike.
func TestUpdateGraph_AFileThatBecameIgnoredLeavesTheGraph(t *testing.T) {
	for name, change := range map[string]struct {
		rel, content string
	}{
		"ignored":       {"sub/.gitignore", "d.go\n"},
		"over the size": {"sub/d.go", "package sub\n\nfunc Delta() {}\n" + strings.Repeat("// padding\n", maxFileBytes/11+1)},
	} {
		for _, watched := range []bool{false, true} {
			t.Run(name+map[bool]string{false: ", by a walk", true: ", by the feed"}[watched], func(t *testing.T) {
				root, store, orch := newIndexedTree(t)
				writeTree(t, root, map[string]string{"sub/d.go": "package sub\n\nfunc Delta() {}\n"})
				update(t, orch)
				if !hasSymbol(t, store, "Delta") {
					t.Fatal("the file was not indexed to begin with")
				}
				writeTree(t, root, map[string]string{change.rel: change.content})
				if watched {
					store.SetChangeFeed(&listFeed{pending: []string{change.rel}})
				}
				update(t, orch)
				if hasSymbol(t, store, "Delta") {
					t.Fatalf("still indexed: %v", indexedFiles(t, store))
				}
			})
		}
	}
}

// The other way round: what an ignore file no longer names comes back.
func TestUpdateGraph_AnIgnoreFileEditedUnderTheWatcher(t *testing.T) {
	root := t.TempDir()
	writeAppModule(t, root)
	writeTree(t, root, map[string]string{
		".gitignore":     "gen/\n",
		"gen/deep/d.go":  "package deep\n\nfunc Delta() {}\n",
		"src/kept.go":    "package src\n\nfunc Kept() {}\n",
		"src/dropped.go": "package src\n\nfunc Dropped() {}\n",
	})
	store, err := NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	w, err := Watch(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	store.SetChangeFeed(w)
	// A new Orchestrator per refresh, as explore makes one.
	refresh := func() { t.Helper(); update(t, NewOrchestrator(store, root)) }
	refresh()
	if want := []string{"src/dropped.go", "src/kept.go"}; !slices.Equal(indexedFiles(t, store), want) {
		t.Fatalf("indexed %v, want %v", indexedFiles(t, store), want)
	}

	writeTree(t, root, map[string]string{".gitignore": "src/dropped.go\n"})
	waitNoted(t, w, ".gitignore")
	refresh()
	if want := []string{"gen/deep/d.go", "src/kept.go"}; !slices.Equal(indexedFiles(t, store), want) {
		t.Fatalf("indexed %v, want %v", indexedFiles(t, store), want)
	}
	// The directory it let back in is followed from now on.
	writeTree(t, root, map[string]string{"gen/deep/e.go": "package deep\n\nfunc Epsilon() {}\n"})
	waitNoted(t, w, "gen/deep/e.go")
	refresh()
	if !hasSymbol(t, store, "Epsilon") {
		t.Fatal("a change in a directory that is no longer ignored was not seen")
	}
}

// The rules are git's. Each case is a tree of ignore files and paths, and git
// itself says which of the paths it ignores.
func TestIgnoreRules_AgreeWithGit(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	cases := []struct {
		name   string
		ignore map[string]string
		paths  []string // a trailing slash is a directory
	}{
		{"names at any depth", map[string]string{".gitignore": "foo\n*.log\n"},
			[]string{"foo", "a/foo", "c/foo/b.go", "food", "x.log", "a/b/y.log", "x.logs"}},
		{"anchored", map[string]string{".gitignore": "/foo\na/b\n/c/*.go\n"},
			[]string{"foo", "x/foo", "a/b/f", "x/a/b/f", "c/x.go", "c/d/x.go"}},
		{"directories only", map[string]string{".gitignore": "out/\n/top/\n"},
			[]string{"out", "a/out/f.go", "b/out/", "top/f", "x/top/f"}},
		{"negation", map[string]string{".gitignore": "*.go\n!keep.go\n"},
			[]string{"a.go", "keep.go", "sub/keep.go"}},
		{"the last pattern wins", map[string]string{".gitignore": "!a.go\n*.go\n!b.go\nb.go\n!c.go\n"},
			[]string{"a.go", "b.go", "c.go"}},
		{"negation under an excluded directory", map[string]string{".gitignore": "dir/\n!dir/keep.go\nwild/*\n!wild/keep.go\n"},
			[]string{"dir/keep.go", "dir/x.go", "wild/keep.go", "wild/x.go", "wild/sub/keep.go"}},
		{"nested files", map[string]string{".gitignore": "*.gen.go\n", "a/.gitignore": "/x.go\n!b.gen.go\n", "a/c/.gitignore": "y.go\n"},
			[]string{"x.go", "a/x.go", "a/c/x.go", "a/b.gen.go", "b.gen.go", "a/c/b.gen.go", "a/c/y.go", "a/y.go"}},
		{"a nested file cannot bring back an excluded directory", map[string]string{".gitignore": "gone/\n", "gone/.gitignore": "!x.go\n"},
			[]string{"gone/x.go"}},
		{"double stars", map[string]string{".gitignore": "**/logs\na/**/z\nend/**\nmid/**/deep/*.go\n"},
			[]string{"logs", "x/logs/f", "a/z", "a/b/z", "a/b/c/z", "b/a/z", "end/f", "end/x/f", "end/", "mid/deep/f.go", "mid/x/y/deep/f.go", "mid/x/deep/y/f.go"}},
		{"stars in a name", map[string]string{".gitignore": "a**b\nc*/d\n?x\n"},
			[]string{"ab", "azzb", "a/b", "cc/d", "c/e/d", "yx", "yyx", "/q/x"}},
		{"classes", map[string]string{".gitignore": "[ab].go\n[!c-e]1\n[^f]2\n[]x]3\n[[:digit:]]4\nq[\n"},
			[]string{"a.go", "c.go", "c1", "f1", "f2", "g2", "]3", "x3", "y3", "14", "a4", "q["}},
		{"escapes and comments", map[string]string{".gitignore": "# a comment\n\\#hash\n\\!bang\nsp\\ \ntrail   \n\\*lit\n"},
			[]string{"# a comment", "#hash", "!bang", "trail", "xlit"}},
		{"line endings, a byte order mark, blank lines", map[string]string{".gitignore": "\ufeffbom\r\n\r\nout/\r\n   \r\n*.o\r\n"},
			[]string{"bom", "out/f", "x.o", "x"}},
		{"a slash in the middle is anchored, a trailing one is not", map[string]string{"s/.gitignore": "a/b/\nc/\n/d/\n"},
			[]string{"s/a/b/f", "s/x/a/b/f", "s/x/c/f", "s/d/f", "s/x/d/f"}},
		{"odd lines", map[string]string{".gitignore": "/\n//\n!\n***\n!*\n**/x/\n"},
			[]string{"a", "b/x/f"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			home := t.TempDir()
			run := func(stdin string, args ...string) string {
				cmd := exec.Command(git, args...)
				cmd.Dir = root
				// The user's own git settings and excludes stay out of it.
				cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "XDG_CONFIG_HOME="+home,
					"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
				cmd.Stdin = strings.NewReader(stdin)
				out, err := cmd.Output()
				// check-ignore exits 1 when nothing is ignored.
				if ee, ok := err.(*exec.ExitError); err != nil && (!ok || ee.ExitCode() > 1) {
					t.Fatalf("git %v: %v", args, err)
				}
				return string(out)
			}
			run("", "init", "-q")
			writeTree(t, root, tc.ignore)
			var paths []string
			for _, p := range tc.paths {
				p = strings.TrimPrefix(p, "/")
				abs := filepath.Join(root, filepath.FromSlash(p))
				var err error
				if strings.HasSuffix(p, "/") {
					err = os.MkdirAll(abs, 0o755)
				} else if err = os.MkdirAll(filepath.Dir(abs), 0o755); err == nil {
					err = os.WriteFile(abs, nil, 0o644)
				}
				if err != nil {
					t.Logf("%q cannot be a name here: %v", p, err)
					continue
				}
				paths = append(paths, p)
			}
			ignoredByGit := map[string]bool{}
			// Git looks at the disk to tell a directory from a file.
			ask := strings.ReplaceAll(strings.Join(paths, "\x00")+"\x00", "/\x00", "\x00")
			for _, p := range strings.Split(run(ask, "check-ignore", "--no-index", "-z", "--stdin"), "\x00") {
				ignoredByGit[p] = true
			}
			rules := newIgnoreRules(root, nil)
			for _, p := range paths {
				rel := strings.TrimSuffix(p, "/")
				if got := rules.ignored(rel, strings.HasSuffix(p, "/")); got != ignoredByGit[rel] {
					t.Errorf("%q: ignored = %v, git says %v", p, got, ignoredByGit[rel])
				}
			}
		})
	}
}

// Rows that go leave their pages in the file: a graph whose build output was
// dropped stayed as large as it had been with it.
func TestUpdateGraph_ALargeRemovalShrinksTheDatabase(t *testing.T) {
	root := t.TempDir()
	writeAppModule(t, root)
	files := map[string]string{"src/kept.go": "package src\n\nfunc Kept() {}\n"}
	for i := range 40 {
		var src strings.Builder
		fmt.Fprintf(&src, "package gen%d\n", i)
		for j := range 150 {
			fmt.Fprintf(&src, "\nfunc AGeneratedFunctionWithALongName%d() { println() }\n", j)
		}
		files[fmt.Sprintf("gen/p%d/x.go", i)] = src.String()
	}
	writeTree(t, root, files)
	dbPath := filepath.Join(t.TempDir(), "ckg.db")
	store, err := NewStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	size := func() int64 {
		t.Helper()
		// What the file is once the journal is folded into it.
		if _, err := store.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(dbPath)
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	orch := NewOrchestrator(store, root)
	update(t, orch)
	before := size()
	writeTree(t, root, map[string]string{".gitignore": "gen/\n"})
	update(t, orch)
	if after := size(); after > before/4 {
		t.Fatalf("the database is %d bytes after 40 of its 41 files left, and was %d with them", after, before)
	}
	if want := []string{"src/kept.go"}; !slices.Equal(indexedFiles(t, store), want) || !hasSymbol(t, store, "Kept") {
		t.Fatalf("indexed %v, want %v", indexedFiles(t, store), want)
	}
}
