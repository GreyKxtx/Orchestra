package dbschema

import (
	"bytes"
	"cmp"
	"go/scanner"
	gotoken "go/token"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// To say that something is missing takes more than a table that is whole: the
// ways a change can be missed have no end. So every text that may change the
// schema and was not run as a part of it leaves its words here, and what is
// about to be called missing is looked for among them. Found there, it is not
// reported, and the table says which file it was.

// stray is a text, or one statement of it, that was seen and not run.
type stray struct {
	at    Place
	words map[string]bool // in small letters, whatever they mean
	index bool            // it speaks of an index or a key
	any   bool            // whose names cannot all be told, or of too many words
	on    bool            // it makes an index of a table that cannot be told
}

// maxStrayWords is how many different words of one text are kept.
const maxStrayWords = 5000

func strayOf(text string, at Place) stray {
	s := stray{at: at, words: map[string]bool{}}
	eachWord(text, func(w string) bool {
		s.words[w] = true
		return len(s.words) <= maxStrayWords
	})
	s.any = len(s.words) > maxStrayWords
	s.index = s.words["index"] || s.words["unique"] || s.words["key"]
	return s
}

func eachWord(text string, visit func(string) bool) {
	for i := 0; i < len(text); {
		start := i
		for i < len(text) && isWordByte(text[i]) {
			i++
		}
		if i == start {
			i++
		} else if !visit(strings.ToLower(text[start:i])) {
			return
		}
	}
}

var (
	// adds finds what can give a schema something. A text that only drops
	// cannot make a thing that is missing.
	adds = regexp.MustCompile(`(?i)\b(?:create|alter|rename|add)\b`)
	// anyTable is a statement with the name of its table put in, in a text of SQL.
	// One that is made is none of those there are.
	anyTable = regexp.MustCompile(`(?i)\b(?:(?:alter|rename)\s+table|create\s+(?:unique\s+)?index\b[^;]{0,200}\son)\s+(?:if\s+(?:not\s+)?exists\s+|only\s+)*["\x60]?(?:'|%|` + hole + `)`)
	// anyInCode is the same in the code of another language: a name that a text
	// is put together with, "ALTER TABLE " + t, or that is filled in, ${t}, %s.
	anyInCode = regexp.MustCompile(`(?i)\b((?:alter|rename)\s+table|create\s+(?:unique\s+)?index\b[^;]{0,200}?\son)\s+(?:if\s+(?:not\s+)?exists\s+|only\s+)*` +
		`[\w."'\x60\[\\]*(?:\$?\{|#\{|\$\w|%[sdq(1-9{]|\$?["'\x60]\s*(?:\+|\.\s|\.\$|\|\||,|%|<<))`)
	// calls is a procedure that is given something.
	calls = regexp.MustCompile(`^\s+[\w.\[\]"]+\s*[('@]`)
)

// The words a text in any language, or prose, speaks of tables with.
const (
	verbs = "create alter rename add"
	nouns = "table index column constraint primary foreign unique"
)

var speaking = func() map[string]byte {
	words := map[string]byte{"on": 'o', "exec": 'e', "execute": 'e', "call": 'e'}
	for _, v := range strings.Fields(verbs) {
		words[v] = 'v'
		for _, n := range strings.Fields(nouns) {
			words[n], words[v+n] = 'n', 'b' // addColumn
		}
	}
	return words
}()

// speaksOfTables finds the first place that may be a part of a statement about
// tables: CREATE TABLE, add_column, a TABLE that something is added to where
// the verb is not known. It is looked for in every file, so it is a loop and
// no regular expression, which takes thirty times as long.
func speaksOfTables[T string | []byte](src T) (from int, ok bool) {
	const longest, near = 16, 200
	var low [longest]byte
	verb, verbEnd := -1, -1        // the last one, and where it ends
	table, index, on := -1, -1, -1 // the last ones since a ";"
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == ';':
			table, index, on = -1, -1, -1
		case c == '(' && on >= 0 && i-on < near:
			return index, true
		}
		if c|0x20 < 'a' || c|0x20 > 'z' {
			i++
			continue
		}
		start, n := i, 0
		for ; i < len(src) && src[i]|0x20 >= 'a' && src[i]|0x20 <= 'z'; i++ {
			if n < longest {
				low[n] = src[i] | 0x20
			}
			n++
		}
		if n > longest {
			continue
		}
		follows := verb >= 0 && gapOnly(src[verbEnd:start])
		switch speaking[string(low[:n])] {
		case 'b':
			return start, true
		case 'v':
			if w := low[0]; table >= 0 && start-table < near && (w == 'a' && n == 3 || w == 'r') && spaced(src, start, i) {
				return table, true
			}
			verb, verbEnd = start, i
		case 'n':
			if follows {
				return verb, true
			}
			switch {
			case !spaced(src, start, i):
			case low[0] == 't', string(low[:n]) == "column":
				table = start
			case low[0] == 'i':
				index = start
			}
		case 'o':
			if index >= 0 && start-index < near && spaced(src, start, i) {
				on = start
			}
		case 'e':
			if m := src[i:min(len(src), i+near)]; (start == 0 || !isWordByte(src[start-1])) && calls.MatchString(string(m)) {
				return start, true
			}
		}
	}
	return 0, false
}

