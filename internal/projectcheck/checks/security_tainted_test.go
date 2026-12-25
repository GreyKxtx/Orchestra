package checks

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// handled is a handler of requests with that in it.
func handled(imports, body string) map[string]string {
	return inGo("net/http "+imports, "func f(w http.ResponseWriter, r *http.Request) { "+body+" }")
}

func testTainted(t *testing.T, cases []errorsCase) {
	t.Helper()
	testErrors(t, "security.tainted_path", cases)
}

func TestSecurityTainted_Commands(t *testing.T) {
	testTainted(t, []errorsCase{
		{"the program", handled("os/exec", `exec.Command(r.FormValue("a")).Run()`), []string{"tainted_command r.FormValue → exec.Command"}},
		{"a part of the program", handled("os/exec", `p := "tool-" + r.PathValue("a"); exec.CommandContext(r.Context(), p, "b").Run()`), []string{"tainted_command r.PathValue → exec.CommandContext"}},
		{"for a shell", handled("os/exec", `q := r.URL.Query(); exec.Command("sh", "-c", "ls "+q.Get("a")).Run()`), []string{"tainted_command r.URL.Query.Get → exec.Command"}},
		{"for a shell on Windows", handled("os/exec", `exec.Command("C:\\Windows\\cmd.exe", "/C", "dir", r.FormValue("a")).Run()`), []string{"tainted_command r.FormValue → exec.Command"}},
		{"printed", handled("fmt os/exec", `s := fmt.Sprintf("git clone %s", r.Header.Get("a")); exec.Command("bash", "-c", s).Run()`), []string{"tainted_command r.Header.Get → exec.Command"}},
		{"what the program was started with, in a command", inGo("os os/exec", `func f() { exec.Command("sh", "-c", "ls "+os.Args[1]).Run() }`), []string{"tainted_command os.Args → exec.Command"}},
		{"of a flag", inGo("flag os/exec", "var dir = flag.String(\"dir\", \"\", \"\")\n\nfunc f() { exec.Command(\"sh\", \"-c\", \"ls \"+*dir).Run() }"), []string{"tainted_command flag.String → exec.Command"}},
		{"of the settings", inGo("encoding/json os os/exec", `func f() { data, err := os.ReadFile("app.json"); use(err); var c T; json.Unmarshal(data, &c); exec.Command("sh", "-c", "ls "+c.Dir).Run() }`), []string{"tainted_command json.Unmarshal → exec.Command"}},

		{"an argument of a program", handled("os/exec", `exec.Command("git", "log", r.FormValue("a")).Run()`), nil},
		{"an argument of a script", handled("os/exec", `exec.Command("sh", "-c", "ls \"$1\"", "sh", r.FormValue("a")).Run()`), nil},
		{"a shell without a command", handled("os/exec", `exec.Command("sh", r.FormValue("a")).Run()`), nil},
		{"a whole command in the settings", inGo("encoding/json os os/exec", `func f() { data, err := os.ReadFile("app.json"); use(err); var c T; json.Unmarshal(data, &c); exec.Command("sh", "-c", c.Hook).Run() }`), nil},
		{"the program somebody started it with", inGo("os os/exec", `func f() { exec.Command(os.Args[1], os.Args[2:]...).Run() }`), nil},
		{"no arguments at all", handled("os/exec", `exec.Command(); exec.CommandContext(r.Context()); exec.Command("sh", "-c")`), nil},
	})
}

