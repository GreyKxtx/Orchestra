package checks

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// sourceProblems is what is wrong with the source of a check by the way it
// goes through files: with a walk of its own it cannot be stopped.
func sourceProblems(name string, src []byte) (problems []string) {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, name, src, 0)
	if err != nil {
		return []string{err.Error()}
	}
	packages := map[string]string{} // by the name the file calls it
	for _, i := range file.Imports {
		of, _ := strconv.Unquote(i.Path.Value)
		called := map[string]string{"go/ast": "ast", "github.com/smacker/go-tree-sitter": "sitter"}[of]
		if i.Name != nil {
			called = i.Name.Name
		}
		packages[called] = of
	}
	say := func(at token.Pos, what string) {
		problems = append(problems, fmt.Sprintf("%s:%d: %s", name, set.Position(at).Line, what))
	}
	const instead = ": File.Walk and File.Inspect can be stopped, this cannot"
	trees, stops := map[string]token.Pos{}, false
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if f, ok := call.Fun.(*ast.Ident); ok && f.Name == "recover" {
			say(call.Pos(), "recover takes the panic a check is stopped with for its own")
		}
		f, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		of := ""
		if x, ok := f.X.(*ast.Ident); ok {
			of = packages[x.Name]
		}
		switch what := f.Sel.Name; {
		case of == "go/ast":
			if what == "Inspect" || what == "Walk" || strings.HasPrefix(what, "Preorder") {
				say(call.Pos(), "ast."+what+instead)
			}
		case strings.HasSuffix(of, "/go-tree-sitter"):
			if what == "NewTreeCursor" || strings.HasPrefix(what, "NewIterator") || strings.HasPrefix(what, "NewNamedIterator") {
				say(call.Pos(), "sitter."+what+instead)
			}
		case (what == "Child" || what == "NamedChild") && len(call.Args) == 1:
			if _, one := call.Args[0].(*ast.BasicLit); !one {
				say(call.Pos(), what+"(i)"+instead)
			}
		case (what == "Go" || what == "Tree") && len(call.Args) == 0:
			trees[what] = call.Pos()
		case what == "Walk" || what == "Inspect" || what == "Checkpoint":
			stops = true
		}
		return true
	})
	for _, what := range slices.Sorted(maps.Keys(trees)) {
		if !stops {
			say(trees[what], "f."+what+" and no Walk, Inspect or Checkpoint in the file: it cannot be stopped")
		}
	}
	return problems
}

func TestChecks_CanBeStopped(t *testing.T) {
	names, err := filepath.Glob("*.go")
	if err != nil || len(names) == 0 {
		t.Fatalf("%v, %v", names, err)
	}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, problem := range sourceProblems(name, src) {
			t.Error(problem)
		}
	}
}

func TestSourceProblems(t *testing.T) {
	const walked = "root, _ := f.Tree(); f.Walk(root, nil); "
	for _, c := range []struct {
		name, imports, body string
		says                []string
	}{
		{"nothing of a tree", "", "_ = f.Src", nil},
		{"Walk", "", "root, _ := f.Tree(); f.Walk(root, nil)", nil},
		{"Inspect", "", "_, tree, _ := f.Go(); f.Inspect(tree, nil)", nil},
		{"a loop with a Checkpoint", "", "_, tree, _ := f.Go(); for range tree.Decls { f.Checkpoint() }", nil},
		{"a tree and neither", "", "_, tree, _ := f.Go(); mine(tree)", []string{"x.go:5: f.Go"}},
		{"a syntax tree and neither", "", "root, _ := f.Tree(); mine(root)", []string{"x.go:5: f.Tree"}},
		{"a goroutine is no tree", "", "wg.Go(mine)", nil},
		{"ast.Inspect", "\"go/ast\"", "_, tree, _ := f.Go(); f.Checkpoint(); ast.Inspect(tree, nil)", []string{"x.go:5: ast.Inspect"}},
		{"ast.Walk by another name", "tree \"go/ast\"", "tree.Walk(nil, nil)", []string{"x.go:5: ast.Walk"}},
		{"ast.Preorder", "\"go/ast\"", "ast.Preorder(nil)", []string{"x.go:5: ast.Preorder"}},
		{"something else of ast", "\"go/ast\"", "ast.IsExported(\"\")", nil},
		{"one's own Walk", "", "my.Walk(nil)", nil},
		{"the first child", "", walked + "root.Child(0); root.NamedChild(1)", nil},
		{"child after child", "", walked + "root.Child(i)", []string{"x.go:5: Child(i)"}},
		{"named child after child", "", walked + "root.NamedChild(int(i))", []string{"x.go:5: NamedChild(i)"}},
		{"a cursor of one's own", "sitter \"github.com/smacker/go-tree-sitter\"", walked + "sitter.NewTreeCursor(root)", []string{"x.go:5: sitter.NewTreeCursor"}},
		{"recover", "", "defer func() { _ = recover() }()", []string{"x.go:5: recover"}},
		{"does not parse", "", "(", []string{"x.go"}},
	} {
		got := sourceProblems("x.go", []byte("package checks\nimport ("+c.imports+")\n\nfunc x(f *rules.File) {\n"+c.body+"\n}\n"))
		ok := len(got) == len(c.says)
		for i := range min(len(got), len(c.says)) {
			ok = ok && strings.HasPrefix(got[i], c.says[i])
		}
		if !ok {
			t.Errorf("%s: said %q, want %q", c.name, got, c.says)
		}
	}
}
