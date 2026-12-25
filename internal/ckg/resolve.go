package ckg

import (
	"context"
	"database/sql"
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode/utf8"
)

// queryer is implemented by *sql.DB, *sql.Conn and *sql.Tx.
type queryer interface {
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// exactTarget finds the node an edge names in full, or nil. sel is
// selExactTarget. A call's bare name is not a full one, whatever node has it
// for an FQN: which symbol it means is the linker's to say.
func exactTarget(ctx context.Context, sel *sql.Stmt, e Edge, lang string) (*int64, error) {
	if isCall(e.Relation) && !qualified(e.TargetFQN) {
		return nil, nil
	}
	rows, err := sel.QueryContext(ctx, e.TargetFQN)
	if err != nil {
		return nil, fmt.Errorf("resolve target %s: %w", e.TargetFQN, err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var targetLang string
		if err := rows.Scan(&id, &targetLang); err != nil {
			return nil, fmt.Errorf("resolve target %s: %w", e.TargetFQN, err)
		}
		if !isCall(e.Relation) || languageFamily(targetLang) == languageFamily(lang) {
			return &id, nil
		}
	}
	return nil, rows.Err()
}

const selExactTarget = `SELECT id, (SELECT language FROM files WHERE id = nodes.file_id) FROM nodes WHERE fqn = ?` + byPlace

// byPlace orders the rows of a name: the symbols by path, then a package.
const byPlace = ` ORDER BY kind = 'package', (SELECT path FROM files WHERE id = nodes.file_id)`

const firstOfName = byPlace + ` LIMIT 1`

func isCall(relation string) bool { return relation == "calls" || relation == "instantiates" }

// qualified reports a name that says where its symbol is.
func qualified(name string) bool {
	return strings.ContainsAny(name, "./") || strings.Contains(name, "::")
}

// languageFamilies are the languages whose code calls each other by name; any
// other language is a family of its own.
var languageFamilies = map[string]string{
	"javascript": "web", "jsx": "web", "typescript": "web", "tsx": "web", "html": "web",
	"c": "c", "cpp": "c",
	"java": "jvm", "kotlin": "jvm", "scala": "jvm",
}

func languageFamily(lang string) string {
	if f, ok := languageFamilies[lang]; ok {
		return f
	}
	return lang
}

// familySQL is the languages of lang's family as SQL literals.
func familySQL(lang string) string {
	family := languageFamily(lang)
	if family == lang {
		return "'" + strings.ReplaceAll(lang, "'", "''") + "'"
	}
	var in []string
	for l, f := range languageFamilies {
		if f == family {
			in = append(in, "'"+l+"'")
		}
	}
	sort.Strings(in)
	return strings.Join(in, ", ")
}

// callSite is where a call is written: what says which symbol of the name it
// means.
type callSite struct {
	lang, path string
	pkg        string   // the package the file declares, "" where it is the file's path
	imports    []string // what the file imports, as the parser wrote it
}

// symbolRef is a symbol a call may mean.
type symbolRef struct {
	id         int64
	fqn, short string
	path, lang string
}

// linker finds the symbol a call names by its bare name, which is all the
// parser has for a call to another file (Go's are named in full, except a
// call on something, x.Name()). It remembers what it looked up: one linker is for
// one pass, during which the nodes do not change.
type linker struct {
	byName, byPackage, byFile *sql.Stmt
	found                     map[lookup][]symbolRef
}

// lookup is a name and where it is looked for: a package, a file, or
// anywhere.
type lookup struct{ pkg, file, name string }

func newLinker(ctx context.Context, q queryer) (*linker, error) {
	const sel = `SELECT id, fqn, short_name, (SELECT path FROM files WHERE id = nodes.file_id), (SELECT language FROM files WHERE id = nodes.file_id)
		FROM nodes WHERE kind NOT IN ('package', 'element', 'style') AND `
	// A method's short name is "Type.method". Not LIKE: it is blind to case,
	// and an underscore in the name would match any letter.
	const orMethod = ` AND (short_name = ? OR substr(short_name, ?) = ?)`
	l := &linker{found: map[lookup][]symbolRef{}}
	for _, p := range []struct {
		stmt  **sql.Stmt
		where string
	}{
		{&l.byName, `short_name = ?`},
		{&l.byPackage, `package = ?` + orMethod},
		{&l.byFile, `file_id = (SELECT id FROM files WHERE path = ?)` + orMethod},
	} {
		st, err := q.PrepareContext(ctx, sel+p.where)
		if err != nil {
			l.close()
			return nil, fmt.Errorf("link calls: %w", err)
		}
		*p.stmt = st
	}
	return l, nil
}

func (l *linker) close() {
	for _, st := range []*sql.Stmt{l.byName, l.byPackage, l.byFile} {
		if st != nil {
			_ = st.Close()
		}
	}
}

// resolve returns the symbol a call to name means at site, or nil when the
// graph has none or cannot tell which. Only symbols of the caller's language
// family are looked at, the nearest first: the file's own, its package's,
// what it imports, and then the only one of that name. A method is looked for
// no further than the package — the file, where that is the package: beyond
// it, a name says too little about whose it is.
func (l *linker) resolve(ctx context.Context, name string, site callSite) (*symbolRef, error) {
	place := lookup{pkg: site.pkg, name: name}
	if site.pkg == "" {
		place.file = site.path
	}
	refs, err := l.look(ctx, place)
	if err != nil {
		return nil, err
	}
	inPackage := ofFamily(refs, site.lang)
	if site.lang == "go" {
		// A call on something: a method of a type the parser does not know. A
		// function is called by its full name, which is the bare one only where
		// its package has none. Every command is a package main; the directory
		// tells them apart.
		return only(inPackage, func(r symbolRef) bool {
			return (strings.Contains(r.short, ".") || r.fqn == name) && parentDir(r.path) == parentDir(site.path)
		}), nil
	}
	if refs, err = l.look(ctx, lookup{name: name}); err != nil {
		return nil, err
	}
	named := ofFamily(refs, site.lang)

	inFile := func(r symbolRef) bool { return r.path == site.path }
	if r := only(named, inFile); r != nil {
		return r, nil
	}
	if r := only(inPackage, inFile); r != nil {
		return r, nil
	}
	if r := only(inPackage, nil); r != nil {
		return r, nil
	}
	best := importNone
	rank := make(map[int64]importRank, len(named))
	for _, r := range named {
		rank[r.id] = site.importsFrom(r)
		best = max(best, rank[r.id])
	}
	return only(named, func(r symbolRef) bool { return rank[r.id] == best }), nil
}

// only returns the one symbol of refs that keep keeps, nil when there is none
// or more than one. A name that several files declare is one, the first by
// path.
func only(refs []symbolRef, keep func(symbolRef) bool) *symbolRef {
	var found *symbolRef
	for i := range refs {
		if keep != nil && !keep(refs[i]) {
			continue
		}
		if found != nil && found.fqn != refs[i].fqn {
			return nil
		}
		if found == nil || refs[i].path < found.path {
			found = &refs[i]
		}
	}
	return found
}

func ofFamily(refs []symbolRef, lang string) []symbolRef {
	var out []symbolRef
	for _, r := range refs {
		if languageFamily(r.lang) == languageFamily(lang) {
			out = append(out, r)
		}
	}
	return out
}

// look returns the symbols of a name: in a package or a file, its functions
// and methods; anywhere, those whose whole name it is, which no method's is.
func (l *linker) look(ctx context.Context, what lookup) ([]symbolRef, error) {
	refs, ok := l.found[what]
	if ok {
		return refs, nil
	}
	tail := []any{what.name, -(utf8.RuneCountInString(what.name) + 1), "." + what.name}
	var err error
	switch {
	case what.pkg != "":
		refs, err = scanSymbols(l.byPackage.QueryContext(ctx, append([]any{what.pkg}, tail...)...))
	case what.file != "":
		refs, err = scanSymbols(l.byFile.QueryContext(ctx, append([]any{what.file}, tail...)...))
	default:
		refs, err = scanSymbols(l.byName.QueryContext(ctx, what.name))
	}
	if err != nil {
		return nil, fmt.Errorf("symbols named %s: %w", what.name, err)
	}
	l.found[what] = refs
	return refs, nil
}

func scanSymbols(rows *sql.Rows, err error) ([]symbolRef, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []symbolRef
	for rows.Next() {
		var r symbolRef
		if err := rows.Scan(&r.id, &r.fqn, &r.short, &r.path, &r.lang); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// importRank is how surely a file's imports name the file or the package a
// symbol is in.
type importRank int

const (
	importNone  importRank = iota
	importLoose            // its path ends in what is imported
	importExact
)

// importsFrom ranks a symbol by what the call's file imports.
func (s callSite) importsFrom(r symbolRef) importRank {
	best := importNone
	for _, imp := range s.imports {
		best = max(best, s.importNames(imp, r))
	}
	return best
}

func (s callSite) importNames(imp string, r symbolRef) importRank {
	switch languageFamily(s.lang) {
	case "web":
		file := webModule(r.path)
		names := func(module string) bool { return file == module || file == module+"/index" }
		switch {
		case strings.HasPrefix(imp, "."):
			if names(webModule(path.Join(path.Dir(s.path), imp))) {
				return importExact
			}
		case s.lang == "html":
			if imp == r.path { // a <script src>, resolved when the page was parsed
				return importExact
			}
		case strings.HasPrefix(imp, "@/"), strings.HasPrefix(imp, "~/"), strings.HasPrefix(imp, "/"):
			// An alias for a source root only the bundler's config knows.
			_, module, _ := strings.Cut(webModule(imp), "/")
			if names(module) || endsIn(file, "/", module) || endsIn(file, "/", module+"/index") {
				return importLoose
			}
		}
	case "python":
		module := strings.TrimSuffix(strings.ReplaceAll(strings.TrimSuffix(r.path, ".py"), "/", "."), ".__init__")
		return rankOf(module == imp, endsIn(module, ".", imp))
	case "c":
		header := pathStem(strings.Trim(imp, `"<>`))
		file := pathStem(r.path)
		return rankOf(file == path.Join(path.Dir(s.path), header), file == header || endsIn(file, "/", header))
	case "rust":
		// The first segment is crate, super, self or another crate's name.
		first, rest, ok := strings.Cut(imp, "::")
		if ok && first != "std" && first != "core" && first != "alloc" &&
			strings.Contains("::"+r.fqn+"::", "::"+rest+"::") {
			return importLoose
		}
	case "jvm", "csharp", "php":
		// The symbol itself, or the package it is in.
		name := strings.Trim(strings.ReplaceAll(imp, `\`, "."), ".")
		fqn := strings.ReplaceAll(r.fqn, `\`, ".")
		return rankOf(name == fqn, strings.HasPrefix(fqn, name+"."))
	}
	return importNone
}

func rankOf(exact, loose bool) importRank {
	switch {
	case exact:
		return importExact
	case loose:
		return importLoose
	}
	return importNone
}

func endsIn(name, sep, tail string) bool { return strings.HasSuffix(name, sep+tail) }

func pathStem(p string) string { return strings.TrimSuffix(p, path.Ext(p)) }

// webModule is a script's path as an import names it: without the extension,
// which is .js for a .ts file as often as not.
func webModule(p string) string {
	switch path.Ext(p) {
	case ".js", ".jsx", ".ts", ".tsx":
		return pathStem(p)
	}
	return p
}

// isExternal reports an edge to outside the project, when it has no target. A
// bare name in Go is a method's, never a builtin's: x.close().
func isExternal(e Edge, lang, modulePath string) bool {
	return e.IsExternal || (lang != "go" || qualified(e.TargetFQN)) && isExternalTarget(e.TargetFQN, modulePath)
}

func isExternalTarget(fqn, modulePath string) bool {
	fqn = strings.TrimSpace(fqn)
	if fqn == "" {
		return false
	}
	if modulePath != "" && (fqn == modulePath ||
		strings.HasPrefix(fqn, modulePath+".") ||
		strings.HasPrefix(fqn, modulePath+"/")) {
		return false
	}
	if goBuiltins[fqn] {
		return true
	}
	first, _, hasSlash := strings.Cut(fqn, "/")
	if hasSlash && !strings.Contains(first, ".") {
		return true
	}
	if !hasSlash {
		pkg, _, ok := strings.Cut(fqn, ".")
		if ok && stdlibRoot[pkg] {
			return true
		}
	}
	return false
}

// lastDotSegment is the identifier after the last dot: "Agent.Run" → "Run",
// "pkg/path.Run" → "Run", "Run" → "Run".
func lastDotSegment(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i+1:]
	}
	return name
}

// owesLinks reports whether linkCalls has files to go through.
func (s *Store) owesLinks(ctx context.Context) (owed bool, err error) {
	if s.db == nil {
		return false, errStoreClosed
	}
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE linked = 0)`).Scan(&owed); err != nil {
		return false, fmt.Errorf("calls to link: %w", err)
	}
	return owed, nil
}

// linkCalls points the calls the parser had only a name for at the symbols
// they mean, in the files whose calls are not linked (files.linked): those
// just saved, and those with a call to a name that a symbol got or lost since
// (reopenCalls). It runs once a pass has saved everything, so what a call is
// linked to does not depend on the order the files came in; a pass that is
// cut short before it leaves the files marked for the next one. Returns how
// many edges were looked at and how many linked.
func (s *Store) linkCalls(ctx context.Context) (candidates, linked int, err error) {
	if s == nil || s.db == nil {
		return 0, 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("link calls: begin tx: %w", err)
	}
	defer tx.Rollback()

	type file struct {
		id   int64
		site callSite
	}
	var files []file
	rows, err := tx.QueryContext(ctx, `SELECT id, path, language, COALESCE(package, '') FROM files WHERE linked = 0`)
	if err != nil {
		return 0, 0, fmt.Errorf("link calls: %w", err)
	}
	for rows.Next() {
		var f file
		if err := rows.Scan(&f.id, &f.site.path, &f.site.lang, &f.site.pkg); err != nil {
			rows.Close()
			return 0, 0, fmt.Errorf("link calls: %w", err)
		}
		files = append(files, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, fmt.Errorf("link calls: %w", err)
	}
	if len(files) == 0 {
		return 0, 0, nil
	}

	l, err := newLinker(ctx, tx)
	if err != nil {
		return 0, 0, err
	}
	defer l.close()
	var stmts []*sql.Stmt
	defer func() {
		for _, st := range stmts {
			_ = st.Close()
		}
	}()
	for _, q := range []string{
		`SELECT target_fqn FROM file_imports WHERE file_id = ?`,
		// CROSS JOIN: from the file's nodes to their edges. Left to choose,
		// SQLite starts at every edge without a target.
		`SELECT e.id, e.target_fqn FROM nodes n CROSS JOIN edges e ON e.source_id = n.id
		  WHERE n.file_id = ? AND e.target_id IS NULL AND e.relation IN ('calls', 'instantiates')
		    AND (e.is_external = 0 OR ? <> 'go')`,
		`UPDATE OR IGNORE edges SET target_id = ?, target_fqn = ?, called_as = ?, is_external = 0 WHERE id = ?`,
		`DELETE FROM edges WHERE id = ?`,
	} {
		st, err := tx.PrepareContext(ctx, q)
		if err != nil {
			return 0, 0, fmt.Errorf("link calls: prepare: %w", err)
		}
		stmts = append(stmts, st)
	}
	selImports, selCalls, link, drop := stmts[0], stmts[1], stmts[2], stmts[3]

	for _, f := range files {
		calls, err := namedRows(selCalls.QueryContext(ctx, f.id, f.site.lang))
		if err != nil {
			return 0, 0, fmt.Errorf("link calls of %s: %w", f.site.path, err)
		}
		imports, err := namedRows(selImports.QueryContext(ctx, f.id))
		if err != nil {
			return 0, 0, fmt.Errorf("link calls of %s: %w", f.site.path, err)
		}
		for _, i := range imports {
			f.site.imports = append(f.site.imports, i.name)
		}
		for _, c := range calls {
			if qualified(c.name) {
				continue
			}
			candidates++
			target, err := l.resolve(ctx, c.name, f.site)
			if err != nil {
				return 0, 0, fmt.Errorf("link calls of %s: %w", f.site.path, err)
			}
			if target == nil {
				continue
			}
			linked++
			res, err := link.ExecContext(ctx, target.id, target.fqn, c.name, c.id)
			if err != nil {
				return 0, 0, fmt.Errorf("link calls of %s: %w", f.site.path, err)
			}
			// The caller names the same symbol in full elsewhere: that edge is
			// the call, this one its double.
			if n, _ := res.RowsAffected(); n == 0 {
				if _, err := drop.ExecContext(ctx, c.id); err != nil {
					return 0, 0, fmt.Errorf("link calls of %s: %w", f.site.path, err)
				}
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE files SET linked = 1 WHERE linked = 0`); err != nil {
		return 0, 0, fmt.Errorf("link calls: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("link calls: commit: %w", err)
	}
	return candidates, linked, nil
}

type namedRow struct {
	id   int64
	name string
}

// namedRows reads rows of a name, or of an id and a name.
func namedRows(rows *sql.Rows, err error) ([]namedRow, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []namedRow
	for rows.Next() {
		var r namedRow
		dest := []any{&r.id, &r.name}
		if err := rows.Scan(dest[2-len(cols):]...); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// symbolKey is what a call's resolution sees of a node.
type symbolKey struct{ fqn, short, kind, pkg string }

// symbolsOfFile reads a file's symbols from the tables of a schema: "" or
// "main.", which are the graph's own also where an overlay has views of them.
func symbolsOfFile(ctx context.Context, q queryer, schema, path string) (map[symbolKey]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT n.fqn, n.short_name, n.kind, n.package FROM `+schema+`files f JOIN `+schema+`nodes n ON n.file_id = f.id WHERE f.path = ?`, path)
	if err != nil {
		return nil, fmt.Errorf("symbols of %s: %w", path, err)
	}
	defer rows.Close()
	out := map[symbolKey]bool{}
	for rows.Next() {
		var k symbolKey
		if err := rows.Scan(&k.fqn, &k.short, &k.kind, &k.pkg); err != nil {
			return nil, fmt.Errorf("symbols of %s: %w", path, err)
		}
		out[k] = true
	}
	return out, rows.Err()
}

// symbolsOf are the symbols of a parsed file, as symbolsOfFile reads them once
// it is saved.
func symbolsOf(f parsedFile) map[symbolKey]bool {
	out := make(map[symbolKey]bool, len(f.nodes))
	for _, n := range f.nodes {
		if n.Package == "" {
			n.Package = f.pkgName
		}
		out[symbolKey{fqn: n.FQN, short: n.ShortName, kind: n.Kind, pkg: n.Package}] = true
	}
	return out
}

// renamed are the bare names a file's save or delete gives to another symbol
// or takes from one. before and after are the file's symbols; what is in both
// means what it did.
func renamed(before, after map[symbolKey]bool) map[string]bool {
	names := map[string]bool{}
	for _, side := range [][2]map[symbolKey]bool{{before, after}, {after, before}} {
		for k := range side[0] {
			// A node whose FQN is its bare name is found by the linker alone,
			// never by the save that puts it back.
			if !side[1][k] || !qualified(k.fqn) {
				names[lastDotSegment(k.short)] = true
			}
		}
	}
	return names
}

// reopenCalls takes back what the calls to a name were linked to, in every
// file, when a file's save or delete gives the name to another symbol or
// takes it from one: a second function of a name makes a call to it
// ambiguous, a file that moved takes its functions with it. linkCalls looks
// at them again.
func reopenCalls(ctx context.Context, tx *sql.Tx, before, after map[symbolKey]bool) error {
	names := renamed(before, after)
	if len(names) == 0 {
		return nil
	}
	mark, err := tx.PrepareContext(ctx, `
		UPDATE files SET linked = 0 WHERE linked = 1 AND id IN (
			SELECT n.file_id FROM edges e JOIN nodes n ON n.id = e.source_id
			WHERE e.called_as = ?1 OR (e.target_fqn = ?1 AND e.target_id IS NULL AND e.relation IN ('calls', 'instantiates')))`)
	if err != nil {
		return fmt.Errorf("reopen calls: %w", err)
	}
	defer mark.Close()
	reset, err := tx.PrepareContext(ctx, `
		UPDATE OR REPLACE edges SET target_id = NULL, target_fqn = called_as, called_as = NULL WHERE called_as = ?`)
	if err != nil {
		return fmt.Errorf("reopen calls: %w", err)
	}
	defer reset.Close()
	for name := range names {
		if _, err := mark.ExecContext(ctx, name); err != nil {
			return fmt.Errorf("reopen calls to %s: %w", name, err)
		}
		if _, err := reset.ExecContext(ctx, name); err != nil {
			return fmt.Errorf("reopen calls to %s: %w", name, err)
		}
	}
	return nil
}

var goBuiltins = map[string]bool{
	"append": true, "cap": true, "clear": true, "close": true, "complex": true,
	"copy": true, "delete": true, "imag": true, "len": true, "make": true,
	"max": true, "min": true, "new": true, "panic": true, "print": true,
	"println": true, "real": true, "recover": true,
}

var stdlibRoot = map[string]bool{
	"archive": true, "bufio": true, "bytes": true, "cmp": true, "compress": true,
	"container": true, "context": true, "crypto": true, "database": true,
	"debug": true, "embed": true, "encoding": true, "errors": true, "expvar": true,
	"flag": true, "fmt": true, "go": true, "hash": true, "html": true, "image": true,
	"index": true, "io": true, "iter": true, "log": true, "maps": true, "math": true,
	"mime": true, "net": true, "os": true, "path": true, "plugin": true,
	"reflect": true, "regexp": true, "runtime": true, "slices": true, "sort": true,
	"strconv": true, "strings": true, "sync": true, "syscall": true, "testing": true,
	"text": true, "time": true, "unicode": true, "unsafe": true,
}
