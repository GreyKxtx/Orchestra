package secreview

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/ckg"
)

// factsOf are the facts of a project as the graph has them.
func factsOf(t testing.TB, files map[string]string) Facts {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f := graphFacts(t, root)
	for name, text := range files {
		lang := ckg.LanguageFromExt(path.Ext(name))
		f.Files = append(f.Files, File{Path: name, Language: lang, Text: text, Test: strings.Contains(name, "_test.") || strings.Contains(name, ".test.")})
	}
	slices.SortFunc(f.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	return f
}

func graphFacts(t testing.TB, root string) (f Facts) {
	t.Helper()
	store, err := ckg.NewStore(filepath.Join(t.TempDir(), "ckg.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	orch := ckg.NewOrchestrator(store, root)
	ctx := context.Background()
	if err := orch.UpdateGraph(ctx); err != nil {
		t.Fatal(err)
	}
	if f.Symbols, err = orch.SymbolSpans(ctx); err != nil {
		t.Fatal(err)
	}
	if f.Calls, err = orch.CallLinks(ctx); err != nil {
		t.Fatal(err)
	}
	return f
}

func take(t testing.TB, f Facts) *Inventory {
	t.Helper()
	inv, err := Take(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

func entryLine(e Entry) string {
	return fmt.Sprintf("%s %s | %s:%d | %s", e.Kind, e.Name, e.At.File, e.At.Line, e.Func)
}

func entryLines(inv *Inventory) []string {
	out := []string{}
	for _, e := range inv.Entries {
		out = append(out, entryLine(e))
	}
	return out
}

func wantLines(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got\n\t%s\nwant\n\t%s", strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
	}
}

func byName(t testing.TB, inv *Inventory, name string) Entry {
	t.Helper()
	for _, e := range inv.Entries {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("there is no entry %q in\n%s", name, strings.Join(entryLines(inv), "\n"))
	return Entry{}
}

var goProject = map[string]string{
	"go.mod": "module ex.com/m\n",
	"names/names.go": `package names

const (
	Save   = prefix + "save"
	prefix = "doc."
)
`,
	"web/web.go": `package web

import (
	"net/http"

	"ex.com/m/store"
)

type Server struct{ orders *store.Orders }

func (s *Server) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /orders/{id}", s.get)
	mux.Handle("POST /orders", signedIn(http.HandlerFunc(s.orders.Create)))
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		pong(w)
	})
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {}

func pong(w http.ResponseWriter) {}

func signedIn(next http.Handler) http.Handler { return next }
`,
	"store/store.go": `package store

import "net/http"

type Orders struct{}

func (o *Orders) Create(w http.ResponseWriter, r *http.Request) {}
`,
	"rpc/rpc.go": `package rpc

import (
	"context"

	"ex.com/m/names"
)

var methods = map[string]func(context.Context, []byte) error{
	names.Save: save,
	"doc.open": func(ctx context.Context, raw []byte) error { return nil },
}

func save(ctx context.Context, raw []byte) error { return nil }

func info(raw []byte) map[string]any { return map[string]any{"sum": sum(raw)} }

func sum(raw []byte) int { return len(raw) }
`,
	"cli/cli.go": `package cli

import "github.com/spf13/cobra"

func newRoot() *cobra.Command {
	root := &cobra.Command{Use: "tool"}
	apply := &cobra.Command{
		Use:  "apply [query]",
		RunE: runApply,
	}
	root.AddCommand(apply)
	return root
}

func runApply(cmd *cobra.Command, args []string) error { return nil }
`,
}

func TestTake_GoHTTPAndCommands(t *testing.T) {
	inv := take(t, factsOf(t, goProject))
	wantLines(t, entryLines(inv), []string{
		"command apply | cli/cli.go:7 | ex.com/m/cli.runApply",
		"rpc doc.save | rpc/rpc.go:10 | ex.com/m/rpc.save",
		"rpc doc.open | rpc/rpc.go:11 | ",
		"http GET /orders/{id} | web/web.go:12 | ex.com/m/web.Server.get",
		"http POST /orders | web/web.go:13 | ex.com/m/store.Orders.Create",
		"http /ping | web/web.go:14 | ex.com/m/web.Server.Routes",
	})
	if at := byName(t, inv, "/ping").At; at.EndLine != 16 {
		t.Errorf("the handler written there ends at %d", at.EndLine)
	}
	if len(inv.Loose) != 0 || len(inv.Unread) != 0 {
		t.Errorf("loose %v, unread %v", inv.Loose, inv.Unread)
	}
}

// The libraries people write servers with, and routers under a prefix.
func TestTake_GoRouters(t *testing.T) {
	inv := take(t, factsOf(t, map[string]string{
		"go.mod": "module ex.com/m\n",
		"a.go": `package m

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
	"github.com/gorilla/mux"
)

func viaChi(h *api) {
	r := chi.NewRouter()
	r.Use(logged)
	r.Route("/v1", func(r chi.Router) {
		r.With(admin).Delete("/users/{id}", h.drop)
	})
}

func viaGin(h *api) {
	g := gin.Default().Group("/gin")
	g.POST("/items", limit, h.add)
}

func viaGorilla(r *mux.Router, h *api) {
	r.HandleFunc("/old", h.old).Methods("PUT", http.MethodPatch)
}

type api struct{}

func (a *api) drop(w http.ResponseWriter, r *http.Request) {}
func (a *api) add(c *gin.Context)                         {}
func (a *api) old(w http.ResponseWriter, r *http.Request)  {}
func (a *api) lost(w http.ResponseWriter, r *http.Request) {}
func logged(h http.Handler) http.Handler                   { return h }
func admin(h http.Handler) http.Handler                    { return h }
func limit(c *gin.Context)                                 {}
`,
		"b.go": "package m\n\nimport \"net/http\"\n\ntype cache struct{}\n\nfunc (cache) Get(k string, f func() string) string { return f() }\n\nfunc client(c *http.Client, k cache) {\n\tc.Post(\"/x\", \"text/plain\", nil)\n\thttp.Post(\"/x\", \"text/plain\", nil)\n\tk.Get(\"/x\", func() string { return \"\" })\n}\n",
	}))
	wantLines(t, entryLines(inv), []string{
		"http DELETE /v1/users/{id} | a.go:15 | ex.com/m.api.drop",
		"http POST /gin/items | a.go:21 | ex.com/m.api.add",
		"http PUT,PATCH /old | a.go:25 | ex.com/m.api.old",
		"http api.lost | a.go:33 | ex.com/m.api.lost", // nobody was seen to register it, and it has the form
		"http limit | a.go:36 | ex.com/m.limit",
	})
	var names []string
	for _, p := range inv.how[byName(t, inv, "DELETE /v1/users/{id}").ID].through {
		names = append(names, p.name)
	}
	if want := []string{"registration", "admin", "logged"}; !slices.Equal(names, want) {
		t.Errorf("the handler stands behind %v, want %v", names, want)
	}
}

func TestTake_TypeScriptRoutesAndMessages(t *testing.T) {
	inv := take(t, factsOf(t, map[string]string{
		"src/server.ts": `import express from 'express'
import { orders } from './orders'
import users from './users.js'
import * as rights from './rights'
const app = express()
const base = '/api'
app.use(rights.signedIn)
app.get(base + '/orders/:id', rights.owner, orders.get)
app.post('/pay', async (req, res) => {
  charge(req)
})
app.use('/users', users)
app.get('setting')
fetch('/x')
function charge(req) {}
`,
		"src/orders.ts": "export class Orders { get(req, res) {} }\nexport const orders = new Orders()\n",
		"src/users.ts":  "import { Router } from 'express'\nconst router = Router()\nrouter.route('/:id').put(change)\nfunction change(req, res) {}\nexport default router\n",
		"src/rights.ts": "export function signedIn(req, res, next) {}\nexport const owner = (req, res, next) => {}\n",
		"src/window.ts": `window.addEventListener("message", (event) => {
  if (event.origin !== own) return
  switch (event.data.type) {
    case "save":
    case "store":
      save(event.data)
      break
    case "open":
      break
  }
})
panel.webview.onDidReceiveMessage(receive)
function receive(m) {}
document.addEventListener("click", () => {})
ipcMain.handle("read", (e, path) => {})
`,
		"app/shop/(open)/[id]/route.ts": "export async function GET(request) {}\nexport const POST = async (request) => {}\nexport function helper() {}\n",
	}))
	wantLines(t, entryLines(inv), []string{
		"http GET /shop/[id] | app/shop/(open)/[id]/route.ts:1 | app/shop/(open)/[id]/route.ts::GET",
		"http POST /shop/[id] | app/shop/(open)/[id]/route.ts:2 | app/shop/(open)/[id]/route.ts::POST",
		"http GET /api/orders/:id | src/server.ts:8 | src/orders.ts::Orders.get",
		"http POST /pay | src/server.ts:9 | ",
		"http PUT /users/:id | src/users.ts:3 | src/users.ts::change",
		"message message | src/window.ts:1 | ",
		"message save | src/window.ts:4 | ",
		"message store | src/window.ts:5 | ",
		"message open | src/window.ts:8 | ",
		"message onDidReceiveMessage | src/window.ts:12 | src/window.ts::receive",
		"rpc read | src/window.ts:15 | ",
	})
	if at := byName(t, inv, "save").At; at.EndLine != 7 {
		t.Errorf("a case without code ends at %d, not with the one it falls into", at.EndLine)
	}
	var names []string
	for _, p := range inv.how[byName(t, inv, "PUT /users/:id").ID].through {
		names = append(names, p.name)
	}
	if want := []string{"registration", "signedIn"}; !slices.Equal(names, want) {
		t.Errorf("a route of a mounted router stands behind %v, want %v", names, want)
	}
}

func hasArea(inv *Inventory, a Area) bool {
	return slices.ContainsFunc(inv.Entries, func(e Entry) bool { return slices.Contains(e.Areas, a) })
}

func TestTake_NoModelNoPromptArea(t *testing.T) {
	inv := take(t, factsOf(t, goProject))
	if hasArea(inv, AreaPrompt) {
		t.Error("nothing calls a model, and an entry is asked about prompts")
	}
	for _, e := range inv.Entries {
		if !slices.Equal(e.Areas, []Area{AreaAccess, AreaLogic}) {
			t.Errorf("%s has %v", e.ID, e.Areas)
		}
	}
}

var modelProject = map[string]string{
	"go.mod": "module ex.com/m\n",
	"ask.go": `package m

import (
	"net/http"
	"strings"
)

const address = "https://api.openai.com/v1"

func summarize(page string) (*http.Response, error) {
	return http.Post(address+"/x", "application/json", strings.NewReader(page))
}

func handle(w http.ResponseWriter, r *http.Request) {
	summarize(r.FormValue("page"))
}

func health(w http.ResponseWriter, r *http.Request) {}

func routes() {
	http.HandleFunc("/sum", handle)
	http.HandleFunc("/health", health)
}
`,
	"chat.ts": `import OpenAI from 'openai'
const client = new OpenAI()
const tools = [{ name: 'write_file' }]
export async function chat(text) {
  return client.chat.completions.create({ messages: [{ role: 'user', content: text }], tools })
}
`,
}

func TestTake_ModelCallIsAnEntry(t *testing.T) {
	inv := take(t, factsOf(t, modelProject))
	wantLines(t, entryLines(inv), []string{
		"model summarize | ask.go:8 | ex.com/m.summarize",
		"http /sum | ask.go:21 | ex.com/m.handle",
		"http /health | ask.go:22 | ex.com/m.health",
		"model chat | chat.ts:5 | chat.ts::chat",
	})
	for name, want := range map[string]bool{"summarize": true, "/sum": true, "/health": false, "chat": true} {
		if got := slices.Contains(byName(t, inv, name).Areas, AreaPrompt); got != want {
			t.Errorf("%s is asked about prompts: %v, want %v", name, got, want)
		}
	}
	tools := inv.how[byName(t, inv, "chat").ID].through
	if len(tools) != 1 || tools[0].line != 3 {
		t.Errorf("the tools of the call are %+v", tools)
	}
}

func TestModelCalls_LibraryAndAddress(t *testing.T) {
	for name, c := range map[string]struct {
		file File
		want []int
	}{
		"library":            {File{Path: "a.go", Language: "go", Text: "package a\n\nimport \"github.com/sashabaranov/go-openai\"\n\nfunc f(c *openai.Client) {\n\tc.CreateChatCompletion(nil, openai.ChatCompletionRequest{})\n}\n"}, []int{6}},
		"library, no call":   {File{Path: "a.go", Language: "go", Text: "package a\n\nimport \"github.com/anthropics/anthropic-sdk-go\"\n\nvar c anthropic.Client\n"}, []int{5}},
		"own client":         {File{Path: "a.go", Language: "go", Text: "package a\n\nfunc url(base string) string {\n\treturn base + \"/v1/chat/completions\"\n}\n"}, []int{4}},
		"only a comment":     {File{Path: "a.go", Language: "go", Text: "package a\n\n// see https://api.openai.com/v1\nfunc f() {}\n"}, nil},
		"script library":     {File{Path: "a.ts", Language: "typescript", Text: "import { generateText } from 'ai'\nexport const f = () => generateText({ prompt: '' })\n"}, []int{2}},
		"script, types only": {File{Path: "a.ts", Language: "typescript", Text: "import type { Message } from 'openai'\n"}, nil},
		"script, required":   {File{Path: "a.js", Language: "javascript", Text: "const { OpenAI } = require('openai')\n"}, []int{1}},
		"script address":     {File{Path: "a.js", Language: "javascript", Text: "// api.openai.com\nfetch(`https://api.anthropic.com/v1/messages`)\n"}, []int{2}},
		"a test":             {File{Path: "a_test.go", Language: "go", Test: true, Text: "package a\n\nconst u = \"https://api.openai.com\"\n"}, nil},
		"no rules":           {File{Path: "a.py", Language: "python", Text: "import openai\n"}, nil},
	} {
		var got []int
		for _, p := range ModelCalls(c.file) {
			if p.File != c.file.Path {
				t.Errorf("%s: the place is in %q", name, p.File)
			}
			got = append(got, p.Line)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: lines %v, want %v", name, got, c.want)
		}
	}
}

// The third line of the score is shown by ModelCalls, and the question asked
// by the areas: they are the same or a project is asked about what it is not
// told of.
func TestTake_PromptAreaAgreesWithModelCalls(t *testing.T) {
	for _, files := range []map[string]string{goProject, modelProject, {"list.go": "package m\n\nvar known = []string{\"https://api.openai.com/v1\"}\n"}, {"a.py": "import openai\n"}, {"a.ts": "import { useChat } from 'ai/react'\nuseChat()\n"}, {"a.ts": "import 'ai'\n"}} {
		f := factsOf(t, files)
		calls := 0
		for _, file := range f.Files {
			calls += len(ModelCalls(file))
		}
		if got := hasArea(take(t, f), AreaPrompt); got != (calls > 0) {
			t.Errorf("%d calls to a model, and the area is there: %v", calls, got)
		}
	}
}

func TestTake_TestsAreNoEntries(t *testing.T) {
	inv := take(t, factsOf(t, map[string]string{
		"go.mod":    "module ex.com/m\n",
		"a_test.go": "package m\n\nimport \"net/http\"\n\nfunc serve() { http.HandleFunc(\"/x\", func(w http.ResponseWriter, r *http.Request) {}) }\n",
		"a.test.ts": "app.get('/x', (req, res) => {})\n",
	}))
	if len(inv.Entries)+len(inv.Loose)+len(inv.Sinks) != 0 {
		t.Errorf("%+v", inv)
	}
}

func TestTake_BuiltNamesAreLoose(t *testing.T) {
	inv := take(t, factsOf(t, map[string]string{
		"go.mod": "module ex.com/m\n",
		"a.go":   "package m\n\nimport \"net/http\"\n\nfunc routes(prefix string) {\n\thttp.HandleFunc(prefix+\"/x\", h)\n}\n\nfunc h(w http.ResponseWriter, r *http.Request) {}\n",
		"a.ts":   "const app = express()\nfunction routes(name) {\n  app.get(`/${name}`, (req, res) => {})\n}\ncloud.get('/y', function (data) {})\naxios.get('/z', callback)\nfunction callback() {}\n",
	}))
	if len(inv.Entries) != 0 {
		t.Errorf("a name nobody knows is an entry: %v", entryLines(inv))
	}
	if want := []Place{{"a.go", 6, 6}, {"a.ts", 3, 3}, {"a.ts", 5, 5}}; !slices.Equal(inv.Loose, want) {
		t.Errorf("loose %v, want %v", inv.Loose, want)
	}
}

func TestTake_UnreadLanguageIsSaid(t *testing.T) {
	f := factsOf(t, map[string]string{
		"app.py":     "@app.route('/x')\ndef x():\n    pass\n",
		"b/more.py":  "x = 1\n",
		"broken.go":  "package a\n\nfunc {\n",
		"page.html":  "<p>text</p>\n",
		"style.css":  "a { color: red }\n",
		"readme.md":  "text\n",
		"Dockerfile": "FROM scratch\n",
	})
	f.Files = append(f.Files, File{Path: "big.ts", Language: "typescript", Text: strings.Repeat("x()\n", maxFileBytes/4+1)}, File{Path: "gen.go", Language: "go", Generated: true})
	inv := take(t, f)
	if len(inv.Entries) != 0 {
		t.Errorf("%v", entryLines(inv))
	}
	if got, want := fmt.Sprint(inv.Unread), "map[dockerfile:1 generated:1 go:1 python:2 typescript:1]"; got != want {
		t.Errorf("unread %s, want %s", got, want)
	}
}

func ids(inv *Inventory) []string {
	var out []string
	for _, e := range inv.Entries {
		out = append(out, e.ID)
	}
	return out
}

func TestTake_SameIDWhenLinesMove(t *testing.T) {
	files := map[string]string{}
	for name, text := range goProject {
		files[name] = text
	}
	files["web/twice.go"] = "package web\n\nimport \"net/http\"\n\nfunc a(m *http.ServeMux) { m.HandleFunc(\"/same\", one) }\n\nfunc b(m *http.ServeMux) { m.HandleFunc(\"/same\", two) }\n\nfunc one(w http.ResponseWriter, r *http.Request) {}\n\nfunc two(w http.ResponseWriter, r *http.Request) {}\n"
	before := ids(take(t, factsOf(t, files)))
	for name, text := range files {
		if strings.HasSuffix(name, ".go") {
			files[name] = strings.Replace(text, "\n", "\n\n\n// More text.\n\n", 1)
		}
	}
	moved := factsOf(t, files)
	after := ids(take(t, moved))
	wantLines(t, after, before)
	if sorted := slices.Compact(slices.Sorted(slices.Values(after))); len(sorted) != len(after) {
		t.Errorf("two entries have one number: %v", after)
	}
	if !slices.Contains(after, "http:/same@web/twice.go#2") {
		t.Errorf("the second of two alike is not told from the first: %v", after)
	}
	slices.Reverse(moved.Files)
	slices.Reverse(moved.Symbols)
	slices.Reverse(moved.Calls)
	wantLines(t, ids(take(t, moved)), before)
}

func TestTake_HintBecomesItsOwnEntry(t *testing.T) {
	f := factsOf(t, map[string]string{
		"go.mod": "module ex.com/m\n",
		"a.go": `package m

import "net/http"

func routes() { http.HandleFunc("/x", h) }

func h(w http.ResponseWriter, r *http.Request) {
	reached()
	var s saver = file{}
	s.save()
}

func reached() {}

func lonely() {
	reached()
}

type saver interface{ save() }

type file struct{}

func (file) save() {}
`,
	})
	hint := func(line int) Hint { return Hint{At: Place{"a.go", line, line}, Kind: "tainted_file"} }
	f.Hints = []Hint{hint(13), hint(16), hint(15), hint(23), {At: Place{File: "gone.go", Line: 4}, Kind: "tainted_file"}}
	inv := take(t, f)
	wantLines(t, entryLines(inv), []string{
		"http /x | a.go:5 | ex.com/m.h",
		"hint tainted_file lonely | a.go:15 | ex.com/m.lonely",
		// The call to it is a guess: the packet of /x may go without it.
		"hint tainted_file file.save | a.go:23 | ex.com/m.file.save",
	})
	if len(inv.Loose) != 1 || inv.Loose[0].File != "gone.go" {
		t.Errorf("a hint without code is not said: %v", inv.Loose)
	}
}

func TestTake_FilesAndArguments(t *testing.T) {
	inv := take(t, factsOf(t, map[string]string{
		"go.mod":         "module ex.com/m\n",
		"cmd/tool/a.go":  "package main\n\nimport (\n\t\"archive/zip\"\n\t\"flag\"\n\t\"io\"\n\t\"os\"\n\t\"os/exec\"\n)\n\nfunc main() {\n\tflag.Parse()\n\tio.ReadAll(os.Stdin)\n}\n\nfunc unpack(p string) { zip.OpenReader(p) }\n\nfunc start(c *exec.Cmd) { c.Stdin = os.Stdin }\n",
		"scripts/run.js": "const file = process.argv[2]\n",
	}))
	wantLines(t, entryLines(inv), []string{
		"command tool | cmd/tool/a.go:12 | ex.com/m/cmd/tool.main",
		"file stdin main | cmd/tool/a.go:13 | ex.com/m/cmd/tool.main",
		"file archive unpack | cmd/tool/a.go:16 | ex.com/m/cmd/tool.unpack",
		"command run | scripts/run.js:1 | ",
	})
}

func TestTake_Sinks(t *testing.T) {
	inv := take(t, factsOf(t, map[string]string{
		"go.mod": "module ex.com/m\n",
		"a.go":   "package m\n\nimport (\n\t\"database/sql\"\n\t\"os\"\n\t\"os/exec\"\n)\n\nfunc f(db *sql.DB) {\n\texec.Command(\"x\")\n\tos.RemoveAll(\"x\")\n\tdb.Query(\"select 1\")\n\tos.Getenv(\"API_TOKEN\")\n\tos.Getenv(\"HOME\")\n}\n",
		"a.ts":   "import fs from 'fs'\nexport function g() {\n  fs.writeFileSync('x', '')\n  fetch('/x')\n  use(process.env.API_TOKEN)\n}\n",
	}))
	var got []string
	for _, s := range inv.Sinks {
		got = append(got, fmt.Sprintf("%s %s:%d %s", s.Kind, s.At.File, s.At.Line, s.Func))
	}
	wantLines(t, got, []string{
		"run a.go:10 ex.com/m.f", "delete a.go:11 ex.com/m.f", "db a.go:12 ex.com/m.f", "secret a.go:13 ex.com/m.f",
		"write a.ts:3 a.ts::g", "net a.ts:4 a.ts::g", "secret a.ts:5 a.ts::g",
	})
}

// A handler that cannot be followed is said not to be known.
func TestTake_UnknownHandlerHasNoFunc(t *testing.T) {
	inv := take(t, factsOf(t, map[string]string{
		"go.mod": "module ex.com/m\n",
		"a.go":   "package m\n\nimport \"net/http\"\n\ntype set map[string]http.HandlerFunc\n\nfunc routes(s set, pick func() http.HandlerFunc) {\n\tone := first\n\tif s != nil {\n\t\tone = second\n\t}\n\thttp.HandleFunc(\"/a\", s[\"a\"])\n\thttp.HandleFunc(\"/b\", pick())\n\thttp.HandleFunc(\"/c\", one)\n}\n\nfunc first(w http.ResponseWriter, r *http.Request) {}\n\nfunc second(w http.ResponseWriter, r *http.Request) {}\n",
	}))
	for _, name := range []string{"/a", "/b", "/c"} {
		e := byName(t, inv, name)
		if e.Func != "" || len(inv.how[e.ID].missing) == 0 {
			t.Errorf("%s has the handler %q, missing %q", name, e.Func, inv.how[e.ID].missing)
		}
	}
	byName(t, inv, "first") // so they are looked at by themselves
	byName(t, inv, "second")
}

func TestTake_NamesAreBoundedAndWithoutSecrets(t *testing.T) {
	key := githubKey()
	inv := take(t, factsOf(t, map[string]string{
		"go.mod":      "module ex.com/m\n",
		key + "/a.go": "package a\n\nimport \"net/http\"\n\nfunc routes() {\n\thttp.HandleFunc(\"/hook/" + key + "\", nil)\n\thttp.HandleFunc(\"/a\\nb\\u202e" + strings.Repeat("long", 60) + "\", nil)\n\thttp.HandleFunc(\"/" + strings.Repeat("y", 2000) + "\", nil)\n}\n",
	}))
	if len(inv.Entries) != 2 || len(inv.Loose) != 1 {
		t.Fatalf("%v, loose %v", entryLines(inv), inv.Loose)
	}
	for _, e := range inv.Entries {
		if strings.Contains(e.ID+e.Name, key) || len([]rune(e.Name)) > maxShown || strings.ContainsAny(e.Name, "\n\u202e") {
			t.Errorf("%q %q", e.ID, e.Name)
		}
	}
}

// githubKey has the form of a key and is none. No key stands in the source.
func githubKey() string { return "gh" + "p_" + strings.Repeat("a1B2c3D4e5F6", 3) }

// stopAfter ends after it was asked a number of times.
type stopAfter struct {
	context.Context
	left int
}

func (s *stopAfter) Err() error {
	if s.left--; s.left < 0 {
		return context.Canceled
	}
	return nil
}

func TestTake_StopsInsideAFile(t *testing.T) {
	for name, line := range map[string]string{"a.go": "func f() { g(1, 2) }\n", "a.js": "f(1, 2)\n"} {
		text := strings.Repeat(line, 20000)
		if name == "a.go" {
			text = "package a\n" + text
		}
		f := Facts{Files: []File{{Path: name, Language: ckg.LanguageFromExt(path.Ext(name)), Text: text}}}
		ctx := &stopAfter{Context: context.Background(), left: 1000}
		if _, err := Take(ctx, f); err == nil || ctx.left < -1000 {
			t.Errorf("%s: %v, and %d questions after the end", name, err, -ctx.left)
		}
	}
}

// Twice the text takes about twice the work, whatever its shape.
func TestTake_WorkGoesByTheLength(t *testing.T) {
	repeat := func(head, line, tail string) func(int) string {
		return func(n int) string { return head + strings.Repeat(line, n) + tail }
	}
	nest := func(head, open, shut, tail string) func(int) string {
		return func(n int) string { return head + strings.Repeat(open, n) + strings.Repeat(shut, n) + tail }
	}
	for _, c := range []struct {
		name, file string
		size       int
		text       func(int) string
	}{
		{"routes", "a.js", 1500, repeat("", "app.get('/x', (req, res) => { a(b) })\n", "")},
		{"routes on one line", "a.js", 1500, repeat("", "app.get('/x', (req, res) => { a(b) });", "")},
		{"a chain", "a.js", 1500, repeat("app.route('/x')", ".get(h)", "")},
		{"nested handlers", "a.js", 500, nest("", "app.get('/x', (req, res) => {\n", "})\n", "")},
		{"nested wrappers", "a.js", 500, nest("app.get('/x', ", "wrap(", ")", "")},
		{"cases", "a.js", 1500, repeat("onMessage(m => { switch (m.type) {\n", "case 'x':\n", "}})")},
		{"a wide object", "a.js", 1500, repeat("const handlers = {\n", "a: () => {},\n", "}")},
		{"joined text", "a.js", 1500, repeat("app.get(", "'/x' + ", "'')")},
		{"go routes", "a.go", 2500, repeat("package a\nimport \"net/http\"\nfunc f() {\n", "http.HandleFunc(\"/x\", func(w http.ResponseWriter, r *http.Request) { a(b) })\n", "}")},
		{"go uses", "a.go", 2500, repeat("package a\nimport \"github.com/go-chi/chi\"\nfunc f() { r := chi.NewRouter()\n", "r.Use(a); r.Get(\"/x\", b)\n", "}")},
		{"go local constants", "a.go", 6, func(n int) string {
			var b strings.Builder
			b.WriteString("package a\nimport \"net/http\"\nfunc f() {\nconst a0 = \"\"\n")
			for i := range n {
				fmt.Fprintf(&b, "const a%d = a%d + a%d\n", i+1, i, i)
			}
			fmt.Fprintf(&b, "http.HandleFunc(a%d, h)\n}\n", n)
			return b.String()
		}},
		{"go queries", "a.go", 1500, func(n int) string {
			var b strings.Builder
			b.WriteString("package a\n")
			for i := range n {
				fmt.Fprintf(&b, "import \"p/%d\"\n", i)
			}
			return b.String() + "func f() {\n" + strings.Repeat("db.Query(x)\n", n) + "}\n"
		}},
		{"go nested model calls", "a.go", 800, nest("package a\nimport \"github.com/ollama/ollama/api\"\nfunc f(c *api.Client) { ", "c.Chat(", ")", " }")},
		{"go addresses", "a.go", 4000, repeat("package a\n", "var a = \"api.openai.com\"\n", "")},
		{"addresses", "a.js", 1500, repeat("", "const a = 'api.openai.com'\n", "")},
		{"go wrappers of names", "a.go", 600, repeat("package a\nimport \"net/http\"\nfunc f() { a := w(x)\nb := w(a, a, a, a, a, a, a)\nc := w(b, b, b, b, b, b, b)\nd := w(c, c, c, c, c, c)\n", "http.HandleFunc(\"/x\", w(d, d, d, d, d))\n", "}")},
		{"wrappers of names", "a.js", 600, repeat("const app = express(), a = w(b, b, b, b, b, b), b = w(a, a, a, a, a, a)\n", "app.get('/x', a, a, a, a, b)\n", "")},
		{"messages", "a.js", 1500, repeat("", "onMessage(m => { switch (m.type) { case 'x': a() } })\n", "")},
		{"go nested", "a.go", 200, nest("package a\nfunc f() { ", "r.Route(\"/x\", func(r chi.Router) { ", "})", " }")},
		{"go chain", "a.go", 1500, repeat("package a\nfunc f() { r", ".Group(\"/x\").Methods(\"GET\")", " }")},
		{"go constants", "a.go", 4000, repeat("package a\n", "const a = a + a + b\n", "")},
		{"go wide assignment", "a.go", 4000, repeat("package a\nfunc f() { ", "a, ", "a := g()\n http.HandleFunc(\"/x\", a) }")},
		{"names of the function around", "a.js", 1000, nest("", "function f(a) { let b = a; app.get('/x', (req, res) => { b(req); c(a)\n", "}) }\n", "")},
		{"names given and changed", "a.js", 1500, repeat("let a\n", "a = b; function f(a) { a = c }; a[1] = f\n", "")},
		{"go ranges", "a.go", 1500, repeat("package a\nfunc f() {\nx := g()\n", "for _, x := range x.y { x.z(x) }\nx, y := x.f()\n", "}")},
		{"go commands", "a.go", 4000, repeat("package a\nfunc f() {\n", "c := &x.Command{Use: \"a\"}; c.Run = g\n", "}")},
	} {
		t.Run(c.name, func(t *testing.T) {
			workGoesByTheSize(t, c.size, func(n int) {
				f := Facts{Files: []File{{Path: c.file, Language: ckg.LanguageFromExt(path.Ext(c.file)), Text: c.text(n)}}}
				inv := take(t, f)
				if len(inv.Entries) > 0 {
					if _, err := packer(t, f, inv).Pack(context.Background(), inv.Entries[0], 4000); err != nil {
						t.Fatal(err)
					}
				}
			})
		})
	}
}

// workGoesByTheSize says when four times as much takes far more than four
// times the work. It goes by the count and not by the clock.
func workGoesByTheSize(t *testing.T, size int, run func(n int)) {
	t.Helper()
	count := func(n int) int64 {
		before := work.Load()
		run(n)
		return work.Load() - before
	}
	once, four := count(size), count(4*size)
	t.Logf("%d steps, for four times as much %d", once, four)
	if four > 5*once+1000 {
		t.Errorf("%d steps for %d, %d for four times as much", once, size, four)
	}
	if once < int64(size) {
		t.Errorf("%d steps for %d: they are not counted", once, size)
	}
}

// TestTrial counts what is found in a project, for a person to look at. It names
// no place.
func TestTrial(t *testing.T) {
	root := os.Getenv("ORCH_TRIAL_DIR")
	if root == "" {
		t.Skip("ORCH_TRIAL_DIR names no project")
	}
	f := trialFacts(t, root)
	start := time.Now()
	inv := take(t, f)
	kinds, unknown, sinks := map[string]int{}, map[string]int{}, map[string]int{}
	prompt := 0
	for _, e := range inv.Entries {
		kinds[e.Kind]++
		if len(inv.how[e.ID].missing) > 0 {
			unknown[e.Kind]++
		}
		if slices.Contains(e.Areas, AreaPrompt) {
			prompt++
		}
	}
	for _, s := range inv.Sinks {
		sinks[s.Kind]++
	}
	t.Logf("%d files, %v: %d entries %v, something of them not found %v, %d about prompts; sinks %v; unread %v; loose %d",
		len(f.Files), time.Since(start), len(inv.Entries), kinds, unknown, prompt, sinks, inv.Unread, len(inv.Loose))
	pk := packer(t, f, inv)
	told := map[string]int{}
	defer func() { // TEMPORARY
		var ks []string
		for k := range told {
			ks = append(ks, k)
		}
		slices.SortFunc(ks, func(a, b string) int { return told[b] - told[a] })
		var b strings.Builder
		for _, k := range ks {
			fmt.Fprintf(&b, "%d %s\n", told[k], k)
		}
		os.WriteFile(os.Getenv("ORCH_TRIAL_OUT"), []byte(b.String()), 0o644)
	}()
	for _, budget := range []int{2000, 10000, 24000} {
		start, whole, tooLarge, unknown, deeper := time.Now(), 0, 0, 0, 0
		for _, e := range inv.Entries {
			p, err := pk.Pack(context.Background(), e, budget)
			if err != nil {
				t.Fatal(err)
			}
			if p.Whole() {
				whole++
			}
			if len(p.Parts) == 0 {
				tooLarge++
			}
			if len(p.Unsure) > 0 {
				unknown++
			}
			for _, u := range p.Unsure {
				told[u]++
			}
			if len(p.Deeper) > 0 {
				deeper++
			}
		}
		t.Logf("with %d tokens, %v: %d whole, %d too large, %d unsure, %d deeper", budget, time.Since(start), whole, tooLarge, unknown, deeper)
	}
}

// trialFacts has the files of every folder the graph knows code in.
func trialFacts(t *testing.T, root string) Facts {
	f := graphFacts(t, root)
	folders := map[string]bool{}
	for _, s := range f.Symbols {
		for dir := dirOf(s.File); !folders[dir]; dir = dirOf(dir) {
			folders[dir] = true
		}
	}
	for dir := range folders {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := path.Join(dir, e.Name())
			lang := ckg.LanguageFromExt(path.Ext(name))
			if e.IsDir() || lang == "" && e.Name() != "package.json" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
			if err != nil {
				continue
			}
			slashed := "/" + strings.ToLower(name)
			test := strings.HasSuffix(slashed, "_test.go") || strings.Contains(slashed, ".test.") || strings.Contains(slashed, "/tests/") || strings.Contains(slashed, "/test/") || strings.Contains(slashed, "/testdata/")
			head := string(data[:min(len(data), 2048)])
			f.Files = append(f.Files, File{Path: name, Language: lang, Text: string(data), Test: test,
				Generated: strings.Contains(slashed, ".bundle.") || strings.Contains(slashed, ".generated.") || strings.Contains(slashed, ".min.") || strings.Contains(head, "DO NOT EDIT")})
		}
	}
	return f
}
