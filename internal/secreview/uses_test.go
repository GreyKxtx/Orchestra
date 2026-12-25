package secreview

import (
	"slices"
	"strings"
	"testing"
)

const goServer = "package api\n\nimport \"net/http\"\n\nfunc Routes() { http.HandleFunc(\"/x\", serve) }\n\n"

// Every name in the code of an entry is in the packet, or known to be of no
// code of the project, or told. The hash follows all that is in it.
func TestPack_NothingIsMissingInSilence(t *testing.T) {
	const mod = "module ex.com/m\n"
	web := func(body, more string) string {
		return "const app = express()\napp.get('/x', (req, res) => {\n" + body + "\n})\n" + more
	}
	for name, c := range map[string]struct {
		files       map[string]string
		parts       []string // some of them
		unsure      []string // all of them
		file        string   // a change there is another hash
		old, change string
	}{
		"go: an interface whose methods are in a package nobody here imports": {
			files: map[string]string{"go.mod": mod, "api/a.go": goServer + `type server struct{ store Store }

type Store interface{ DeleteOrder(id string); Close() }

var s server

func serve(w http.ResponseWriter, r *http.Request) { s.store.DeleteOrder(r.FormValue("id")) }
`, "pg/pg.go": "package pg\n\ntype DB struct{}\n\nfunc (DB) DeleteOrder(id string) { println(id) }\n\nfunc (DB) Close() {}\n",
				"other/o.go": "package other\n\ntype O struct{}\n\nfunc (O) DeleteOrder(id string) {}\n"}, // it has no Close
			parts: []string{"pg/pg.go:5 DB.DeleteOrder", "api/a.go:11 s"},
			file:  "pg/pg.go", old: "println(id)", change: "print(id)"},
		"go: a function given as a value": {
			files: map[string]string{"go.mod": mod, "api/a.go": goServer + `func serve(w http.ResponseWriter, r *http.Request) { each([]string{"a"}, wipe) }

func each(x []string, f func(string)) { for _, s := range x { f(s) } }

func wipe(s string) { println(s) }
`},
			parts: []string{"api/a.go:9 each", "api/a.go:11 wipe"},
			file:  "api/a.go", old: "println(s)", change: "print(s)"},
		"go: local functions of the one that registers": {
			files: map[string]string{"go.mod": mod, "api/a.go": `package api

import (
	"net/http"
	"os/exec"
)

func Routes(ask func() bool) {
	isAdmin := func(r *http.Request) bool {
		return r.Header.Get("x") == "1"
	}
	var run = func(s string) {
		exec.Command(s).Run()
	}
	http.HandleFunc("/x", func(w http.ResponseWriter, r *http.Request) {
		if isAdmin(r) && ask() {
			run(r.URL.Path)
		}
	})
}
`},
			parts: []string{"api/a.go:9 isAdmin", "api/a.go:12 run"}, unsure: []string{"ask"},
			file: "api/a.go", old: `"x") == "1"`, change: `"x") == "2"`},
		"go: a list that is asked": {
			files: map[string]string{"go.mod": mod, "api/a.go": goServer + `func serve(w http.ResponseWriter, r *http.Request) { if allowed[r.Method] && len(r.Host) < limit { w.WriteHeader(1) } }

const limit = 7
`, "api/b.go": "package api\n\nvar allowed = map[string]bool{\n\t\"GET\": true,\n}\n"},
			parts: []string{"api/b.go:3 allowed", "api/a.go:9 limit"},
			file:  "api/b.go", old: `"GET"`, change: `"PUT"`},
		"go: a function kept in a field, one of a list, and a name nobody has": {
			files: map[string]string{"go.mod": mod, "api/a.go": goServer + `type server struct {
	check func(*http.Request) bool
	by    map[string]func()
	name  string
}

func serve(w http.ResponseWriter, r *http.Request) {
	s := server{}
	if s.check(r) { s.by[s.name](); gone(s.name) }
}
`},
			unsure: []string{"check", "by", "gone"}},
		"go: other modules, and what cannot be known of one's own": {
			files: map[string]string{"go.mod": mod, "api/a.go": "package api\n\nimport (\n\t\"net/http\"\n\n\t\"ex.com/m/missing\"\n\t\"other.com/lib\"\n)\n\n" +
				"func Routes() { http.HandleFunc(\"/x\", serve) }\n\nfunc serve(w http.ResponseWriter, r *http.Request) {\n\tlib.Do(lib.New(), max(1, 2))\n\tmissing.Do()\n\tr.FormValue(\"x\")\n}\n",
				"b/b.go": "package b\n\ntype T struct{}\n\nfunc (T) FormValue() {}\n"}, // r is a pointer to what is of another module
			unsure: []string{"missing.Do"}},
		"script: a constructor, a function given as a value, a list": {
			files: map[string]string{"a.ts": "import { Orders } from './orders'\nimport { LIMIT } from './limit'\n" + web("  new Orders(req);\n  [1].forEach(wipe);\n  if (LIMIT.includes(req.ip)) res.end()", "function wipe(x) { one(x) }\nfunction one(x) {}\n"),
				"orders.ts": "export class Orders {\n  constructor(req) { check(req) }\n}\nfunction check(r) {}\n", "limit.ts": "export const LIMIT = ['a']\n"},
			parts: []string{"orders.ts:2 Orders.constructor", "orders.ts:4 check", "a.ts:9 wipe", "a.ts:10 one", "limit.ts:1 LIMIT"}, unsure: []string{"express"},
			file: "limit.ts", old: "'a'", change: "'b'"},
		"script: local functions, a parameter's function, classes with more than a constructor": {
			files: map[string]string{"a.ts": `import express from 'express'
import { helper } from '@/lib/helper'
class Base {}
class Order extends Base {}
export function routes(ask) {
  const app = express()
  const isAdmin = (r) =>
    r.x === 1
  app.get('/x', (req, res) => {
    const { a, b: [c = other()] } = req
    try { if (isAdmin(req) && ask()) new Order(a, c) } catch (e) { console.log(e) }
    for (const i of [a]) JSON.stringify(i)
    helper(a)
    req.db.save(a)
  })
}
function other() {}
export const db = { save: other }
`, "package.json": `{"dependencies": {"express": "4"}}`},
			parts: []string{"a.ts:7 isAdmin", "a.ts:17 other"}, unsure: []string{"ask", "Order", "helper", "save"},
			file: "a.ts", old: "r.x === 1", change: "r.x === 2"},
		"script: files of one page know each other's names": {
			files: map[string]string{"a.js": web("  draw(req); open(req); tell(req)", ""), "b.js": "function draw(x) { paint(x) }\nfunction paint(x) {}\n", "c.js": "export function tell(x) {}\n"},
			parts: []string{"b.js:1 draw", "b.js:2 paint"}, unsure: []string{"express", "open", "tell"},
			file: "b.js", old: "function paint(x) {}", change: "function paint(x) { x() }"},
	} {
		t.Run(name, func(t *testing.T) {
			p := packOf(t, factsOf(t, c.files), entryName(c.files), 10000)
			names := partNames(p)
			for _, want := range c.parts {
				if !slices.Contains(names, want) {
					t.Errorf("there is no %q in %v", want, names)
				}
			}
			if !slices.Equal(slices.Sorted(slices.Values(p.Unsure)), slices.Sorted(slices.Values(c.unsure))) || len(p.Left) > 0 {
				t.Errorf("unsure %v, want %v; left %v; parts %v", p.Unsure, c.unsure, p.Left, names)
			}
			if p.Whole() != (len(c.unsure) == 0) {
				t.Errorf("whole is %v", p.Whole())
			}
			if c.file == "" {
				return
			}
			if !strings.Contains(c.files[c.file], c.old) {
				t.Fatalf("there is no %q", c.old)
			}
			c.files[c.file] = strings.Replace(c.files[c.file], c.old, c.change, 1)
			if packOf(t, factsOf(t, c.files), entryName(c.files), 10000).Hash == p.Hash {
				t.Error("the hash is the same")
			}
		})
	}
}

