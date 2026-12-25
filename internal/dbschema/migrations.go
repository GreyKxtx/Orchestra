package dbschema

import (
	"cmp"
	"path"
	"slices"
	"strings"
)

// sqlFile is a file of SQL as it was read. why is set when it was not, or when
// it is too large; sql is then empty.
type sqlFile struct {
	path string
	hash string
	sql  string
	why  string
	sqlFacts
}

// sqlFacts is what is asked of a file before it is known what it is.
type sqlFacts struct {
	makes, changes bool // see aboutTables
	dialect        string
}

func factsOf(sql string) sqlFacts {
	toks, _ := lex(blankMark(sql))
	makes, changes := aboutTables(toks)
	return sqlFacts{makes, changes, dialectOf(sql)}
}

// migrationFile is a file that is a step of a history, by its name or its marks.
type migrationFile struct {
	stepName
	*sqlFile
	up, down [][2]int // the stretches that do and undo it; one of each at most in most files
}

// migrationFolder is the files of one history.
type migrationFolder struct {
	id    string
	tool  string
	files []migrationFile
	other []string // steps written in another language
}

// migrationFolders takes the files out of all those of SQL that are steps of a
// history, and gives them by folder; rest is what is left, and none of it is
// the way back of anything. others is the rest of the project's files.
func migrationFolders(files []*sqlFile, others []string) (folders []migrationFolder, rest []*sqlFile) {
	byFolder := map[string]*migrationFolder{}
	var order []string
	journals := map[string]bool{}
	for _, file := range others {
		if strings.HasSuffix(file, "/_journal.json") && path.Base(folderOf(file)) == "meta" {
			journals[folderOf(folderOf(file))] = true
		}
	}
	marked := map[*sqlFile]bool{} // it says itself what it is
	for _, f := range files {
		name, ok := readStepName(f.path)
		tool, up, down := sections(f.sql)
		if !ok && tool == "" {
			stem := strings.TrimSuffix(path.Base(f.path), path.Ext(f.path))
			if !wayBack.MatchString(stem) && !backFolders[strings.ToLower(path.Base(folderOf(f.path)))] {
				rest = append(rest, f)
			}
			continue
		}
		m := migrationFile{stepName: name, sqlFile: f, up: up, down: down}
		if tool != "" {
			m.tool = tool
			marked[f] = true
		} else if whole := [][2]int{{0, len(f.sql)}}; m.way == wayDown {
			m.down = whole
		} else {
			m.up = whole
		}
		folder := byFolder[m.folder]
		if folder == nil {
			folder = &migrationFolder{id: m.folder}
			byFolder[m.folder] = folder
			order = append(order, m.folder)
		}
		folder.files = append(folder.files, m)
	}
	// migrations/up beside migrations/down.
	for _, id := range slices.Clone(order) {
		folder := byFolder[id]
		up := byFolder[path.Join(id, "up")]
		if up != nil && !slices.ContainsFunc(folder.files, func(m migrationFile) bool { return m.way != wayDown }) {
			up.files = append(up.files, folder.files...)
			delete(byFolder, id)
		}
	}
	for _, id := range order {
		folder := byFolder[id]
		if folder == nil {
			continue
		}
		isOne := false
		for _, m := range folder.files {
			isOne = isOne || m.way != wayDown && (m.changes || m.why != "")
		}
		if !isOne {
			// Queries that are numbered. What undoes something is none.
			for _, m := range folder.files {
				if m.way != wayDown && !marked[m.sqlFile] {
					rest = append(rest, m.sqlFile)
				}
			}
			continue
		}
		for _, m := range folder.files {
			// The marks say more than a name that has any number in it.
			if folder.tool == "" || marked[m.sqlFile] {
				folder.tool = cmp.Or(m.tool, folder.tool)
			}
		}
		if journals[id] {
			folder.tool = ToolDrizzle
		}
		folder.tool = cmp.Or(folder.tool, ToolNumbered)
		folders = append(folders, *folder)
	}
	for _, file := range others {
		ext := path.Ext(file)
		if ext != ".go" && !otherLanguages[ext] {
			continue
		}
		if _, _, number := readNumber(strings.TrimSuffix(path.Base(file), ext)); number != nil {
			for i := range folders {
				if folders[i].id == folderOf(file) {
					folders[i].other = append(folders[i].other, file)
				}
			}
		}
	}
	return folders, rest
}

// dialect asks every file, for one that is cut short would hide the others. An
// even vote is none.
func (f *migrationFolder) dialect() string {
	votes := map[string]int{}
	for _, m := range f.files {
		for _, up := range m.up {
			votes[dialectOf(m.sql[up[0]:up[1]])]++
		}
	}
	return winner(votes)
}

