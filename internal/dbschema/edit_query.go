package dbschema

import (
	"cmp"
	"go/parser"
	gotoken "go/token"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// splice is a stretch of a file that gets another text. was is what stands
// there, for a place that is one byte off to be seen.
type splice struct {
	start, end int
	was, text  string
}

// put keeps a change of a file until all of them are known.
func (e *editor) put(file string, list ...splice) {
	e.splices[file] = append(e.splices[file], list...)
}

// changed puts the changes into the files, each once, in the order of their
// names. Nothing beside the stretches is another byte than before.
func (e *editor) changed() ([]FileChange, *Refusal) {
	var out []FileChange
	for _, file := range slices.Sorted(maps.Keys(e.splices)) {
		if e.p.stopped() {
			return nil, refuse(RefuseStale, nil) // the error of ctx goes before it
		}
		src, code := e.contentOf(file)
		if code != "" {
			return nil, refuse(code, &Place{File: file, Line: 1})
		}
		after, ok := spliced(src, e.splices[file])
		if !ok {
			return nil, refuse(RefuseNotVerified, &Place{File: file, Line: 1})
		}
		if after == src {
			continue
		}
		if strings.HasSuffix(file, ".go") {
			if _, err := parser.ParseFile(gotoken.NewFileSet(), file, after, parser.SkipObjectResolution); err != nil {
				return nil, refuse(RefuseNotVerified, &Place{File: file, Line: 1})
			}
		}
		out = append(out, FileChange{Path: file, Before: src, After: after})
	}
	return out, nil
}

// contentOf is a file as it was when the pass read it.
func (e *editor) contentOf(file string) (src, code string) {
	f := e.p.load(file)
	hash := e.p.now.sql[file].hash
	if g := e.p.now.gos[file]; g != nil {
		hash = g.hash
	}
	switch {
	case f.why != "" || f.hash != hash:
		return "", RefuseStale
	case !utf8.Valid(f.src):
		return "", RefuseNotVerified
	}
	return string(f.src), ""
}

// spliced is a text with its stretches changed. One that is taken out takes
// with it what was to change inside; any other two that meet are a mistake.
func spliced(src string, list []splice) (string, bool) {
	list = slices.Clone(list)
	slices.SortStableFunc(list, func(a, b splice) int { return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(b.end, a.end)) })
	list = slices.Compact(list)
	var b strings.Builder
	done, cut := 0, false // what is written so far, and whether the last of it was taken out
	for _, s := range list {
		if s.start < 0 || s.end < s.start || s.end > len(src) || src[s.start:s.end] != s.was {
			return "", false
		}
		if s.start < done {
			if cut && s.end <= done {
				continue
			}
			return "", false
		}
		b.WriteString(src[done:s.start] + s.text)
		done, cut = s.end, s.text == "" && s.end > s.start
	}
	return b.String() + src[done:], true
}

// renaming is the fields of a table with other names now, by the names the
// files have, folded.
type renaming map[string]string

// renamings gives them by the number of the table.
func (e *editor) renamings() map[int]renaming {
	out := map[int]renaming{}
	for n, was := range e.was {
		for i, old := range was {
			if name := e.tables[n].Columns[i].Name; old != "" && old != name {
				if out[n] == nil {
					out[n] = renaming{}
				}
				out[n][foldAs(e.dialect, old)] = name
			}
		}
	}
	return out
}

// written is a name as it stands in the place of another one: with the quotes of
// that one, or without. ok is false when it needs quotes that cannot stand there.
func written(old token, name string, quotes bool) (string, bool) {
	bare := unquote(name)
	if old.kind == quoted && old.text != "" {
		switch q := old.text[0]; q {
		case '"', '`':
			return string(q) + bare + string(q), true
		case '[':
			return "[" + bare + "]", true
		}
		return "", false
	}
	if bare != name {
		return `"` + bare + `"`, quotes
	}
	return bare, true
}

// queryText is the text of a query with the way back to its file.
type queryText struct {
	file  string
	sql   string
	place func(start, end int) Place
	// may reports whether a stretch can be written over in the file, and quotes
	// whether a name in double quotes can stand in it.
	may    func(start, end int) bool
	quotes bool
}

