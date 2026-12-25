package ckg

import (
	"slices"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/internal/treeparse/sitter"
)

// What the parsers ask tree-sitter for, per language. Every query is
// reachable from queriesFor, and TestQueries_CompileAgainstTheirGrammars
// compiles each against its grammar: one that names a node the grammar does
// not have finds nothing and says nothing.
//
// Node names differ between grammars that look alike — a JavaScript class is
// named by an identifier, a TypeScript one by a type_identifier; a Kotlin
// interface and a Swift struct are both a class_declaration with a keyword.
// Look at a parse (root.String()) before writing one.

// containerQuerySpec finds the blocks that hold methods: @name, @def.
type containerQuerySpec struct {
	q        string
	kind     string // the node kind it produces
	emitNode bool   // if false, only says which type a method is of
}

// defQuerySpec finds functions and methods: @name, @def, and @container where
// a method is defined outside its type and names it.
type defQuerySpec struct {
	q    string
	kind string // "func" or "method"; "func" becomes "method" inside a container
}

// queriesFor is every query the parsers may run on a file of the extension.
func queriesFor(ext string) []string {
	var out []string
	for _, spec := range containerQueriesFor(ext) {
		out = append(out, spec.q)
	}
	for _, spec := range defQueriesFor(ext) {
		out = append(out, spec.q)
	}
	for _, list := range [][]string{packageQueriesFor(ext), importQueriesFor(ext), callQueriesFor(ext)} {
		out = append(out, list...)
	}
	out = append(out, importLineQueriesFor(ext)...)
	if ext == ".go" {
		out = append(out, goInstantiateQueries...)
	}
	return out
}

// querySet is every query of a language as one, so that a tree is gone over
// once for all of them.
type querySet struct {
	query    *sitter.Query
	names    []string // of the captures
	patterns []string // the queries, by their place in query
}

// compiledQueries keeps the set of each language compiled: compiling them anew
// for every file was half of the time a file took to parse. A compiled query
// is only read, so files parsed side by side share it.
var compiledQueries sync.Map // language → *querySet, nil when it does not compile

func (fc *fileCtx) queries() *querySet {
	key := LanguageFromExt(fc.ext)
	if v, ok := compiledQueries.Load(key); ok {
		return v.(*querySet)
	}
	var set *querySet
	patterns := queriesFor(fc.ext)
	slices.Sort(patterns)
	patterns = slices.Compact(patterns)
	if query, err := sitter.NewQuery([]byte(strings.Join(patterns, "\n")), fc.lang); err == nil {
		set = &querySet{query: query, patterns: patterns}
		for i := range query.CaptureCount() {
			set.names = append(set.names, query.CaptureNameForId(i))
		}
	}
	v, _ := compiledQueries.LoadOrStore(key, set)
	return v.(*querySet)
}

// queryPause is after how many steps of a query its reader is asked.
const queryPause = 1 << 12

// match runs the queries of the language on root and keeps what each found.
func (fc *fileCtx) match(root *sitter.Node) {
	fc.matches = map[string][][]sitter.QueryCapture{}
	set := fc.queries()
	if set == nil {
		return
	}
	qc := sitter.NewQueryCursor()
	defer qc.Close()
	qc.SetPause(queryPause, func() bool { return fc.read.Step(queryPause) })
	qc.Exec(set.query, root)
	for fc.read.Step(1) {
		m, ok := qc.NextMatch()
		if !ok {
			return
		}
		q := set.patterns[m.PatternIndex]
		if strings.Contains(q, "(#") {
			m = qc.FilterPredicates(m, fc.src)
		}
		if len(m.Captures) == 0 {
			continue
		}
		fc.read.Keep(len(m.Captures) * nodeSize / 4)
		fc.matches[q] = append(fc.matches[q], m.Captures)
	}
}

// each hands over what every match of q, one of queriesFor, in the file's tree
// captured, by name.
func (fc *fileCtx) each(root *sitter.Node, q string, fn func(captured map[string]*sitter.Node)) {
	if fc.matches == nil {
		fc.match(root)
	}
	found := fc.matches[q]
	if len(found) == 0 {
		return
	}
	names := fc.queries().names
	for _, m := range found {
		if !fc.read.Step(1) {
			return
		}
		captured := make(map[string]*sitter.Node, len(m))
		for _, c := range m {
			captured[names[c.Index]] = c.Node
		}
		fn(captured)
	}
}

