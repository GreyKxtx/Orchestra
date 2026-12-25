package checks

import (
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// lineIn are the findings of the four checks that share their places, each
// with its line, in the order the places are given out.
func lineIn(t *testing.T, files map[string]string) []string {
	t.Helper()
	got := []string{}
	for _, sub := range []string{"security.weak_protection", "errors.swallowed", "errors.unclosed", "errors.no_timeout"} {
		if o := outcomeOf(t, registered(t, sub), files); o.State == rules.StateDone {
			for _, f := range o.Findings {
				got = append(got, strings.TrimPrefix(sub, "errors.")+" "+f.Subject)
			}
		}
	}
	return got
}

// A place is one check's: security first, then the error thrown away, then
// what is left open, then what waits for ever.
func TestOnePlaceIsOneFinding(t *testing.T) {
	for _, c := range []errorsCase{
		{"an error thrown away and an answer left open", inGo("net/http", "func f(a string) {\n\tresp, _ := http.Get(a)\n\tuse(resp.StatusCode)\n}"), []string{"swallowed http.Get"}},
		{"an answer left open and a wait", inGo("net/http", "func f(a string) {\n\tresp, err := http.Get(a)\n\tuse(resp.StatusCode, err)\n}"), []string{"unclosed http.Get resp"}},
		{"an error thrown away and a command", inGo("os/exec", "func f(a string) {\n\tout, _ := exec.Command(a).Output()\n\tuse(out)\n}"), []string{"swallowed exec.Command.Output"}},
		{"an error written over and a command", inGo("os/exec", "func f() error {\n\terr := exec.Command(\"a\").Run()\n\terr = exec.Command(\"b\").Run()\n\treturn err\n}"),
			[]string{"swallowed err", "no_timeout exec.Command"}},
		{"rows of a query of the project's own", inGo("", "type DB struct{}\nfunc (d *DB) Query(q string) (*Rows, error) { return nil, failed }\nfunc f(db *DB) {\n\trows, _ := db.Query(\"a\")\n\tfor rows.Next() {\n\t}\n}"),
			[]string{"swallowed db.Query"}},
		{"rows of somebody's query", inGo("database/sql", "func f(db *sql.DB) {\n\trows, _ := db.Query(\"a\")\n\tfor rows.Next() {\n\t}\n}"), []string{"swallowed db.Query"}},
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
		for _, sub := range []string{"errors.swallowed", "errors.unclosed", "errors.no_timeout", "security.weak_protection"} {
			if o := outcomeOf(t, registered(t, sub), files); o.State != rules.StateDone {
				t.Errorf("%s: %s: %s, %s", body, sub, o.State, o.Why)
			}
		}
	}
}
