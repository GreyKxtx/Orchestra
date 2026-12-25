package treeparse

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/smacker/go-tree-sitter/bash"
	"github.com/smacker/go-tree-sitter/c"
	"github.com/smacker/go-tree-sitter/cpp"
	"github.com/smacker/go-tree-sitter/csharp"
	"github.com/smacker/go-tree-sitter/css"
	"github.com/smacker/go-tree-sitter/elixir"
	"github.com/smacker/go-tree-sitter/golang"
	"github.com/smacker/go-tree-sitter/html"
	"github.com/smacker/go-tree-sitter/java"
	"github.com/smacker/go-tree-sitter/javascript"
	"github.com/smacker/go-tree-sitter/kotlin"
	"github.com/smacker/go-tree-sitter/php"
	"github.com/smacker/go-tree-sitter/python"
	"github.com/smacker/go-tree-sitter/ruby"
	"github.com/smacker/go-tree-sitter/rust"
	"github.com/smacker/go-tree-sitter/scala"
	"github.com/smacker/go-tree-sitter/swift"
	"github.com/smacker/go-tree-sitter/typescript/tsx"
	"github.com/smacker/go-tree-sitter/typescript/typescript"

	"github.com/orchestra/orchestra/internal/treeparse/sitter"
)

var languages = map[string]*sitter.Language{
	"bash": sitter.Grammar(bash.GetLanguage()), "c": sitter.Grammar(c.GetLanguage()), "cpp": sitter.Grammar(cpp.GetLanguage()), "csharp": sitter.Grammar(csharp.GetLanguage()),
	"css": sitter.Grammar(css.GetLanguage()), "elixir": sitter.Grammar(elixir.GetLanguage()), "go": sitter.Grammar(golang.GetLanguage()), "html": sitter.Grammar(html.GetLanguage()),
	"java": sitter.Grammar(java.GetLanguage()), "js": sitter.Grammar(javascript.GetLanguage()), "kotlin": sitter.Grammar(kotlin.GetLanguage()), "php": sitter.Grammar(php.GetLanguage()),
	"python": sitter.Grammar(python.GetLanguage()), "ruby": sitter.Grammar(ruby.GetLanguage()), "rust": sitter.Grammar(rust.GetLanguage()), "scala": sitter.Grammar(scala.GetLanguage()),
	"swift": sitter.Grammar(swift.GetLanguage()), "tsx": sitter.Grammar(tsx.GetLanguage()), "ts": sitter.Grammar(typescript.GetLanguage()),
}

// inOwnProcess runs the calling test in a process of its own, with a bound on
// its memory and its time. It reports true in the parent.
func inOwnProcess(t *testing.T) bool {
	t.Helper()
	const mark = "TREEPARSE_TEST_CHILD"
	if os.Getenv(mark) == t.Name() {
		if err := limitMemory(2 << 30); err != nil {
			t.Fatal(err)
		}
		return false
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.timeout=5m")
	cmd.Env = append(os.Environ(), mark+"="+t.Name())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the process ended with %v:\n%.1500s", err, out)
	}
	return true
}

// nested is n times open, inner, n times end.
func nested(open, inner, end string, n int) []byte {
	return []byte(strings.Repeat(open, n) + inner + strings.Repeat(end, n))
}

func TestParse_OrdinaryCode(t *testing.T) {
	for lang, src := range map[string]string{
		"go":     "package p\n\nfunc F() int { return 1 }\n",
		"ts":     "const f = (a: Map<string, number>) => a.size;\n",
		"kotlin": "fun f(a: String) = \"${a} ${\"${a}\"}\"\n",
		"python": "def f():\n    return 1\n",
	} {
		tree, err := Parse(context.Background(), languages[lang], []byte(src))
		if err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		if tree.RootNode().HasError() || int(tree.RootNode().EndByte()) != len(src) {
			t.Errorf("%s: %s", lang, tree.RootNode())
		}
		tree.Close()
	}
	tree, err := Parse(context.Background(), languages["go"], nil)
	if err != nil {
		t.Fatalf("empty text: %v", err)
	}
	tree.Close()
	if _, err := Parse(context.Background(), nil, []byte("x")); err == nil {
		t.Error("no language, no error")
	}
}

// answered parses src and says how that went; anything but a tree or a refusal
// is a mistake, and so is an answer that takes long.
func answered(t *testing.T, what, lang string, src []byte, limit time.Duration) error {
	t.Helper()
	if lang == "php" {
		src = append([]byte("<?php "), src...)
	}
	start := time.Now()
	tree, err := parse(context.Background(), languages[lang], src, limit)
	if err == nil {
		tree.Close()
	} else if !Refused(err) {
		t.Errorf("%s %s: %v", lang, what, err)
	}
	if took := time.Since(start); took > limit+5*time.Second {
		t.Errorf("%s %s took %v", lang, what, took)
	}
	return err
}

