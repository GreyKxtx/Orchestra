package checks

import (
	"context"
	"fmt"
	"runtime"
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
		{"in a closure", inGo("net/http os", `func f() http.Handler { return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { os.Open(r.FormValue("a")) }) }`), []string{"tainted_file r.FormValue → os.Open"}},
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

// Whatever is made of a value is about it: who decides by that has looked at
// the value. None of these forms is known by name.
func TestSecurityTainted_WhatIsMadeOfItIsAboutIt(t *testing.T) {
	const a = "a := r.FormValue(\"a\"); "
	const open = "; os.Open(a)"
	var cases []errorsCase
	for name, body := range map[string]string{
		"a field of what it was parsed into": a + "u, _ := url.Parse(a); if u.Host != \"x.org\" { return }; http.Get(a)",
		"in a list by such a field":          a + "u, _ := url.Parse(a); if !known[u.Host] { return }; http.Get(a)",
		"what it was parsed into, given on":  a + "u, _ := url.Parse(a); if !valid(u) { return }; http.Get(a)",
		"its characters":                     a + "for _, c := range a { if c == '/' || c == '.' { return } }" + open,
		"one of its bytes":                   a + "if a[0] == '/' { return }" + open,
		"by where they are":                  a + "for i := range a { if a[i] == '/' { return } }" + open,
		"its parts":                          a + "for _, c := range strings.Split(a, \"/\") { if c == \"..\" { return } }" + open,
		"one of its parts":                   a + "p := strings.Split(a, \".\"); if p[0] != \"x\" { return }" + open,
		"what an expression found":           a + "m := re.FindStringSubmatch(a); if len(m) == 0 { return }" + open,
		"that it found nothing":              a + "if re.FindStringSubmatch(a) == nil { return }" + open,
		"its length":                         a + "if len(a) > 20 { return }" + open,
		"what is wrong with it":              a + "if problem(a) != \"\" { return }" + open,
		"what it was read into":              a + "var n int; fmt.Sscanf(a, \"%d\", &n); if n > 3 { return }" + open,
		"what it was written into":           a + "var b strings.Builder; b.WriteString(a); if bad(b.String()) { return }" + open,
		"a struct it is in":                  a + "o := T{Dir: a}; if err := o.check(); err != nil { return }" + open,
		"a field it was put into":            a + "o := T{}; o.Dir = a; if err := o.check(); err != nil { return }" + open,
		"a function that has it":             a + "ok := func() bool { return a == \"x\" }; if !ok() { return }" + open,
		"a function of this one":             a + "bad := func(s string) bool { return s != \"x\" }; if bad(a) { return }" + open,
		"a sum of it":                        a + "n := 0; for _, c := range a { n += int(c) }; if n != 3 { return }" + open,
		"on the way to it":                   a + "if valid(a) && use(os.Open(a)) { return }",
		"the path it was made into":          a + "p := full(a); if !valid(p) { return }" + open,
		"it, once it was made into a path":   a + "p := full(a); if !valid(a) { return }; os.Open(p)",
		"the path it was made into, itself":  a + "p := full(a); if !valid(p) { return }; os.Open(p)",
		"it, before it was joined":           a + "p := \"x\" + a; if !valid(a) { return }; os.Open(p)",
		"a function called twice":            "if !valid(name(r)) { return }; os.Open(name(r))",
		"it, asked for in another way":       "if r.FormValue(\"a\") != \"x\" { return }; os.Open(r.URL.Query().Get(\"a\"))",
		"all of the path it is in":           "if strings.Contains(r.URL.Path, \"..\") { return }; os.Open(r.PathValue(\"a\"))",
		"the body it is in":                  "data, _ := io.ReadAll(r.Body); if !valid(data) { return }; var q T; json.Unmarshal(data, &q); os.Open(q.Name)",
		"somebody sets it right":             "var q T; json.NewDecoder(r.Body).Decode(&q); clean(&q); os.Open(q.Name)",
	} {
		cases = append(cases, errorsCase{name, func() map[string]string {
			files := handled("encoding/json fmt io net/url os path/filepath strings", body)
			files["a.go"] += "\nfunc full(a string) string { return filepath.Join(root, a) }\n\nfunc name(r *http.Request) string { return r.FormValue(\"a\") }\n"
			return files
		}(), nil})
	}
	slices.SortFunc(cases, func(a, b errorsCase) int { return strings.Compare(a.name, b.name) })
	testTainted(t, cases)

	found := []string{"tainted_file r.FormValue → os.Open"}
	body := []string{"tainted_file json.NewDecoder → os.Open"}
	testTainted(t, []errorsCase{
		{"whether there is one", handled("os strings", a+`if strings.TrimSpace(a) == "" { return }`+open), found},
		{"another of the request", handled("os", a+`if r.Method != "POST" || r.URL.Path != "/x" || r.URL.Query().Get("b") != "x" { return }`+open), found},
		{"who asks", handled("os", a+`if !allowed(r) { return }`+open), found},
		{"another field of the body", handled("encoding/json os", `var q T; if err := json.NewDecoder(r.Body).Decode(&q); err != nil { return }; if q.Kind != "x" { return }; os.Open(q.Name)`), body},
		{"how much came in", handled("encoding/json io os", `data, err := io.ReadAll(r.Body); if err != nil || len(data) == 0 { return }; var q T; json.Unmarshal(data, &q); os.Open(q.Name)`), []string{"tainted_file json.Unmarshal → os.Open"}},
		{"it is written down", handled("log os", a+`log.Println(a)`+open), found},
		{"how many there are", inGo("os os/exec", `func f() { if len(os.Args) < 2 { return }; exec.Command("sh", "-c", "ls "+os.Args[1]).Run() }`), []string{"tainted_command os.Args → exec.Command"}},
	})
}

// The library looks itself at what these are given, or keeps inside a folder.
func TestSecurityTainted_HandingOutFilesIsNoFault(t *testing.T) {
	testTainted(t, []errorsCase{
		{"http.ServeFile", handled("path/filepath", `http.ServeFile(w, r, filepath.Join("static", r.URL.Path)); http.ServeFile(w, r, "static/"+r.PathValue("a")); http.ServeFile(w, r, r.FormValue("a"))`), nil},
		{"http.FileServer", handled("", `http.FileServer(http.Dir("static")).ServeHTTP(w, r); http.StripPrefix("/a", http.FileServer(http.Dir("static"))).ServeHTTP(w, r)`), nil},
		{"http.Dir", handled("", `http.Dir("static").Open(r.URL.Path); d := http.Dir("static"); d.Open(r.FormValue("a"))`), nil},
		{"os.DirFS", handled("io/fs os", `os.DirFS("static").Open(r.URL.Path); fs.ReadFile(os.DirFS("static"), r.FormValue("a")); http.ServeFileFS(w, r, os.DirFS("static"), r.URL.Path)`), nil},
		{"os.Root", handled("os", `root, err := os.OpenRoot("static"); use(err); root.Open(r.URL.Path); root.Remove(r.FormValue("a")); os.OpenInRoot("static", r.URL.Path)`), nil},
	})
}

// A name declared again further in is another one, and is gone after.
func TestSecurityTainted_NamesInTheirBlocks(t *testing.T) {
	found := []string{"tainted_file r.FormValue → os.Open"}
	testTainted(t, []errorsCase{
		{"in an if", handled("os", `a := "x"; if y { a := r.FormValue("a"); use(a) }; os.Open(a)`), nil},
		{"in its head", handled("os", `a := "x"; if a := r.FormValue("a"); y { use(a) }; os.Open(a)`), nil},
		{"in a loop", handled("os", `a := "x"; for i := 0; i < 3; i++ { a := r.FormValue("a"); use(a) }; os.Open(a)`), nil},
		{"in a loop over a list", handled("encoding/json os", `var q T; json.NewDecoder(r.Body).Decode(&q); a := "x"; for _, a := range q.Names { use(a) }; os.Open(a)`), nil},
		{"in a case", handled("os", `a := "x"; switch { case y: a := r.FormValue("a"); use(a) }; os.Open(a)`), nil},
		{"in a closure", handled("os", `a := "x"; g(func() { a := r.FormValue("a"); use(a) }); os.Open(a)`), nil},
		{"what a closure is given", handled("os", `a := r.FormValue("a"); use(a); g(func(a string) { os.Open(a) })`), nil},
		{"a flag's", inGo("flag os/exec", "var dir = flag.String(\"dir\", \"\", \"\")\n\nfunc f(dir *string) { exec.Command(\"sh\", \"-c\", \"ls \"+*dir).Run() }"), nil},
		{"decoded into further in", handled("encoding/json os", `var q T; json.NewDecoder(r.Body).Decode(&q); if !valid(q) { return }; if y { var q T; json.NewDecoder(r.Body).Decode(&q); use(q) }; os.Open(q.Name)`), nil},

		{"set further in", handled("os", `a := "x"; if y { a = r.FormValue("a") }; os.Open(a)`), found},
		{"the outer one", handled("os", `a := r.FormValue("a"); if y { a := "x"; use(a) }; os.Open(a)`), found},
	})
}

func TestSecurityTainted_Sources(t *testing.T) {
	const gin = "github.com/gin-gonic/gin"
	opened := func(by string) []string { return []string{"tainted_file " + by + " → os.Open"} }
	run := func(by string) []string { return []string{"tainted_command " + by + " → exec.Command"} }
	testTainted(t, []errorsCase{
		{"cobra's arguments", inGo("os/exec github.com/spf13/cobra", `func f(cmd *cobra.Command, args []string) { exec.Command("sh", "-c", "ls "+args[0]).Run() }`), run("args")},
		{"a part of the path by chi", handled("os github.com/go-chi/chi/v5", `os.Open(chi.URLParam(r, "a"))`), opened("chi.URLParam")},
		{"what gin decodes", inGo("os "+gin, `func f(c *gin.Context) { var q T; if err := c.ShouldBindJSON(&q); err != nil { return }; os.Open(q.Name) }`), opened("c.ShouldBindJSON")},
		{"what echo decodes", inGo("os github.com/labstack/echo/v4", `func f(c echo.Context) error { var q T; c.Bind(&q); os.Open(q.Name); return nil }`), opened("c.Bind")},
		{"what fiber decodes", inGo("os github.com/gofiber/fiber/v2", `func f(c *fiber.Ctx) error { var q T; c.BodyParser(&q); os.Open(q.Name); return nil }`), opened("c.BodyParser")},
		{"the request of a router", inGo("os "+gin, `func f(c *gin.Context) { os.Open(c.Request.FormValue("a")) }`), opened("c.Request.FormValue")},
		{"settings by the name", inGo("encoding/json os os/exec", `func f() { data, _ := os.ReadFile(configPath); var c T; json.Unmarshal(data, &c); exec.Command("sh", "-c", "ls "+c.Dir).Run() }`), run("json.Unmarshal")},
		{"a flag's variable", inGo("flag os/exec", `func f() { var dir string; flag.StringVar(&dir, "dir", "", ""); exec.Command("sh", "-c", "ls "+dir).Run() }`), run("flag.StringVar")},
		{"one of many of the form", handled("os", `os.Open(r.Form["a"][0])`), opened("r.Form")},
		{"trimmed", handled("os strings", `os.Open(strings.TrimPrefix(strings.TrimSpace(r.FormValue("a")), "/"))`), opened("r.FormValue")},
		{"made clean", handled("os path/filepath", `p, err := filepath.Abs(filepath.Clean(r.FormValue("a"))); if err != nil { return }; os.Open(p)`), opened("r.FormValue")},
		{"the new name of a file", handled("os", `os.Rename("x", r.FormValue("a"))`), []string{"tainted_file r.FormValue → os.Rename"}},

		{"another file", inGo("encoding/json os os/exec", `func f() { data, _ := os.ReadFile(cachePath); var c T; json.Unmarshal(data, &c); exec.Command("sh", "-c", "ls "+c.Dir).Run() }`), nil},
	})
}

func TestSecurityTainted_ClientsAndQueries(t *testing.T) {
	address := []string{"tainted_address r.FormValue → client.Get"}
	query := []string{"tainted_query r.FormValue → db.Query"}
	testTainted(t, []errorsCase{
		{"a client of the function", handled("", `client := &http.Client{}; client.Get(r.FormValue("a"))`), address},
		{"a client it is given", inGo("net/http", `func f(client *http.Client) http.HandlerFunc { return func(w http.ResponseWriter, r *http.Request) { client.Get(r.FormValue("a")) } }`), address},
		{"the client all use", handled("", `http.DefaultClient.Post(r.FormValue("a"), "", nil)`), []string{"tainted_address r.FormValue → http.DefaultClient.Post"}},
		{"a query after a context", handled("", `db.Query(ctx, "SELECT a FROM b WHERE c = " + r.FormValue("a"))`), query},
		{"a query of text and a field", handled("encoding/json fmt", `var q T; json.NewDecoder(r.Body).Decode(&q); db.Query(fmt.Sprintf("SELECT a FROM b WHERE c = '%s'", q.N))`), []string{"tainted_query json.NewDecoder → db.Query"}},

		{"a header", handled("", `h := http.Header{}; h.Get(r.FormValue("a"))`), nil},
		{"a path on a server written out", handled("", `client := &http.Client{}; client.Get("https://example.com/" + r.FormValue("a"))`), nil},
		{"a parameter after a context", handled("", `db.Query(ctx, "SELECT a FROM b WHERE c = $1", r.FormValue("a"))`), nil},
		{"what may be a number", handled("encoding/json fmt", `var q T; json.NewDecoder(r.Body).Decode(&q); db.Query(fmt.Sprint("SELECT a FROM b LIMIT ", q.N))`), nil},
	})
}

func TestSecurityTainted_WhereCallsMeet(t *testing.T) {
	found := []string{"tainted_file r.FormValue → os.Open"}
	with := func(files map[string]string, more string) map[string]string {
		files["a.go"] += more
		return files
	}
	declared := func(systems int) map[string]string {
		files := handled("", `open(r.FormValue("a"))`)
		for i := range systems {
			files[fmt.Sprintf("b%d.go", i)] = fmt.Sprintf("//go:build x%d\n\npackage a\n\nimport \"os\"\n\nfunc open(p string) { os.Open(p) }\n", i)
		}
		return files
	}
	testTainted(t, []errorsCase{
		{"the server is written out before", with(handled("", `get("https://example.com/"+r.FormValue("a"))`), "\nfunc get(u string) { http.Get(u) }\n"), nil},
		{"the server is written out there", with(handled("", `get(r.FormValue("a"))`), "\nfunc get(u string) { http.Get(\"https://example.com/\" + u) }\n"), nil},
		{"the server is foreign on both sides", with(handled("", `get(r.FormValue("a"))`), "\nfunc get(u string) { http.Get(u) }\n"), []string{"tainted_address r.FormValue → http.Get"}},
		{"the second it gives back", with(handled("os", `n, p := both(r); use(n); os.Open(p)`), "\nfunc both(r *http.Request) (string, string) { return \"x\", r.FormValue(\"a\") }\n"), found},
		{"the first of them", with(handled("os", `n, p := both(r); use(p); os.Open(n)`), "\nfunc both(r *http.Request) (string, string) { return \"x\", r.FormValue(\"a\") }\n"), nil},
		{"given back by its name", with(handled("os", `os.Open(name(r))`), "\nfunc name(r *http.Request) (p string) { p = r.FormValue(\"a\"); return }\n"), found},
		{"opened for one system, given back for both", map[string]string{
			"a.go": handled("os", `os.Remove(open(r.FormValue("a")))`)["a.go"], "b.go": "package a\n\nimport \"os\"\n\nfunc open(p string) string { os.Open(p); return p }\n", "c.go": "package a\n\nfunc open(p string) string { return p }\n",
		}, []string{"tainted_file r.FormValue → os.Remove"}},
		{"declared for three systems", declared(3), []string{"tainted_file r.FormValue → os.Open", "tainted_file r.FormValue → os.Open", "tainted_file r.FormValue → os.Open"}},
		{"for more than a finding can name", declared(5), nil},
	})

	// A file of another folder cannot declare the function again.
	files := handled("", `open(r.FormValue("a"))`)
	files["b.go"] = "package a\n\nimport \"os\"\n\nfunc open(p string) { os.Open(p) }\n"
	files["b/c.go"] = "package b\n\nfunc open(p string) {\n"
	if o := outcomeOf(t, registered(t, "security.tainted_path"), files); len(o.Findings) != 1 || len(o.Held) != 0 {
		t.Errorf("%d findings, %d held", len(o.Findings), len(o.Held))
	}
}

// taintedShapes are files whose work grew with the square of their length.
var taintedShapes = map[string]func(n int) map[string]string{
	"calls of a function with many places": func(n int) map[string]string {
		return inGo("net/http os", "func f(w http.ResponseWriter, r *http.Request) {\n\ta := r.FormValue(\"a\")\n"+strings.Repeat("\topen(a)\n", n)+"}\n\nfunc open(p string) {\n"+strings.Repeat("\tos.Open(p)\n", n)+"}")
	},
	"such calls that lead nowhere": func(n int) map[string]string {
		return inGo("net/http", "func f(w http.ResponseWriter, r *http.Request) {\n\ta := r.FormValue(\"a\")\n"+strings.Repeat("\tget(\"https://example.com/\" + a)\n", n)+"}\n\nfunc get(p string) {\n"+strings.Repeat("\thttp.Get(p)\n", n)+"}")
	},
	"places of what a function gives back in many": func(n int) map[string]string {
		return inGo("net/http os", "func f(w http.ResponseWriter, r *http.Request) {\n"+strings.Repeat("\tos.Open(name(r))\n", n)+"}\n\nfunc name(r *http.Request) string {\n"+strings.Repeat("\tif x {\n\t\treturn r.FormValue(\"a\")\n\t}\n", n)+"\treturn \"\"\n}")
	},
	"such places that nothing gets to": func(n int) map[string]string {
		return inGo("net/http", "func f(w http.ResponseWriter, r *http.Request) {\n"+strings.Repeat("\thttp.Get(name(r))\n", n)+"}\n\nfunc name(r *http.Request) string {\n"+strings.Repeat("\tif x {\n\t\treturn \"https://example.com/\" + r.FormValue(\"a\")\n\t}\n", n)+"\treturn \"\"\n}")
	},
	"flags and functions": func(n int) map[string]string {
		src := ""
		for i := range n {
			src += fmt.Sprintf("var a%d = flag.String(\"a\", \"\", \"\")\n\nfunc f%d() {}\n\n", i, i)
		}
		return inGo("flag", src)
	},
}

// Four times the file is four times the work: what is allocated is counted,
// for a clock tells more of the machine.
func TestSecurityTainted_WorkGrowsWithTheFile(t *testing.T) {
	c := registered(t, "security.tainted_path")
	for name, shape := range taintedShapes {
		work := func(n int) uint64 {
			p := projectOf(t, shape(n))
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			if o := runOn(t, c, p); o.State != rules.StateDone || len(o.Unseen) > 0 {
				t.Errorf("%s: %s, %s, unseen %q", name, o.State, o.Why, o.Unseen)
			}
			runtime.ReadMemStats(&after)
			return after.TotalAlloc - before.TotalAlloc
		}
		if few, many := work(300), work(1200); many > 7*few {
			t.Errorf("%s: %d KB for a file, %d KB for one four times as long", name, few>>10, many>>10)
		}
	}
}

// askedContext is cancelled once somebody has asked it so many times.
type askedContext struct {
	context.Context
	left, asked int
}

func (c *askedContext) Err() error {
	c.asked++
	if c.asked > c.left {
		return context.Canceled
	}
	return nil
}

// Whoever cancels is heard at once, wherever the check is: in a file, or
// tying up what it found in all of them.
func TestSecurityTainted_IsCancelled(t *testing.T) {
	c := registered(t, "security.tainted_path")
	files := taintedShapes["calls of a function with many places"](500)
	files["b.go"] = strings.NewReplacer("func f(", "func g(", "open(a)", "openb(a)", "func open(", "func openb(").Replace(files["a.go"])
	p := projectOf(t, files)
	run := func(left int) (int, error) {
		ctx := &askedContext{Context: context.Background(), left: left}
		_, err := rules.RunOnly(ctx, p, c)
		return ctx.asked, err
	}
	all, err := run(1 << 40)
	if err != nil {
		t.Fatal(err)
	}
	single := *p
	done := 0
	check := c
	join := *c.Join
	check.Join = &join
	join.Done = func(p *rules.Project, got []rules.Got) rules.Outcome {
		return rules.Outcome{State: rules.StateDone}
	}
	ctx := &askedContext{Context: context.Background(), left: 1 << 40}
	if _, err := rules.RunOnly(ctx, &single, check); err != nil {
		t.Fatal(err)
	}
	if done = all - ctx.asked; done < 2000 {
		t.Errorf("tying up 2000 places and calls asks %d times whether to go on", done)
	}
	for name, at := range map[string]int{"in the first file": all / 10, "in the second": ctx.asked * 3 / 4, "between the files": all - done/2} {
		if asked, err := run(at); err == nil || asked > at+10 {
			t.Errorf("%s: cancelled at %d, asked %d times, %v", name, at, asked, err)
		}
	}
}

// What is left out is said, whichever of the ends there are too many of.
func TestSecurityTainted_TheWorkHasAnEnd(t *testing.T) {
	many := map[string]map[string]string{
		"places":         handled("os", strings.Repeat("os.Open(r.FormValue(\"a\")); ", taintedMany+1)),
		"calls":          handled("", strings.Repeat("open(r.FormValue(\"a\")); ", taintedMany+1)),
		"results":        inGo("net/http", "func f(r *http.Request) string { "+strings.Repeat("if x { return r.FormValue(\"a\") }; ", taintedMany+1)+"return \"\" }"),
		"values in one":  handled("os path/filepath", "p := filepath.Join(\"x\""+manyValues(taintedAbout+1)+"); os.Open(p)"),
		"values of many": handled("os", "a := r.FormValue(\"a\"); p := full(a, \"x\""+manyValues(taintedAbout+1)+"); if bad(p) { return }; os.Open(a)"),
	}
	for name, files := range many {
		o := outcomeOf(t, registered(t, "security.tainted_path"), files)
		if o.State != rules.StateDone || !slices.Equal(o.Unseen, []string{"a.go"}) || !strings.Contains(o.Partial, "a.go") {
			t.Errorf("%s: %s, unseen %q, partial %q", name, o.State, o.Unseen, o.Partial)
		}
		if strings.HasPrefix(name, "values") && len(o.Findings) > 0 {
			t.Errorf("%s: found among more values than are kept: %+v", name, o.Findings)
		}
	}

	// A long table of what the program makes itself loses nothing by it.
	table := "var table = []entry{"
	for i := range taintedAbout + 100 {
		table += fmt.Sprintf("made(%d), made(a%d), ", i, i)
	}
	if o := outcomeOf(t, registered(t, "security.tainted_path"), inGo("", table+"}")); o.State != rules.StateDone || len(o.Unseen) > 0 {
		t.Errorf("a table: %s, unseen %q, partial %q", o.State, o.Unseen, o.Partial)
	}

	var got []rules.Got
	c := registered(t, "security.tainted_path")
	join := *c.Join
	join.Done = func(p *rules.Project, all []rules.Got) rules.Outcome { got = all; return c.Join.Done(p, all) }
	check := c
	check.Join = &join
	files := taintedShapes["calls of a function with many places"](20)
	files["b/b.go"] = files["a.go"]
	files["c/c.go"] = handled("os", `os.Open(r.FormValue("a"))`)["a.go"]
	outcomeOf(t, check, files)
	steps := 0
	step := func() { steps++ }
	if ways, cut := taintedWays(got, 1000, step); len(ways) != 41 || len(cut) > 0 {
		t.Errorf("%d ways, cut %q", len(ways), cut)
	}
	if steps > 300 {
		t.Errorf("%d steps for 82 ends", steps)
	}
	// A file that asks for too much is no reason to leave out the next.
	if ways, cut := taintedWays(got, 30, step); !slices.Equal(cut, []string{"a.go", "b/b.go"}) || ways[len(ways)-1].places[0].File != "c/c.go" {
		t.Errorf("%d ways, cut %q", len(ways), cut)
	}
}

func manyValues(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, ", r.FormValue(\"a%d\")", i)
	}
	return b.String()
}
