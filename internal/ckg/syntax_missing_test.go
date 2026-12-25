package ckg

import (
	"context"
	"strings"
	"testing"
)

// findSyntaxProblemNode looked for a node whose type is "MISSING". tree-sitter
// does not name nodes that way: a missing token is flagged on the node
// (IsMissing) and its type is the token that should have been there — "}" for
// an unclosed brace. So the whole MISSING branch was dead, and the gate passed
// every file whose only fault was something left out.
//
// An unclosed brace is the most ordinary way a generated edit breaks a file,
// and it went through.
func TestValidateSyntax_CatchesAMissingToken(t *testing.T) {
	broken := "package main\n\nfunc Add(a, b int) int {\n\treturn a + b\n"
	err := ValidateSyntax("mathx.go", []byte(broken))
	if err == nil {
		t.Fatal("a Go file with an unclosed brace must be rejected")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "syntax") {
		t.Errorf("the error must say what is wrong, got: %v", err)
	}
}

func TestValidateSyntax_CatchesGarbage(t *testing.T) {
	if err := ValidateSyntax("x.go", []byte("}}} not code {{{\n")); err == nil {
		t.Error("an ERROR node must still be rejected")
	}
}

// The gate must not invent problems: these all parse.
func TestValidateSyntax_AcceptsWhatParses(t *testing.T) {
	cases := map[string]string{
		"plain function": "package main\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n",
		"generics":       "package main\n\nfunc Map[T any, U any](in []T, f func(T) U) []U {\n\tvar out []U\n\tfor _, v := range in {\n\t\tout = append(out, f(v))\n\t}\n\treturn out\n}\n",
		"comment only":   "// just a note\n",
		"empty":          "",
	}
	for name, src := range cases {
		if err := ValidateSyntax("x.go", []byte(src)); err != nil {
			t.Errorf("%s must parse: %v", name, err)
		}
	}
}

// A file whose extension has no grammar is none of the gate's business.
func TestValidateSyntax_SkipsWhatItCannotParse(t *testing.T) {
	if err := ValidateSyntax("notes.txt", []byte("}}} whatever {{{")); err != nil {
		t.Errorf("a text file must pass: %v", err)
	}
}

// What the language has and the grammar has not is no error of the file's.
func TestValidateSyntax_FormsOlderGrammarsLack(t *testing.T) {
	for _, src := range []string{
		"export import k = require(\"./x\")\nexport const a = 1\n",
		"export import type k = require('./x');\n(a)\n",
		"export * from './x' with { type: 'json' }\n",
		"import a from './x.json' assert { type: 'json' }\n",
	} {
		if err := ValidateSyntax("a.ts", []byte(src)); err != nil {
			t.Errorf("%s: %v", src, err)
		}
		if err := ValidateSyntax("a.ts", []byte(src+"function f() {\n")); err == nil {
			t.Errorf("%s: an unclosed brace after it went through", src)
		}
	}
	for file, src := range map[string]string{
		"a.js": "export import k = require('./x')\n", "a.ts": "export import = require('./x')\n", "b.ts": "export * from './x' with { type: }\n", "c.ts": "import a from './x' where { a: 'b' }\n",
		"h.tsx": "const a = <p>from 'x' with { a: 'b' }</p>\n", "h.js": "import b from './b' with { a: 'b' }\nconst a = <p>import 'x' with { a: 'b' }</p>\n",
		"d.ts": "import a from './x' with { !! }\n", "e.ts": "import a from './x' with { a: 'b' c: 'd' }\n", "f.ts": "export * from './x' with { , }\n", "g.ts": "export import k = require(\n",
	} {
		if err := ValidateSyntax(file, []byte(src)); err == nil {
			t.Errorf("%s went through", src)
		}
	}
}

func TestParseTree_TakesWhatTheGrammarLacks(t *testing.T) {
	const forms = "export import k = require('./x')\nexport * from './x' with { type: 'json' }\n"
	for file, sound := range map[string]bool{"a.ts": true, "a.tsx": true, "A.MTS": true, "a.cts": true, "a.mjs": false} {
		tree, err := ParseTree(context.Background(), file, []byte(forms))
		if err != nil {
			t.Fatal(err)
		}
		if root := tree.RootNode(); root.HasError() == sound || int(root.EndByte()) != len(forms) {
			t.Errorf("%s: %s", file, root)
		}
		tree.Close()
	}
	if _, err := ParseTree(context.Background(), "a.txt", nil); err == nil {
		t.Error("a.txt was parsed")
	}
	gone, stop := context.WithCancel(context.Background())
	stop()
	if _, err := ParseTree(gone, "a.ts", []byte(strings.Repeat(forms, 1000))); err == nil {
		t.Error("parsed after the end")
	}
}

func TestValidateEdit_OnlyWhatTheEditBroke(t *testing.T) {
	const before = "package a\n\nfunc A() {\n\tx := := 1\n}\n\nfunc B() {}\n"
	for name, c := range map[string]struct {
		file, before, after string
		refused             int // the line, or 0
	}{
		"the error stays":            {"a.go", before, strings.Replace(before, "B() {}", "B() { A() }", 1), 0},
		"and moves":                  {"a.go", before, strings.Replace(before, "package a\n", "package a\n\nvar v = 1\n", 1), 0},
		"it is mended":               {"a.go", before, strings.Replace(before, ":= :=", ":=", 1), 0},
		"another one comes":          {"a.go", before, strings.Replace(before, "B() {}", "B() { y := := 2 }", 1), 7},
		"the same one comes again":   {"a.go", before, before + "\nfunc C() {\n\tx := := 1\n}\n", 10},
		"a sound file is broken":     {"a.go", "package a\n", "package a\n\nfunc A() {\n", 3},
		"a new file is broken":       {"a.go", "", "package a\n\nfunc A() {\n", 3},
		"broken from top to bottom":  {"a.js", "}}} (((\nlet a = 1\n", "}}} (((\nlet a = 2\n", 0},
		"mended, and made elsewhere": {"a.go", before, strings.NewReplacer(":= :=", ":=", "B() {}", "B() { y := := 2 }").Replace(before), 7},
		"mended, and made above":     {"a.go", before, strings.NewReplacer(":= :=", ":=", "package a\n", "package a\n\nfunc C() { y := := 2 }\n").Replace(before), 3},
		"its line is edited":         {"a.go", before, strings.Replace(before, ":= 1", ":= 2", 1), 0},
		"and then another error too": {"a.js", "}}} (((\nlet a = 1\n", "}}} (((\nlet a = 1\n}}} [[[\n", 3},
	} {
		err := ValidateEdit(c.file, []byte(c.before), []byte(c.after))
		if (err != nil) != (c.refused > 0) {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil && !strings.Contains(err.Error(), "line") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
