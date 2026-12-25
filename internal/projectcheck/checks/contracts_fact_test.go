package checks

import (
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

const contractsNet = "import \"net/http\"\n\n"

// What a fact is told of: the call, the routes, the handlers and the settings
// are all seen, and are all plain.
func TestContracts_AFactIsShownWhole(t *testing.T) {
	express := "import express from 'express';\nimport cors from 'cors';\nconst app = express();\nconst things = express.Router();\napp.use(express.json()); app.use(cors());\nthings.get('/things/:id', show);\napp.use('/v1', things);\napp.get('/a', show);\napp.get('/b/:id', show);\nhttp.createServer(app).listen(3000);\n"
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"net/http and fetch":           {contractsWith("fetch('/nope');", nil), "/nope"},
		"on window":                    {contractsWith("window.fetch('/nope');", nil), "/nope"},
		"a constant beside it":         {contractsWith("const gone = '/nope';\nfetch(gone);", nil), "/nope"},
		"a constant of a constant":     {contractsWith("const root = '/no';\nconst gone = root + 'pe';\nfetch(gone);", nil), "/nope"},
		"a constant that is imported":  {contractsWith("import { API } from './names';\nfetch(API.gone);", map[string]string{"names.ts": "export const API = { gone: '/nope' };\n"}), "/nope"},
		"axios":                        {contractsWith("import axios from 'axios';\naxios.get('/nope');", nil), "/nope"},
		"axios, required":              {contractsWith("const axios = require('axios');\naxios.post('/nope', data);", nil), "/nope"},
		"http.Get":                     {contractsWith("", map[string]string{"more.go": contractsNet + "func run(mux *http.ServeMux) { http.ListenAndServe(\":8080\", mux) }", "c/c.go": "package c\n\nimport \"net/http\"\n\nconst host = \"http://localhost:8080\"\n\nfunc call() { http.Get(host + \"/nope\") }\n"}), "/nope"},
		"the default mux":              {contractsWith("fetch('/nope');", map[string]string{"more.go": contractsNet + "type things struct{}\n\nfunc run() { http.Handle(\"GET /things/{id}\", &things{}); http.ListenAndServe(\":80\", nil) }"}), "/nope"},
		"a server in a script":         {map[string]string{"s.js": express, "c.ts": contractsClient + "fetch('/nope');\n"}, "/nope"},
		"a router of another file":     {map[string]string{"s.js": express + "import more from './more.js';\nimport { less } from './less.js';\napp.use('/v2', more); app.use(less);\n", "more.js": "import { Router } from 'express';\nconst more = Router();\nmore.get('/x', show);\nexport default more;\n", "less.js": "import { Router } from 'express';\nexport const less = Router();\n", "c.ts": contractsClient + "fetch('/nope');\n"}, "/nope"},
		"at the port it listens at":    {map[string]string{"s.js": express, "c.ts": contractsClient + "fetch('http://localhost:3000/nope');\n"}, "/nope"},
		"libraries that serve nothing": {contractsWith("import React from 'react';\nfetch('/nope');", map[string]string{"package.json": "{\"dependencies\": {\"react\": \"19\"}, \"devDependencies\": {\"typescript\": \"6\", \"@types/react\": \"19\"}}\n", "tsconfig.json": "{\"compilerOptions\": {\"target\": \"ES2022\"}}\n"}), "/nope"},
		"a channel of the project":     {map[string]string{"s.ts": "import { EventEmitter } from 'node:events';\nconst bus = new EventEmitter();\nbus.on('user.login', (u) => u);\nbus.emit('user.login');\nbus.emit('user.gone');\n"}, "user.gone"},
		"a channel that is imported":   {map[string]string{"bus.ts": "import { EventEmitter } from 'events';\nexport const bus = new EventEmitter();\n", "a.ts": "import { bus } from './bus';\nbus.on('user.login', (u) => u);\n", "b.ts": "import { bus } from './bus.js';\nbus.emit('user.login');\nbus.emit('user.gone');\n"}, "user.gone"},
	} {
		if got := contractsSaid(t, "contracts.missing", c.files); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// All else is for a person: nothing of it is said for certain. What a route
// that is read does answer is not even asked about.
func TestContracts_WhatIsNotShownIsNoFact(t *testing.T) {
	inGo := func(body string) map[string]string {
		return map[string]string{"more.go": contractsNet + "func more(r R, mux *http.ServeMux, h http.HandlerFunc) {\n\t" + body + "\n}"}
	}
	file := func(name, body string) map[string]string { return map[string]string{name: body + "\n"} }
	for name, c := range map[string]struct {
		call string
		more map[string]string
		want string
	}{
		// Routes of more than words and whole parameters.
		"gorilla, by a pattern":      {"fetch('/files/a/b');", inGo(`r.HandleFunc("/files/{path:.*}", h)`), ""},
		"express, by a pattern":      {"fetch('/files/a/b');", file("srv.js", "app.get('/files/:path(.*)', (q, s) => s.end());"), ""},
		"hono, by a pattern":         {"fetch('/files/a/b');", file("srv.js", "app.get('/files/:path{.+}', (c) => c.text(''));"), ""},
		"a parameter in a word":      {"fetch('/v1/users');", inGo(`r.HandleFunc("/v{version}/users", h)`), ""},
		"a parameter after a sign":   {"fetch('/@bob');", file("srv.js", "app.get('/@:name', (q, s) => s.end());"), ""},
		"another case":               {"fetch('/Things/all');", file("srv.js", "app.get('/things/all', (q, s) => s.end());"), "?/Things/all"},
		"and what they do not match": {"fetch('/nope');", inGo(`r.HandleFunc("/v{version}/users", h)`), "?/nope"},
		// Handlers that are not seen as such.
		"http.Handle with a state":    {"fetch('/things/7');", inGo(`http.Handle("GET /things/{id}", &things{})`), ""},
		"a mux, with a state":         {"fetch('/things/7');", inGo(`mux.Handle("GET /things/{id}", things{db: db})`), ""},
		"a field, with a state":       {"fetch('/things/7');", inGo(`s.web.Handle("GET /things/{id}", &things{})`), ""},
		"api is given":                {"fetch('/things/7');", file("srv.js", "import express from 'express';\nexport default (api) => { api.get('/things/:id', showThing); };"), ""},
		"api is imported":             {"fetch('/things/7');", map[string]string{"srv.js": "import { api } from './api.js';\napi.get('/things/:id', showThing);\n", "api.js": "import express from 'express';\nexport const api = express();\n"}, ""},
		"api, and another address":    {"fetch('/nope');", file("srv.js", "import express from 'express';\nexport default (api) => { api.get('/things', showThing); };"), "?/nope ?/things"},
		"a server by hand":            {"fetch('/live');", file("srv.js", "import http from 'node:http';\nhttp.createServer((incoming, res) => all[incoming.url](res)).listen(80);"), "?/live"},
		"by hand, named on its own":   {"fetch('/live');", file("srv.js", "import { createServer } from 'http';\nimport { serve } from './serve.js';\ncreateServer(serve).listen(80);"), "?/live"},
		"by an event":                 {"fetch('/live');", file("srv.js", "server.on('request', (incoming, res) => all[incoming.url](res));"), "?/live"},
		"a handler with its own way":  {"fetch('/live');", map[string]string{"more.go": contractsNet + "func (s *site) ServeHTTP(w http.ResponseWriter, in *http.Request) { s.serve(w, in) }"}, "?/live"},
		"a function for all":          {"fetch('/live');", inGo(`http.ListenAndServe(":80", http.HandlerFunc(hello))`), "?/live"},
		"a function by a name":        {"fetch('/live');", inGo(`all := http.HandlerFunc(hello); http.ListenAndServe(":80", all)`), "?/live"},
		"a table with a loop":         {"fetch('/live');", map[string]string{"more.go": contractsNet + "var all = []route{{\"GET\", \"/x\", live}}"}, "?/live"},
		"a way of one's own":          {"fetch('/live');", inGo(`s.on("/x", live)`), "?/live"},
		"middleware of one's own":     {"fetch('/live');", file("srv.js", "app.use((incoming, res, next) => all[incoming.url] ? all[incoming.url](res) : next());"), "?/live"},
		"in a chain":                  {"fetch('/live');", file("srv.js", "import express from 'express';\nexpress().get('/x', (q, s) => s.end()).use((incoming, res) => all[incoming.url](res));"), "?/live"},
		"by another way to listen":    {"fetch('/live');", file("srv.js", "import http from 'http';\nhttp.createServer().addListener('request', serve);"), "?/live"},
		"a plugin of its own":         {"fetch('/live');", file("srv.js", "import fastify from 'fastify';\nfastify().register(async (f) => { f.all(at, live); });"), "?/live"},
		"a worker":                    {"fetch('/live');", file("srv.js", "export default { fetch(incoming) { return all[incoming.url](); } };"), "?/live"},
		"a service worker":            {"fetch('/live');", file("sw.js", "self.addEventListener('fetch', (e) => e.respondWith(find(e)));"), "?/live"},
		"a hook that takes all":       {"fetch('/live');", inGo("mux.HandleFunc(\"GET /\", h)"), "?/live"},
		"in Go, by the URI":           {"fetch('/live');", inGo("h = func(w W, in *I) { all[in.RequestURI](w) }"), "?/live"},
		"in Go, a wrapped router":     {"fetch('/live');", inGo("http.ListenAndServe(\":80\", wrap(mux))"), "?/live"},
		"in Go, a library's version":  {"fetch('/live');", map[string]string{"more.go": "import \"example.org/lib/v2\"\n\nfunc more() { lib.Serve() }"}, "?/live"},
		"gin's files, by a text":      {"fetch('/files/doc');", inGo("r.Static(\"/files\", \"./public\")"), "?/files/doc"},
		"and by a constant":           {"fetch('/files/doc');", map[string]string{"more.go": "import \"github.com/gin-gonic/gin\"\n\nfunc more(r *gin.Engine) { r.Static(files, \"./public\") }"}, "?/files/doc"},
		"files of a group":            {"fetch('/files/doc');", map[string]string{"more.go": "import \"github.com/gin-gonic/gin\"\n\nfunc more(r *gin.Engine) { public := r.Group(\"/x\"); public.Static(files, \"./public\") }"}, "?/files/doc"},
		"a handler of a type":         {"fetch('/things/7');", inGo("mux.HandleFunc(\"GET /things/{id}\", handle[Thing])"), ""},
		"a handler out of a table":    {"fetch('/things/7');", inGo("mux.Handle(\"GET /things/{id}\", all[\"x\"])"), ""},
		"the same, by a constant":     {"fetch('/things');", map[string]string{"more.go": contractsNet + "const things = \"/things\"\n\nfunc more(mux *http.ServeMux) { mux.HandleFunc(things, handle[Thing]) }"}, ""},
		"in a script, out of a table": {"fetch('/live');", file("srv.js", "api.get('/things', handlers['show']);"), "?/live ?/things"},
		"Go has no page":              {"", map[string]string{"c/c.go": "package c\n\nimport \"net/http\"\n\nfunc call() {\n\treq, _ := http.NewRequest(\"GET\", \"/containers/json\", nil)\n\treq.URL.Host = \"docker\"\n}\n"}, "?/containers/json"},
		"a library's own way below":   {"fetch('/livez');", map[string]string{"more.go": "import \"github.com/gofiber/fiber/v2/middleware/healthcheck\"\n\nfunc more(app A) { app.Use(healthcheck.New()) }"}, "?/livez"},
		"chi's heartbeat":             {"fetch('/ping');", map[string]string{"more.go": "import \"github.com/go-chi/chi/v5/middleware\"\n\nfunc more(app A) { app.Use(middleware.Heartbeat(\"/ping\")) }"}, "?/ping"},
		"another thing of the file":   {"fetch('/live');", map[string]string{"srv.js": "import express from 'express';\nimport { things, guard } from './things.js';\nconst app = express();\napp.use('/v1', things); app.use(guard);\n", "things.js": "import { Router } from 'express';\nexport const things = Router();\nexport const guard = (incoming, res, next) => all[incoming.url](res);\n"}, "?/live"},
		"a handler if there is one":   {"fetch('/live');", file("srv.js", "app.all(path, on && show);"), "?/live"},
		"a router of one's own":       {"fetch('/live');", map[string]string{"srv.js": "import express from 'express';\nimport { makeRouter } from './make.js';\nconst app = express();\nconst mine = makeRouter();\napp.use(mine);\n", "make.js": "export const makeRouter = () => all;\n"}, "?/live"},
		"another name of a router":    {"fetch('/live');", map[string]string{"srv.js": "import express from 'express';\nimport { things } from './things.js';\nexpress().use(things);\n", "things.js": "import { Router } from 'express';\nconst things = Router();\nconst guard = (incoming, res) => all(incoming, res);\nexport { guard as things, things as more };\n"}, "?/live"},
		"a library nobody knows":      {"fetch('/live');", file("srv.js", "import serve from 'some-lib';\nserve();"), "?/live"},
		"and in the settings":         {"fetch('/live');", file("package.json", "{\"dependencies\": {\"some-lib\": \"1\"}}"), "?/live"},
		"a library, in Go":            {"fetch('/live');", map[string]string{"more.go": "import \"example.org/lib\"\n\nfunc more() { lib.Serve() }"}, "?/live"},
		// Calls that are taken for others.
		"a parameter":                  {"export const load = (url) => fetch(url);", file("nav.ts", "const url = '/settings/profile';\nnav.push(url);"), ""},
		"a parameter in the same file": {"function go() { const url = '/settings/profile'; nav.push(url); }\nexport const load = (url) => fetch(url);", nil, ""},
		"in Go, a parameter":           {"", map[string]string{"c/a.go": "package c\n\nconst url = \"http://localhost:80/settings/profile\"\n", "c/b.go": "package c\n\nimport \"net/http\"\n\nfunc load(url string) { http.Get(url) }\n"}, ""},
		"a constant of no import":      {"fetch(gone);", file("names.ts", "export const gone = '/nope';"), "?/nope"},
		"a let":                        {"let gone = '/nope';\nfetch(gone);", nil, ""},
		"a constant with more in it":   {"const API = { gone: '/nope', ...more };\nfetch(API.gone);", nil, ""},
		"a constant set again":         {"const API = { gone: '/nope' };\nAPI.gone = more;\nfetch(API.gone);", nil, ""},
		"a constant named twice":       {"import { gone as here } from './names';\nconst gone = '/nope';\nfetch(here);", file("names.ts", "export const gone = '/other';"), ""},
		"a server of another kind":     {"fetch('http://localhost:2525/nope');", map[string]string{"more.go": "func run() { s := mail.Server{Addr: \":2525\"}; s.Go() }"}, "?/nope"},
		"axios with a base":            {"import axios from 'axios';\naxios.defaults.baseURL = 'https://api.example.com'; axios.get('/things');", nil, "?/things"},
		"with a base elsewhere":        {"import axios from 'axios';\naxios.get('/things');", file("setup.ts", "import axios from 'axios';\naxios.defaults.baseURL = base();"), "?/things"},
		"axios with a base in place":   {"import axios from 'axios';\naxios.get('/things', { baseURL: 'https://api.example.com' });", nil, "?/things"},
		"axios, set as a whole":        {"import axios from 'axios';\nObject.assign(axios.defaults, base);\naxios.get('/things');", nil, "?/things"},
		"set in a page":                {"import axios from 'axios';\naxios.get('/things');", file("index.html", "<script>axios.defaults.baseURL = base;</script>"), "?/things"},
		"set in a component":           {"import axios from 'axios';\naxios.get('/things');", file("App.vue", "<script>setup(axios);</script>"), "?/things"},
		"an instance called axios":     {"import axios from '@/lib/axios';\naxios.get('/things');", nil, "?/things"},
		"axios from nowhere":           {"axios.get('/things');", nil, "?/things"},
		"a fetch that is imported":     {"import { fetch } from './far';\nfetch('/things');", nil, "?/things"},
		"a method called fetch":        {"sdk.fetch('/things');", nil, "?/things"},
		"a fetch of one's own":         {"window.fetch = far;\nfetch('/things');", nil, "?/things"},
		"half an address":              {"fetch(`/things/${id}`);", nil, "?/things/…"},
		"a socket":                     {"new WebSocket('/things');", nil, "?/things"},
		// What stands before the server.
		"nginx in a container":     {"fetch('/api/x');", file("docker/nginx/conf.d/default.conf", "location /api { proxy_pass http://back; }"), "?/api/x"},
		"nginx, a template":        {"fetch('/api/x');", file("nginx/default.conf.template", "location /api { proxy_pass http://back; }"), "?/api/x"},
		"Angular's proxy":          {"fetch('/api/x');", file("proxy.conf.json", "{\"/api\": {\"target\": \"http://localhost:9\"}}"), "?/api/x"},
		"the same by another name": {"fetch('/api/x');", file("dev.json", "{\"/api\": {\"target\": \"http://localhost:9\"}}"), "?/api/x"},
		"traefik by labels":        {"fetch('/api/x');", file("docker-compose.yml", "labels:\n  - traefik.http.routers.x.rule=PathPrefix(`/api`)"), "?/api/x"},
		"a file nobody can read":   {"fetch('/api/x');", file("app.conf", strings.Repeat("a = b\n", 1<<20)), "?/api/x"},
		"Netlify's rules":          {"fetch('/api/x');", file("public/_redirects", "/api/* https://back.example/:splat 200"), "?/api/x"},
		"HAProxy":                  {"fetch('/api/x');", file("deploy/edge.cfg", "frontend web\n  bind :80\n  default_backend app"), "?/api/x"},
		"another language":         {"fetch('/api/x');", file("srv.rb", "run App"), "?/api/x"},
	} {
		if got := contractsSaid(t, "contracts.missing", contractsWith(c.call, c.more)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// A message is missing for certain only on a channel that was made here.
func TestContracts_AMessageGoesToWhomItIsSent(t *testing.T) {
	const bus = "import { EventEmitter } from 'node:events';\nexport const bus = new EventEmitter();\nbus.on('user.login', (u) => u);\nbus.emit('user.login');\nbus.emit('user.gone');\n"
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"another's, with the same word":  {map[string]string{"s.ts": "bus.on('user.login', f);\nbus.send('user.login');\nanalytics.send('user.signed_up');\n"}, "?user.signed_up"},
		"another's, with one of ours":    {map[string]string{"s.ts": "bus.on('user.login', f);\nanalytics.send('user.login');\nanalytics.send('user.signed_up');\n"}, "?user.signed_up"},
		"over a wire":                    {map[string]string{"s.go": "package s\n\nvar all = map[string]H{\"chat.open\": open}\n", "c.ts": "conn.send('chat.open'); conn.send('chat.gone');\n"}, "?chat.gone"},
		"the control":                    {map[string]string{"s.ts": bus}, "user.gone"},
		"no handler on it":               {map[string]string{"s.ts": strings.Replace(bus, "bus.on(", "other.on(", 1)}, "?user.gone"},
		"given to others":                {map[string]string{"s.ts": bus + "attach(bus);\n"}, "?user.gone"},
		"given on by another file":       {map[string]string{"s.ts": bus, "b.ts": "import { bus } from './s';\nattach(bus);\n"}, "?user.gone"},
		"handled by a name nobody knows": {map[string]string{"s.ts": bus + "bus.on(name, f);\n"}, "?user.gone"},
		"by a word for all":              {map[string]string{"s.ts": bus + "bus.on('*', f);\n"}, "?user.gone"},
		"in a way of its own":            {map[string]string{"s.ts": bus + "bus.any(f);\n"}, "?user.gone"},
		"all of the file is taken":       {map[string]string{"s.ts": bus, "b.ts": "import * as all from './s';\nattach(all);\n"}, "?user.gone"},
		"taken from a place unknown":     {map[string]string{"s.ts": bus, "b.ts": "import { bus } from '@/s';\nattach(bus);\n"}, "?user.gone"},
		"by a name, in another way":      {map[string]string{"s.ts": bus + "bus.addListener(name, f);\n"}, "?user.gone"},
		"by a name, in a component":      {map[string]string{"s.ts": bus, "b.vue": "<script>import { bus } from './s'; bus.on(name, f)</script>\n"}, "?user.gone"},
		"in a file nobody parses":        {map[string]string{"s.ts": bus, "b.vue": "<script>bus.on('user.gone', f)</script>\n"}, "?user.gone"},
		"not the emitter one knows":      {map[string]string{"s.ts": strings.Replace(bus, "'node:events'", "'./far'", 1)}, ""},
	} {
		if got := contractsSaid(t, "contracts.missing", c.files); got != c.want && !(c.want == "" && got == string(rules.StateNotApplicable)) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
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
