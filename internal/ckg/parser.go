package ckg

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/smacker/go-tree-sitter/c"
	"github.com/smacker/go-tree-sitter/cpp"
	"github.com/smacker/go-tree-sitter/csharp"
	"github.com/smacker/go-tree-sitter/elixir"
	"github.com/smacker/go-tree-sitter/golang"
	"github.com/smacker/go-tree-sitter/java"
	"github.com/smacker/go-tree-sitter/javascript"
	"github.com/smacker/go-tree-sitter/kotlin"
	"github.com/smacker/go-tree-sitter/php"
	"github.com/smacker/go-tree-sitter/python"
	"github.com/smacker/go-tree-sitter/ruby"
	"github.com/smacker/go-tree-sitter/rust"
	"github.com/smacker/go-tree-sitter/scala"
	"github.com/smacker/go-tree-sitter/swift"
	"github.com/smacker/go-tree-sitter/typescript/tsx"
	"github.com/smacker/go-tree-sitter/typescript/typescript"

	"github.com/orchestra/orchestra/internal/treeparse"
	"github.com/orchestra/orchestra/internal/treeparse/sitter"
)

// LanguageFromExt maps file extension to the language name stored in the DB.
func LanguageFromExt(ext string) string {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".ts":
		return "typescript"
	case ".tsx":
		return "tsx"
	case ".js":
		return "javascript"
	case ".jsx":
		return "jsx"
	case ".java":
		return "java"
	case ".rs":
		return "rust"
	case ".c", ".h":
		return "c"
	case ".cpp", ".cc", ".cxx", ".hpp":
		return "cpp"
	case ".cs":
		return "csharp"
	case ".kt", ".kts":
		return "kotlin"
	case ".scala":
		return "scala"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".ex", ".exs":
		return "elixir"
	case ".swift":
		return "swift"
	case ".html", ".htm":
		return "html"
	case ".css":
		return "css"
	default:
		return "unknown"
	}
}

// fileCtx holds parsing context for a single source file.
type fileCtx struct {
	ext        string
	modulePath string // Go: module path; Rust: crate name; others: unused
	rootDir    string
	filePath   string
	src        []byte
	lang       *sitter.Language
	read       *treeparse.Reader                  // bounds what is done with the file's tree
	matches    map[string][][]sitter.QueryCapture // what each query found, once they ran
}

// containerDef represents a named block (class/struct/impl/interface/enum/trait)
// that can contain method definitions.
type containerDef struct {
	name     string
	kind     string
	def      *sitter.Node
	at       span
	emitNode bool // if false, only used for method-to-container association
}

// SitterLanguageFor is the exported variant of sitterLanguageFor, intended for
// other internal packages (e.g. astedit) that need to drive tree-sitter
// against the same languages CKG supports.
func SitterLanguageFor(ext string) *sitter.Language { return sitterLanguageFor(ext) }

// sitterLanguageFor returns the tree-sitter Language for the file extension.
func sitterLanguageFor(ext string) *sitter.Language {
	switch ext {
	case ".go":
		return sitter.Grammar(golang.GetLanguage())
	case ".ts":
		return sitter.Grammar(typescript.GetLanguage())
	case ".tsx":
		return sitter.Grammar(tsx.GetLanguage())
	case ".js", ".jsx":
		return sitter.Grammar(javascript.GetLanguage())
	case ".py":
		return sitter.Grammar(python.GetLanguage())
	case ".rs":
		return sitter.Grammar(rust.GetLanguage())
	case ".java":
		return sitter.Grammar(java.GetLanguage())
	case ".c", ".h":
		return sitter.Grammar(c.GetLanguage())
	case ".cpp", ".cc", ".cxx", ".hpp":
		return sitter.Grammar(cpp.GetLanguage())
	case ".cs":
		return sitter.Grammar(csharp.GetLanguage())
	case ".kt", ".kts":
		return sitter.Grammar(kotlin.GetLanguage())
	case ".scala":
		return sitter.Grammar(scala.GetLanguage())
	case ".rb":
		return sitter.Grammar(ruby.GetLanguage())
	case ".php":
		return sitter.Grammar(php.GetLanguage())
	case ".ex", ".exs":
		return sitter.Grammar(elixir.GetLanguage())
	case ".swift":
		return sitter.Grammar(swift.GetLanguage())
	default:
		return nil
	}
}

