package ckg

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// FileChange is a file before and after an edit, by its slash-separated path
// under the root. Before is what the graph was made from.
type FileChange struct {
	Path             string
	Before, After    []byte
	Created, Deleted bool
}

// ImpactOptions bound the walk. Zero values: depth 3, 2000 symbols, 300 files.
type ImpactOptions struct{ MaxDepth, MaxSymbols, MaxFiles int }

// maxImpactDepth is the deepest a walk goes, whatever is asked: past it most
// of a project may be touched, and the list says nothing.
const maxImpactDepth = 6

// ImpactSymbol is a symbol an edit changed or removed, on its line after the
// edit or, when it is gone, before it. One without a name is the text of the
// file outside its symbols: constants, variables, what runs when it is loaded.
type ImpactSymbol struct {
	FQN, Name, File string
	Line            int
	Change          string // "changed" | "removed"
}

// ImpactFile is a file an edit may touch, at its shortest distance.
type ImpactFile struct {
	Path    string
	Depth   int
	Via     string   // "calls" | "imports" | "package": it is of the Go package, and has a name declared there
	Symbols []string // the callers in it, or the package's names, the nearest first, up to five
}

// Impact is what an edit may touch, as far as the graph and the text of the
// files say. Nothing in Files, Possible and NotFollowed means that it was
// looked for and nobody was found. In none of them is what is reached by
// reflection, by a name put together as it runs, or by a method taken for a
// value of an interface where nothing leads to its type by imports.
type Impact struct {
	Changed []ImpactSymbol
	Files   []ImpactFile // without the changed ones; by depth, then by path
	// Possible are the files, none of them in Files, that have the name of what
	// changed where nothing says for sure that it is that one: a call through a
	// variable, even one the graph ties to another symbol of the name, a function taken for a value, an import through another file.
	// Who uses these in turn was not looked for.
	Possible []ImpactFile
	Stopped  bool     // a limit was reached, of what is listed or of the files looked in: there may be more
	Blind    []string // languages of changed files whose users the graph does not know
	// NotFollowed names, sorted, the ways to a user that were not looked at: the
	// NotFollowed… codes.
	NotFollowed []string
	Untold      UntoldImports // with NotFollowedUntoldImport
}

const (
	impactChanged = "changed"
	impactRemoved = "removed"

	maxImpactNames = 5
)

func (o ImpactOptions) normalized() ImpactOptions {
	if o.MaxDepth <= 0 {
		o.MaxDepth = 3
	}
	o.MaxDepth = min(o.MaxDepth, maxImpactDepth)
	if o.MaxSymbols <= 0 {
		o.MaxSymbols = 2000
	}
	if o.MaxFiles <= 0 {
		o.MaxFiles = 300
	}
	return o
}

// Impact says what the changes may touch: the callers of the symbols they
// change or remove, the callers of those, and the files that import a file
// whose types or whose text outside symbols changed.
//
// The graph walked is the disk's, from before the changes: a function they
// remove has no node after them, and those that call it do. So the context
// must not carry an overlay. The graph is not refreshed here, and its lock is
// not held while files are read.
func (o *Orchestrator) Impact(ctx context.Context, changes []FileChange, opts ImpactOptions) (*Impact, error) {
	if sc, ok := ctx.Value(overlayKey{}).(*overlayScope); ok && sc != nil {
		return nil, errors.New("impact: asked under an overlay, and it is walked on the graph from before the edits")
	}
	d, err := o.diffChanges(ctx, changes)
	if err != nil {
		return nil, fmt.Errorf("impact: %w", err)
	}
	w := &impactWalk{o: o, opts: opts.normalized(), diff: d, files: map[string]*ImpactFile{}, possible: map[string]*ImpactFile{},
		texts: map[string][]byte{}, through: map[string]map[string]int{}, pages: map[string][]string{},
		asked: map[string]map[string]bool{}, uses: map[string]map[string][]nameUse{}}
	levels, err := w.gather(ctx)
	if err == nil {
		err = w.follow(ctx, levels)
	}
	if err != nil {
		return nil, fmt.Errorf("impact: %w", err)
	}
	if len(d.blind) > 0 {
		d.notFollowed[NotFollowedLanguage] = true
	}
	for file := range w.files {
		delete(w.possible, file)
	}
	return &Impact{
		Changed: d.changed, Files: byDepth(w.files), Possible: byDepth(w.possible), Stopped: w.stopped || w.cut,
		Blind: slices.Sorted(maps.Keys(d.blind)), NotFollowed: slices.Sorted(maps.Keys(d.notFollowed)), Untold: w.untold,
	}, nil
}

