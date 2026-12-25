package dbschema

import (
	"cmp"
	"maps"
	"path"
	"regexp"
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
	doubt bool // see ddlText.doubt
	// step says that it is one of a history that changes no tables of others.
	step   bool
	undone [][2]int // the stretches that are known to undo what is run
}

// sqlFacts is what is asked of a file before it is known what it is.
type sqlFacts struct {
	makes, changes bool // see aboutTables
	dialect        string
	drops          bool    // it drops things and does nothing else
	speaks         bool    // it has words of statements about tables, see mayDescribe
	unclosed       bool    // a string or a comment in it has no end
	strays         []stray // without the file
	makers         []maker
	runs           []string // the files of SQL a script gives to a client
	modules        []string // the folders of others a manifest names
}

func factsOf(sql string) sqlFacts {
	sql = blankMark(sql)
	toks, closed := lex(sql)
	makes, changes := aboutTables(toks)
	f := sqlFacts{makes: makes, changes: changes, dialect: dialectOf(sql), drops: onlyDrops(toks), speaks: mayDescribe([]byte(sql)), unclosed: !closed}
	var lines []int
	f.strays = straysIn(sql, toks, func(start, end int) Place {
		if lines == nil {
			lines = linesOf(sql)
		}
		return placesIn("", lines, 0)(start, end)
	})
	return f
}

// onlyDrops reports whether a text is a script that clears a database.
func onlyDrops(toks []token) bool {
	drops := false
	for _, stmt := range split(toks) {
		if stmt = code("", stmt); len(stmt) == 0 {
			continue
		}
		switch first := stmt[0]; {
		case first.is("DROP"):
			drops = true
		case !first.in(aroundDrops):
			return false
		}
	}
	return drops
}

var aroundDrops = wordSet("SET BEGIN START COMMIT END USE PRAGMA")

// migrationFile is a file that is a step of a history, by its name or its marks.
type migrationFile struct {
	stepName
	*sqlFile
	guessed  bool     // whether it is ever run is not known
	up, down [][2]int // the stretches that do and undo it; one of each at most in most files
}

// migrationFolder is the files of one history.
type migrationFolder struct {
	id    string
	tool  string
	files []migrationFile
	other []string // steps written in another language
	// beside is the newest step of the folders that are counted together with
	// this one, see countsWith.
	beside *stepName
}