// ParseFile parses a source file and returns nodes, edges, pkgName, and error.
// A text the parser refused is not tried again (refused.go).
//   - modulePath: Go module path or Rust crate name; empty for other languages.
//   - rootDir: absolute workspace root.
//   - filePath: absolute path to the source file.
func ParseFile(ctx context.Context, modulePath, rootDir, filePath string) ([]Node, []Edge, string, error) {
	src, err := os.ReadFile(filePath)
	if err != nil {
		return nil, nil, "", err
	}
	key := refusalKey(strings.ToLower(filepath.Ext(filePath)), src)
	if err := refused.getRead(key); err != nil {
		return nil, nil, "", err
	}
	nodes, edges, pkgName, err := ParseSource(ctx, modulePath, rootDir, filePath, src)
	refused.noteRead(key, err)
	return nodes, edges, pkgName, err
}

// ParseSource is ParseFile for content that is not on disk — a turn's staged
// version of filePath (LLM-11). filePath still names the file: its extension
// picks the language, its directory the package.
func ParseSource(ctx context.Context, modulePath, rootDir, filePath string, src []byte) ([]Node, []Edge, string, error) {
	f, err := parseSource(ctx, modulePath, rootDir, filePath, src)
	return f.nodes, f.edges, f.pkgName, err
}

// readLimit is treeparse.ReadLimit, but for tests.
var readLimit = treeparse.ReadLimit

// parseSource is ParseSource with everything the graph keeps of a file: all of
// it, or an error.
func parseSource(ctx context.Context, modulePath, rootDir, filePath string, src []byte) (parsedFile, error) {
	f, err := parseText(treeparse.OneFile(ctx), modulePath, rootDir, filePath, src)
	if err == nil {
		err = ctx.Err() // what a file links to is left out when it cannot be read
	}
	if err != nil {
		return parsedFile{}, err
	}
	return f, nil
}

func parseText(ctx context.Context, modulePath, rootDir, filePath string, src []byte) (f parsedFile, err error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".html", ".htm":
		f.nodes, f.edges, f.pkgName, err = parseHTMLSource(ctx, rootDir, filePath, src)
		return f, err
	case ".css":
		f.nodes, f.edges, f.pkgName, err = parseCSSSource(ctx, rootDir, filePath, src)
		return f, err
	}
	lang := sitterLanguageFor(ext)
	if lang == nil {
		return f, nil
	}

	tree, err := treeparse.Parse(ctx, lang, src)
	if err != nil {
		return f, err
	}
	defer tree.Close()

	fc := &fileCtx{
		ext:        ext,
		modulePath: modulePath,
		rootDir:    rootDir,
		filePath:   filePath,
		src:        src,
		lang:       lang,
		read:       treeparse.Read(ctx, readLimit),
	}
	root := tree.RootNode()

	f.imports = importsOf(fc, root)
	if ext == ".go" {
		f.nodes, f.edges, f.pkgName, err = parseGoFile(fc, root)
		return f, err
	}
	f.nodes, f.edges, f.pkgName, err = parseGenericFile(fc, root)
	// A component's className and the stylesheets it imports (web_jsx.go).
	if err == nil && isJSXHost(ext) {
		styles := gatherJSXStyles(fc, root)
		if err := fc.read.Err(); err != nil {
			return f, err
		}
		tree.Close() // before the stylesheets are parsed
		nodes, edges, err := styles.links(ctx, filePkgFQN(fc, ""))
		if err != nil {
			return f, err
		}
		f.nodes, f.edges = append(f.nodes, nodes...), append(f.edges, edges...)
	}
	return f, err
}

// ---- Go-specific parsing ----