// ---- Go ----

const goImportQuery = `(import_spec) @spec`

var goInstantiateQueries = []string{
	`(composite_literal type: (type_identifier) @type) @lit`,
	`(composite_literal type: (qualified_type package: (package_identifier) @pkg name: (type_identifier) @type)) @lit`,
	`((call_expression function: (identifier) @fn arguments: (argument_list . (type_identifier) @type)) @lit (#eq? @fn "new"))`,
	`((call_expression function: (identifier) @fn arguments: (argument_list . (qualified_type package: (package_identifier) @pkg name: (type_identifier) @type))) @lit (#eq? @fn "new"))`,
}

// ---- per language ----

// packageQueriesFor finds the package a file declares, as @path. The other
// languages name a file by its path.
func packageQueriesFor(ext string) []string {
	switch ext {
	case ".go":
		return []string{`(package_clause (package_identifier) @path)`}
	case ".java":
		return []string{
			`(package_declaration (scoped_identifier) @path)`,
			`(package_declaration (identifier) @path)`,
		}
	case ".cs":
		return []string{
			`(namespace_declaration name: (_) @path)`,
			`(file_scoped_namespace_declaration name: (_) @path)`,
		}
	case ".kt", ".kts":
		return []string{`(package_header (identifier) @path)`}
	case ".scala":
		return []string{`(package_clause name: (package_identifier) @path)`}
	case ".php":
		return []string{`(namespace_definition name: (namespace_name) @path)`}
	}
	return nil
}

