package checks

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// besideOwners is the outcome of a check in a run of all that may have its
// places, as it is for a person.
func besideOwners(t *testing.T, c rules.Check, p *rules.Project) rules.Outcome {
	t.Helper()
	checks := []rules.Check{c}
	if slices.ContainsFunc(placeOwners, func(o placeOwner) bool { return o.sub == c.Sub }) {
		for _, o := range placeOwners {
			if o.sub != c.Sub {
				if other := registered(t, o.sub); other.On {
					checks = append(checks, other)
				}
			}
		}
	}
	for i := range checks {
		if checks[i].Sub == "errors.swallowed" {
			checks[i].Langs = swallowedLangs // a test may turn scripts on
		}
	}
	got, err := rules.RunOnly(context.Background(), p, checks...)
	if err != nil {
		t.Fatal(err)
	}
	return got[0].Outcome
}

// lineIn are the findings of the checks that look at calls, each with its
// line: first the one that shares its places with nobody, then the others in
// the order the places are given out.
func lineIn(t *testing.T, files map[string]string) []string {
	t.Helper()
	got := []string{}
	for _, sub := range []string{"security.tainted_path", "security.weak_protection", "errors.swallowed", "errors.unclosed", "errors.no_timeout"} {
		if o := besideOwners(t, registered(t, sub), projectOf(t, files)); o.State == rules.StateDone {
			for _, f := range o.Findings {
				got = append(got, strings.TrimPrefix(sub, "errors.")+" "+f.Subject)
			}
		}
	}
	return got
}

