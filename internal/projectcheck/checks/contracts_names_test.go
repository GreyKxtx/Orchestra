package checks

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// contractsSaid is what a check found, by "subject", with "?" for what is to be
// looked at by hand and "~" for a suspicion.
func contractsSaid(t *testing.T, sub string, files map[string]string) string {
	t.Helper()
	o := outcomeOf(t, registered(t, sub), files)
	if o.State != rules.StateDone {
		return string(o.State)
	}
	if sub == "contracts.missing" {
		if err := contractsSums(o); err != nil {
			t.Errorf("%v: %v", files, err)
		}
	}
	var said []string
	for _, f := range o.Findings {
		mark := ""
		switch {
		case f.ByHand:
			mark = "?"
		case f.Certainty == arch.CertaintySuspicion:
			mark = "~"
		}
		said = append(said, mark+f.Subject)
	}
	slices.Sort(said)
	return strings.Join(said, " ")
}

const contractsServer = `package s

import "net/http"

func routes(mux *http.ServeMux, h http.HandlerFunc) {
	mux.HandleFunc("/a", h)
	mux.HandleFunc("/b/{id}", h)
}
`

// contractsClient calls what there is, so that the server is known to be its.
const contractsClient = "fetch('/a'); fetch(`/b/${id}`);\n"