func containerQueriesFor(ext string) []containerQuerySpec {
	switch ext {
	case ".js", ".jsx":
		return []containerQuerySpec{
			{q: `(class_declaration name: (identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(variable_declarator name: (identifier) @name value: (class)) @def`, kind: "struct", emitNode: true},
		}
	case ".ts", ".tsx":
		return []containerQuerySpec{
			{q: `(class_declaration name: (type_identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(abstract_class_declaration name: (type_identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(variable_declarator name: (identifier) @name value: (class)) @def`, kind: "struct", emitNode: true},
			{q: `(interface_declaration name: (type_identifier) @name) @def`, kind: "interface", emitNode: true},
			{q: `(enum_declaration name: (identifier) @name) @def`, kind: "type", emitNode: true},
		}
	case ".py":
		return []containerQuerySpec{
			{q: `(class_definition name: (identifier) @name) @def`, kind: "struct", emitNode: true},
		}
	case ".rs":
		return []containerQuerySpec{
			{q: `(struct_item name: (type_identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(enum_item name: (type_identifier) @name) @def`, kind: "type", emitNode: true},
			{q: `(trait_item name: (type_identifier) @name) @def`, kind: "interface", emitNode: true},
			{q: `(impl_item type: (type_identifier) @name) @def`, kind: "struct"},
			{q: `(impl_item type: (generic_type type: (type_identifier) @name)) @def`, kind: "struct"},
		}
	case ".java":
		return []containerQuerySpec{
			{q: `(class_declaration name: (identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(interface_declaration name: (identifier) @name) @def`, kind: "interface", emitNode: true},
			{q: `(enum_declaration name: (identifier) @name) @def`, kind: "type", emitNode: true},
			{q: `(annotation_type_declaration name: (identifier) @name) @def`, kind: "type", emitNode: true},
			{q: `(record_declaration name: (identifier) @name) @def`, kind: "struct", emitNode: true},
		}
	case ".c", ".h":
		// With a body: "struct point *p" in a parameter is a use of it.
		return []containerQuerySpec{
			{q: `(struct_specifier name: (type_identifier) @name body: (_)) @def`, kind: "struct", emitNode: true},
			{q: `(union_specifier name: (type_identifier) @name body: (_)) @def`, kind: "type", emitNode: true},
			{q: `(enum_specifier name: (type_identifier) @name body: (_)) @def`, kind: "type", emitNode: true},
			{q: `(type_definition type: (struct_specifier !name body: (_)) declarator: (type_identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(type_definition type: (enum_specifier !name body: (_)) declarator: (type_identifier) @name) @def`, kind: "type", emitNode: true},
		}
	case ".cpp", ".cc", ".cxx", ".hpp":
		return []containerQuerySpec{
			{q: `(class_specifier name: (type_identifier) @name body: (_)) @def`, kind: "struct", emitNode: true},
			{q: `(struct_specifier name: (type_identifier) @name body: (_)) @def`, kind: "struct", emitNode: true},
			{q: `(union_specifier name: (type_identifier) @name body: (_)) @def`, kind: "type", emitNode: true},
			{q: `(enum_specifier name: (type_identifier) @name body: (_)) @def`, kind: "type", emitNode: true},
		}
	case ".cs":
		return []containerQuerySpec{
			{q: `(class_declaration name: (identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(interface_declaration name: (identifier) @name) @def`, kind: "interface", emitNode: true},
			{q: `(struct_declaration name: (identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(enum_declaration name: (identifier) @name) @def`, kind: "type", emitNode: true},
			{q: `(record_declaration name: (identifier) @name) @def`, kind: "struct", emitNode: true},
		}
	case ".kt", ".kts":
		// The first to match a declaration names its kind.
		return []containerQuerySpec{
			{q: `(class_declaration "interface" (type_identifier) @name) @def`, kind: "interface", emitNode: true},
			{q: `(class_declaration "enum" (type_identifier) @name) @def`, kind: "type", emitNode: true},
			{q: `(class_declaration (type_identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(object_declaration (type_identifier) @name) @def`, kind: "struct", emitNode: true},
		}
	case ".scala":
		return []containerQuerySpec{
			{q: `(class_definition name: (identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(trait_definition name: (identifier) @name) @def`, kind: "interface", emitNode: true},
			{q: `(object_definition name: (identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(enum_definition name: (identifier) @name) @def`, kind: "type", emitNode: true},
		}
	case ".rb":
		return []containerQuerySpec{
			{q: `(class name: (constant) @name) @def`, kind: "struct", emitNode: true},
			{q: `(class name: (scope_resolution name: (constant) @name)) @def`, kind: "struct", emitNode: true},
			{q: `(module name: (constant) @name) @def`, kind: "struct", emitNode: true},
			{q: `(module name: (scope_resolution name: (constant) @name)) @def`, kind: "struct", emitNode: true},
		}
	case ".php":
		return []containerQuerySpec{
			{q: `(class_declaration name: (name) @name) @def`, kind: "struct", emitNode: true},
			{q: `(interface_declaration name: (name) @name) @def`, kind: "interface", emitNode: true},
			{q: `(trait_declaration name: (name) @name) @def`, kind: "struct", emitNode: true},
			{q: `(enum_declaration name: (name) @name) @def`, kind: "type", emitNode: true},
		}
	case ".ex", ".exs":
		// Everything in Elixir is a call; the word it calls says what it is.
		return []containerQuerySpec{
			{q: `((call target: (identifier) @k (arguments . (alias) @name)) @def (#eq? @k "defmodule"))`, kind: "struct", emitNode: true},
			{q: `((call target: (identifier) @k (arguments . (alias) @name)) @def (#eq? @k "defprotocol"))`, kind: "interface", emitNode: true},
			{q: `((call target: (identifier) @k (arguments . (alias) @name)) @def (#eq? @k "defimpl"))`, kind: "struct"},
		}
	case ".swift":
		return []containerQuerySpec{
			{q: `(class_declaration declaration_kind: "class" name: (type_identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(class_declaration declaration_kind: "struct" name: (type_identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(class_declaration declaration_kind: "actor" name: (type_identifier) @name) @def`, kind: "struct", emitNode: true},
			{q: `(class_declaration declaration_kind: "enum" name: (type_identifier) @name) @def`, kind: "type", emitNode: true},
			{q: `(class_declaration declaration_kind: "extension" name: (user_type (type_identifier) @name)) @def`, kind: "struct"},
			{q: `(protocol_declaration name: (type_identifier) @name) @def`, kind: "interface", emitNode: true},
		}
	}
	return nil
}