// A fault is one check's: security first, then the error thrown away, then
// what is left open, then what waits for ever. Two faults of one call, each
// with its own repair, are both told.
func TestOneFaultIsOneFinding(t *testing.T) {
	for _, c := range []errorsCase{
		{"an error thrown away and an answer left open", inGo("net/http", "func f(a string) {\n\tresp, _ := http.Get(a)\n\tuse(resp.StatusCode)\n}"), []string{"swallowed http.Get"}},
		{"an answer left open and a wait", inGo("net/http", "func f(a string) {\n\tresp, err := http.Get(a)\n\tuse(resp.StatusCode, err)\n}"), []string{"unclosed http.Get resp"}},
		{"an error thrown away and a command", inGo("os/exec", "func f(a string) {\n\tout, _ := exec.Command(a).Output()\n\tuse(out)\n}"), []string{"swallowed exec.Command.Output"}},
		{"an error written over and a command", inGo("os/exec", "func f() error {\n\terr := exec.Command(\"a\").Run()\n\terr = exec.Command(\"b\").Run()\n\treturn err\n}"),
			[]string{"swallowed err", "no_timeout exec.Command"}},
		{"rows of a query of the project's own", inGo("", "type DB struct{}\nfunc (d *DB) Query(q string) (*Rows, error) { return nil, failed }\nfunc f(db *DB) {\n\trows, _ := db.Query(\"a\")\n\tfor rows.Next() {\n\t}\n}"),
			[]string{"swallowed db.Query"}},
		{"rows of somebody's query", inGo("database/sql", "func f(db *sql.DB) {\n\trows, _ := db.Query(\"a\")\n\tfor rows.Next() {\n\t}\n}"), []string{"swallowed db.Query"}},
		{"rows by what is asked", inGo("example.com/pg", "func f(db *pg.Conn) {\n\trows, _ := db.Query(ctx, `\n\tselect a from b`)\n\tfor rows.Next() {\n\t}\n}"), []string{"swallowed db.Query"}},
		{"something else called rows", map[string]string{"go.mod": "module example.com/a\n", "a.go": "package a\n\nimport \"example.com/a/index\"\n\nfunc f(x *index.Index) {\n\trows, _ := x.Query(\"a\")\n\tdefer rows.Close()\n\tfor rows.Next() {\n\t}\n}\n",
			"index/index.go": "package index\n\ntype Index struct{}\n\nfunc (x *Index) Query(a string) (*Rows, bool) { return nil, false }\n"}, []string{}},
		{"a field called so", inGo("database/sql example.com/index", "type S struct {\n\tx  *index.Index\n\tdb *sql.DB\n}\nfunc (s *S) f() {\n\trows, _ := s.x.Query(\"a\")\n\tfor rows.Next() {\n\t}\n}"), []string{}},
		{"a command somebody else writes", inGo("net/http os/exec", "func f(w http.ResponseWriter, r *http.Request) {\n\tname := r.FormValue(\"a\")\n\tout, _ := exec.Command(\"sh\", \"-c\", \"ls \"+name).Output()\n\tw.Write(out)\n}"), []string{"security.tainted_path r.FormValue → exec.Command", "swallowed exec.Command.Output"}},
		{"an address somebody else writes", inGo("net/http", "func f(w http.ResponseWriter, r *http.Request) {\n\ta := r.FormValue(\"a\")\n\tresp, err := http.Get(a)\n\tuse(resp.StatusCode, err)\n}"), []string{"security.tainted_path r.FormValue → http.Get", "unclosed http.Get resp"}},
		{"rows of a query that is not in sight", inGo("database/sql", "type DB struct{ *sql.DB }\nfunc f(db *DB) {\n\trows, _ := db.Query(\"a\")\n\tfor rows.Next() {\n\t}\n}"), []string{"swallowed db.Query"}},
		{"an answer of the project's own client", inGo("net/http", "type C struct{}\nfunc (c *C) Do(r *http.Request) (*http.Response, error) { return nil, failed }\nfunc f(c *C) int {\n\treq, err := http.NewRequest(\"GET\", \"a\", nil)\n\tuse(err)\n\tresp, _ := c.Do(req)\n\treturn resp.StatusCode\n}"),
			[]string{"swallowed c.Do"}},
		{"the client all use", inGo("net/http", "func f() int {\n\tresp, _ := http.DefaultClient.Get(\"a\")\n\treturn resp.StatusCode\n}"), []string{"swallowed http.DefaultClient.Get"}},
		{"a client that trusts anybody and waits", inGo("net/http crypto/tls", "func f() {\n\tc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}\n\tr, err := c.Get(\"a\")\n\tr.Body.Close(err)\n}"),
			[]string{"security.weak_protection InsecureSkipVerify"}},
		{"the same on two lines", inGo("net/http crypto/tls", "func f() {\n\tc := &http.Client{Transport: &http.Transport{\n\t\tTLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}\n\tr, err := c.Get(\"a\")\n\tr.Body.Close(err)\n}"),
			[]string{"security.weak_protection InsecureSkipVerify", "no_timeout http.Client"}},
		{"a request that trusts anybody", inTS("fetch(a, { agent: new Agent({ rejectUnauthorized: false }) })"), []string{"security.weak_protection rejectUnauthorized"}},
		{"two calls on one line", inGo("net/http os", "func f(a string) { v, _ := os.ReadFile(a); use(v); http.ListenAndServe(a, nil) }"), []string{"swallowed os.ReadFile", "no_timeout http.ListenAndServe"}},
		{"one call in another", inGo("net/http", "func load(r *http.Response, err error) (int, error) { return 0, failed }\nfunc f(a string) { v, _ := load(http.Get(a)); use(v) }"), []string{"swallowed load", "no_timeout http.Get"}},
	} {
		if got := lineIn(t, c.files); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// A place is left to a check that looks at it in the same run, and to no other.
func TestAPlaceIsLeftToNobodyWhoIsNotThere(t *testing.T) {
	alone := func(src string) []string {
		found, ran := rules.FileFindings(context.Background(), "a.go", "go", []byte(src))
		for _, sub := range []string{"errors.unclosed", "errors.no_timeout"} {
			if ran[sub] == 0 {
				t.Errorf("%s did not look at the file", sub)
			}
		}
		got := []string{}
		for _, f := range found {
			got = append(got, f.Sub+" "+f.Subject)
		}
		return got
	}
	for _, c := range []struct{ name, imports, body, file, one string }{
		{"closed", "net/http", "func f(a string) {\n\tresp, err := http.Get(a)\n\tdefer resp.Body.Close()\n\tuse(err)\n}", "errors.no_timeout http.Get", "http.Get"},
		{"no longer closed", "net/http", "func f(a string) {\n\tresp, err := http.Get(a)\n\tuse(resp.StatusCode, err)\n}", "errors.unclosed http.Get resp", "http.Get"},
		{"an answer whose error is thrown away", "net/http", "func f(a string) {\n\tresp, _ := http.Get(a)\n\tuse(resp.StatusCode)\n}", "errors.unclosed http.Get resp", "http.Get"},
		{"a command whose error is thrown away", "os/exec", "func f(a string) {\n\tout, _ := exec.Command(a).Output()\n\tuse(out)\n}", "errors.no_timeout exec.Command", "exec.Command"},
	} {
		files := inGo(c.imports, c.body)
		if got := alone(files["a.go"]); !slices.Equal(got, []string{c.file}) {
			t.Errorf("%s: in the file alone %q, want %q", c.name, got, c.file)
		}
		o := outcomeOf(t, registered(t, "errors.no_timeout"), files)
		if len(o.Findings) != 1 || o.Findings[0].Subject != c.one {
			t.Errorf("%s: errors.no_timeout with nobody beside it: %+v", c.name, o.Findings)
		}
	}
}

// //line moves what the compiler says, not the code.
func TestLinesAreThoseOfTheFile(t *testing.T) {
	src := "package a\n\nimport (\n\t\"crypto/tls\"\n\t\"net/http\"\n\t\"os\"\n)\n\n//line grammar.y:5000\nvar c = tls.Config{InsecureSkipVerify: true}\n\n" +
		"func f() { http.ListenAndServe(\":1\", nil) }\n\nfunc g() { file, err := os.Open(\"a\"); use(file.Name(), err) }\n\nfunc h() { v, _ := os.ReadFile(\"a\"); use(v) }\n"
	for sub, line := range map[string]int{"security.weak_protection": 10, "errors.no_timeout": 12, "errors.unclosed": 14, "errors.swallowed": 16} {
		o := outcomeOf(t, registered(t, sub), map[string]string{"a.go": src})
		if len(o.Findings) != 1 || o.Findings[0].Places[0].Line != line {
			t.Errorf("%s: %+v, want line %d", sub, o.Findings, line)
		}
	}
}

// A comment may say that it ends a million lines on.
func TestACommentIsAsLongAsItIs(t *testing.T) {
	src := "package a\n\nimport (\n\t\"net/http\"\n\t\"os\"\n)\n\nfunc f() { http.ListenAndServe(\":1\", nil); v, _ := os.ReadFile(\"a\"); use(v) }\n\n/*line x.go:1000000*/ func g() {}\n"
	set := func(sub string) uint64 {
		return testing.Benchmark(func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				outcomeOf(t, registered(t, sub), map[string]string{"a.go": src})
			}
		}).MemBytes
	}
	for _, sub := range []string{"errors.swallowed", "errors.no_timeout"} {
		if m := set(sub); m > 40<<20 {
			t.Errorf("%s took %d MB", sub, m>>20)
		}
	}
}

