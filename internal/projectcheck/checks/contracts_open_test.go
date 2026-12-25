package checks

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// contractsWith is the plain server and the client that calls all of it, and
// more files beside them. "more.go" is a file of the server's package.
func contractsWith(call string, more map[string]string) map[string]string {
	files := map[string]string{"s.go": contractsServer, "c.ts": contractsClient + call + "\n"}
	for name, body := range more {
		if name == "more.go" {
			body = "package s\n\n" + body + "\n"
		}
		files[name] = body
	}
	return files
}

// A way for a route to come in that is not read leaves what has no route to a
// person: "?". What is read whole answers, or leaves the fact a fact.
func TestContracts_ARouteNobodyReadsLeavesAddressesOpen(t *testing.T) {
	goBody := func(body string) map[string]string {
		return map[string]string{"more.go": "func more(r R, g G, cfg C, h H) {\n\t" + body + "\n}"}
	}
	goWith := func(imports, body string) map[string]string {
		return map[string]string{"more.go": "import (\n" + imports + "\n)\n\nfunc more(r chi.Router, mux *http.ServeMux, h H) {\n\t" + body + "\n}"}
	}
	script := func(body string) map[string]string { return map[string]string{"srv.js": body + "\n"} }
	const things, gone = "/v1/things/7", "/nope"
	for name, c := range map[string]struct {
		more map[string]string
		path string
		want string
	}{
		"the control": {nil, gone, gone},
		// Read, and it answers.
		"gin, the method first":           {goBody(`v := r.Group("/v1"); v.Handle("GET", "/things/:id", h)`), things, ""},
		"echo, the method first":          {goBody(`v := r.Group("/v1"); v.Add("GET", "/things/:id", h)`), things, ""},
		"chi, the method first":           {goBody(`r.Route("/v1", func(r R) { r.Method("GET", "/things/{id}", h) })`), things, ""},
		"chi, with a method's constant":   {goBody(`r.Route("/v1", func(r R) { r.MethodFunc(http.MethodGet, "/things/{id}", h) })`), things, ""},
		"httprouter":                      {goBody(`r.Handler("GET", "/v1/things/:id", h)`), things, ""},
		"gin, several methods":            {goBody(`r.Match([]string{"GET", "PUT"}, "/v1/things/:id", h)`), things, ""},
		"gorilla, a subrouter":            {goBody(`v := r.PathPrefix("/v1").Subrouter(); v.Methods("GET").Path("/things/{id}").HandlerFunc(h)`), things, ""},
		"express, a router of the file":   {script("const things = express.Router(); things.get('/things/:id', show); app.use('/v1', things);"), things, ""},
		"express, a router of a file":     {map[string]string{"srv.js": "import things from './things.js';\napp.use('/v1', things);\n", "things.js": "router.get('/things/:id', show);\n"}, things, ""},
		"koa":                             {script("const router = new Router(); router.get('/v1/things/:id', show); app.use(router.routes());"), things, ""},
		"by hand, on the path":            {goBody(`if req.URL.Path == "/v1/things/7" { h(w, req) }`), things, "?" + things},
		"by hand, on its start":           {goBody(`if strings.HasPrefix(req.URL.Path, "/v1/things") { h(w, req) }`), things, "?" + things},
		"named with the prefix elsewhere": {goBody(`paths := []string{"/things/7"}; use(paths)`), things, "?" + things},
		// The top of what is mounted, and what is a parameter alone below it.
		"chi, the top":                   {goBody(`r.Route("/users", func(r R) { r.Get("/", h) })`), "/users", ""},
		"chi, a parameter below":         {goBody(`r.Route("/users", func(r R) { r.Get("/{id}", h) })`), "/users/7", ""},
		"chi, a parameter, and its top":  {goBody(`r.Route("/users", func(r R) { r.Route("/{id}", func(r R) { r.Get("/", h) }) })`), "/users/7", ""},
		"chi, by Mount":                  {goBody(`r.Mount("/users", users()); s.Get("/", h)`), "/users", ""},
		"gin, the top":                   {goBody(`v := r.Group("/users"); v.GET("/", h)`), "/users", ""},
		"gin, the top by nothing":        {goBody(`v := r.Group("/users"); v.GET("", h)`), "/users", ""},
		"gin, another by nothing":        {goBody(`v := r.Group("/users"); v.GET("", h)`), gone, gone},
		"express, the top":               {script("const u = express.Router(); u.get('/', show); app.use('/users', u);"), "/users", ""},
		"express, a parameter below":     {script("const u = express.Router(); u.get('/:id', show); app.use('/users', u);"), "/users/7", ""},
		"express, too far below":         {script("const u = express.Router(); u.get('/:id', show); app.use('/users', u);"), "/users/7/x", "/users/7/x"},
		"hono, the top":                  {script("const u = new Hono(); u.get('/', show); app.route('/users', u);"), "/users", ""},
		"hono, with a base":              {script("const u = new Hono().basePath('/users'); u.get('/', show);"), "/users", ""},
		"fastify, the top":               {map[string]string{"srv.js": "import users from './users.js';\nfastify.register(users, { prefix: '/users' });\n", "users.js": "export default async (server) => { server.get('/', show); };\n"}, "/users", ""},
		"koa, the top":                   {script("const u = new Router({ prefix: '/users' }); u.get('/', show);"), "/users", ""},
		"the top of what nobody can say": {goBody(`r.Route(cfg.Prefix, func(r R) { r.Get("/", h) })`), "/users", "?/users"},
		// Read, and it is no route.
		"a group":                   {goBody(`v := r.Group("/v1"); v.GET("/things/:id", h)`), gone, gone},
		"a router of one's own":     {goBody(`r.Mount("/v1", things())`), gone, gone},
		"the usual middleware":      {script("app.use(express.json()); app.use(cors()); app.use(helmet());"), gone, gone},
		"middleware of one's own":   {map[string]string{"srv.js": "import { check } from './check.js';\napp.use(check);\napp.use((req, res, next) => next());\n", "check.js": "export const check = (req, res, next) => next();\n"}, gone, gone},
		"a map's get":               {script("const v = cache.get(key, () => load(key));"), gone, gone},
		"the path in the log":       {goBody(`log.Printf("%s", req.URL.Path)`), gone, gone},
		"the path of a page":        {script("if (window.location.pathname.length > 1) open();"), gone, gone},
		"an address in a page":      {script("const at = new URL(link.href); document.title = at.pathname.replace(/x$/, '');"), gone, gone},
		"a server that makes pages": {script("http.createServer((req, res) => { const at = new URL(req.url); all[at.pathname](\"document.title\"); });"), gone, "?" + gone},
		"a request given to others": {goWith("\t\"net/http\"\n\n\t\"github.com/go-chi/chi/v5\"", `r.Get("/z", func(w http.ResponseWriter, r *http.Request) { chi.URLParam(r, "id") })`), gone, gone},
		// Given to something else.
		"chi's Mount":                   {goBody(`r.Mount("/debug", middleware.Profiler())`), "/debug/vars", "?/debug/vars"},
		"chi's Mount, of a thing":       {goBody(`x := lib.New(); r.Mount("/debug", x)`), "/debug/vars", "?/debug/vars"},
		"gorilla's PathPrefix":          {goBody(`r.PathPrefix("/files").Handler(h)`), "/files/doc", "?/files/doc"},
		"gin's Static":                  {goBody(`r.Static("/files", dir)`), "/files/doc", "?/files/doc"},
		"express's use":                 {script("const lib = require('lib');\napp.use('/auth', lib());"), "/auth/in", "?/auth/in"},
		"a use with a function":         {script("app.use('/auth', (req, res) => res.end());"), "/auth/in", "?/auth/in"},
		"a library with no path":        {script("import { auth } from 'some-auth';\napp.use(auth(config));"), "/login", "?/login"},
		"a library's router":            {script("import admin from 'some-admin';\nconst panel = admin(db);\napp.use('/admin', panel);"), "/admin/x", "?/admin/x"},
		"a plugin of fastify":           {script("fastify.register(require('some-plugin'), { prefix: '/p' });"), "/p/x", "?/p/x"},
		"a library's, by its options":   {script("import { auth } from 'some-auth';\napp.use(auth({ session: store, logger }));"), "/login", "?/login"},
		"a library's, by its name":      {script("import { loginRoutes } from 'some-auth';\napp.use(loginRoutes());"), "/login", "?/login"},
		"the usual, imported":           {script("import express from 'express';\nimport cors from 'cors';\nimport rateLimit from 'express-rate-limit';\nconst limiter = rateLimit({});\napp.use(express.json()); app.use(cors()); app.use(limiter);"), gone, gone},
		"files at the top":              {script("app.use(express.static('public'));"), gone, "~" + gone},
		"a package called a blog":       {goWith("\t\"net/http\"\n\n\t\"example.org/blog\"", `blog.Register(mux)`), "/posts", "?/posts"},
		"another one's handlers":        {goWith("\t\"net/http\"\n\n\t\"example.org/handlers\"", `handlers.Register(mux)`), "/posts", "?/posts"},
		"another one's, all go through": {goWith("\t\"net/http\"\n\n\t\"example.org/login\"", `r.Use(login.New())`), "/posts", "?/posts"},
		"the usual in Go":               {goWith("\t\"net/http\"\n\n\t\"github.com/go-chi/chi/v5/middleware\"\n\t\"github.com/rs/cors\"", `r.Use(middleware.Logger, cors.Default().Handler)`), gone, gone},
		"echo's files":                  {goWith("\t\"net/http\"\n\n\t\"github.com/labstack/echo/v4/middleware\"", `e.Use(middleware.Static("public"))`), "/posts", "?/posts"},
		"a handler set later":           {goWith("\t\"net/http\"\n\n\t\"example.org/lib\"", `s := &http.Server{}; s.Handler = lib.New(); s.ListenAndServe()`), gone, "?" + gone},
		"hono's mount":                  {script("app.mount('/p', other.fetch);"), "/p/x", "?/p/x"},
		"the router given away":         {script("import swagger from 'some-swagger';\nswagger(app);"), "/docs", "?/docs"},
		"the mux given away":            {goWith("\t\"net/http\"\n\n\t\"example.org/swagger\"", `swagger.Register(mux)`), "/docs", "?/docs"},
		"the profiler":                  {goWith("\t\"net/http\"\n\t_ \"net/http/pprof\"", `_ = mux`), "/debug/heap", "?/debug/heap"},
		"a dev server's proxy":          {map[string]string{"vite.config.ts": "export default { server: { proxy: { '/api': 'http://10.0.0.1' } } };\n"}, "/api/x", "?/api/x"},
		"a proxy in the settings":       {map[string]string{"package.json": "{\"proxy\": \"http://10.0.0.1\"}\n"}, "/api/x", "?/api/x"},
		"a server before it":            {map[string]string{"deploy/nginx.conf": "location /api {}\n"}, "/api/x", "?/api/x"},
		"next's rewrites":               {map[string]string{"next.config.js": "module.exports = { async rewrites() { return [{ source: '/old/:p', destination: 'https://x.example/:p' }]; } };\n"}, "/old/x", "?/old/x"},
		"a proxy in Go":                 {goBody(`p := &httputil.ReverseProxy{Director: d}; use(p)`), gone, "?" + gone},
		// Routes nobody can read.
		"gin, out of the settings":      {goBody(`r.GET(cfg.Path, h)`), gone, "?" + gone},
		"gin, the method unknown":       {goBody(`r.Handle(cfg.Method, cfg.Path, h)`), gone, "?" + gone},
		"half of it known":              {goBody(`mux.HandleFunc("/x/"+cfg.Name+"/y", h)`), gone, "?" + gone},
		"of a host":                     {goBody(`mux.HandleFunc("example.com/x", h)`), gone, "?" + gone},
		"express, out of the settings":  {script("app.get(cfg.path, (q, s) => {});"), gone, "?" + gone},
		"express, by a pattern":         {script("app.get(/^\\/files\\/.*/, show);"), "/files/doc", "?/files/doc"},
		"express, by a list":            {script("app.get(['/x', '/y'], show);"), gone, "?" + gone},
		"express, in a loop":            {script("for (const [verb, path, f] of all) app[verb](path, f);"), gone, "?" + gone},
		"a method of its own":           {script("app.ws('/live', talk);"), gone, "?" + gone},
		"by hand, by a pattern":         {goBody(`if files.MatchString(req.URL.Path) { h(w, req) }`), gone, "?" + gone},
		"by hand, in a script":          {script("http.createServer((req, res) => { const f = all[req.url]; f(req, res); });"), gone, "?" + gone},
		"by hand, in a worker":          {script("export default { async fetch(request) { const u = new URL(request.url); return all[u.pathname](\"document.title\"); } };"), gone, "?" + gone},
		"a router by another name":      {script("import { Router } from 'express';\nexport default (r) => { r.get(cfg.path, show); };"), gone, "?" + gone},
		"by hand, by its name":          {script("const { pathname } = new URL(req.url); all[pathname]();"), gone, "?" + gone},
		"chi, by a name of its own":     {goWith("\t\"net/http\"\n\n\t\"github.com/go-chi/chi/v5\"", `public.Get(cfg.Path, h)`), gone, "?" + gone},
		"a server of a library":         {goWith("\t\"net/http\"\n\n\t\"example.org/lib\"", `http.ListenAndServe(":80", lib.New())`), gone, "?" + gone},
		"and in its settings":           {goWith("\t\"net/http\"\n\n\t\"example.org/lib\"", `s := &http.Server{Handler: lib.New()}; s.ListenAndServe()`), gone, "?" + gone},
		"a server of one's own":         {goWith("\t\"net/http\"\n\n\t\"github.com/go-chi/chi/v5\"", `http.ListenAndServe(":80", mux); http.ListenAndServe(":81", chi.NewRouter()); http.ListenAndServe(":82", nil)`), gone, gone},
		"a script's, of a library":      {script("import { handler } from 'some-lib';\nhttp.createServer(handler).listen(80);"), gone, "?" + gone},
		"a script's, of one's own":      {script("import express from 'express';\nconst app = express();\nhttp.createServer(app).listen(80);"), gone, gone},
		"a server of WebSockets":        {script("new WebSocketServer({ server });"), "/live", "?/live"},
		"a table of routes":             {script("Bun.serve({ routes: { '/x': { GET: show } } });"), gone, "?" + gone},
		"by hand, taken out of it":      {script("http.createServer((req, res) => { const { url } = req; all[url](req, res); });"), gone, "?" + gone},
		"by hand, by a pattern of URLs": {script("const files = new URLPattern({ pathname: '/f/:x' });"), gone, "?" + gone},
		"a plugin of a dev server":      {map[string]string{"vite.config.ts": "export default { plugins: [{ configureServer(server) { server.middlewares.use('/x', (req, res) => res.end()); } }] };\n"}, "/x/y", "?/x/y"},
		"an action of SvelteKit":        {map[string]string{"src/routes/login/+page.server.ts": "export const actions = { default: async () => {} };\n"}, "/login", "?/login"},
		"functions of a cloud":          {map[string]string{"serverless.yml": "functions: {}\n"}, gone, "?" + gone},
		"a server made of its contract": {map[string]string{"api/openapi.yaml": "paths: {}\n"}, gone, "?" + gone},
		// Routers that are not read.
		"NestJS":                {map[string]string{"x.controller.ts": "@Controller('cats')\nexport class Cats {\n  @Get(':id')\n  one() {}\n}\n"}, "/cats/7", "?/cats/7"},
		"Nuxt":                  {map[string]string{"server/api/hello.get.ts": "export default defineEventHandler(() => ({}));\n"}, "/api/hello", "?/api/hello"},
		"Nuxt, wrapped":         {map[string]string{"server/api/hello.ts": "export default guarded(() => ({}));\n"}, "/api/hello", "?/api/hello"},
		"Remix":                 {map[string]string{"app/routes/hello.tsx": "export async function loader() { return null; }\n"}, "/hello", "?/hello"},
		"a function of a cloud": {map[string]string{"functions/hello.ts": "export async function onRequestGet() {}\n"}, "/hello", "?/hello"},
		"an endpoint of Astro":  {map[string]string{"src/pages/hello.ts": "export const GET = () => new Response();\n"}, "/hello", "?/hello"},
		"another framework":     {map[string]string{"more.go": "import \"github.com/beego/beego/v2/server/web\"\n\nfunc more() { web.Router(\"/x\", c) }"}, gone, "?" + gone},
		"and in a script":       {script("import Hapi from '@hapi/hapi';\nstart(Hapi);"), gone, "?" + gone},
		"Python":                {map[string]string{"srv.py": "app = Flask(__name__)\n\n@app.route('/<path:p>')\ndef all(p): pass\n"}, gone, "?" + gone},
	} {
		if got := contractsSaid(t, "contracts.missing", contractsWith("fetch('"+c.path+"');", c.more)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// A server on this computer is not the project's for that.
func TestContracts_ALocalAddressIsTheProjectsWhenItListensThere(t *testing.T) {
	for name, c := range map[string]struct{ call, server, want string }{
		"another program":          {"fetch('http://localhost:11434/nope');", "", "?/nope"},
		"by a constant":            {"const HOST = 'http://127.0.0.1:11434';\nfetch(HOST + '/nope');", "", "?/nope"},
		"the project's":            {"fetch('http://localhost:8080/nope');", "func run() { http.ListenAndServe(\":8080\", nil) }", "/nope"},
		"by its address":           {"fetch('http://localhost:8080/nope');", "const addr = \"127.0.0.1:8080\"\n\nfunc run() { s := http.Server{Addr: addr}; s.ListenAndServe() }", "/nope"},
		"the settings of a client": {"fetch('http://localhost:11434/nope');", "var c = Config{Addr: \"localhost:11434\"}", "?/nope"},
		"a program it starts":      {"fetch('http://localhost:11434/nope');", "func run() { ollama.Start(\":11434\") }", "?/nope"},
		"beside the project's":     {"fetch('http://localhost:11434/nope');", "func run() { http.ListenAndServe(\":8080\", nil) }", "?/nope"},
		"a port nobody knows":      {"fetch(`http://localhost:${port}/nope`);", "func run() { http.ListenAndServe(\":8080\", nil) }", "?/nope"},
		"and it answers":           {"fetch('http://localhost:11434/a');", "", ""},
	} {
		if got := contractsSaid(t, "contracts.missing", contractsWith(c.call, map[string]string{"more.go": c.server})); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	const inGo = "package c\n\nimport \"net/http\"\n\nfunc call() { http.Get(\"http://localhost:11434/nope\") }\n"
	if got := contractsSaid(t, "contracts.missing", contractsWith("", map[string]string{"c/c.go": inGo})); got != "?/nope" {
		t.Errorf("in Go: %q", got)
	}
	if got := contractsSaid(t, "contracts.missing", contractsWith("fetch('http://localhost:3000/nope');", map[string]string{"srv.js": "app.listen(3000);\n"})); got != "/nope" {
		t.Errorf("a script that listens: %q", got)
	}
}

// A subject is stored and shown: it is the path that was compared, and holds
// nothing that may be a key.
func TestContracts_ASubjectIsThePathAlone(t *testing.T) {
	const secret = "sk-Aa1Bb2Cc3Dd4Ee5Ff6"
	for name, c := range map[string]struct{ call, want string }{
		"a key in the query":     {"const KEY = '" + secret + "';\nfetch(`https://api.example.com/v1/x?api_key=${KEY}`);", "?/v1/x"},
		"a user and a password":  {"fetch('https://me:" + secret + "@example.com/y');", "?/y"},
		"and at home":            {"fetch('http://me:" + secret + "@localhost:1/nope');", "?/nope"},
		"a token":                {"fetch('/nope?token=" + secret + "#" + secret + "');", "/nope"},
		"a key in the path":      {"fetch('https://hooks.example.com/hook/" + secret + "');", "?/hook/…"},
		"a key by its constant":  {"const BOT_TOKEN = 'plainwords';\nfetch('https://api.example.com/bot' + BOT_TOKEN + '/send');", "?/bot…/send"},
		"a word with a number":   {"fetch('/oauth2callback/address2Line1');", "/oauth2callback/address2Line1"},
		"a long word":            {"fetch('/getAllTheTransactionsOfOneCustomerById');", "/getAllTheTransactionsOfOneCustomerById"},
		"a user, and no scheme":  {"fetch(base + '/nope?token=" + secret + "');", "?/nope"},
		"one address, two calls": {"fetch('/nope?x=1'); fetch('/nope?x=2'); fetch(base + '/nope');", "/nope"},
		"a message":              {"conn.send('eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abc');", "?….….abc"},
	} {
		files := contractsWith(c.call, map[string]string{"t.go": "package s\n\nvar all = map[string]H{\"chat.open\": open}\n"})
		files["c.ts"] += "conn.send('chat.open');\n"
		o := outcomeOf(t, registered(t, "contracts.missing"), files)
		if strings.Contains(fmt.Sprintf("%+v", o), secret[6:]) || strings.Contains(fmt.Sprintf("%+v", o), "plainwords") {
			t.Errorf("%s: it shows the secret: %+v", name, o)
		}
		if got := contractsSaid(t, "contracts.missing", files); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	id := func(call string) string {
		o := outcomeOf(t, registered(t, "contracts.missing"), contractsWith(call, nil))
		if len(o.Findings) != 1 {
			t.Fatalf("%s: %+v", call, o)
		}
		return o.Findings[0].ID
	}
	if id("fetch('/nope?x=1');") != id("fetch('/nope?x=2&y=3#z');") {
		t.Error("its id moves with the query")
	}
	long := "/" + strings.Repeat("a-b/", 2000) + "end"
	for sub, files := range map[string]map[string]string{
		"contracts.missing": contractsWith("fetch('"+long+"');", nil),
		"contracts.unused":  contractsWith("", map[string]string{"more.go": "func more(mux *http.ServeMux, h H) { mux.HandleFunc(\"" + long + "\", h) }"}),
	} {
		o := outcomeOf(t, registered(t, sub), files)
		if len(o.Findings) != 1 || len(o.Findings[0].Subject) > 200 {
			t.Errorf("%s: %d findings, %.300v", sub, len(o.Findings), o.Findings)
		}
	}
}

// An address nobody knows anything of is no finding, and neither is a method
// of a protocol others wrote: both are said once.
func TestContracts_WhatIsNotKnownAtAllIsSaidOnce(t *testing.T) {
	files := contractsWith("fetch(url); fetch(`${a}/${b}`); fetch(url + '?x=1'); conn.send('chat.open');", map[string]string{
		"t.go": "package s\n\nvar all = map[string]H{\"chat.open\": open, \"textDocument/publishDiagnostics\": show}\n",
		"l.ts": "lsp.request('textDocument/hover'); mcp.request('tools/call'); mcp.notify('notifications/initialized');\n",
	})
	o := outcomeOf(t, registered(t, "contracts.missing"), files)
	if len(o.Findings) != 0 || o.Counts["addresses_unread"] != 3 || o.Counts["messages_of_others"] != 3 {
		t.Errorf("%+v", o)
	}
	if want := "3 addresses are known only while the program runs; 3 messages are of the language server protocol or MCP"; o.Partial != want {
		t.Errorf("%q", o.Partial)
	}
	// A project that has such a name itself is asked for the others of it.
	files = contractsWith("conn.request('tools/list'); conn.request('tools/gone');", map[string]string{"t.go": "package s\n\nvar all = map[string]H{\"tools/list\": open}\n"})
	if got := contractsSaid(t, "contracts.missing", files); got != "tools/gone" {
		t.Errorf("an MCP server: %q", got)
	}
}

// A client that is known has a base elsewhere: a path with no slash before it
// is one.
func TestContracts_AnAddressBesideTheBase(t *testing.T) {
	for call, want := range map[string][2]string{
		"axios.get('b/7');":     {"", ""},
		"fetch('b/7');":         {"", ""},
		"axios.get('things/7')": {"?/things/7", "~/b/{}"},
		"axios.get('things')":   {"", "~/b/{}"},
	} {
		files := map[string]string{"s.go": contractsServer, "c.ts": "fetch('/a');\n" + call + "\n"}
		for i, sub := range []string{"contracts.missing", "contracts.unused"} {
			if got := contractsSaid(t, sub, files); got != want[i] {
				t.Errorf("%s: %s: %q, want %q", call, sub, got, want[i])
			}
		}
	}
}

// Who handles messages nobody can name may handle any.
func TestContracts_AHandlerOfAnyName(t *testing.T) {
	const table = "package s\n\nvar all = map[string]H{\"chat.open\": open}\n\n"
	for name, c := range map[string]struct{ file, body, want string }{
		"registered by a variable": {"x.go", "package s\n\nfunc f() { srv.RegisterMethod(name, h) }\n", "?chat.gone"},
		"in a script":              {"x.ts", "rpc.setRequestHandler(Schema, async () => {});\n", "?chat.gone"},
		"a decorator":              {"x.ts", "class X {\n  @SubscribeMessage(EVENTS.gone)\n  on() {}\n}\n", "?chat.gone"},
		"by a name":                {"x.ts", "conn.onRequest(Hover.type, hover);\n", "?chat.gone"},
		"a message handed on":      {"x.ts", "if (h.onNotification) h.onNotification(project, msg);\n", "chat.gone"},
		"an event of anything":     {"x.ts", "emitter.on(event, () => {});\n", "chat.gone"},
	} {
		if got := contractsSaid(t, "contracts.missing", map[string]string{"s.go": table, "c.ts": "conn.send('chat.open'); conn.send('chat.gone');\n", c.file: c.body}); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// contractsBounded runs f and fails when it takes long. What it is about took
// minutes; the bound is wide for a machine that has other things to do.
func contractsBounded(t *testing.T, name string, f func()) {
	t.Helper()
	start := time.Now()
	f()
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("%s took %s", name, took)
	}
}

// Constants made of constants grow by powers when each is put together anew.
// The condition is asked with every check off.
func TestContracts_ConstantsOfConstants(t *testing.T) {
	const wide = 36
	var script, inGo strings.Builder
	script.WriteString("const c0 = '/abc';\n")
	inGo.WriteString("package k\n\nconst c0 = \"/abc\"\n")
	for i := 1; i <= 7; i++ {
		sum := strings.Repeat(fmt.Sprintf(" + c%d", i-1), wide)[3:]
		fmt.Fprintf(&script, "const c%d = %s;\n", i, sum)
		fmt.Fprintf(&inGo, "const c%d = %s\n", i, sum)
	}
	files := contractsWith("", map[string]string{
		"k.ts":   script.String() + "fetch(c7);\nconst a = b + 'x'; const b = a + 'y'; fetch('/a' + a);\n",
		"k/k.go": inGo.String() + "\nfunc f() { http.Get(c7) }\n",
	})
	p := projectOf(t, files)
	contractsBounded(t, "Run", func() {
		if _, err := rules.Run(context.Background(), p); err != nil {
			t.Error(err)
		}
	})
	contractsBounded(t, "the checks", func() {
		for _, sub := range []string{"contracts.missing", "contracts.unused"} {
			if o := runOn(t, registered(t, sub), p); o.State != rules.StateDone {
				t.Errorf("%s: %+v", sub, o)
			}
		}
	})
}

// A constant is taken for what it says however deep it lies.
func TestContracts_AConstantIsPutTogetherOnce(t *testing.T) {
	var chain strings.Builder
	chain.WriteString("const c0 = '/a';\n")
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&chain, "const c%d = c%d;\n", i, i-1)
	}
	if got := contractsSaid(t, "contracts.unused", map[string]string{"s.go": contractsServer, "c.ts": "fetch(`/b/${id}`);\n" + chain.String() + "fetch(c40);\n"}); got != "" {
		t.Errorf("%q", got)
	}
}

func TestContracts_ManyRoutesAndCalls(t *testing.T) {
	const many = 4000
	var server, client strings.Builder
	server.WriteString("package s\n\nfunc routes(mux M, h H) {\n")
	for i := range many {
		fmt.Fprintf(&server, "\tmux.HandleFunc(\"/r%d/x\", h)\n", i)
		fmt.Fprintf(&client, "fetch('/r%d/y');\n", i)
	}
	server.WriteString("}\n")
	p := projectOf(t, map[string]string{"s.go": server.String(), "c.ts": client.String() + "fetch('/r1/x');\n"})
	for _, sub := range []string{"contracts.missing", "contracts.unused"} {
		contractsBounded(t, sub, func() {
			if o := runOn(t, registered(t, sub), p); o.State != rules.StateDone || len(o.Findings) < many-1 {
				t.Errorf("%s: %s, %d findings", sub, o.State, len(o.Findings))
			}
		})
	}
}

func TestContractsFields_ManyOfOneNameAreNotCompared(t *testing.T) {
	const many = 600
	var client strings.Builder
	files := map[string]string{}
	for i := range many {
		files[fmt.Sprintf("p%d/u.go", i)] = fmt.Sprintf("package p\n\ntype User struct {\n\tID int `json:\"id\"`\n\tName int `json:\"name\"`\n\tEmail int `json:\"email\"`\n\tX%d int `json:\"x%d\"`\n}\n", i, i)
		fmt.Fprintf(&client, "namespace n%d { interface User { id: number; name: string; email: string; y%d: string } }\n", i, i)
	}
	files["c.ts"] = client.String()
	p := projectOf(t, files)
	contractsBounded(t, "contracts.fields", func() {
		o := runOn(t, registered(t, "contracts.fields"), p)
		if o.State != rules.StateDone || len(o.Findings) != 1 || !o.Findings[0].ByHand || len(o.Findings[0].Places) > 20 {
			t.Errorf("%s, %d findings", o.State, len(o.Findings))
		}
	})
}

// The three lines go by the time of the run like any other.
func TestContracts_TheirLastStepCanBeLeft(t *testing.T) {
	p := projectOf(t, contractsWith("fetch('/nope');", map[string]string{
		"u/u.go": contractsFieldsUser(""), "u.ts": "interface User { id: string; name: string; email: string; age: number }\n",
	}))
	for _, sub := range []string{"contracts.missing", "contracts.unused", "contracts.fields"} {
		c := registered(t, sub)
		done := c.Join.Done
		ctx, cancel := context.WithCancel(context.Background())
		c.Join = &rules.Join{Collect: c.Join.Collect, CouldHold: c.Join.CouldHold, Done: func(p *rules.Project, got []rules.Got) rules.Outcome {
			cancel()
			o := done(p, got)
			t.Errorf("%s goes on: %+v", sub, o.State)
			return o
		}}
		if _, err := rules.RunOnly(ctx, p, c); err == nil {
			t.Errorf("%s: no error", sub)
		}
	}
}