func defQueriesFor(ext string) []defQuerySpec {
	switch ext {
	case ".go":
		return []defQuerySpec{
			{q: `(function_declaration name: (identifier) @name) @def`},
			{q: `(method_declaration name: (field_identifier) @name) @def`},
			{q: `(type_spec name: (type_identifier) @name) @def`},
		}
	case ".ts", ".tsx", ".js", ".jsx":
		field := `(field_definition property: `
		if ext == ".ts" || ext == ".tsx" {
			field = `(public_field_definition name: `
		}
		return []defQuerySpec{
			{q: `(function_declaration name: (identifier) @name) @def`, kind: "func"},
			{q: `(generator_function_declaration name: (identifier) @name) @def`, kind: "func"},
			{q: `(method_definition name: (property_identifier) @name) @def`, kind: "method"},
			{q: `(method_definition name: (private_property_identifier) @name) @def`, kind: "method"},
			{q: field + `(property_identifier) @name value: [(arrow_function) (function_expression)]) @def`, kind: "method"},
			{q: `(lexical_declaration (variable_declarator name: (identifier) @name value: [(arrow_function) (function_expression)])) @def`, kind: "func"},
			{q: `(variable_declaration (variable_declarator name: (identifier) @name value: [(arrow_function) (function_expression)])) @def`, kind: "func"},
		}
	case ".py":
		return []defQuerySpec{
			{q: `(function_definition name: (identifier) @name) @def`, kind: "func"},
		}
	case ".rs":
		return []defQuerySpec{
			{q: `(function_item name: (identifier) @name) @def`, kind: "func"},
			{q: `(function_signature_item name: (identifier) @name) @def`, kind: "func"},
		}
	case ".java":
		return []defQuerySpec{
			{q: `(method_declaration name: (identifier) @name) @def`, kind: "method"},
			{q: `(constructor_declaration name: (identifier) @name) @def`, kind: "func"},
		}
	case ".c", ".h":
		return cFunctions(`(identifier) @name`, "func", "pointer_declarator declarator:")
	case ".cpp", ".cc", ".cxx", ".hpp":
		const name = `[(identifier) (field_identifier) (destructor_name) (operator_name)] @name`
		out := cFunctions(name, "func", "pointer_declarator declarator:", "reference_declarator")
		out = append(out, cFunctions(`(qualified_identifier scope: (_) @container name: `+name+`)`, "method", "pointer_declarator declarator:", "reference_declarator")...)
		return append(out, cFunctions(`(qualified_identifier name: (qualified_identifier scope: (_) @container name: `+name+`))`, "method", "pointer_declarator declarator:", "reference_declarator")...)
	case ".cs":
		return []defQuerySpec{
			{q: `(method_declaration name: (identifier) @name) @def`, kind: "method"},
			{q: `(constructor_declaration name: (identifier) @name) @def`, kind: "func"},
			{q: `(local_function_statement name: (identifier) @name) @def`, kind: "func"},
		}
	case ".kt", ".kts":
		return []defQuerySpec{
			{q: `(function_declaration (simple_identifier) @name) @def`, kind: "func"},
		}
	case ".scala":
		return []defQuerySpec{
			{q: `(function_definition name: (identifier) @name) @def`, kind: "func"},
			{q: `(function_declaration name: (identifier) @name) @def`, kind: "func"},
		}
	case ".rb":
		return []defQuerySpec{
			{q: `(method name: (_) @name) @def`, kind: "func"},
			{q: `(singleton_method name: (_) @name) @def`, kind: "func"},
		}
	case ".php":
		return []defQuerySpec{
			{q: `(function_definition name: (name) @name) @def`, kind: "func"},
			{q: `(method_declaration name: (name) @name) @def`, kind: "method"},
		}
	case ".ex", ".exs":
		// def start(x) · def start(x) when … · def start · def start when …
		const is = ` (#match? @k "^(def|defp|defmacro|defmacrop|defguard|defguardp|defdelegate)$"))`
		return []defQuerySpec{
			{q: `((call target: (identifier) @k (arguments . (call target: (identifier) @name))) @def` + is, kind: "func"},
			{q: `((call target: (identifier) @k (arguments . (binary_operator left: (call target: (identifier) @name)))) @def` + is, kind: "func"},
			{q: `((call target: (identifier) @k (arguments . (identifier) @name)) @def` + is, kind: "func"},
			{q: `((call target: (identifier) @k (arguments . (binary_operator left: (identifier) @name))) @def` + is, kind: "func"},
		}
	case ".swift":
		return []defQuerySpec{
			{q: `(function_declaration name: (simple_identifier) @name) @def`, kind: "func"},
			{q: `(protocol_function_declaration name: (simple_identifier) @name) @def`, kind: "func"},
			{q: `(init_declaration "init" @name) @def`, kind: "func"},
		}
	}
	return nil
}