// gapOnly reports whether two words belong together: nothing but white space
// and "_" is between them.
func gapOnly[T string | []byte](between T) bool {
	for i := range len(between) {
		if c := between[i]; c != ' ' && c != '\t' && c != '\n' && c != '\r' && c != '_' {
			return false
		}
	}
	return true
}

// spaced reports whether white space stands around a word, or nothing before it.
func spaced[T string | []byte](src T, start, end int) bool {
	space := func(i int) bool {
		return src[i] == ' ' || src[i] == '\t' || src[i] == '\n' || src[i] == '\r'
	}
	return (start == 0 || !isWordByte(src[start-1])) && end < len(src) && space(end)
}

// straysIn gives the statements of a text of SQL that may change the schema and
// are not among those that schemaState.apply and unordered take apart.
func straysIn(sql string, toks []token, at func(start, end int) Place) (out []stray) {
	add := func(from, to int) {
		s := strayOf(strings.ReplaceAll(sql[from:to], hole, " "), at(from, to))
		s.any = s.any || anyTable.MatchString(sql[from:to])
		out = append(out, s)
	}
	for _, stmt := range split(toks) {
		stmt = code("", stmt)
		if len(stmt) == 0 {
			continue
		}
		from, to := stmt[0].start, stmt[len(stmt)-1].end
		c := &cursor{toks: stmt}
		verb, index, ok := tableStatement(c)
		// Another one may have been joined to it where a sign is missing.
		for i := max(c.i, 1); i < len(stmt); i++ {
			if stmt[i].in(changes) && !stmt[i].is("DROP") && stmt[i-1].text != "," {
				if _, _, another := tableStatement(&cursor{toks: stmt, i: i}); another {
					add(stmt[i].start, to)
					break
				}
			}
		}
		if ok {
			if index && verb == "CREATE" && slices.ContainsFunc(stmt, holed) {
				if names := *c; !namesTable(&names, true) {
					add(from, to)
					out[len(out)-1].on = true
				}
				continue
			}
			if verb != "DROP" && slices.ContainsFunc(stmt, func(t token) bool { return t.kind == punct && t.text == "{" }) {
				add(from, to) // a template puts in what stands there
				last := &out[len(out)-1]
				last.any = last.any || !namesTable(c, index)
			}
			continue
		}
		first := stmt[0]
		rest := sql[first.end:to]
		switch {
		case first.is("DO"):
			if _, runs := blockOf("", stmt); !runs {
				add(from, to)
			}
		case first.is("EXEC"), first.is("EXECUTE"), first.is("CALL"), first.is("PERFORM"):
			add(from, to)
		case first.is("SELECT") && slices.ContainsFunc(stmt, func(t token) bool { return t.is("FROM") }):
			// A function may do anything with the names it is given; the fields
			// that the query reads beside it are none of them.
			for _, args := range unknownCalls(stmt) {
				var given strings.Builder
				for _, t := range args {
					if t.kind == text {
						given.WriteString(strings.ReplaceAll(t.text, hole, " ") + " ")
					}
				}
				if given.Len() > 0 {
					start, end := args[0].start, args[len(args)-1].end
					s := strayOf(given.String(), at(start, end))
					s.any = s.any || anyTable.MatchString(sql[start:end])
					out = append(out, s)
				}
			}
			textsIn(stmt, add) // it may be run, by \gexec or PREPARE
		case first.is("SELECT") && len(unknownCalls(stmt)) > 0:
			add(from, to) // with nothing to read from, it was made to do something
		case first.in(harmless) && !first.is("SET") && !first.is("PREPARE"):
			textsIn(stmt, add)
		case first.is("CREATE"), first.is("ALTER"):
			if known := knownThing(stmt); !known || adds.MatchString(rest) {
				add(from, to)
			}
		case first.is("DROP"):
		case first.in(harmless):
			if adds.MatchString(rest) {
				add(from, to)
			}
		default:
			add(from, to) // no word of it is known
		}
	}
	return out
}

