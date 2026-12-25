package dbschema

import (
	"bytes"
	"cmp"
	"go/ast"
	"go/parser"
	gotoken "go/token"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// goPackage is the files of one folder that are one package: a constant of one
// may be a part of a query in another.
type goPackage struct {
	key     string // of all that it was read from
	folder  string
	files   []packageFile
	drivers map[string]int // the dialects of the drivers it imports
	lost    string         // why a file of it was not read

	dialect string // the one schema was read with
	schema  *unordered
}

// packageFile is a file as the whole package knows it.
type packageFile struct {
	path  string
	hash  string
	key   string    // of its texts: they depend on the other files as well
	texts []goText  // Whole takes in what the other files do with them
	sees  []textUse // beside texts
	lists []columnList
}

// textUse is what a text is for.
type textUse struct {
	changes bool // it makes or changes tables
	back    bool // it stands in what undoes a migration
}

// goRead is what is kept of a file of Go until it changes.
type goRead struct {
	hash    string
	name    string // of the package
	consts  string // a file of Go that has only its constants
	skipped bool   // it is made by a program
	why     string // it could not be read

	alone     goFile // as it is read without knowing the methods of the others
	aloneKey  string
	joined    goFile
	joinedKey string
}

var generated = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.\r?$`)

// isGenerated looks for the mark where a program puts it: before the package.
func isGenerated(src []byte) bool {
	head := src[:min(len(src), 8<<10)]
	if !bytes.Contains(head, []byte("Code generated")) {
		return false
	}
	at := generated.FindIndex(head)
	begins := bytes.Index(src, []byte("\npackage "))
	return at != nil && !bytes.HasPrefix(src, []byte("package ")) && (begins < 0 || at[0] <= begins)
}

// constsOnly is the file with nothing in it but its constants. All of a package
// have to be known before any file of it is read, and again whenever one changes.
func constsOnly(path string, src []byte) (name, consts string, err error) {
	mode := parser.SkipObjectResolution
	if !bytes.Contains(src, []byte("const")) {
		mode |= parser.PackageClauseOnly
	}
	fset := gotoken.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, mode)
	if err != nil {
		return "", "", err
	}
	var b strings.Builder
	b.WriteString("package " + f.Name.Name + "\n")
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == gotoken.CONST {
			b.Write(src[fset.Position(g.Pos()).Offset:fset.Position(g.End()).Offset])
			b.WriteByte('\n')
		}
	}
	return f.Name.Name, b.String(), nil
}

// The packages that open a database, by the dialect they speak.
var drivers = []struct{ path, dialect string }{
	{"modernc.org/sqlite", SQLite}, {"github.com/mattn/go-sqlite3", SQLite}, {"github.com/ncruces/go-sqlite3", SQLite},
	{"github.com/glebarez/", SQLite}, {"zombiezen.com/go/sqlite", SQLite}, {"crawshaw.io/sqlite", SQLite}, {"gorm.io/driver/sqlite", SQLite},
	{"github.com/lib/pq", Postgres}, {"github.com/jackc/pgx", Postgres}, {"github.com/uptrace/bun/driver/pgdriver", Postgres},
	{"gorm.io/driver/postgres", Postgres}, {"github.com/go-pg/pg", Postgres},
	{"github.com/go-sql-driver/mysql", MySQL}, {"gorm.io/driver/mysql", MySQL},
}

func driverOf(imported string) string {
	for _, d := range drivers {
		if strings.HasPrefix(imported, d.path) {
			return d.dialect
		}
	}
	return ""
}

// Words of the name of what holds the way back of a migration that is written
// in Go. A Download goes nowhere.
var backInGo = regexp.MustCompile(`(?:^|[.0-9_a-z])(?:Down|Rollback|Revert|Undo)(?:$|[0-9_A-Z])|(?:^|[._])(?:down|rollback|revert|undo)(?:$|[0-9_A-Z])`)

func (t *goText) isBack() bool {
	return backInGo.MatchString(t.Func) || backInGo.MatchString(t.Name) || slices.ContainsFunc(t.names, backInGo.MatchString)
}

// readPackage reads the files of one package together; reads is what is known of
// each of them, and is brought up to date.
func (p *project) readPackage(folder string, files []sourceFile, reads []*goRead) goPackage {
	pkg := goPackage{folder: folder, drivers: map[string]int{}}
	consts := map[string][]byte{}
	for i, f := range files {
		if reads[i].why == "" {
			consts[f.path] = []byte(reads[i].consts)
		}
	}
	values := goConsts(consts)
	h := newHash()
	for _, name := range slices.Sorted(maps.Keys(values)) {
		h.add(name, values[name])
	}
	constsKey := h.sum()

	read := func(i int, own map[string]bool) goFile {
		p.r.parsed++
		out, err := readGoOf(files[i].path, files[i].src, values, own)
		if err != nil {
			reads[i].why = cmp.Or(reads[i].why, WhyUnreadable)
		}
		return out
	}
	own := map[string]bool{}
	for i, f := range files {
		g := reads[i]
		if key := hashOf(f.hash, constsKey); g.why == "" && g.aloneKey != key {
			g.alone = read(i, nil)
			g.aloneKey, g.joinedKey = key, ""
		}
		for _, name := range g.alone.Continues {
			own[name] = true
		}
	}
	ownKey := strings.Join(slices.Sorted(maps.Keys(own)), ",")
	outs := make([]goFile, len(files))
	joined, passed := map[string]bool{}, map[string]bool{}
	for i, f := range files {
		g := reads[i]
		if g.why != "" {
			pkg.lost = g.why
			continue
		}
		outs[i] = g.alone
		if len(own) > 0 {
			if key := hashOf(f.hash, constsKey, ownKey); g.joinedKey != key {
				g.joined = read(i, own)
				g.joinedKey = key
			}
			outs[i] = g.joined
		}
		for _, name := range outs[i].Joined {
			joined[name] = true
		}
		for _, name := range outs[i].Passed {
			passed[name] = true
		}
		for _, imported := range outs[i].Imports {
			if d := driverOf(imported); d != "" {
				pkg.drivers[d]++
			}
		}
	}
	h = newHash()
	h.add(constsKey, ownKey)
	h.add(slices.Sorted(maps.Keys(joined))...)
	h.add("")
	h.add(slices.Sorted(maps.Keys(passed))...)
	together := h.sum()
	for i, f := range files {
		if len(outs[i].Texts) == 0 && len(outs[i].Lists) == 0 {
			continue
		}
		file := packageFile{path: f.path, hash: f.hash, key: hashOf(f.hash, together), lists: outs[i].Lists, texts: slices.Clone(outs[i].Texts)}
		for n := range file.texts {
			t := &file.texts[n]
			for _, name := range append([]string{t.Name}, t.names...) {
				if name != "" && (joined[name] || t.asks && passed[name]) {
					t.Whole = false
				}
			}
			toks, _ := lex(t.SQL)
			file.sees = append(file.sees, textUse{changes: changesSchema(toks), back: t.isBack()})
		}
		pkg.files = append(pkg.files, file)
	}
	return pkg
}

// changesSchema reports whether any statement is one that is run for the schema.
func changesSchema(toks []token) bool {
	return slices.ContainsFunc(split(toks), func(stmt []token) bool {
		stmt = code("", stmt)
		return len(stmt) > 0 && (stmt[0].in(changes) || stmt[0].is("DO"))
	})
}

// dialectIn is the dialect its statements about tables are written in, or the
// one of its driver.
func (pkg *goPackage) dialectIn(project string) string {
	votes := map[string]int{}
	for _, f := range pkg.files {
		for i := range f.texts {
			if f.sees[i].changes {
				votes[dialectOf(f.texts[i].SQL)]++
			}
		}
	}
	return cmp.Or(winner(votes), winner(pkg.drivers), project)
}

// read puts together the schema its strings make, nil when they make none.
func (pkg *goPackage) read(dialect string) *unordered {
	if pkg.schema != nil && pkg.dialect == dialect {
		return pkg.schema
	}
	var texts []ddlText
	for _, f := range pkg.files {
		for i := range f.texts {
			t := &f.texts[i]
			if !f.sees[i].changes || f.sees[i].back {
				continue
			}
			toks, closed := lexFor(dialect, t.SQL)
			text := ddlText{toks: valuesOnly(toks), closed: closed, at: func(start, end int) Place { return t.place(f.path, start, end) }}
			for _, l := range f.lists {
				if l.Func == t.Func || l.Func == "" {
					text.lists = append(text.lists, l)
				}
			}
			texts = append(texts, text)
		}
	}
	pkg.dialect, pkg.schema = dialect, readUnordered(dialect, texts)
	return pkg.schema
}

// sources is the files whose strings make or change tables.
func (pkg *goPackage) sources() (places []Place, version string) {
	h := newHash()
	for _, f := range pkg.files {
		for i := range f.texts {
			if f.sees[i].changes && !f.sees[i].back {
				places = append(places, Place{File: f.path, Line: f.texts[i].Line, Start: f.texts[i].at[0], End: f.texts[i].at[len(f.texts[i].at)-1]})
				h.add(f.path, f.hash)
				break
			}
		}
	}
	return places, h.sum()
}