// cFunctions are the shapes of a C function's definition: its name, and what
// it returns wrapped around it — once, and a pointer to a pointer.
func cFunctions(name, kind string, wrappers ...string) []defQuerySpec {
	fn := `(function_declarator declarator: ` + name + `)`
	shapes := []string{fn}
	for _, w := range wrappers {
		shapes = append(shapes, `(`+w+` `+fn+`)`)
	}
	shapes = append(shapes, `(pointer_declarator declarator: (pointer_declarator declarator: `+fn+`))`)
	var out []defQuerySpec
	for _, s := range shapes {
		out = append(out, defQuerySpec{q: `(function_definition declarator: ` + s + `) @def`, kind: kind})
	}
	return out
}

// importQueriesFor finds what a file imports, as @path; importTarget reads it.
func importQueriesFor(ext string) []string {
	switch ext {
	case ".ts", ".tsx", ".js", ".jsx":
		return []string{
			`(import_statement source: (string) @path)`,
			`(export_statement source: (string) @path)`,
			`((call_expression function: (identifier) @fn arguments: (arguments . (string) @path)) (#eq? @fn "require"))`,
		}
	case ".py":
		return []string{
			`(import_statement name: (dotted_name) @path)`,
			`(import_statement name: (aliased_import name: (dotted_name) @path))`,
			`(import_from_statement module_name: (dotted_name) @path)`,
			`(import_from_statement module_name: (relative_import) @path)`,
		}
	case ".rs":
		return []string{
			`(use_declaration argument: (scoped_identifier) @path)`,
			`(use_declaration argument: (identifier) @path)`,
			`(use_declaration argument: (scoped_use_list path: (_) @path))`,
			`(use_declaration argument: (use_wildcard (_) @path))`,
			`(use_declaration argument: (use_as_clause path: (_) @path))`,
		}
	case ".java":
		return []string{
			`(import_declaration (scoped_identifier) @path)`,
			`(import_declaration (identifier) @path)`,
		}
	case ".c", ".h", ".cpp", ".cc", ".cxx", ".hpp":
		return []string{
			`(preproc_include path: (string_literal) @path)`,
			`(preproc_include path: (system_lib_string) @path)`,
		}
	case ".cs":
		return []string{
			`(using_directive (qualified_name) @path)`,
			`(using_directive (identifier) @path)`,
		}
	case ".kt", ".kts":
		return []string{`(import_header (identifier) @path)`}
	case ".scala":
		return []string{`(import_declaration) @path`}
	case ".php":
		return []string{
			`(namespace_use_declaration (namespace_use_clause (qualified_name) @path))`,
			`(namespace_use_declaration (namespace_use_clause (name) @path))`,
			`(namespace_use_declaration (namespace_name) @path (namespace_use_group))`,
		}
	case ".ex", ".exs":
		return []string{
			`((call target: (identifier) @k (arguments . (alias) @path)) (#match? @k "^(alias|import|require|use)$"))`,
		}
	case ".swift":
		return []string{`(import_declaration (identifier) @path)`}
	}
	return nil
}

