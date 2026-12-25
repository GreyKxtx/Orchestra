package ckg

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// What the graph is not sure of is listed apart, and what was not looked for is
// named: an empty answer means that nobody is there.
func TestImpact_SaysWhatItIsNotSureOf(t *testing.T) {
	files := map[string]string{
		"go.mod":       "module ex.com/m\n",
		"k/k.go":       "package k\n\nimport _ \"embed\"\n\n//go:embed a.txt\nvar text string\n\ntype T struct{ Size int }\n\nfunc (T) Save() {}\n\nfunc (T) alone() {}\n\nfunc (T) Lone() {}\n\nfunc H() {}\n\nfunc F() int { return 1 }\n\nfunc Nobody() {}\n\nfunc local() {}\n",
		"k/same.go":    "package k\n\nvar all = []func(){local}\n",
		"save/s.go":    "package save\n\nimport \"ex.com/m/k\"\n\nfunc S(t *k.T) { t.Save() }\n",
		"save/run.go":  "package save\n\nfunc Run() { S(nil) }\n",
		"deep/d.go":    "package deep\n\nimport \"ex.com/m/k\"\n\ntype box struct{ t k.T }\n\nfunc D(b box) { b.t.Save() }\n",
		"far/f.go":     "package far\n\ntype saver interface{ Save() }\n\nfunc Far(s saver) { s.Save() }\n",
		"value/v.go":   "package value\n\nimport \"ex.com/m/k\"\n\nvar all = []func(){k.H}\n",
		"level/l.go":   "package level\n\nimport \"ex.com/m/k\"\n\nvar n = k.F()\n",
		"none/n.go":    "package none\n\nimport \"ex.com/m/k\"\n\n// Nobody and Lone are not used here.\nvar s = \"Nobody\" + k.Name\n",
		"web/k.ts":     "export function twice() {}\nexport class Box { open() {} }\nexport interface Shape { a: number }\nexport function quiet() {}\n",
		"web/other.ts": "export function twice() {}\n",
		"web/index.ts": "export * from './k'\n",
		"web/use.ts":   "import { twice, Shape } from './index'\nexport function u(b) { twice(); b.open() }\n",
		"web/D.tsx":    "export default function Draw() { return 1 }\n",
		"web/page.tsx": "import Any from './D'\nexport function page() { return <Any/> }\n",
		"web/r.ts":     "export function plain() {}\n",
		"web/re.ts":    "export { plain as fancy } from './r'\n",
		"web/reuse.ts": "import { fancy } from './re'\nfancy()\n",
		"web/g.js":     "var limit = 1\nfunction draw() {}\n",
		"web/g.html":   "<script src=g.js></script><p>x</p>\n",
		"top.py":       "from lib import start\nstart()\n",
		"lib.py":       "def start(): pass\ndef idle(): pass\n",
		"A.java":       "class A { void m() {} }\n",
		"data.json":    "{}\n", "tsconfig.json": "{}\n", "a.txt": "x\n",
	}
	root, _, orch := indexTree(t, files)
	for _, c := range []struct {
		name, file, from, to string
		files, possible, not []string
	}{
		{"nobody", "k/k.go", "Nobody() {}", "Nobody() { println() }", nil, nil, nil},
		{"nobody, of a method", "k/k.go", "Lone() {}", "Lone() { println() }", nil, nil, nil},
		{"nobody, in TypeScript", "web/k.ts", "quiet() {}", "quiet() { return 1 }", nil, nil, nil},
		{"nobody, in Python", "lib.py", "idle(): pass", "idle(): return 1", nil, nil, nil},
		{"a method through a variable, a field and an interface", "k/k.go", "Save() {}", "Save() { println() }", nil, []string{"1 calls deep/d.go: D", "1 calls save/s.go: S"}, []string{NotFollowedCallsByName}},
		{"a method with another signature", "k/k.go", "Lone() {}", "Lone(n int) {}", nil, nil, []string{NotFollowedInterfaces}},
		{"a method that goes", "k/k.go", "func (T) Lone() {}\n", "", nil, nil, []string{NotFollowedInterfaces}},
		{"a function taken for a value", "k/k.go", "H() {}", "H() { println() }", nil, []string{"1 imports value/v.go"}, nil},
		{"in its own package", "k/k.go", "local() {}", "local() { println() }", nil, []string{"1 package k/same.go"}, nil},
		{"a function called outside any other", "k/k.go", "return 1", "return 2", nil, []string{"1 imports level/l.go"}, nil},
		{"the same in Python", "lib.py", "start(): pass", "start(): return 1", nil, []string{"1 imports top.py"}, nil},
		{"a function there are two of, through a file that passes it on", "web/k.ts", "twice() {}", "twice() { return 1 }", nil, []string{"1 calls web/use.ts: u"}, nil},
		{"a method through a variable in TypeScript", "web/k.ts", "open() {}", "open() { return 1 }", nil, []string{"1 calls web/use.ts: u"}, nil},
		{"a type through a file that passes it on", "web/k.ts", "a: number", "a: string", []string{"1 imports web/index.ts"}, []string{"2 imports web/use.ts"}, nil},
		{"what a file is imported for without a name", "web/D.tsx", "return 1", "return 2", nil, []string{"1 imports web/page.tsx"}, nil},
		{"a function passed on under another name", "web/r.ts", "plain() {}", "plain() { return 1 }", nil, []string{"1 imports web/re.ts"}, []string{NotFollowedRenamedExport}},
		{"a script a page loads", "web/g.js", "limit = 1", "limit = 2", []string{"1 imports web/g.html"}, nil, nil},
		{"a language without linked imports", "A.java", "m() {}", "m() { return; }", nil, nil, []string{NotFollowedLanguage}},
		{"data", "data.json", "{}", "[]", nil, nil, []string{NotFollowedDataFile}},
		{"settings", "tsconfig.json", "{}", "[]", nil, nil, []string{NotFollowedModuleFile}},
		{"the module", "go.mod", "ex.com/m", "ex.com/n", nil, nil, []string{NotFollowedModuleFile}},
		{"an embedded file's name", "k/k.go", "embed a.txt", "embed b.txt", nil, nil, []string{NotFollowedGoEmbed}},
		{"a caller, who may be a value himself", "save/s.go", "S(t *k.T) { t", "S(t *k.T) { println(); t", []string{"1 calls save/run.go: Run"}, nil, []string{NotFollowedCallersAsValues}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if !strings.Contains(files[c.file], c.from) {
				t.Fatal("no such text")
			}
			got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{c.file: strings.Replace(files[c.file], c.from, c.to, 1)})
			if len(got.Changed) == 0 && c.name != "an embedded file's name" {
				t.Error("nothing changed")
			}
			possible := said(&Impact{Files: got.Possible})
			for what, pair := range map[string][2][]string{"files": {said(got), c.files}, "possible": {possible, c.possible}, "not followed": {got.NotFollowed, c.not}} {
				if !slices.Equal(pair[0], pair[1]) {
					t.Errorf("%s:\n got %q\nwant %q", what, pair[0], pair[1])
				}
			}
		})
	}
}

