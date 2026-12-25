package ckg

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	sitter "github.com/smacker/go-tree-sitter"
)

// What Impact did not follow (Impact.NotFollowed).
const (
	// NotFollowedCallsByName: a call to a name that changed, in a file that
	// has no import to say whose it is. It may go through an interface or a
	// variable of the type, or be to another symbol altogether, the one the
	// graph ties it to among them.
	NotFollowedCallsByName = "calls_by_name"
	// NotFollowedCallersAsValues: a caller is listed, and who takes the caller
	// for a value (a handler, a callback), or calls it outside any symbol, was
	// not looked for.
	NotFollowedCallersAsValues = "callers_as_values"
	// NotFollowedInterfaces: a method went or has another signature, and its
	// type may no longer be what some interface asks for.
	NotFollowedInterfaces = "interfaces"
	// NotFollowedRenamedExport: a file passes on what changed under another
	// name.
	NotFollowedRenamedExport = "renamed_export"
	// NotFollowedLanguage: imports are not linked in the language, or it is not
	// read at all.
	NotFollowedLanguage = "language"
	// NotFollowedDataFile: who reads a file that is not code is not known.
	NotFollowedDataFile = "data_file"
	// NotFollowedModuleFile: a file that says what the project is made of, or
	// how imports are read, changed: it may touch every file.
	NotFollowedModuleFile = "module_file"
	// NotFollowedGoEmbed: a go:embed line changed.
	NotFollowedGoEmbed = "go_embed"
	// NotFollowedReadInPart: a changed file has errors of syntax, and symbols
	// after one may have been taken for removed.
	NotFollowedReadInPart = "read_in_part"
	// NotFollowedSearchCut: there were more files to look for a name in than
	// are looked at, or one could not be read.
	NotFollowedSearchCut = "search_cut"
)

// maxImpactSearched is in how many files names are looked for.
const maxImpactSearched = 1000

// moduleFiles say what a project is made of, or how its imports are read.
var moduleFiles = map[string]bool{
	"go.mod": true, "go.work": true, "package.json": true, "jsconfig.json": true, "cargo.toml": true, "pyproject.toml": true,
	"setup.cfg": true, "pom.xml": true, "build.gradle": true, "settings.gradle": true, "composer.json": true, "gemfile": true,
	"cmakelists.txt": true, "makefile": true, "mix.exs": true, "package.swift": true,
}

func isModuleFile(rel string) bool {
	name := strings.ToLower(path.Base(rel))
	return moduleFiles[name] || path.Ext(name) == ".csproj" || strings.HasPrefix(name, "tsconfig") && path.Ext(name) == ".json"
}

// ---- calls that have only a name ----

// impactByNameQuery finds the calls to the names it is given, as a JSON list,
// that no symbol was found for, and those tied to a symbol of that name: the
// only one on the caller's side, by called_as, or, for a call through a field,
// the function of the caller's own Go package. Those come with their target.
const impactByNameQuery = `
	WITH want(name) AS (SELECT value FROM json_each(?1))
	SELECT c.name, c.target, n.short_name, f.path, f.language, COALESCE(f.package, '')
	FROM (
		SELECT w.name, e.source_id, '' AS target, 'open' AS how, e.is_external FROM want w CROSS JOIN edges e ON e.target_fqn = w.name
		 WHERE e.target_id IS NULL AND e.relation IN ('calls', 'instantiates')
		UNION ALL
		SELECT w.name, e.source_id, e.target_fqn, 'tied', 0 FROM want w CROSS JOIN edges e ON e.called_as = w.name
		 WHERE e.target_id IS NOT NULL AND e.relation IN ('calls', 'instantiates')
		UNION ALL
		SELECT w.name, e.source_id, e.target_fqn, 'package', 0 FROM want w CROSS JOIN edges e ON e.target_fqn = w.name
		 WHERE e.target_id IS NOT NULL AND e.called_as IS NULL AND e.relation = 'calls'
	) c CROSS JOIN nodes n ON n.id = c.source_id CROSS JOIN files f ON f.id = n.file_id
	WHERE CASE c.how
		WHEN 'open' THEN c.is_external = 0 OR f.language <> 'go'
		WHEN 'package' THEN f.language = 'go' AND f.package_fqn <> '' AND substr(c.name, 1, length(f.package_fqn) + 1) = f.package_fqn || '.'
		ELSE 1 END
	ORDER BY f.path, n.line_start, n.fqn, c.target`

// namedCall is a call that has the name of a symbol asked for, and nothing says
// that it is to that one.
type namedCall struct {
	name, caller, file, lang, pkg string
	tied                          bool // to another symbol
}