func entryName(files map[string]string) string {
	if files["go.mod"] != "" {
		return "/x"
	}
	return "GET /x"
}

// Code that has nothing to do with an entry does not change its packet.
func TestPack_StrangersChangeNothing(t *testing.T) {
	script := map[string]string{
		"a.ts":      "import { Orders } from './orders'\nconst app = express()\napp.get('/x', (req, res) => { const o = make(); o.go(req) })\nfunction make() { return new Orders() }\n",
		"orders.ts": "export class Orders { go(req) { eval(req.body) } }\n",
	}
	golang := map[string]string{"go.mod": "module ex.com/m\n", "api/a.go": goServer + "func serve(w http.ResponseWriter, r *http.Request) { pick().Go() }\n\nfunc pick() interface{ Go() } { return T{} }\n\ntype T struct{}\n\nfunc (T) Go() {}\n"}
	for name, c := range map[string]struct {
		files          map[string]string
		part           string
		file, stranger string
	}{
		"script": {script, "orders.ts:1 Orders.go", "z.ts", "export class A { go() {} }\nexport class B { go() {} }\n"},
		"go":     {golang, "api/a.go:13 T.Go", "z/z.go", "package z\n\ntype A struct{}\n\nfunc (A) Go() {}\n\ntype B struct{}\n\nfunc (B) Go() {}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			was := packOf(t, factsOf(t, c.files), entryName(c.files), 4000)
			c.files[c.file] = c.stranger
			now := packOf(t, factsOf(t, c.files), entryName(c.files), 4000)
			if now.Hash != was.Hash {
				t.Error("another hash")
			}
			if !slices.Contains(partNames(was), c.part) || !slices.Equal(partNames(was), partNames(now)) {
				t.Errorf("parts %v, then %v", partNames(was), partNames(now))
			}
			if !slices.Contains(now.Unsure, c.part[strings.LastIndexByte(c.part, '.')+1:]) {
				t.Errorf("it may be to one of the others now: unsure %v", now.Unsure)
			}
		})
	}
}