// migrationFolders takes the files out of all those of SQL that are steps of a
// history, and gives them by folder; rest is what is left, and none of it is
// the way back of anything; backs is what may be one, by its name alone, and is
// not run. others is the rest of the project's files.
func migrationFolders(files []*sqlFile, others []string) (folders []migrationFolder, rest, backs []*sqlFile) {
	byFolder := map[string]*migrationFolder{}
	var order []string
	journals := map[string]bool{}
	for _, file := range others {
		if strings.HasSuffix(file, "/_journal.json") && path.Base(folderOf(file)) == "meta" {
			journals[folderOf(folderOf(file))] = true
		}
	}
	marked := map[*sqlFile]bool{} // it says itself what it is
	beside := map[string]bool{}   // the files there are, without what says that they are SQL, and the way on
	for _, f := range files {
		beside[wayOn.ReplaceAllString(strings.TrimSuffix(f.path, path.Ext(f.path)), "")] = true
	}
	for _, f := range files {
		name, ok := readStepName(f.path)
		tool, up, down := sections(f.sql)
		if !ok && tool == "" {
			stem := strings.TrimSuffix(path.Base(f.path), path.Ext(f.path))
			if backFolders[strings.ToLower(path.Base(folderOf(f.path)))] {
				backs = append(backs, f)
				continue
			}
			if back := wayBack.FindStringIndex(stem); back != nil {
				// add_undo.sql may add something of that name.
				if back[0] == 0 || beside[path.Join(folderOf(f.path), stem[:back[0]])] {
					backs = append(backs, f)
					continue
				}
				f.doubt = true
			}
			rest = append(rest, f)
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
			for i := range folder.files {
				folder.files[i].byFolder = false
			}
			up.files = append(up.files, folder.files...)
			delete(byFolder, id)
		}
	}
	for _, id := range order {
		folder := byFolder[id]
		if folder == nil {
			continue
		}
		folder.guess()
		undoes := folder.undoes()
		isOne := false
		for _, m := range folder.files {
			isOne = isOne || m.way != wayDown && (m.changes || m.why != "")
			if m.way == wayDown && !marked[m.sqlFile] && (!m.sure || m.byFolder) && !undoes(&m) {
				backs = append(backs, m.sqlFile)
			} else {
				m.undone = m.down
			}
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
	// migrations/down/add_users.sql beside migrations/0003_add_users.sql.
	backs = slices.DeleteFunc(backs, func(f *sqlFile) bool {
		in := folderOf(f.path)
		if _, ok := readStepName(f.path); ok || !backFolders[strings.ToLower(path.Base(in))] {
			return false
		}
		stem := stemOf(f.path)
		for i := range folders {
			if id := folders[i].id; id != folderOf(in) && id != path.Join(folderOf(in), "up") {
				continue
			}
			for k := range folders[i].files {
				if m := &folders[i].files[k]; m.way == wayUp && !m.guessed && (m.name == stem || stemOf(m.path) == stem) {
					f.undone = [][2]int{{0, len(f.sql)}}
					return true
				}
			}
		}
		return false
	})
	byID := map[string]*migrationFolder{}
	for i := range folders {
		byID[folders[i].id] = &folders[i]
	}
	for _, file := range others {
		ext := path.Ext(file)
		if ext != ".go" && !otherLanguages[ext] {
			continue
		}
		stem, id := strings.TrimSuffix(path.Base(file), ext), folderOf(file)
		if flywayStep.MatchString(stem) {
			if byID[id] == nil { // code and SQL lie in two trees of one form
				id = codeTree.ReplaceAllString(id, "${1}resources${2}")
			}
		} else if _, _, number := readNumber(stem); number == nil {
			continue
		}
		if folder := byID[id]; folder != nil {
			folder.other = append(folder.other, file)
		}
	}
	return folders, rest, backs
}

var (
	flywayStep = regexp.MustCompile(`^(?:V[0-9][0-9._]*|R)__`)
	codeTree   = regexp.MustCompile(`(^|/)(?:java|kotlin|scala|groovy)(/|$)`)
)

// guess takes a file for a step when only a word in its name says that it is
// the way back, and there is nothing of that number to undo: 003_add_rollback.
func (f *migrationFolder) guess() {
	forward := map[string]bool{}
	for _, m := range f.files {
		if m.way == wayUp {
			forward[m.key()] = true
		}
	}
	for i := range f.files {
		if m := &f.files[i]; m.way == wayDown && !m.sure && m.tool != ToolFlyway && !forward[m.key()] {
			m.way, m.guessed = wayUp, true
			if len(m.up) == 0 {
				m.up, m.down = m.down, nil
			}
			m.version, m.name, m.number = readNumber(strings.TrimSuffix(path.Base(m.path), path.Ext(m.path)))
		}
	}
}

// undoes tells of a file that only its name marks as a way back whether it is
// one for certain: a step on of the same number stands beside it, and of the
// same name when both have one, or one of the same name when it lies in a folder
// for them. The number alone does not do, as 3_add_rollback may be a step of
// another branch than 3_users; nor does the name without that folder, as
// 12_add_users_undo may be the step after 11_add_users.
func (f *migrationFolder) undoes() func(m *migrationFile) bool {
	type step struct{ number, name string }
	steps, numbers, names := map[step]bool{}, map[string]bool{}, map[string]bool{}
	for i := range f.files {
		if m := &f.files[i]; m.way == wayUp && !m.guessed {
			name := strings.ToLower(strings.TrimLeft(endsUp.ReplaceAllString("_"+m.name, ""), "_"))
			steps[step{m.key(), name}], numbers[m.key()], names[m.name] = true, true, m.name != ""
		}
	}
	return func(m *migrationFile) bool {
		return m.way == wayDown && (m.byFolder && names[m.name] || steps[step{m.key(), strings.ToLower(strings.TrimLeft(m.name, "_"))}] ||
			steps[step{m.key(), ""}] || m.name == "" && numbers[m.key()])
	}
}

// key is the number in the form in which equal ones are equal.
func (s *stepName) key() string {
	parts := make([]string, 0, len(s.number))
	for _, n := range s.number {
		parts = append(parts, strings.TrimLeft(n, "0"))
	}
	return strings.TrimRight(strings.Join(parts, "."), ".")
}

// dialect asks every file, for one that is cut short would hide the others. An
// even vote is none.
func (f *migrationFolder) dialect() string {
	votes := map[string]int{}
	for _, m := range f.files {
		for _, up := range m.up {
			if up == [2]int{0, len(m.sql)} { // it is known since the file was read
				votes[m.sqlFacts.dialect]++
				continue
			}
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
// looked at for being there. base is what was there before the first one.
func (f *migrationFolder) read(dialect string, base *source) *source {
	s := newSchemaState(dialect)
	out := &source{db: Database{ID: f.id, From: "migrations", Tool: f.tool, Dialect: dialect}}
	db := &out.db
	if base != nil {
		db.Sources = slices.Clone(base.db.Sources)
		u := base.base(dialect)
		s, out.left = u.schemaState, u.left
		s.loose, s.asides = false, nil
		s.based = map[string]bool{}
		for i := range s.tables {
			s.based[s.fold(s.tables[i].Name)] = true
		}
	}
	s.keeps, s.made = true, maps.Clone(s.based)

	var steps []migrationFile
	backs := map[string][]migrationFile{} // by number
	for _, m := range f.files {
		db.Sources = append(db.Sources, Place{File: m.path, Line: 1, End: len(m.sql)})
		if m.way == wayDown {
			backs[m.key()] = append(backs[m.key()], m)
			continue
		}
		steps = append(steps, m)
	}
	slices.SortStableFunc(steps, func(a, b migrationFile) int {
		return cmp.Or(cmp.Compare(a.way, b.way), compareNumbers(a.number, b.number), strings.Compare(a.path, b.path))
	})

	// What cannot be read may have changed any table that is there already, and
	// made more of them.
	lose := func(why, file string) {
		at := Place{File: file, Line: 1}
		s.partialAt(why, &at)
		for i := range s.tables {
			s.tables[i].partialAt(why, &at)
		}
	}
	slices.SortFunc(db.Sources, func(a, b Place) int { return strings.Compare(a.File, b.File) })

	for i, m := range steps {
		s.newFile()
		if m.why != "" {
			lose(m.why, m.path)
		}
		if i > 0 && m.way == wayUp && steps[i-1].way == wayUp && compareNumbers(m.number, steps[i-1].number) == 0 {
			s.partialAt(WhySameNumber, &Place{File: m.path, Line: 1})
		}
		if m.guessed {
			s.marks = map[string]bool{}
		}
		lines := linesOf(m.sql)
		for _, up := range m.up {
			s.run(m.sql[up[0]:up[1]], placesIn(m.path, lines, up[0]))
		}
		if s.anyTable && out.left.any == nil {
			out.left.any = &Place{File: m.path, Line: 1}
			if s.why == WhyDynamicDDL {
				s.whyAt = out.left.any
			}
		}
		if m.guessed {
			at := Place{File: m.path, Line: 1}
			s.table("") // so that byName is there
			for _, name := range slices.Sorted(maps.Keys(s.marks)) {
				if i, ok := s.byName[name]; ok {
					s.tables[i].partialAt(WhyUnplaced, &at)
				} else {
					s.partialAt(WhyUnplaced, &at)
				}
			}
			s.marks = nil
		}
		if m.way == wayAgain {
			continue
		}
		db.Migrations = append(db.Migrations, m.migration(backs[m.key()], lines))
	}
	s.endFile()
	if len(f.other) > 0 {
		lose(WhyUnknownStatement, f.other[0])
	}
	out.left.add(s.left())
	db.take(s)
	return out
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
	db.Whole, db.Why, db.WhyAt = s.whole, s.why, s.whyAt
}
