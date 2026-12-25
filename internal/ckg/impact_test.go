package ckg

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// impactOf changes files of an indexed tree, in memory alone: "" deletes one.
func impactOf(t *testing.T, root string, orch *Orchestrator, opts ImpactOptions, edits map[string]string) *Impact {
	t.Helper()
	var changes []FileChange
	for path, after := range edits {
		c := FileChange{Path: path, After: []byte(after), Deleted: after == ""}
		before, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			c.Created = true
		}
		c.Before = before
		changes = append(changes, c)
	}
	got, err := orch.Impact(context.Background(), changes, opts)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// said is an impact's files as "depth via path: symbols".
func said(i *Impact) []string {
	out := []string{}
	for _, f := range i.Files {
		s := fmt.Sprintf("%d %s %s", f.Depth, f.Via, f.Path)
		if len(f.Symbols) > 0 {
			s += ": " + strings.Join(f.Symbols, " ")
		}
		out = append(out, s)
	}
	return out
}

func changedNames(i *Impact) []string {
	out := []string{}
	for _, s := range i.Changed {
		out = append(out, fmt.Sprintf("%s:%d %s %s", s.File, s.Line, s.Name, s.Change))
	}
	return out
}

func wantImpact(t *testing.T, got *Impact, changed, files []string) {
	t.Helper()
	if c := changedNames(got); !slices.Equal(c, changed) {
		t.Errorf("changed:\n got %q\nwant %q", c, changed)
	}
	if f := said(got); !slices.Equal(f, files) {
		t.Errorf("files:\n got %q\nwant %q", f, files)
	}
}

// chain is a → b → c → d → e, each in a package of its own; e calls nobody.
func chain(t *testing.T) (string, *Store, *Orchestrator) {
	files := map[string]string{"go.mod": "module ex.com/m\n", "e/e.go": "package e\n\nfunc E() {}\n"}
	for _, link := range []string{"ab", "bc", "cd", "de"} {
		from, to := link[:1], link[1:]
		files[from+"/"+from+".go"] = fmt.Sprintf("package %s\n\nimport \"ex.com/m/%s\"\n\nfunc %s() { %s.%s() }\n", from, to, strings.ToUpper(from), to, strings.ToUpper(to))
	}
	return indexTree(t, files)
}

func TestImpact_CallersOfARemovedFunction(t *testing.T) {
	root, _, orch := chain(t)
	got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{"e/e.go": "package e\n"})
	wantImpact(t, got, []string{"e/e.go:3 E removed"}, []string{"1 calls d/d.go: D", "2 calls c/c.go: C", "3 calls b/b.go: B"})
	if !got.Stopped {
		t.Error("a calls b, which is as deep as it went: there is more")
	}
	got = impactOf(t, root, orch, ImpactOptions{MaxDepth: 4}, map[string]string{"e/e.go": ""})
	wantImpact(t, got, []string{"e/e.go:3 E removed"}, []string{"1 calls d/d.go: D", "2 calls c/c.go: C", "3 calls b/b.go: B", "4 calls a/a.go: A"})
	if got.Stopped || len(got.Blind) != 0 {
		t.Errorf("stopped %v, blind %v", got.Stopped, got.Blind)
	}
	// Of the files that changed none is listed, and the way goes on through them.
	got = impactOf(t, root, orch, ImpactOptions{MaxDepth: 4}, map[string]string{"e/e.go": "", "d/d.go": "package d\n\nimport \"ex.com/m/e\"\n\n// D is.\nfunc D() { e.E() }\n"})
	wantImpact(t, got, []string{"e/e.go:3 E removed"}, []string{"2 calls c/c.go: C", "3 calls b/b.go: B", "4 calls a/a.go: A"})
}