// calledByName notes who calls a name that is a symbol's of the level, where
// the graph does not know that it is that one: as possible where the caller's
// file is of the symbol's package or imports it, and as not followed elsewhere.
// Calls to what was seen are in the walk.
func (w *impactWalk) calledByName(ctx context.Context, level []impactCaller, seen map[string]bool, depth int) error {
	byName := map[string][]impactCaller{}
	for _, s := range level {
		// A Go function is called by its full name: a bare one is a method.
		if s.name == "" || isGo(s.file) && !strings.Contains(s.name, ".") {
			continue
		}
		name := lastDotSegment(s.name)
		byName[name] = append(byName[name], s)
	}
	if len(byName) == 0 {
		return ctx.Err()
	}
	if err := w.readFiles(ctx); err != nil {
		return err
	}
	calls, err := w.namedCalls(ctx, byName, seen)
	if err != nil {
		return err
	}
	for _, c := range calls {
		if err := ctx.Err(); err != nil {
			return err
		}
		near, far := w.whose(byName[c.name], c)
		if near && w.files[c.file] != nil || !near && (!far || w.diff.notFollowed[NotFollowedCallsByName]) {
			continue
		}
		if c.tied && hasReceivers[c.lang] {
			// A plain call is to the symbol it is tied to; one through a value
			// may not be.
			through, err := w.callsThrough(ctx, c.file, c.name)
			if err != nil {
				return err
			}
			if !through {
				continue
			}
		}
		if !near {
			w.diff.notFollowed[NotFollowedCallsByName] = true
		} else if !w.mayReach(c.file, depth, "calls", c.caller) {
			w.stopped = true
			return nil
		}
	}
	return nil
}

