package ckg

import (
	"bytes"
	"context"
	"sort"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// Import is one import as a file has it. Where it leads is worked out when it
// is asked for (ImportLinks): that depends on the other files of the project,
// which come and go without this one changing.
type Import struct {
	Line int
	// Raw is "./foo", "a.b", ".mod", "example.com/m/pkg". Of a script's import
	// that does not say its target it is the code: "require(name)" (Untold).
	Raw  string
	Name string // Python's "from Raw import Name": Name may be a module itself
	// TypeOnly is an import the compiler or the type checker alone reads.
	TypeOnly bool
	// Lazy is one that is loaded when the code around it runs.
	Lazy bool
}

const (
	pyImportQuery     = `(import_statement) @s`
	pyImportFromQuery = `(import_from_statement module_name: (_) @m) @s`
)

// importLineQueriesFor is every query importsOf runs on a file of ext.
func importLineQueriesFor(ext string) []string {
	switch ext {
	case ".go":
		return []string{goImportQuery}
	case ".py":
		return []string{pyImportQuery, pyImportFromQuery}
	}
	return nil
}

// readImports is parseSource for the imports alone: it takes a fraction of the
// time. clean says that the text parsed whole (parsesCleanly).
func readImports(ctx context.Context, file string, src []byte) (found []Import, clean bool, err error) {
	ext := grammarExt(file)
	lang := sitterLanguageFor(ext)
	if lang == nil {
		return nil, false, nil
	}
	tree, err := parseTree(ctx, ext, src)
	if err != nil {
		return nil, false, err
	}
	defer tree.Close()
	root := tree.RootNode()
	clean = !root.HasError() && bytes.IndexByte(src, 0) < 0
	return importsOf(&fileCtx{ext: ext, filePath: file, src: src, lang: lang}, root), clean, nil
}

// importsOf finds what a file imports, in the order of its lines, in the
// languages whose imports can be linked (importlinks.go).
func importsOf(fc *fileCtx, root *sitter.Node) []Import {
	var found []Import
	addAt := func(line int, i Import) {
		if i.Raw != "" {
			i.Line = line
			found = append(found, i)
		}
	}
	add := func(at *sitter.Node, i Import) { addAt(int(at.StartPoint().Row)+1, i) }
	switch fc.ext {
	case ".go":
		fc.each(root, goImportQuery, func(c map[string]*sitter.Node) {
			if p := c["spec"].ChildByFieldName("path"); p != nil {
				add(c["spec"], Import{Raw: strings.Trim(p.Content(fc.src), "\"`")})
			}
		})
	case ".py":
		fc.each(root, pyImportQuery, func(c map[string]*sitter.Node) {
			lazy, typeOnly := pythonSetting(fc, c["s"])
			for _, n := range childrenByField(c["s"], "name") {
				if n.Type() == "aliased_import" {
					n = n.ChildByFieldName("name")
				}
				if n != nil {
					add(c["s"], Import{Raw: n.Content(fc.src), Lazy: lazy, TypeOnly: typeOnly})
				}
			}
		})
		fc.each(root, pyImportFromQuery, func(c map[string]*sitter.Node) {
			lazy, typeOnly := pythonSetting(fc, c["s"])
			i := Import{Raw: strings.Join(strings.Fields(c["m"].Content(fc.src)), ""), Lazy: lazy, TypeOnly: typeOnly}
			names := childrenByField(c["s"], "name")
			if len(names) == 0 { // import *
				add(c["s"], i)
			}
			for _, n := range names {
				if n.Type() == "aliased_import" {
					n = n.ChildByFieldName("name")
				}
				if n != nil {
					i.Name = n.Content(fc.src)
					add(c["s"], i)
				}
			}
		})
	case ".ts", ".tsx", ".js", ".jsx":
		scriptImports(fc, root, addAt)
	}
	sort.SliceStable(found, func(a, b int) bool {
		x, y := found[a], found[b]
		if x.Line != y.Line {
			return x.Line < y.Line
		}
		if x.Raw != y.Raw {
			return x.Raw < y.Raw
		}
		return x.Name < y.Name
	})
	return found
}

func childrenByField(n *sitter.Node, field string) []*sitter.Node {
	var out []*sitter.Node
	for i := range int(n.ChildCount()) {
		if n.FieldNameForChild(i) == field {
			out = append(out, n.Child(i))
		}
	}
	return out
}

// typesOnly reports an import or a re-export of nothing but types: marked so
// as a whole, or name by name.
func typesOnly(stmt *sitter.Node) bool {
	named, types := 0, 0
	at := sitter.NewTreeCursor(stmt) // Child(i) counts from the first one each time
	defer at.Close()
	var walk func(depth int) bool
	walk = func(depth int) bool {
		for more := at.GoToFirstChild(); more; more = at.GoToNextSibling() {
			c := at.CurrentNode()
			switch c.Type() {
			case "type":
				if depth == 0 {
					return true
				}
			case "import_specifier", "export_specifier":
				named++
				if c.ChildCount() > 0 && c.Child(0).Type() == "type" {
					types++
				}
			case "import_clause", "named_imports", "export_clause":
				if walk(depth + 1) {
					return true
				}
				at.GoToParent()
			case "identifier", "namespace_import", "*":
				named++ // the default, or everything
			}
		}
		return false
	}
	return walk(0) || named > 0 && named == types
}

// inFunction reports Python code that does not run when its file is loaded.
func inFunction(n *sitter.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		switch p.Type() {
		case "function_definition", "lambda":
			return true
		}
	}
	return false
}

func pythonSetting(fc *fileCtx, stmt *sitter.Node) (lazy, typeOnly bool) {
	for child, p := stmt, stmt.Parent(); p != nil; child, p = p, p.Parent() {
		if p.Type() != "if_statement" {
			continue
		}
		cond, then := p.ChildByFieldName("condition"), p.ChildByFieldName("consequence")
		if cond != nil && then != nil && then.Equal(child) {
			c := cond.Content(fc.src)
			typeOnly = typeOnly || c == "TYPE_CHECKING" || strings.HasSuffix(c, ".TYPE_CHECKING")
		}
	}
	return inFunction(stmt), typeOnly
}