func byDepth(files map[string]*ImpactFile) (out []ImpactFile) {
	for _, f := range files {
		out = append(out, *f)
	}
	slices.SortFunc(out, func(a, b ImpactFile) int {
		return cmp.Or(cmp.Compare(a.Depth, b.Depth), cmp.Compare(a.Path, b.Path))
	})
	return out
}

// ---- the walk ----

type impactWalk struct {
	o       *Orchestrator
	opts    ImpactOptions
	diff    *impactDiff
	files   map[string]*ImpactFile
	stopped bool
	cut     bool // not all the files were looked in (maxImpactSearched)

	// What else to say of files (impact_names.go).
	possible  map[string]*ImpactFile
	packages  map[string]string          // of every file
	goFiles   goFiles                    // which of the files with a name a caller may mean
	pages     map[string][]string        // script or stylesheet → the pages that load it
	importsGo map[string]map[string]bool // directory → the files that import the package in it
	imports   map[string][]string        // file → the files that import it, but for Go
	untold    UntoldImports
	through   map[string]map[string]int
	texts     map[string][]byte
	asked     map[string]map[string]bool // file → the names that are looked for in it, by whomever
	uses      map[string]map[string][]nameUse
}

// impactCallersQuery finds who calls the symbols whose FQNs it is given as a
// JSON list: by the target's id once a call is resolved, by its name before
// that, each with the FQN it calls. The joins are crossed to keep their order,
// from the few names to the
// edges: left to choose, SQLite may start at every edge.
const impactCallersQuery = `
	WITH want(fqn) AS (SELECT value FROM json_each(?1))
	SELECT n.fqn, n.short_name, f.path, s.fqn
	FROM (
		SELECT e.source_id AS id, w.fqn FROM want w CROSS JOIN edges e ON e.target_fqn = w.fqn
		 WHERE e.relation IN ('calls', 'instantiates')
		UNION
		SELECT e.source_id, w.fqn FROM want w CROSS JOIN nodes t ON t.fqn = w.fqn CROSS JOIN edges e ON e.target_id = t.id
		 WHERE e.relation IN ('calls', 'instantiates')
	) s CROSS JOIN nodes n ON n.id = s.id CROSS JOIN files f ON f.id = n.file_id
	ORDER BY f.path, n.line_start, n.fqn`

type impactCaller struct{ fqn, name, file string }

// impactLevel is one step of the walk as the graph has it.
type impactLevel struct {
	of      []impactCaller // the symbols
	calls   []namedCall    // that have the name of one, and may be to it
	callers []impactCaller // of them, not seen before
	cut     bool           // there are more callers than are followed
}