// textOf finds the text of a query; ok is false when it is not to be changed,
// whatever is in it.
func (e *editor) textOf(q *Query) (text queryText, ok bool) {
	file := q.At.File
	e.index()
	if f := e.asks[file]; f.sql != nil {
		if q.At.End > len(f.sql.sql) || q.At.Start > q.At.End {
			return text, false
		}
		at := placesIn(file, f.lines, q.At.Start)
		text = queryText{file: file, sql: f.sql.sql[q.At.Start:q.At.End], place: at, quotes: true, may: func(int, int) bool { return true }}
		_, _, changes := tableStatement(&cursor{toks: e.lexed(text.sql)})
		return text, q.Whole && !changes && !f.step
	} else if n, known := f.texts[q.At]; known {
		t, sees := &f.file.texts[n], f.file.sees[n]
		text = queryText{file: file, sql: t.SQL, quotes: t.raw, may: t.editable,
			place: func(start, end int) Place { return t.place(file, start, end) }}
		return text, q.Whole && t.Whole && !sees.changes && !sees.back && t.plain()
	}
	return text, false
}

// plain reports whether no part of the text is written with an escape.
func (t *goText) plain() bool {
	for _, p := range t.parts {
		if !p.literal {
			continue
		}
		for i := p.from; i < p.to; i++ {
			end := p.stop
			if i+1 < p.to {
				end = t.at[i+1]
			}
			// A raw string has none, and leaves out the "\r" of its lines.
			if t.at[i]+1 != end && !p.raw {
				return false
			}
		}
	}
	return true
}

// asking is a file with queries in it: one of SQL, or one of Go with its texts
// by where they stand.
type asking struct {
	sql   *sqlFile
	lines []int
	step  bool // it lies among migrations, and may be one that was run
	file  *packageFile
	texts map[Place]int
}

// index finds the files the queries may be in, once.
func (e *editor) index() {
	if e.asks != nil {
		return
	}
	e.asks = map[string]asking{}
	steps := map[string]bool{}
	for i := range e.p.history {
		for _, m := range e.p.history[i].files {
			steps[folderOf(m.path)] = true
		}
	}
	for i := range e.db.Queries {
		e.asks[e.db.Queries[i].At.File] = asking{}
	}
	for _, f := range e.p.sql {
		if _, ok := e.asks[f.path]; ok {
			e.asks[f.path] = asking{sql: f, lines: linesOf(f.sql), step: steps[folderOf(f.path)]}
		}
	}
	for _, pkg := range e.p.packages {
		for i := range pkg.files {
			f := &pkg.files[i]
			if _, ok := e.asks[f.path]; !ok {
				continue
			}
			texts := make(map[Place]int, len(f.texts))
			for n := range f.texts {
				at := f.texts[n].place(f.path, 0, len(f.texts[n].SQL))
				if _, twice := texts[at]; twice {
					n = -1
				}
				texts[at] = n
			}
			maps.DeleteFunc(texts, func(_ Place, n int) bool { return n < 0 })
			e.asks[f.path] = asking{file: f, texts: texts}
		}
	}
}

func (e *editor) lexed(sql string) []token {
	toks, _ := lexFor(e.dialect, sql)
	return code(e.dialect, toks)
}

// reading is what a query asks of a schema.
type reading struct {
	uses, missing []Use
	hand          []Hand
}

func (r *queryReader) reads(sql string) reading {
	toks, _ := lexFor(r.dialect, sql)
	var out reading
	out.uses, out.missing, out.hand = r.read(toks)
	return out
}

// follow gives the queries the new names of the fields, and puts with those a
// person has to look at every query that is not changed and has one of them. A
// query is changed as a whole or not at all.
func (e *editor) follow() {
	renamed := e.renamings()
	fresh := map[int]map[string]bool{} // the names that are new in a table, folded
	for n, was := range e.was {
		fresh[n] = map[string]bool{}
		for i, old := range was {
			if name := e.tables[n].Columns[i].Name; old != name {
				fresh[n][foldAs(e.dialect, name)] = true
			}
		}
	}
	if len(fresh) == 0 {
		return
	}
	before, after := newQueryReader(e.p.schemas[e.n].Tables, e.dialect), newQueryReader(e.tables, e.dialect)
	for i := range e.db.Queries {
		if e.p.stopped() {
			return
		}
		q := &e.db.Queries[i]
		if !slices.ContainsFunc(q.Uses, func(u Use) bool { return e.concerns(fresh, u.Table) }) {
			continue
		}
		var hits []Use
		for _, u := range q.Uses {
			if e.isHit(renamed, &u) {
				hits = append(hits, u)
			}
		}
		text, ok := e.textOf(q)
		if len(hits) > 0 {
			if ok {
				ok = e.rewrite(i, text, before, after, renamed, fresh)
			}
			if !ok {
				e.handUses(hits)
			}
			continue
		}
		if text.place == nil {
			continue
		}
		// A new name may be the name of another field that is asked for here
		// without its table.
		toks := e.lexed(text.sql)
		at := slices.IndexFunc(toks, func(t token) bool { return isName(t) && e.isFresh(fresh, nameOf(e.dialect, t)) })
		if at < 0 {
			continue
		}
		was, now := before.reads(text.sql), after.reads(text.sql)
		if !sameUses(was.uses, now.uses, true) || len(now.missing) > len(was.missing) || len(now.hand) > len(was.hand) {
			for n := range fresh {
				if name := nameOf(e.dialect, toks[at]); fresh[n][foldAs(e.dialect, name)] {
					e.hand = append(e.hand, Hand{Table: e.tables[n].Name, Column: name, Reason: HandQuery, At: text.place(toks[at].start, toks[at].end)})
				}
			}
		}
	}
	e.strangers(before, renamed)
}

