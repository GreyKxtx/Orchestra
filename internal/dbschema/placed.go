package dbschema

import (
	"cmp"
	"slices"
	"strings"
)

// elsewhere is what a source of a schema does to tables it does not make. No
// source knows the others, so it is kept until all are read, see lookup.place.
type elsewhere struct {
	changed []changed
	gone    []gone
	any     *Place       // where it changes a table nobody can name
	cleared map[int]bool // the databases that are left out of gone, see lookup.clears
}

// changed is a table with nothing in it but what was added; it is not whole
// when more was done to it. At is the statement.
type changed struct {
	Table
	ifThere bool // the statements do nothing when there is no such table
}

// gone is what is dropped, renamed, or changed in a way that is not read.
type gone struct {
	kind    goneKind
	name    string
	to      string // the new name, when it is renamed
	at      Place
	ifThere bool
	needed  bool // without it the statement fails: somebody has to make it
	doubt   bool // see ddlText.doubt
}

type goneKind int

const (
	goneTable goneKind = iota
	goneIndex
	goneSchema
)

func (e *elsewhere) add(more elsewhere) {
	e.changed = append(slices.Clip(e.changed), more.changed...)
	e.gone = append(slices.Clip(e.gone), more.gone...)
	e.any = cmp.Or(e.any, more.any)
}

// tables gives those that are changed.
func (e *elsewhere) tables() (out []*Table) {
	for i := range e.changed {
		out = append(out, &e.changed[i].Table)
	}
	return out
}

// needs is the names of the tables that must have been there before.
func (e *elsewhere) needs() (names []string) {
	for _, c := range e.changed {
		if !c.ifThere && !isOwnTable(c.Name) {
			names = append(names, c.Name)
		}
	}
	for _, g := range e.gone {
		if g.kind == goneTable && !g.ifThere && !isOwnTable(g.name) {
			names = append(names, g.name)
		}
	}
	return names
}

// placeOf is where a statement stands.
func placeOf(toks []token, at func(start, end int) Place) Place {
	return at(toks[0].start, toks[len(toks)-1].end)
}

// missDropped keeps that a statement drops or renames what is not there.
func (s *schemaState) missDropped(kind goneKind, name string, c *cursor, ifThere, needed bool) {
	s.dropped = append(s.dropped, gone{kind: kind, name: name, at: placeOf(c.toks, s.at), ifThere: ifThere, needed: needed})
}

// missTable is for a statement that changes a table that is not there.
func (s *schemaState) missTable(name sqlName, c *cursor, ifThere bool) {
	switch {
	case s.keeps:
		s.missed = append(s.missed, laterStatement{session: s.session, toks: c.toks, at: s.at, target: name, ifThere: ifThere})
	case !ifThere:
		s.partial(WhyUnknownTable)
	}
}

// left is what the statements did to tables that the schema never made. What
// they did to one before it was made, or after it was dropped, is lost.
func (s *schemaState) left() (out elsewhere) {
	indexes, schemas := map[string]bool{}, map[string]bool{}
	if len(s.dropped) > 0 {
		for i := range s.steps(len(s.tables)) {
			schema, _ := cutSchema(s.tables[i].Name)
			schemas[s.fold(schema)] = true
			for x := range s.steps(len(s.tables[i].Indexes)) {
				indexes[s.fold(s.tables[i].Indexes[x].Name)] = true
			}
		}
	}
	for _, g := range s.dropped {
		var own bool
		switch g.kind {
		case goneIndex:
			own = indexes[s.fold(g.name)]
		case goneSchema:
			own = schemas[s.fold(g.name)] || s.isPlain(g.name) && schemas[""]
		default:
			t := s.table(g.name)
			own = t != nil || s.made[s.fold(g.name)]
			if t != nil && g.doubt {
				t.partialAt(WhyUnplaced, &g.at)
			}
			if own && g.needed && s.keeps {
				s.partialAt(WhyUnknownTable, &g.at)
			}
		}
		if !own {
			out.gone = append(out.gone, g)
		}
	}
	s.dropped = nil

	others := newSchemaState(s.dialect)
	others.loose = true
	must := map[string]bool{}
	for _, l := range s.missed {
		if key := s.fold(l.target.text); s.made[key] {
			if at := placeOf(l.toks, l.at); !l.ifThere {
				s.partialAt(WhyUnknownTable, &at)
			} else if t := s.table(l.target.text); t != nil {
				t.partialAt(WhyUnplaced, &at)
			}
		} else {
			others.changeOther(l)
			must[key] = must[key] || !l.ifThere
		}
	}
	s.missed = nil
	for _, t := range others.tables {
		out.changed = append(out.changed, changed{t, !must[s.fold(t.Name)]})
	}
	out.gone = slices.Concat(out.gone, s.become, others.become)
	s.become = nil
	return out
}

