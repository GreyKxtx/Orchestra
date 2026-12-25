package ckg

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A call is linked to a symbol the caller could mean. A bare name used to be
// linked to the only symbol of that name in the project, whatever language it
// was in: in one workspace a fifth of the linked Python calls led to Go.

func TestCalls_StayInTheirLanguage(t *testing.T) {
	for _, caller := range []string{"a.py", "z.py"} { // before and after the callee
		t.Run(caller, func(t *testing.T) {
			_, store, _ := indexTree(t, map[string]string{
				"go.mod":         "module example.com/app\n",
				"cmd/api/run.go": "package main\n\nfunc run() {}\n",
				caller:           "def start():\n    run()\n",
			})
			if got, _ := callTarget(t, store, "start", "run"); got != "" {
				t.Fatalf("a Python call is linked to %s", got)
			}
		})
	}
}

func TestCalls_CrossTheLanguagesOfOneFamily(t *testing.T) {
	_, store, _ := indexTree(t, map[string]string{
		"lib/draw.js":    "function draw() {}\n",
		"src/App.tsx":    "export function App() { draw() }\n",
		"index.html":     "<script>\nfunction boot() { draw() }\n</script>\n",
		"native/calc.c":  "int calc(int a) { return a; }\n",
		"native/use.cpp": "int use() { return calc(1); }\n",
	})
	for caller, callee := range map[string]string{"App": "draw", "boot": "draw", "use": "calc"} {
		if got, _ := callTarget(t, store, caller, callee); got == "" {
			t.Errorf("%s's call to %s is not linked\n%s", caller, callee, dumpEdges(t, store))
		}
	}
}

// Two symbols of the name, and nothing says which: the call is linked to
// neither. The first one indexed used to get it, before the second came.
func TestCalls_AnAmbiguousNameIsNotLinked(t *testing.T) {
	_, store, _ := indexTree(t, map[string]string{
		"a.js": "function page() { render() }\n",
		"b.js": "function render() {}\n",
		"c.js": "function render() {}\n",
	})
	if got, _ := callTarget(t, store, "page", "render"); got != "" {
		t.Fatalf("an ambiguous call is linked to %s", got)
	}
}

// The file itself, then what it imports, say which one is meant.
func TestCalls_PreferTheFileThenItsImports(t *testing.T) {
	_, store, _ := indexTree(t, map[string]string{
		"other/a.js":         "export function save() {}\nexport function helper() {}\nexport function load() {}\n",
		"lib/store.js":       "export function save() {}\n",
		"lib/io/index.js":    "export function load() {}\n",
		"app/page.jsx":       "import { save } from '../lib/store'\nimport { load } from '@/lib/io'\nfunction helper() {}\nexport function Page() { save(); helper(); load() }\n",
		"other/text.py":      "def clean(): pass\n",
		"src/util/text.py":   "def clean(): pass\n",
		"src/run.py":         "from util.text import clean\n\ndef start():\n    clean()\n",
		"a/Fmt.kt":           "package com.a\n\nfun pretty() {}\n",
		"b/Fmt.kt":           "package com.b\n\nfun pretty() {}\n",
		"c/Use.kt":           "package com.c\n\nimport com.b.pretty\n\nfun show() { pretty() }\n",
		"native/one/buf.c":   "int fill(void) { return 1; }\n",
		"native/two/buf.c":   "int fill(void) { return 2; }\n",
		"native/use.c":       "#include \"two/buf.h\"\nint use(void) { return fill(); }\n",
		"crate/src/one.rs":   "pub fn parse() {}\n",
		"crate/src/two.rs":   "pub fn parse() {}\n",
		"crate/src/entry.rs": "use crate::two::parse;\nfn entry() { parse(); }\n",
	})
	for _, tc := range []struct{ caller, callee, want string }{
		{"Page", "save", "lib/store.js::save"},
		{"Page", "helper", "app/page.jsx::helper"},
		{"Page", "load", "lib/io/index.js::load"},
		{"start", "clean", "src.util.text::clean"},
		{"show", "pretty", "com.b.pretty"},
		{"use", "fill", "native/two/buf.c::fill"},
		{"entry", "parse", "crate::src::two::parse"},
	} {
		if got, _ := callTarget(t, store, tc.caller, tc.callee); got != tc.want {
			t.Errorf("%s calls %q, want %s", tc.caller, got, tc.want)
		}
	}
}

// What a call names with a package is in that package or nowhere here:
// errors.New is not the project's one New.
func TestCalls_ToTheStandardLibraryAreNotTheProjectsOwn(t *testing.T) {
	_, store, _ := indexTree(t, map[string]string{
		"go.mod":     "module example.com/app\n",
		"api/new.go": "package api\n\nfunc New() {}\n",
		"main.go":    "package main\n\nimport \"errors\"\n\nfunc main() { _ = errors.New(\"x\") }\n",
	})
	if got, external := callTarget(t, store, "main", "New"); got != "" || !external {
		t.Fatalf("errors.New is linked to %q (external %v)", got, external)
	}
}