// callQueriesFor finds calls: @called_name, @call, and what the name is
// qualified with where the parser can use it (Go's @operand, Elixir's
// @qualifier).
func callQueriesFor(ext string) []string {
	switch ext {
	case ".go":
		return []string{
			`(call_expression function: (identifier) @called_name) @call`,
			`(call_expression function: (selector_expression operand: (_) @operand field: (field_identifier) @called_name)) @call`,
		}
	case ".ts", ".tsx", ".js", ".jsx":
		return []string{
			`(call_expression function: (identifier) @called_name) @call`,
			`(call_expression function: (member_expression property: [(property_identifier) (private_property_identifier)] @called_name)) @call`,
		}
	case ".py":
		return []string{
			`(call function: (identifier) @called_name) @call`,
			`(call function: (attribute attribute: (identifier) @called_name)) @call`,
		}
	case ".rs":
		return []string{
			`(call_expression function: (identifier) @called_name) @call`,
			`(call_expression function: (scoped_identifier name: (identifier) @called_name)) @call`,
			`(call_expression function: (field_expression field: (field_identifier) @called_name)) @call`,
			`(call_expression function: (generic_function function: [(identifier) @called_name (scoped_identifier name: (identifier) @called_name) (field_expression field: (field_identifier) @called_name)])) @call`,
		}
	case ".java":
		return []string{
			`(method_invocation name: (identifier) @called_name) @call`,
		}
	case ".c", ".h":
		return []string{
			`(call_expression function: (identifier) @called_name) @call`,
			`(call_expression function: (field_expression field: (field_identifier) @called_name)) @call`,
		}
	case ".cpp", ".cc", ".cxx", ".hpp":
		return []string{
			`(call_expression function: (identifier) @called_name) @call`,
			`(call_expression function: (field_expression field: (field_identifier) @called_name)) @call`,
			`(call_expression function: (qualified_identifier name: (identifier) @called_name)) @call`,
			`(call_expression function: (qualified_identifier name: (qualified_identifier name: (identifier) @called_name))) @call`,
			`(call_expression function: (template_function name: (identifier) @called_name)) @call`,
		}
	case ".cs":
		const name = `[(identifier) @called_name (generic_name (identifier) @called_name)]`
		return []string{
			`(invocation_expression function: ` + name + `) @call`,
			`(invocation_expression function: (member_access_expression name: ` + name + `)) @call`,
			`(invocation_expression function: (conditional_access_expression (member_binding_expression name: ` + name + `))) @call`,
		}
	case ".kt", ".kts":
		return []string{
			`(call_expression . (simple_identifier) @called_name) @call`,
			`(call_expression . (navigation_expression (navigation_suffix (simple_identifier) @called_name))) @call`,
		}
	case ".scala":
		return []string{
			`(call_expression function: (identifier) @called_name) @call`,
			`(call_expression function: (field_expression field: (identifier) @called_name)) @call`,
			`(call_expression function: (generic_function function: [(identifier) @called_name (field_expression field: (identifier) @called_name)])) @call`,
		}
	case ".rb":
		return []string{
			`(call method: [(identifier) (constant)] @called_name) @call`,
		}
	case ".php":
		return []string{
			`(function_call_expression function: [(name) @called_name (qualified_name (name) @called_name)]) @call`,
			`(member_call_expression name: (name) @called_name) @call`,
			`(nullsafe_member_call_expression name: (name) @called_name) @call`,
			`(scoped_call_expression name: (name) @called_name) @call`,
		}
	case ".ex", ".exs":
		return []string{
			`((call target: (identifier) @called_name) @call (#not-match? @called_name "^(def|defp|defmacro|defmacrop|defguard|defguardp|defdelegate|defmodule|defprotocol|defimpl|defstruct|defexception|defoverridable|alias|import|require|use|if|unless|case|cond|with|for|receive|try|quote|unquote|unquote_splicing|raise|reraise|throw|super)$"))`,
			`(call target: (dot left: (alias) @qualifier right: (identifier) @called_name)) @call`,
		}
	case ".swift":
		return []string{
			`(call_expression . (simple_identifier) @called_name) @call`,
			`(call_expression . (navigation_expression suffix: (navigation_suffix suffix: (simple_identifier) @called_name))) @call`,
		}
	}
	return nil
}