// The files of a Go package see its constants, types and fields without an
// import, and nobody imports a main at all.
func TestImpact_ANameOfThePackageReachesItsOtherFiles(t *testing.T) {
	files := map[string]string{
		"go.mod":          "module ex.com/m\n",
		"main.go":         "package main\n\nconst Port = 1\n\nconst (\n\tA = iota\n\tB\n)\n\nvar x, y = 1, 2\n\ntype Conf struct {\n\tHost string\n\tName string\n}\n\ntype ID int\n\ntype alias = ID\n\nfunc main() {}\n",
		"serve.go":        "package main\n\nfunc serve() int { return Port }\n",
		"field.go":        "package main\n\nfunc field() string { return load().Host }\n",
		"literal.go":      "package main\n\nvar z = with{Host: \"\"}\n",
		"text.go":         "package main\n\n// Port, B, Host.\nvar s = \"Port\"\n\nfunc host() { Host := 1; _ = Host; o.Port() }\n\ntype other struct{ Host int }\n",
		"b.go":            "package main\n\nvar b = B\n",
		"y.go":            "package main\n\nfunc fy() { println(y) }\n",
		"id.go":           "package main\n\nfunc id(i ID) {}\n",
		"alias.go":        "package main\n\nvar al alias\n",
		"main_test.go":    "package main\n\nconst want = 1\n\nvar _ = Port\n",
		"more_test.go":    "package main\n\nvar _ = want\n",
		"cmd/two/main.go": "package main\n\nvar p = Port\n",
	}
	root, _, orch := indexTree(t, files)
	for _, c := range []struct {
		name, file, from, to string
		want                 []string
	}{
		{"a constant", "main.go", "Port = 1", "Port = 2", []string{"1 package main_test.go: Port", "1 package serve.go: Port"}},
		{"one of a list that counts", "main.go", "A = iota", "A = iota + 1", []string{"1 package b.go: B"}},
		{"one of two variables", "main.go", "x, y = 1, 2", "x = 1", []string{"1 package y.go: y"}},
		{"a field", "main.go", "Host string", "Host []byte", []string{"1 package field.go: Host", "1 package literal.go: Host"}},
		{"another field", "main.go", "Name string", "Name []byte", []string{}},
		{"a type", "main.go", "ID int", "ID string", []string{"1 package id.go: ID"}},
		{"another name for a type", "main.go", "alias = ID", "alias = Conf", []string{"1 package alias.go: alias"}},
		{"a constant of the tests", "main_test.go", "want = 1", "want = 2", []string{"1 package more_test.go: want"}},
		{"a function nobody calls", "main.go", "main() {}", "main() { println() }", []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{c.file: strings.Replace(files[c.file], c.from, c.to, 1)})
			if f := said(got); !slices.Equal(f, c.want) {
				t.Errorf("files:\n got %q\nwant %q", f, c.want)
			}
			if len(got.Changed) != 1 || len(got.Possible) != 0 || len(got.NotFollowed) != 0 {
				t.Errorf("changed %q, possible %+v, not followed %q", changedNames(got), got.Possible, got.NotFollowed)
			}
		})
	}
	t.Run("a constant that moves to another file", func(t *testing.T) {
		got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{
			"main.go": strings.Replace(files["main.go"], "const Port = 1\n", "", 1), "port.go": "package main\n\nconst Port = 1\n",
		})
		if f := said(got); len(f) != 0 {
			t.Errorf("files: %q", f)
		}
	})
	t.Run("more files than are looked at", func(t *testing.T) {
		got := impactOf(t, root, orch, ImpactOptions{MaxFiles: 1}, map[string]string{"main.go": strings.Replace(files["main.go"], "Port = 1", "Port = 2", 1)})
		if len(got.Files) != 1 || !got.Stopped {
			t.Errorf("%d files, stopped %v", len(got.Files), got.Stopped)
		}
	})
}