// gather reads all that the answer needs of the graph, under one lock, so that
// it is of one state of it. What takes reading files is left to follow: they
// can be many, and those who write to the graph would wait for the disk.
func (w *impactWalk) gather(ctx context.Context) ([]impactLevel, error) {
	defer w.o.store.readLock(ctx)()
	if w.o.store.db == nil {
		return nil, errStoreClosed
	}
	if len(w.diff.changed) == 0 && len(w.diff.imported) == 0 {
		return nil, ctx.Err()
	}
	if err := w.readFiles(ctx); err != nil {
		return nil, err
	}
	for what := range w.diff.imported {
		if what.goDir {
			continue
		}
		pages, err := pagesWith(ctx, w.o.store.q(ctx), what.path)
		if err != nil {
			return nil, err
		}
		w.pages[what.path] = pages
	}
	seen, called := map[string]bool{}, map[impactCaller]bool{} // the names, and them in their files
	var frontier []impactCaller
	for _, c := range w.diff.were {
		if c.fqn != "" && !called[c] {
			seen[c.fqn], called[c] = true, true
			frontier = append(frontier, c)
		}
	}
	var levels []impactLevel
	symbols := 0
	for {
		l := impactLevel{of: frontier}
		var err error
		if l.callers, err = w.callers(ctx, frontier, called); err != nil {
			return nil, err
		}
		if len(levels) == w.opts.MaxDepth { // looked at only to say whether there is more
			return append(levels, l), nil
		}
		if l.calls, err = w.namedCalls(ctx, frontier, seen); err != nil {
			return nil, err
		}
		if room := w.opts.MaxSymbols - symbols; len(l.callers) > room {
			l.callers, l.cut = l.callers[:room], true
		}
		symbols += len(l.callers)
		for _, c := range l.callers {
			seen[c.fqn], called[c] = true, true
		}
		levels, frontier = append(levels, l), l.callers
		if l.cut || len(frontier) == 0 {
			return levels, nil
		}
	}
}

// follow makes the answer of what was gathered, the nearest first, and of the
// text of the files.
func (w *impactWalk) follow(ctx context.Context, levels []impactLevel) error {
	if len(levels) == 0 {
		return nil
	}
	sought, farther := w.sought(), w.soughtFarther()
	for _, files := range []map[string][]soughtName{sought, farther} {
		for file, names := range files {
			for _, n := range names {
				w.ask(file, n.name)
			}
		}
	}
	for _, l := range levels {
		for _, c := range l.calls {
			if c.tied {
				w.ask(c.file, c.name)
			}
		}
	}
	if err := w.followLevels(ctx, levels, sought); err != nil {
		return err
	}
	return w.searchFarther(ctx, farther)
}

func (w *impactWalk) followLevels(ctx context.Context, levels []impactLevel, sought map[string][]soughtName) error {
	for i, l := range levels {
		depth := i + 1
		if depth > w.opts.MaxDepth {
			w.stopped = w.stopped || len(l.callers) > 0
			return nil
		}
		if err := w.calledByName(ctx, l, depth); err != nil {
			return err
		}
		w.stopped = w.stopped || l.cut
		for _, c := range l.callers {
			if !w.reach(c.file, depth, "calls", c.name) {
				w.stopped = true
				break
			}
			w.diff.notFollowed[NotFollowedCallersAsValues] = true
		}
		if depth == 1 {
			w.importers()
			if err := w.search(ctx, sought); err != nil {
				return err
			}
		}
		if w.stopped {
			return nil
		}
	}
	return nil
}

// callers are those of the symbols, as their files declare them, that were not
// called before.
func (w *impactWalk) callers(ctx context.Context, of []impactCaller, called map[impactCaller]bool) ([]impactCaller, error) {
	if len(of) == 0 {
		return nil, ctx.Err()
	}
	wanted := map[string][]string{} // name → the files it is asked of
	for _, s := range of {
		wanted[s.fqn] = append(wanted[s.fqn], s.file)
	}
	list, err := json.Marshal(slices.Sorted(maps.Keys(wanted)))
	if err != nil {
		return nil, err
	}
	declared, err := w.declaredIn(ctx, string(list))
	if err != nil {
		return nil, err
	}
	for fqn, files := range wanted {
		for _, f := range files {
			if !slices.Contains(declared[fqn], f) { // the graph has it elsewhere, or nowhere
				declared[fqn] = append(declared[fqn], f)
			}
		}
	}
	rows, err := w.o.store.q(ctx).QueryContext(ctx, impactCallersQuery, string(list))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []impactCaller
	found := map[impactCaller]bool{}
	for rows.Next() {
		var c impactCaller
		var fqn string
		if err := rows.Scan(&c.fqn, &c.name, &c.file, &fqn); err != nil {
			return nil, err
		}
		if called[c] || found[c] {
			continue
		}
		if meant, _ := w.goFiles.meant(c.file, declared[fqn]); !slices.ContainsFunc(meant, func(f string) bool { return slices.Contains(wanted[fqn], f) }) {
			continue
		}
		found[c] = true
		out = append(out, c)
	}
	return out, rows.Err()
}

