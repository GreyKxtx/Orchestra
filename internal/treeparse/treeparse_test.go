package treeparse

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	sitter "github.com/smacker/go-tree-sitter"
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
)

var languages = map[string]*sitter.Language{
	"bash": bash.GetLanguage(), "c": c.GetLanguage(), "cpp": cpp.GetLanguage(), "csharp": csharp.GetLanguage(),
	"css": css.GetLanguage(), "elixir": elixir.GetLanguage(), "go": golang.GetLanguage(), "html": html.GetLanguage(),
	"java": java.GetLanguage(), "js": javascript.GetLanguage(), "kotlin": kotlin.GetLanguage(), "php": php.GetLanguage(),
	"python": python.GetLanguage(), "ruby": ruby.GetLanguage(), "rust": rust.GetLanguage(), "scala": scala.GetLanguage(),
	"swift": swift.GetLanguage(), "tsx": tsx.GetLanguage(), "ts": typescript.GetLanguage(),
}

// inOwnProcess runs the calling test in a process of its own, since what these
// tests look for ends the process it happens in. It reports true in the parent.
func inOwnProcess(t *testing.T) bool {
	t.Helper()
	const mark = "TREEPARSE_TEST_CHILD"
	if os.Getenv(mark) == t.Name() {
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

// Whatever the shape and the language, the answer is a tree or a refusal.
func TestParse_DeepTextIsAnswered(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	shapes := [][3]string{
		{"(", "1", ")"}, {"[", "1", "]"}, {"{", "", "}"}, {"{a:", "1", "}"}, {"a:{", "", "}"}, {"f(", "1", ")"},
		{"a<", "b", ">"}, {"a<b,", "b", ">"}, {"<a>", "x", "</a>"}, {"<a>{", "x", "}</a>"}, {"`${", "x", "}`"},
		{"!", "x", ""}, {"- ", "x", ""}, {"a=>", "a", ""}, {"a=", "a", ""}, {"a?b:", "c", ""}, {"a+", "a", ""}, {"", "a", ".b()"},
		{"if(a){}else ", "{}", ""}, {"\nif(a){", "", "}"}, {"$(", "x", ")"}, {"\"$(echo ", "x", ")\""}, {"\"${", "x", "}\""},
		{"f\"{", "x", "}\""}, {"\"#{", "x", "}\""}, {"\"\\(", "x", ")\""}, {"fn($a)=>", "1", ""}, {"a->", "b", ""}, {"a{", "", "}"},
	}
	const n = 20_000
	for name, lang := range languages {
		for _, s := range shapes {
			for _, src := range [][]byte{nested(s[0], s[1], s[2], n), nested(s[0], "", "", n)} {
				if name == "php" {
					src = append([]byte("<?php "), src...)
				}
				start := time.Now()
				tree, err := parse(context.Background(), lang, src, 30*time.Millisecond)
				if err == nil {
					tree.Close()
				} else if !Refused(err) {
					t.Errorf("%s %q: %v", name, s[0], err)
				}
				if took := time.Since(start); took > 5*time.Second {
					t.Errorf("%s %q took %v", name, s[0], took)
				}
			}
		}
	}
}

// Nesting by indentation has no bracket to count.
func TestParse_DeepIndentationIsAnswered(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	var b strings.Builder
	for i := range 1500 {
		b.WriteString(strings.Repeat(" ", i) + "if a:\n")
	}
	b.WriteString(strings.Repeat(" ", 1500) + "x\n")
	for _, lang := range []string{"python", "scala", "css"} {
		tree, err := parse(context.Background(), languages[lang], []byte(b.String()), 500*time.Millisecond)
		if err == nil {
			tree.Close()
		} else if !Refused(err) {
			t.Errorf("%s: %v", lang, err)
		}
	}
}

// The thread's stack holds by itself what the look at the text keeps away
// from it: the look may be fooled, the stack is sized for every text.
func TestStack_HoldsWithoutTheLook(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for _, tc := range []struct {
		lang, unit string
		times      int
	}{{"ts", "{a:", 170_000}, {"js", "a:{", 170_000}, {"php", "$(", 60_000}} {
		src := nested(tc.unit, "", "", tc.times)
		if tc.lang == "php" {
			src = append([]byte("<?php "), src...)
		}
		if err := look(languages[tc.lang], src); !errors.Is(err, ErrTooDeep) {
			t.Fatalf("the look let %s %q through: %v", tc.lang, tc.unit, err)
		}
		var err error
		if serr := onStack(stackFor(len(src)), func() {
			var tree *sitter.Tree
			if tree, err = run(context.Background(), languages[tc.lang], src, time.Minute); err == nil {
				tree.Close()
			}
		}); serr != nil {
			t.Fatal(serr)
		}
		if err != nil && !Refused(err) {
			t.Errorf("%s %q: %v", tc.lang, tc.unit, err)
		}
	}
}

// An interrupted parser holds a stack as deep as it got; letting go of that
// recurses too, and has to happen on the large stack.
func TestStack_HoldsAnInterruptedParse(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	src := []byte(strings.Repeat("{a:", 170_000))
	for _, limit := range []time.Duration{20 * time.Millisecond, 100 * time.Millisecond, 300 * time.Millisecond} {
		var err error
		if serr := onStack(stackFor(len(src)), func() {
			var tree *sitter.Tree
			if tree, err = run(context.Background(), languages["ts"], src, limit); err == nil {
				tree.Close()
			}
		}); serr != nil {
			t.Fatal(serr)
		}
		if err != nil && !errors.Is(err, ErrTooSlow) {
			t.Error(err)
		}
	}
}

// slowSource keeps a parser busy for seconds without being deep.
func slowSource() []byte { return []byte(strings.Repeat("a = b + f(c, 1);\n", 200_000)) }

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
	if !errors.Is(err, ErrTooSlow) || !Refused(err) {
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

func TestParse_BoundsTheTree(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for n, want := range map[int]error{2_000: nil, 20_000: ErrTooDeep} {
		tree, err := Parse(context.Background(), languages["js"], nested("a+", "a", "", n))
		if !errors.Is(err, want) {
			t.Errorf("a sum of %d terms: %v", n, err)
		}
		if tree != nil {
			tree.Close()
		}
	}
}

func TestLook(t *testing.T) {
	js := languages["js"]
	for _, tc := range []struct {
		name string
		src  []byte
		deep bool
	}{
		{"at the bound", nested("[", "", "]", MaxNesting), false},
		{"past the bound", nested("[", "", "]", MaxNesting+1), true},
		{"side by side", nested("[{()}],", "", "", 50_000), false},
		{"stray openers within blocks", nested("{ /* :( */ }\n", "", "", 5_000), false},
		{"comparisons", nested("if (a<b) c();\n", "", "", 5_000), false},
		{"loops", nested("for(i=0;i<n;i++)", "x", ";", 1), false},
		{"a table of arrows", nested("'a' => 1,\n", "", "", 5_000), false},
		{"arrow functions", nested("const f = a => a;\n", "", "", 5_000), false},
		{"a chain of arrows", nested("a=>", "a", "", maxChain+1), true},
		{"a chain of arrows with brackets", nested("fn($a)=>", "1", "", maxChain+1), true},
		{"a chain of type arguments", nested("a<b,", "b", "", maxChain+1), true},
	} {
		if err := look(js, tc.src); errors.Is(err, ErrTooDeep) != tc.deep || err != nil && !tc.deep {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

func TestLook_KotlinStrings(t *testing.T) {
	kt := languages["kotlin"]
	for _, tc := range []struct {
		name string
		src  []byte
		deep bool
	}{
		{"side by side", nested("val a = \"${b} ${c.d}\" // it's \"$\n", "", "", 3_000), false},
		{"some with strings in them", nested("val a = \"${b(\"c\")}\"\n", "", "", 900), false},
		{"triple", nested("val a = \"\"\"a \"${b}\" \"\"\"\n", "", "", 3_000), false},
		{"inside each other", nested("\"${", "", "", 1100), true},
		{"a bracket in a string", nested("\"${\"}\"+", "", "", 1100), true},
		{"a bracket in a comment", nested("\"${/*}*/", "", "", 1100), true},
	} {
		if err := look(kt, tc.src); errors.Is(err, ErrTooDeep) != tc.deep || err != nil && !tc.deep {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// The Kotlin scanner ends the process by itself, whatever the stack: no
// mixture of quotes, templates and comments may get there.
func TestParse_KotlinStringsOfAnyMixture(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	tokens := []string{`"`, `"`, `"""`, "${", "${", "}", "{", `\`, `'`, "//", "/*", "*/", "\n", "a", "+", "$", "(", ")", "if ", "${is}", "${a}"}
	r := rand.New(rand.NewSource(1))
	for range 600 {
		unit := []string{`"${`, `"${a}`, `"${}`, `"${if}`, `"${a.b}"`}[r.Intn(5)]
		for range r.Intn(6) {
			unit += tokens[r.Intn(len(tokens))]
		}
		src := []byte(strings.Repeat(unit, 1200))
		tree, err := parse(context.Background(), languages["kotlin"], src, 100*time.Millisecond)
		if err == nil {
			tree.Close()
		} else if !Refused(err) {
			t.Errorf("%q: %v", unit, err)
		}
	}
}