func (w *impactWalk) namedCalls(ctx context.Context, byName map[string][]impactCaller, seen map[string]bool) ([]namedCall, error) {
	names := map[string]string{} // as a call has it → the bare one
	for name, symbols := range byName {
		names[name] = name
		if slices.ContainsFunc(symbols, func(s impactCaller) bool { return isGo(s.file) }) {
			for _, pkg := range w.goNames {
				names[pkg+"."+name] = name // how a call through a field, x.y.Name(), is written down
			}
		}
	}
	list, err := json.Marshal(slices.Sorted(maps.Keys(names)))
	if err != nil {
		return nil, err
	}
	rows, err := w.o.store.q(ctx).QueryContext(ctx, impactByNameQuery, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var calls []namedCall
	for rows.Next() {
		var c namedCall
		var as, target string
		if err := rows.Scan(&as, &target, &c.caller, &c.file, &c.lang, &c.pkg); err != nil {
			return nil, err
		}
		if w.diff.paths[c.file] || seen[target] {
			continue
		}
		c.name, c.tied = names[as], target != ""
		if c.tied && as != c.name {
			c.caller = "" // it may be the one that calls the function
		}
		calls = append(calls, c)
	}
	return calls, rows.Err()
}

// whose says whether a call can be to one of the symbols of its name: near, its
// file is of the symbol's package or imports it; far, nothing says so.
func (w *impactWalk) whose(symbols []impactCaller, c namedCall) (near, far bool) {
	for _, s := range symbols {
		lang := LanguageFromExt(path.Ext(s.file))
		if languageFamily(lang) != languageFamily(c.lang) {
			continue
		}
		near = c.file == s.file || c.pkg != "" && c.pkg == w.packages[s.file] && (lang != "go" || path.Dir(c.file) == path.Dir(s.file))
		if lang == "go" {
			if !near && !exported(c.name) {
				continue
			}
			near = near || w.importsGo[path.Dir(s.file)][c.file]
		} else if !near {
			_, near = w.importersOf(s.file)[c.file]
		}
		if near {
			return true, false
		}
		far = true
	}
	return false, far
}

// hasReceivers are the languages where a method is called on something: in the
// others its bare name is enough.
var hasReceivers = map[string]bool{"go": true, "typescript": true, "tsx": true, "javascript": true, "jsx": true, "python": true}

// callsThrough reports whether a file calls a name on something: x.Name().
func (w *impactWalk) callsThrough(ctx context.Context, file, name string) (bool, error) {
	src := w.text(file)
	if nextWord(src, name, 0) < 0 {
		return false, nil
	}
	found, err := w.o.namesIn(ctx, file, src, []soughtName{{name: name, called: true}})
	return len(found) > 0, err
}

func exported(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}

// ---- who imports a file ----

// readFiles reads which files there are and what they import, once.
func (w *impactWalk) readFiles(ctx context.Context) error {
	if w.packages != nil {
		return nil
	}
	links, err := w.o.importLinks(ctx)
	if err != nil {
		return err
	}
	w.importsGo, w.imports = map[string]map[string]bool{}, map[string][]string{}
	for _, l := range links { // by path
		if l.State != ImportLinked {
			continue
		}
		if l.Language == "go" {
			if w.importsGo[l.Target] == nil {
				w.importsGo[l.Target] = map[string]bool{}
			}
			w.importsGo[l.Target][l.File] = true
		} else if had := w.imports[l.Target]; len(had) == 0 || had[len(had)-1] != l.File {
			w.imports[l.Target] = append(had, l.File)
		}
	}
	w.packages = map[string]string{}
	goNames := map[string]bool{}
	rows, err := w.o.store.q(ctx).QueryContext(ctx, `SELECT path, language, COALESCE(package, ''), COALESCE(package_fqn, '') FROM files`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var file, lang, pkg, fqn string
		if err := rows.Scan(&file, &lang, &pkg, &fqn); err != nil {
			return err
		}
		w.packages[file] = pkg
		if lang == "go" {
			goNames[fqn] = true
		}
	}
	w.goNames = slices.Sorted(maps.Keys(goNames))
	return rows.Err()
}

// importersOf are the files that import one that is not Go's, at 1, and those
// that import it through a file that passes its names on, further.
func (w *impactWalk) importersOf(file string) map[string]int {
	if got, ok := w.through[file]; ok {
		return got
	}
	out := map[string]int{}
	level := []string{file}
	for depth := 1; len(level) > 0; depth++ {
		var next []string
		for _, f := range level {
			for _, importer := range w.imports[f] {
				if _, ok := out[importer]; ok || importer == file {
					continue
				}
				out[importer] = depth
				if len(w.imports[importer]) > 0 && w.passesOn(importer) {
					next = append(next, importer)
				}
			}
		}
		level = next
	}
	w.through[file] = out
	return out
}

var (
	reExports       = regexp.MustCompile(`(?m)^\s*export\s*(?:type\s*)?[*{]|\bmodule\.exports\b`)
	renamesExports  = regexp.MustCompile(`(?m)^\s*export\s*(?:type\s*)?\{[^}]*\sas\s`)
	exportsUnnamed  = regexp.MustCompile(`(?m)^\s*export\s+(?:default\b|=)|\bas\s+default\b|\bmodule\.exports\s*=`)
	importsAllNames = regexp.MustCompile(`(?m)^\s*from\s+\S+\s+import\s+\*`)
)

// passesOn reports a file whose importers get at what it imports: one that
// exports what others define, a Python package's __init__.
func (w *impactWalk) passesOn(file string) bool {
	src := w.text(file)
	if path.Ext(file) == ".py" {
		return path.Base(file) == "__init__.py" || importsAllNames.Match(src)
	}
	if renamesExports.Match(src) {
		w.diff.notFollowed[NotFollowedRenamedExport] = true
	}
	return reExports.Match(src)
}

// text is a file as it is on disk; nil, and said, when it cannot be read.
func (w *impactWalk) text(file string) []byte {
	if src, ok := w.texts[file]; ok {
		return src
	}
	var src []byte
	if len(w.texts) < maxImpactSearched {
		src, _ = w.o.scanner.readFile(filepath.Join(w.o.root, filepath.FromSlash(file)))
	}
	if src == nil {
		w.diff.notFollowed[NotFollowedSearchCut] = true
	}
	w.texts[file] = src
	return src
}

// ---- names looked for in the text ----

// soughtName is a name to look for in a file.
type soughtName struct {
	name          string
	plain, member bool // on its own; after a dot, or as a field
	key           bool // on its own as the key of a literal alone: a field
	called        bool // where it is called on something, and nowhere else
	values        bool // not where a symbol calls it: the graph has these calls
	anyName       bool // under whatever name the file gives it
	possible      bool
	via           string
}

// sought says in which files the names the changes declare are looked for. In
// Go, those of the package see its constants, variables, types and fields
// without an import. A function can be taken for a value anywhere it is seen;
// a method is also looked for where it is called, since the graph may have tied
// that call to another of the name.
func (w *impactWalk) sought(ctx context.Context) (map[string][]soughtName, error) {
	out := map[string][]soughtName{}
	if len(w.diff.declared) == 0 && len(w.diff.callables) == 0 {
		return out, nil
	}
	if err := w.readFiles(ctx); err != nil {
		return nil, err
	}
	inDir := map[string][]string{}
	for file := range w.packages {
		if isGo(file) {
			inDir[path.Dir(file)] = append(inDir[path.Dir(file)], file)
		}
	}
	neighbours := func(file string) (files []string) {
		for _, f := range inDir[path.Dir(file)] {
			if w.packages[f] == w.packages[file] {
				files = append(files, f)
			}
		}
		return files
	}
	for file, names := range w.diff.declared {
		for name, field := range names {
			for _, f := range neighbours(file) {
				out[f] = append(out[f], soughtName{name: name, plain: !field, member: field, key: field, via: "package"})
			}
		}
	}
	for file, symbols := range w.diff.callables {
		type callable struct {
			name   string
			method bool
		}
		names := map[callable]bool{}
		for name, method := range symbols {
			names[callable{lastDotSegment(name), method}] = true
		}
		if !isGo(file) {
			anyName := path.Ext(file) != ".py" && exportsUnnamed.Match(w.text(file))
			for f := range w.importersOf(file) {
				for c := range names {
					out[f] = append(out[f], soughtName{name: c.name, plain: true, member: true, values: !c.method, anyName: anyName, possible: true, via: "imports"})
				}
			}
			continue
		}
		for c := range names {
			for _, f := range neighbours(file) {
				out[f] = append(out[f], soughtName{name: c.name, plain: !c.method, member: c.method, values: !c.method, possible: true, via: "package"})
			}
			if !exported(c.name) {
				continue
			}
			for f := range w.importsGo[path.Dir(file)] {
				out[f] = append(out[f], soughtName{name: c.name, plain: !c.method, member: true, values: !c.method, possible: true, via: "imports"})
			}
		}
	}
	return out, nil
}

// search looks for the names and notes the files that have one.
func (w *impactWalk) search(ctx context.Context) error {
	sought, err := w.sought(ctx)
	if err != nil {
		return err
	}
	for _, file := range slices.Sorted(maps.Keys(sought)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if w.diff.paths[file] {
			continue
		}
		// What only may be is not looked for where it is known to be, or was
		// found possible already.
		known := w.files[file] != nil || w.possible[file] != nil
		names := slices.DeleteFunc(sought[file], func(n soughtName) bool { return n.possible && known })
		if len(names) == 0 {
			continue
		}
		src := w.text(file)
		names = slices.DeleteFunc(names, func(n soughtName) bool { return !n.anyName && nextWord(src, n.name, 0) < 0 })
		if len(names) == 0 {
			continue
		}
		slices.SortFunc(names, func(a, b soughtName) int { return strings.Compare(a.name, b.name) })
		found, err := w.o.namesIn(ctx, file, src, names)
		if err != nil {
			return err
		}
		for _, n := range found {
			room := false
			if n.possible {
				room = w.mayReach(file, 1, n.via, "")
			} else {
				room = w.reach(file, 1, n.via, n.name)
			}
			if !room {
				w.stopped = true
				return nil
			}
		}
	}
	return nil
}

// namesIn returns those of names that the syntax of a file has.
func (o *Orchestrator) namesIn(ctx context.Context, file string, src []byte, names []soughtName) ([]soughtName, error) {
	lang := sitterLanguageFor(strings.ToLower(path.Ext(file)))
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
	root := tree.RootNode()
	var symbols []Node
	inSymbol := func(n *sitter.Node) bool {
		if isGo(file) { // where only what stands at the top is a symbol
			for p := n.Parent(); p != nil; n, p = p, p.Parent() {
				if spanOf(p) == spanOf(root) {
					break
				}
			}
			return n.Type() == "function_declaration" || n.Type() == "method_declaration"
		}
		if symbols == nil {
			f, _ := o.parseSource(ctx, file, src, nil) // the file parsed just above
			symbols = append([]Node{{}}, f.nodes...)
		}
		return findEnclosingFQN(symbols, n) != ""
	}
	has := make([]bool, len(names))
	starts := []int{0} // of the lines
	for i, c := range src {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	point := func(at int) sitter.Point {
		row, ok := slices.BinarySearch(starts, at)
		if !ok {
			row--
		}
		return sitter.Point{Row: uint32(row), Column: uint32(at - starts[row])}
	}
	for i, s := range names {
		has[i] = s.anyName
		for at := nextWord(src, s.name, 0); at >= 0 && !has[i]; at = nextWord(src, s.name, at+1) {
			n := root.NamedDescendantForPointRange(point(at), point(at+len(s.name)))
			if n == nil || int(n.StartByte()) != at || int(n.EndByte()) != at+len(s.name) {
				continue
			}
			kind := n.Type()
			if !strings.HasSuffix(kind, "identifier") && !strings.HasSuffix(kind, "identifier_pattern") || kind == "package_identifier" {
				continue
			}
			if s.called {
				has[i] = isMember(n) && isCallee(n)
				continue
			}
			member := kind == "field_identifier" || kind == "property_identifier"
			if member && s.member || !member && (s.plain || s.key && isKey(n)) {
				// A plain call is tied to the right symbol; one on something may
				// not be.
				has[i] = !namesDefinition(n) && !((s.values || !isMember(n)) && isCallee(n) && inSymbol(n))
			}
		}
	}
	var out []soughtName
	for i, s := range names {
		if has[i] {
			out = append(out, s)
		}
	}
	return out, nil
}

// nextWord is where a name stands in the text as a word of its own, from from
// on; -1 when it does not.
func nextWord(src []byte, name string, from int) int {
	part := func(c byte) bool {
		return c == '_' || c == '$' || c >= 0x80 || '0' <= c && c <= '9' || 'a' <= c|0x20 && c|0x20 <= 'z'
	}
	for from <= len(src) {
		i := bytes.Index(src[from:], []byte(name))
		if i < 0 || name == "" {
			return -1
		}
		i += from
		end := i + len(name)
		if (i == 0 || !part(src[i-1])) && (end == len(src) || !part(src[end])) {
			return i
		}
		from = i + 1
	}
	return -1
}

// definitions are the syntax whose own name is a child of it.
var definitions = map[string]bool{
	"function_declaration": true, "method_declaration": true, "field_declaration": true, "method_elem": true, "method_spec": true,
	"type_spec": true, "type_alias": true, "const_spec": true, "var_spec": true, "parameter_declaration": true,
	"function_definition": true, "class_definition": true, "class_declaration": true, "method_definition": true,
}

// namesDefinition reports a name that is given there to something else.
func namesDefinition(n *sitter.Node) bool {
	p := n.Parent()
	if p == nil || !definitions[p.Type()] {
		return false
	}
	if n.Type() != "type_identifier" {
		return true
	}
	name := p.ChildByFieldName("name")
	return name != nil && spanOf(name) == spanOf(n)
}

// isKey reports the key of an element of a composite literal.
func isKey(n *sitter.Node) bool {
	if p := n.Parent(); p != nil && p.Type() == "literal_element" {
		n = p
	}
	p := n.Parent()
	return p != nil && p.Type() == "keyed_element" && spanOf(p.NamedChild(0)) == spanOf(n)
}

// isMember reports the name after the dot.
func isMember(n *sitter.Node) bool {
	p := n.Parent()
	if p == nil {
		return false
	}
	switch p.Type() {
	case "selector_expression", "member_expression", "attribute":
		return spanOf(p.NamedChild(int(p.NamedChildCount())-1)) == spanOf(n)
	}
	return false
}

// isCallee reports the name of what a call calls.
func isCallee(n *sitter.Node) bool {
	if isMember(n) {
		n = n.Parent()
	}
	p := n.Parent()
	if p == nil {
		return false
	}
	switch p.Type() {
	case "call_expression", "call", "new_expression":
		return spanOf(p.NamedChild(0)) == spanOf(n)
	}
	return false
}

// ---- names a Go file declares ----

// declaredNames are the names a piece of Go syntax declares that others can
// use, with the text of what each one is.
func declaredNames(n *sitter.Node, src []byte) map[string]string {
	out := map[string]string{}
	whole := ""
	if n.Type() == "const_declaration" && bytes.Contains(src[n.StartByte():n.EndByte()], []byte("iota")) {
		// What one is depends on where in the list it stands.
		whole = syntaxText(n, src)
	}
	var walk func(d *sitter.Node)
	walk = func(d *sitter.Node) {
		declares := false
		switch d.Type() {
		case "func_literal": // what is in one is its own
			return
		case "const_spec", "var_spec", "field_declaration", "method_elem", "method_spec", "type_alias", "type_spec":
			declares = true
		}
		for i := range int(d.NamedChildCount()) {
			c := d.NamedChild(i)
			if declares && strings.HasSuffix(c.Type(), "identifier") && namesDefinition(c) && c.Content(src) != "_" {
				out[c.Content(src)] += syntaxText(d, src) + whole
			}
			walk(c)
		}
	}
	walk(n)
	return out
}

func syntaxText(n *sitter.Node, src []byte) string {
	w := syntaxWriter{src: src, top: n}
	w.write(n, "", false)
	return w.String()
}
