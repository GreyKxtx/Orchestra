package dbschema

import (
	"regexp"
	"slices"
	"strings"
)

// fileAnswers is what the queries of a file ask of the databases, by their
// place in the list. key says of which text of the file, and which schemas.
type fileAnswers struct {
	key     string
	queries map[int][]Query
	hands   map[int][]Hand
}

// asker puts questions to all the databases there are.
type asker struct {
	dbs     []Database
	readers []*queryReader
	tables  map[string][]int // who has a table, by the last part of its name in small letters
	key     string           // of all the schemas
	p       *project
}

func (p *project) newAsker(dbs []Database) *asker {
	a := &asker{dbs: dbs, tables: map[string][]int{}, p: p}
	h := newHash()
	for i := range dbs {
		db := &dbs[i]
		a.readers = append(a.readers, newQueryReader(db.Tables, db.Dialect))
		h.add(db.ID, db.Dialect, db.Version, db.Why)
		for _, t := range db.Tables {
			h.add(t.Name, t.Why)
			_, last := cutSchema(t.Name)
			last = strings.ToLower(unquote(last))
			if who := a.tables[last]; len(who) == 0 || who[len(who)-1] != i {
				a.tables[last] = append(who, i)
			}
		}
	}
	a.key = h.sum()
	return a
}

// ask gives the queries of the project to its databases, and the places in
// other languages that name their tables.
func (p *project) ask(dbs []Database, queries []*sqlFile) error {
	a := p.newAsker(dbs)
	give := func(path, key string, read func(out *fileAnswers)) error {
		if err := p.ctx.Err(); err != nil {
			return err
		}
		key = hashOf(key, a.key)
		out := p.old.answers[path]
		if out == nil || out.key != key {
			out = &fileAnswers{key: key, queries: map[int][]Query{}, hands: map[int][]Hand{}}
			read(out)
			if p.stopped() {
				return p.err // it may be a part of the answers
			}
		}
		p.now.answers[path] = out
		for i := range dbs {
			dbs[i].Queries = append(dbs[i].Queries, out.queries[i]...)
			dbs[i].ByHand = append(dbs[i].ByHand, out.hands[i]...)
		}
		return nil
	}
	for _, f := range queries {
		if err := give(f.path, f.hash, func(out *fileAnswers) { a.file(f, out) }); err != nil {
			return err
		}
	}
	for _, pkg := range p.packages {
		for i := range pkg.files {
			f := &pkg.files[i]
			err := give(f.path, f.key, func(out *fileAnswers) {
				for n := range f.texts {
					if p.stopped() {
						return
					}
					t := &f.texts[n]
					a.ask(question{
						toks: func(dialect string) []token {
							toks, _ := lexFor(dialect, t.SQL)
							return toks
						},
						at: func(start, end int) Place { return t.place(f.path, start, end) }, place: t.place(f.path, 0, len(t.SQL)),
						fn: t.Func, whole: t.Whole, old: f.sees[n].changes || f.sees[n].back,
					}, out)
				}
			})
			if err != nil {
				return err
			}
		}
	}
	for _, path := range p.others {
		f := p.load(path)
		if f.why != "" {
			continue // it would only have given places to look at
		}
		facts, ok := p.old.sql[path]
		if !ok || facts.hash != f.hash {
			facts = keptFacts{f.hash, otherFacts(path, string(f.src))}
		}
		p.now.sql[path] = facts
		p.makers = append(p.makers, facts.makers...)
		p.link(path, facts.modules)
		for _, s := range facts.strays {
			p.evidence.stray(s)
		}
		if err := give(path, f.hash, func(out *fileAnswers) { a.mentions(path, string(f.src), out) }); err != nil {
			return err
		}
	}
	return nil
}

// question is a text with queries in it.
type question struct {
	toks  func(dialect string) []token
	at    func(start, end int) Place
	place Place // of all of it
	fn    string
	whole bool
	// old says that the text runs while the schema is not yet, or no longer,
	// what it is said to be: a field it names may have been there then.
	old bool
}

// ask gives a text to the one database that has more of its tables than any
// other. When several have as many, a person has to say which is meant.
func (a *asker) ask(q question, out *fileAnswers) {
	type answer struct {
		db            int
		tables        []Use // every table that is named, once
		uses, missing []Use
		hand          []Hand
	}
	var best []answer
	texts := map[string][]token{} // by dialect
	who := map[string][]int{}     // and who of it has a table that is named
	blind := false                // the name of a table is put in while the code runs
	for i, db := range a.dbs {
		toks, known := texts[db.Dialect]
		if !known {
			toks = q.toks(db.Dialect)
			var hidden bool
			who[db.Dialect], hidden = a.names(toks)
			texts[db.Dialect] = toks
			blind = blind || hidden
		}
		if _, ok := slices.BinarySearch(who[db.Dialect], i); !ok {
			continue
		}
		a.p.r.asked++
		got := answer{db: i}
		got.uses, got.missing, got.hand = a.readers[i].read(toks)
		named := map[string]bool{}
		for _, u := range got.uses {
			if u.Table != "" && !named[u.Table] {
				named[u.Table] = true
				got.tables = append(got.tables, u)
			}
		}
		for _, h := range got.hand {
			if h.Table != "" && h.Reason == HandMention && !named[h.Table] {
				named[h.Table] = true
				got.tables = append(got.tables, Use{Table: h.Table, At: h.At})
			}
		}
		switch {
		case len(got.tables) == 0:
		case len(best) == 0 || len(got.tables) > len(best[0].tables):
			best = []answer{got}
		case len(got.tables) == len(best[0].tables):
			best = append(best, got)
		}
	}
	if len(best) == 0 {
		if blind {
			for i := range a.dbs {
				out.hands[i] = append(out.hands[i], Hand{Reason: HandBuiltQuery, At: q.place})
			}
		}
		return
	}
	if len(best) > 1 {
		for _, b := range best {
			for _, u := range b.tables {
				out.hands[b.db] = append(out.hands[b.db], Hand{Table: u.Table, Reason: HandAmbiguous, At: q.at(u.At.Start, u.At.End)})
			}
		}
		return
	}
	b := best[0]
	put := func(uses []Use) []Use {
		uses = slices.Clone(uses)
		for i := range uses {
			uses[i].Func, uses[i].At = q.fn, q.at(uses[i].At.Start, uses[i].At.End)
		}
		return uses
	}
	query := Query{At: q.place, Func: q.fn, Whole: q.whole, Uses: put(b.uses)}
	if q.whole && !q.old {
		query.Missing = put(b.missing)
	}
	out.queries[b.db] = append(out.queries[b.db], query)
	if !q.whole {
		for _, u := range b.tables {
			out.hands[b.db] = append(out.hands[b.db], Hand{Table: u.Table, Reason: HandBuiltQuery, At: q.place})
		}
	}
	for _, h := range b.hand {
		if !q.whole && h.Reason == HandUnjudged {
			continue // it is said already, with the table
		}
		h.At = q.at(h.At.Start, h.At.End)
		out.hands[b.db] = append(out.hands[b.db], h)
	}
}