// changeOther runs a statement about a table nobody has made yet, as if there
// were one without fields.
func (s *schemaState) changeOther(l laterStatement) {
	s.session = l.session
	if s.table(l.target.text) == nil {
		s.addTable(Table{Name: l.target.text, Columns: []Column{}, Whole: true, At: l.place()})
	}
	if len(l.toks) > 0 {
		s.apply(l.toks, l.at)
	}
}

// partialAt is partial for a reason that stands in one place.
func (s *schemaState) partialAt(why string, at *Place) {
	if s.whole {
		s.partial(why)
		s.whyAt = at
	}
}

func (t *Table) partialAt(why string, at *Place) {
	if t.Whole {
		t.Whole, t.Why = false, why
		place := *at
		t.WhyAt = &place
	}
}

func (db *Database) partialAt(why string, at *Place) {
	if db.Whole {
		db.partial(why)
		place := *at
		db.WhyAt = &place
	}
}

// doubtedBy says of a table that another source does more to it than can be
// told, and why.
func (t *Table) doubtedBy(other *Table) {
	why, at := other.Why, &other.At
	switch why {
	case WhyDynamicDDL, WhyTooLarge, WhyUnclosed:
	default:
		why = WhyUnplaced
	}
	if other.WhyAt != nil {
		at = other.WhyAt
	}
	t.partialAt(why, at)
}

// source is a place that describes tables: a folder, a package.
type source struct {
	db   Database
	left elsewhere
	pkg  *goPackage
	// base reads it again, for somebody to go on from there.
	base func(dialect string) *unordered
	// owner is the database it became, or is a copy of; -1 for none.
	owner int
	copy  bool
	alike bool // it may as well be a copy of another one
}

// tableAt is a table of a database.
type tableAt struct {
	db    int
	table *Table
}

// lookup finds tables by name in several databases. To go through them all for
// every name would cost the square of a schema.
type lookup struct {
	p       *project
	dbs     []Database
	tables  map[string]map[string][]tableAt // by dialect and folded name
	last    map[string]map[string][]tableAt // by the last part of the name, made when it is asked for
	indexes map[string][]tableAt            // so is this
	schemas map[string][]tableAt
	// joined is which of the first databases, the histories, are one.
	joined *histories
}

func (p *project) newLookup() *lookup {
	return &lookup{p: p, tables: map[string]map[string][]tableAt{}}
}

// stopped reports whether the pass is given up. It looks at the context, so it
// is not for the innermost loops.
func (p *project) stopped() bool {
	if p.err == nil {
		p.err = p.ctx.Err()
	}
	return p.err != nil
}

func (l *lookup) fold(dialect, name string) string {
	if l.p.r.looked++; l.p.r.looked%1000 == 0 {
		l.p.stopped()
	}
	return foldAs(dialect, name)
}

func (l *lookup) add(db Database) int {
	n := len(l.dbs)
	l.dbs = append(l.dbs, db)
	names := l.tables[db.Dialect]
	if names == nil {
		names = map[string][]tableAt{}
		l.tables[db.Dialect] = names
	}
	for i := range db.Tables {
		if l.p.err != nil {
			break
		}
		name := l.fold(db.Dialect, db.Tables[i].Name)
		names[name] = append(names[name], tableAt{n, &db.Tables[i]})
	}
	l.last, l.indexes, l.schemas = nil, nil, nil
	return n
}

// find gives the tables of a name, one of a database at most.
func (l *lookup) find(name string) (found []tableAt) {
	for _, dialect := range []string{SQLite, Postgres, MySQL, ""} {
		if names := l.tables[dialect]; names != nil && l.p.err == nil {
			found = append(found, names[l.fold(dialect, name)]...)
		}
	}
	return found
}