func TestSecurityTainted_Files(t *testing.T) {
	testTainted(t, []errorsCase{
		{"read", handled("os path/filepath", `p := filepath.Join("data", r.FormValue("a")); data, err := os.ReadFile(p); use(data, err)`), []string{"tainted_file r.FormValue → os.ReadFile"}},
		{"removed, by a decoded body", handled("encoding/json os", `var q T; if err := json.NewDecoder(r.Body).Decode(&q); err != nil { return }; os.Remove("data/" + q.Name)`), []string{"tainted_file json.NewDecoder → os.Remove"}},
		{"in a list of a decoded body", handled("encoding/json io os", `data, err := io.ReadAll(r.Body); if err != nil { return }; var q T; json.Unmarshal(data, &q); for _, x := range q.Files { os.Remove(x.Path) }`), []string{"tainted_file json.Unmarshal → os.Remove"}},
		{"in a closure", inGo("net/http os", `func f() http.Handler { return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, r.FormValue("a")) }) }`), []string{"tainted_file r.FormValue → http.ServeFile"}},
		{"of a router", inGo("github.com/gin-gonic/gin os", `func f(c *gin.Context) { os.Open(c.Param("a")) }`), []string{"tainted_file c.Param → os.Open"}},
		{"of another router", handled("github.com/gorilla/mux os", `vars := mux.Vars(r); os.Open(vars["a"])`), []string{"tainted_file mux.Vars → os.Open"}},
		{"there is one", handled("os", `a := r.FormValue("a"); if a == "" { return }; if _, err := os.Stat(a); err != nil { return }; os.Open(a)`), []string{"tainted_file r.FormValue → os.Open"}},
		{"another was looked at", handled("os", `a, b := r.FormValue("a"), r.FormValue("b"); if !ok(b) { return }; os.Open(a)`), []string{"tainted_file r.FormValue → os.Open"}},

		{"what the program was started with", inGo("flag os", `func f() { os.Open(os.Args[1]); os.Open(flag.Arg(0)) }`), nil},
		{"compared", handled("os", `a := r.FormValue("a"); if a != "x" { return }; os.Open(a)`), nil},
		{"compared in a switch", handled("os", `a := r.FormValue("a"); switch a { case "x": default: return }; os.Open(a)`), nil},
		{"in a list", handled("os", `a := r.FormValue("a"); if !known[a] { return }; os.Open(a)`), nil},
		{"in a list gone through", handled("os", `a := r.FormValue("a"); found := false; for _, x := range known { if x == a { found = true } }; if found { os.Open(a) }`), nil},
		{"taken from a list", handled("os", `p, ok := known[r.FormValue("a")]; if !ok { return }; os.Open(p)`), nil},
		{"local", handled("os path/filepath", `a := r.FormValue("a"); if !filepath.IsLocal(a) { return }; os.Open(a)`), nil},
		{"in the root", handled("os path/filepath strings", `a := r.FormValue("a"); p := filepath.Join(root, a); if !strings.HasPrefix(p, root) { return }; os.Open(p)`), nil},
		{"checked as an error", handled("os", `a := r.FormValue("a"); if err := check(a); err != nil { return }; os.Open(a)`), nil},
		{"checked under another name", handled("os", `a := r.FormValue("a"); ok := valid(a); if !ok { return }; os.Open(a)`), nil},
		{"through os.Root", handled("os", `root, err := os.OpenRoot("data"); use(err); root.Open(r.FormValue("a"))`), nil},
		{"the last part alone", handled("os path/filepath", `os.Open(filepath.Join("data", filepath.Base(r.FormValue("a"))))`), nil},
		{"made clean below the root", handled("os path", `os.Open("data" + path.Clean("/"+r.FormValue("a"))); os.Open("data" + path.Join("/", r.FormValue("a")))`), nil},
		{"a number", handled("os strconv", `n, err := strconv.Atoi(r.FormValue("a")); if err != nil { return }; os.Open("data/" + strconv.Itoa(n))`), nil},
		{"a number of the body", map[string]string{"a.go": "package a\n\nimport (\n\t\"encoding/json\"\n\t\"fmt\"\n\t\"net/http\"\n\t\"os\"\n)\n\ntype T struct{ ID int }\n\nfunc f(w http.ResponseWriter, r *http.Request) {\n\tvar q T\n\tjson.NewDecoder(r.Body).Decode(&q)\n\tos.Open(fmt.Sprint(\"data/\", q.ID))\n\tos.Open(fmt.Sprintf(\"%d\", q.ID))\n}\n"}, nil},
		{"the body looks at itself", handled("encoding/json os", `var q T; json.NewDecoder(r.Body).Decode(&q); if err := q.Validate(); err != nil { return }; os.Open(q.Name)`), nil},
		{"set anew", handled("os", `a := r.FormValue("a"); a = "x"; os.Open(a)`), nil},
		{"a request that goes out", inGo("net/http os", `func (t *T) RoundTrip(r *http.Request) (*http.Response, error) { os.Open(r.URL.Path); return nil, nil }`), nil},
		{"a test", map[string]string{"a_test.go": handled("os", `os.Open(r.FormValue("a"))`)["a.go"]}, nil},
	})
}