func parseGoFile(fc *fileCtx, root *sitter.Node) ([]Node, []Edge, string, error) {
	var nodes []Node
	var edges []Edge

	pkgName := scanPkgDecl(fc, root)
	pkgFQN := GoPackageFQN(fc.modulePath, fc.rootDir, fc.filePath)
	importMap := scanGoImportMap(fc, root)

	nodes = append(nodes, Node{
		FQN:       pkgFQN,
		ShortName: pkgName,
		Kind:      "package",
		Package:   pkgName,
		LineStart: 1,
		LineEnd:   1,
	})

	defs := []*sitter.Node{nil} // of the nodes
	for _, spec := range defQueriesFor(".go") {
		fc.each(root, spec.q, func(captured map[string]*sitter.Node) {
			def, name := captured["def"], captured["name"].Content(fc.src)
			var recvType string
			if def.Type() == "method_declaration" {
				if recv := def.ChildByFieldName("receiver"); recv != nil {
					recvType = extractGoReceiverType(recv, fc.src)
				}
			}
			shortName := name
			if recvType != "" {
				shortName = recvType + "." + name
			}
			n := fc.newNode(GoFQN(fc.modulePath, fc.rootDir, fc.filePath, recvType, name), shortName, inferGoKind(def), def)
			n.Package = pkgName
			nodes, defs = append(nodes, n), append(defs, def)
		})
	}
	fc.addComplexity(root, nodes, defs)
	symbols := newSpans(nodeSpans(nodes))

	// Import edges (package → imported path).
	for alias, importPath := range importMap {
		if alias == "_" || importPath == "" {
			continue
		}
		edges = append(edges, Edge{
			SourceFQN:  pkgFQN,
			TargetFQN:  importPath,
			Relation:   "imports",
			IsExternal: isGoExternalImport(importPath, fc.modulePath),
		})
	}

	local := localNameIndex(nodes)

	// Call edges — phase 1: qualify via import map + file-local symbols.
	for _, q := range callQueriesFor(".go") {
		fc.each(root, q, func(captured map[string]*sitter.Node) {
			calledName := captured["called_name"].Content(fc.src)
			operand := ""
			if o := captured["operand"]; o != nil && o.Type() == "identifier" {
				operand = o.Content(fc.src)
			}
			if operand == "" && goBuiltins[calledName] {
				return
			}
			sourceFQN := fqnAround(symbols, nodes, captured["call"])
			if sourceFQN == "" {
				return
			}
			tgt, ext := qualifyGoRef(calledName, operand, importMap, pkgFQN, local, fc.modulePath)
			edges = fc.addEdge(edges, Edge{SourceFQN: sourceFQN, TargetFQN: tgt, Relation: "calls", IsExternal: ext})
		})
	}

	edges = append(edges, scanGoInstantiates(fc, root, nodes, symbols, importMap, pkgFQN, local)...)

	return nodes, edges, pkgName, fc.read.Err()
}

// ---- Generic polyglot parsing ----

func parseGenericFile(fc *fileCtx, root *sitter.Node) ([]Node, []Edge, string, error) {
	var nodes []Node
	var edges []Edge

	// Extract language-specific package/module declaration.
	pkgDecl := scanPkgDecl(fc, root)

	pkgFQN := filePkgFQN(fc, pkgDecl)
	pkgShortName := pkgDecl
	if pkgShortName == "" {
		pkgShortName = strings.TrimSuffix(filepath.Base(fc.filePath), filepath.Ext(fc.filePath))
	}
	nodes = append(nodes, Node{
		FQN:       pkgFQN,
		ShortName: pkgShortName,
		Kind:      "package",
		LineStart: 1,
		LineEnd:   1,
	})

	// Scan class/struct/impl/interface/enum/trait containers.
	containers := scanContainersFor(fc, root)
	around := newSpans(containerSpans(containers))

	// Emit container nodes (struct, interface, type).
	for _, c := range containers {
		if c.emitNode {
			nodes = append(nodes, fc.newNode(fileSymFQN(fc, pkgDecl, "", c.name), c.name, c.kind, c.def))
		}
	}

	// Scan function/method definitions.
	defs := make([]*sitter.Node, len(nodes)) // of the nodes; a container has none
	defined := map[uint32]bool{}             // where the definitions' own names are
	for _, spec := range defQueriesFor(fc.ext) {
		fc.each(root, spec.q, func(captured map[string]*sitter.Node) {
			def, name := captured["def"], captured["name"].Content(fc.src)
			defined[captured["name"].StartByte()] = true
			container := ""
			if i := around.holding(fc.read, spanOf(def)); i >= 0 {
				container = containers[i].name
			}
			if c := captured["container"]; c != nil {
				container = c.Content(fc.src)
			}
			shortName, kind := name, spec.kind
			if container != "" {
				shortName = container + "." + name
				kind = "method"
			}
			nodes = append(nodes, fc.newNode(fileSymFQN(fc, pkgDecl, container, name), shortName, kind, def))
			defs = append(defs, def)
		})
	}
	fc.addComplexity(root, nodes, defs)
	symbols := newSpans(nodeSpans(nodes))

	// Import edges.
	aliases := map[string]string{} // Elixir: the last segment of an imported module → its name
	for _, q := range importQueriesFor(fc.ext) {
		fc.each(root, q, func(captured map[string]*sitter.Node) {
			target := importTarget(fc, captured["path"].Content(fc.src))
			if target == "" {
				return
			}
			edges = fc.addEdge(edges, Edge{SourceFQN: pkgFQN, TargetFQN: target, Relation: "imports"})
			aliases[lastDotSegment(target)] = target
		})
	}

	// Call edges.
	for _, q := range callQueriesFor(fc.ext) {
		fc.each(root, q, func(captured map[string]*sitter.Node) {
			if defined[captured["called_name"].StartByte()] {
				return // the head of an Elixir definition reads as a call
			}
			sourceFQN := fqnAround(symbols, nodes, captured["call"])
			if sourceFQN == "" {
				return
			}
			target := captured["called_name"].Content(fc.src)
			if q := captured["qualifier"]; q != nil {
				first, rest, nested := strings.Cut(q.Content(fc.src), ".")
				if full, ok := aliases[first]; ok {
					first = full
				}
				if nested {
					first += "." + rest
				}
				target = first + "." + target
			}
			edges = fc.addEdge(edges, Edge{SourceFQN: sourceFQN, TargetFQN: target, Relation: "calls"})
		})
	}

	return nodes, edges, pkgDecl, fc.read.Err()
}

