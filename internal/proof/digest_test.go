package proof

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/ops"
)

// project is a folder with a store and a view, checked the way the core does:
// the code is measured, the result recorded, the status worked out from both.
type project struct {
	t     *testing.T
	root  string
	tree  *Tree
	store *Store
}

func newProject(t *testing.T, files map[string]string) *project {
	t.Helper()
	p := &project{t: t, root: t.TempDir()}
	for path, text := range files {
		p.write(path, text)
	}
	p.reopen(p.root)
	return p
}

// testKey is the key of this computer.
var testKey = []byte("0123456789abcdef0123456789abcdef")

// reopen looks at the project from root, which leads to it.
func (p *project) reopen(root string, tracked ...string) {
	p.t.Helper()
	var err error
	if p.tree, err = OpenTree(root, []string{"node_modules", "gen/out"}, tracked); err != nil {
		p.t.Fatal(err)
	}
	if p.store, err = OpenStore(root, testKey); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) write(path, text string) {
	p.t.Helper()
	abs := filepath.Join(p.root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) measure(v View, c Claim) Code {
	p.t.Helper()
	code, err := Measure(context.Background(), v, c)
	if err != nil {
		p.t.Fatal(err)
	}
	return code
}

// check records a result for the claim; during is what happens while it runs.
func (p *project) check(v View, c Claim, res Result, during func()) {
	p.t.Helper()
	r := Record{Task: "ORC-1", Item: "i1", Claim: c.Digest(), Result: res, At: time.Now()}
	if c.Kind != Command {
		r.ConfirmedBy = Person
	}
	before := p.measure(v, c)
	if during != nil {
		during()
	}
	r.Measured(before, p.measure(v, c))
	if err := p.store.Put(r, nil); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) status(v View, c Claim) Status {
	p.t.Helper()
	now, err := CodeDigest(context.Background(), v, c)
	if err != nil {
		p.t.Fatal(err)
	}
	r, _ := p.store.Latest("ORC-1", "i1")
	return StatusOf(&c, r, now)
}

func (p *project) want(v View, c Claim, want Status, when string) {
	p.t.Helper()
	if got := p.status(v, c); got != want {
		p.t.Errorf("%s: %q, want %q", when, got, want)
	}
}

var goTest = Claim{Kind: Command, Command: "go test ./..."}

func sources() map[string]string {
	return map[string]string{
		"main.go": "package main\n", "lib/a.go": "package lib\n", "lib2/b.go": "package lib2\n",
		"README.md": "hello\n", ".gitignore": "dist/\n*.tsbuildinfo\n",
	}
}

func TestStatus_CodeChangeMakesItStale(t *testing.T) {
	changes := map[string]func(p *project){
		"edited":  func(p *project) { p.write("lib/a.go", "package lib // new\n") },
		"added":   func(p *project) { p.write("lib/new.go", "package lib\n") },
		"deleted": func(p *project) { _ = os.Remove(filepath.Join(p.root, "main.go")) },
		"renamed": func(p *project) {
			_ = os.Rename(filepath.Join(p.root, "main.go"), filepath.Join(p.root, "main2.go"))
		},
		"ignore rules": func(p *project) { p.write(".gitignore", "dist/\n") },
	}
	for name, change := range changes {
		for _, res := range []Result{Passed, Failed} {
			p := newProject(t, sources())
			p.check(p.tree, goTest, res, nil)
			p.want(p.tree, goTest, Status(res), "before")
			change(p)
			p.want(p.tree, goTest, StatusStale, name)
		}
	}
}

// Same size, written at once after it was read: the time alone may not tell.
func TestStatus_ChangeWithinOneTickIsSeen(t *testing.T) {
	p := newProject(t, sources())
	path := filepath.Join(p.root, "main.go")
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	p.check(p.tree, goTest, Passed, nil)
	p.write("main.go", "package niam\n")
	if err := os.Chtimes(path, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	p.want(p.tree, goTest, StatusStale, "rewritten in the same tick")
}

func TestStatus_AcceptingAnEditDoesNot(t *testing.T) {
	files := sources()
	files["old.go"] = "package main\n"
	files["kept/tool.log"] = "x\n"
	p := newProject(t, files)
	edits := []Edit{
		{Path: "lib/a.go", Content: []byte("package lib // waiting\n")},
		{Path: "lib/new/c.go", Content: []byte("package c\n")},
		{Path: "old.go", Deleted: true},
		// Left out of the code before the accept as after it.
		{Path: "dist/app.js", Content: []byte("built\n")},
		{Path: "node_modules/x/index.js", Content: []byte("x\n")},
		// Rules that wait hold for the view they wait in.
		{Path: ".gitignore", Content: []byte("dist/\n*.tsbuildinfo\n*.log\n")},
	}
	waiting := p.tree.With(edits)
	p.check(waiting, goTest, Passed, nil)
	p.want(waiting, goTest, StatusPassed, "while the edits wait")
	p.want(p.tree, goTest, StatusStale, "without the edits")
	var in []ops.AnyOp
	for _, e := range edits {
		if e.Deleted {
			if err := os.Remove(filepath.Join(p.root, e.Path)); err != nil {
				t.Fatal(err)
			}
			continue
		}
		in = append(in, ops.AnyOp{Op: ops.OpFileWriteAtomic, Path: e.Path, WriteAtomic: &ops.WriteAtomicOp{
			Op: ops.OpFileWriteAtomic, Path: e.Path, Content: string(e.Content),
		}})
	}
	// As the clients accept: through the applier, with a copy of what was there.
	if _, err := applier.ApplyAnyOps(p.root, in, applier.ApplyOptions{Backup: true, BackupSuffix: ".orchestra.bak"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.root, "lib", "a.go.orchestra.bak")); err != nil {
		t.Fatal("no backup was made, the test measures nothing:", err)
	}
	p.want(p.tree, goTest, StatusPassed, "accepted")
}

func TestStatus_ReadmeDoesNot(t *testing.T) {
	p := newProject(t, sources())
	p.check(p.tree, goTest, Passed, nil)
	p.write("README.md", "other words\n")
	p.write("docs/PLAN.MD", "new\n")
	p.write("tasks/ORC-1.md", "- [x] done\n")
	p.write(".orchestra/state.json", "{}")
	p.write(".git/index", "x")
	p.write("node_modules/a/index.js", "x")
	p.write("gen/out/a.go", "package out")
	p.want(p.tree, goTest, StatusPassed, "after texts and records")
	p.write("gen/a.go", "package gen")
	p.want(p.tree, goTest, StatusStale, "after a file beside an excluded folder")
}

func TestStatus_BuildOutputDoesNot(t *testing.T) {
	p := newProject(t, sources())
	p.check(p.tree, goTest, Passed, func() {
		p.write("dist/app.js", "built\n")
		p.write("lib/x.tsbuildinfo", "{}")
	})
	p.want(p.tree, goTest, StatusPassed, "the run built what git ignores")
	if r, ok := p.store.Latest("ORC-1", "i1"); !ok || r.Reason != "" {
		t.Errorf("the record gives a reason: %+v", r)
	}
}

func TestStatus_RunThatChangedTheCodeIsStaleForGood(t *testing.T) {
	p := newProject(t, sources())
	p.check(p.tree, goTest, Passed, func() {
		p.write("lib/a.go", "package lib // formatted\n")
		p.write("lib/snap.txt", "new\n")
	})
	p.want(p.tree, goTest, StatusStale, "right after")
	r, ok := p.store.Latest("ORC-1", "i1")
	if !ok || !strings.Contains(r.Reason, "lib/a.go") || !strings.Contains(r.Reason, "lib/snap.txt") {
		t.Fatalf("the reason does not name the files: %+v", r)
	}
	// Put back as it was, the code is still not what was run to the end.
	p.write("lib/a.go", sources()["lib/a.go"])
	_ = os.Remove(filepath.Join(p.root, "lib", "snap.txt"))
	p.want(p.tree, goTest, StatusStale, "after a revert")
}

func TestStatus_ScopeNarrowsWhatCounts(t *testing.T) {
	p := newProject(t, sources())
	c := goTest
	c.Scope = []string{"lib", "main.go"}
	p.check(p.tree, c, Passed, nil)
	p.write("lib2/b.go", "package lib2 // new\n") // a name that only begins like it
	p.want(p.tree, c, StatusPassed, "outside the scope")
	p.write("lib/deep/x.go", "package deep\n")
	p.want(p.tree, c, StatusStale, "inside the scope")

	// A scope that names nothing would never grow old.
	c.Scope = []string{"lib", "lbi"}
	p.check(p.tree, c, Passed, nil)
	p.want(p.tree, c, StatusStale, "a scope with a misspelled folder")
	if r, _ := p.store.Latest("ORC-1", "i1"); r == nil || !strings.Contains(r.Reason, "lbi") {
		t.Errorf("the reason does not name it: %+v", r)
	}
}

func TestStatus_PlaceInCode(t *testing.T) {
	c := Claim{Kind: Place, Path: "lib/a.go", Quote: "func A() {\n\treturn\n}"}
	text := "package lib\n\n" + c.Quote + "\n"
	p := newProject(t, map[string]string{"lib/a.go": text, "main.go": "package main\n"})
	p.check(p.tree, c, Passed, nil)
	p.want(p.tree, c, StatusPassed, "as confirmed")
	for name, step := range map[string]struct {
		text string
		want Status
	}{
		"lines moved":           {"package lib\n\n// more\n\n" + c.Quote + "\n\nvar x int\n", StatusPassed},
		"windows line endings":  {strings.ReplaceAll(text, "\n", "\r\n"), StatusPassed},
		"the quote edited":      {strings.Replace(text, "return", "return nil", 1), StatusStale},
		"a second same quote":   {text + c.Quote + "\n", StatusStale},
		"everything is removed": {"", StatusStale},
	} {
		p.write("lib/a.go", step.text)
		p.want(p.tree, c, step.want, name)
	}
	p.write("lib/a.go", text)
	p.write("main.go", "package main // new\n")
	p.want(p.tree, c, StatusPassed, "another file edited")
	if err := os.Remove(filepath.Join(p.root, "lib", "a.go")); err != nil {
		t.Fatal(err)
	}
	p.want(p.tree, c, StatusStale, "the file is gone")
	// Confirmed when there was nothing to see, it proves nothing.
	p.check(p.tree, c, Passed, nil)
	p.want(p.tree, c, StatusStale, "confirmed without the file")

	overlapping := Claim{Kind: Place, Path: "b.txt", Quote: "aba"}
	p.write("b.txt", "ababa")
	if d, err := CodeDigest(context.Background(), p.tree, overlapping); err != nil || d != "" {
		t.Errorf("two overlapping quotes are taken for one: %q, %v", d, err)
	}
}

func TestCodeDigest_ReadsOnlyWhatChanged(t *testing.T) {
	p := newProject(t, sources())
	old := time.Now().Add(-time.Hour)
	for path := range sources() {
		if err := os.Chtimes(filepath.Join(p.root, filepath.FromSlash(path)), old, old); err != nil {
			t.Fatal(err)
		}
	}
	var opened []string
	p.tree.open = func(path string) (*os.File, error) {
		opened = append(opened, filepath.Base(path))
		return os.Open(path)
	}
	digest := func() string {
		t.Helper()
		opened = nil
		d, err := CodeDigest(context.Background(), p.tree, goTest)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	first := digest()
	if len(opened) != 4 || first == "" {
		t.Fatalf("the first count read %v", opened)
	}
	if again := digest(); again != first || len(opened) != 0 {
		t.Fatalf("the second count read %v", opened)
	}
	p.write("main.go", "package main // new\n")
	if digest(); !slices.Equal(opened, []string{"main.go"}) {
		t.Fatalf("after one edit it read %v", opened)
	}
}

// A tree that could not be read whole has no digest.
func TestCodeDigest_FailsRatherThanLeavesOut(t *testing.T) {
	p := newProject(t, sources())
	p.tree.open = func(path string) (*os.File, error) {
		if filepath.Base(path) == "a.go" {
			return nil, os.ErrPermission
		}
		return os.Open(path)
	}
	if d, err := CodeDigest(context.Background(), p.tree, goTest); err == nil || d != "" {
		t.Errorf("an unreadable file is passed over: %q, %v", d, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := CodeDigest(ctx, p.tree, goTest); err == nil {
		t.Error("a cancelled count gave a digest")
	}
	if _, err := CodeDigest(context.Background(), p.tree.With([]Edit{{Path: "../x.go"}}), goTest); err == nil {
		t.Error("an edit outside the project was counted")
	}
}

func TestTree_LinkCountsByWhereItLeads(t *testing.T) {
	p := newProject(t, sources())
	outside := t.TempDir()
	link := filepath.Join(p.root, "shared")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("no links here:", err)
	}
	p.check(p.tree, goTest, Passed, nil)
	p.want(p.tree, goTest, StatusPassed, "with a link")
	if err := os.WriteFile(filepath.Join(outside, "x.go"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.want(p.tree, goTest, StatusPassed, "what is behind the link is not the project")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	p.want(p.tree, goTest, StatusStale, "it leads elsewhere")
	if _, err := p.tree.Read(context.Background(), "shared/x.go"); err == nil {
		t.Error("read through a link out of the project")
	}
}
