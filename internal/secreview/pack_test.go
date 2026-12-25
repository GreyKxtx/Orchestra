package secreview

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/ckg"
)

func packOf(t testing.TB, f Facts, name string, budget int) Packet {
	t.Helper()
	inv := take(t, f)
	p, err := Pack(f, inv, byName(t, inv, name), budget)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func partNames(p Packet) []string {
	var out []string
	for _, part := range p.Parts {
		out = append(out, fmt.Sprintf("%s:%d %s", part.File, part.Line, part.Name))
	}
	return out
}

var packProject = map[string]string{
	"go.mod": "module ex.com/m\n",
	"a.go": `package m

import (
	"net/http"
	"os"
)

type order struct{ id string }

type unused struct{}

func routes() {
	http.Handle("/x", signedIn(http.HandlerFunc(serve)))
}

func signedIn(h http.Handler) http.Handler { return h }

func serve(w http.ResponseWriter, r *http.Request) {
	o := order{id: r.FormValue("id")}
	format(o)
	mayRead(o)
	first(o)
}

func format(o order) string { return o.id }

func mayRead(o order) bool { return true }

func first(o order) { second(o) }

func second(o order) { third(o) }

func third(o order) { os.Remove(o.id); fourth() }

func fourth() {}
`,
}

func TestPack_HandlerThenWhatItCalls(t *testing.T) {
	p := packOf(t, factsOf(t, packProject), "/x", 10000)
	wantLines(t, partNames(p), []string{
		"a.go:18 serve",
		"a.go:13 registration",
		"a.go:16 signedIn",
		"a.go:27 mayRead", // looks like a check
		"a.go:29 first",   // leads to what can do harm
		"a.go:31 second",
		"a.go:33 third",
		"a.go:25 format",
		"a.go:8 order", // a type of the handler; nothing here uses the other one
	})
	if len(p.Parts) > 3 && p.Parts[3].Text != "func mayRead(o order) bool { return true }" {
		t.Errorf("%q", p.Parts[3].Text)
	}
	if !p.Whole() { // the fourth step is none of it
		t.Errorf("left %v", p.Left)
	}
}

// A function that registers many is not sent with each of them.
func TestPack_HandlerWrittenIntoARegistrar(t *testing.T) {
	var b strings.Builder
	b.WriteString("package m\n\nimport \"net/http\"\n\nfunc routes() {\n")
	for i := range 40 {
		fmt.Fprintf(&b, "\thttp.HandleFunc(\"/%d\", func(w http.ResponseWriter, r *http.Request) {\n\t\tstep%d()\n\t})\n", i, i)
	}
	b.WriteString("}\n")
	for i := range 40 {
		fmt.Fprintf(&b, "\nfunc step%d() {}\n", i)
	}
	p := packOf(t, factsOf(t, map[string]string{"go.mod": "module ex.com/m\n", "a.go": b.String()}), "/7", 4000)
	wantLines(t, partNames(p), []string{"a.go:27 handler", "a.go:142 step7"})
	if !p.Whole() || strings.Contains(p.Parts[0].Text, "step8") {
		t.Errorf("left %v of\n%s", p.Left, p.Parts[0].Text)
	}
}

func TestPack_CaseOfAMessage(t *testing.T) {
	p := packOf(t, factsOf(t, map[string]string{"a.ts": `window.addEventListener("message", (event) => {
  if (event.origin !== own) return
  switch (event.data.type) {
    case "open":
      open(event.data)
      break
    case "save":
      save(event.data)
      break
  }
})
function open(x) {}
function save(x) { write(x) }
function write(x) {}
`}), "save", 4000)
	wantLines(t, partNames(p), []string{"a.ts:7 handler", "a.ts:1 before the choice", "a.ts:13 save", "a.ts:14 write"})
	if !p.Whole() {
		t.Errorf("left %v", p.Left)
	}
}

func TestPack_NoSecretLeavesInAnyField(t *testing.T) {
	key := githubKey()
	f := factsOf(t, map[string]string{
		"go.mod": "module ex.com/m\n",
		key + "/a.go": "package a\n\nimport \"net/http\"\n\nfunc routes() {\n\thttp.HandleFunc(\"/hook/" + key + "\", Serve_" + key + ")\n}\n\n" +
			"// " + key + "\nfunc Serve_" + key + "(w http.ResponseWriter, r *http.Request) {\n\t// " + key + "\n\tuse(\"" + key + "\")\n\tpassword := \"hunter2hunter2\"\n\tx_" + key + "(password)\n}\n\n" +
			"func use(s string) {}\n\nfunc x_" + key + "(s string) { println(s) }\n",
	})
	f.Hints = []Hint{{At: Place{key + "/a.go", 12, 12}, Kind: "tainted " + key}}
	inv := take(t, f)
	for _, budget := range []int{4000, 150, 100, 1} {
		for _, e := range inv.Entries {
			p, err := Pack(f, inv, e, budget)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{key, key[4:], "hunter2"} {
				if strings.Contains(string(raw), secret) {
					t.Errorf("budget %d: the packet holds a secret of %d characters", budget, len(secret))
				}
			}
			if budget == 4000 && (p.Hidden == 0 || len(p.Hints) == 0) {
				t.Errorf("hidden %d, %d hints", p.Hidden, len(p.Hints))
			}
			if p.Entry.ID != e.ID {
				t.Error("the packet has another number than its entry")
			}
		}
	}
}

// A key that begins above a function is known by its beginning.
func TestPack_SecretThatBeginsAboveThePart(t *testing.T) {
	body := strings.Repeat("Ab1/", 16)
	text := "const k = `-----BEGIN " + "RSA PRIVATE KEY-----\n" + body + "\n" + body + "\n-----END " + "RSA PRIVATE KEY-----`\nexport function f() {}\n"
	f := Facts{Files: []File{{Path: "a.ts", Language: "typescript", Text: text}}}
	e := Entry{ID: "x", Kind: "hint", Name: "x", At: Place{"a.ts", 2, 3}}
	p, err := Pack(f, &Inventory{Entries: []Entry{e}}, e, 1000)
	if err != nil || len(p.Parts) != 1 {
		t.Fatalf("%v, %d parts", err, len(p.Parts))
	}
	if strings.Contains(p.Parts[0].Text, "Ab1/") {
		t.Error("lines of a key are in the packet")
	}
}

func TestPack_LeftOutIsNamed(t *testing.T) {
	f := factsOf(t, map[string]string{"go.mod": "module ex.com/m\n",
		"a.go": "package m\n\nimport \"net/http\"\n\nfunc routes() { http.HandleFunc(\"/x\", serve) }\n\nfunc serve(w http.ResponseWriter, r *http.Request) {\n\tsmall()\n\tlarge()\n}\n\nfunc small() {}\n\nfunc large() {\n" + strings.Repeat("\tprintln(\"some text\")\n", 200) + "}\n"})
	p := packOf(t, f, "/x", 400)
	if p.Whole() || !slices.Equal(p.Left, []string{"large"}) || len(p.Parts) != 3 {
		t.Errorf("whole %v, left %v, parts %v", p.Whole(), p.Left, partNames(p))
	}
	if p = packOf(t, f, "/x", 10000); !p.Whole() || len(p.Parts) != 4 {
		t.Errorf("with room for all: left %v, parts %v", p.Left, partNames(p))
	}
	// Not even the handler fits: nothing is sent.
	if p = packOf(t, f, "/x", 40); p.Whole() || len(p.Parts) != 0 || p.Hash == "" {
		t.Errorf("left %v, parts %v", p.Left, partNames(p))
	}
}

// What cannot be followed is not passed over in silence.
func TestPack_UnknownIsNotWhole(t *testing.T) {
	many := ""
	for _, n := range []string{"A", "B", "C"} {
		many += "\ntype " + n + " struct{}\n\nfunc (" + n + ") Store() {}\n"
	}
	f := factsOf(t, map[string]string{"go.mod": "module ex.com/m\n",
		"a.go": "package m\n\nimport \"net/http\"\n\nfunc routes(h map[string]http.HandlerFunc) {\n\thttp.HandleFunc(\"/none\", h[\"x\"])\n\thttp.HandleFunc(\"/x\", serve)\n}\n\nfunc serve(w http.ResponseWriter, r *http.Request) { pick().Store() }\n\nfunc pick() interface{ Store() } { return nil }\n" + many})
	if p := packOf(t, f, "/none", 4000); p.Whole() || len(p.Parts) != 1 || p.Parts[0].Name != "registration" {
		t.Errorf("a handler that was not found: left %v, parts %v", p.Left, partNames(p))
	}
	if p := packOf(t, f, "/x", 4000); !slices.Contains(p.Left, "Store") {
		t.Errorf("a call to one of three: left %v, parts %v", p.Left, partNames(p))
	}
}

// The graph ties a call on something to the method of its name beside it. When
// another package has one too, it may be that one.
func TestPack_GuessedMethodIsNotTheOnlyOne(t *testing.T) {
	files := map[string]string{"go.mod": "module ex.com/m\n",
		"a/a.go":     "package a\n\nimport \"net/http\"\n\nfunc routes() { http.HandleFunc(\"/x\", serve) }\n\nfunc serve(w http.ResponseWriter, r *http.Request) { held.t.Only() }\n\ntype mine struct{}\n\nfunc (mine) Only() {}\n",
		"a/held.go":  "package a\n\nimport \"ex.com/m/k\"\n\nvar held struct{ t k.T }\n", // it alone imports the other
		"k/k.go":     "package k\n\ntype T struct{}\n\nfunc (T) Only() {}\n\nfunc Only() {}\n",
		"far/far.go": "package far\n\ntype T struct{}\n\nfunc (T) Only() {}\n",
	}
	p := packOf(t, factsOf(t, files), "/x", 4000)
	wantLines(t, partNames(p), []string{"a/a.go:7 serve", "a/a.go:5 registration", "a/a.go:11 mine.Only", "k/k.go:5 T.Only", "a/a.go:9 mine", "k/k.go:3 T"})
	files["k/more.go"] = "package k\n\ntype U struct{}\n\nfunc (U) Only() {}\n"
	if p = packOf(t, factsOf(t, files), "/x", 4000); !slices.Equal(p.Left, []string{"Only"}) {
		t.Errorf("one of three: left %v", p.Left)
	}
}

func TestPack_BodiesOfSeveralBuilds(t *testing.T) {
	p := packOf(t, factsOf(t, map[string]string{"go.mod": "module ex.com/m\n",
		"a.go":         "package m\n\nimport \"net/http\"\n\nfunc routes() { http.HandleFunc(\"/x\", serve) }\n\nfunc serve(w http.ResponseWriter, r *http.Request) { open() }\n",
		"b_linux.go":   "package m\n\nfunc open() { println(1) }\n",
		"b_windows.go": "package m\n\nfunc open() { println(2) }\n",
	}), "/x", 4000)
	wantLines(t, partNames(p), []string{"a.go:7 serve", "a.go:5 registration", "b_linux.go:3 open", "b_windows.go:3 open"})
}

func TestPack_HashFollowsTheCode(t *testing.T) {
	hash := func(budget int, change func(map[string]string)) string {
		files := map[string]string{"other.go": "package m\n\nfunc other() {}\n"}
		for name, text := range packProject {
			files[name] = text
		}
		change(files)
		p := packOf(t, factsOf(t, files), "/x", budget)
		if len(p.Parts) == 0 || p.Whole() != (budget == 10000) {
			t.Errorf("budget %d: parts %v, left %v", budget, partNames(p), p.Left)
		}
		return p.Hash
	}
	edit := func(old, now string) func(map[string]string) {
		return func(f map[string]string) {
			if !strings.Contains(f["a.go"], old) {
				t.Fatalf("there is no %q", old)
			}
			f["a.go"] = strings.Replace(f["a.go"], old, now, 1)
		}
	}
	const tight = 170 // third is left out
	same := func(map[string]string) {}
	was := hash(10000, same)
	if was == "" || hash(tight, same) != was {
		t.Error("the hash goes by the budget")
	}
	for name, c := range map[string]struct {
		change func(map[string]string)
		same   bool
	}{
		"a called function":        {edit("mayRead(o order) bool { return true }", "mayRead(o order) bool { return false }"), false},
		"the handler":              {edit("first(o)\n", "first(o); first(o)\n"), false},
		"one that is left out":     {edit("os.Remove(o.id)", "os.RemoveAll(o.id)"), false},
		"what it stands behind":    {edit("http.Handler { return h }", "http.Handler { return nil }"), false},
		"a type":                   {edit("order struct{ id string }", "order struct{ id string; by int }"), false},
		"empty lines above":        {edit("\ntype unused", "\n\n\n\ntype unused"), true},
		"a function of nobody":     {edit("type unused struct{}", "type unused struct{ a int }"), true},
		"another file":             {func(f map[string]string) { f["other.go"] += "\nfunc more() {}\n" }, true},
		"line ends":                {func(f map[string]string) { f["a.go"] = strings.ReplaceAll(f["a.go"], "\n", "\r\n") }, true},
		"another file beside them": {func(f map[string]string) { f["new.go"] = "package m\n" }, true},
	} {
		for _, budget := range []int{10000, tight} {
			if now := hash(budget, c.change); (now == was) != c.same {
				t.Errorf("%s, budget %d: the same hash is %v", name, budget, now == was)
			}
		}
	}
}

func TestPack_KeepsTheBudget(t *testing.T) {
	var b strings.Builder
	b.WriteString("package m\n\nimport \"net/http\"\n\nfunc routes() { http.HandleFunc(\"/x\", serve) }\n\nfunc serve(w http.ResponseWriter, r *http.Request) {\n")
	for i := range 220 {
		fmt.Fprintf(&b, "\tstep%d()\n", i)
	}
	b.WriteString("}\n")
	for i := range 220 {
		fmt.Fprintf(&b, "\nfunc step%d() {\n%s}\n", i, strings.Repeat("\t// проверяем заказ и его владельца\n\tprintln(\"заказ\")\n", 1+i%9))
	}
	f := factsOf(t, map[string]string{"go.mod": "module ex.com/m\n", "a.go": b.String()})
	for _, budget := range []int{2000, 6000, 10000} {
		p := packOf(t, f, "/x", budget)
		runes := 0
		for _, part := range p.Parts {
			runes += utf8.RuneCountInString(part.File + part.Name + part.Text)
		}
		for _, l := range p.Left {
			runes += utf8.RuneCountInString(l)
		}
		if p.Tokens > budget || p.Tokens*3 < runes {
			t.Errorf("%d tokens of %d for %d characters", p.Tokens, budget, runes)
		}
		if p.Tokens < budget/2 || p.Whole() {
			t.Errorf("only %d of %d tokens are used, whole: %v", p.Tokens, budget, p.Whole())
		}
	}
}

func TestPack_CycleEnds(t *testing.T) {
	p := packOf(t, factsOf(t, map[string]string{"go.mod": "module ex.com/m\n",
		"a.go": "package m\n\nimport \"net/http\"\n\nfunc routes() { http.HandleFunc(\"/x\", serve) }\n\nfunc serve(w http.ResponseWriter, r *http.Request) { one() }\n\nfunc one() { two(); one() }\n\nfunc two() { one(); serve(nil, nil) }\n",
	}), "/x", 4000)
	wantLines(t, partNames(p), []string{"a.go:7 serve", "a.go:5 registration", "a.go:9 one", "a.go:11 two"})
	if !p.Whole() {
		t.Errorf("left %v", p.Left)
	}
}

// An inventory without what Take knows, as one read back would be.
func TestPack_InventoryMadeByHand(t *testing.T) {
	f := factsOf(t, packProject)
	e := Entry{ID: "x", Kind: "http", Name: "/x", At: Place{"a.go", 13, 13}, Func: "ex.com/m.serve"}
	p, err := Pack(f, &Inventory{Entries: []Entry{e}}, e, 10000)
	if err != nil || len(p.Parts) < 2 || p.Parts[0].Name != "serve" || p.Parts[1].Name != "registration" {
		t.Errorf("%v %v", err, partNames(p))
	}
	e.At.File, e.Func = "gone.go", ""
	if _, err := Pack(f, &Inventory{Entries: []Entry{e}}, e, 10000); err == nil {
		t.Error("an entry in a file that is not there is packed")
	}
}

// Packets do not depend on which was made first, or on several at once.
func TestPack_SeveralAtOnce(t *testing.T) {
	f := factsOf(t, packProject)
	f.Hints = []Hint{{At: Place{"a.go", 13, 13}, Kind: "a"}, {At: Place{"a.go", 33, 33}, Kind: "b"}}
	inv := take(t, f)
	if len(inv.Entries) != 1 {
		t.Fatalf("%v", entryLines(inv))
	}
	want, err := Pack(f, inv, inv.Entries[0], 4000)
	if err != nil {
		t.Fatal(err)
	}
	fresh := take(t, f)
	got := make(chan Packet)
	for range 8 {
		go func() {
			p, _ := Pack(f, fresh, fresh.Entries[0], 4000)
			got <- p
		}()
	}
	for range 8 {
		if p := <-got; !reflect.DeepEqual(p, want) {
			t.Errorf("%+v\nis not\n%+v", p, want)
		}
	}
}

// Many entries of one project cost what they send, not the project each.
func TestPack_TimeGoesByTheEntries(t *testing.T) {
	best := func(n int) time.Duration {
		var b strings.Builder
		b.WriteString("package a\nimport \"net/http\"\n")
		f := Facts{}
		for i := range n {
			fmt.Fprintf(&b, "func r%d() { http.HandleFunc(\"/%d\", h%d) }\nfunc h%d(w http.ResponseWriter, r *http.Request) { password := \"\" }\n", i, i, i, i)
			for j, name := range []string{"r", "h"} {
				name += fmt.Sprint(i)
				f.Symbols = append(f.Symbols, ckg.SymbolSpan{FQN: "a." + name, Name: name, Kind: "func", File: "a.go", Language: "go", Line: 3 + 2*i + j, EndLine: 3 + 2*i + j})
			}
		}
		f.Files = []File{{Path: "a.go", Language: "go", Text: b.String()}}
		least := time.Hour
		for range 3 {
			inv := take(t, f)
			if len(inv.Entries) != n {
				t.Fatalf("%d entries", len(inv.Entries))
			}
			start := time.Now()
			for _, e := range inv.Entries {
				if _, err := Pack(f, inv, e, 2000); err != nil {
					t.Fatal(err)
				}
			}
			least = min(least, time.Since(start))
		}
		return least
	}
	once, four := best(200), best(800)
	t.Logf("%v, four times the entries %v", once, four)
	if four > 9*once+50*time.Millisecond {
		t.Errorf("%v for 200 entries, %v for 800", once, four)
	}
}

// Whatever the text and wherever the graph says a function is, nothing
// panics, and the budget holds.
func FuzzTakeAndPack(f *testing.F) {
	f.Add(goProject["web/web.go"], true, 3, 9)
	f.Add(goProject["cli/cli.go"], true, 5, 12)
	f.Add(goProject["rpc/rpc.go"], true, 1, 40)
	f.Add("import { a } from './a'\nconst app = express()\napp.use('/a', a)\napp.get(`/${a}`, w(a), (req) => { a.b() })\nexport { GET } from './b'\n", false, 2, 4)
	f.Add("onMessage(m => { switch (m.type) { case 'x': case y: a() } })\nx.onmessage = b.bind(this)\nmodule.exports = { a, b: c, [d]: e }\n", false, 1, 1)
	f.Fuzz(func(t *testing.T, text string, isGo bool, line, end int) {
		file := File{Path: "app/a/route.ts", Language: "typescript", Text: text}
		if isGo {
			file.Path, file.Language = "a/a.go", "go"
		}
		facts := Facts{Files: []File{file}, Hints: []Hint{{At: Place{file.Path, line, end}, Kind: "x"}},
			Symbols: []ckg.SymbolSpan{{FQN: "a.f", Name: "f", Kind: "func", File: file.Path, Language: file.Language, Line: line, EndLine: end}},
			Calls:   []ckg.CallLink{{From: "a.f", FromFile: file.Path, To: "f", Relation: "calls"}}}
		inv := take(t, facts)
		ModelCalls(file)
		for _, e := range inv.Entries {
			for _, budget := range []int{50, 5000} {
				p, err := Pack(facts, inv, e, budget)
				if err != nil {
					t.Fatal(err)
				}
				if p.Tokens > budget {
					t.Errorf("%d tokens of %d", p.Tokens, budget)
				}
			}
		}
	})
}