// A file caught half-written has symbols that only seem to be gone.
func TestImpact_SaysAFileWasReadInPart(t *testing.T) {
	files := map[string]string{"go.mod": "module ex.com/m\n", "p/p.go": "package p\n\nfunc F() {}\n\nfunc H() {}\n"}
	root, _, orch := indexTree(t, files)
	got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{"p/p.go": strings.Replace(files["p/p.go"], "F() {}", "F( {", 1)})
	if !slices.Contains(got.NotFollowed, NotFollowedReadInPart) {
		t.Errorf("not followed: %q, changed %q", got.NotFollowed, changedNames(got))
	}
}

// Names are looked for in so many files and no more, and then it says so.
func TestImpact_SaysWhenItLookedInTooFewFiles(t *testing.T) {
	files := map[string]string{"go.mod": "module ex.com/m\n", "a.go": "package p\n\nconst K = 1\n", "b.go": "package p\n\nvar b = K\n"}
	root, _, orch := indexTree(t, files)
	orch.scanner.readFile = func(string) ([]byte, error) { return nil, context.DeadlineExceeded }
	got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{"a.go": "package p\n\nconst K = 2\n"})
	if !slices.Equal(got.NotFollowed, []string{NotFollowedSearchCut}) {
		t.Errorf("not followed: %q", got.NotFollowed)
	}
}