// ---- Helpers ----

// scanPkgDecl extracts the package/module declaration string for languages that have one.
// Returns "" for languages that derive identity from file path (TS, JS, Python, Rust, Ruby, Elixir).
func scanPkgDecl(fc *fileCtx, root *sitter.Node) string {
	decl := ""
	for _, q := range packageQueriesFor(fc.ext) {
		fc.each(root, q, func(captured map[string]*sitter.Node) {
			if decl == "" {
				decl = captured["path"].Content(fc.src)
			}
		})
	}
	return decl
}

// filePkgFQN returns the file/module-level FQN for the given language.
func filePkgFQN(fc *fileCtx, pkgDecl string) string {
	switch fc.ext {
	case ".ts", ".tsx", ".js", ".jsx":
		return TsPackageFQN(fc.rootDir, fc.filePath)
	case ".py":
		return PyPackageFQN(fc.rootDir, fc.filePath)
	case ".rs":
		return RustPackageFQN(fc.modulePath, fc.rootDir, fc.filePath)
	case ".java":
		return JavaPackageFQN(pkgDecl)
	case ".c", ".h", ".cpp", ".cc", ".cxx", ".hpp":
		return CFileFQN(fc.rootDir, fc.filePath)
	case ".cs":
		return CSharpPackageFQN(pkgDecl)
	case ".kt", ".kts":
		return KotlinPackageFQN(pkgDecl)
	case ".scala":
		return ScalaPackageFQN(pkgDecl)
	case ".rb":
		return RubyPackageFQN(fc.rootDir, fc.filePath)
	case ".php":
		return PhpPackageFQN(pkgDecl)
	case ".ex", ".exs":
		return ElixirPackageFQN(fc.rootDir, fc.filePath)
	case ".swift":
		return SwiftPackageFQN(fc.rootDir, fc.filePath)
	default:
		return ""
	}
}

// fileSymFQN returns the FQN for a named symbol in the given language.
func fileSymFQN(fc *fileCtx, pkgDecl, container, symbol string) string {
	switch fc.ext {
	case ".ts", ".tsx", ".js", ".jsx":
		return TsFQN(fc.rootDir, fc.filePath, container, symbol)
	case ".py":
		return PyFQN(fc.rootDir, fc.filePath, container, symbol)
	case ".rs":
		return RustFQN(fc.modulePath, fc.rootDir, fc.filePath, container, symbol)
	case ".java":
		return JavaFQN(pkgDecl, container, symbol)
	case ".c", ".h", ".cpp", ".cc", ".cxx", ".hpp":
		return CFQN(fc.rootDir, fc.filePath, container, symbol)
	case ".cs":
		return CSharpFQN(pkgDecl, container, symbol)
	case ".kt", ".kts":
		return KotlinFQN(pkgDecl, container, symbol)
	case ".scala":
		return ScalaFQN(pkgDecl, container, symbol)
	case ".rb":
		return RubyFQN(fc.rootDir, fc.filePath, container, symbol)
	case ".php":
		return PhpFQN(pkgDecl, container, symbol)
	case ".ex", ".exs":
		return ElixirFQN(fc.rootDir, fc.filePath, container, symbol)
	case ".swift":
		return SwiftFQN(fc.rootDir, fc.filePath, container, symbol)
	default:
		return symbol
	}
}

