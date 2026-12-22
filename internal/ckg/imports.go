package ckg

import (
	"sort"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// Import is one import as a file has it. Where it leads is worked out when it
// is asked for (ImportLinks): that depends on the other files of the project,
// which come and go without this one changing.
type Import struct {
	Line int
	Raw  string // "./foo", "a.b", ".mod", "example.com/m/pkg"
	Name string // Python's "from Raw import Name": Name may be a module itself
	// TypeOnly is an import the compiler or the type checker alone reads.
	TypeOnly bool
	// Lazy is one that is loaded when the code around it runs.
	Lazy bool
}

const (
	pyImportQuery     = `(import_statement) @s`
	pyImportFromQuery = `(import_from_statement module_name: (_) @m) @s`

	jsImportQuery       = `(import_statement source: (string) @path) @s`
	jsExportFromQuery   = `(export_statement source: (string) @path) @s`
	jsImportCallQuery   = `(call_expression function: (import) arguments: (arguments . (string) @path)) @s`
	jsRequireCallsQuery = `((call_expression function: (identifier) @fn arguments: (arguments . (string) @path .)) @s (#eq? @fn "require"))`
)

// importLineQueriesFor is every query importsOf runs on a file of ext.
func importLineQueriesFor(ext string) []string {
	switch ext {
	case ".go":
		return []string{goImportQuery}
	case ".py":
		return []string{pyImportQuery, pyImportFromQuery}
	case ".ts", ".tsx", ".js", ".jsx":
		return []string{jsImportQuery, jsExportFromQuery, jsImportCallQuery, jsRequireCallsQuery}
	}
	return nil
}

// importsOf finds what a file imports, in the order of its lines, in the
// languages whose imports can be linked (importlinks.go).
func importsOf(fc *fileCtx, root *sitter.Node) []Import {
	var found []Import
	add := func(at *sitter.Node, i Import) {
		if i.Raw != "" {
			i.Line = int(at.StartPoint().Row) + 1
			found = append(found, i)
		}
	}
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
		str := func(n *sitter.Node) string { return strings.Trim(n.Content(fc.src), "\"'`") }
		for _, q := range []string{jsImportQuery, jsExportFromQuery} {
			fc.each(root, q, func(c map[string]*sitter.Node) {
				add(c["s"], Import{Raw: str(c["path"]), TypeOnly: typesOnly(c["s"])})
			})
		}
		fc.each(root, jsImportCallQuery, func(c map[string]*sitter.Node) {
			add(c["s"], Import{Raw: str(c["path"]), Lazy: true})
		})
		fc.each(root, jsRequireCallsQuery, func(c map[string]*sitter.Node) {
			add(c["s"], Import{Raw: str(c["path"]), Lazy: inFunction(c["s"])})
		})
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
	var walk func(n *sitter.Node) bool
	walk = func(n *sitter.Node) bool {
		for i := range int(n.ChildCount()) {
			c := n.Child(i)
			switch c.Type() {
			case "type":
				if n == stmt {
					return true
				}
			case "import_specifier", "export_specifier":
				named++
				if c.ChildCount() > 0 && c.Child(0).Type() == "type" {
					types++
				}
			case "import_clause", "named_imports", "export_clause":
				if walk(c) {
					return true
				}
			case "identifier", "namespace_import", "*":
				named++ // the default, or everything
			}
		}
		return false
	}
	return walk(stmt) || named > 0 && named == types
}

// inFunction reports code that does not run when its file is loaded.
func inFunction(n *sitter.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		switch p.Type() {
		case "function_declaration", "function_expression", "function", "arrow_function", "method_definition",
			"generator_function", "generator_function_declaration", "function_definition", "lambda":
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