// declaredIn gives the files that declare each of the names, a JSON list.
func (w *impactWalk) declaredIn(ctx context.Context, names string) (map[string][]string, error) {
	rows, err := w.o.store.q(ctx).QueryContext(ctx, othersQuery, names)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var fqn string
		var at NodePlace
		if err := rows.Scan(&fqn, &at.RelPath, &at.LineStart, &at.LineEnd); err != nil {
			return nil, err
		}
		out[fqn] = append(out[fqn], at.RelPath)
	}
	return out, rows.Err()
}

// importers adds the files that import what changed and cannot be called.
func (w *impactWalk) importers() {
	direct, further := map[string]bool{}, map[string]int{}
	for what := range w.diff.imported {
		if what.goDir {
			maps.Copy(direct, w.importsGo[what.path])
			continue
		}
		// Pages: what they link is no import of the script's or the sheet's own.
		for _, p := range w.pages[what.path] {
			direct[p] = true
		}
		for f, depth := range w.importersOf(what.path) {
			if depth == 1 {
				direct[f] = true
			} else if had := further[f]; had == 0 || depth < had {
				further[f] = depth
			}
		}
	}
	for _, f := range slices.Sorted(maps.Keys(direct)) {
		if !w.reach(f, 1, "imports", "") {
			w.stopped = true
			return
		}
	}
	for _, f := range slices.Sorted(maps.Keys(further)) {
		if !w.mayReach(f, further[f], "imports", "") {
			w.stopped = true
			return
		}
	}
}

// reach notes a file, and is false when there is no room for it. The first to
// reach a file is the nearest: the walk goes by depth, calls before imports.
func (w *impactWalk) reach(file string, depth int, via, symbol string) bool {
	return w.reachIn(w.files, file, depth, via, symbol)
}

// mayReach is reach for a file that only may be reached.
func (w *impactWalk) mayReach(file string, depth int, via, symbol string) bool {
	return w.files[file] != nil || w.reachIn(w.possible, file, depth, via, symbol)
}

func (w *impactWalk) reachIn(files map[string]*ImpactFile, file string, depth int, via, symbol string) bool {
	if w.diff.paths[file] {
		return true
	}
	f := files[file]
	if f == nil {
		if len(files) == w.opts.MaxFiles {
			return false
		}
		f = &ImpactFile{Path: file, Depth: depth, Via: via}
		files[file] = f
	}
	if symbol != "" && len(f.Symbols) < maxImpactNames && !slices.Contains(f.Symbols, symbol) {
		f.Symbols = append(f.Symbols, symbol)
	}
	return true
}

// ---- what the changes change ----

// importedAs is how an import names its target: Go's a directory, the others'
// a file.
type importedAs struct {
	goDir bool
	path  string
}

type impactDiff struct {
	paths    map[string]bool // the changed files
	changed  []ImpactSymbol
	were     []impactCaller      // the symbols of changed in the files the graph has them in
	imported map[importedAs]bool // what changed there reaches its importers
	blind    map[string]bool
	// declared are the names a Go file's changes declare, but for functions, and
	// whether each is a field; callables the functions of a file, and whether
	// each is a method, by name with the type.
	declared, callables map[string]map[string]bool
	notFollowed         map[string]bool
}

// fileSyntax is a version of a file taken apart: its symbols, and the
// statements outside them.
type fileSyntax struct {
	symbols  []symbolText
	outside  []outsideText
	declared map[string]string // outside symbols, in Go: declaredNames
	embeds   string            // the go:embed lines
	broken   bool              // there are errors in it
}

type symbolText struct {
	fqn, name, file string
	line            int
	callable        bool
	method          bool
	text            string
	head            string            // a function without its body
	fields          map[string]string // of a type, in Go: declaredNames
	matched         bool              // the other version has the same
}

type outsideText struct {
	line int
	text string
}

