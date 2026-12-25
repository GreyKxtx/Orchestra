package dbschema

import (
	"slices"
	"strings"
)

// block reads DO $$ … $$ of PostgreSQL. One that only runs its statements, or
// runs them and passes over "it is there already", is read as they are; one
// that decides whether to run them leaves what they change unknown.
func (s *schemaState) block(c *cursor) {
	for !c.done() && c.peek().kind != text {
		c.next()
	}
	if c.done() {
		return
	}
	t := c.next()
	before, after := quotesOf(t)
	toks := inside(t, before, after)
	decides := wordSet("DECLARE IF CASE LOOP FOR FOREACH WHILE EXECUTE RETURN")
	// A block inside may fail alone, and its END is not the end of this one.
	if len(toks) == 0 || !toks[0].is("BEGIN") || slices.ContainsFunc(toks[1:], func(t token) bool { return t.in(decides) || t.is("BEGIN") }) {
		s.hidden(toks)
		return
	}
	toks = toks[1:]
	for i, t := range toks {
		if t.is("EXCEPTION") || t.is("END") {
			toks = toks[:i]
			break
		}
	}
	at := s.at
	for _, stmt := range split(toks) {
		s.apply(stmt, at)
	}
}

// quotesOf is how long the quotes of a text are, before it and after it.
func quotesOf(t token) (before, after int) {
	switch q := strings.IndexAny(t.text, "'$"); {
	case t.kind == quoted, q < 0:
		return 1, 1
	case t.text[q] == '\'':
		return q + 1, 1 // E'x'
	default:
		tag := strings.IndexByte(t.text[1:], '$') + 2
		return tag, tag
	}
}

// inside is the tokens of a text, with their places in the SQL around it. A
// text that is not closed has none.
func inside(t token, before, after int) []token {
	if len(t.text) < before+after {
		return nil
	}
	toks, _ := lex(t.text[before : len(t.text)-after])
	for i := range toks {
		toks[i].start += t.start + before
		toks[i].end += t.start + before
	}
	return withoutComments(toks)
}

// hidden looks at statements that may run or may not, and says of the tables
// they change that they are not known.
func (s *schemaState) hidden(toks []token) {
	for i := range toks {
		c := &cursor{toks: toks, i: i}
		if atIndexStatement(c) {
			s.hiddenIndex(c)
			continue
		}
		if !c.take("ALTER", "TABLE") && !c.take("CREATE", "TABLE") && !c.take("DROP", "TABLE") && !c.take("RENAME", "TABLE") {
			continue
		}
		_ = c.take("IF", "NOT", "EXISTS") || c.take("IF", "EXISTS")
		c.take("ONLY")
		name, ok := s.name(c)
		if !ok || name.temp || s.isAside(name.text) {
			continue
		}
		if t := s.table(name.text); t != nil {
			t.partial(WhyDynamicDDL)
		} else {
			s.partial(WhyDynamicDDL)
		}
	}
	s.dynamic(toks)
}

func atIndexStatement(c *cursor) bool {
	return c.see("CREATE", "INDEX") || c.see("CREATE", "UNIQUE", "INDEX") || c.see("DROP", "INDEX")
}

// hiddenIndex says of the table that it may have an index more, or one less.
func (s *schemaState) hiddenIndex(c *cursor) {
	if c.take("DROP", "INDEX") {
		c.take("CONCURRENTLY")
		s.eachName(c, func(name sqlName, _ bool) {
			tables, last := s.indexOwners(name.text)
			for _, t := range tables {
				if s.index(t, last) >= 0 {
					t.partial(WhyDynamicDDL)
				}
			}
		})
		return
	}
	for !c.done() && !c.take("ON") {
		if t := c.next(); t.kind == punct && t.text == ";" {
			return
		}
	}
	c.take("ONLY")
	if name, ok := s.name(c); !ok || name.temp || s.isAside(name.text) {
		return
	} else if t := s.table(name.text); t != nil {
		t.partial(WhyDynamicDDL)
	} else {
		s.partial(WhyDynamicDDL)
	}
}

// dynamic looks for a statement about a table that is itself a text: a
// variable or EXECUTE will run it.
func (s *schemaState) dynamic(toks []token) {
	for _, t := range toks {
		if t.kind != text && t.kind != quoted {
			continue
		}
		before, after := quotesOf(t)
		inner := inside(t, before, after)
		for i := range inner {
			c := &cursor{toks: inner, i: i}
			if c.see("ALTER", "TABLE") || c.see("CREATE", "TABLE") || c.see("DROP", "TABLE") || c.see("RENAME", "TABLE") || atIndexStatement(c) {
				s.partial(WhyDynamicDDL)
				s.hand = append(s.hand, Hand{Reason: HandDynamicDDL, At: s.at(t.start, t.end)})
				break
			}
		}
	}
}

// unknown is a statement that is not read: what it names is not known any more.
func (s *schemaState) unknown(toks []token) {
	for i := range toks {
		c := &cursor{toks: toks, i: i}
		if name, ok := s.name(c); ok {
			if t := s.table(name.text); t != nil {
				t.partial(WhyUnknownStatement)
			}
		}
	}
}

// mentions keeps the places where a view or a trigger names a table and its
// fields: a rename does not reach them.
func (s *schemaState) mentions(c *cursor, kind, reason string) {
	c.take("IF", "NOT", "EXISTS")
	name, ok := s.name(c)
	if !ok {
		return
	}
	s.forget(name.text, kind)
	own := aside{kind: kind, name: name.text}
	type mention struct {
		name       string
		start, end int
	}
	var said []mention
	var tables []*Table
	for !c.done() {
		if !isName(c.peek()) {
			c.next()
			continue
		}
		from := c.i
		if n, ok := s.name(c); ok && s.table(n.text) != nil {
			said = append(said, mention{n.text, n.start, n.end})
		} else {
			// a.b: a may be a table, and b is then its field.
			c.i = from + 1
			said = append(said, mention{nameOf(s.dialect, c.toks[from]), c.toks[from].start, c.toks[from].end})
		}
		if t := s.table(said[len(said)-1].name); t != nil && !slices.Contains(tables, t) {
			tables = append(tables, t)
		}
	}
	for _, m := range said {
		at := s.at(m.start, m.end)
		found := false
		if t := s.table(m.name); t != nil {
			s.hand = append(s.hand, Hand{Table: t.Name, Reason: reason, At: at})
			found = true
		}
		for _, t := range tables {
			if col := s.column(t, m.name); col != nil {
				s.hand = append(s.hand, Hand{Table: t.Name, Column: col.Name, Reason: reason, At: at})
				found = true
			}
		}
		if found {
			own.places = append(own.places, at)
		}
	}
	s.aside = append(s.aside, own)
}

// forget drops a view, a trigger or a temporary table, with its places.
func (s *schemaState) forget(name, kind string) bool {
	i := slices.IndexFunc(s.aside, func(a aside) bool { return a.kind == kind && sameName(s.dialect, a.name, name) })
	if i < 0 {
		return false
	}
	places := s.aside[i].places
	s.aside = slices.Delete(s.aside, i, i+1)
	if len(places) > 0 {
		s.hand = slices.DeleteFunc(s.hand, func(h Hand) bool { return slices.Contains(places, h.At) })
	}
	return true
}

func (s *schemaState) isAside(name string) bool {
	return slices.ContainsFunc(s.aside, func(a aside) bool { return a.kind != "trigger" && sameName(s.dialect, a.name, name) })
}