// Whatever the shape and the language, the answer is a tree or a refusal.
func TestParse_EveryShapeIsAnswered(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	shapes := [][3]string{
		{"(", "1", ")"}, {"[", "1", "]"}, {"{", "", "}"}, {"{a:", "1", "}"}, {"a:{", "", "}"}, {"f(", "1", ")"},
		{"a<", "b", ">"}, {"a<b,", "b", ">"}, {"<a>", "x", "</a>"}, {"<a>{", "x", "}</a>"}, {"`${", "x", "}`"},
		{"!", "x", ""}, {"- ", "x", ""}, {"a=>", "a", ""}, {"a=>;", "", ""}, {"a=", "a", ""}, {"a?b:", "c", ""}, {"a+", "a", ""},
		{"", "a", ".b()"}, {"\nif(a){", "", "}"}, {"if(a){}else ", "{}", ""}, {"$(", "x", ")"}, {"\"$(echo ", "x", ")\""},
		{"\"${", "x", "}\""}, {"f\"{", "x", "}\""}, {"\"#{", "x", "}\""}, {"\"\\(", "x", ")\""}, {"fn($a)=>", "1", ""},
		{"a->", "b", ""}, {"a{", "", "}"}, {"let =)<a>~", "", ""}, {"=*$var [", "", ""}, {"<<A", "\n", "A\n"},
	}
	const n = 20_000
	for name := range languages {
		for _, s := range shapes {
			answered(t, strconv.Quote(s[0]), name, nested(s[0], s[1], s[2], n), 15*time.Millisecond)
			answered(t, strconv.Quote(s[0])+" not ended", name, nested(s[0], "", "", n), 15*time.Millisecond)
		}
	}
}

// The parser keeps count of the readings it holds, and gives a text up over
// them long before its time is over.
func TestParse_BoundsTheReadings(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for _, tc := range []struct {
		lang, unit string
		times      int
	}{
		{"csharp", "let =)<a>~", 3_000}, {"csharp", "let =)<a>~", 50_000},
		{"java", "a=>", 6_000}, {"java", "a=>;", 20_000}, {"ts", "a<b,", 20_000}, {"rust", "=*$var [", 600},
	} {
		err := answered(t, strconv.Quote(tc.unit), tc.lang, nested(tc.unit, "", "", tc.times), timeLimit)
		if !errors.Is(err, ErrTooComplex) || !Settled(err) {
			t.Errorf("%s %q × %d: %v", tc.lang, tc.unit, tc.times, err)
		}
	}
	// The next text has nothing of it.
	if err := answered(t, "a class", "java", []byte("class A {}\n"), timeLimit); err != nil {
		t.Error(err)
	}
}

// What a parse may do is counted too, so a text that would take minutes is
// refused for good and not for its time.
func TestParse_BoundsTheWork(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for _, tc := range []struct {
		name, lang, unit string
		times            int
		refused          bool
	}{
		{"quotes", "js", "\"", 60_000, true},
		// Scala's scanner asks for the column of each token, which reads the line again.
		{"a long line", "scala", "a ", 50_000, true},
		{"a line of 10 KB", "scala", "a ", 5_000, false},
		// The same characters read over and over for one token after another.
		{"open comments", "kotlin", "/*", 150_000, true},
		{"open comments", "swift", "/*", 150_000, true},
	} {
		err := answered(t, tc.name, tc.lang, []byte(strings.Repeat(tc.unit, tc.times)), 2*time.Minute)
		if errors.Is(err, ErrTooComplex) != tc.refused || err != nil && !tc.refused {
			t.Errorf("%s: got %v", tc.name, err)
		}
	}
}

// Letting go of what a parser holds takes no stack, whether the parse came to
// its end or was interrupted.
func TestParse_LongestChains(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for _, tc := range []struct{ lang, unit string }{{"ts", "{a:"}, {"js", "a:{"}, {"php", "$("}, {"ts", "{a:/*}*/"}, {"js", "{a:/*}*/"}} {
		src := nested(tc.unit, "", "", (MaxSize-10)/len(tc.unit))
		for _, limit := range []time.Duration{20 * time.Millisecond, 300 * time.Millisecond, timeLimit} {
			answered(t, strconv.Quote(tc.unit), tc.lang, src, limit)
		}
	}
}