// A Go call through a variable is to a method: never to a function that has
// the name, nor to a method of another directory's package that is also
// called main.
func TestCalls_ThroughAGoVariableAreToMethodsOfItsPackage(t *testing.T) {
	_, store, _ := indexTree(t, map[string]string{
		"go.mod":            "module example.com/app\n",
		"cmd/one/main.go":   "package main\n\nfunc main() { s := pick(); s.start(); s.Run() }\n",
		"cmd/one/server.go": "package main\n\ntype server struct{}\n\nfunc (s *server) start() {}\n",
		"cmd/two/main.go":   "package main\n\ntype worker struct{}\n\nfunc (w *worker) halt() {}\n",
		"cmd/six/main.go":   "package main\n\nfunc stop() { w := pick(); w.halt() }\n",
		"job/job.go":        "package job\n\nfunc Run() {}\n",
	})
	if got, _ := callTarget(t, store, "main", "start"); got != "example.com/app/cmd/one.server.start" {
		t.Errorf("s.start() is linked to %q", got)
	}
	if got, _ := callTarget(t, store, "main", "Run"); got != "" {
		t.Errorf("s.Run() is linked to the function %s", got)
	}
	if got, _ := callTarget(t, store, "stop", "halt"); got != "" {
		t.Errorf("w.halt() is linked to another command's %s", got)
	}
}

// In a language whose package is the file, a method is called from its file as
// it is from its package in the others.
func TestCalls_ToAMethodOfTheSameFile(t *testing.T) {
	_, store, _ := indexTree(t, map[string]string{
		"cart.ts":  "export class Cart {\n  total() { return this.round_up() }\n  round_up() { return 1 }\n  roundXup() { return 2 }\n}\n",
		"dog.py":   "class Dog:\n    def bark(self):\n        self.wag()\n    def wag(self):\n        pass\n    def Wag(self):\n        pass\n",
		"walk.rs":  "struct Walker;\nimpl Walker {\n    fn go(&self) { self.step(); }\n    fn step(&self) {}\n}\n",
		"other.py": "class Cat:\n    def purr(self):\n        self.wag()\n",
	})
	for _, tc := range []struct{ caller, callee, want string }{
		{"Cart.total", "round_up", "cart.ts::Cart.round_up"},
		{"Dog.bark", "wag", "dog::Dog.wag"},
		{"Walker.go", "step", "walk::Walker::step"},
		{"Cat.purr", "wag", ""}, // another file's Dog.wag
	} {
		if got, _ := callTarget(t, store, tc.caller, tc.callee); got != tc.want {
			t.Errorf("%s calls %q, want %q", tc.caller, got, tc.want)
		}
	}
}

// A file is a node of its own, named after itself; it is not a function.
func TestCalls_AreNotToFiles(t *testing.T) {
	_, store, _ := indexTree(t, map[string]string{
		"config.js": "export const x = 1\n",
		"theme.js":  "export function theme() {}\n",
		"main.js":   "function main() { config(); theme() }\n",
	})
	if got, _ := callTarget(t, store, "main", "config"); got != "" {
		t.Errorf("config() is linked to %s", got)
	}
	if got, _ := callTarget(t, store, "main", "theme"); got != "theme.js::theme" {
		t.Errorf("theme() is linked to %q, want the function of the file of that name", got)
	}
}