// What is behind the last step is told, and what a file that is not read has.
func TestPack_WhatIsFurtherIsTold(t *testing.T) {
	p := packOf(t, factsOf(t, packProject), "/x", 10000)
	if !slices.Equal(p.Deeper, []string{"fourth"}) || !p.Whole() {
		t.Errorf("deeper %v, unsure %v, left %v", p.Deeper, p.Unsure, p.Left)
	}
	files := map[string]string{"go.mod": "module ex.com/m\n", "api/a.go": goServer + "func serve(w http.ResponseWriter, r *http.Request) { made() }\n", "api/b.go": "package api\n\nfunc made() { other() }\n\nfunc other() {}\n"}
	f := factsOf(t, files)
	for i := range f.Files {
		f.Files[i].Generated = f.Files[i].Path == "api/b.go"
	}
	p = packOf(t, f, "/x", 4000)
	if !slices.Contains(partNames(p), "api/b.go:5 other") || !slices.Equal(p.Unsure, []string{"names in api/b.go, which is not read"}) {
		t.Errorf("parts %v, unsure %v", partNames(p), p.Unsure)
	}
	files["api/b.go"] = "package api\n\nfunc made() { x := ; }\n"
	if p = packOf(t, factsOf(t, files), "/x", 4000); !slices.Equal(p.Unsure, []string{"code that cannot be read"}) {
		t.Errorf("a broken file: unsure %v", p.Unsure)
	}
}

// A check of a library is no code of the project, and it is told.
func TestPack_LibraryAroundAnEntryIsTold(t *testing.T) {
	p := packOf(t, factsOf(t, map[string]string{"go.mod": "module ex.com/m\n", "a.go": `package m

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"other.com/jwtauth"
)

func routes() {
	r := chi.NewRouter()
	r.Use(middleware.Logger, jwtauth.Verifier(1))
	r.With(gone).Get("/x", http.StripPrefix("/x", http.HandlerFunc(serve)))
}

func serve(w http.ResponseWriter, r *http.Request) {}
`}), "GET /x", 4000)
	if !slices.Equal(p.Outside, []string{"http.StripPrefix", "middleware.Logger", "jwtauth.Verifier"}) || !slices.Equal(p.Unsure, []string{"gone"}) {
		t.Errorf("outside %v, unsure %v", p.Outside, p.Unsure)
	}
	p = packOf(t, factsOf(t, map[string]string{"package.json": `{"dependencies": {"express": "4", "helmet": "1"}}`,
		"a.ts": "import express from 'express'\nimport helmet from 'helmet'\nimport own from '~/own'\nconst app = express()\napp.use(helmet())\napp.use(own)\napp.get('/x', (req, res) => {})\n"}), "GET /x", 4000)
	if !slices.Equal(p.Outside, []string{"helmet"}) || !slices.Equal(p.Unsure, []string{"own"}) {
		t.Errorf("outside %v, unsure %v", p.Outside, p.Unsure)
	}
}
