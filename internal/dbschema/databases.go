package dbschema

import (
	"cmp"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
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

// copyOf is a second description of a database, which is known by the rest.
type copyOf struct {
	from, dialect, version string
	db                     *Database
}

// databases finds the databases, and the files of SQL that only ask them.
//
// Every source is read by itself first. What it does to tables it does not make
// is put on them when all are known: nothing that was seen is left out without
// a word.
func (p *project) databases() (dbs []Database, queries []*sqlFile, err error) {
	folders, rest, backs := migrationFolders(p.sql, p.all)
	p.history = folders
	var steps, inGo []*source
	for i := range folders {
		if p.stopped() {
			return nil, nil, p.err
		}
		steps = append(steps, p.migrated(&folders[i], nil))
	}
	dumps, queries := p.dumps(rest)
	for _, pkg := range p.packages {
		if p.stopped() {
			return nil, nil, p.err
		}
		if s := pkg.source(p.dialect); s != nil {
			inGo = append(inGo, s)
		}
	}
	used := p.onBases(folders, steps, slices.Concat(dumps, inGo))
	isUsed := func(s *source) bool { return used[s] }

	l := p.newLookup()
	for _, s := range steps {
		s.owner = l.add(s.db)
	}
	l.joined = l.histories(folders, steps)
	p.evidence.joined = l.joined
	dumps = slices.DeleteFunc(dumps, isUsed)
	l.takeIn(dumps)
	made := slices.DeleteFunc(slices.Clone(inGo), isUsed)
	l.takeIn(made)

	for _, s := range slices.Concat(dumps, made) {
		if s.copy {
			l.compare(s)
			owner := &l.dbs[s.owner]
			p.copies = append(p.copies, copyOf{owner.From, owner.Dialect, owner.Version, &s.db})
		}
	}
	for _, s := range slices.Concat(steps, dumps, made) {
		l.place(s)
		l.anyOf(s)
		if !s.copy {
			p.evidence.describe(s.owner, s.left.tables()...)
			continue
		}
		p.evidence.describe(-1, s.left.tables()...)
		for i := range s.db.Tables {
			// Of a table its database has a copy speaks for that one alone.
			t, of := &s.db.Tables[i], -1
			if !s.alike && slices.ContainsFunc(l.find(t.Name), func(at tableAt) bool { return at.db == s.owner }) {
				of = s.owner
			}
			p.evidence.describe(of, t)
		}
	}
	for i := range folders {
		if left := &steps[i].left; len(left.changed) == 0 && len(left.gone) == 0 && left.any == nil {
			for _, m := range folders[i].files {
				m.step = true
			}
		}
	}
	for _, f := range backs {
		if f.changes && !p.stopped() {
			dialect := cmp.Or(f.dialect, p.dialect)
			back := p.schema(hashOf("back", f.path, dialect, f.hash), func() *source {
				u := readUnordered(dialect, []ddlText{f.text(dialect)})
				s := &source{left: u.left}
				s.db.take(u.schemaState)
				return s
			})
			for i := range back.db.Tables {
				p.evidence.describe(-1, &back.db.Tables[i])
			}
			p.evidence.describe(-1, back.left.tables()...)
		}
	}
	for _, pkg := range p.packages {
		p.evidence.describe(-1, pkg.backs...)
	}
	for _, f := range queries {
		if f.changes && !p.stopped() {
			dialect := cmp.Or(f.dialect, p.dialect)
			change := p.schema(hashOf("change", f.path, dialect, f.hash, strconv.FormatBool(f.doubt)), func() *source {
				u := readUnordered(dialect, []ddlText{f.text(dialect)})
				return &source{left: u.left}
			})
			change.owner = -1
			if f.drops {
				change.left = l.clears(change.left)
			}
			l.place(change)
			p.evidence.describe(-1, change.left.tables()...)
			l.anyOf(change)
		}
	}
	for _, s := range inGo {
		if used[s] || s.owner < 0 || s.copy {
			l.handOver(s.pkg)
		}
	}
	l.links()
	if p.stopped() {
		return nil, nil, p.err
	}

	// A folder that only changes the tables of others is none by itself.
	dbs = slices.DeleteFunc(l.dbs, func(db Database) bool { return len(db.Tables) == 0 && db.Whole })
	slices.SortStableFunc(dbs, func(a, b Database) int { return strings.Compare(a.ID, b.ID) })
	taken := map[string]bool{}
	for i := range dbs {
		db := &dbs[i]
		db.Name = nameOfDatabase(db.ID)
		if taken[db.ID] {
			db.ID += ":" + db.From
			for id, n := db.ID, 2; taken[db.ID]; n++ {
				db.ID = id + ":" + strconv.Itoa(n)
			}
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

// migrated reads a folder of migrations, or gives what it was read as; base is
// the schema it goes on from, if that is described elsewhere.
func (p *project) migrated(f *migrationFolder, base *source) *source {
	h := newHash()
	version := newHash()
	slices.SortFunc(f.files, func(a, b migrationFile) int { return strings.Compare(a.path, b.path) })
	if base != nil {
		version.add("base", base.db.ID, base.db.From, base.db.Version)
	}
	for _, m := range f.files {
		version.add(m.path, m.hash)
	}
	dialect := f.dialect()
	if base != nil {
		dialect = cmp.Or(dialect, base.db.Dialect)
	}
	dialect = cmp.Or(dialect, p.dialect)
	h.add(f.id, f.tool, dialect, version.sum())
	h.add(f.other...)
	return p.schema(h.sum(), func() *source {
		s := f.read(dialect, base)
		s.db.Version = version.sum()
		return s
	})
}

// schema gives a schema that was read before out of the same, or reads it. The
// lists of it that are changed later are the caller's own.
func (p *project) schema(key string, read func() *source) *source {
	kept, ok := p.old.schemas[key]
	if !ok {
		if kept, ok = p.now.schemas[key]; !ok {
			p.r.ran++
			kept = *read()
		}
	}
	p.now.schemas[key] = kept
	kept.db.Tables, kept.db.ByHand = slices.Clone(kept.db.Tables), slices.Clone(kept.db.ByHand)
	return &kept
}

// Names a file with a schema often has. One that cannot be read is known by
// nothing else.
var schemaFile = regexp.MustCompile(`(?i)schema|structure|ddl|tables`)

// dumps is the databases that files of SQL describe, a folder for each. queries
// is the files that describe none.
func (p *project) dumps(files []*sqlFile) (dumps []*source, queries []*sqlFile) {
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
		if p.stopped() {
			return nil, nil
		}
		votes := map[string]int{}
		for _, f := range made[folder] {
			votes[f.dialect]++
		}
		delete(votes, "")
		if len(votes) < 2 {
			dumps = append(dumps, p.dump(folder, cmp.Or(winner(votes), p.dialect), made[folder]))
			continue
		}
		// One schema is written for several databases, a file for each. A file
		// that does not say for which may be a part of any.
		for _, dialect := range slices.Sorted(maps.Keys(votes)) {
			dumps = append(dumps, p.dump(folder, dialect, slices.DeleteFunc(slices.Clone(made[folder]), func(f *sqlFile) bool {
				return f.dialect != "" && f.dialect != dialect
			})))
		}
	}
	return dumps, queries
}

func (f *sqlFile) text(dialect string) ddlText {
	toks, closed := lexFor(dialect, blankMark(f.sql))
	return ddlText{toks: toks, closed: closed, at: placesIn(f.path, linesOf(f.sql), 0), ends: true, doubt: f.doubt}
}

func (p *project) dump(folder, dialect string, files []*sqlFile) *source {
	version := newHash()
	for _, f := range files {
		version.add(f.path, f.hash, strconv.FormatBool(f.doubt))
	}
	base := func(dialect string) *unordered {
		var texts []ddlText
		why := ""
		for _, f := range files {
			why = cmp.Or(why, f.why)
			texts = append(texts, f.text(dialect))
		}
		u := readUnordered(dialect, texts)
		if why != "" {
			u.partial(why)
		}
		return u
	}
	s := p.schema(hashOf("dump", folder, dialect, version.sum()), func() *source {
		s := &source{db: Database{ID: folder, From: "sql", Dialect: dialect, Version: version.sum()}}
		for _, f := range files {
			s.db.Sources = append(s.db.Sources, Place{File: f.path, Line: 1, End: len(f.sql)})
		}
		u := base(dialect)
		s.db.take(u.schemaState)
		s.left = u.left
		return s
	})
	s.base = base // of this pass: it holds the files
	return s
}