// textsIn adds the texts in a statement that may be a part of another one.
func textsIn(stmt []token, add func(from, to int)) {
	for _, t := range stmt {
		if t.kind != text && t.kind != quoted {
			continue
		}
		if _, ok := speaksOfTables(t.text); ok {
			add(t.start, t.end)
		}
	}
}

// harmlessCalls is functions that change nothing whatever they are given, and
// what else stands before a bracket.
var harmlessCalls = wordSet(`COUNT SUM MIN MAX AVG COALESCE IFNULL NULLIF NVL LOWER UPPER TRIM LTRIM RTRIM LENGTH SUBSTR SUBSTRING
	REPLACE CONCAT CONCAT_WS INSTR ROUND ABS DATE TIME DATETIME STRFTIME JULIANDAY DATE_TRUNC DATE_PART DATE_FORMAT TO_CHAR TO_DATE
	TO_TIMESTAMP EXTRACT NOW CAST CONVERT JSON_EXTRACT JSON_OBJECT JSON_BUILD_OBJECT GROUP_CONCAT STRING_AGG ARRAY_AGG FORMAT
	SETVAL NEXTVAL CURRVAL LASTVAL TO_REGCLASS PG_GET_SERIAL_SEQUENCE SET_CONFIG CURRENT_SETTING PG_ADVISORY_LOCK
	PG_ADVISORY_XACT_LOCK PG_TRY_ADVISORY_LOCK PG_ADVISORY_UNLOCK GET_LOCK RELEASE_LOCK VERSION LAST_INSERT_ID LAST_INSERT_ROWID
	SELECT FROM WHERE IN EXISTS ANY ALL SOME AND OR NOT ON AS OVER FILTER VALUES UNION JOIN CASE WHEN THEN ELSE HAVING BY LIMIT USING`)

// unknownCalls gives what the functions that are not known are given.
func unknownCalls(stmt []token) (given [][]token) {
	for i := 1; i < len(stmt); i++ {
		if stmt[i].text != "(" || stmt[i].kind != punct || !isName(stmt[i-1]) || stmt[i-1].in(harmlessCalls) ||
			strings.HasPrefix(strings.ToUpper(stmt[i-1].text), "PG_") { // of the server itself
			continue
		}
		args, _ := (&cursor{toks: stmt, i: i}).group()
		given = append(given, args)
		i += len(args) // what is called in it is given with it
	}
	return given
}

// namesTable reports whether the name of the table can be read in a statement
// that c stands in, after TABLE or INDEX.
func namesTable(c *cursor, index bool) bool {
	for index && !c.done() && !c.take("ON") {
		c.next()
	}
	_ = c.take("IF", "NOT", "EXISTS") || c.take("IF", "EXISTS")
	c.take("ONLY")
	if !isName(c.peek()) {
		return false
	}
	for isName(c.peek()) || c.at(0, ".") {
		if hasHole(c.next().text) {
			return false
		}
	}
	return true
}

// knownThing reports whether what CREATE or ALTER is about is something that
// holds no fields, or a table nobody else sees.
func knownThing(stmt []token) bool {
	for _, t := range stmt[1:min(len(stmt), 12)] {
		if t.in(harmlessThings) || t.is("VIEW") || t.is("TRIGGER") || t.is("TEMP") || t.is("TEMPORARY") {
			return true
		}
	}
	return false
}