// A graph kept up to date says what one made afresh would: what a call is
// linked to is a matter of the files as they are, not of the order they were
// saved in. Links used to be made once, as a file came in, and kept: a call
// stayed with the first function of a name when a second came, and lost it
// for good when the function's file was renamed.
func TestUpdateGraph_LinksAsAFreshIndexWould(t *testing.T) {
	root, store, orch := indexTree(t, map[string]string{
		"go.mod":            "module example.com/app\n",
		"cmd/one/main.go":   "package main\n\nfunc main() { s := pick(); s.start() }\n",
		"cmd/one/server.go": "package main\n\ntype server struct{}\n\nfunc (s *server) start() {}\n",
		"page.js":           "import { render } from './lib/draw'\nfunction page() { render(); format() }\n",
		"lib/draw.js":       "export function render() {}\n",
		"lib/text.js":       "export function format() {}\n",
		"tool.py":           "def tool():\n    render()\n",
		"src/Mail.kt":       "package com.app\n\nfun send() { deliver() }\n",
		"src/Post.kt":       "package com.app\n\nfun deliver() {}\n",
		"lib/index.php":     "<?php\nfunction greet() { hello(); }\nfunction hello() {}\n",
	})
	for _, step := range []struct {
		name  string
		files map[string]string // "" deletes
		// the call the step is about, and where it leads after it
		caller, callee, want string
	}{
		{"a second function of the name", map[string]string{"old/text.js": "export function format() {}\n"}, "page", "format", ""},
		{"and it goes again", map[string]string{"old/text.js": ""}, "page", "format", "lib/text.js::format"},
		{"the callee's file is renamed", map[string]string{"lib/text.js": "", "lib/strings.js": "export function format() {}\n"}, "page", "format", "lib/strings.js::format"},
		{"the callee is renamed", map[string]string{"lib/strings.js": "export function layout() {}\n"}, "page", "format", ""},
		{"and named back", map[string]string{"lib/strings.js": "// moved\nexport function format() {}\n"}, "page", "format", "lib/strings.js::format"},
		{"another file has what the page imports", map[string]string{"old/draw.js": "export function render() {}\n"}, "page", "render", "lib/draw.js::render"},
		{"the page imports the other", map[string]string{"page.js": "import { render } from './old/draw'\nfunction page() { render(); format() }\n"}, "page", "render", "old/draw.js::render"},
		{"the name comes to the caller's own language", map[string]string{"paint.py": "def render():\n    pass\n"}, "tool", "render", "paint::render"},
		{"the method moves to another type", map[string]string{"cmd/one/server.go": "package main\n\ntype server struct{}\n", "cmd/one/worker.go": "package main\n\ntype worker struct{}\n\nfunc (w *worker) start() {}\n"}, "main", "start", "example.com/app/cmd/one.worker.start"},
		{"a second type has it", map[string]string{"cmd/one/server.go": "package main\n\ntype server struct{}\n\nfunc (s *server) start() {}\n"}, "main", "start", ""},
		{"only the body of a function changes", map[string]string{"lib/index.php": "<?php\nfunction greet() { hello(); }\nfunction hello() { return 1; }\n"}, "greet", "hello", "hello"},
		{"a neighbour of its package is saved", map[string]string{"src/Post.kt": "package com.app\n\nfun deliver() { stamp() }\nfun stamp() {}\n"}, "deliver", "stamp", "com.app.stamp"},
	} {
		for p, content := range step.files {
			if content == "" {
				if err := os.Remove(filepath.Join(root, filepath.FromSlash(p))); err != nil {
					t.Fatal(err)
				}
				continue
			}
			writeTree(t, root, map[string]string{p: content})
		}
		update(t, orch)
		if got, _ := callTarget(t, store, step.caller, step.callee); got != step.want {
			t.Errorf("%s: %s calls %q, want %q", step.name, step.caller, got, step.want)
		}

		fresh, err := NewStore(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		update(t, NewOrchestrator(fresh, root))
		if kept, made := dumpGraph(t, store), dumpGraph(t, fresh); kept != made {
			t.Errorf("%s: the graph kept up to date\n%s\nis not the one made afresh\n%s", step.name, kept, made)
		}
		_ = fresh.Close()
	}
}

// A pass that is cut short after it saved some files leaves their calls to
// the next one.
func TestLinkCalls_AfterAPassThatDidNotGetToIt(t *testing.T) {
	_, store, orch := indexTree(t, map[string]string{
		"a.py": "def start():\n    run()\n",
		"b.py": "def run():\n    pass\n",
	})
	ctx := context.Background()
	src := []byte("def start():\n    run()\n    stop()\n\ndef stop():\n    pass\n")
	f, err := orch.parseSource(ctx, "a.py", src, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.stamp = FileStamp{Hash: hashBytes(src), Size: int64(len(src))}
	if err := store.saveFile(ctx, f); err != nil {
		t.Fatal(err)
	}
	if got, _ := callTarget(t, store, "start", "run"); got != "" {
		t.Fatalf("linked already: %s", got)
	}
	if _, _, err := store.linkCalls(ctx); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"run", "stop"} {
		if got, _ := callTarget(t, store, "start", name); got == "" {
			t.Errorf("the call to %s is not linked", name)
		}
	}
}

// dumpGraph is the graph's symbols and relations, whatever their ids.
func dumpGraph(t *testing.T, s *Store) string {
	t.Helper()
	out, err := graphAs(context.Background(), s.db)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func graphAs(ctx context.Context, q queryer) (string, error) {
	var b strings.Builder
	for _, query := range []string{
		`SELECT f.path || ' ' || n.kind || ' ' || n.fqn || ' ' || n.line_start || '-' || n.line_end FROM nodes n JOIN files f ON f.id = n.file_id WHERE n.kind <> 'package' ORDER BY 1`,
		`SELECT n.fqn FROM nodes n WHERE n.kind = 'package' ORDER BY 1`,
		`SELECT s.fqn || CASE s.kind WHEN 'package' THEN '' ELSE ' in ' || (SELECT path FROM files WHERE id = s.file_id) END || ' ' || e.relation || ' ' || e.target_fqn || ' -> ' ||
		        COALESCE(t.fqn || CASE t.kind WHEN 'package' THEN '' ELSE ' in ' || (SELECT path FROM files WHERE id = t.file_id) END, 'nothing') || ' ' || e.is_external || ' ' || COALESCE(e.called_as, '')
		   FROM edges e JOIN nodes s ON s.id = e.source_id LEFT JOIN nodes t ON t.id = e.target_id ORDER BY 1`,
	} {
		rows, err := q.QueryContext(ctx, query)
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				rows.Close()
				return "", err
			}
			b.WriteString("  " + line + "\n")
		}
		rows.Close()
	}
	return b.String(), nil
}
