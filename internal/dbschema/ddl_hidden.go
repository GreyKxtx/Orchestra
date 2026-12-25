package dbschema

import (
	"slices"
	"strings"
)

// maxLevel is how many DO blocks in one another are read: each is cut into
// tokens again, and nobody writes more than one.
const maxLevel = 4

// block reads DO $$ … $$ of PostgreSQL. One that only runs its statements, or
// runs them and passes over "it is there already", is read as they are; one
// that decides whether to run them leaves what they change unknown.
func (s *schemaState) block(c *cursor) {
	if s.level++; s.level > maxLevel {
		s.partial(WhyUnknownStatement)
		s.level--
		return
	}
	defer func() { s.level-- }()
	toks, runs := blockOf(s.dialect, c.rest())
	if !runs {
		s.hidden(toks)
		return
	}
	if !s.tx.open {
		s.begin() // a block is one of its own
		defer func() { s.end(s.tx.kept) }()
	}
	at := s.at
	for _, stmt := range split(toks) {
		s.apply(stmt, at)
	}
}

// blockOf gives what stands in a DO block, and whether that is statements which
// all are run: then it is those alone.
func blockOf(dialect string, stmt []token) (toks []token, runs bool) {
	i := slices.IndexFunc(stmt, func(t token) bool { return t.kind == text })
	if i < 0 {
		return nil, false
	}
	before, after := quotesOf(stmt[i])
	toks = code(dialect, inside(dialect, stmt[i], before, after))
	decides := wordSet("DECLARE IF CASE LOOP FOR FOREACH WHILE EXECUTE RETURN")
	// A block inside may fail alone, and its END is not the end of this one.
	if len(toks) == 0 || !toks[0].is("BEGIN") || slices.ContainsFunc(toks[1:], func(t token) bool { return t.in(decides) || t.is("BEGIN") }) {
		return toks, false
	}
	toks = toks[1:]
	for i, t := range toks {
		if t.is("EXCEPTION") || t.is("END") {
			if slices.ContainsFunc(toks[i:], func(t token) bool { return t.in(changes) }) {
				return toks, false // it does something else when that fails
			}
			return toks[:i], true
		}
	}
	return toks, true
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

// hidden looks at statements that may run or may not, and says of the tables
// they change that they are not known.
func (s *schemaState) hidden(toks []token) {
	for start := 0; start < len(toks) && !s.tired(); {
		// A piece goes from one word that may begin a statement to the next.
		end := start + 1
		for end < len(toks) && !toks[end].ends() && !toks[end].in(changes) {
			end++
		}
		s.hiddenStatement(&cursor{toks: toks[start:end]})
		start = end
	}
	if slices.ContainsFunc(toks, func(t token) bool {
		return t.is("search_path") || t.kind == text && strings.EqualFold(unquote(t.text), "search_path")
	}) {
		s.partial(WhyDynamicDDL) // which tables are meant from here on
	}
	s.dynamic(toks)
}

var changes = wordSet("CREATE ALTER DROP RENAME")

func (s *schemaState) hiddenStatement(c *cursor) {
	if c.see("RENAME", "TO") || c.see("RENAME", "AS") {
		s.partial(WhyDynamicDDL) // of a table, and it may now have either name
		return
	}
	verb, index, ok := tableStatement(c)
	if !ok {
		return
	}
	if index {
		s.hiddenIndex(c, verb)
		return
	}
	_ = c.take("IF", "NOT", "EXISTS") || c.take("IF", "EXISTS")
	c.take("ONLY")
	for !s.tired() {
		name, ok := s.name(c)
		if !ok {
			return
		}
		s.unsure(name)
		if verb == "RENAME" {
			s.partial(WhyDynamicDDL)
			if c.take("TO") {
				s.name(c)
			}
		}
		if verb != "RENAME" && verb != "DROP" || !c.sign(",") {
			return
		}
	}
}

// unsure says that a table may be there or not, or may be another.
func (s *schemaState) unsure(name sqlName) {
	if name.temp || s.isAside(name.text) {
		return
	}
	if t := s.table(name.text); t != nil {
		at := s.at(name.start, name.end)
		t.partialAt(WhyDynamicDDL, &at)
		return
	}
	if !s.loose { // else the one who makes it is still looked for
		s.partial(WhyDynamicDDL)
	}
	s.dropped = append(s.dropped, gone{name: name.text, at: s.at(name.start, name.end), ifThere: true, needed: s.loose})
}

// hiddenIndex says of the table that it may have an index more, or one less.
func (s *schemaState) hiddenIndex(c *cursor, verb string) {
	c.take("CONCURRENTLY")
	if verb != "CREATE" {
		s.eachName(c, func(name sqlName, _ bool) {
			tables, last := s.indexOwners(name.plain)
			for i := range s.steps(len(tables)) {
				if s.index(tables[i], last) >= 0 {
					at := placeOf(c.toks, s.at)
					tables[i].partialAt(WhyDynamicDDL, &at)
				}
			}
		})
		return
	}
	for !c.done() && !c.take("ON") {
		c.next()
	}
	c.take("ONLY")
	if name, ok := s.name(c); ok {
		s.unsure(name)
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
		inner := inside(s.dialect, t, before, after)
		for i := range inner {
			if !inner[i].in(changes) {
				continue
			}
			c := &cursor{toks: inner, i: i}
			if _, _, ok := tableStatement(c); ok {
				s.partial(WhyDynamicDDL)
				s.hand = append(s.hand, Hand{Reason: HandDynamicDDL, At: s.at(t.start, t.end)})
				break
			}
		}
	}
}

// unknown is a statement that is not read: what it names is not known any more.
// One about a table the model does not have may have made it.
func (s *schemaState) unknown(toks []token) {
	about, known := false, false
	for i := range toks {
		if s.tired() {
			return
		}
		about = about || toks[i].is("TABLE")
		c := &cursor{toks: toks, i: i}
		if name, ok := s.name(c); ok {
			if t := s.table(name.text); t != nil {
				t.partial(WhyUnknownStatement)
				known = true
			}
		}
	}
	if about && (!known || toks[0].is("CREATE")) {
		s.partial(WhyUnknownStatement)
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
	own := aside{kind: kind, name: name.made}
	if kind == "trigger" {
		own.name = name.plain
	}
	s.forget(own.name, kind)
	type mention struct {
		name       string
		start, end int
	}
	var said []mention
	var tables []*Table
	seen := map[*Table]bool{}
	for !c.done() && !s.tired() {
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
		if t := s.table(said[len(said)-1].name); t != nil && !seen[t] {
			seen[t] = true
			tables = append(tables, t)
		}
	}
	keep := func(h Hand) {
		s.spend(handCost + len(h.Table) + len(h.Column))
		s.hand = append(s.hand, h)
	}
	for i := range s.steps(len(said)) {
		m := said[i]
		at := s.at(m.start, m.end)
		found := false
		if t := s.table(m.name); t != nil {
			keep(Hand{Table: t.Name, Reason: reason, At: at})
			found = true
		}
		for i := range s.steps(len(tables)) {
			t := tables[i]
			if col := s.column(t, m.name); col != nil {
				keep(Hand{Table: t.Name, Column: col.Name, Reason: reason, At: at})
				found = true
			}
		}
		if found {
			own.places = append(own.places, at)
		}
	}
	s.addAside(own)
}

// addAside keeps what has a name and is no table.
func (s *schemaState) addAside(a aside) {
	s.hasAside(a.kind, a.name) // so that asides is there
	s.asides[asideKey{a.kind, s.fold(a.name)}]++
	s.aside = append(s.aside, a)
}

// forget drops a view, a trigger or a temporary table, with its places.
func (s *schemaState) forget(name, kind string) bool {
	if !s.hasAside(kind, name) {
		return false
	}
	s.spend(len(s.aside))
	key := asideKey{kind, s.fold(name)}
	i := slices.IndexFunc(s.aside, func(a aside) bool { return a.kind == kind && s.fold(a.name) == key.name })
	gone := map[Place]bool{}
	for _, at := range s.aside[i].places {
		gone[at] = true
	}
	s.aside = slices.Delete(s.aside, i, i+1)
	s.asides[key]--
	if len(gone) > 0 && s.spend(len(gone)+len(s.hand)) {
		s.hand = slices.DeleteFunc(s.hand, func(h Hand) bool { return gone[h.At] })
	}
	return true
}

// isAside reports whether a name is a view's or a temporary table's.
func (s *schemaState) isAside(name string) bool {
	return s.hasAside("view", name) || s.hasAside("temp", name)
}

func (s *schemaState) hasAside(kind, name string) bool {
	if s.asides == nil {
		s.asides = map[asideKey]int{}
		for i := range s.aside {
			s.asides[asideKey{s.aside[i].kind, s.fold(s.aside[i].name)}]++
		}
	}
	return len(s.aside) > 0 && s.asides[asideKey{kind, s.fold(name)}] > 0
}