func (e *editor) concerns(fresh map[int]map[string]bool, table string) bool {
	n, ok := e.byName[foldAs(e.dialect, table)]
	return ok && table != "" && len(fresh[n]) > 0
}

func (e *editor) isFresh(fresh map[int]map[string]bool, name string) bool {
	for _, names := range fresh {
		if names[foldAs(e.dialect, name)] {
			return true
		}
	}
	return false
}

func (e *editor) handUses(uses []Use) {
	for _, u := range uses {
		e.hand = append(e.hand, Hand{Table: u.Table, Column: u.Column, Reason: HandQuery, At: u.At})
	}
}

// newNameOf is the name a used field has now, "" when it is the same one.
func (e *editor) newNameOf(renamed map[int]renaming, u *Use) string {
	if n, ok := e.byName[foldAs(e.dialect, u.Table)]; ok && u.Table != "" && u.Column != "" {
		return renamed[n][foldAs(e.dialect, u.Column)]
	}
	return ""
}

// isHit reports whether a use is of a field with another name now. What asks for
// all the fields gives it under that name.
func (e *editor) isHit(renamed map[int]renaming, u *Use) bool {
	if u.Column == "*" && u.How != "write" {
		n, ok := e.byName[foldAs(e.dialect, u.Table)]
		return ok && len(renamed[n]) > 0
	}
	return e.newNameOf(renamed, u) != ""
}

// rewrite changes one query, when every place in it is certain and it asks for
// the same afterwards.
func (e *editor) rewrite(i int, text queryText, before, after *queryReader, renamed map[int]renaming, fresh map[int]map[string]bool) bool {
	was := before.reads(text.sql)
	want := slices.Clone(was.uses)
	at := map[int]string{} // the new names, by where the old ones begin
	for k := range want {
		u := &want[k]
		if u.Column == "*" && e.isHit(renamed, u) {
			return false // what is made of its answer is not known
		}
		name := e.newNameOf(renamed, u)
		if seen, ok := at[u.At.Start]; ok && u.Column != "" && seen != name {
			return false // USING (x): the field of two tables at once
		}
		if u.Column != "" {
			at[u.At.Start] = name
		}
		if name != "" {
			u.Column = name
		}
	}
	for _, h := range was.hand {
		if h.Reason == HandUnjudged || h.Table != "" && e.concerns(fresh, h.Table) {
			return false
		}
	}
	toks := e.lexed(text.sql)
	olds := map[string]bool{}
	for _, names := range renamed {
		for old := range names {
			olds[old] = true
		}
	}
	var list, inFile []splice
	for k, t := range toks {
		if t.is("NATURAL") {
			return false // the fields it joins by are not written
		}
		if !isName(t) {
			continue
		}
		if name := at[t.start]; name != "" {
			sql, ok := written(t, name, text.quotes)
			if !ok || t.end > len(text.sql) || text.sql[t.start:t.end] != t.text || !text.may(t.start, t.end) {
				return false
			}
			list = append(list, splice{t.start, t.end, t.text, sql})
			from := text.place(t.start, t.end)
			inFile = append(inFile, splice{from.Start, from.End, t.text, sql})
			delete(at, t.start)
			continue
		}
		if _, used := at[t.start]; used {
			continue // it is another table's
		}
		// The result of a query, or its tables, may have the name as well.
		if name := foldAs(e.dialect, nameOf(e.dialect, t)); (olds[name] || e.isFresh(fresh, name)) &&
			!(k > 0 && toks[k-1].is("AS")) && !(t.kind == word && k+1 < len(toks) && toks[k+1].text == "(") {
			return false
		}
	}
	for _, name := range at {
		if name != "" {
			return false
		}
	}
	sql, ok := spliced(text.sql, list)
	if !ok {
		return false
	}
	now := after.reads(sql)
	if !sameUses(want, now.uses, false) || len(now.missing) != len(was.missing) || len(now.hand) != len(was.hand) {
		return false
	}
	e.put(text.file, inFile...)
	e.expected[i] = now
	return true
}

