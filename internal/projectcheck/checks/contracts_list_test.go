package checks

import (
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
)

const contractsNet = "import \"net/http\"\n\n"

// What nothing answers is for a person to look at, with the reason and the
// places: what answers it may be outside all that is read.
func TestContracts_WhatIsMissingIsForAPerson(t *testing.T) {
	for name, c := range map[string]struct {
		call         string
		more         map[string]string
		note, places string
	}{
		"an address":                {"fetch('/nope');", nil, "no route is seen that answers it", "[{c.ts 2}]"},
		"an address in Go":          {"", map[string]string{"c/c.go": "package c\n\nimport \"net/http\"\n\nfunc call() { http.Get(\"http://localhost:80/nope\") }\n"}, "no route is seen that answers it", "[{c/c.go 5}]"},
		"a constant of another":     {"import { API } from './names';\nfetch(API.gone);", map[string]string{"names.ts": "export const API = { gone: '/nope' };\n"}, "no route is seen that answers it", "[{c.ts 3} {names.ts 1}]"},
		"a route in other capitals": {"fetch('/B/7');", nil, "a route differs from it in capitals alone", "[{c.ts 2} {s.go 7}]"},
		"put together":              {"fetch(base + '/nope');", nil, "the address is put together while the program runs", "[{c.ts 2}]"},
		"of another server":         {"fetch('https://api.example.com/nope');", nil, "nothing here answers it: it is another program's, or missing (api.example.com)", "[{c.ts 2}]"},
		"a message":                 {"conn.send('chat.open'); conn.send('chat.gone');", nil, "nothing is seen that handles it", "[{c.ts 2}]"},
	} {
		files := contractsWith(c.call, c.more)
		files["t.go"] = "package s\n\nvar all = map[string]H{\"chat.open\": open}\n"
		o := outcomeOf(t, registered(t, "contracts.missing"), files)
		if len(o.Findings) != 1 {
			t.Errorf("%s: %+v", name, o.Findings)
			continue
		}
		if f := o.Findings[0]; !f.ByHand || f.Certainty != arch.CertaintySuspicion || f.Note != c.note || fmt.Sprint(f.Places) != c.places {
			t.Errorf("%s: by hand %v, %s, %q, %v", name, f.ByHand, f.Certainty, f.Note, f.Places)
		}
	}
}