// An address of parts, of another server or out of a variable is for a person:
// nothing is said to be missing.
func TestContracts_ABuiltAddressIsByHand(t *testing.T) {
	for name, c := range map[string]struct{ client, want string }{
		"the control":           {"fetch('/nope');", "?/nope"},
		"a base in a variable":  {"fetch(base + '/nope');", "?/nope"},
		"a base in a template":  {"fetch(`${base}/nope`);", "?/nope"},
		"another server":        {"fetch('https://api.example.com/nope');", ""},
		"a variable":            {"fetch(url);", ""},
		"a constant of another": {"const HOST = 'https://api.example.com';\nfetch(HOST + '/nope');", ""},
		"a client of its own":   {"api.get('/nope');", "?/nope"},
		"jQuery, and what then": {"$.get('/nope', (d) => show(d));", "?/nope"},
		"parts that do match":   {"fetch(base + '/a'); fetch(`${base}/b/7`);", ""},
	} {
		if got := contractsSaid(t, "contracts.missing", map[string]string{"s.go": contractsServer, "c.ts": contractsClient + c.client}); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// What is not seen to be answered is listed, whatever else the server has.
func TestContracts_MissingBesideWhatNobodyReads(t *testing.T) {
	for name, c := range map[string]struct{ server, client, want string }{
		"seen whole":                 {"", contractsClient, "?/nope"},
		"nothing of the client's":    {"", "", "?/nope"},
		"routes out of a table":      {"func more(mux *http.ServeMux, all []route) {\n\tfor _, r := range all {\n\t\tmux.HandleFunc(r.path, r.h)\n\t}\n}\n", contractsClient, "?/nope"},
		"a proxy to another":         {"func more(mux *http.ServeMux, u *url.URL) {\n\tmux.Handle(\"/\", httputil.NewSingleHostReverseProxy(u))\n}\n", contractsClient, "?/nope"},
		"a handler of all the rest":  {"func more(mux *http.ServeMux, h http.HandlerFunc) {\n\tmux.HandleFunc(\"/\", h)\n}\n", contractsClient, "?/nope"},
		"a name that stands by":      {"var paths = []string{\"/nope\"}\n", contractsClient, ""},
		"a folder with all below it": {"func more(mux *http.ServeMux, h http.Handler) {\n\tmux.Handle(\"/nope/\", h)\n}\n", contractsClient + "fetch('/nope/x/y');", ""},
	} {
		if got := contractsSaid(t, "contracts.missing", map[string]string{"s.go": contractsServer + c.server, "c.ts": c.client + "fetch('/nope');\n"}); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	// A server in a language nobody reads here.
	const open = "func more(mux *http.ServeMux, p string, h http.HandlerFunc) {\n\tmux.HandleFunc(p, h)\n}\n"
	for name, c := range map[string]struct{ server, file, body, want string }{
		"in Python":            {"", "old.py", "@app.get(\"/nope\")\ndef f(): pass\n", "?chat.gone"},
		"by the last word":     {"", "old.py", "path(\"nope/\", f)\n", "?chat.gone"},
		"in Rust":              {"", "old.rs", "fn f() { on(\"chat.gone\"); }\n", "?/nope"},
		"of no such word":      {"", "old.py", "x = \"nopes\"\n", "?/nope ?chat.gone"},
		"a test":               {"", "old_test.py", "x = \"/nope\"\n", "?/nope ?chat.gone"},
		"routes in a variable": {open, "x.ts", "export {};\n", "?/nope ?chat.gone"},
	} {
		got := contractsSaid(t, "contracts.missing", map[string]string{"s.go": contractsServer + c.server + "\nvar all = map[string]H{\"chat.open\": open}\n",
			"c.ts": contractsClient + "fetch('/nope'); conn.send('chat.open'); conn.send('chat.gone');", c.file: c.body})
		if want := strings.Fields(c.want); !slices.Equal(strings.Fields(got), slices.Sorted(slices.Values(want))) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// The ways to say an address on a server, each called by the same client.
func TestContracts_AddressesOfServers(t *testing.T) {
	goFile := func(body string) map[string]string {
		return map[string]string{"s.go": "package s\n\nfunc routes(r R, h H) {\n" + body + "\n}\n"}
	}
	script := func(body string) map[string]string { return map[string]string{"s.js": body + "\n"} }
	for name, files := range map[string]map[string]string{
		"a method in the pattern": goFile(`r.HandleFunc("POST /v1/things/{id}", h)`),
		"Handle":                  goFile(`r.Handle("/v1/things/{id...}", h)`),
		"chi":                     goFile(`r.Get("/v1/things/{id:[0-9]+}", h)`),
		"a prefix of its own":     goFile(`r.Route("/v1", func(r R) { r.Delete("/things/{id}", h) })`),
		"gin":                     goFile(`g := r.Group("/v1"); g.GET("/things/:id", h)`),
		"several handlers":        goFile(`r.POST("/v1/things/:id", check, s.save)`),
		"a constant":              {"s.go": "package s\n\nimport \"x/names\"\n\nfunc routes(r R, h H) { r.HandleFunc(names.Things+\"{id}\", h) }\n", "names/n.go": "package names\n\nconst root = \"/v1\"\nconst Things = root + \"/things/\"\n"},
		"express":                 script("app.get('/v1/things/:id', (req, res) => {});"),
		"a router":                script("router.put('/things/:id', check, save);"),
		"express, in a chain":     script("router.route('/v1/things/:id').get(show);"),
		"fastify":                 script("fastify.get('/v1/things/:id', { schema }, async (req) => {});"),
		"a file that is a route":  {"app/v1/things/[id]/route.ts": "export async function GET() {}\n"},
		"a page's file":           {"src/pages/api/things/[...all].ts": "export default function handler() {}\n"},
		"a server file":           {"src/routes/v1/things/[id]/+server.ts": "export async function GET() {}\n"},
	} {
		files["c.ts"] = "fetch('/v1/things/7');\n"
		if name == "a page's file" {
			files["c.ts"] = "fetch('/api/things/7/8');\n"
		}
		for _, sub := range []string{"contracts.missing", "contracts.unused"} {
			if got := contractsSaid(t, sub, files); got != "" {
				t.Errorf("%s: %s: %q", name, sub, got)
			}
		}
	}
}

// The ways to call one, each to the same server.
func TestContracts_AddressesOfClients(t *testing.T) {
	goFile := func(body string) (string, string) {
		return "c.go", "package c\n\nimport \"net/http\"\n\nfunc call(ctx C, base string, id int) {\n" + body + "\n}\n"
	}
	script := func(body string) (string, string) { return "c.ts", body + "\n" }
	for name, c := range map[string]func() (string, string){
		"http.Get":        func() (string, string) { return goFile(`http.Get("http://localhost:1/b/1")`) },
		"http.NewRequest": func() (string, string) { return goFile(`http.NewRequest("GET", base+"/b/1", nil)`) },
		"NewRequestWithContext": func() (string, string) {
			return goFile(`http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/b/%d", base, id), nil)`)
		},
		"a client's Post":         func() (string, string) { return goFile(`s.client.Post(base+"/b/1", "", nil)`) },
		"fetch":                   func() (string, string) { return script("window.fetch('/b/1', { method: 'POST' });") },
		"axios":                   func() (string, string) { return script("axios.post(`/b/${id}`, data);") },
		"axios itself":            func() (string, string) { return script("axios('/b/1');") },
		"an instance":             func() (string, string) { return script("this.http.get<User>('/b/' + id);") },
		"a wrapper by its name":   func() (string, string) { return script("apiFetch('/b/1');") },
		"a stream":                func() (string, string) { return script("new EventSource('/b/1');") },
		"XMLHttpRequest":          func() (string, string) { return script("xhr.open('GET', '/b/1?x=' + y);") },
		"a prefix the proxy cuts": func() (string, string) { return script("fetch('/proxy/b/1');") },
	} {
		file, body := c()
		server := map[string]string{"s.go": strings.Replace(contractsServer, "\tmux.HandleFunc(\"/a\", h)\n", "", 1), file: body}
		for _, sub := range []string{"contracts.missing", "contracts.unused"} {
			if got := contractsSaid(t, sub, server); got != "" {
				t.Errorf("%s: %s: %q", name, sub, got)
			}
		}
	}
}

func TestContracts_NamesOfMessages(t *testing.T) {
	const client = "conn.send('chat.open', {}); conn.send('chat.gone', {}); lsp.request('textDocument/hover');\n"
	for name, server := range map[string]map[string]string{
		"a table":       {"s.go": "package s\n\nvar all = map[string]H{\n\t\"chat.open\": serve(func() {}),\n\t\"chat.idle\": s.idle,\n}\n"},
		"a switch":      {"s.go": "package s\n\nfunc on(m M) {\n\tswitch m.Method {\n\tcase \"chat.open\", \"chat.idle\":\n\t}\n}\n"},
		"a script's":    {"s.ts": "switch (msg.type) {\n  case 'chat.open': break;\n  case 'chat.idle': break;\n}\n"},
		"handlers":      {"s.ts": "rpc.on('chat.open', () => {}); ipcMain.handle('chat.idle', async (e) => {});\n"},
		"an object":     {"s.ts": "const all = { 'chat.open': (p) => p, async 'chat.idle'(p) {} };\n"},
		"in constants":  {"s.go": "package s\n\nimport \"x/wire\"\n\nvar all = map[string]H{wire.Open: open, wire.Idle: idle}\n", "wire/w.go": "package wire\n\nconst (\n\tOpen = \"chat.open\"\n\tIdle = \"chat.idle\"\n)\n"},
		"in the tables": {"s.go": "package s\n\nfunc init() { srv.Register(\"chat.open\", open); srv.Handle(\"chat.idle\", idle) }\n"},
	} {
		server["c.ts"] = client
		// textDocument is a language server's: that is counted, and no finding.
		if got := contractsSaid(t, "contracts.missing", server); got != "?chat.gone" {
			t.Errorf("%s: missing %q", name, got)
		}
		if got := contractsSaid(t, "contracts.unused", server); got != "~chat.idle" {
			t.Errorf("%s: unused %q", name, got)
		}
	}
}

// A program that listens to another one's messages speaks to it as well: a
// namespace is this project's only when something in it is sent and handled.
func TestContracts_AMessageToWhomOneListensIsAnothers(t *testing.T) {
	got := contractsSaid(t, "contracts.missing", map[string]string{
		"s.go": "package s\n\nfunc on(m M) {\n\tswitch m.Method {\n\tcase \"chat.open\", \"textDocument/publishDiagnostics\":\n\t}\n}\n",
		"c.ts": "conn.send('chat.open'); conn.send('chat.gone'); lsp.request('textDocument/hover');\n",
	})
	if got != "?chat.gone" {
		t.Errorf("%q", got)
	}
}

// What calls an address may be anywhere, and be no call one knows.
func TestContracts_UnusedIsWhatIsNamedNowhere(t *testing.T) {
	for name, c := range map[string]struct {
		file, body string
		used       bool
	}{
		"nowhere":                      {"x.ts", "export {};\n", false},
		"a call of one's own":          {"x.ts", "myOwn('/b/' + id);\n", true},
		"a link in a page":             {"x.html", "<a href=\"/b/12\">x</a>\n", true},
		"a component nobody parses":    {"x.vue", "<script>load(`/b/${id}`)</script>\n", true},
		"a script in Python":           {"x.py", "get(host + \"/b/1\")\n", true},
		"the documents, for strangers": {"API.md", "Call `GET /b/{id}`.\n", true},
		"a test alone":                 {"x_test.go", "package s\n\nvar x = \"/b/1\"\n", false},
		"a comment":                    {"x.ts", "// see /b/1\n", false},
		"a longer name":                {"x.html", "<a href=\"/bread\">x</a>\n", false},
	} {
		want := map[bool]string{true: "", false: "~/b/{}"}[c.used]
		if got := contractsSaid(t, "contracts.unused", map[string]string{"s.go": contractsServer, "c.ts": "fetch('/a');\n", c.file: c.body}); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	o := outcomeOf(t, registered(t, "contracts.unused"), map[string]string{"s.go": contractsServer, "c.ts": "fetch('/a');\n"})
	if len(o.Findings) != 1 || !strings.Contains(o.Findings[0].Note, "outside") {
		t.Errorf("%+v", o.Findings)
	}
}

// The name of a constant is in another file: the finding rests on both.
func TestContracts_AFindingNamesTheFileOfItsConstant(t *testing.T) {
	files := map[string]string{"s.go": contractsServer, "c.ts": contractsClient + "import { API } from './names';\nfetch(API.gone);\n", "names.ts": "export const API = {\n  gone: '/gone',\n};\n"}
	o := outcomeOf(t, registered(t, "contracts.missing"), files)
	if len(o.Findings) != 1 || fmt.Sprint(o.Findings[0].Places) != "[{c.ts 3} {names.ts 2}]" {
		t.Errorf("%+v", o.Findings)
	}
}

func TestContracts_ATestIsNeitherSide(t *testing.T) {
	files := map[string]string{"s.go": contractsServer, "c.ts": contractsClient, "c.test.ts": "fetch('/nope');\n", "s_test.go": "package s\n\nfunc x(r R, h H) { r.HandleFunc(\"/only\", h) }\n"}
	for _, sub := range []string{"contracts.missing", "contracts.unused"} {
		if got := contractsSaid(t, sub, files); got != "" {
			t.Errorf("%s: %q", sub, got)
		}
	}
}

// Both sides of one kind, or there is no contract to look at.
func TestContracts_SidesOfAProject(t *testing.T) {
	c := contractsCondition()
	for name, x := range map[string]struct {
		files map[string]string
		holds bool
	}{
		"addresses":               {map[string]string{"s.go": contractsServer, "c.ts": "fetch('/a');"}, true},
		"messages":                {map[string]string{"s.ts": "rpc.on('a.b', () => {});", "c.ts": "rpc.send('a.b');"}, true},
		"a server alone":          {map[string]string{"s.go": contractsServer}, false},
		"a client alone":          {map[string]string{"c.ts": "fetch('/a');"}, false},
		"a client of another":     {map[string]string{"s.go": contractsServer, "c.ts": "fetch('https://api.example.com/x');"}, false},
		"a side of each kind":     {map[string]string{"s.go": contractsServer, "c.ts": "rpc.send('a.b');"}, false},
		"a client in a test only": {map[string]string{"s.go": contractsServer, "c.test.ts": "fetch('/a');"}, false},
	} {
		p := projectOf(t, x.files)
		held := false
		probe := rules.Check{Sub: "contracts.missing", Rev: 1, Langs: contractsLangs, Join: &rules.Join{
			Collect: c.Collect,
			Done: func(p *rules.Project, got []rules.Got) rules.Outcome {
				held = c.Holds(p, got)
				return rules.Outcome{State: rules.StateDone}
			},
		}}
		if probe.Join.Collect == nil {
			probe.Join.Collect = func(*rules.File) any { return nil }
		}
		runOn(t, probe, p)
		if held != x.holds {
			t.Errorf("%s: %v", name, held)
		}
		for _, sub := range []string{"contracts.missing", "contracts.unused"} {
			if got := contractsSaid(t, sub, x.files); (got == string(rules.StateNotApplicable)) == x.holds {
				t.Errorf("%s: %s says %q", name, sub, got)
			}
		}
	}
}

// A bundle is made of files that are here: it has no side of its own.
func TestContracts_ABundleHoldsNothingBack(t *testing.T) {
	for file, want := range map[string]bool{"web/app.js": true, "web/app.bundle.js": false, "web/app.min.js": false, "api/api.gen.go": true, "web/app.test.ts": false} {
		if got := contractsCouldHold(arch.Finding{}, rules.Unseen{Path: file, Language: ckg.LanguageFromExt(path.Ext(file))}); got != want {
			t.Errorf("%s: %v", file, got)
		}
	}
}

// What a name is compared with is not always a message: it may be a file, or
// what a person typed.
func TestContracts_AFileOrACommandIsNoName(t *testing.T) {
	const more = "\nfunc on(name string) {\n\tswitch name {\n\tcase \"chat.open\", \"conventions.md\", \"UI.skeleton.json\", \"a.b.tsx\", \"/trust revoke\", \"/trust now\":\n\tcase \"chat.md5\":\n\t}\n}\n"
	got := contractsSaid(t, "contracts.unused", map[string]string{"s.go": contractsServer + more, "c.ts": contractsClient + "conn.send('chat.open');"})
	if got != "~chat.md5" {
		t.Errorf("%q", got)
	}
}

// A page names a file from where the page is, with no slash before it.
func TestContracts_AFileBesideThePageIsUsed(t *testing.T) {
	const more = "\nfunc more(mux *http.ServeMux, h http.HandlerFunc) {\n\tmux.HandleFunc(\"/web/boot.js\", h)\n}\n"
	for page, want := range map[string]string{"<script src=\"boot.js\"></script>\n": "", "<script src=\"reboot.js\"></script>\n": "~/web/boot.js"} {
		if got := contractsSaid(t, "contracts.unused", map[string]string{"s.go": contractsServer + more, "c.ts": contractsClient, "x.html": page}); got != want {
			t.Errorf("%s%q, want %q", page, got, want)
		}
	}
}

// A handler of names nobody can read whole may be the handler of any of them.
func TestContracts_AHandlerOfManyNames(t *testing.T) {
	const table = "package s\n\nvar all = map[string]H{\"chat.open\": open}\n\n"
	const client = "conn.send('chat.open'); conn.send('chat.gone');"
	for name, c := range map[string]struct{ server, client, missing, unused string }{
		"the control":               {"", client, "?chat.gone", ""},
		"a name put together":       {"func f() { srv.Register(\"chat.\"+name, h) }\n", client, "?chat.gone", ""},
		"another's name":            {"func f() { srv.Register(\"talk.\"+name, h) }\n", client, "?chat.gone", ""},
		"by its start":              {"func f(m M) bool { return strings.HasPrefix(m.Method, \"chat.\") }\n", client, "?chat.gone", ""},
		"a file's end for a name":   {"var more = map[string]H{\"chat.csv\": h}\n", client + "conn.send('chat.csv');", "?chat.gone", ""},
		"a file nobody handles":     {"", "conn.send('chat.open'); conn.send('chat.csv');", "", ""},
		"another separator":         {"", "conn.send('chat.open'); lsp.request('chat/hover');", "?chat/hover", ""},
		"sent, put together":        {"var more = map[string]H{\"chat.idle\": h}\n", "conn.send('chat.open'); mine('chat.' + what);", "", ""},
		"handled, and of another's": {"var more = map[string]H{\"chat/changed\": h}\n", "conn.send('chat.open');", "", ""},
	} {
		files := map[string]string{"s.go": table + c.server, "c.ts": c.client + "\n"}
		if got := contractsSaid(t, "contracts.missing", files); got != c.missing {
			t.Errorf("%s: missing %q, want %q", name, got, c.missing)
		}
		if got := contractsSaid(t, "contracts.unused", files); got != c.unused {
			t.Errorf("%s: unused %q, want %q", name, got, c.unused)
		}
	}
}

// The files in other languages are read once, however many names are looked for.
func TestContracts_FilesOfOtherLanguagesAreReadOnce(t *testing.T) {
	calls := contractsClient
	for i := range 20 {
		calls += fmt.Sprintf("fetch('/gone%d');", i) + contractsClient
	}
	p := projectOf(t, map[string]string{"s.go": contractsServer, "c.ts": calls, "old.py": "x = 1\n"})
	read, times := p.Read, 0
	p.Read = func(name string) ([]byte, bool) {
		if name == "old.py" {
			times++
		}
		return read(name)
	}
	o := runOn(t, registered(t, "contracts.missing"), p)
	if o.State != rules.StateDone || times > 1 {
		t.Errorf("%s, read %d times", o.State, times)
	}
}