func (o *Orchestrator) diffChanges(ctx context.Context, changes []FileChange) (*impactDiff, error) {
	d := &impactDiff{paths: map[string]bool{}, imported: map[importedAs]bool{}, blind: map[string]bool{},
		declared: map[string]map[string]bool{}, callables: map[string]map[string]bool{}, notFollowed: map[string]bool{}}
	// By name in their package: a constant that moved to another file of it is
	// what it was.
	type declaration struct{ dir, name string }
	declaredBefore, declaredAfter := map[declaration]string{}, map[declaration]string{}
	declaredIn := map[declaration]string{}
	// By FQN over all the files: a function that moved to another file of its
	// Go package is where its callers call it.
	var before []*symbolText
	after := map[string][]*symbolText{}
	for _, c := range changes {
		c.Path = strings.TrimPrefix(filepath.ToSlash(c.Path), "./")
		d.paths[c.Path] = true
		if c.Created {
			c.Before = nil
		}
		if c.Deleted {
			c.After = nil
		}
		was, err := o.syntaxOf(ctx, c.Path, c.Before)
		if err != nil {
			return nil, err
		}
		is, err := o.syntaxOf(ctx, c.Path, c.After)
		if err != nil {
			return nil, err
		}
		if was == nil || is == nil {
			d.unparsed(c)
			continue
		}
		if was.broken || is.broken {
			d.notFollowed[NotFollowedReadInPart] = true
		}
		if was.embeds != is.embeds {
			d.notFollowed[NotFollowedGoEmbed] = true
		}
		for name, text := range was.declared {
			at := declaration{path.Dir(c.Path), name}
			declaredBefore[at], declaredIn[at] = text, c.Path
		}
		for name, text := range is.declared {
			declaredAfter[declaration{path.Dir(c.Path), name}] = text
		}
		for i := range was.symbols {
			before = append(before, &was.symbols[i])
		}
		for i := range is.symbols {
			after[is.symbols[i].fqn] = append(after[is.symbols[i].fqn], &is.symbols[i])
		}
		// A new file has no text that anybody read.
		if line, differ := diffOutside(was.outside, is.outside); differ && len(c.Before) > 0 {
			change := impactChanged
			if c.Deleted {
				change = impactRemoved
			}
			d.changed = append(d.changed, ImpactSymbol{File: c.Path, Line: line, Change: change})
			d.reachImporters(c.Path)
		}
		if c.Deleted && len(c.Before) > 0 && !isGo(c.Path) { // the file itself is what is imported
			d.reachImporters(c.Path)
		}
	}
	for at, text := range declaredBefore {
		if declaredAfter[at] != text {
			note(d.declared, declaredIn[at], at.name, false)
		}
	}
	// A name can be in several files, each for another build: what a symbol has
	// become is in its own file, or else in one that did not have the name.
	type inFile struct{ fqn, file string }
	had := map[inFile]bool{}
	for _, b := range before {
		had[inFile{b.fqn, b.file}] = true
	}
	becameOf := func(b *symbolText) (own []*symbolText) {
		var moved []*symbolText
		for _, a := range after[b.fqn] {
			if a.file == b.file {
				own = append(own, a)
			} else if !had[inFile{a.fqn, a.file}] {
				moved = append(moved, a)
			}
		}
		if len(own) > 0 {
			return own
		}
		return moved
	}
	for _, b := range before {
		for _, a := range becameOf(b) {
			if !a.matched && a.text == b.text {
				a.matched, b.matched = true, true
				break
			}
		}
	}
	said := map[inFile]bool{}
	for _, b := range before {
		if b.matched {
			continue
		}
		if b.callable {
			note(d.callables, b.file, b.name, b.method)
			if !LinksImports(LanguageFromExt(path.Ext(b.file))) {
				d.notFollowed[NotFollowedLanguage] = true
			}
		} else {
			d.reachImporters(b.file)
			if isGo(b.file) {
				note(d.declared, b.file, b.name, false)
			}
		}
		if said[inFile{b.fqn, b.file}] {
			continue
		}
		said[inFile{b.fqn, b.file}] = true
		d.were = append(d.were, impactCaller{b.fqn, b.name, b.file})
		s := ImpactSymbol{FQN: b.fqn, Name: b.name, File: b.file, Line: b.line, Change: impactRemoved}
		var now *symbolText
		for _, a := range becameOf(b) {
			if s.Change == impactRemoved || !a.matched {
				s.File, s.Line, s.Change = a.file, a.line, impactChanged
			}
			if !a.matched {
				now = a
				break
			}
		}
		if b.method && (now == nil && s.Change == impactRemoved || now != nil && now.head != b.head) {
			d.notFollowed[NotFollowedInterfaces] = true
		}
		for name, text := range b.fields {
			if now == nil || now.fields[name] != text {
				note(d.declared, b.file, name, true)
			}
		}
		d.changed = append(d.changed, s)
	}
	slices.SortFunc(d.changed, func(a, b ImpactSymbol) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.FQN, b.FQN))
	})
	return d, nil
}