// scanContainersFor runs container queries and returns all class/struct/impl/etc. blocks.
func scanContainersFor(fc *fileCtx, root *sitter.Node) []containerDef {
	var result []containerDef
	seen := map[span]bool{}
	for _, spec := range containerQueriesFor(fc.ext) {
		fc.each(root, spec.q, func(captured map[string]*sitter.Node) {
			def := captured["def"]
			at := spanOf(def)
			if seen[at] {
				return // the more particular query before this one had it
			}
			seen[at] = true
			result = append(result, containerDef{
				name:     captured["name"].Content(fc.src),
				kind:     spec.kind,
				def:      def,
				at:       at,
				emitNode: spec.emitNode,
			})
		})
	}
	return result
}

func containerSpans(containers []containerDef) []span {
	out := make([]span, len(containers))
	for i, c := range containers {
		out[i] = c.at
	}
	return out
}

func nodeSpans(nodes []Node) []span {
	out := make([]span, len(nodes))
	for i, n := range nodes {
		out[i] = span{n.start, n.end}
	}
	return out
}

func (fc *fileCtx) newNode(fqn, shortName, kind string, def *sitter.Node) Node {
	fc.read.Keep(len(fqn) + len(shortName) + nodeSize)
	return Node{
		FQN:       fqn,
		ShortName: shortName,
		Kind:      kind,
		LineStart: int(def.StartPoint().Row) + 1,
		LineEnd:   int(def.EndPoint().Row) + 1,
		start:     def.StartByte(),
		end:       def.EndByte(),
	}
}

// nodeSize is about what a node or an edge takes beside its names.
const nodeSize = 128

// keepNames is newNode's and addEdge's count for those with no tree at hand:
// of a node or an edge, with the names written for it.
func keepNames(ctx context.Context, names ...string) error {
	n := nodeSize
	for _, name := range names {
		n += len(name)
	}
	return treeparse.Keep(ctx, n)
}

func (fc *fileCtx) addEdge(edges []Edge, e Edge) []Edge {
	fc.read.Keep(len(e.TargetFQN) + nodeSize)
	return append(edges, e)
}

// addComplexity counts the decision nodes in the definitions of the nodes.
func (fc *fileCtx) addComplexity(root *sitter.Node, nodes []Node, defs []*sitter.Node) {
	counts := complexities(fc.read, root, complexityTypesFor(fc.ext), defs)
	for i, d := range defs {
		nodes[i].Complexity = counts[d]
	}
}

// fqnAround returns the FQN of the innermost of the nodes around at, or "": a
// call in a method is the method's, not its class's. symbols are their spans.
func fqnAround(symbols *spans, nodes []Node, at *sitter.Node) string {
	if i := symbols.around(at.StartByte()); i >= 0 {
		return nodes[i].FQN
	}
	return ""
}

// importTarget is what an import names, as the graph would name it: without
// quotes or brackets, and a relative Python module by its place in the
// workspace.
func importTarget(fc *fileCtx, raw string) string {
	switch fc.ext {
	case ".ts", ".tsx", ".js", ".jsx":
		return strings.Trim(raw, `"'`+"`")
	case ".c", ".h", ".cpp", ".cc", ".cxx", ".hpp":
		return strings.Trim(raw, `"<>`)
	case ".py":
		if !strings.HasPrefix(raw, ".") {
			return raw
		}
		module := strings.TrimLeft(raw, ".")
		pkg := strings.Split(PyPackageFQN(fc.rootDir, fc.filePath), ".")
		pkg = pkg[:max(0, len(pkg)-(len(raw)-len(module)))]
		if module != "" {
			pkg = append(pkg, module)
		}
		return strings.Join(pkg, ".")
	case ".scala":
		// import a.b.C · a.b._ · a.b.* · a.b.{C, D => E}
		path := strings.TrimSpace(strings.TrimPrefix(raw, "import"))
		path, _, _ = strings.Cut(path, "{")
		path = strings.TrimSpace(path)
		for _, all := range []string{"._", ".*"} {
			path = strings.TrimSuffix(path, all)
		}
		return strings.TrimSuffix(path, ".")
	default:
		return raw
	}
}

