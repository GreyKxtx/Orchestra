package ckg

import (
	"bytes"
	"cmp"
	"context"
	"slices"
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
	// whose target only running it tells, it is the call: "require(name)"
	// (onlyRunningTells).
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

	jsImportQuery       = `(import_statement source: (string) @path) @s`
	jsExportFromQuery   = `(export_statement source: (string) @path) @s`
	jsImportCallQuery   = `(call_expression function: (import) arguments: (arguments) @args) @s`
	jsRequireCallsQuery = `((call_expression function: (identifier) @fn arguments: (arguments) @args) @s (#eq? @fn "require"))`
	jsFunctionQuery     = `[(function_declaration) (function_expression) (arrow_function) (method_definition)
		(generator_function) (generator_function_declaration)] @f`

	tsImportRequireQuery = `(import_statement (import_require_clause source: (string) @path)) @s`
	// export import k = require("./x") is, to the grammar, an alias of
	// something called require, and then "./x" in brackets.
	tsExportImportQuery = `((export_statement declaration: (import_alias . (identifier) @name (ERROR)? @rest (identifier) @fn)) @s
		. (expression_statement (parenthesized_expression) @args) (#eq? @fn "require"))`
)

// importLineQueriesFor is every query importsOf runs on a file of ext.
func importLineQueriesFor(ext string) []string {
	switch ext {
	case ".go":
		return []string{goImportQuery}
	case ".py":
		return []string{pyImportQuery, pyImportFromQuery}
	case ".js", ".jsx":
		return []string{jsImportQuery, jsExportFromQuery, jsImportCallQuery, jsRequireCallsQuery, jsFunctionQuery}
	case ".ts", ".tsx":
		return []string{jsImportQuery, jsExportFromQuery, jsImportCallQuery, jsRequireCallsQuery, jsFunctionQuery, tsImportRequireQuery, tsExportImportQuery}
	}
	return nil
}

// readImports is parseSource for the imports alone: it takes a fraction of the
// time.
func readImports(ctx context.Context, file string, src []byte) ([]Import, error) {
	ext := grammarExt(file)
	lang := sitterLanguageFor(ext)
	if lang == nil {
		return nil, nil
	}
	parser := sitter.NewParser()
	parser.SetLanguage(lang)
	tree, err := parser.ParseCtx(ctx, nil, src)
	if err != nil {
		return nil, err
	}
	defer tree.Close()
	return importsOf(&fileCtx{ext: ext, filePath: file, src: src, lang: lang}, tree.RootNode()), nil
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
		statements := []string{jsImportQuery, jsExportFromQuery}
		if fc.ext == ".ts" || fc.ext == ".tsx" {
			statements = append(statements, tsImportRequireQuery)
			fc.each(root, tsExportImportQuery, func(c map[string]*sitter.Node) {
				// "type" is taken for the name, and the name for an error.
				typeOnly := c["rest"] != nil && c["name"].Content(fc.src) == "type"
				add(c["s"], Import{Raw: calledWith(fc, "require", c["args"]), TypeOnly: typeOnly})
			})
		}
		for _, q := range statements {
			fc.each(root, q, func(c map[string]*sitter.Node) {
				add(c["s"], Import{Raw: strings.Trim(c["path"].Content(fc.src), "\"'`"), TypeOnly: typesOnly(c["s"])})
			})
		}
		fc.each(root, jsImportCallQuery, func(c map[string]*sitter.Node) {
			add(c["s"], Import{Raw: calledWith(fc, "import", c["args"]), Lazy: true})
		})
		var functions *spans
		fc.each(root, jsRequireCallsQuery, func(c map[string]*sitter.Node) {
			if functions == nil {
				functions = spansOf(fc, root, jsFunctionQuery)
			}
			add(c["s"], Import{Raw: calledWith(fc, "require", c["args"]), Lazy: functions.have(c["s"])})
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

// calledWith is what import(…) or require(…) is asked for: the text of its
// first argument, or, where that is not a plain string, the call itself, cut
// short. "" when there is no argument.
func calledWith(fc *fileCtx, loader string, args *sitter.Node) string {
	var arg *sitter.Node
	for i := range int(args.NamedChildCount()) {
		if n := args.NamedChild(i); n.Type() != "comment" {
			arg = n
			break
		}
	}
	if arg == nil {
		return ""
	}
	text := fc.src[arg.StartByte():arg.EndByte()]
	switch arg.Type() {
	case "template_string":
		if bytes.Contains(text, []byte("${")) {
			break
		}
		fallthrough
	case "string":
		if !bytes.ContainsRune(text, '\\') { // an escape would have to be read
			return string(bytes.Trim(text, "\"'`"))
		}
	}
	const most = 120 // bytes: calls inside calls must not repeat the file
	more := ""
	if len(text) > most {
		text, more = text[:most], "…"
	}
	return loader + "(" + strings.Join(strings.Fields(strings.ToValidUTF8(string(text), "")), " ") + more + ")"
}

// onlyRunningTells reports an import as calledWith writes one that does not say
// what it is for. No path and no package is written so.
func onlyRunningTells(raw string) bool {
	return (strings.HasPrefix(raw, "require(") || strings.HasPrefix(raw, "import(")) && strings.HasSuffix(raw, ")")
}

// spans are the outermost of the places a query found, in their order. To ask
// a node for its parents takes a search from the root for each.
type spans [][2]uint32

func spansOf(fc *fileCtx, root *sitter.Node, q string) *spans {
	var all, out spans
	fc.each(root, q, func(c map[string]*sitter.Node) {
		for _, n := range c {
			all = append(all, [2]uint32{n.StartByte(), n.EndByte()})
		}
	})
	slices.SortFunc(all, func(a, b [2]uint32) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(b[1], a[1])) })
	for _, s := range all {
		if len(out) == 0 || s[0] >= out[len(out)-1][1] {
			out = append(out, s)
		}
	}
	return &out
}

func (s *spans) have(n *sitter.Node) bool {
	i, _ := slices.BinarySearchFunc(*s, n.StartByte(), func(s [2]uint32, at uint32) int {
		if s[1] <= at {
			return -1
		}
		return 1
	})
	return i < len(*s) && (*s)[i][0] <= n.StartByte()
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
