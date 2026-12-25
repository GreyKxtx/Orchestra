package ckg

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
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
)

// LanguageFromExt maps file extension to the language name stored in the DB.
func LanguageFromExt(ext string) string {
	switch strings.ToLower(strings.TrimSpace(ext)) {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".ts", ".mts", ".cts":
		return "typescript"
	case ".tsx":
		return "tsx"
	case ".js", ".mjs", ".cjs":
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

// grammarExt is the extension whose rules a file is read by: how a script is
// loaded, which the m and the c of .mjs and .cts tell, changes nothing in how
// it is written.
func grammarExt(name string) string {
	switch ext := strings.ToLower(filepath.Ext(name)); ext {
	case ".mjs", ".cjs":
		return ".js"
	case ".mts", ".cts":
		return ".ts"
	default:
		return ext
	}
}

// fileCtx holds parsing context for a single source file.
type fileCtx struct {
	ext        string // of grammarExt
	modulePath string // Go: module path; Rust: crate name; others: unused
	rootDir    string
	filePath   string
	src        []byte
	lang       *sitter.Language
	imports    []Import // importsOf
}

// containerDef represents a named block (class/struct/impl/interface/enum/trait)
// that can contain method definitions.
type containerDef struct {
	name     string
	kind     string
	def      *sitter.Node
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
		return golang.GetLanguage()
	case ".ts", ".mts", ".cts":
		return typescript.GetLanguage()
	case ".tsx":
		return tsx.GetLanguage()
	case ".js", ".mjs", ".cjs", ".jsx":
		return javascript.GetLanguage()
	case ".py":
		return python.GetLanguage()
	case ".rs":
		return rust.GetLanguage()
	case ".java":
		return java.GetLanguage()
	case ".c", ".h":
		return c.GetLanguage()
	case ".cpp", ".cc", ".cxx", ".hpp":
		return cpp.GetLanguage()
	case ".cs":
		return csharp.GetLanguage()
	case ".kt", ".kts":
		return kotlin.GetLanguage()
	case ".scala":
		return scala.GetLanguage()
	case ".rb":
		return ruby.GetLanguage()
	case ".php":
		return php.GetLanguage()
	case ".ex", ".exs":
		return elixir.GetLanguage()
	case ".swift":
		return swift.GetLanguage()
	default:
		return nil
	}
}

// ParseFile parses a source file and returns nodes, edges, pkgName, and error.
//   - modulePath: Go module path or Rust crate name; empty for other languages.
//   - rootDir: absolute workspace root.
//   - filePath: absolute path to the source file.
func ParseFile(ctx context.Context, modulePath, rootDir, filePath string) ([]Node, []Edge, string, error) {
	src, err := os.ReadFile(filePath)
	if err != nil {
		return nil, nil, "", err
	}
	return ParseSource(ctx, modulePath, rootDir, filePath, src)
}

// ParseSource is ParseFile for content that is not on disk — a turn's staged
// version of filePath (LLM-11). filePath still names the file: its extension
// picks the language, its directory the package.
func ParseSource(ctx context.Context, modulePath, rootDir, filePath string, src []byte) ([]Node, []Edge, string, error) {
	f, err := parseSource(ctx, modulePath, rootDir, filePath, src)
	return f.nodes, f.edges, f.pkgName, err
}

// parseSource is ParseSource with everything the graph keeps of a file.
func parseSource(ctx context.Context, modulePath, rootDir, filePath string, src []byte) (f parsedFile, err error) {
	ext := grammarExt(filePath)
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

	tree, err := parseTree(ctx, ext, src)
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
	}
	root := tree.RootNode()

	fc.imports = importsOf(fc, root)
	f.imports = fc.imports
	if ext == ".go" {
		f.nodes, f.edges, f.pkgName, err = parseGoFile(ctx, fc, root)
	} else {
		f.nodes, f.edges, f.pkgName, err = parseGenericFile(ctx, fc, root)
	}
	return f, err
}

// ---- Go-specific parsing ----