// straysInCode gives the texts of a file of Go that speak of tables, but for
// those that were read as SQL. A statement may be put together piece by piece,
// so all the texts of one function, or of one declaration, are taken as one.
func straysInCode(path string, src []byte, texts []goText) (out []stray) {
	if !mayHoldPieces(src) {
		return nil
	}
	var read []int
	for i := range texts {
		for _, p := range texts[i].parts {
			read = append(read, texts[i].at[p.from])
		}
	}
	slices.Sort(read)
	fset := gotoken.NewFileSet()
	file := fset.AddFile(path, -1, len(src))
	var s scanner.Scanner
	s.Init(file, src, func(gotoken.Position, string) {}, 0)
	var pieces strings.Builder
	var at Place // of the first of them
	depth, inFunc := 0, false
	parens, message := 0, -1 // the brackets that are open, and the ones around the text of a message
	var before [3]string     // the last words, for the name of a call
	end := func() {
		if _, ok := speaksOfTables(pieces.String()); ok {
			out = append(out, strayOf(pieces.String(), at))
		}
		pieces.Reset()
	}
	for {
		pos, tok, lit := s.Scan()
		if tok == gotoken.LPAREN {
			if parens++; message < 0 && messages.MatchString(before[0]+before[1]+before[2]) {
				message = parens
			}
		}
		if tok == gotoken.RPAREN {
			if parens--; parens < message {
				message = -1
			}
		}
		before = [3]string{before[1], before[2], cmp.Or(lit, tok.String())}
		switch tok {
		case gotoken.EOF:
			end()
			return out
		case gotoken.LBRACE:
			depth++
		case gotoken.RBRACE:
			depth--
		case gotoken.FUNC:
			if depth == 0 && !inFunc {
				end()
				inFunc = true
			}
		case gotoken.SEMICOLON:
			if depth == 0 || !inFunc {
				end()
				inFunc = false
			}
		case gotoken.STRING:
			if message == parens {
				continue // it says what failed, and does nothing
			}
			start := file.Offset(pos)
			i, _ := slices.BinarySearch(read, start)
			if i < len(read) && read[i] < start+len(lit) {
				continue
			}
			value, err := strconv.Unquote(lit)
			if err != nil {
				continue
			}
			if pieces.Len() == 0 {
				at = Place{File: path, Line: file.Line(pos), Start: start, End: start + len(lit)}
			}
			pieces.WriteString(value + " ")
		}
	}
}

// messages is the calls whose text is for a person to read.
var messages = regexp.MustCompile(`^(?:fmt\.Errorf|errors\.(?:New|Errorf|Wrapf?|WithMessagef?)|log\.(?:Print|Fatal|Panic)(?:f|ln)?|slog\.(?:Debug|Info|Warn|Error)(?:Context)?)$`)

// mayHoldPieces is the first look at a file: whether it has the words of such a
// statement at all, wherever they stand.
func mayHoldPieces(src []byte) bool {
	for _, w := range []string{"TABLE", "table", "Table", "INDEX", "index", "Index", "EXEC", "exec", "Exec", "CALL", "call", "COLUMN", "column"} {
		if bytes.Contains(src, []byte(w)) {
			return true
		}
	}
	return false
}

// How much of a file in a language that is not read belongs to a word in it
// that speaks of tables.
const (
	strayBefore = 200
	strayAfter  = 2000
)

func straysInOther(path, src string) (out []stray) {
	var lines []int
	for from := 0; from < len(src); {
		at, ok := speaksOfTables(src[from:])
		if !ok {
			break
		}
		at += from
		if lines == nil {
			lines = linesOf(src)
		}
		start, end := max(from, at-strayBefore), min(len(src), at+strayAfter)
		s := strayOf(src[start:end], placesIn(path, lines, 0)(at, end))
		for _, m := range anyInCode.FindAllStringSubmatch(src[start:end], -1) {
			if m[1][0]|0x20 == 'c' {
				s.on = true
			} else {
				s.any = true
			}
		}
		out = append(out, s)
		from = end
	}
	return out
}

// mayDescribe reports whether a file that is not read has anything to do with a
// schema, by the bytes it has. UTF-16 is told by what is left of it without
// its zeros.
func mayDescribe(src []byte) bool {
	if bytes.IndexByte(src[:min(len(src), 4<<10)], 0) >= 0 {
		src = bytes.ReplaceAll(src, []byte{0}, nil)
	}
	_, ok := speaksOfTables(src)
	return ok
}

// unread is why a file, or all of them, could not be asked; at is nil when no
// one file is to blame.
type unread struct {
	why string
	at  *Place
}

// evidence is all that speaks against something being missing.
type evidence struct {
	all   *unread // of any database
	index *unread // the same, of indexes alone
	// words is where each of them was seen first; indexed is those of texts
	// that speak of an index.
	words, indexed map[string]*Place
	dbs            []Database
	silent         map[int]unread // by database
	// others is what is described and is in no database: what copies say, what
	// is not placed, what undoes something by its name alone.
	others []described
	named  map[string][]described // others, and the tables of all databases, by the last part of the name
	joined *histories
}

// described is a table as some place has it. of is the history it speaks of, -1
// where that is not known.
type described struct {
	*Table
	of int
}

