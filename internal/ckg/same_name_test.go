package ckg

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// Files that declare one full name are not always alternatives of which a
// caller means the nearest: the calls, the walk of an edit and the map keep all
// those the graph cannot choose among, and choose where it can.
func TestSameName_WhichFilesACallerMayMean(t *testing.T) {
	for _, c := range []struct {
		name  string
		tree  map[string]string
		links []string
		// edits: "file: old => new" → the files Impact gives
		edits map[string][]string
		calls []string // of the map
	}{
		{
			name: "Go, a package and its external tests",
			tree: map[string]string{
				"go.mod":      "module ex.com/m\n",
				"x/x.go":      "package x\n\nfunc New() {}\n\nfunc More() { New() }\n",
				"x/x_test.go": "package x_test\n\nimport \"ex.com/m/x\"\n\nfunc New() { x.New() }\n\nfunc TestA() { New() }\n\nfunc TestB() { x.New() }\n",
				"x/z_test.go": "package x_test\n\nfunc TestC() { New() }\n",
				"use/u.go":    "package use\n\nimport \"ex.com/m/x\"\n\nfunc U() { x.New() }\n",
			},
			links: []string{
				"ex.com/m/use.U (use/u.go) calls ex.com/m/x.New (x/x.go), linked",
				"ex.com/m/x.More (x/x.go) calls ex.com/m/x.New (x/x.go), linked",
				"ex.com/m/x.New (x/x_test.go) calls ex.com/m/x.New (x/x.go), linked, by name",
				"ex.com/m/x.New (x/x_test.go) calls ex.com/m/x.New (x/x_test.go), linked, by name",
				"ex.com/m/x.TestA (x/x_test.go) calls ex.com/m/x.New (x/x.go), linked, by name",
				"ex.com/m/x.TestA (x/x_test.go) calls ex.com/m/x.New (x/x_test.go), linked, by name",
				"ex.com/m/x.TestB (x/x_test.go) calls ex.com/m/x.New (x/x.go), linked, by name",
				"ex.com/m/x.TestB (x/x_test.go) calls ex.com/m/x.New (x/x_test.go), linked, by name",
				"ex.com/m/x.TestC (x/z_test.go) calls ex.com/m/x.New (x/x.go), linked, by name",
				"ex.com/m/x.TestC (x/z_test.go) calls ex.com/m/x.New (x/x_test.go), linked, by name",
			},
			edits: map[string][]string{
				"x/x.go: New() {} => New() { println() }":              {"1 calls use/u.go: U", "1 calls x/x_test.go: New TestA TestB", "1 calls x/z_test.go: TestC"},
				"x/x_test.go: New() { x.New() } => New() { x.More() }": {"1 calls x/z_test.go: TestC"},
			},
			calls: []string{"use/u.go x/x.go", "x/x_test.go x/x.go", "x/z_test.go x/x.go", "x/z_test.go x/x_test.go"},
		},
		{
			name: "Go, a test whose package clause cannot be read",
			tree: map[string]string{
				"go.mod":      "module ex.com/m\n",
				"x/x.go":      "package x\n\nfunc New() {}\n",
				"x/x_test.go": "package x_test\n\nfunc New() {}\n",
				"x/z_test.go": "pakage x_test\n\nfunc TestC() { New() }\n",
			},
			links: []string{
				"ex.com/m/x.TestC (x/z_test.go) calls ex.com/m/x.New (x/x.go), linked, by name",
				"ex.com/m/x.TestC (x/z_test.go) calls ex.com/m/x.New (x/x_test.go), linked, by name",
			},
			edits: map[string][]string{
				"x/x_test.go: New() {} => New() { println() }": {"1 calls x/z_test.go: TestC"},
			},
			calls: []string{"x/z_test.go x/x.go", "x/z_test.go x/x_test.go"},
		},
		{
			name: "Go, a test's helper beside each build's",
			tree: map[string]string{
				"go.mod":         "module ex.com/m\n",
				"p/a_unix.go":    "package p\n\nfunc help() {}\n\nfunc A() { help() }\n",
				"p/b_windows.go": "package p\n\nfunc help() {}\n",
				"p/p_test.go":    "package p\n\nfunc TestP() { help() }\n",
				"p/x_test.go":    "package p_test\n\nfunc help() {}\n",
			},
			links: []string{
				"ex.com/m/p.A (p/a_unix.go) calls ex.com/m/p.help (p/a_unix.go), linked",
				"ex.com/m/p.TestP (p/p_test.go) calls ex.com/m/p.help (p/a_unix.go), linked",
				"ex.com/m/p.TestP (p/p_test.go) calls ex.com/m/p.help (p/b_windows.go), linked",
			},
			edits: map[string][]string{
				"p/b_windows.go: help() {} => help() { println() }": {"1 calls p/p_test.go: TestP"},
				"p/x_test.go: help() {} => help() { println() }":    {},
			},
			calls: []string{"p/p_test.go p/a_unix.go", "p/p_test.go p/b_windows.go"},
		},
		{
			name: "Go, two modules of one name",
			tree: map[string]string{
				"cmd/app/go.mod":    "module app\n",
				"cmd/app/main.go":   "package main\n\nimport \"example/api\"\n\nfunc main() { api.Open() }\n",
				"cmd/stub/go.mod":   "module example\n",
				"cmd/stub/api/a.go": "package api\n\nfunc Open() {}\n",
				"lib/go.mod":        "module example\n",
				"lib/api/a.go":      "package api\n\nfunc Open() {}\n",
				"lib/deep/run/r.go": "package run\n\nimport \"example/api\"\n\nfunc Run() { api.Open() }\n",
			},
			links: []string{
				"app.main (cmd/app/main.go) calls example/api.Open (cmd/stub/api/a.go), linked, by name",
				"app.main (cmd/app/main.go) calls example/api.Open (lib/api/a.go), linked, by name",
				"example/deep/run.Run (lib/deep/run/r.go) calls example/api.Open (lib/api/a.go), linked",
			},
			edits: map[string][]string{
				"lib/api/a.go: Open() {} => Open() { println() }":      {"1 calls cmd/app/main.go: main", "1 calls lib/deep/run/r.go: Run"},
				"cmd/stub/api/a.go: Open() {} => Open() { println() }": {"1 calls cmd/app/main.go: main"},
			},
			calls: []string{"cmd/app/main.go cmd/stub/api/a.go", "cmd/app/main.go lib/api/a.go", "lib/deep/run/r.go lib/api/a.go"},
		},
		{
			name: "Kotlin, extensions of two types",
			tree: map[string]string{
				"a/A.kt": "package j\n\nclass Foo\n\nfun Foo.toDto(): Int { return 1 }\n\nfun useA(bar: Bar) { bar.toDto() }\n",
				"b/B.kt": "package j\n\nclass Bar\n\nfun Bar.toDto(): Int { return 2 }\n",
			},
			links: []string{
				"j.useA (a/A.kt) calls j.toDto (a/A.kt), linked, by name",
				"j.useA (a/A.kt) calls j.toDto (b/B.kt), linked, by name",
			},
			edits: map[string][]string{"b/B.kt: return 2 => return 3": {"1 calls a/A.kt: useA"}},
			calls: []string{"a/A.kt b/B.kt"},
		},
		{
			name: "C#, overloads of a partial class",
			tree: map[string]string{
				"A.One.cs": "namespace N;\n\npublic partial class A {\n  public void Do(int x) { }\n  public void UseOne() { Do(\"s\"); }\n}\n",
				"A.Two.cs": "namespace N;\n\npublic partial class A {\n  public void Do(string x) { }\n  public void UseTwo() { Do(1); }\n}\n",
			},
			links: []string{
				"N.A.UseOne (A.One.cs) calls N.A.Do (A.One.cs), linked, by name",
				"N.A.UseOne (A.One.cs) calls N.A.Do (A.Two.cs), linked, by name",
				"N.A.UseTwo (A.Two.cs) calls N.A.Do (A.One.cs), linked, by name",
				"N.A.UseTwo (A.Two.cs) calls N.A.Do (A.Two.cs), linked, by name",
			},
			edits: map[string][]string{
				"A.One.cs: Do(int x) { } => Do(int x) { return; }":       {"1 calls A.Two.cs: A.UseTwo"},
				"A.Two.cs: Do(string x) { } => Do(string x) { return; }": {"1 calls A.One.cs: A.UseOne"},
			},
			calls: []string{"A.One.cs A.Two.cs", "A.Two.cs A.One.cs"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, store, orch := indexTree(t, c.tree)
			if got := callLinks(t, context.Background(), orch); !slices.Equal(got, c.links) {
				t.Errorf("links:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(c.links, "\n"))
			}
			for edit, want := range c.edits {
				file, change, _ := strings.Cut(edit, ": ")
				from, to, _ := strings.Cut(change, " => ")
				after := strings.Replace(c.tree[file], from, to, 1)
				if after == c.tree[file] {
					t.Fatalf("%s changes nothing", edit)
				}
				if got := said(impactOf(t, root, orch, ImpactOptions{}, map[string]string{file: after})); !slices.Equal(got, want) {
					t.Errorf("%s\n got %q\nwant %q", edit, got, want)
				}
			}
			g, err := BuildFileGraphData(context.Background(), store)
			if err != nil {
				t.Fatal(err)
			}
			var calls []string
			for _, l := range g.Links {
				if l.Relation == "calls" {
					calls = append(calls, l.Source+" "+l.Target)
				}
			}
			slices.Sort(calls)
			if !slices.Equal(calls, c.calls) {
				t.Errorf("map: %q\nwant %q", calls, c.calls)
			}
		})
	}
}