func parseGoFile(_ context.Context, fc *fileCtx, root *sitter.Node) ([]Node, []Edge, string, error) {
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

	ctypes := complexityTypesFor(".go")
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
			n := newNode(GoFQN(fc.modulePath, fc.rootDir, fc.filePath, recvType, name), shortName, inferGoKind(def), def)
			n.Package = pkgName
			n.Complexity = countComplexity(def, ctypes)
			nodes = append(nodes, n)
		})
	}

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
			on := captured["operand"]
			if on == nil && goBuiltins[calledName] {
				return
			}
			// x.handlers[i](v), where x is no package, calls an element of a field.
			inPackage := on != nil && on.Type() == "package_identifier"
			if inPackage && importMap[on.Content(fc.src)] == "" {
				return
			}
			sourceFQN := findEnclosingFQN(nodes, captured["call"])
			if sourceFQN == "" {
				return
			}
			// What is called on a field, a result or an index, x.y.Name(), is a
			// method of a type not known here, as on a variable: its bare name.
			tgt, ext := calledName, false
			if on == nil {
				tgt, ext = qualifyGoRef(calledName, "", importMap, pkgFQN, local, fc.modulePath)
			} else if inPackage || on.Type() == "identifier" {
				tgt, ext = qualifyGoRef(calledName, on.Content(fc.src), importMap, pkgFQN, local, fc.modulePath)
			}
			edges = append(edges, Edge{SourceFQN: sourceFQN, TargetFQN: tgt, Relation: "calls", IsExternal: ext})
		})
	}

	edges = append(edges, scanGoInstantiates(fc, root, nodes, importMap, pkgFQN, local)...)

	return nodes, edges, pkgName, nil
}

// ---- Generic polyglot parsing ----

func parseGenericFile(ctx context.Context, fc *fileCtx, root *sitter.Node) ([]Node, []Edge, string, error) {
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

	// Emit container nodes (struct, interface, type).
	for _, c := range containers {
		if c.emitNode {
			nodes = append(nodes, newNode(fileSymFQN(fc, pkgDecl, "", c.name), c.name, c.kind, c.def))
		}
	}

	// Scan function/method definitions.
	ctypes := complexityTypesFor(fc.ext)
	defined := map[uint32]bool{} // where the definitions' own names are
	for _, spec := range defQueriesFor(fc.ext) {
		fc.each(root, spec.q, func(captured map[string]*sitter.Node) {
			def, name := captured["def"], captured["name"].Content(fc.src)
			defined[captured["name"].StartByte()] = true
			container := findContainerAt(containers, def)
			if c := captured["container"]; c != nil {
				container = c.Content(fc.src)
			}
			shortName, kind := name, spec.kind
			if container != "" {
				shortName = container + "." + name
				kind = "method"
			}
			n := newNode(fileSymFQN(fc, pkgDecl, container, name), shortName, kind, def)
			n.Complexity = countComplexity(def, ctypes)
			nodes = append(nodes, n)
		})
	}

	// Import edges.
	aliases := map[string]string{} // Elixir: the last segment of an imported module → its name
	imported := func(target string) {
		if target != "" {
			edges = append(edges, Edge{SourceFQN: pkgFQN, TargetFQN: target, Relation: "imports"})
			aliases[lastDotSegment(target)] = target
		}
	}
	for _, q := range importQueriesFor(fc.ext) {
		fc.each(root, q, func(captured map[string]*sitter.Node) { imported(importTarget(fc, captured["path"].Content(fc.src))) })
	}
	if isScript(fc.ext) {
		for _, i := range fc.imports {
			if !i.Untold() {
				imported(i.Raw)
			}
		}
	}

	// Call edges.
	for _, q := range callQueriesFor(fc.ext) {
		fc.each(root, q, func(captured map[string]*sitter.Node) {
			if defined[captured["called_name"].StartByte()] {
				return // the head of an Elixir definition reads as a call
			}
			sourceFQN := findEnclosingFQN(nodes, captured["call"])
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
			edges = append(edges, Edge{SourceFQN: sourceFQN, TargetFQN: target, Relation: "calls"})
		})
	}

	// A component's className and the stylesheets it imports (web_jsx.go).
	if isScript(fc.ext) {
		styleNodes, styleEdges := jsxStyleLinks(ctx, fc, root, pkgFQN)
		nodes = append(nodes, styleNodes...)
		edges = append(edges, styleEdges...)
	}

	return nodes, edges, pkgDecl, nil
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
	seen := map[[2]uint32]bool{}
	for _, spec := range containerQueriesFor(fc.ext) {
		fc.each(root, spec.q, func(captured map[string]*sitter.Node) {
			def := captured["def"]
			span := [2]uint32{def.StartByte(), def.EndByte()}
			if seen[span] {
				return // the more particular query before this one had it
			}
			seen[span] = true
			result = append(result, containerDef{
				name:     captured["name"].Content(fc.src),
				kind:     spec.kind,
				def:      def,
				emitNode: spec.emitNode,
			})
		})
	}
	return result
}