// A call is tied to the only symbol of its name on the caller's side, and that
// may be another than the one a variable or a field leads to.
func TestImpact_ACallTiedToAnotherOfTheName(t *testing.T) {
	files := map[string]string{
		"go.mod":        "module ex.com/m\n",
		"k/k.go":        "package k\n\ntype T struct{}\n\nfunc (T) Save() {}\n\nfunc (T) Load() {}\n\nfunc (T) Far() {}\n\nfunc (T) Held() {}\n\nfunc (T) Own() {}\n\nfunc (T) Twin() {}\n\nfunc Twin() {}\n",
		"variable/v.go": "package variable\n\nimport \"ex.com/m/k\"\n\ntype mine struct{}\n\nfunc (mine) Save() {}\n\nfunc V(t k.T) { t.Save() }\n",
		"field/f.go":    "package field\n\nimport \"ex.com/m/k\"\n\ntype box struct{ t k.T }\n\nfunc Load() {}\n\nfunc F(b box) { b.t.Load() }\n",
		"far/f.go":      "package far\n\ntype mine struct{}\n\nfunc (mine) Far() {}\n\nfunc F(m mine) { m.Far() }\n",
		"held/box.go":   "package held\n\nimport \"ex.com/m/k\"\n\ntype box struct{ t k.T }\n",
		"held/use.go":   "package held\n\nfunc Held() {}\n\nfunc U(b box) { b.t.Held() }\n",
		"own/o.go":      "package own\n\nimport \"ex.com/m/k\"\n\nfunc Own() {}\n\nfunc O(t k.T) { Own() }\n",
		"own/far.go":    "package own\n\nfunc P() { Own() }\n",
		"twin/v.go":     "package twin\n\nimport \"ex.com/m/k\"\n\nvar v = k.Twin\n",
		"twin/m/m.go":   "package m\n\nimport \"ex.com/m/k\"\n\ntype mine struct{}\n\nfunc (mine) Twin() {}\n\nfunc M(t k.T) { t.Twin() }\n",
		"up/base/b.go":  "package base\n\nfunc Base() {}\n",
		"up/q/q.go":     "package q\n\nimport \"ex.com/m/up/base\"\n\ntype Q struct{}\n\nfunc (Q) Upper() { base.Base() }\n",
		"up/r/r.go":     "package r\n\nimport \"ex.com/m/up/q\"\n\ntype mine struct{}\n\nfunc (mine) Upper() {}\n\nfunc R(v q.Q) { v.Upper() }\n",
		"up/s/s.go":     "package s\n\nimport \"ex.com/m/up/q\"\n\ntype box struct{ v q.Q }\n\nfunc Upper() {}\n\nfunc S(b box) { b.v.Upper() }\n",
		"web/c.ts":      "export class C { m() {} }\nexport function run() {}\n",
		"web/u.ts":      "import { C } from './c'\nfunction m() {}\nexport function u(c: C) { c.m() }\n",
		"web/own.ts":    "import { C } from './c'\nfunction m() {}\nexport function o(c: C) { m() }\n",
		"web/all.ts":    "import * as all from './c'\nfunction run() {}\nexport function a() { all.run() }\n",
		"web/main.ts":   "function run() {}\nexport function b(x) { run(); x.run() }\n",
		"c.py":          "class C:\n    def go(self): pass\n",
		"u.py":          "from c import C\ndef go(): pass\ndef u(c): c.go()\n",
		"o.py":          "from c import C\ndef go(): pass\ndef o(c): go()\n",
	}
	root, _, orch := indexTree(t, files)
	for _, c := range []struct {
		name, file, from, to string
		files, possible, not []string
	}{
		{"through a variable", "k/k.go", "Save() {}", "Save() { println() }", nil, []string{"1 calls variable/v.go: V"}, nil},
		{"through a field", "k/k.go", "Load() {}", "Load() { println() }", nil, []string{"1 calls field/f.go: F"}, nil},
		{"where nothing says whose it is", "k/k.go", "Far() {}", "Far() { println() }", nil, nil, []string{NotFollowedCallsByName}},
		{"through a field declared in another file", "k/k.go", "Held() {}", "Held() { println() }", nil, nil, []string{NotFollowedCallsByName}},
		{"nobody: they call a function of their own", "k/k.go", "Own() {}", "Own() { println() }", nil, nil, nil},
		{"a function and a method of one name", "k/k.go", "Twin() {}\n\nfunc Twin() {}", "Twin() { println() }\n\nfunc Twin() { println() }", nil,
			[]string{"1 calls twin/m/m.go: M", "1 imports twin/v.go"}, nil},
		{"a method that calls what changed", "up/base/b.go", "Base() {}", "Base() { println() }", []string{"1 calls up/q/q.go: Q.Upper"},
			[]string{"2 calls up/r/r.go: R", "2 calls up/s/s.go: S"}, []string{NotFollowedCallersAsValues}},
		{"in TypeScript", "web/c.ts", "m() {}", "m() { return 1 }", nil, []string{"1 calls web/u.ts: u"}, nil},
		{"in TypeScript, a function through the module", "web/c.ts", "run() {}", "run() { return 1 }", nil, []string{"1 calls web/all.ts: a"}, []string{NotFollowedCallsByName}},
		{"in Python", "c.py", "pass", "return 1", nil, []string{"1 calls u.py: u"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{c.file: strings.Replace(files[c.file], c.from, c.to, 1)})
			if len(got.Changed) == 0 {
				t.Error("nothing changed")
			}
			for what, pair := range map[string][2][]string{"files": {said(got), c.files}, "possible": {said(&Impact{Files: got.Possible}), c.possible}, "not followed": {got.NotFollowed, c.not}} {
				if !slices.Equal(pair[0], pair[1]) {
					t.Errorf("%s:\n got %q\nwant %q", what, pair[0], pair[1])
				}
			}
		})
	}
}

