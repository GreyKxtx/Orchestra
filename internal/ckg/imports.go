package ckg

import (
	"bytes"
	"sort"
	"strings"

	"github.com/orchestra/orchestra/internal/treeparse/sitter"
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
	settings := map[*sitter.Node]setting{} // of the statements where it matters
	var stmts []*sitter.Node               // of found
	add := func(at *sitter.Node, i Import) {
		if i.Raw != "" {
			i.Line = int(at.StartPoint().Row) + 1
			fc.read.Keep(len(i.Raw) + len(i.Name) + nodeSize)
			found, stmts = append(found, i), append(stmts, at)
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
			settings[c["s"]] = setting{}
			for _, n := range childrenByField(fc, c["s"], "name") {
				if n.Type() == "aliased_import" {
					n = n.ChildByFieldName("name")
				}
				if n != nil {
					add(c["s"], Import{Raw: n.Content(fc.src)})
				}
			}
		})
		fc.each(root, pyImportFromQuery, func(c map[string]*sitter.Node) {
			settings[c["s"]] = setting{}
			i := Import{Raw: strings.Join(strings.Fields(c["m"].Content(fc.src)), "")}
			names := childrenByField(fc, c["s"], "name")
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
				add(c["s"], Import{Raw: str(c["path"]), TypeOnly: typesOnly(fc, c["s"])})
			})
		}
		fc.each(root, jsImportCallQuery, func(c map[string]*sitter.Node) {
			add(c["s"], Import{Raw: str(c["path"]), Lazy: true})
		})
		fc.each(root, jsRequireCallsQuery, func(c map[string]*sitter.Node) {
			settings[c["s"]] = setting{}
			add(c["s"], Import{Raw: str(c["path"])})
		})
	}
	if len(settings) > 0 {
		readSettings(fc, root, settings)
		for i, at := range stmts {
			if s, ok := settings[at]; ok {
				found[i].Lazy, found[i].TypeOnly = s.lazy, s.typeOnly
			}
		}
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

func childrenByField(fc *fileCtx, n *sitter.Node, field string) []*sitter.Node {
	var out []*sitter.Node
	for f, c := range fc.read.Children(n) {
		if f == field {
			out = append(out, c)
		}
	}
	return out
}

// typesOnly reports an import or a re-export of nothing but types: marked so
// as a whole, or name by name.
func typesOnly(fc *fileCtx, stmt *sitter.Node) bool {
	named, types := 0, 0
	var walk func(n *sitter.Node) bool
	walk = func(n *sitter.Node) bool {
		for _, c := range fc.read.Children(n) {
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

// setting is what the code around an import says of it.
type setting struct{ lazy, typeOnly bool }

// readSettings fills in the setting of each of the statements.
func readSettings(fc *fileCtx, root *sitter.Node, stmts map[*sitter.Node]setting) {
	in := []setting{{}}
	fc.read.Walk(root, func(n, parent *sitter.Node) bool {
		s := in[len(in)-1]
		if _, ok := stmts[n]; ok {
			stmts[n] = s
		}
		s.lazy = s.lazy || isFunction(n)
		s.typeOnly = s.typeOnly || forTypeChecker(fc, n, parent)
		in = append(in, s)
		return true
	}, func(*sitter.Node) { in = in[:len(in)-1] })
}

// isFunction reports code that does not run when its file is loaded.
func isFunction(n *sitter.Node) bool {
	switch n.Type() {
	case "function_declaration", "function_expression", "function", "arrow_function", "method_definition",
		"generator_function", "generator_function_declaration", "function_definition", "lambda":
		return true
	}
	return false
}

// forTypeChecker reports the body of a Python "if TYPE_CHECKING:", given what
// it is in.
func forTypeChecker(fc *fileCtx, body, stmt *sitter.Node) bool {
	if fc.ext != ".py" || stmt == nil || stmt.Type() != "if_statement" {
		return false
	}
	cond, then := stmt.ChildByFieldName("condition"), stmt.ChildByFieldName("consequence")
	if cond == nil || then == nil || !then.Equal(body) {
		return false
	}
	c := fc.src[cond.StartByte():cond.EndByte()]
	return string(c) == "TYPE_CHECKING" || bytes.HasSuffix(c, []byte(".TYPE_CHECKING"))
}