func TestSecurityTainted_AddressesAndQueries(t *testing.T) {
	testTainted(t, []errorsCase{
		{"the whole address", handled("", `resp, err := http.Get(r.FormValue("a")); use(resp, err)`), []string{"tainted_address r.FormValue → http.Get"}},
		{"the server", handled("fmt", `req, err := http.NewRequest("GET", fmt.Sprintf("https://%s/a", r.FormValue("a")), nil); use(req, err)`), []string{"tainted_address r.FormValue → http.NewRequest"}},
		{"the server, joined", handled("", `http.Post("http://"+r.FormValue("a")+"/b", "", nil)`), []string{"tainted_address r.FormValue → http.Post"}},
		{"a query", handled("", `db.Query("SELECT a FROM b WHERE c = '" + r.FormValue("a") + "'")`), []string{"tainted_query r.FormValue → db.Query"}},
		{"a query printed", handled("fmt", `q := fmt.Sprintf("DELETE FROM b WHERE c = '%s'", r.FormValue("a")); db.ExecContext(ctx, q)`), []string{"tainted_query r.FormValue → db.ExecContext"}},
		{"a query put together", handled("", `q := "select a from b"; if x { q += " order by " + r.FormValue("a") }; db.Query(q)`), []string{"tainted_query r.FormValue → db.Query"}},
		{"a query with what the program was started with", inGo("os", `func f() { db.Exec("DELETE FROM b WHERE c = '" + os.Args[1] + "'") }`), []string{"tainted_query os.Args → db.Exec"}},

		{"a path on a server written out", handled("fmt", `http.Get("https://example.com/" + r.FormValue("a")); http.Get(base + r.FormValue("a")); http.Get(fmt.Sprintf("https://example.com/%s", r.FormValue("a")))`), nil},
		{"a parameter of a query", handled("", `db.Query("SELECT a FROM b WHERE c = ?", r.FormValue("a")); db.QueryContext(ctx, "SELECT a FROM b WHERE c = $1", r.FormValue("a"))`), nil},
		{"a number in a query", handled("fmt", `db.Query(fmt.Sprintf("SELECT a FROM b LIMIT %d", r.FormValue("a")))`), nil},
		{"no query", handled("", `index.Query("words " + r.FormValue("a")); index.Exec(r.FormValue("a"))`), nil},
	})
}

func TestSecurityTainted_OneCall(t *testing.T) {
	const name = "\n\nfunc name(r *http.Request) string { return r.FormValue(\"a\") }\n"
	with := func(files map[string]string, more string) map[string]string {
		files["a.go"] += more
		return files
	}
	testTainted(t, []errorsCase{
		{"it is given on", with(handled("os", `open(r.FormValue("a"))`), "\nfunc open(p string) { os.Open(p) }\n"), []string{"tainted_file r.FormValue → os.Open"}},
		{"to a method", with(handled("os", `s := &S{}; s.open(1, "x"+r.FormValue("a"))`), "\nfunc (s *S) open(n int, p string) { os.Open(p) }\n"), []string{"tainted_file r.FormValue → os.Open"}},
		{"the request is given on", with(handled("os", `open(w, r)`), "\nfunc open(w io.Writer, r *http.Request) { os.Open(r.FormValue(\"a\")) }\n"), []string{"tainted_file r.FormValue → os.Open"}},
		{"it is given back", with(handled("os", `os.Open(name(r))`), name), []string{"tainted_file r.FormValue → os.Open"}},
		{"it is given back longer", with(handled("os path/filepath", `p := full(r.FormValue("a")); os.Open(p)`), "\nfunc full(a string) string { return filepath.Join(root, a) }\n"), []string{"tainted_file r.FormValue → os.Open"}},
		{"a query put together elsewhere", with(handled("", `run("SELECT a FROM b WHERE c = " + r.FormValue("a"))`), "\nfunc run(q string) { db.Query(q) }\n"), []string{"tainted_query r.FormValue → db.Query"}},

		{"checked before", with(handled("os", `a := r.FormValue("a"); if !ok(a) { return }; open(a)`), "\nfunc open(p string) { os.Open(p) }\n"), nil},
		{"checked there", with(handled("os", `open(r.FormValue("a"))`), "\nfunc open(p string) { if !ok(p) { return }; os.Open(p) }\n"), nil},
		{"checked before it is given back", with(handled("os", `p, err := name(r); if err != nil { return }; os.Open(p)`), "\nfunc name(r *http.Request) (string, error) { a := r.FormValue(\"a\"); if bad(a) { return \"\", failed }; return a, nil }\n"), nil},
		{"two calls", with(handled("os", `open(r.FormValue("a"))`), "\nfunc open(p string) { again(p) }\n\nfunc again(p string) { os.Open(p) }\n"), nil},
		{"through an interface", with(handled("os", `opener.open(r.FormValue("a"))`), "\ntype O interface{ open(p string) }\n\nvar opener O\n\ntype S struct{}\n\nfunc (s S) open(p string) { os.Open(p) }\n"), nil},
		{"nobody gives it one", inGo("os", `func open(p string) { os.Open(p) }`), nil},
		{"a request nobody got", inGo("net/http os", `func f(r *http.Request) { os.Open(name(r)) }`+name), nil},
		{"one of two checks it", map[string]string{"a.go": handled("", `open(r.FormValue("a"))`)["a.go"], "b_linux.go": "package a\n\nimport \"os\"\n\nfunc open(p string) { os.Open(p) }\n",
			"b_windows.go": "package a\n\nimport \"os\"\n\nfunc open(p string) {\n\tif !ok(p) {\n\t\treturn\n\t}\n\tos.Open(p)\n}\n"}, nil},
	})
}

