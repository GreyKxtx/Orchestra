package importrules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestOnlyTreeparseParses: a parse has no bound on depth and time but the one
// internal/treeparse gives it, and one that runs out of stack ends the
// process. Everything else gets its trees there.
func TestOnlyTreeparseParses(t *testing.T) {
	root := repoRoot(t)
	const library = "github.com/smacker/go-tree-sitter"
	parsing := map[string]bool{
		"NewParser": true, "Parser": true, "Parse": true, "ParseCtx": true, "ParseInput": true, "ParseInputCtx": true,
	}
	seen := false
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".claude", ".worktrees", "node_modules", "testdata", "dist", "out":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		name := ""
		for _, imp := range file.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); p == library {
				if name = "sitter"; imp.Name != nil {
					name = imp.Name.Name
				}
			}
		}
		if name == "" {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if strings.HasPrefix(filepath.ToSlash(rel), "internal/treeparse/") {
			seen = true
			return nil
		}
		if name == "." {
			t.Errorf("%s imports %s without a name", rel, library)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == name && parsing[sel.Sel.Name] {
					t.Errorf("%s uses %s.%s; parse with internal/treeparse", rel, name, sel.Sel.Name)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !seen {
		t.Error("internal/treeparse no longer uses the library this test looks for")
	}
}

// TestTreeparseStaysALeaf: the graph, the tools and the editor of names parse
// with it, so it imports nothing of ours.
func TestTreeparseStaysALeaf(t *testing.T) {
	root := repoRoot(t)
	for _, dep := range listDeps(t, root, "./internal/treeparse") {
		if strings.HasPrefix(dep, modulePath+"/") && dep != modulePath+"/internal/treeparse" {
			t.Errorf("internal/treeparse links %s", dep)
		}
	}
}