func TestImpact_MovedLinesTouchNobody(t *testing.T) {
	files := map[string]string{
		"go.mod": "module ex.com/m\n",
		"l/l.go": "package l\n\nimport \"fmt\"\n\nconst A = 1\n\ntype T struct{ X int }\n\nfunc F() string { return fmt.Sprint(\"a  b\", A) }\n",
		"u/u.go": "package u\n\nimport \"ex.com/m/l\"\n\nfunc U() { l.F() }\n",
		"l.py":   "import os\nLIMIT = 1\ndef f(x):\n    if x:\n        x = 1\n        x = 2\n    return x\n",
		"u.py":   "from l import f\ndef u(): f(1)\n",
		"l.ts":   "import { a } from './a'\nexport const limit = 1\nexport class C { m() { return 'x' } }\n",
		"u.ts":   "import { C } from './l'\nexport function u() { return new C() }\n",
	}
	root, _, orch := indexTree(t, files)
	got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{
		"l/l.go": "// Package l moved.\npackage l\r\n\r\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nconst A = 1 // one\n\n// T is.\ntype T struct {\n\tX int\n}\n\n// F is.\nfunc F() string {\n\t// said\n\treturn fmt.Sprint(\"a  b\", A)\n}\n",
		"l.py":   "# moved\nimport os, sys\n\nLIMIT  =  1\n\n\ndef f(x):\n\n    # said\n    if x:\n        x = 1\n        x = 2\n    return x\n",
		"l.ts":   "import { a, b } from './a'\n\n/* moved */\nexport const limit = 1;\n\nexport class C {\n  // said\n  m() {\n    return 'x';\n  }\n}\n",
	})
	wantImpact(t, got, []string{}, []string{})

	// What looks as small and is a change.
	for name, edit := range map[string][2]string{
		"spaces in a string":     {"l/l.go", "a  b|a b"},
		"text of a string":       {"l.ts", "'x'|'y'"},
		"what the block holds":   {"l.py", "        x = 2|    x = 2"},
		"an operand":             {"l/l.go", ", A)|, 2)"},
		"what is returned of it": {"l.py", "return x|return 1"},
	} {
		from, to, _ := strings.Cut(edit[1], "|")
		if got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{edit[0]: strings.Replace(files[edit[0]], from, to, 1)}); len(got.Changed) != 1 {
			t.Errorf("%s: changed %q", name, changedNames(got))
		}
	}
}

func TestImpact_DiamondOnceAtTheNearestDepth(t *testing.T) {
	root, _, orch := indexTree(t, map[string]string{
		"go.mod":    "module ex.com/m\n",
		"z/z.go":    "package z\n\nfunc Z() {}\n",
		"l/l.go":    "package l\n\nimport \"ex.com/m/z\"\n\nfunc L() { z.Z() }\n",
		"r/r.go":    "package r\n\nimport \"ex.com/m/z\"\n\nfunc R() { z.Z() }\n",
		"t/t.go":    "package t\n\nimport (\n\t\"ex.com/m/l\"\n\t\"ex.com/m/r\"\n\t\"ex.com/m/z\"\n)\n\nfunc Far() { l.L(); r.R() }\n\nfunc Near() { z.Z() }\n",
		"s/s.go":    "package s\n\nimport (\n\t\"ex.com/m/l\"\n\t\"ex.com/m/r\"\n)\n\nfunc S() { l.L(); r.R() }\n",
		"none/n.go": "package none\n\nfunc N() {}\n",
	})
	edit := map[string]string{"z/z.go": "package z\n\nfunc Z() { println() }\n"}
	want := []string{"1 calls l/l.go: L", "1 calls r/r.go: R", "1 calls t/t.go: Near Far", "2 calls s/s.go: S"}
	first := impactOf(t, root, orch, ImpactOptions{}, edit)
	wantImpact(t, first, []string{"z/z.go:3 Z changed"}, want)
	if second := impactOf(t, root, orch, ImpactOptions{}, edit); !reflect.DeepEqual(first, second) {
		t.Errorf("asked again: %+v, was %+v", second, first)
	}
}

func TestImpact_CycleEnds(t *testing.T) {
	root, _, orch := indexTree(t, map[string]string{
		"go.mod": "module ex.com/m\n",
		"p/a.go": "package p\n\nfunc A() { B() }\n", "p/b.go": "package p\n\nfunc B() { C() }\n", "p/c.go": "package p\n\nfunc C() { A(); C() }\n",
	})
	got := impactOf(t, root, orch, ImpactOptions{MaxDepth: 100}, map[string]string{"p/a.go": "package p\n\nfunc A() {}\n"})
	wantImpact(t, got, []string{"p/a.go:3 A changed"}, []string{"1 calls p/c.go: C", "2 calls p/b.go: B"})
	if got.Stopped {
		t.Error("all of the circle was walked")
	}
}

