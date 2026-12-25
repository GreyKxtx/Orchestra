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
	// NotFollowedCallsByName: a call to a name that changed, or a method of that
	// name as a value, in a file that has no import to say whose it is. It may go through an interface or a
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

// calledAlike are the symbols whose bare name a call may have, by that name.
func calledAlike(level []impactCaller) map[string][]impactCaller {
	byName := map[string][]impactCaller{}
	for _, s := range level {
		// A Go function is called by its full name: a bare one is a method.
		if s.name == "" || isGo(s.file) && !strings.Contains(s.name, ".") {
			continue
		}
		name := lastDotSegment(s.name)
		byName[name] = append(byName[name], s)
	}
	return byName
}

// calledByName notes who calls a name that is a symbol's of the level, where
// the graph does not know that it is that one: as possible where the caller's
// file is of the symbol's package or imports it, and as not followed elsewhere.
func (w *impactWalk) calledByName(ctx context.Context, l impactLevel, depth int) error {
	byName := calledAlike(l.of)
	type asked struct{ file, name string }
	type answer struct{ near, far bool }
	answers := map[asked]answer{} // the same for all the callers in a file
	for _, c := range l.calls {
		if err := ctx.Err(); err != nil {
			return err
		}
		a, ok := answers[asked{c.file, c.name}]
		if !ok {
			a.near, a.far = w.whose(byName[c.name], c)
			answers[asked{c.file, c.name}] = a
		}
		if a.near && w.files[c.file] != nil || !a.near && (!a.far || w.diff.notFollowed[NotFollowedCallsByName]) {
			continue
		}
		if c.tied && hasReceivers[c.lang] {
			// A plain call is to the symbol it is tied to; one through a value
			// may not be.
			uses, err := w.usesOf(ctx, c.file)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(uses[c.name], func(u nameUse) bool { return u.dotted && u.called }) {
				continue
			}
		}
		if !a.near {
			w.diff.notFollowed[NotFollowedCallsByName] = true
		} else if !w.mayReach(c.file, depth, "calls", c.caller) {
			w.stopped = true
			return nil
		}
	}
	return nil
}