// The files are read when the graph has been: a slow disk is not to hold out
// those who write to it.
func TestImpact_ReadsNoFileUnderTheGraphsLock(t *testing.T) {
	files := map[string]string{
		"go.mod": "module ex.com/m\n",
		"k/k.go": "package k\n\ntype T struct{}\n\nfunc (T) Save() {}\n\nconst Size = 1\n",
		"k/b.go": "package k\n\nvar b = Size\n",
		"v/v.go": "package v\n\nimport \"ex.com/m/k\"\n\ntype mine struct{}\n\nfunc (mine) Save() {}\n\nfunc V(t k.T) { t.Save() }\n",
		"c.ts":   "export class C { m() {} }\nexport const n = 1\n",
		"all.ts": "export * from './c'\n",
		"u.ts":   "import { C } from './all'\nfunction m() {}\nexport function u(c: C) { c.m() }\n",
	}
	root, store, orch := indexTree(t, files)
	read, held := map[string]bool{}, []string{}
	readFile := orch.scanner.readFile
	orch.scanner.readFile = func(name string) ([]byte, error) {
		rel, _ := filepath.Rel(root, name)
		read[filepath.ToSlash(rel)] = true
		if store.indexMu.TryLock() {
			store.indexMu.Unlock()
		} else {
			held = append(held, filepath.ToSlash(rel))
		}
		return readFile(name)
	}
	got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{
		"k/k.go": strings.NewReplacer("Save() {}", "Save() { println() }", "= 1", "= 2").Replace(files["k/k.go"]),
		"c.ts":   strings.NewReplacer("m() {}", "m() { return 1 }", "= 1", "= 2").Replace(files["c.ts"]),
	})
	if len(held) > 0 {
		t.Errorf("read under the lock: %q", held)
	}
	for _, f := range []string{"k/b.go", "v/v.go", "all.ts", "u.ts"} {
		if !read[f] {
			t.Errorf("%s was not read at all", f)
		}
	}
	if f := said(got); !slices.Equal(f, []string{"1 imports all.ts", "1 package k/b.go: Size", "1 imports v/v.go"}) {
		t.Errorf("files %q", f)
	}
}

// However many callers a file has and however many names are looked for in it,
// it is parsed once.
func TestImpact_ParsesAFileOnce(t *testing.T) {
	var goFile, script strings.Builder
	goFile.WriteString("package v\n\nimport \"ex.com/m/k\"\n\ntype mine struct{}\n\nfunc (mine) Save() {}\n\nfunc (mine) Load() {}\n\nvar h = k.H\n")
	script.WriteString("import { C, run } from './c'\nfunction m() {}\nconst v = run\n")
	for i := range 60 {
		fmt.Fprintf(&goFile, "\nfunc V%d(t k.T) { t.Save(); t.Load() }\n", i)
		fmt.Fprintf(&script, "export function u%d(c: C) { m(); run() }\n", i)
	}
	files := map[string]string{
		"go.mod":   "module ex.com/m\n",
		"k/k.go":   "package k\n\ntype T struct{}\n\nfunc (T) Save() {}\n\nfunc (T) Load() {}\n\nfunc H() {}\n",
		"v/v.go":   goFile.String(),
		"far/f.go": strings.NewReplacer("\"ex.com/m/k\"", "\"ex.com/m/other\"", "k.T", "mine", "k.H", "1").Replace(goFile.String()),
		"c.ts":     "export class C { m() {} }\nexport function run() {}\n",
		"u.ts":     script.String(),
	}
	root, _, orch := indexTree(t, files)
	parsed := map[string]int{}
	orch.afterParse = func(file string) { parsed[file]++ }
	got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{
		"k/k.go": strings.ReplaceAll(files["k/k.go"], "() {}", "() { println() }"),
		"c.ts":   strings.ReplaceAll(files["c.ts"], "() {}", "() { return 1 }"),
	})
	if len(parsed) == 0 {
		t.Error("nothing was parsed")
	}
	for file, n := range parsed {
		if n != 1 {
			t.Errorf("%s was parsed %d times", file, n)
		}
	}
	possible := said(&Impact{Files: got.Possible})
	if len(possible) != 1 || !strings.HasPrefix(possible[0], "1 calls v/v.go: V0 V1") {
		t.Errorf("possible %q", possible)
	}
	if !slices.Equal(got.NotFollowed, []string{NotFollowedCallersAsValues, NotFollowedCallsByName}) || got.Stopped {
		t.Errorf("not followed %q, stopped %v", got.NotFollowed, got.Stopped)
	}
}