func TestImpact_StopsAtItsLimitsAndSaysSo(t *testing.T) {
	files := map[string]string{"go.mod": "module ex.com/m\n", "z/z.go": "package z\n\nfunc Z() {}\n\ntype T struct{}\n"}
	for i := range 4 {
		files[fmt.Sprintf("u%d/u.go", i)] = fmt.Sprintf("package u%d\n\nimport \"ex.com/m/z\"\n\nfunc One() { z.Z() }\n\nfunc Two() { z.Z() }\n", i)
	}
	root, _, orch := indexTree(t, files)
	fn := map[string]string{"z/z.go": "package z\n\ntype T struct{}\n"}
	typ := map[string]string{"z/z.go": "package z\n\nfunc Z() {}\n\ntype T struct{ A int }\n"}
	for _, c := range []struct {
		name    string
		opts    ImpactOptions
		edit    map[string]string
		files   int
		stopped bool
	}{
		{"files", ImpactOptions{MaxFiles: 2}, fn, 2, true},
		{"as many files as there are", ImpactOptions{MaxFiles: 4}, fn, 4, false},
		{"files that import", ImpactOptions{MaxFiles: 3}, typ, 3, true},
		{"symbols", ImpactOptions{MaxSymbols: 3}, fn, 2, true},
		{"as many symbols as there are", ImpactOptions{MaxSymbols: 8}, fn, 4, false},
	} {
		got := impactOf(t, root, orch, c.opts, c.edit)
		if len(got.Files) != c.files || got.Stopped != c.stopped {
			t.Errorf("%s: %d files, stopped %v: %q", c.name, len(got.Files), got.Stopped, said(got))
		}
	}

	root, _, orch = chain(t)
	for depth, stopped := range map[int]bool{1: true, 3: true, 4: false} {
		got := impactOf(t, root, orch, ImpactOptions{MaxDepth: depth}, map[string]string{"e/e.go": ""})
		if len(got.Files) != depth || got.Stopped != stopped {
			t.Errorf("depth %d: stopped %v: %q", depth, got.Stopped, said(got))
		}
	}
	if o := (ImpactOptions{MaxDepth: 50}).normalized(); o != (ImpactOptions{6, 2000, 300}) {
		t.Errorf("limits: %+v", o)
	}
}

func TestImpact_AConstantReachesImporters(t *testing.T) {
	files := map[string]string{
		"go.mod":       "module ex.com/m\n",
		"k/k.go":       "package k\n\nconst K = 1\n\ntype T struct{ A int }\n\nfunc (T) M() {}\n\nfunc F() {}\n",
		"use/use.go":   "package use\n\nimport \"ex.com/m/k\"\n\nvar V = k.K\n",
		"far/far.go":   "package far\n\nimport \"ex.com/m/use\"\n\nvar W = use.V\n",
		"k.py":         "K = 1\n@wraps\ndef f(): pass\nclass C:\n    n = 1\n    def m(self): pass\n",
		"use.py":       "from k import K\n",
		"web/k.ts":     "export const k = 1\nexport function f() {}\nexport class C { m() {} }\n",
		"web/use.ts":   "import { k } from './k'\n",
		"web/again.ts": "export * from './k'\n",
	}
	root, _, orch := indexTree(t, files)
	goUse, pyUse, tsUse := []string{"1 imports use/use.go"}, []string{"1 imports use.py"}, []string{"1 imports web/again.ts", "1 imports web/use.ts"}
	for _, c := range []struct {
		name, file, from, to string
		changed, files       []string
	}{
		{"a constant", "k/k.go", "K = 1", "K = 2", []string{"k/k.go:3  changed"}, goUse},
		{"a type", "k/k.go", "A int", "B int", []string{"k/k.go:5 T changed"}, goUse},
		{"a type that goes", "k/k.go", "type T struct{ A int }\n", "", []string{"k/k.go:5 T removed"}, goUse},
		{"a method", "k/k.go", "M() {}", "M() { F() }", []string{"k/k.go:7 T.M changed"}, []string{}},
		{"a function", "k/k.go", "F() {}", "F() { println() }", []string{"k/k.go:9 F changed"}, []string{}},
		{"in Python", "k.py", "K = 1", "K = 2", []string{"k.py:1  changed"}, pyUse},
		{"what a class holds", "k.py", "n = 1", "n = 2", []string{"k.py:4 C changed"}, pyUse},
		{"a class's method", "k.py", "(self): pass", "(self): return 1", []string{"k.py:6 C.m changed"}, []string{}},
		{"a decorator", "k.py", "@wraps", "@cached", []string{"k.py:3 f changed"}, []string{}},
		{"in TypeScript", "web/k.ts", "k = 1", "k = 2", []string{"web/k.ts:1  changed"}, tsUse},
		{"a method in TypeScript", "web/k.ts", "m() {}", "m() { f() }", []string{"web/k.ts:3 C.m changed"}, []string{}},
	} {
		got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{c.file: strings.Replace(files[c.file], c.from, c.to, 1)})
		t.Run(c.name, func(t *testing.T) { wantImpact(t, got, c.changed, c.files) })
	}
	t.Run("a file that goes is imported no more", func(t *testing.T) {
		got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{"web/k.ts": ""})
		if f := said(got); !slices.Equal(f, tsUse) {
			t.Errorf("files: %q", f)
		}
	})
}