// ---- Complexity ----

func complexityTypesFor(ext string) map[string]bool {
	switch ext {
	case ".go":
		return map[string]bool{
			"if_statement":          true,
			"for_statement":         true,
			"switch_statement":      true,
			"type_switch_statement": true,
			"select_statement":      true,
			"case_clause":           true,
		}
	case ".ts", ".tsx", ".js", ".jsx":
		return map[string]bool{
			"if_statement":       true,
			"for_statement":      true,
			"for_in_statement":   true,
			"for_of_statement":   true,
			"while_statement":    true,
			"do_statement":       true,
			"switch_case":        true,
			"catch_clause":       true,
			"ternary_expression": true,
		}
	case ".py":
		return map[string]bool{
			"if_statement":    true,
			"elif_clause":     true,
			"for_statement":   true,
			"while_statement": true,
			"except_clause":   true,
			"with_statement":  true,
		}
	case ".rs":
		return map[string]bool{
			"if_expression":        true,
			"if_let_expression":    true,
			"for_expression":       true,
			"while_expression":     true,
			"while_let_expression": true,
			"loop_expression":      true,
			"match_arm":            true,
		}
	case ".java":
		return map[string]bool{
			"if_statement":           true,
			"for_statement":          true,
			"enhanced_for_statement": true,
			"while_statement":        true,
			"do_statement":           true,
			"catch_clause":           true,
			"switch_label":           true,
			"conditional_expression": true,
		}
	case ".c", ".h", ".cpp", ".cc", ".cxx", ".hpp":
		return map[string]bool{
			"if_statement":           true,
			"for_statement":          true,
			"while_statement":        true,
			"do_statement":           true,
			"case_statement":         true,
			"conditional_expression": true,
		}
	case ".cs":
		return map[string]bool{
			"if_statement":           true,
			"for_statement":          true,
			"foreach_statement":      true,
			"while_statement":        true,
			"do_statement":           true,
			"switch_section":         true,
			"catch_clause":           true,
			"conditional_expression": true,
		}
	case ".kt", ".kts":
		return map[string]bool{
			"if_expression":      true,
			"for_statement":      true,
			"while_statement":    true,
			"do_while_statement": true,
			"when_entry":         true,
			"catch_block":        true,
		}
	case ".scala":
		return map[string]bool{
			"if_expression":    true,
			"for_expression":   true,
			"while_expression": true,
			"case_clause":      true,
			"catch_clause":     true,
		}
	case ".rb":
		return map[string]bool{
			"if":     true,
			"elsif":  true,
			"unless": true,
			"while":  true,
			"until":  true,
			"for":    true,
			"when":   true,
			"rescue": true,
		}
	case ".php":
		return map[string]bool{
			"if_statement":           true,
			"for_statement":          true,
			"foreach_statement":      true,
			"while_statement":        true,
			"do_statement":           true,
			"switch_statement":       true,
			"catch_clause":           true,
			"conditional_expression": true,
		}
	case ".ex", ".exs":
		return map[string]bool{
			"if":     true,
			"unless": true,
			"cond":   true,
			"case":   true,
		}
	case ".swift":
		return map[string]bool{
			"if_statement":           true,
			"guard_statement":        true,
			"for_statement":          true,
			"while_statement":        true,
			"repeat_while_statement": true,
			"switch_statement":       true,
			"catch_block":            true,
			"if_expression":          true,
			"switch_expression":      true,
		}
	}
	return nil
}

// ---- Go-specific helpers ----

func inferGoKind(defNode *sitter.Node) string {
	switch defNode.Type() {
	case "function_declaration":
		return "func"
	case "method_declaration":
		return "method"
	case "type_spec":
		typNode := defNode.ChildByFieldName("type")
		if typNode != nil {
			switch typNode.Type() {
			case "struct_type":
				return "struct"
			case "interface_type":
				return "interface"
			}
		}
		return "type"
	default:
		return "symbol"
	}
}