// What the parser lets through no check may fall over: it would be lost for
// all of the project.
func TestWhatParsesMakesNoCheckFall(t *testing.T) {
	const get = "\nfunc h() { r, err := http.Get(\"a\"); use(r.StatusCode, err) }\nfunc i() { http.ListenAndServe(\"a\", nil) }"
	for _, body := range []string{
		"func g() () {}",
		"func g() () { if a { v, _ := os.ReadFile(\"a\"); return use(v) } }",
		"func g() { x(func() () { if a { v, _ := os.ReadFile(\"a\"); return use(v) } }) }",
		"func g() { a = b, c }",
		"func g() { a, b = c, d, e }",
		"func g() { a = b, os.Open(\"a\") }",
		"func g() { a, b, c = os.Open(\"a\"), d }",
		"func () g() { v, _ := os.ReadFile(\"a\"); use(v) }",
		"func g() { _ = []T{{}, {InsecureSkipVerify: true}}; _ = http.Client{}; http.Get(); exec.Command() }",
		"type T interface { m() (); n(), o() }",
		"func g()",
	} {
		files := inGo("net/http os os/exec", body+get)
		files["z.go"] = "package a\n\nimport \"os\"\n\nfunc z() { v, _ := os.ReadFile(\"a\"); use(v) }\n"
		for _, sub := range []string{"errors.swallowed", "errors.unclosed", "errors.no_timeout", "security.weak_protection", "security.tainted_path"} {
			if o := outcomeOf(t, registered(t, sub), files); o.State != rules.StateDone {
				t.Errorf("%s: %s: %s, %s", body, sub, o.State, o.Why)
			}
		}
	}
}