func TestParse_DeepIndentationIsAnswered(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	var b strings.Builder
	for i := range 1300 {
		b.WriteString(strings.Repeat(" ", i) + "if a:\n")
	}
	b.WriteString(strings.Repeat(" ", 1300) + "x\n")
	for _, lang := range []string{"python", "scala", "css"} {
		answered(t, "indentation", lang, []byte(b.String()), 500*time.Millisecond)
	}
}

// Long and flat is ordinary, whatever signs the lines are made of.
func TestParse_FlatFilesAreRead(t *testing.T) {
	const n = 3_000
	for _, tc := range []struct{ name, lang, first, line, last string }{
		{"methods with a result type", "python", "class A:\n", "    def f(self) -> int:\n        return 1\n", ""},
		{"a match", "scala", "object A { def f(x: Int) = x match {\n", "  case 1 => \"a\"\n", "} }\n"},
		{"a when", "kotlin", "fun f(x: Int) = when (x) {\n", "  1 -> \"a\"\n", "  else -> \"b\"\n}\n"},
		{"templates", "kotlin", "", "val a = \"${b(\"c\")} ${d}\"\n", ""},
		{"comments", "html", "<p>\n", "<!-- a -->\n", "</p>\n"},
		{"colour codes", "bash", "", "echo \"\\033[1m\"\n", ""},
		{"colour codes", "python", "", "a = \"\\033[1m\"\n", ""},
		{"colour codes in a template", "js", "const a = `", "\\u001b[1m x\n", "`;\n"},
		{"a table of arrows", "php", "$a = [\n", "'a' => 1,\n", "];\n"},
		{"arrow functions", "ts", "", "const f = (a: Map<string, number>) => a;\n", ""},
		{"comparisons", "java", "class A { void f() {\n", "if (a<b) c();\n", "} }\n"},
		{"heredocs", "ruby", "", "a = <<~TEXT\n  b #{c}\nTEXT\n", ""},
		{"a sum", "js", "a = 'b'", "\n + 'c'", ";\n"},
	} {
		src := tc.first + strings.Repeat(tc.line, n) + tc.last
		if err := answered(t, tc.name, tc.lang, []byte(src), timeLimit); err != nil {
			t.Errorf("%s %s: %v", tc.lang, tc.name, err)
		}
	}
}