// A limit on the files looked in ends the search, and it is said to have ended.
func TestImpact_StopsWhenItHasLookedInEnough(t *testing.T) {
	files := map[string]string{"go.mod": "module ex.com/m\n", "a.go": "package p\n\nconst K = 1\n"}
	for i := range maxImpactSearched + 1 {
		files[fmt.Sprintf("f%d.go", i)] = "package p\n"
	}
	root, _, orch := indexTree(t, files)
	got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{"a.go": "package p\n\nconst K = 2\n"})
	if !got.Stopped || !slices.Equal(got.NotFollowed, []string{NotFollowedSearchCut}) {
		t.Errorf("stopped %v, not followed %q", got.Stopped, got.NotFollowed)
	}
}

// A value of a type gets to files that do not import its package, through those
// that do, and its method is taken for a value there.
func TestImpact_AMethodTakenForAValueWithoutAnImport(t *testing.T) {
	files := map[string]string{
		"go.mod":   "module ex.com/m\n",
		"k/k.go":   "package k\n\ntype T struct{}\n\nfunc (T) Save() {}\n\nfunc (T) Load() {}\n\nfunc (T) Idle() {}\n",
		"h/h.go":   "package h\n\nimport \"ex.com/m/k\"\n\nfunc Get() k.T { return k.T{} }\n",
		"value.go": "package m\n\nimport \"ex.com/m/h\"\n\nvar f = h.Get().Save\n",
		"call/c.go": "package call\n\nimport \"ex.com/m/h\"\n\n// Idle is not used.\nvar n = h.Get().Load()\n\ntype mine struct{}\n\nfunc (mine) Idle() {}\n\n" +
			"func Idle() {}\n\nvar i = Idle\n",
		"c.ts": "export class C { m() {}\n idle() {} }\n",
		"h.ts": "import { C } from './c'\nexport const c = new C()\n",
		"u.ts": "import { c } from './h'\nconst f = c.m\nconst idle = 1\n",
		"c.py": "class C:\n    def go(self): pass\n",
		"h.py": "from c import C\nx = C()\n",
		"u.py": "from h import x\nf = x.go\n",
	}
	root, _, orch := indexTree(t, files)
	for _, c := range []struct {
		name, file, from, to string
		not                  []string
	}{
		{"as a value", "k/k.go", "Save() {}", "Save() { println() }", []string{NotFollowedCallsByName}},
		{"called outside a function", "k/k.go", "Load() {}", "Load() { println() }", []string{NotFollowedCallsByName}},
		{"nobody", "k/k.go", "Idle() {}", "Idle() { println() }", nil},
		{"in TypeScript", "c.ts", "m() {}", "m() { return 1 }", []string{NotFollowedCallsByName}},
		{"nobody, in TypeScript", "c.ts", "idle() {}", "idle() { return 1 }", nil},
		{"in Python", "c.py", "pass", "return 1", []string{NotFollowedCallsByName}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := impactOf(t, root, orch, ImpactOptions{}, map[string]string{c.file: strings.Replace(files[c.file], c.from, c.to, 1)})
			if len(got.Changed) != 1 || len(got.Files)+len(got.Possible) != 0 || !slices.Equal(got.NotFollowed, c.not) {
				t.Errorf("changed %q, files %q, possible %+v\nnot followed %q, want %q", changedNames(got), said(got), got.Possible, got.NotFollowed, c.not)
			}
		})
	}
}
