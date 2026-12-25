package projectcheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/config"
)

func TestRulesFor_LayersAndBoundaries(t *testing.T) {
	a := config.ArchitectureConfig{Layers: []string{"web", "store"}, Deny: []config.BoundaryRule{{From: "web", To: "store", Why: "through core"}}}
	got, err := RulesFor(t.TempDir(), a)
	want := arch.Rules{Layers: []string{"web", "store"}, Deny: []arch.Boundary{{From: "web", To: "store", Why: "through core"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, %v", got, err)
	}
	a.Layers[0], a.Deny[0].To = "x", "x"
	if !reflect.DeepEqual(got, want) {
		t.Error("the rules change with the settings they were made of")
	}
}

// Two places that make rules are two places to forget one in.
func TestRulesAreBuiltInOnePlace(t *testing.T) {
	const archPath = "github.com/orchestra/orchestra/internal/arch"
	root := filepath.Join("..", "..")
	seen := 0
	err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if e.IsDir() {
			switch name := e.Name(); {
			case rel == "internal/projectcheck", rel == "internal/arch", name == "node_modules", name == "testdata", rel != "." && strings.HasPrefix(name, "."):
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		name := ""
		for _, imp := range file.Imports {
			if path, _ := strconv.Unquote(imp.Path.Value); path == archPath {
				if name = "arch"; imp.Name != nil {
					name = imp.Name.Name
				}
			}
		}
		if name == "" {
			return nil
		}
		seen++
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			sel, ok := lit.Type.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Rules" {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == name {
				t.Errorf("%s makes rules of its own; take projectcheck.RulesFor", fset.Position(lit.Pos()))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seen == 0 {
		t.Error("no file that imports the package was looked at")
	}
}
