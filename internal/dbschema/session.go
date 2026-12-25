package dbschema

import (
	"slices"
	"strings"
)

// session is what the statements before said about the ones to come: where a
// name without a schema is looked for.
type session struct {
	path []string // schemas a plain name is looked for in, "" for public; empty: only that
	db   string   // the one the last USE named
	home string   // the one in force when the first table was made
	tx   transaction
}

// transaction keeps the search path there was: SET LOCAL ends with it, and a
// ROLLBACK takes back any other.
type transaction struct {
	open   bool
	before []string // at its beginning
	kept   []string // what COMMIT leaves
	moved  bool     // the path was set inside

	touched map[string]bool // folded names of the tables changed inside, before and after
}

// maxPath is how many schemas of a search path are followed. Every plain name
// is looked for in each.
const maxPath = 16

// newFile is to be called before the first statement of every file, when one
// state reads several: whoever runs them opens a session for each. The path, a
// transaction left open, temporary tables and PRAGMA end with the one before;
// which database is home does not.
func (s *schemaState) newFile() {
	s.endFile()
	s.session = session{home: s.home}
	s.legacyRename = false
	s.spend(len(s.aside))
	s.aside = slices.DeleteFunc(s.aside, func(a aside) bool { return a.kind == "temp" })
	s.asides = nil
}

// endFile is to be called after the last one. A file that ends inside a
// transaction does not say whether what it did there is kept.
func (s *schemaState) endFile() {
	if s.tx.open {
		s.undone()
		s.tx = transaction{}
	}
}

func (s *schemaState) begin() {
	if !s.tx.open {
		s.tx = transaction{open: true, before: s.path, kept: s.path}
	}
}

// end closes the transaction, if one is open, and leaves this path.
func (s *schemaState) end(path []string) {
	if s.tx.open {
		s.path = path
		s.tx = transaction{}
	}
}

// endOf reads what follows COMMIT, or ROLLBACK when back is set.
func (s *schemaState) endOf(c *cursor, back bool) {
	if c.take("PREPARED") || !s.tx.open {
		return // another one, or none
	}
	if back {
		s.undone()
	}
	_ = c.take("WORK") || c.take("TRANSACTION")
	if c.take("TO") {
		// Which path there was at the savepoint is not kept.
		if s.tx.moved {
			s.partial(WhyUnknownStatement)
		}
		return
	}
	if back {
		s.end(s.tx.before)
	} else {
		s.end(s.tx.kept)
	}
	if c.take("AND", "CHAIN") {
		s.begin()
	}
}

// touch keeps that a table is changed inside a transaction. In MySQL such a
// statement commits by itself, and nothing takes it back.
func (s *schemaState) touch(name string) {
	if s.marks != nil {
		s.marks[s.fold(name)] = true
	}
	if !s.tx.open || s.dialect == MySQL {
		return
	}
	if s.tx.touched == nil {
		s.tx.touched = map[string]bool{}
	}
	s.tx.touched[s.fold(name)] = true
}

// undone says of the tables a ROLLBACK is about that they are not known: what
// they were before is not kept. One that comes back may be missing.
func (s *schemaState) undone() {
	if len(s.tx.touched) == 0 {
		return
	}
	s.partial(WhyUnknownStatement)
	for i := range s.steps(len(s.tables)) {
		if s.tx.touched[s.fold(s.tables[i].Name)] {
			s.tables[i].partial(WhyUnknownStatement)
		}
	}
}

// usePath sets the search path, for the transaction alone when local. Outside
// of one that has no effect in PostgreSQL; but a tool that runs migrations may
// open one around the file, and then it has.
func (s *schemaState) usePath(path []string, local bool) {
	if local && !s.tx.open {
		if !slices.Equal(path, s.path) {
			s.partial(WhyUnknownStatement)
		}
		return
	}
	s.path = path
	s.tx.moved = true
	if !local {
		s.tx.kept = path
	}
}

// setPath reads SET [LOCAL] search_path = …, and SET SCHEMA 'x'.
func (s *schemaState) setPath(c *cursor) {
	local := c.take("LOCAL")
	if !local {
		c.take("SESSION")
	}
	switch {
	case c.take("search_path"):
		_ = c.sign("=") || c.take("TO")
	case c.take("SCHEMA"):
	default:
		return
	}
	s.usePath(s.readPath(c.rest()), local)
}

// readPath reads a search path. A table written without a schema is made in
// the first one and looked for in all. A path that begins with "$user" or
// public, or an empty one, leaves such a name as it is written; one that
// cannot be read, or is too long, leaves unknown which tables are meant.
func (s *schemaState) readPath(list []token) []string {
	var path []string
	for i, item := range splitCommas(list) {
		if !s.spend(1) {
			return path
		}
		if len(item) != 1 || !isName(item[0]) && item[0].kind != text {
			s.partial(WhyUnknownStatement)
			return nil
		}
		name := item[0]
		plain := unquote(name.text)
		schema := ""
		switch {
		case plain == "" || plain == "$user" || name.is("DEFAULT"):
			if i == 0 {
				return nil
			}
			continue
		case name.kind != quoted && strings.EqualFold(plain, "public"), plain == "public", s.isPlain(plain):
		case strings.EqualFold(plain, "pg_catalog"):
			continue
		default:
			if name.kind == text { // 'Auth' is exact, as "Auth" is
				name = token{kind: quoted, text: `"` + plain + `"`}
			}
			schema = nameOf(Postgres, name)
		}
		if slices.ContainsFunc(path, func(p string) bool { return s.same(p, schema) }) {
			continue
		}
		if len(path) == maxPath {
			s.partial(WhyTooLarge)
			return path
		}
		path = append(path, schema)
	}
	if len(path) == 1 && path[0] == "" {
		return nil // public alone is no path
	}
	return path
}

// use reads USE of MySQL. The tables of the home database are written without
// it, as if there were no other; those of another one with it.
func (s *schemaState) use(c *cursor) {
	if !isName(c.peek()) {
		s.partial(WhyUnknownStatement)
		return
	}
	s.db = nameOf(s.dialect, c.next())
	if s.home == "" && len(s.tables) > 0 {
		s.partial(WhyUnknownStatement) // whether they are of this one is not said
		s.home = s.db
	}
	s.path = nil
	if !s.same(s.homeOr(s.db), s.db) {
		s.path = []string{s.db}
	}
	s.tx.before, s.tx.kept = s.path, s.path // no transaction takes it back
}

// homeOr is the home database, or this one while there is none.
func (s *schemaState) homeOr(db string) string {
	if s.home != "" {
		return s.home
	}
	return db
}

// isPlain reports whether a schema is the one of a name without any: public,
// or dbo of SQL Server, which is read as a dialect that is not known.
func (s *schemaState) isPlain(schema string) bool {
	return s.same(schema, "public") || s.dialect == "" && s.same(schema, "dbo")
}
