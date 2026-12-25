package ckg

import (
	"context"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// overlayIsFresh compares the graph under an overlay with one made afresh from
// the same final texts. "" deletes a file.
func overlayIsFresh(t *testing.T, tree, edits map[string]string) {
	t.Helper()
	_, _, orch := indexTree(t, tree)
	after := maps.Clone(tree)
	var staged []StagedFile
	for _, p := range slices.Sorted(maps.Keys(edits)) {
		staged = append(staged, StagedFile{Path: p, Content: []byte(edits[p]), Gone: edits[p] == ""})
		after[p] = edits[p]
		if edits[p] == "" {
			delete(after, p)
		}
	}
	var got string
	underOverlay(t, orch, staged, func(ctx context.Context) (err error) {
		got, err = graphAs(ctx, orch.store.q(ctx))
		return err
	})
	_, fresh, _ := indexTree(t, after)
	if want := dumpGraph(t, fresh); got != want {
		t.Errorf("under the overlay but not fresh:\n%s\nfresh but not under the overlay:\n%s", linesOnlyIn(got, want), linesOnlyIn(want, got))
	}
}

func linesOnlyIn(a, b string) string {
	left := map[string]int{}
	for _, l := range strings.Split(b, "\n") {
		left[l]++
	}
	var out []string
	for _, l := range strings.Split(a, "\n") {
		if left[l]--; left[l] < 0 {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// What a turn's staged files make of the graph is what the graph will be once
// they are written: also for the calls and the styles of files it left alone.
func TestOverlay_IsTheGraphOfTheSameTexts(t *testing.T) {
	tree := map[string]string{
		"go.mod":       "module ex.com/m\n",
		"p/a.go":       "package p\n\ntype A struct{}\n\nfunc (A) Save() {}\n\nfunc Old() {}\n",
		"p/b.go":       "package p\n\nfunc B() { x := pick(); x.Save(); x.Late(); Missing(); Old() }\n",
		"q/q.go":       "package q\n\nimport (\n\t\"ex.com/m/later\"\n\t\"ex.com/m/p\"\n)\n\nfunc Q() { p.Old(); p.New(); later.L(); x := pick(); x.Save() }\n",
		"src/one.ts":   "export function foo() {}\nexport class Box { open() {} }\n",
		"src/use.ts":   "import { foo } from './one'\nimport { soon } from './soon'\nexport function u(b) { foo(); soon(); b.open() }\n",
		"src/other.ts": "export function lone() { foo(); wide() }\n",
		"src/wide.ts":  "export function wide() {}\n",
		"py/a.py":      "from py.b import run\ndef go():\n    run()\n    late()\n",
		"py/b.py":      "def run():\n    pass\n",
		"kt/Mail.kt":   "package com.app\n\nfun send() { deliver() }\n",
		"kt/Post.kt":   "package com.app\n\nfun deliver() {}\n",
		"web/p.html":   "<link rel=stylesheet href=s.css><p class=a id=b>x</p><script src=p.js></script><script>draw()</script>\n",
		"web/p.js":     "function draw() {}\n",
		"web/s.css":    ".a { color: red }\n",
		"web/C.jsx":    "import './s.css'\nexport function C() { return <p className=\"a b\"/> }\n",
		"web/D.jsx":    "import './new.css'\nexport function D() { return <p className=\"n\"/> }\n",
	}
	for name, edits := range map[string]map[string]string{
		"nothing but a body":                     {"p/a.go": "package p\n\ntype A struct{}\n\nfunc (A) Save() { Old() }\n\nfunc Old() {}\n"},
		"a function moved to another file":       {"src/one.ts": "export class Box { open() {} }\n", "src/three.ts": "export function foo() {}\n"},
		"its file renamed":                       {"src/one.ts": "", "src/uno.ts": tree["src/one.ts"]},
		"a file the caller imports":              {"src/soon.ts": "export function soon() {}\n"},
		"a second function of the name":          {"src/two.ts": "export function foo() {}\nexport function wide() {}\n"},
		"a function renamed":                     {"src/wide.ts": "export function broad() {}\n"},
		"a Python function already called":       {"py/c.py": "def late():\n    pass\n"},
		"a Python module renamed":                {"py/b.py": "", "py/bb.py": "def run():\n    pass\n"},
		"a Go method already called":             {"p/c.go": "package p\n\ntype C struct{}\n\nfunc (C) Late() {}\n"},
		"a second Go method of the name":         {"p/c.go": "package p\n\ntype C struct{}\n\nfunc (C) Save() {}\n"},
		"a Go method moved to another file":      {"p/a.go": "package p\n\ntype A struct{}\n\nfunc Old() {}\n", "p/c.go": "package p\n\nfunc (A) Save() {}\n"},
		"a Go method moved to another type":      {"p/a.go": "package p\n\ntype A struct{}\n\nfunc Old() {}\n", "p/c.go": "package p\n\ntype C struct{}\n\nfunc (C) Save() {}\n"},
		"Go functions already called":            {"p/c.go": "package p\n\nfunc New() {}\n\nfunc Missing() {}\n"},
		"a Go package already imported":          {"later/l.go": "package later\n\nfunc L() {}\n"},
		"a Go file renamed":                      {"p/a.go": "", "p/z.go": tree["p/a.go"]},
		"a Go package gone":                      {"p/a.go": "", "p/b.go": ""},
		"a Go file in another package":           {"p/a.go": "", "r/a.go": strings.Replace(tree["p/a.go"], "package p", "package r", 1)},
		"a function of a package":                {"kt/Post.kt": "package com.app\n\nfun other() {}\n", "kt/New.kt": "package com.app\n\nfun deliver() {}\n"},
		"a file of a package in another":         {"kt/Post.kt": "package com.far\n\nfun deliver() {}\n"},
		"a stylesheet alone":                     {"web/s.css": "p { margin: 0 }\n.b { color: red }\n"},
		"a stylesheet with its page":             {"web/s.css": ".z { color: red }\n", "web/p.html": "<link rel=stylesheet href=s.css><p class=z>x</p>\n"},
		"a stylesheet gone":                      {"web/s.css": ""},
		"a stylesheet that was imported already": {"web/new.css": ".n { color: red }\n"},
		"a script of a page":                     {"web/p.js": "function paint() {}\n", "web/q.js": "function draw() {}\n"},
		"the caller too":                         {"src/one.ts": "", "src/uno.ts": tree["src/one.ts"], "src/use.ts": "import { foo } from './uno'\nexport function u(b) { foo(); b.open() }\n"},
	} {
		t.Run(name, func(t *testing.T) { overlayIsFresh(t, tree, edits) })
	}
}

// lateCancel is a context cancelled in the middle of every statement, as the
// driver sees it: only its watcher of the statement finds the context done. The
// statement may have run to its end by then, and still it says "cancelled".
type lateCancel struct {
	context.Context
	open, done chan struct{}
}

func newLateCancel() lateCancel {
	c := lateCancel{context.Background(), make(chan struct{}), make(chan struct{})}
	close(c.done)
	return c
}

func (c lateCancel) Err() error { return context.Canceled }

func (c lateCancel) Done() <-chan struct{} {
	at := make([]uintptr, 4)
	frames := runtime.CallersFrames(at[:runtime.Callers(2, at)])
	for {
		f, more := frames.Next()
		if strings.Contains(f.Function, "interruptOnDone.func") {
			return c.done
		}
		if !more {
			return c.open
		}
	}
}

// storeWorks writes to the graph and opens an overlay, each of which waits for
// ever, or fails, when one before left a lock or its transaction behind.
func storeWorks(t *testing.T, orch *Orchestrator) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		orch.store.indexMu.Lock() // what a pass takes, with no deadline
		tx, err := orch.store.db.BeginTx(ctx, nil)
		if err == nil {
			err = tx.Rollback()
		}
		var left int
		if err == nil {
			err = orch.store.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_temp_master").Scan(&left)
		}
		orch.store.indexMu.Unlock()
		if err == nil && left > 0 {
			err = fmt.Errorf("%d temp objects are left", left)
		}
		if err == nil {
			var release func()
			_, release, err = orch.OverlayContext(ctx, []StagedFile{{Path: "a.go", Content: []byte("package app\n")}}, nil)
			release()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(25 * time.Second):
		t.Fatal("the graph is locked")
	}
}

func TestOverlay_CancelledInAStatementThatRanToItsEnd(t *testing.T) {
	_, _, orch := newIndexedTree(t)
	files := []StagedFile{{Path: "a.go", Content: []byte("package app\n\nfunc Alpha() { Beta() }\n")}}
	for i := range 1500 {
		_, release, _ := orch.OverlayContext(newLateCancel(), files, nil)
		release()
		tx, err := orch.store.db.Begin()
		if err != nil {
			t.Fatalf("after %d: %v", i, err)
		}
		_ = tx.Rollback()
	}
	storeWorks(t, orch)
}

func TestOverlay_PanicWhileItIsFilledLeavesNothing(t *testing.T) {
	_, _, orch := newIndexedTree(t)
	modules := orch.scanner.modules
	orch.scanner.modules = nil // the parser asks it for a Go file
	func() {
		defer func() {
			if recover() == nil {
				t.Error("it did not panic")
			}
		}()
		_, _, _ = orch.OverlayContext(context.Background(), []StagedFile{{Path: "b.css", Content: []byte("p{}")}, {Path: "a.go", Content: []byte("package app\n")}}, nil)
	}()
	orch.scanner.modules = modules
	storeWorks(t, orch)
}