// findContainerAt returns the name of the innermost container around def, or "".
func findContainerAt(containers []containerDef, def *sitter.Node) string {
	best, bestStart := "", -1
	for _, c := range containers {
		if start := int(c.def.StartByte()); start <= int(def.StartByte()) && def.EndByte() <= c.def.EndByte() && start > bestStart {
			best, bestStart = c.name, start
		}
	}
	return best
}

func newNode(fqn, shortName, kind string, def *sitter.Node) Node {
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

// findEnclosingFQN returns the FQN of the innermost symbol around at, or "":
// a call in a method is the method's, not its class's.
func findEnclosingFQN(nodes []Node, at *sitter.Node) string {
	best := -1
	pos := at.StartByte()
	for i, n := range nodes {
		if pos < n.start || pos >= n.end {
			continue
		}
		if best < 0 || n.end-n.start <= nodes[best].end-nodes[best].start {
			best = i
		}
	}
	if best < 0 {
		return ""
	}
	return nodes[best].FQN
}

// importTarget is what an import names, as the graph would name it: without
// quotes or brackets, and a relative Python module by its place in the
// workspace.
func importTarget(fc *fileCtx, raw string) string {
	switch fc.ext {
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

// countComplexity counts the decision nodes in a definition whose type is in kinds.
func countComplexity(def *sitter.Node, kinds map[string]bool) int {
	if len(kinds) == 0 {
		return 0
	}
	count := 0
	walkTree(def, func(n *sitter.Node) {
		if kinds[n.Type()] {
			count++
		}
	})
	return count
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

func localNameIndex(nodes []Node) map[string]Node {
	out := make(map[string]Node, len(nodes))
	for _, n := range nodes {
		if n.Kind != "package" && n.ShortName != "" {
			out[n.ShortName] = n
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
func qualifyGoRef(name, operand string, imports map[string]string, pkgFQN string, local map[string]Node, modulePath string) (string, bool) {
	if operand == "" {
		if n, ok := local[name]; ok {
			return n.FQN, false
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
	if n, ok := local[operand+"."+name]; ok {
		return n.FQN, false
	}
	if n, ok := local[operand]; ok && n.Kind != "func" {
		return n.FQN + "." + name, false
	}
	return name, false
}

func scanGoInstantiates(fc *fileCtx, root *sitter.Node, nodes []Node, imports map[string]string, pkgFQN string, local map[string]Node) []Edge {
	var edges []Edge
	for _, q := range goInstantiateQueries {
		fc.each(root, q, func(captured map[string]*sitter.Node) {
			src := findEnclosingFQN(nodes, captured["lit"])
			if src == "" {
				return
			}
			pkg := ""
			if p := captured["pkg"]; p != nil {
				pkg = p.Content(fc.src)
			}
			tgt, ext := qualifyGoRef(captured["type"].Content(fc.src), pkg, imports, pkgFQN, local, fc.modulePath)
			edges = append(edges, Edge{SourceFQN: src, TargetFQN: tgt, Relation: "instantiates", IsExternal: ext})
		})
	}
	return edges
}