// namedCalls are the calls that have the name of a symbol of the level, but for
// those to what was seen: these are in the walk.
func (w *impactWalk) namedCalls(ctx context.Context, level []impactCaller, seen map[string]bool) ([]namedCall, error) {
	byName := calledAlike(level)
	if len(byName) == 0 {
		return nil, ctx.Err()
	}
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

func exported(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}

// ---- who imports a file ----

// readFiles reads which files there are and what they import.
func (w *impactWalk) readFiles(ctx context.Context) error {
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
	if len(w.texts) == maxImpactSearched {
		w.cut = true
	} else {
		src, _ = w.o.scanner.readFile(filepath.Join(w.o.root, filepath.FromSlash(file)))
	}
	if src == nil {
		w.diff.notFollowed[NotFollowedSearchCut] = true
	}
	if !w.cut {
		w.texts[file] = src
	}
	return src
}

// ---- names looked for in the text ----

// soughtName is a name to look for in a file.
type soughtName struct {
	name          string
	plain, member bool // on its own; after a dot, or as a field
	key           bool // on its own as the key of a literal alone: a field
	dotted        bool // after a dot, called or not, and nowhere else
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
func (w *impactWalk) sought() map[string][]soughtName {
	out := map[string][]soughtName{}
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
	return out
}

// soughtFarther are the files that may hold a value of a type whose method
// changed though they do not import it, and the methods' names: they import, or
// are beside, a file that does, or one that imports such a file. The graph has
// the calls in their symbols, and not where a method is a value or is called
// outside any.
func (w *impactWalk) soughtFarther() map[string][]soughtName {
	out := map[string][]soughtName{}
	inDir := map[string][]string{}
	importedBy := map[string][]string{} // Go: directory → the directories that import it
	for file := range w.packages {
		if isGo(file) {
			inDir[path.Dir(file)] = append(inDir[path.Dir(file)], file)
		}
	}
	for dir, files := range w.importsGo {
		for f := range files {
			if !strings.HasSuffix(f, "_test.go") { // which gives nothing on
				importedBy[dir] = append(importedBy[dir], path.Dir(f))
			}
		}
	}
	reached := func(from string, next map[string][]string) map[string]bool {
		seen, todo := map[string]bool{from: true}, []string{from}
		for len(todo) > 0 {
			for _, to := range next[todo[0]] {
				if !seen[to] {
					seen[to] = true
					todo = append(todo, to)
				}
			}
			todo = todo[1:]
		}
		delete(seen, from)
		return seen
	}
	for file, symbols := range w.diff.callables {
		var names []soughtName
		for name, method := range symbols {
			if name = lastDotSegment(name); method && (!isGo(file) || exported(name)) {
				names = append(names, soughtName{name: name, dotted: true})
			}
		}
		if len(names) == 0 {
			continue
		}
		if !isGo(file) {
			near := w.importersOf(file)
			for f := range reached(file, w.imports) {
				if _, ok := near[f]; !ok {
					out[f] = append(out[f], names...)
				}
			}
			continue
		}
		near := w.importsGo[path.Dir(file)]
		for dir := range reached(path.Dir(file), importedBy) {
			for _, f := range inDir[dir] {
				if !near[f] {
					out[f] = append(out[f], names...)
				}
			}
		}
	}
	return out
}

// searchFarther says of what soughtFarther found that it was not followed: who
// is one of those is not sure enough to be named.
func (w *impactWalk) searchFarther(ctx context.Context, sought map[string][]soughtName) error {
	for _, file := range slices.Sorted(maps.Keys(sought)) {
		if w.diff.notFollowed[NotFollowedCallsByName] {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if w.diff.paths[file] || w.files[file] != nil || w.possible[file] != nil {
			continue
		}
		uses, err := w.usesOf(ctx, file)
		if err != nil {
			return err
		}
		for _, n := range sought[file] {
			if slices.ContainsFunc(uses[n.name], n.is) {
				w.diff.notFollowed[NotFollowedCallsByName] = true
			}
		}
	}
	return nil
}

// search looks for the names and notes the files that have one.
func (w *impactWalk) search(ctx context.Context, sought map[string][]soughtName) error {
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
		uses, err := w.usesOf(ctx, file)
		if err != nil {
			return err
		}
		slices.SortFunc(names, func(a, b soughtName) int { return strings.Compare(a.name, b.name) })
		for _, n := range names {
			if !n.anyName && !slices.ContainsFunc(uses[n.name], n.is) {
				continue
			}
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

// nameUse is a way a name stands in a file; what it is given to there, its
// definition, is none.
type nameUse struct {
	member bool // after a dot or as a field, by the syntax's own kinds
	key    bool // the key of an element of a literal
	dotted bool // after a dot
	called bool // it is what a call calls
	inside bool // in a symbol
}

func (s soughtName) is(u nameUse) bool {
	if s.dotted {
		return u.dotted
	}
	if u.member && !s.member || !u.member && !s.plain && !(s.key && u.key) {
		return false
	}
	// A plain call is tied to the right symbol; one on something may not be.
	return !(u.called && u.inside && (s.values || !u.dotted))
}

// usesOf is how a file has the names that are asked of it. It is worked out
// once, for all of them (asked): to parse a file is what takes the time.
func (w *impactWalk) usesOf(ctx context.Context, file string) (map[string][]nameUse, error) {
	if got, ok := w.uses[file]; ok {
		return got, nil
	}
	src := w.text(file)
	var names []string
	for name := range w.asked[file] {
		if nextWord(src, name, 0) >= 0 {
			names = append(names, name)
		}
	}
	var got map[string][]nameUse
	if len(names) > 0 {
		var err error
		if got, err = w.o.usesIn(ctx, file, src, names); err != nil {
			return nil, err
		}
	}
	w.uses[file] = got
	return got, nil
}

func (w *impactWalk) ask(file, name string) {
	if w.asked[file] == nil {
		w.asked[file] = map[string]bool{}
	}
	w.asked[file][name] = true
}

// usesIn parses a file and returns the different ways it has each of names.
func (o *Orchestrator) usesIn(ctx context.Context, file string, src []byte, names []string) (map[string][]nameUse, error) {
	ext := strings.ToLower(path.Ext(file))
	lang := sitterLanguageFor(ext)
	if lang == nil {
		return nil, nil
	}
	if o.afterParse != nil {
		o.afterParse(file)
	}
	parser := sitter.NewParser()
	parser.SetLanguage(lang)
	tree, err := parser.ParseCtx(ctx, nil, src)
	if err != nil {
		return nil, err
	}
	defer tree.Close()
	root := tree.RootNode()
	symbols := symbolSpans(&fileCtx{ext: ext, filePath: file, src: src, lang: lang}, root)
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
	uses := map[string][]nameUse{}
	for _, name := range names {
		for at := nextWord(src, name, 0); at >= 0; at = nextWord(src, name, at+1) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			n := root.NamedDescendantForPointRange(point(at), point(at+len(name)))
			if n == nil || int(n.StartByte()) != at || int(n.EndByte()) != at+len(name) {
				continue
			}
			kind := n.Type()
			if !strings.HasSuffix(kind, "identifier") && !strings.HasSuffix(kind, "identifier_pattern") || kind == "package_identifier" || namesDefinition(n) {
				continue
			}
			where := spanOf(n)
			u := nameUse{
				member: kind == "field_identifier" || kind == "property_identifier", key: isKey(n), dotted: isMember(n), called: isCallee(n),
				inside: slices.ContainsFunc(symbols, where.in),
			}
			if !slices.Contains(uses[name], u) {
				uses[name] = append(uses[name], u)
			}
		}
	}
	return uses, nil
}

// symbolSpans are where the symbols of a file are, whose calls the graph has.
func symbolSpans(fc *fileCtx, root *sitter.Node) (out []span) {
	if fc.ext == ".go" { // only what stands at the top is one
		for i := range int(root.NamedChildCount()) {
			if n := root.NamedChild(i); n.Type() == "function_declaration" || n.Type() == "method_declaration" {
				out = append(out, spanOf(n))
			}
		}
		return out
	}
	for _, c := range scanContainersFor(fc, root) {
		if c.emitNode {
			out = append(out, spanOf(c.def))
		}
	}
	for _, spec := range defQueriesFor(fc.ext) {
		fc.each(root, spec.q, func(captured map[string]*sitter.Node) { out = append(out, spanOf(captured["def"])) })
	}
	return out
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