// findAny is find for a statement of which nobody knows in what schema it runs:
// a is app.a as well, and shop.a is a, where there is no table that fits better.
// Of two tables that both name their schemas neither is the other.
func (l *lookup) findAny(name string) []tableAt {
	found := l.find(name)
	if l.last == nil {
		l.last = map[string]map[string][]tableAt{}
		for i := range l.dbs {
			dialect := l.dbs[i].Dialect
			if l.last[dialect] == nil {
				l.last[dialect] = map[string][]tableAt{}
			}
			for k := range l.dbs[i].Tables {
				_, last := cutSchema(l.dbs[i].Tables[k].Name)
				last = foldAs(dialect, last)
				l.last[dialect][last] = append(l.last[dialect][last], tableAt{i, &l.dbs[i].Tables[k]})
			}
		}
	}
	fits := map[int]bool{}
	for _, at := range found {
		fits[at.db] = true
	}
	schema, last := cutSchema(name)
	for _, dialect := range []string{SQLite, Postgres, MySQL, ""} {
		for _, at := range l.last[dialect][foldAs(dialect, last)] {
			if of, _ := cutSchema(at.table.Name); !fits[at.db] && (of == "") != (schema == "") {
				found = append(slices.Clip(found), at)
			}
		}
	}
	return found
}

// findDropped gives the tables a DROP may be about.
func (l *lookup) findDropped(g gone) []tableAt {
	if g.kind == goneTable {
		return l.findAny(g.name)
	}
	plain := func(schema string) string {
		switch schema = strings.ToLower(unquote(schema)); schema {
		case "public", "main", "dbo":
			return ""
		}
		return schema
	}
	if l.indexes == nil {
		l.indexes, l.schemas = map[string][]tableAt{}, map[string][]tableAt{}
		for i := range l.dbs {
			for k := range l.dbs[i].Tables {
				t := &l.dbs[i].Tables[k]
				schema, _ := cutSchema(t.Name)
				l.schemas[plain(schema)] = append(l.schemas[plain(schema)], tableAt{i, t})
				for _, x := range t.Indexes {
					if x.Name != "" {
						name := strings.ToLower(unquote(x.Name))
						l.indexes[name] = append(l.indexes[name], tableAt{i, t})
					}
				}
			}
		}
	}
	if g.kind == goneSchema {
		return l.schemas[plain(g.name)]
	}
	_, last := cutSchema(g.name)
	return l.indexes[strings.ToLower(unquote(last))]
}

// takeIn puts sources beside the databases there are, the ones with most tables
// first. One that has the tables of another is a copy of it: a dump of what
// migrations make, a second way to write the same. It is not put there.
func (l *lookup) takeIn(sources []*source) {
	order := slices.Clone(sources)
	slices.SortStableFunc(order, func(a, b *source) int { return cmp.Compare(len(b.db.Tables), len(a.db.Tables)) })
	for _, s := range order {
		s.owner = -1
		if l.p.stopped() {
			return
		}
		tables, shared := 0, map[int]int{}
		for i := range s.db.Tables {
			if name := s.db.Tables[i].Name; !isOwnTable(name) {
				tables++
				for _, at := range l.find(name) {
					shared[at.db]++
				}
			}
		}
		if tables == 0 && (s.db.Whole || s.pkg != nil) {
			continue
		}
		most, near := 0, 0
		for of := range l.dbs {
			n, together := shared[of], sharedFolders(s.db.ID, l.dbs[of].ID)
			if n > 0 && 2*n >= tables && (n > most || n == most && together > near) {
				s.owner, most, near, s.alike = of, n, together, false
			} else if n > 0 && n == most && together == near {
				s.alike = true
			}
		}
		if s.copy = s.owner >= 0; !s.copy {
			s.owner = l.add(s.db)
		}
	}
}

// compare says of a database what a copy of it has and it does not.
func (l *lookup) compare(s *source) {
	why := WhyUnplaced
	if s.pkg == nil {
		why = WhyDump
	}
	for i := range s.db.Tables {
		t := &s.db.Tables[i]
		if l.p.err != nil {
			return
		}
		if isOwnTable(t.Name) {
			continue
		}
		found := l.find(t.Name)
		if len(found) == 0 {
			l.dbs[s.owner].partialAt(why, &t.At)
		}
		for _, at := range found {
			if at.db != s.owner {
				continue
			}
			if hasMore(l.dbs[at.db].Dialect, t, at.table) {
				at.table.partialAt(why, &t.At)
			}
			// What cannot be read in a dump may still be read in the migrations.
			if !t.Whole && (s.pkg != nil || t.Why == WhyUnplaced || t.Why == WhyDynamicDDL) {
				at.table.doubtedBy(t)
			}
		}
	}
}