// names gives the databases a text has the name of a table of, in order, and
// reports whether it has one where the name of a table is not known.
func (a *asker) names(toks []token) (who []int, hidden bool) {
	for i, t := range toks {
		if !isName(t) {
			continue
		}
		who = append(who, a.tables[strings.ToLower(unquote(t.text))]...)
		if i > 0 && hasHole(t.text) {
			before := toks[i-1]
			hidden = hidden || before.is("FROM") || before.is("INTO") || before.is("UPDATE") || before.is("JOIN")
		}
	}
	slices.Sort(who)
	return slices.Compact(who), hidden
}

// queryName is how sqlc, and others after it, name the query that follows.
var queryName = regexp.MustCompile(`^--\s*name\s*:\s*([A-Za-z_][A-Za-z0-9_]*)`)

// file asks the statements of a file of SQL that makes no tables, one by one.
func (a *asker) file(f *sqlFile, out *fileAnswers) {
	sql := blankMark(f.sql)
	at := placesIn(f.path, linesOf(f.sql), 0)
	filled := gaps(sql) // a template puts in what stands there
	dialect := a.dbs[0].Dialect
	if len(a.dbs) > 1 {
		dialect = f.dialect
	}
	toks, _ := lexFor(dialect, sql)
	for _, stmt := range split(toks) {
		name := ""
		for _, t := range stmt {
			if t.kind != comment {
				break
			}
			if m := queryName.FindStringSubmatch(t.text); m != nil {
				name = m[1]
			}
		}
		body := code(dialect, stmt)
		if len(body) == 0 {
			continue // only MySQL runs it
		}
		from, to := body[0].start, body[len(body)-1].end
		for len(filled) > 0 && filled[0][1] <= from {
			filled = filled[1:] // both go down the file
		}
		whole := len(filled) == 0 || filled[0][0] >= to
		_, _, changes := tableStatement(&cursor{toks: body})
		a.ask(question{
			toks: func(string) []token { return stmt },
			at:   at, place: at(from, to), fn: name, whole: whole, old: changes,
		}, out)
	}
}

// maxMentions is how many places of one file are given.
const maxMentions = 100

// nearLines is how far from the name of a table one of its fields may stand.
const nearLines = 3

// mentions looks for the names of tables in a language that is not read. A word
// alone says nothing: users is a word of every program. With a field of the
// table near it, it is a place to look at, and no more than that. Each is given
// once for a file.
func (a *asker) mentions(path, src string, out *fileAnswers) {
	type wordAt struct{ start, end, line int }
	words := map[string][]wordAt{}
	line := 1
	for i := 0; i < len(src); {
		c := src[i]
		if !isWordByte(c) {
			if c == '\n' {
				line++
			}
			i++
			continue
		}
		start := i
		for i < len(src) && isWordByte(src[i]) {
			i++
		}
		if i-start <= maxNameLen {
			w := strings.ToLower(src[start:i])
			words[w] = append(words[w], wordAt{start, i, line})
		}
	}
	for i := range a.dbs {
		found := map[Hand]bool{}
		for _, t := range a.dbs[i].Tables {
			_, last := cutSchema(t.Name)
			tables := words[strings.ToLower(unquote(last))]
			if len(tables) == 0 {
				continue
			}
			for _, c := range t.Columns {
				name := strings.ToLower(unquote(c.Name))
				if name == "id" {
					continue // it stands beside every word
				}
				fields := words[name]
				// Both lists go down the file, so one pass finds two that are near.
				for x, y := 0, 0; x < len(tables) && y < len(fields); {
					tab, field := tables[x], fields[y]
					switch {
					case tab.start == field.start || field.line < tab.line-nearLines:
						y++
						continue
					case field.line > tab.line+nearLines:
						x++
						continue
					}
					place := func(w wordAt) Place { return Place{File: path, Line: w.line, Start: w.start, End: w.end} }
					if table := (Hand{Table: t.Name, Reason: HandMention}); !found[table] {
						found[table] = true
						table.At = place(tab)
						out.hands[i] = append(out.hands[i], table)
					}
					out.hands[i] = append(out.hands[i], Hand{Table: t.Name, Column: c.Name, Reason: HandMention, At: place(field)})
					break
				}
				if len(out.hands[i]) >= maxMentions {
					break
				}
			}
			if len(out.hands[i]) >= maxMentions {
				break
			}
		}
	}
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}