func note(in map[string]map[string]bool, file, name string, is bool) {
	if in[file] == nil {
		in[file] = map[string]bool{}
	}
	in[file][name] = is
}

func isGo(file string) bool { return strings.EqualFold(path.Ext(file), ".go") }

// reachImporters notes that what changed in a file is used by importing it,
// or, where the graph does not link the language's imports, that who uses it
// is not known.
func (d *impactDiff) reachImporters(file string) {
	lang := LanguageFromExt(path.Ext(file))
	switch {
	case !LinksImports(lang):
		d.blind[lang] = true
	case strings.HasSuffix(file, "_test.go"): // nobody can
	case isGo(file):
		d.imported[importedAs{true, path.Dir(file)}] = true
	default:
		d.imported[importedAs{false, file}] = true
	}
}

// codeNotParsed are the languages of source files the graph does not read, by
// extension: a change to one may touch others, which no list here will name.
// Documents and data are not among them.
var codeNotParsed = map[string]string{
	".vue": "vue", ".svelte": "svelte", ".astro": "astro", ".dart": "dart", ".lua": "lua", ".sh": "shell", ".bash": "shell",
	".ps1": "powershell", ".sql": "sql", ".proto": "protobuf", ".graphql": "graphql", ".gql": "graphql", ".zig": "zig",
	".m": "objective-c", ".mm": "objective-c", ".r": "r", ".jl": "julia", ".hs": "haskell", ".clj": "clojure", ".erl": "erlang",
	".fs": "fsharp", ".vb": "vb", ".pl": "perl", ".scss": "scss", ".sass": "sass", ".less": "less",
}

// unparsed takes a change to a file whose uses cannot be followed.
func (d *impactDiff) unparsed(c FileChange) {
	ext := strings.ToLower(path.Ext(c.Path))
	lang := codeNotParsed[ext]
	if isWebExt(ext) {
		lang = LanguageFromExt(ext)
	}
	module := isModuleFile(c.Path)
	if len(c.Before) == 0 && !module || slices.Equal(strings.Fields(string(c.Before)), strings.Fields(string(c.After))) {
		return
	}
	change := impactChanged
	if c.Deleted {
		change = impactRemoved
	}
	d.changed = append(d.changed, ImpactSymbol{File: c.Path, Change: change})
	d.imported[importedAs{false, c.Path}] = true // of a page and its stylesheet the graph knows
	switch {
	case module:
		d.notFollowed[NotFollowedModuleFile] = true
	case lang != "":
		d.blind[lang] = true
	default:
		d.notFollowed[NotFollowedDataFile] = true
	}
}

// diffOutside compares the text outside symbols, statement by statement, and
// says on which line of the later version the first difference is.
func diffOutside(was, is []outsideText) (line int, differ bool) {
	for i := range max(len(was), len(is)) {
		switch {
		case i >= len(is):
			return was[i].line, true
		case i >= len(was) || was[i].text != is[i].text:
			return is[i].line, true
		}
	}
	return 0, false
}

// ---- a file taken apart ----