func TestImpact_ANewFileTouchesNobody(t *testing.T) {
	files := map[string]string{
		"go.mod": "module ex.com/m\n",
		"k/k.go": "package k\n\ntype T struct{}\n\nfunc F() {}\n\nfunc init() { F() }\n",
		"u/u.go": "package u\n\nimport \"ex.com/m/k\"\n\nfunc U() { k.F() }\n",
		"k.ts":   "export function f() {}\nexport class C { m() {} }\n",
		"u.ts":   "import { f } from './k'\nexport function u() { f() }\n",
		"k.py":   "def f(): pass\nclass C:\n    def m(self): pass\n",
		"u.py":   "from k import f\ndef u(): f()\n",
	}
	root, _, orch := indexTree(t, files)
	got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{
		"k/new.go": "package k\n\nconst N = 1\n\ntype N2 struct{}\n\nfunc init() { println() }\n", "new.sql": "select 1",
		// And what is new in a file that was there.
		"k/k.go": files["k/k.go"] + "\ntype Added struct{}\n\nfunc (Added) M() {}\n\nfunc G() {}\n",
		"k.ts":   strings.Replace(files["k.ts"], "m() {}", "m() {}\n  added = () => 1;\n", 1) + "export function g() {}\nexport const h = () => 1\n",
		"k.py":   files["k.py"] + "    @property\n    def added(self): pass\n@wraps\ndef g(): pass\n",
	})
	wantImpact(t, got, []string{}, []string{})
	if len(got.Blind) != 0 {
		t.Errorf("blind: %v", got.Blind)
	}
	// A function that went to another file of its package is where it was.
	got = impactOf(t, root, orch, ImpactOptions{}, map[string]string{
		"k/k.go": strings.Replace(files["k/k.go"], "func F() {}\n", "", 1), "k/f.go": "package k\n\nfunc F() {}\n",
	})
	wantImpact(t, got, []string{}, []string{})
}

func TestImpact_NamesTheLanguagesItCannotFollow(t *testing.T) {
	files := map[string]string{
		"a.css": ".a { color: red }\n", "p.html": "<p class=a>x</p>\n", "q.sql": "select 1\n", "README.md": "# a\n", "S.vue": "<script>f()</script>\n",
		"A.java": "package x;\nclass A { int n = 1; void m() {} void k() { m(); } }\n",
		"a.py":   "K = 1\n",
	}
	root, _, orch := indexTree(t, files)
	ask := func(edits map[string]string) []string { return impactOf(t, root, orch, ImpactOptions{}, edits).Blind }
	got := ask(map[string]string{
		"a.css": ".a { color: blue }\n", "p.html": "<p class=b>x</p>\n", "q.sql": "", "README.md": "# b\n", "S.vue": "<script>g()</script>\n",
		"A.java": strings.Replace(files["A.java"], "n = 1", "n = 2", 1), "a.py": "K = 2\n",
	})
	if !slices.Equal(got, []string{"css", "html", "java", "sql", "vue"}) {
		t.Errorf("blind: %v", got)
	}
	// The calls of Java are followed, its imports are not.
	if got := ask(map[string]string{"A.java": strings.Replace(files["A.java"], "m() {}", "m() { return; }", 1), "a.css": ".a {  color:  red }\n"}); len(got) != 0 {
		t.Errorf("a method and moved spaces: blind %v", got)
	}
}

func TestImpact_EndsWithItsContext(t *testing.T) {
	root, _, orch := chain(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	src, err := os.ReadFile(filepath.Join(root, "e", "e.go"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := orch.Impact(ctx, []FileChange{{Path: "e/e.go", Before: src, Deleted: true}}, ImpactOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

// The walk beside a refresh with something to write and an overlay: each wants
// the lock, the one connection, or both.
func TestImpact_BesideRefreshAndOverlay(t *testing.T) {
	root, _, orch := chain(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	change := []FileChange{{Path: "e/e.go", Before: []byte("package e\n\nconst K = 1\n\nfunc E() {}\n"), After: []byte("package e\n")}}
	done := make(chan error, 3)
	for _, job := range []func(i int) error{
		func(int) error {
			got, err := orch.Impact(ctx, change, ImpactOptions{})
			if err == nil && len(got.Files) != 3 {
				err = fmt.Errorf("files: %q", said(got))
			}
			return err
		},
		func(i int) error {
			if err := os.WriteFile(filepath.Join(root, "new.go"), []byte(fmt.Sprintf("package m\n\nfunc New%d() {}\n", i)), 0o644); err != nil {
				return err
			}
			return orch.UpdateGraph(ctx)
		},
		func(int) error {
			octx, release, err := orch.OverlayContext(ctx, []StagedFile{{Path: "e/e.go", Gone: true}}, nil)
			if err != nil {
				return err
			}
			defer release()
			if _, err := orch.Impact(octx, change, ImpactOptions{}); err == nil {
				return errors.New("asked under an overlay, it answered")
			}
			_, err = orch.ImportLinks(octx)
			return err
		},
	} {
		go func() {
			var err error
			for i := 0; i < 30 && err == nil; i++ {
				err = job(i)
			}
			done <- err
		}()
	}
	for range 3 {
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(35 * time.Second):
			t.Fatal("they wait for each other")
		}
	}
}