func (e *evidence) describe(of int, tables ...*Table) {
	for _, t := range tables {
		e.others = append(e.others, described{t, of})
	}
}

func newEvidence() *evidence {
	return &evidence{words: map[string]*Place{}, indexed: map[string]*Place{}}
}

func (e *evidence) lose(why string, at Place) {
	if e.all == nil {
		e.all = &unread{why, &at}
	}
}

func (e *evidence) stray(s stray) {
	if s.any {
		e.lose(WhyDynamicDDL, s.at)
	}
	if s.on && e.index == nil {
		e.index = &unread{WhyDynamicDDL, &s.at}
	}
	for w := range s.words {
		if e.words[w] == nil {
			e.words[w] = &s.at
		}
		if s.index && e.indexed[w] == nil {
			e.indexed[w] = &s.at
		}
	}
}

// unmatched keeps the words of a change of a table that nobody makes: it may
// have another name by now.
func (e *evidence) unmatched(t *Table) {
	index := len(t.Key)+len(t.Indexes) > 0
	add := func(names ...string) {
		for _, name := range names {
			eachWord(unquote(name), func(w string) bool {
				if e.words[w] == nil {
					e.words[w] = &t.At
				}
				if index && e.indexed[w] == nil {
					e.indexed[w] = &t.At
				}
				return true
			})
		}
	}
	add(lastName(t.Name))
	for _, c := range t.Columns {
		add(c.Name)
	}
	add(t.Key...)
	for _, x := range t.Indexes {
		add(x.Columns...)
	}
}

// standsAt gives where a name stands among words, nil when a part of it does not.
func standsAt(words map[string]*Place, name string) (at *Place) {
	all := len(words) > 0
	eachWord(unquote(name), func(w string) bool {
		at, all = words[w], words[w] != nil
		return all
	})
	if !all {
		return nil
	}
	return at
}

func lastName(name string) string {
	_, last := cutSchema(name)
	return strings.ToLower(unquote(last))
}

// described gives the other tables of the name of a table, whatever schema
// they are in.
func (e *evidence) described(name string) []described {
	if e.named == nil {
		e.named = map[string][]described{}
		for _, t := range e.others {
			e.named[lastName(t.Name)] = append(e.named[lastName(t.Name)], t)
		}
		for i := range e.dbs {
			of := e.joined.of(&e.dbs[i])
			for k := range e.dbs[i].Tables {
				t := described{&e.dbs[i].Tables[k], of}
				e.named[lastName(t.Name)] = append(e.named[lastName(t.Name)], t)
			}
		}
	}
	return e.named[lastName(name)]
}

// about looks for what a table lacks: in the texts, and in what others say of a
// table of that name. A text that names the table may do anything to it.
func (e *evidence) about(db int, t *Table, words map[string]*Place, lacks []string, has func(other *Table) bool) *unread {
	if at, ok := e.silent[db]; ok {
		return &at
	}
	if e.all != nil {
		return e.all
	}
	_, last := cutSchema(t.Name)
	at := standsAt(e.words, last)
	for _, name := range lacks {
		at = cmp.Or(at, standsAt(words, name))
	}
	if at != nil {
		return &unread{WhyUnplaced, at}
	}
	of := e.joined.of(&e.dbs[db])
	for _, other := range e.described(t.Name) {
		if e.joined.apart(of, other.of) {
			continue
		}
		// What is done to it elsewhere was told to every table of its name.
		unknown := !other.Whole && other.Why != WhyUnplaced && other.Why != WhyDump
		if other.Table != t && (unknown || has(other.Table)) {
			if at = other.WhyAt; at == nil {
				at = &other.At
			}
			return &unread{WhyUnplaced, at}
		}
	}
	return nil
}

func hasColumn(t *Table, name string) bool {
	return slices.ContainsFunc(t.Columns, func(c Column) bool { return strings.EqualFold(unquote(c.Name), unquote(name)) })
}

// hasIndexOf reports whether a table has a key or an index with any of the fields.
func hasIndexOf(t *Table, columns []string) bool {
	any := func(of []string) bool {
		return slices.ContainsFunc(of, func(c string) bool {
			return c == "" || slices.ContainsFunc(columns, func(d string) bool { return strings.EqualFold(unquote(c), unquote(d)) })
		})
	}
	return any(t.Key) || slices.ContainsFunc(t.Indexes, func(x Index) bool { return any(x.Columns) })
}