// anyOf says of all databases that a source changes a table it does not name:
// it may be any, whatever tables the source has itself.
func (l *lookup) anyOf(s *source) {
	at := s.left.any
	if at == nil {
		return
	}
	l.p.evidence.lose(WhyDynamicDDL, *at) // a schema tells its first reason only
	told := false
	for i := range l.dbs {
		if len(l.dbs[i].Tables) > 0 {
			l.dbs[i].partialAt(WhyDynamicDDL, at)
			told = true
		}
	}
	if s.owner >= 0 && !s.copy && told && len(l.dbs[s.owner].Tables) == 0 { // it has nothing else to say
		l.dbs[s.owner].Whole, l.dbs[s.owner].Why, l.dbs[s.owner].WhyAt = true, "", nil
	}
}

// place says of the tables a source changes and does not make that they are
// changed there; when that runs is not known. A history changes only its own
// database, see histories.
func (l *lookup) place(s *source) {
	left, owner := s.left, s.owner
	near := func(found []tableAt) []tableAt {
		if s.copy || !slices.ContainsFunc(found, func(at tableAt) bool { return l.joined.apart(owner, at.db) }) {
			return found
		}
		return slices.DeleteFunc(slices.Clone(found), func(at tableAt) bool { return l.joined.apart(owner, at.db) })
	}
	for i := range left.changed {
		c := &left.changed[i]
		if l.p.err != nil {
			return
		}
		found := near(l.findAny(c.Name))
		for _, at := range found {
			if hasMore(l.dbs[at.db].Dialect, &c.Table, at.table) {
				at.table.partialAt(WhyUnplaced, &c.At)
			}
			if !c.Whole {
				at.table.doubtedBy(&c.Table)
			}
		}
		if len(found) == 0 {
			l.p.evidence.unmatched(&c.Table)
		}
		if len(found) == 0 && !c.ifThere && owner >= 0 && !isOwnTable(c.Name) {
			l.dbs[owner].partialAt(WhyUnknownTable, &c.At)
		}
	}
	for i := range left.gone {
		g := &left.gone[i]
		if l.p.err != nil {
			return
		}
		found := near(l.findDropped(*g))
		for _, at := range found {
			if left.cleared[at.db] {
				continue
			}
			at.table.partialAt(WhyUnplaced, &g.at)
		}
		if g.to != "" { // and nobody knows what comes in its place
			for _, at := range near(l.findAny(g.to)) {
				at.table.partialAt(WhyUnplaced, &g.at)
			}
		}
		if len(found) == 0 && g.needed && owner >= 0 && !isOwnTable(g.name) {
			l.dbs[owner].partialAt(WhyUnknownTable, &g.at)
		}
	}
}

// clears takes out of what a script drops the databases it drops every table
// of: such a one starts them anew, and changes nothing in them.
func (l *lookup) clears(left elsewhere) elsewhere {
	dropped := map[int]map[*Table]bool{}
	for _, g := range left.gone {
		if g.kind == goneIndex {
			continue // its table stays
		}
		for _, at := range l.findDropped(g) {
			if dropped[at.db] == nil {
				dropped[at.db] = map[*Table]bool{}
			}
			dropped[at.db][at.table] = true
		}
	}
	left.cleared = map[int]bool{}
	for db, tables := range dropped {
		all := true
		for i := range l.dbs[db].Tables {
			t := &l.dbs[db].Tables[i]
			all = all && (tables[t] || isOwnTable(t.Name))
		}
		left.cleared[db] = all
	}
	return left
}

// links looks at the ones that lead to a table only another database has: it
// may be the same one, described in two places.
func (l *lookup) links() {
	for i := range l.dbs {
		for k := range l.dbs[i].Tables {
			t := &l.dbs[i].Tables[k]
			for _, link := range t.Links {
				if l.p.err != nil {
					return
				}
				found := l.find(link.Table)
				if len(found) > 0 && !slices.ContainsFunc(found, func(at tableAt) bool { return at.db == i }) {
					t.partialAt(WhyUnplaced, &link.At)
				}
			}
		}
	}
}

// handOver gives the places a person has to look at to the databases a package
// is about, which are described elsewhere.
func (l *lookup) handOver(pkg *goPackage) {
	for _, h := range slices.Concat(pkg.schema.hand, pkg.schema.others.hand) {
		if h.Table != "" {
			for _, at := range l.findAny(h.Table) {
				l.dbs[at.db].ByHand = append(l.dbs[at.db].ByHand, h)
			}
			continue
		}
		for i := range l.dbs {
			l.dbs[i].ByHand = append(l.dbs[i].ByHand, h)
		}
	}
}