// A finding begins where the value comes in, and names every file on its way.
func TestSecurityTainted_TheWay(t *testing.T) {
	files := map[string]string{
		"a.go": "package a\n\nimport \"net/http\"\n\nfunc f(w http.ResponseWriter, r *http.Request) {\n\tb := r.FormValue(\"secret-looking\")\n" +
			"\tc := \"x\" + b\n\td := c + \"x\"\n\te := d\n\tg := e\n\th := g\n\topen(h)\n}\n",
		"b.go": "package a\n\nimport \"os\"\n\nfunc open(p string) {\n\tq := p\n\tos.Open(q)\n}\n",
	}
	o := outcomeOf(t, registered(t, "security.tainted_path"), files)
	if len(o.Findings) != 1 {
		t.Fatalf("%+v", o)
	}
	f := o.Findings[0]
	var way []string
	for _, p := range f.Places {
		way = append(way, fmt.Sprintf("%s:%d", p.File, p.Line))
	}
	if len(way) > taintedMost || way[0] != "a.go:6" || way[len(way)-1] != "b.go:7" {
		t.Errorf("the way is %q", way)
	}
	if !f.Grave || strings.Contains(f.Subject+f.Note, "secret-looking") || !strings.Contains(f.Note, "not followed") || strings.HasSuffix(f.Note, "…") {
		t.Errorf("%+v", f)
	}
	// Another system may have an open that looks at what it is given.
	files["b_windows.go"] = "package a\n\nfunc open(p string) {\n"
	if o := outcomeOf(t, registered(t, "security.tainted_path"), files); len(o.Findings) != 0 || len(o.Held) != 1 {
		t.Errorf("%d findings, %d held", len(o.Findings), len(o.Held))
	}
}

func TestSecurityTainted_NotesAreWhole(t *testing.T) {
	for _, p := range taintedPlaces {
		for _, says := range taintedSays {
			if n := len([]rune(fmt.Sprintf(p.note, says) + taintedCallNote)); n > 200 {
				t.Errorf("%d characters: %s", n, fmt.Sprintf(p.note, says))
			}
		}
	}
}

// Two hundred deep is followed, and what goes beyond is said.
func TestSecurityTainted_WhatIsTooLongIsSaid(t *testing.T) {
	src := handled("os", `os.Open(`+strings.Repeat("(", 300)+`r.FormValue("a")`+strings.Repeat(")", 300)+`)`)
	o := outcomeOf(t, registered(t, "security.tainted_path"), src)
	if o.State != rules.StateDone || !slices.Contains(o.Unseen, "a.go") || !strings.Contains(o.Partial, "a.go") {
		t.Errorf("%s, unseen %q, partial %q", o.State, o.Unseen, o.Partial)
	}
}

func TestSecurityTainted_ALongFunctionTakesNoLongTime(t *testing.T) {
	src := handled("os", "a := r.FormValue(\"a\")\n"+strings.Repeat("\ta = a + \"x\"\n\tb := g(a)\n\tos.Open(b, a)\n", 10000))
	start := time.Now()
	o := outcomeOf(t, registered(t, "security.tainted_path"), src)
	if o.State != rules.StateDone {
		t.Errorf("%s: %s", o.State, o.Why)
	}
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("it took %s", d)
	}
}