// sameUses compares what two readings found, but for the places. With more, the
// second may have found a field where the first knew of none.
func sameUses(a, b []Use, more bool) bool {
	k := 0
	for _, u := range b {
		if k < len(a) && a[k].Table == u.Table && a[k].Column == u.Column && a[k].How == u.How {
			k++
		} else if !more {
			return false
		}
	}
	return k == len(a)
}

// followed reports whether the queries that were changed, read again out of the
// files, ask for what they are to.
func (e *editor) followed(queries []Query) bool {
	if len(queries) != len(e.db.Queries) {
		return false
	}
	for i, want := range e.expected {
		q, old := &queries[i], &e.db.Queries[i]
		if q.At.File != old.At.File || q.Func != old.Func || q.Whole != old.Whole || !sameUses(want.uses, q.Uses, false) || len(q.Missing) > len(want.missing) {
			return false
		}
	}
	return true
}

// strangers looks into the files of Go that are not read as a part of the
// project: its tests, and what a program writes. They are never changed.
func (e *editor) strangers(before *queryReader, renamed map[int]renaming) {
	for _, file := range slices.Sorted(slices.Values(e.p.in.Files)) {
		test := isTest(file)
		if g := e.p.now.gos[file]; !test && (g == nil || !g.skipped) {
			continue
		}
		if e.p.stopped() {
			return
		}
		f := e.p.load(file)
		if f.why != "" {
			continue
		}
		low := strings.ToLower(string(f.src))
		for n, names := range e.was {
			if !strings.Contains(low, lastName(e.tables[n].Name)) {
				continue
			}
			added := slices.Contains(names, "")
			found := slices.ContainsFunc(slices.Collect(maps.Keys(renamed[n])), func(old string) bool { return strings.Contains(low, strings.ToLower(unquote(old))) })
			if !found && !added && !strings.Contains(low, "*") {
				continue
			}
			e.stranger(file, f.src, n, added, before, renamed)
		}
	}
}

// isTest reports whether a file is a test of the project's own.
func isTest(file string) bool {
	name, ok := strings.CutSuffix(file, "_test.go")
	return ok && isRead(name+".go")
}

// stranger puts the places of one such file with those a person has to look at.
func (e *editor) stranger(file string, src []byte, n int, added bool, before *queryReader, renamed map[int]renaming) {
	out, err := readGo(file, src, nil)
	if err != nil {
		return
	}
	table := &e.tables[n]
	hands := 0
	for i := range out.Texts {
		if e.p.stopped() || hands >= maxMentions {
			return
		}
		t := &out.Texts[i]
		toks := e.lexed(t.SQL)
		if !slices.ContainsFunc(toks, func(tok token) bool { return isName(tok) && lastName(nameOf(e.dialect, tok)) == lastName(table.Name) }) {
			continue
		}
		seen := map[int]bool{}
		put := func(column, reason string, start, end int) {
			if !seen[start] {
				seen[start] = true
				hands++
				e.hand = append(e.hand, Hand{Table: table.Name, Column: column, Reason: reason, At: t.place(file, start, end)})
			}
		}
		for _, u := range before.reads(t.SQL).uses {
			if e.same(u.Table, table.Name) && (e.isHit(renamed, &u) || added && u.Column == "*") {
				put(u.Column, HandQuery, u.At.Start, u.At.End)
			} else if u.Column != "" && !e.same(u.Table, table.Name) {
				seen[u.At.Start] = true // another table's
			}
		}
		for _, tok := range toks {
			if isName(tok) && renamed[n][foldAs(e.dialect, nameOf(e.dialect, tok))] != "" {
				put(nameOf(e.dialect, tok), HandMention, tok.start, tok.end)
			}
		}
	}
}