// onBases finds the folders of migrations that go on from a schema described
// elsewhere: a dump, tables made by code. What they change must have been there
// before, so the order is known, as long as nobody else goes on from there too
// and there is one such schema that is nearest. It gives the sources that are
// used up by it.
func (p *project) onBases(folders []migrationFolder, steps, others []*source) (used map[*source]bool) {
	used = map[*source]bool{}
	if !slices.ContainsFunc(steps, func(s *source) bool { return len(s.left.needs()) > 0 }) {
		return used
	}
	l := p.newLookup()
	all := slices.Concat(steps, others)
	for _, s := range all {
		l.add(s.db)
	}
	wanted := map[int][]int{}
	for i, s := range steps {
		if p.stopped() {
			return used
		}
		has := map[int]bool{}
		for _, name := range s.left.needs() {
			for _, at := range l.find(name) {
				has[at.db] = true
			}
		}
		best, near, ties := -1, -1, 0
		for n := range all {
			d := all[n].db.Dialect
			if !has[n] || d != "" && s.db.Dialect != "" && d != s.db.Dialect {
				continue
			}
			switch together := sharedFolders(all[n].db.ID, s.db.ID); {
			case together > near:
				best, near, ties = n, together, 0
			case together == near:
				ties++
			}
		}
		if best >= len(steps) && ties == 0 {
			wanted[best] = append(wanted[best], i)
		}
	}
	for n, by := range wanted {
		if len(by) == 1 && !p.stopped() {
			*steps[by[0]] = *p.migrated(&folders[by[0]], all[n])
			used[all[n]] = true
		}
	}
	return used
}

// sharedFolders is how many folders two paths begin with together.
func sharedFolders(a, b string) int {
	n := 0
	for a != "" && b != "" {
		x, restA, _ := strings.Cut(a, "/")
		y, restB, _ := strings.Cut(b, "/")
		if x != y {
			break
		}
		n, a, b = n+1, restA, restB
	}
	return n
}

// maxPrefix is how many of the first fields of an index are compared.
const maxPrefix = 32

// hasMore reports whether a table has a field, a key, a link or an index that
// the known one has not. An index that begins with the same fields does the
// same: servers make some by themselves, and a dump writes them out.
func hasMore(dialect string, t, known *Table) bool {
	if len(t.Key) > 0 && len(known.Key) == 0 {
		return true
	}
	key := func(names ...string) string {
		var b strings.Builder
		for _, name := range names {
			b.WriteString(foldAs(dialect, name))
			b.WriteByte(0)
		}
		return b.String()
	}
	has := map[string]bool{}
	for _, c := range known.Columns {
		has[key(c.Name)] = true
	}
	if slices.ContainsFunc(t.Columns, func(c Column) bool { return !has[key(c.Name)] }) {
		return true
	}
	if len(t.Links) > 0 {
		clear(has)
		for _, l := range known.Links {
			has[key(append([]string{l.Table}, l.Columns...)...)] = true
		}
		if slices.ContainsFunc(t.Links, func(l Link) bool { return !has[key(append([]string{l.Table}, l.Columns...)...)] }) {
			return true
		}
	}
	if len(t.Indexes) == 0 {
		return false
	}
	clear(has)
	kind := func(x Index, unique, partial bool) string {
		k := strings.TrimPrefix(x.Method, "btree") + "\x01"
		if unique {
			k += "u"
		}
		if partial {
			k += "p"
		}
		return k + "\x01"
	}
	for _, x := range append(slices.Clone(known.Indexes), Index{Columns: known.Key, Unique: true}) {
		for _, partial := range []bool{false, true} {
			if x.Partial && !partial {
				continue // it does not do for one about all the rows
			}
			for n := 1; n <= min(len(x.Columns), maxPrefix); n++ {
				has[kind(x, false, partial)+key(x.Columns[:n]...)] = true
			}
			all := key(x.Columns...)
			has[kind(x, false, partial)+all] = true
			if x.Unique {
				has[kind(x, true, partial)+all] = true
			}
		}
	}
	return slices.ContainsFunc(t.Indexes, func(x Index) bool {
		return (!x.Implicit || x.Unique) && !has[kind(x, x.Unique, x.Partial)+key(x.Columns...)]
	})
}
