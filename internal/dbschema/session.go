package dbschema

import (
	"slices"
	"strings"
)

// session is what the statements before said about the ones to come: where a
// name without a schema is looked for.
type session struct {
	path []string    // schemas a plain name is looked for in, "" for public; empty: only that
	home string      // the database USE named first
	tx   transaction // of PostgreSQL
}

// transaction keeps the search path there was: SET LOCAL ends with it, and a
// ROLLBACK takes back any other.
type transaction struct {
	open   bool
	before []string // at its beginning
	kept   []string // what COMMIT leaves
	moved  bool     // the path was set inside
}

// maxPath is how many schemas of a search path are followed. Every plain name
// is looked for in each.
const maxPath = 16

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

// endOf reads what follows COMMIT or ROLLBACK.
func (s *schemaState) endOf(c *cursor, path []string) {
	if c.take("PREPARED") {
		return // another one
	}
	_ = c.take("WORK") || c.take("TRANSACTION")
	if c.take("TO") {
		// Which path there was at the savepoint is not kept.
		if s.tx.open && s.tx.moved {
			s.partial(WhyUnknownStatement)
		}
		return
	}
	chain := s.tx.open && c.take("AND", "CHAIN")
	s.end(path)
	if chain {
		s.begin()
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
		case name.kind != quoted && strings.EqualFold(plain, "public"), plain == "public":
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

// use reads USE of MySQL. The tables of the first database are written without
// it, as if there were no other; those of another one with it.
func (s *schemaState) use(c *cursor) {
	if !isName(c.peek()) {
		s.partial(WhyUnknownStatement)
		return
	}
	name := nameOf(s.dialect, c.next())
	switch {
	case s.home == "":
		if len(s.tables) > 0 {
			s.partial(WhyUnknownStatement) // whether they are of this one is not said
		}
		s.home = name
	case s.same(s.home, name):
		s.path = nil
	default:
		s.path = []string{name}
	}
	s.tx.before, s.tx.kept = s.path, s.path // no transaction takes it back
}