func winner(votes map[string]int) string {
	best, most := "", 0
	for _, dialect := range []string{SQLite, Postgres, MySQL} {
		switch n := votes[dialect]; {
		case n > most:
			best, most = dialect, n
		case n == most:
			best = ""
		}
	}
	return best
}

// read runs the steps one after another. The way back is never run: it is only
// looked at for being there.
func (f *migrationFolder) read(dialect string) Database {
	s := newSchemaState(dialect)
	db := Database{ID: f.id, From: "migrations", Tool: f.tool, Dialect: dialect}

	var steps []migrationFile
	backs := map[string][]migrationFile{} // by number
	key := func(m migrationFile) string {
		parts := make([]string, 0, len(m.number))
		for _, n := range m.number {
			parts = append(parts, strings.TrimLeft(n, "0"))
		}
		return strings.TrimRight(strings.Join(parts, "."), ".")
	}
	forward := map[string]int{}
	for _, m := range f.files {
		if m.way == wayDown {
			backs[key(m)] = append(backs[key(m)], m)
			continue
		}
		steps = append(steps, m)
		if m.way == wayUp {
			forward[key(m)]++
		}
	}
	slices.SortStableFunc(steps, func(a, b migrationFile) int {
		return cmp.Or(cmp.Compare(a.way, b.way), compareNumbers(a.number, b.number), strings.Compare(a.path, b.path))
	})

	// What cannot be read may have changed any table that is there already, and
	// made more of them.
	lose := func(why string) {
		s.partial(why)
		for i := range s.tables {
			s.tables[i].partial(why)
		}
	}
	for _, m := range f.files {
		file := Place{File: m.path, Line: 1, End: len(m.sql)}
		db.Sources = append(db.Sources, file)
		if m.way == wayDown && !m.sure && m.tool != ToolFlyway && forward[key(m)] == 0 {
			lose(WhyUnknownStatement) // whether it is one is only said by its name
		}
	}
	slices.SortFunc(db.Sources, func(a, b Place) int { return strings.Compare(a.File, b.File) })

	for i, m := range steps {
		s.newFile()
		if m.why != "" {
			lose(m.why)
		}
		if i > 0 && m.way == wayUp && steps[i-1].way == wayUp && compareNumbers(m.number, steps[i-1].number) == 0 {
			s.partial(WhySameNumber)
		}
		lines := linesOf(m.sql)
		for _, up := range m.up {
			s.run(m.sql[up[0]:up[1]], placesIn(m.path, lines, up[0]))
		}
		if m.way == wayAgain {
			continue
		}
		db.Migrations = append(db.Migrations, m.migration(backs[key(m)], lines))
	}
	s.endFile()
	if len(f.other) > 0 {
		lose(WhyUnknownStatement)
	}
	db.take(s)
	return db
}

// run reads a file of SQL, or a stretch of one.
func (s *schemaState) run(sql string, at func(start, end int) Place) {
	toks, ok := lexFor(s.dialect, blankMark(sql))
	if !ok {
		s.partial(WhyUnclosed)
	}
	for _, stmt := range split(toks) {
		s.apply(stmt, at)
	}
}

// blankMark puts white space in the place of the mark some editors begin a
// file with, which would else be a letter of the first word.
func blankMark(sql string) string {
	if rest, ok := strings.CutPrefix(sql, "\ufeff"); ok {
		return "   " + rest
	}
	return sql
}

// migration is the step as it is shown; backs is the files that undo the ones
// of its number.
func (m *migrationFile) migration(backs []migrationFile, lines []int) Migration {
	out := Migration{Version: m.version, Name: strings.TrimSpace(m.name), Up: Place{File: m.path, Line: 1}}
	if len(m.up) > 0 {
		out.Up = placesIn(m.path, lines, m.up[0][0])(0, m.up[len(m.up)-1][1]-m.up[0][0])
	}
	down := func(m *migrationFile, lines []int) {
		if out.Down != nil && out.Down.End > out.Down.Start || len(m.down) == 0 {
			return
		}
		place := placesIn(m.path, lines, m.down[0][0])(0, 0)
		for _, part := range m.down {
			if undoesAnything(blankMark(m.sql[part[0]:part[1]])) || m.why != "" {
				place.End = max(part[1], place.Start+1)
			}
		}
		out.Down = &place
	}
	down(m, lines)
	for i := range backs {
		if len(backs) == 1 || backs[i].name == m.name {
			down(&backs[i], linesOf(backs[i].sql))
		}
	}
	return out
}

// take puts what was read into the database.
func (db *Database) take(s *schemaState) {
	db.Tables, db.ByHand = s.tables, s.hand
	db.Whole, db.Why = s.whole, s.why
}
