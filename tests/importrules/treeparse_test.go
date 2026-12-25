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

const (
	treeparsePath = modulePath + "/internal/treeparse"
	sitterCore    = treeparsePath + "/sitter"
	sitterLibrary = "github.com/smacker/go-tree-sitter"
)

// treeSitterFault is what is wrong with an import of a file outside
// internal/treeparse, "" when nothing is. The library's root package is its
// parser, whose work has no bound; its grammars are only tables. Any other
// module of tree-sitter's brings a parser of its own.
func treeSitterFault(path string) string {
	switch {
	case path == sitterCore, strings.HasPrefix(path, sitterLibrary+"/"):
		return ""
	case path == sitterLibrary:
		return "is the library's own parser; the types are in " + sitterCore
	case strings.Contains(path, "tree-sitter"), strings.Contains(path, "tree_sitter"), strings.Contains(path, "treesitter"):
		return "is another tree-sitter; the one the grammars go with is " + sitterCore
	}
	return ""
}

func TestTreeSitterFault(t *testing.T) {
	for path, fault := range map[string]bool{
		sitterCore: false, sitterLibrary + "/golang": false, "go/parser": false, treeparsePath: false,
		sitterLibrary: true, "github.com/tree-sitter/go-tree-sitter": true, "github.com/tree-sitter/tree-sitter-go/bindings/go": true,
		"github.com/alexaandru/go-sitter-forest/tree_sitter_go": true, "github.com/malivvan/treesitter": true,
	} {
		if got := treeSitterFault(path); (got != "") != fault {
			t.Errorf("%s: %q", path, got)
		}
	}
}

// TestOnlyTreeparseParses: internal/treeparse bounds what a parse may take.
// Everything else gets its trees there.
func TestOnlyTreeparseParses(t *testing.T) {
	root := repoRoot(t)
	parsing := map[string]bool{
		"NewParser": true, "Parser": true, "Parse": true, "ParseCtx": true, "ParseInput": true, "ParseInputCtx": true,
	}
	seen, users := false, 0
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
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		inside := strings.HasPrefix(rel, "internal/treeparse/")
		name := ""
		for _, imp := range file.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == sitterCore {
				if name = "sitter"; imp.Name != nil {
					name = imp.Name.Name
				}
			}
			if fault := treeSitterFault(p); fault != "" && !inside {
				t.Errorf("%s imports %s, which %s", rel, p, fault)
			}
		}
		if inside {
			seen = seen || name != ""
			return nil
		}
		if name == "" {
			return nil
		}
		users++
		if name == "." {
			t.Errorf("%s imports %s without a name", rel, sitterCore)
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
	if !seen || users == 0 {
		t.Error("nothing uses the core this test looks for")
	}
}

// TestTreeparseStaysALeaf: the graph, the tools and the editor of names parse
// with it, so it imports nothing of ours but its core.
func TestTreeparseStaysALeaf(t *testing.T) {
	root := repoRoot(t)
	for _, dep := range listDeps(t, root, "./internal/treeparse") {
		if strings.HasPrefix(dep, modulePath+"/") && dep != treeparsePath && dep != sitterCore {
			t.Errorf("internal/treeparse links %s", dep)
		}
	}
}