// silence takes back what would be said to be missing and may only not have
// been seen, and says so at the tables. It puts the same questions as Judge.
func (p *project) silence(dbs []Database) {
	e := p.gather(dbs)
	if e.all == nil && e.index == nil && len(e.silent) == 0 && len(e.words) == 0 && len(e.others) == 0 && len(dbs) < 2 {
		return
	}
	type doubt struct {
		t *Table
		unread
	}
	var doubts []doubt // put on the tables when all is asked: a table is evidence itself
	for i := range dbs {
		if p.stopped() {
			return
		}
		db := &dbs[i]
		j := newJudge(db)
		var part Part
		j.keys(&part)
		j.indexes(&part)
		for _, f := range j.found {
			t := j.tables[j.fold(f.Table)].Table
			var why *unread
			switch f.Kind {
			case KindNoKey:
				why = e.about(i, t, nil, nil, func(other *Table) bool { return len(other.Key) > 0 })
			case KindLinkNoIndex, KindFilterNoIndex:
				columns := strings.Split(f.Column, ", ")
				why = cmp.Or(e.about(i, t, e.indexed, columns, func(other *Table) bool { return hasIndexOf(other, columns) }), e.index)
			case KindDeadLink:
				to, has := &Table{Name: f.Other}, func(*Table) bool { return true }
				if own := j.tables[j.fold(f.Other)]; own != nil { // its fields are not unique there
					to, has = own.Table, func(other *Table) bool { return len(other.Key)+len(other.Indexes) > 0 }
				}
				why = cmp.Or(e.about(i, to, nil, nil, has), e.about(i, t, nil, nil, func(*Table) bool { return false }), e.index)
			}
			if why != nil {
				doubts = append(doubts, doubt{t, *why})
			}
		}
		if !db.Whole {
			continue // no field is said to be missing
		}
		for q := range db.Queries {
			query := &db.Queries[q]
			if len(query.Missing) == 0 {
				continue
			}
			// What is there is kept for the next pass, and stays as it is.
			query.Missing = slices.DeleteFunc(slices.Clone(query.Missing), func(u Use) bool {
				of := []string{u.Table}
				if u.Table == "" { // one of them was to have it, and it is not known which
					of = nil
					for _, use := range query.Uses {
						if use.Table != "" && !slices.Contains(of, use.Table) {
							of = append(of, use.Table)
						}
					}
				}
				var why *unread
				for _, name := range of {
					if t := j.tables[j.fold(name)]; t != nil && why == nil {
						why = e.about(i, t.Table, e.words, []string{u.Column}, func(other *Table) bool { return hasColumn(other, u.Column) })
					}
				}
				for _, name := range of {
					if t := j.tables[j.fold(name)]; t != nil && why != nil {
						doubts = append(doubts, doubt{t.Table, *why})
					}
				}
				return why != nil
			})
		}
	}
	for _, d := range doubts {
		switch {
		case !d.t.Whole:
		case d.at == nil:
			d.t.partial(d.why)
		default:
			d.t.partialAt(d.why, d.at)
		}
	}
}

// gather brings together what the pass has seen and not run.
func (p *project) gather(dbs []Database) *evidence {
	e := p.evidence
	e.dbs, e.silent = dbs, map[int]unread{}
	if p.in.Truncated {
		e.all = &unread{WhyTruncated, nil}
	}
	files := slices.Sorted(maps.Keys(p.now.gos))
	for _, file := range files {
		p.makers = append(p.makers, p.now.gos[file].makers...)
	}
	p.sortMakers()
	for i := range dbs {
		if by := p.openBy(&dbs[i]); by != nil {
			e.silent[i] = *by
		}
	}
	for _, f := range p.sql {
		// A step of a history that changes no other says so at its own schema.
		if at := (Place{File: f.path, Line: 1}); f.speaks && !f.step {
			if f.why != "" {
				e.lose(f.why, at)
			} else if f.unclosed {
				e.lose(WhyUnclosed, at)
			}
		}
		for _, s := range f.strays {
			if !slices.ContainsFunc(f.undone, func(at [2]int) bool { return s.at.Start >= at[0] && s.at.Start < at[1] }) {
				s.at.File = f.path
				e.stray(s)
			}
		}
	}
	for _, file := range files {
		g := p.now.gos[file]
		if g.why != "" && g.speaks {
			e.lose(g.why, Place{File: file, Line: 1})
		}
		for _, s := range g.strays {
			e.stray(s)
		}
	}
	for _, pkg := range p.packages {
		for _, s := range pkg.strays {
			e.stray(s)
		}
	}
	return e
}