// syntaxOf takes a version of a file apart, under the names the graph has for
// its symbols; nil when the graph follows no calls in such files.
func (o *Orchestrator) syntaxOf(ctx context.Context, rel string, src []byte) (*fileSyntax, error) {
	ext := grammarExt(rel)
	lang := sitterLanguageFor(ext)
	if lang == nil || len(callQueriesFor(ext)) == 0 {
		return nil, nil
	}
	if len(src) == 0 {
		return &fileSyntax{}, nil
	}
	src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	f, err := o.parseSource(ctx, rel, src, nil)
	if err != nil {
		return nil, err
	}
	tree, err := parseTree(ctx, ext, src)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	t := &syntaxTaker{src: src, at: map[span]*sitter.Node{}, whole: map[span]bool{}}
	for _, n := range f.nodes {
		if n.Kind != "package" && n.end > n.start {
			t.at[span{n.start, n.end}] = nil
		}
	}
	t.find(tree.RootNode())
	out := &fileSyntax{declared: map[string]string{}, broken: tree.RootNode().HasError()}
	if isGo(rel) {
		for line := range strings.Lines(string(src)) {
			if strings.HasPrefix(line, "//go:embed ") {
				out.embeds += line
			}
		}
	}
	wrapped := map[span]*sitter.Node{}
	for s, n := range t.at {
		if n != nil {
			wrapped[s] = t.wrapped(n)
			t.whole[spanOf(wrapped[s])] = true
		}
	}
	for _, n := range f.nodes {
		node := wrapped[span{n.start, n.end}]
		if node == nil {
			continue
		}
		s := symbolText{fqn: n.FQN, name: n.ShortName, file: rel, line: n.LineStart, callable: n.Kind == "func" || n.Kind == "method", method: n.Kind == "method" || n.Kind == "func" && strings.Contains(n.ShortName, ".")}
		// What is in a function is a part of what it does; what a type holds has
		// a name of its own.
		w := syntaxWriter{src: src, top: node}
		if !s.callable {
			w.skip = t.whole
		}
		w.write(node, "", false)
		s.text = w.String()
		if s.method {
			if body := t.at[span{n.start, n.end}].ChildByFieldName("body"); body != nil {
				h := syntaxWriter{src: src, top: node, skip: map[span]bool{spanOf(body): true}}
				h.write(node, "", false)
				s.head = h.String()
			}
		}
		if !s.callable && isGo(rel) {
			s.fields = declaredNames(node, src)
			delete(s.fields, s.name)
		}
		out.symbols = append(out.symbols, s)
	}
	root := tree.RootNode()
	for i := range int(root.ChildCount()) {
		stmt := root.Child(i)
		if isGo(rel) {
			switch stmt.Type() {
			case "const_declaration", "var_declaration":
				maps.Copy(out.declared, declaredNames(stmt, src))
			case "type_declaration":
				for i := range int(stmt.NamedChildCount()) {
					spec := stmt.NamedChild(i)
					if _, symbol := t.at[spanOf(spec)]; !symbol && !t.whole[spanOf(stmt)] {
						maps.Copy(out.declared, declaredNames(spec, src))
					}
				}
			}
		}
		w := syntaxWriter{src: src, skip: t.whole, outside: true}
		w.write(stmt, "", false)
		// The brackets that are left around symbols say nothing.
		if w.Len() > 0 && !(w.skipped && !w.named) {
			out.outside = append(out.outside, outsideText{line: int(stmt.StartPoint().Row) + 1, text: w.String()})
		}
	}
	return out, nil
}

type span [2]uint32

func spanOf(n *sitter.Node) span { return span{n.StartByte(), n.EndByte()} }

func (s span) in(o span) bool { return o[0] <= s[0] && s[1] <= o[1] }

type syntaxTaker struct {
	src   []byte
	at    map[span]*sitter.Node // the symbols' own nodes
	whole map[span]bool         // the symbols with what is wrapped around them
}

func (t *syntaxTaker) find(n *sitter.Node) {
	s := spanOf(n)
	if had, ok := t.at[s]; ok && had == nil {
		t.at[s] = n
	}
	for i := range int(n.ChildCount()) {
		t.find(n.Child(i))
	}
}

// wrappers are what a definition stands in that is a part of it: "type" in Go,
// "export", a decorator, C++'s "template <…>". Left outside, a new exported
// function would read as a change to the text around the old ones.
var wrappers = map[string]bool{
	"type_declaration": true, "export_statement": true, "decorated_definition": true, "ambient_declaration": true,
	"lexical_declaration": true, "variable_declaration": true, "template_declaration": true, "type_definition": true,
}