// The list is read by a person: what is seen to be answered is not on it, and
// neither is an address that stands in a way nobody reads.
func TestContracts_WhatIsAnsweredIsNotListed(t *testing.T) {
	inGo := func(body string) map[string]string {
		return map[string]string{"more.go": contractsNet + "const livePath = \"/live\"\n\nfunc more(r R, mux *http.ServeMux, h http.HandlerFunc) {\n\t" + body + "\n}"}
	}
	file := func(name, body string) map[string]string { return map[string]string{name: body + "\n"} }
	inScript := func(body string) map[string]string { return file("srv.js", "const LIVE = '/live';\n"+body) }
	for name, c := range map[string]struct {
		call string
		more map[string]string
		want string
	}{
		// By a constant, in a way that is not read.
		"gorilla, by Path":      {"fetch('/live');", inGo("r.Methods(\"GET\").Path(livePath).HandlerFunc(h)"), ""},
		"gorilla, a new route":  {"fetch('/live');", inGo("r.NewRoute().Path(livePath).Handler(h)"), ""},
		"fiber's Use":           {"fetch('/live');", inGo("app.Use(livePath, live)"), ""},
		"by another name":       {"fetch('/live');", inGo("add := mux.HandleFunc; add(livePath, h)"), ""},
		"hono's on":             {"fetch('/live');", inScript("app.on('GET', LIVE, show);"), ""},
		"hono, in a chain":      {"fetch('/live');", inScript("const app = new Hono().get(LIVE, show);"), ""},
		"of another package":    {"fetch('/live');", map[string]string{"n/n.go": "package n\n\nconst Live = \"/live\"\n", "more.go": "import \"x/n\"\n\nfunc more() { add(n.Live, h) }"}, ""},
		"of another file":       {"fetch('/live');", map[string]string{"n.js": "export const LIVE = '/live';\n", "srv.js": "import { LIVE } from './n.js';\napp.on('GET', LIVE, show);\n"}, ""},
		"with a telling name":   {"fetch('/token');", map[string]string{"more.go": "const tokenPath = \"/token\"\n\nfunc more(mux M, h H) { mux.HandleFunc(tokenPath, h) }"}, ""},
		"and called by it, too": {"", map[string]string{"more.go": contractsNet + "const livePath = \"/live\"\n\nfunc more(h H) { add(livePath, h) }", "c/c.go": "package c\n\nimport \"net/http\"\n\nfunc call() { http.Get(\"http://localhost:80/live\") }\n"}, ""},
		"a sign of a pattern":   {"fetch('/abbcd');", inScript("app.get('/ab+cd', show);"), ""},
		// The caller's own constant answers nothing.
		"the call's constant":      {"const gone = '/nope';\nfetch(gone);", nil, "?/nope"},
		"and in use beside it":     {"const gone = '/nope';\nfetch(gone); log(gone);", nil, "?/nope"},
		"a parameter alone":        {"fetch('/nope');", file("x.js", "add('/:id', show);"), "?/nope"},
		"the start of a client's":  {"fetch('/api/nope');", file("x.js", "const base = '/api/'; use(base);"), "?/api/nope"},
		"by hand, a word":          {"fetch('/live');", inGo("if req.URL.Path == \"/live\" { h(w, req) }"), ""},
		"a guard of all below":     {"fetch('/api/nope');", inGo("if strings.HasPrefix(req.URL.Path, \"/api/\") { check(req) }"), "?/api/nope"},
		"the same in a script":     {"fetch('/api/nope');", inScript("if (req.url.startsWith('/api/')) check(req);"), "?/api/nope"},
		"files below an address":   {"fetch('/files/a/b');", inGo("r.Static(\"/files\", \"./public\")"), ""},
		"files of gorilla":         {"fetch('/files/a/b');", inGo("r.PathPrefix(\"/files/\").Handler(http.StripPrefix(\"/files/\", http.FileServer(dir)))"), ""},
		"a profiler":               {"fetch('/debug/heap');", inGo("r.Mount(\"/debug\", middleware.Profiler())"), ""},
		"files of express":         {"fetch('/files/a/b');", inScript("app.use('/files', express.static('public'));"), ""},
		"files at the top are not": {"fetch('/nope');", inScript("app.use('/', express.static('public'));"), "?/nope"},
		"a pattern with a host":    {"fetch('/live');", inGo("mux.HandleFunc(\"example.com/live\", h)"), ""},
		// In a language that is not read.
		"in Python":             {"fetch('/live');", file("srv.py", "@app.get(\"/live\")\ndef f(): pass"), ""},
		"in Python, no slash":   {"fetch('/live');", file("srv.py", "path(\"live/\", f)"), ""},
		"in Python, another":    {"fetch('/live');", file("srv.py", "path(\"alive/\", f)"), "?/live"},
		"in a test in Python":   {"fetch('/live');", file("srv_test.py", "x = \"/live\""), "?/live"},
		"in Rust, by its parts": {"fetch(`/things/${id}/x`);", file("srv.rs", "fn f() { route(\"/things/:id/x\", f) }"), ""},
		// Routes that are read.
		"gorilla, by a pattern":        {"fetch('/files/a/b');", inGo(`r.HandleFunc("/files/{path:.*}", h)`), ""},
		"express, by a pattern":        {"fetch('/files/a/b');", file("srv.js", "app.get('/files/:path(.*)', (q, s) => s.end());"), ""},
		"hono, by a pattern":           {"fetch('/files/a/b');", file("srv.js", "app.get('/files/:path{.+}', (c) => c.text(''));"), ""},
		"a parameter in a word":        {"fetch('/v1/users');", inGo(`r.HandleFunc("/v{version}/users", h)`), ""},
		"a parameter after a sign":     {"fetch('/@bob');", file("srv.js", "app.get('/@:name', (q, s) => s.end());"), ""},
		"http.Handle with a state":     {"fetch('/things/7');", inGo(`http.Handle("GET /things/{id}", &things{})`), ""},
		"a mux, with a state":          {"fetch('/things/7');", inGo(`mux.Handle("GET /things/{id}", things{db: db})`), ""},
		"a field, with a state":        {"fetch('/things/7');", inGo(`s.web.Handle("GET /things/{id}", &things{})`), ""},
		"api is given":                 {"fetch('/things/7');", file("srv.js", "import express from 'express';\nexport default (api) => { api.get('/things/:id', showThing); };"), ""},
		"api is imported":              {"fetch('/things/7');", map[string]string{"srv.js": "import { api } from './api.js';\napi.get('/things/:id', showThing);\n", "api.js": "import express from 'express';\nexport const api = express();\n"}, ""},
		"a handler of a type":          {"fetch('/things/7');", inGo("mux.HandleFunc(\"GET /things/{id}\", handle[Thing])"), ""},
		"a handler out of a table":     {"fetch('/things/7');", inGo("mux.Handle(\"GET /things/{id}\", all[\"x\"])"), ""},
		"the same, by a constant":      {"fetch('/things');", map[string]string{"more.go": contractsNet + "const things = \"/things\"\n\nfunc more(mux *http.ServeMux) { mux.HandleFunc(things, handle[Thing]) }"}, ""},
		"a parameter":                  {"export const load = (url) => fetch(url);", file("nav.ts", "const url = '/settings/profile';\nnav.push(url);"), ""},
		"a parameter in the same file": {"function go() { const url = '/settings/profile'; nav.push(url); }\nexport const load = (url) => fetch(url);", nil, ""},
		"in Go, a parameter":           {"", map[string]string{"c/a.go": "package c\n\nconst url = \"http://localhost:80/settings/profile\"\n", "c/b.go": "package c\n\nimport \"net/http\"\n\nfunc load(url string) { http.Get(url) }\n"}, ""},
		"a let":                        {"let gone = '/nope';\nfetch(gone);", nil, ""},
		"a constant with more in it":   {"const API = { gone: '/nope', ...more };\nfetch(API.gone);", nil, ""},
		"a constant set again":         {"const API = { gone: '/nope' };\nAPI.gone = more;\nfetch(API.gone);", nil, ""},
		"a constant named twice":       {"import { gone as here } from './names';\nconst gone = '/nope';\nfetch(here);", file("names.ts", "export const gone = '/other';"), ""},
	} {
		if got := contractsSaid(t, "contracts.missing", contractsWith(c.call, c.more)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// A call that plainly goes to somebody else's server is not listed.
func TestContracts_WhatGoesElsewhereIsNotListed(t *testing.T) {
	const page = "import { test } from '@playwright/test';\nawait page.evaluate(() => fetch('/cart/items'));\n"
	for name, c := range map[string]struct {
		more map[string]string
		want string
	}{
		"an extension of a browser":     {map[string]string{"ext/manifest.json": "{\"content_scripts\": [{\"js\": [\"content.js\"]}]}\n", "ext/src/content.js": "fetch('/cart/items');\n"}, ""},
		"another manifest":              {map[string]string{"ext/manifest.json": "{\"name\": \"x\"}\n", "ext/src/content.js": "fetch('/cart/items');\n"}, "?/cart/items"},
		"an extension that calls ours":  {map[string]string{"ext/manifest.json": "{\"content_scripts\": []}\n", "ext/content.js": "fetch('http://localhost:80/cart/items');\n"}, "?/cart/items"},
		"in a browser that is driven":   {map[string]string{"shop.ts": page}, ""},
		"by another driver":             {map[string]string{"shop.ts": strings.Replace(page, "'@playwright/test'", "'puppeteer-core'", 1)}, ""},
		"another application":           {map[string]string{"admin/package.json": "{}\n", "admin/src/orders.ts": "fetch('/orders'); fetch(base + '/orders/x');\n"}, ""},
		"one with a server beside it":   {map[string]string{"admin/package.json": "{}\n", "admin/srv.ts": "app.get('/x', (q, s) => s.end());\n", "admin/src/orders.ts": "fetch('/orders');\n"}, "?/orders"},
		"one that calls ours, too":      {map[string]string{"admin/package.json": "{}\n", "admin/src/orders.ts": "fetch('/orders'); fetch('/a');\n"}, "?/orders"},
		"one with others inside of it":  {map[string]string{"admin/package.json": "{}\n", "admin/ui/package.json": "{}\n", "admin/ui/a.ts": "fetch('/a');\n", "admin/src/orders.ts": "fetch('/orders');\n"}, ""},
		"one with a base of ours":       {map[string]string{"admin/package.json": "{}\n", "admin/src/orders.ts": "fetch('http://localhost:80/orders');\n"}, "?/orders"},
		"the application of all of it":  {map[string]string{"package.json": "{}\n", "src/orders.ts": "fetch('/orders');\n"}, "?/orders"},
		"a script that has no manifest": {map[string]string{"src/orders.ts": "fetch('/orders');\n"}, "?/orders"},
	} {
		if got := contractsSaid(t, "contracts.missing", contractsWith("", c.more)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	o := outcomeOf(t, registered(t, "contracts.missing"), contractsWith("", map[string]string{"shop.ts": page}))
	if want := "1 address is asked of another program's server"; o.Note != want {
		t.Errorf("%q", o.Note)
	}
}

// An event that never leaves a program has too many ways to be heard: it is
// not compared, however its emitter is handed on.
func TestContracts_AnEventInsideAProgramIsNotListed(t *testing.T) {
	const bus = "import { EventEmitter } from 'node:events';\nexport const bus = new EventEmitter();\nbus.on('user.login', (u) => u);\nconn.send('user.login');\nbus.emit('user.login');\nbus.emit('user.gone');\n"
	for name, files := range map[string]map[string]string{
		"on its own":       {"s.ts": bus},
		"given in a thing": {"s.ts": bus + "attach({ bus });\n"},
		"by a third file":  {"s.ts": bus, "c.ts": "import { bus } from './s';\nexport const context = { bus };\n", "d.ts": "import { context } from './c';\ncontext.bus.on(n, f);\n"},
		"returned":         {"s.ts": bus + "export function make() { return { bus }; }\n"},
		"by a module":      {"s.js": bus + "module.exports = { bus };\n", "d.js": "require('./s').bus.on(n, f);\n"},
		"of a package":     {"package.json": "{\"main\": \"s.js\"}\n", "s.js": bus},
	} {
		if got := contractsSaid(t, "contracts.missing", files); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// Who handles a message in a language that is not read, or in a page, handles
// it. A stand-in for the tests does not.
func TestContracts_WhoHandlesAMessage(t *testing.T) {
	for name, c := range map[string]struct{ file, body, want string }{
		"nobody":                {"x.ts", "export {};\n", "?chat.gone"},
		"in Rust":               {"x.rs", "fn f() { on(\"chat.gone\"); }\n", ""},
		"in a component":        {"x.vue", "<script>conn.on('chat.gone', f)</script>\n", ""},
		"a stand-in":            {"src/testing/host.ts", "switch (msg.type) { case 'chat.gone': break; }\n", "?chat.gone"},
		"a stand-in, in Python": {"src/testing/host.py", "x = \"chat.gone\"\n", "?chat.gone"},
		"what is no stand-in":   {"src/host.ts", "switch (msg.type) { case 'chat.gone': break; }\n", ""},
		"a list of names":       {"x.ts", "export const all = ['chat.gone'];\n", "?chat.gone"},
	} {
		files := map[string]string{"s.go": "package s\n\nvar all = map[string]H{\"chat.open\": open}\n", "c.ts": "conn.send('chat.open'); conn.send('chat.gone');\n", c.file: c.body}
		if got := contractsSaid(t, "contracts.missing", files); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// What a person types is compared with a word that starts like an address.
func TestContracts_ACommandIsNoRoute(t *testing.T) {
	const more = "\nfunc on(name string) {\n\tswitch name {\n\tcase \"/exit\":\n\t}\n\tif cmd.Name == \"/undo\" {\n\t}\n}\n"
	files := map[string]string{"s.go": contractsServer + more, "c.ts": contractsClient + "switch (command) { case '/clear': break; }\nif (name === '/help') help();\n"}
	if got := contractsSaid(t, "contracts.unused", files); got != "" {
		t.Errorf("%q", got)
	}
}

// What nobody can read by its nature costs the project nothing.
func TestContracts_WhatCannotBeReadIsANote(t *testing.T) {
	o := outcomeOf(t, registered(t, "contracts.missing"), contractsWith("fetch(url); lsp.request('textDocument/hover'); conn.send('chat.open');", map[string]string{"t.go": "package s\n\nvar all = map[string]H{\"chat.open\": open}\n"}))
	if want := "1 address is known only while the program runs; 1 message is of the language server protocol or MCP"; o.Partial != "" || o.Note != want {
		t.Errorf("partial %q, note %q", o.Partial, o.Note)
	}
}

func TestContracts_AnotherServerIsNamed(t *testing.T) {
	o := outcomeOf(t, registered(t, "contracts.missing"), contractsWith("fetch('https://me:pass@api.example.com/v1/x?k=1'); fetch('https://eu.example.com:8443/v1/x');", nil))
	if len(o.Findings) != 1 || !strings.Contains(o.Findings[0].Note, "api.example.com, eu.example.com:8443") || strings.Contains(o.Findings[0].Note, "pass") || o.Findings[0].Subject != "/v1/x" {
		t.Errorf("%+v", o.Findings)
	}
	for _, name := range []string{"API_KEY_V2", "authTokens", "SECRET_ID", "myPasswords"} {
		o := outcomeOf(t, registered(t, "contracts.missing"), contractsWith("const "+name+" = 'plainwords';\nfetch('https://api.example.com/x/' + "+name+" + '/y');", nil))
		if len(o.Findings) != 1 || o.Findings[0].Subject != "/x/…/y" {
			t.Errorf("%s: %+v", name, o.Findings)
		}
	}
}

// Go leaves out an empty text and a nil, and never a struct.
func TestContractsFields_AStructIsNeverLeftOut(t *testing.T) {
	const ts = "interface User { id: string; name: string; email: string; at: string }\n"
	for tag, want := range map[string]string{
		"At time.Time `json:\"at,omitempty\"`":          "",
		"At time.Time `json:\"at,omitzero\"`":           "~User.at",
		"At time.Time `json:\"at,omitempty,omitzero\"`": "~User.at",
		"At *time.Time `json:\"at,omitempty\"`":         "~User.at",
		"At Place `json:\"at,omitempty\"`":              "",
		"At *Place `json:\"at,omitempty\"`":             "~User.at",
		"At geo.Place `json:\"at,omitempty\"`":          "",
		"At struct{ X int } `json:\"at,omitempty\"`":    "",
		"At [2]int `json:\"at,omitempty\"`":             "",
		"At []int `json:\"at,omitempty\"`":              "~User.at",
		"At Word `json:\"at,omitempty\"`":               "~User.at",
	} {
		files := map[string]string{"api/user.go": strings.Replace(contractsFieldsUser(tag), "type User", "import (\n\t\"time\"\n\n\t\"example.org/geo\"\n)\n\ntype Place struct {\n\tX int\n}\n\ntype Word string\n\ntype User", 1),
			"geo/geo.go": "package geo\n\ntype Place struct {\n\tX int\n}\n", "web/user.ts": ts}
		if got := contractsSaid(t, "contracts.fields", files); got != want {
			t.Errorf("%s: %q, want %q", tag, got, want)
		}
	}
}
