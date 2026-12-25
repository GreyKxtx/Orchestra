package dbschema

import (
	"cmp"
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
		addedBeside(dbs, db.Tables)
		addedBeside(dbs, from[i].schema.others.tables)
		from[i].handOver(dbs)
	}

	for _, f := range queries {
		if f.changes {
			dialect := cmp.Or(f.dialect, p.dialect)
			toks, closed := lexFor(dialect, blankMark(f.sql))
			u := readUnordered(dialect, []ddlText{{toks: toks, closed: closed, at: placesIn(f.path, linesOf(f.sql), 0), ends: true}})
			addedBeside(dbs, u.others.tables)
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
	type group struct{ folder, dialect string }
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
		// One schema may be written for several databases, a file for each.
		groups := map[group][]*sqlFile{}
		var order []group
		votes := map[string]int{}
		for _, f := range made[folder] {
			votes[f.dialect]++
		}
		delete(votes, "")
		for _, f := range made[folder] {
			g := group{folder, f.dialect}
			if len(votes) < 2 {
				g.dialect = cmp.Or(winner(votes), p.dialect)
			}
			if groups[g] == nil {
				order = append(order, g)
			}
			groups[g] = append(groups[g], f)
		}
		for _, g := range order {
			dbs = append(dbs, p.dump(g.folder, g.dialect, groups[g]))
		}
	}
	return dbs, queries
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
			toks, closed := lexFor(dialect, blankMark(f.sql))
			texts = append(texts, ddlText{toks: toks, closed: closed, at: placesIn(f.path, linesOf(f.sql), 0), ends: true})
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
// make, a second way to write the same.
func (p *project) add(dbs, more []Database) []Database {
	order := slices.Clone(more)
	slices.SortStableFunc(order, func(a, b Database) int { return cmp.Compare(len(b.Tables), len(a.Tables)) })
	for _, db := range order {
		tables := 0
		for _, t := range db.Tables {
			if !isOwnTable(t.Name) {
				tables++
			}
		}
		if tables == 0 && (db.Whole || db.From == "go") {
			continue
		}
		copied := slices.ContainsFunc(dbs, func(other Database) bool {
			names := namesOf(&other)
			n := 0
			for _, t := range db.Tables {
				if !isOwnTable(t.Name) && names[foldAs(other.Dialect, t.Name)] != nil {
					n++
				}
			}
			return n > 0 && 2*n >= tables
		})
		if !copied {
			dbs = append(dbs, db)
		}
	}
	return dbs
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
// their database is described elsewhere: one that gets a field there has more
// than its description says.
func addedBeside(dbs []Database, tables []Table) {
	for i := range dbs {
		names := namesOf(&dbs[i])
		for _, t := range tables {
			known := names[foldAs(dbs[i].Dialect, t.Name)]
			if known == nil {
				continue
			}
			has := map[string]bool{}
			for _, c := range known.Columns {
				has[foldAs(dbs[i].Dialect, c.Name)] = true
			}
			if slices.ContainsFunc(t.Columns, func(c Column) bool { return !has[foldAs(dbs[i].Dialect, c.Name)] }) {
				known.partial(WhyUnknownStatement)
			}
			if !t.Whole {
				known.partial(t.Why)
			}
		}
	}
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