// wrapped is a symbol's node with its wrappers, where they are its alone.
func (t *syntaxTaker) wrapped(n *sitter.Node) *sitter.Node {
	own := spanOf(n)
	for p := n.Parent(); p != nil && wrappers[p.Type()]; p = p.Parent() {
		for s := range t.at {
			if s.in(spanOf(p)) && !s.in(own) {
				return n
			}
		}
		n = p
	}
	return n
}

// syntaxWriter writes a piece of syntax so that two are equal when only
// spaces, line breaks and comments differ. The structure is written too: in
// Python the indentation alone says what is in a block.
type syntaxWriter struct {
	bytes.Buffer
	src     []byte
	top     *sitter.Node  // written whatever skip says
	skip    map[span]bool // left out, with all that is in them
	outside bool          // leave out what only brings names in
	skipped bool
	named   bool // more than brackets and keywords was written
}

func (w *syntaxWriter) write(n *sitter.Node, parent string, raw bool) {
	kind := n.Type()
	if strings.HasSuffix(kind, "comment") {
		return
	}
	if w.skip[spanOf(n)] && (w.top == nil || spanOf(n) != spanOf(w.top)) {
		w.skipped = true
		return
	}
	if w.outside && bringsNamesIn(n, w.src) {
		return
	}
	raw = raw || holdsText(kind)
	children := int(n.ChildCount())
	if children == 1 && spanOf(n.Child(0)) == spanOf(n) {
		// One thing under two names: a block of one statement is found where a
		// symbol is by the block, one of two by the statement.
		w.write(n.Child(0), kind, raw)
		return
	}
	if children == 0 {
		text := n.Content(w.src)
		if !raw && (strings.TrimSpace(text) == "" || text == ";" && !strings.HasPrefix(parent, "for")) {
			return
		}
		w.WriteString(text)
		w.WriteByte(0)
		w.named = w.named || n.IsNamed()
		return
	}
	empty := w.Len()
	w.WriteString("(")
	at := n.StartByte()
	for i := range children {
		c := n.Child(i)
		w.between(at, c.StartByte(), raw)
		w.write(c, kind, raw)
		at = max(at, c.EndByte())
	}
	w.between(at, n.EndByte(), raw)
	if w.Len() == empty+1 {
		w.Truncate(empty)
		return
	}
	w.WriteString(")")
}

// between writes the text no node covers: some grammars have nodes for a
// string's quotes and escapes and none for what is between them.
func (w *syntaxWriter) between(from, to uint32, raw bool) {
	if to <= from {
		return
	}
	text := string(w.src[from:to])
	if !raw {
		text = strings.Join(strings.Fields(text), " ")
	}
	if text != "" {
		w.WriteString(text)
		w.WriteByte(0)
		w.named = true
	}
}

// holdsText reports syntax in which a space is a character like another.
func holdsText(kind string) bool {
	for _, word := range []string{"string", "char", "heredoc", "regex", "quoted", "sigil"} {
		if strings.Contains(kind, word) {
			return true
		}
	}
	return false
}

var requireStatement = regexp.MustCompile("^(?:const|let|var)\\s+[^=]+=\\s*require\\(\\s*[\"'`][^\"'`]*[\"'`]\\s*\\)\\s*;?$")

// bringsNamesIn reports an import, and the line that names a Go file's
// package. A re-export is not one: others import what it names.
func bringsNamesIn(n *sitter.Node, src []byte) bool {
	switch n.Type() {
	case "import_statement": // parseTree blanks the export of an "export import"
		return !bytes.HasSuffix(bytes.TrimSpace(src[:n.StartByte()]), []byte("export"))
	case "import_declaration", "import_from_statement", "future_import_statement", "import_list", "import_header",
		"use_declaration", "using_directive", "namespace_use_declaration", "preproc_include", "package_clause":
		return true
	case "lexical_declaration", "variable_declaration":
		return requireStatement.MatchString(n.Content(src))
	}
	return false
}
