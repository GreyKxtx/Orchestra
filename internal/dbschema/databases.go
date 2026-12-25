package dbschema

import (
	"cmp"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// foldAs is a name in the form in which equal names of the dialect are equal.
func foldAs(dialect, name string) string {
	if dialect == Postgres {
		return foldPostgres(name)
	}
	return strings.ToLower(unquote(name))
}

// isOwnTable reports whether a migration tool keeps its records in the table.
func isOwnTable(name string) bool {
	_, last := cutSchema(name)
	return ownTables[strings.ToLower(unquote(last))]
}

// databases finds the databases, and the files of SQL that only ask them.
func (p *project) databases() (dbs []Database, queries []*sqlFile, err error) {
	folders, rest := migrationFolders(p.sql, p.all)
	for i := range folders {
		if err := p.ctx.Err(); err != nil {
			return nil, nil, err
		}
		dbs = append(dbs, p.migrated(&folders[i]))
	}
	dbs = slices.DeleteFunc(dbs, func(db Database) bool { return len(db.Tables) == 0 && db.Whole })

	dumps, queries := p.dumps(rest)
	dbs = p.add(dbs, dumps)

	var made []Database
	var from []*goPackage
	for _, pkg := range p.packages {
		if err := p.ctx.Err(); err != nil {
			return nil, nil, err
		}
		places, version := pkg.sources()
		if len(places) == 0 {
			continue
		}
		u := pkg.read(pkg.dialectIn(p.dialect))
		db := Database{ID: pkg.folder, From: "go", Dialect: pkg.dialect, Sources: places, Version: version}
		db.take(u.schemaState)
		db.Tables, db.ByHand = slices.Clone(db.Tables), slices.Clone(db.ByHand)
		if pkg.lost != "" {
			db.partial(pkg.lost)
		}
		made, from = append(made, db), append(from, pkg)
	}
	before := len(dbs)
	dbs = p.add(dbs, made)
	for i, db := range made {
		if n := slices.IndexFunc(dbs[before:], func(added Database) bool { return added.ID == db.ID && added.Version == db.Version }); n >= 0 {
			others := &from[i].schema.others.tables
			for _, t := range *others {
				if !anyHas(dbs, t.Name) {
					dbs[before+n].partial(WhyUnknownTable)
				}
			}
			addedBeside(dbs, *others)
			continue
		}
		addedBeside(dbs, from[i].schema.others.tables)
		from[i].handOver(dbs)
	}

	for _, f := range queries {
		if f.changes {
			dialect := cmp.Or(f.dialect, p.dialect)
			addedBeside(dbs, p.schema(hashOf("change", f.path, dialect, f.hash), func() Database {
				return Database{Tables: readUnordered(dialect, []ddlText{f.text(dialect)}).others.tables}
			}).Tables)
		}
	}

	slices.SortStableFunc(dbs, func(a, b Database) int { return strings.Compare(a.ID, b.ID) })
	taken := map[string]bool{}
	for i := range dbs {
		db := &dbs[i]
		db.Name = nameOfDatabase(db.ID)
		if taken[db.ID] {
			db.ID += ":" + db.From
		}
		taken[db.ID] = true
	}
	return dbs, queries, nil
}

func (db *Database) partial(why string) {
	if db.Whole {
		db.Whole, db.Why = false, why
	}
}

// migrated reads a folder of migrations, or gives what it was read as.
func (p *project) migrated(f *migrationFolder) Database {
	h := newHash()
	version := newHash()
	slices.SortFunc(f.files, func(a, b migrationFile) int { return strings.Compare(a.path, b.path) })
	for _, m := range f.files {
		version.add(m.path, m.hash)
	}
	dialect := cmp.Or(f.dialect(), p.dialect)
	h.add(f.id, f.tool, dialect, version.sum())
	h.add(f.other...)
	return p.schema(h.sum(), func() Database {
		db := f.read(dialect)
		db.Version = version.sum()
		return db
	})
}

// schema gives a schema that was read before out of the same, or reads it. The
// lists of it that are changed later are the caller's own.
func (p *project) schema(key string, read func() Database) Database {
	db, ok := p.old.schemas[key]
	if !ok {
		if db, ok = p.now.schemas[key]; !ok {
			p.r.ran++
			db = read()
		}
	}
	p.now.schemas[key] = db
	db.Tables, db.ByHand = slices.Clone(db.Tables), slices.Clone(db.ByHand)
	return db
}

// Names a file with a schema often has. One that cannot be read is known by
// nothing else.
var schemaFile = regexp.MustCompile(`(?i)schema|structure|ddl|tables`)

// dumps is the databases that files of SQL describe, a folder for each. queries
// is the files that describe none.
func (p *project) dumps(files []*sqlFile) (dbs []Database, queries []*sqlFile) {
	made := map[string][]*sqlFile{}
	var folders []string
	makers := map[string]bool{}
	for _, f := range files {
		makers[folderOf(f.path)] = makers[folderOf(f.path)] || f.makes
	}
	for _, f := range files {
		folder := folderOf(f.path)
		if !f.makes && !(f.why != "" && schemaFile.MatchString(path.Base(f.path))) {
			// One that changes tables, or cannot be read, is a part of the
			// schema that lies beside it.
			beside := makers[folder] && (f.changes || f.why != "")
			if !beside && f.why == "" {
				queries = append(queries, f)
			}
			if !beside {
				continue
			}
		}
		if made[folder] == nil {
			folders = append(folders, folder)
		}
		made[folder] = append(made[folder], f)
	}
	for _, folder := range folders {
		votes := map[string]int{}
		for _, f := range made[folder] {
			votes[f.dialect]++
		}
		delete(votes, "")
		if len(votes) < 2 {
			dbs = append(dbs, p.dump(folder, cmp.Or(winner(votes), p.dialect), made[folder]))
			continue
		}
		// One schema is written for several databases, a file for each. A file
		// that does not say for which may be a part of any.
		for _, dialect := range slices.Sorted(maps.Keys(votes)) {
			dbs = append(dbs, p.dump(folder, dialect, slices.DeleteFunc(slices.Clone(made[folder]), func(f *sqlFile) bool {
				return f.dialect != "" && f.dialect != dialect
			})))
		}
	}
	return dbs, queries
}

func (f *sqlFile) text(dialect string) ddlText {
	toks, closed := lexFor(dialect, blankMark(f.sql))
	return ddlText{toks: toks, closed: closed, at: placesIn(f.path, linesOf(f.sql), 0), ends: true}
}

func (p *project) dump(folder, dialect string, files []*sqlFile) Database {
	version := newHash()
	for _, f := range files {
		version.add(f.path, f.hash)
	}
	return p.schema(hashOf("dump", folder, dialect, version.sum()), func() Database {
		var texts []ddlText
		db := Database{ID: folder, From: "sql", Dialect: dialect, Version: version.sum()}
		why := ""
		for _, f := range files {
			why = cmp.Or(why, f.why)
			db.Sources = append(db.Sources, Place{File: f.path, Line: 1, End: len(f.sql)})
			texts = append(texts, f.text(dialect))
		}
		u := readUnordered(dialect, texts)
		if len(u.others.tables) > 0 {
			u.partial(WhyUnknownTable)
		}
		db.take(u.schemaState)
		if why != "" {
			db.partial(why)
		}
		return db
	})
}

// add puts databases beside those there are, the ones with most tables first.
// One that has the tables of another is a copy of it: a dump of what migrations
// make, a second way to write the same. It is not put there, but what it has
// and the other one does not makes that one partial.
func (p *project) add(dbs, more []Database) []Database {
	order := slices.Clone(more)
	slices.SortStableFunc(order, func(a, b Database) int { return cmp.Compare(len(b.Tables), len(a.Tables)) })
	copyOf := map[int]int{} // which of order is a copy of which of dbs
	for i, db := range order {
		tables := 0
		for _, t := range db.Tables {
			if !isOwnTable(t.Name) {
				tables++
			}
		}
		if tables == 0 && (db.Whole || db.From == "go") {
			continue
		}
		best, most, near := -1, 0, 0
		for of := range dbs {
			names := namesOf(&dbs[of])
			n := 0
			for _, t := range db.Tables {
				if !isOwnTable(t.Name) && names[foldAs(dbs[of].Dialect, t.Name)] != nil {
					n++
				}
			}
			together := sharedFolders(db.ID, dbs[of].ID)
			if n > 0 && 2*n >= tables && (n > most || n == most && together > near) {
				best, most, near = of, n, together
			}
		}
		if best < 0 {
			dbs = append(dbs, db)
		} else {
			copyOf[i] = best
		}
	}
	for i, db := range order {
		of, ok := copyOf[i]
		if !ok {
			continue
		}
		// What cannot be read in a dump may still be read in the migrations.
		addedTo(&dbs[of], db.Tables, db.From == "go")
		for _, t := range db.Tables {
			if !isOwnTable(t.Name) && !anyHas(dbs, t.Name) {
				dbs[of].partial(WhyUnknownTable)
			}
		}
	}
	return dbs
}

// sharedFolders is how many folders two paths begin with together.
func sharedFolders(a, b string) int {
	x, y := strings.Split(a, "/"), strings.Split(b, "/")
	n := 0
	for n < min(len(x), len(y)) && x[n] == y[n] {
		n++
	}
	return n
}

func namesOf(db *Database) map[string]*Table {
	names := make(map[string]*Table, len(db.Tables))
	for i := range db.Tables {
		names[foldAs(db.Dialect, db.Tables[i].Name)] = &db.Tables[i]
	}
	return names
}

func anyHas(dbs []Database, table string) bool {
	return slices.ContainsFunc(dbs, func(db Database) bool { return namesOf(&db)[foldAs(db.Dialect, table)] != nil })
}

// addedBeside looks at tables the code makes or changes by itself, although
// their database is described elsewhere.
func addedBeside(dbs []Database, tables []Table) {
	for i := range dbs {
		addedTo(&dbs[i], tables, true)
	}
}

// addedTo makes the tables of the database partial that have more in another
// place than its description says; doubts tells whether what is not known there
// is a doubt here too.
func addedTo(db *Database, tables []Table, doubts bool) {
	names := namesOf(db)
	for i := range tables {
		known := names[foldAs(db.Dialect, tables[i].Name)]
		if known == nil {
			continue
		}
		if hasMore(db.Dialect, &tables[i], known) {
			known.partial(WhyUnknownStatement)
		}
		if doubts && !tables[i].Whole {
			known.partial(tables[i].Why)
		}
	}
}

// hasMore reports whether a table has a field, a key, a link or an index that
// the known one has not. An index that begins with the same fields does the
// same: servers make some by themselves, and a dump writes them out.
func hasMore(dialect string, t, known *Table) bool {
	fold := func(names []string) []string {
		out := make([]string, len(names))
		for i, name := range names {
			out[i] = foldAs(dialect, name)
		}
		return out
	}
	has := map[string]bool{}
	for _, c := range known.Columns {
		has[foldAs(dialect, c.Name)] = true
	}
	if len(t.Key) > 0 && len(known.Key) == 0 || slices.ContainsFunc(t.Columns, func(c Column) bool { return !has[foldAs(dialect, c.Name)] }) {
		return true
	}
	if slices.ContainsFunc(t.Links, func(l Link) bool {
		return !slices.ContainsFunc(known.Links, func(k Link) bool {
			return foldAs(dialect, k.Table) == foldAs(dialect, l.Table) && slices.Equal(fold(k.Columns), fold(l.Columns))
		})
	}) {
		return true
	}
	method := func(x Index) string { return strings.TrimPrefix(x.Method, "btree") }
	indexes := append(slices.Clone(known.Indexes), Index{Columns: known.Key, Unique: true})
	return slices.ContainsFunc(t.Indexes, func(x Index) bool {
		if x.Implicit && !x.Unique {
			return false
		}
		columns := fold(x.Columns)
		return !slices.ContainsFunc(indexes, func(k Index) bool {
			if x.Unique && (!k.Unique || len(k.Columns) != len(columns)) || k.Partial && !x.Partial || method(k) != method(x) {
				return false
			}
			return len(k.Columns) >= len(columns) && slices.Equal(fold(k.Columns[:len(columns)]), columns)
		})
	})
}

// handOver gives the places a person has to look at to the databases the
// package is about. One that changes a table nobody can name may change any.
func (pkg *goPackage) handOver(dbs []Database) {
	for i := range dbs {
		names := namesOf(&dbs[i])
		for _, h := range slices.Concat(pkg.schema.hand, pkg.schema.others.hand) {
			if h.Table == "" || names[foldAs(dbs[i].Dialect, h.Table)] != nil {
				dbs[i].ByHand = append(dbs[i].ByHand, h)
			}
		}
		if pkg.schema.anyTable {
			dbs[i].partial(WhyDynamicDDL)
		}
	}
}