func extractGoReceiverType(recvNode *sitter.Node, src []byte) string {
	for i := 0; i < int(recvNode.NamedChildCount()); i++ {
		paramDecl := recvNode.NamedChild(i)
		if paramDecl.Type() == "parameter_declaration" {
			typNode := paramDecl.ChildByFieldName("type")
			if typNode != nil {
				if typNode.Type() == "pointer_type" {
					typNode = typNode.NamedChild(0)
				}
				if typNode != nil && typNode.Type() == "type_identifier" {
					return typNode.Content(src)
				}
			}
		}
	}
	return ""
}

// scanGoImportMap returns alias → import path. "_" imports are omitted from
// the alias map but still recorded by the caller via a full walk if needed;
// blank imports are skipped for call qualification.
func scanGoImportMap(fc *fileCtx, root *sitter.Node) map[string]string {
	out := map[string]string{}
	fc.each(root, goImportQuery, func(captured map[string]*sitter.Node) {
		spec := captured["spec"]
		pathNode := spec.ChildByFieldName("path")
		if pathNode == nil {
			return
		}
		importPath := strings.Trim(pathNode.Content(fc.src), `"`)
		if importPath == "" {
			return
		}
		alias := ""
		if name := spec.ChildByFieldName("name"); name != nil {
			switch name.Type() {
			case "dot":
				alias = "."
			case "blank_identifier":
				return
			default:
				alias = name.Content(fc.src)
			}
		}
		if alias == "" {
			alias = defaultImportAlias(importPath)
		}
		out[alias] = importPath
	})
	return out
}

func defaultImportAlias(importPath string) string {
	base := importPath
	if i := strings.LastIndex(importPath, "/"); i >= 0 {
		base = importPath[i+1:]
	}
	// github.com/foo/bar/v2 → bar
	if len(base) > 1 && base[0] == 'v' && base[1] >= '0' && base[1] <= '9' {
		rest := importPath[:strings.LastIndex(importPath, "/")]
		if j := strings.LastIndex(rest, "/"); j >= 0 {
			base = rest[j+1:]
		}
	}
	return base
}

func localNameIndex(nodes []Node) map[string]string {
	out := make(map[string]string, len(nodes))
	for _, n := range nodes {
		if n.Kind == "package" || n.ShortName == "" {
			continue
		}
		out[n.ShortName] = n.FQN
		if i := strings.LastIndex(n.ShortName, "."); i >= 0 {
			out[n.ShortName[i+1:]] = n.FQN
		}
	}
	return out
}

func isGoExternalImport(importPath, modulePath string) bool {
	if modulePath != "" && (importPath == modulePath || strings.HasPrefix(importPath, modulePath+"/")) {
		return false
	}
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".")
}

// qualifyGoRef maps a call/type identifier (+ optional selector operand) to a
// best-effort FQN. Unresolved method-on-variable calls stay as the short name
// for phase-2 unique linking.
func qualifyGoRef(name, operand string, imports map[string]string, pkgFQN string, local map[string]string, modulePath string) (string, bool) {
	if operand == "" {
		if fqn, ok := local[name]; ok {
			return fqn, false
		}
		if goBuiltins[name] {
			return name, true
		}
		if pkgFQN != "" {
			return pkgFQN + "." + name, false
		}
		return name, false
	}
	if path, ok := imports[operand]; ok {
		fqn := path + "." + name
		return fqn, isGoExternalImport(path, modulePath)
	}
	if fqn, ok := local[operand+"."+name]; ok {
		return fqn, false
	}
	if typeFQN, ok := local[operand]; ok {
		return typeFQN + "." + name, false
	}
	return name, false
}

func scanGoInstantiates(fc *fileCtx, root *sitter.Node, nodes []Node, symbols *spans, imports map[string]string, pkgFQN string, local map[string]string) []Edge {
	var edges []Edge
	for _, q := range goInstantiateQueries {
		fc.each(root, q, func(captured map[string]*sitter.Node) {
			src := fqnAround(symbols, nodes, captured["lit"])
			if src == "" {
				return
			}
			pkg := ""
			if p := captured["pkg"]; p != nil {
				pkg = p.Content(fc.src)
			}
			tgt, ext := qualifyGoRef(captured["type"].Content(fc.src), pkg, imports, pkgFQN, local, fc.modulePath)
			edges = fc.addEdge(edges, Edge{SourceFQN: src, TargetFQN: tgt, Relation: "instantiates", IsExternal: ext})
		})
	}
	return edges
}