// Words that end a heredoc, of every length.
func TestParse_RubyHeredocWords(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	doc := func(open, word, end string) string { return "x = " + open + word + end + "\n  text\n" + word + "\n" }
	for _, tc := range []struct {
		name, src string
		refused   bool
	}{
		{"255 letters", doc("<<", strings.Repeat("A", 255), ""), false},
		{"256 letters", doc("<<", strings.Repeat("A", 256), ""), true},
		{"700 letters", doc("<<~", strings.Repeat("A", 700), ""), true},
		{"255 letters of two bytes", doc("<<~", strings.Repeat("Ж", 255), ""), false},
		{"256 in quotes", doc("<<~'", strings.Repeat("a b ", 64), "'"), true},
		{"the second of two", "f(<<A, <<" + strings.Repeat("B", 300) + ")\n1\nA\n2\n" + strings.Repeat("B", 300) + "\n", true},
		{"many at once", "f(" + strings.Repeat("<<"+strings.Repeat("C", 60)+", ", 30) + "1)\n", false},
	} {
		err := answered(t, tc.name, "ruby", []byte(tc.src), timeLimit)
		if errors.Is(err, ErrTooComplex) != tc.refused || err != nil && !tc.refused {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	for n := range 1100 {
		answered(t, "a word", "ruby", []byte(doc("<<", strings.Repeat("A", n+1), "")), timeLimit)
	}
}

func TestParse_BashHeredocWords(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for n := 980; n < 1060; n++ {
		word := strings.Repeat("A", n)
		answered(t, "a word", "bash", []byte("cat <<"+word+"\ntext\n"+word+"\n"), timeLimit)
	}
}

func TestParse_KotlinStrings(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for n, refused := range map[int]bool{500: false, 1023: false, 1024: true, 5_000: true} {
		err := answered(t, "strings", "kotlin", nested("\"${", "", "", n), timeLimit)
		if errors.Is(err, ErrTooComplex) != refused {
			t.Errorf("%d open strings: %v", n, err)
		}
	}
	tokens := []string{`"`, `"`, `"""`, "${", "${", "}", "{", `\`, `'`, "//", "/*", "*/", "\n", "a", "+", "$", "(", ")", "if ", "${is}", "${a}"}
	r := rand.New(rand.NewSource(1))
	for range 200 {
		unit := []string{`"${`, `"${a}`, `"${}`, `"${if}`, `"${a.b}"`}[r.Intn(5)]
		for range r.Intn(6) {
			unit += tokens[r.Intn(len(tokens))]
		}
		answered(t, strconv.Quote(unit), "kotlin", []byte(strings.Repeat(unit, 1200)), 100*time.Millisecond)
	}
}

// slowSource keeps a parser busy for a while without being deep.
func slowSource() []byte { return []byte(strings.Repeat("a = b + f(c, 1);\n", MaxSize/17)) }

func TestParse_EndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	if _, err := Parse(ctx, languages["ts"], slowSource()); !errors.Is(err, context.Canceled) || Refused(err) {
		t.Errorf("canceled on the way: %v", err)
	}
	if _, err := Parse(ctx, languages["ts"], []byte("a")); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled before: %v", err)
	}
}

func TestParse_EndsAfterItsTime(t *testing.T) {
	_, err := parse(context.Background(), languages["ts"], slowSource(), 50*time.Millisecond)
	if !errors.Is(err, ErrTooSlow) || !Refused(err) || Settled(err) {
		t.Fatalf("got %v", err)
	}
	// The next text has nothing of the interrupted one.
	tree, err := Parse(context.Background(), languages["ts"], []byte("let a = 1;"))
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	if got := tree.RootNode().String(); got != "(program (lexical_declaration (variable_declarator name: (identifier) value: (number))))" {
		t.Errorf("got %s", got)
	}
}

func TestParse_BoundsTheText(t *testing.T) {
	src := make([]byte, MaxSize+1)
	for i := range src {
		src[i] = '\n'
	}
	if _, err := Parse(context.Background(), languages["go"], src); !errors.Is(err, ErrTooLarge) || !Settled(err) {
		t.Errorf("a byte too many: %v", err)
	}
	if err := answered(t, "the longest", "go", src[:MaxSize], timeLimit); err != nil {
		t.Error(err)
	}
}

func TestParse_BoundsTheTree(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for n, want := range map[int]error{2_000: nil, 20_000: ErrTooDeep} {
		tree, err := Parse(context.Background(), languages["js"], nested("a+", "a", "", n))
		if !errors.Is(err, want) || want != nil && !Settled(err) {
			t.Errorf("a sum of %d terms: %v", n, err)
		}
		if tree != nil {
			tree.Close()
		}
	}
}

// With every place taken a parse waits; its context ends that too, and the
// wait is not taken from its time.
func TestParse_WaitsForAPlace(t *testing.T) {
	for range maxParallel {
		parsing <- struct{}{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := Parse(ctx, languages["go"], []byte("package p\n")); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("no place and no time: %v", err)
	}
	time.AfterFunc(300*time.Millisecond, func() {
		for range maxParallel {
			<-parsing
		}
	})
	tree, err := parse(context.Background(), languages["go"], []byte("package p\n"), 200*time.Millisecond)
	if err != nil {
		t.Fatalf("after a wait: %v", err)
	}
	tree.Close()
	if len(parsing) != 0 {
		t.Errorf("%d places not given back", len(parsing))
	}
}

// A place is held for as long as the tree is, and of the large texts there is
// one tree at a time, whatever the number of places.
func TestParse_ALargeTextHasItsPlaceUntilItsTreeIsClosed(t *testing.T) {
	large := []byte("package p\n" + strings.Repeat("var _ = 1\n", largeText/10))
	tree, err := Parse(context.Background(), languages["go"], large)
	if err != nil {
		t.Fatal(err)
	}
	try := func(src []byte) error {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		tree, err := Parse(ctx, languages["go"], src)
		if err == nil {
			tree.Close()
		}
		return err
	}
	if len(parsing) != 1 {
		t.Errorf("%d places are held", len(parsing))
	}
	if err := try(large); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a second large text: %v", err)
	}
	if err := try(large[:largeText]); err != nil {
		t.Errorf("a text that is not large: %v", err)
	}
	tree.Close()
	tree.Close() // gives one place back, not two
	if err := try(large); err != nil {
		t.Errorf("after the first: %v", err)
	}
	// One that ends without a tree gives its place back too.
	if _, err := parse(context.Background(), languages["go"], large, time.Microsecond); !errors.Is(err, ErrTooSlow) {
		t.Errorf("no time: %v", err)
	}
	if len(parsing) != 0 || len(parsingLarge) != 0 {
		t.Errorf("places not given back: %d, %d", len(parsing), len(parsingLarge))
	}
}
