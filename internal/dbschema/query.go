package dbschema

import (
	"slices"
	"strings"
)

// readQuery tells which tables and fields a statement uses, which fields no
// table of it has, and which mentions a person has to look at. The places are
// offsets in the SQL of the tokens; the caller puts them into the file.
//
// A field with the name of a table or its other name before it is of that
// table. One without is of the nearest scope whose tables have it, as in SQL:
// it is ambiguous when two of them have it, and when a scope on the way there
// has a table whose fields are not all known. A field that is only in a table
// the name cannot reach is ambiguous too. A field is missing only when every
// table of the statement is known, read whole, and does not have it: a query
// over WITH, over another query, over a function or with a part unknown never
// has a missing one, but for the fields it writes to a table that is known.
//
// What is not judged is said. HandUnsure names a field no table has, in a
// statement built in a way that is not known for certain: it may be a word of
// the language. HandUnjudged is given once for a statement, at the first thing
// in it that could not be judged.
//
// Who reads many queries against one schema makes a queryReader once.
func readQuery(toks []token, tables []Table, dialect string) (uses, missing []Use, hand []Hand) {
	return newQueryReader(tables, dialect).read(toks)
}

// Reasons of Hand.Reason that only queries have.
const (
	HandUnsure   = "unknown_syntax" // a field no table has, or a word that is not known
	HandUnjudged = "not_judged"     // from here on the statement was not judged, or not all of it
)

// HowLookup is a Use.How beside "filter": rows are looked up by the field with
// "=" or IN, and nothing beside it lets others through.
const HowLookup = "lookup"

// queryReader reads queries against one schema.
type queryReader struct {
	dialect string
	tables  []Table
	byName  map[string]int
	columns []map[string]string // of every table, by folded name; nil until it is asked for
	walked  int                 // how many fields and indexes were gone over for the rowid
	lacks   map[int]bool        // what mayLackRowid said of a table
}

func newQueryReader(tables []Table, dialect string) *queryReader {
	r := &queryReader{dialect: dialect, tables: tables, byName: make(map[string]int, len(tables)), columns: make([]map[string]string, len(tables)), lacks: map[int]bool{}}
	for i := len(tables) - 1; i >= 0; i-- {
		r.byName[r.fold(tables[i].Name)] = i
	}
	return r
}

// fold is a name in the form in which equal names are equal, see sameName.
func (r *queryReader) fold(name string) string {
	if r.dialect == Postgres {
		return foldPostgres(name)
	}
	return strings.ToLower(unquote(name))
}

// column finds a field of a table by its folded name.
func (r *queryReader) column(table int, name string) (string, bool) {
	if r.columns[table] == nil {
		r.columns[table] = make(map[string]string, len(r.tables[table].Columns))
		for _, c := range r.tables[table].Columns {
			r.columns[table][r.fold(c.Name)] = c.Name
		}
	}
	c, ok := r.columns[table][name]
	return c, ok
}

// open reports whether a table may have fields that are not known: it was not
// read whole, or its module keeps some to itself.
func (r *queryReader) open(table int) bool {
	return !r.tables[table].Whole || r.tables[table].Virtual
}

// The bounds of one statement. What passes them is not understood, and its
// tables are only said to be mentioned.
const (
	maxQueryDepth  = 100     // of brackets
	maxQueryTables = 64      // SQLite joins no more, MySQL fewer
	maxQueryWork   = 5000000 // steps of looking names up
	keptWork       = 50      // steps a use counts for that is kept once for every table
)

func (r *queryReader) read(toks []token) (uses, missing []Use, hand []Hand) {
	// What is put into a comment may end it.
	commented := slices.ContainsFunc(toks, func(t token) bool { return t.kind == comment && hasHole(t.text) })
	toks = code(r.dialect, toks)
	for _, stmt := range split(toks) {
		stmt = withoutExplain(stmt)
		filled := commented
		for len(stmt) > 0 && stmt[0].text == hole { // something is put before it
			stmt, filled = stmt[1:], true
		}
		if len(stmt) == 0 {
			continue
		}
		unread := func() {
			hand = append(hand, r.mentioned(stmt)...)
			hand = append(hand, unjudged(stmt[0]))
		}
		switch {
		case stmt[0].is("SELECT"), stmt[0].is("WITH"), stmt[0].is("VALUES"), stmt[0].is("TABLE"), stmt[0].is("INSERT"), stmt[0].is("REPLACE"),
			stmt[0].is("UPDATE"), stmt[0].is("DELETE"), stmt[0].text == "(":
			q := &query{r: r, toks: stmt, filled: filled}
			if q.walk() {
				if u, m, h, ok := q.resolve(); ok {
					uses, missing, hand = append(uses, u...), append(missing, m...), append(hand, h...)
					continue
				}
			}
			unread()
		case stmt[0].is("MERGE"), stmt[0].is("COPY"), stmt[0].is("LOAD"):
			unread()
		case stmt[0].is("TRUNCATE"), stmt[0].is("CALL"):
			hand = append(hand, r.mentioned(stmt)...)
		}
	}
	return uses, missing, hand
}

func unjudged(t token) Hand {
	return Hand{Reason: HandUnjudged, At: Place{Start: t.start, End: t.end}}
}

func withoutExplain(toks []token) []token {
	c := &cursor{toks: toks}
	if c.take("EXPLAIN") {
		for c.take("QUERY") || c.take("PLAN") || c.take("ANALYZE") || c.take("VERBOSE") {
		}
		if !c.at(1, "SELECT") && !c.at(1, "WITH") {
			c.group()
		}
	}
	return c.rest()
}

// mentioned is the places where a statement that is not read names a table.
func (r *queryReader) mentioned(toks []token) (hand []Hand) {
	for i := 0; i < len(toks); i++ {
		if !isName(toks[i]) {
			continue
		}
		c := &cursor{toks: toks, i: i}
		_, table, last := r.tableName(c)
		if i = c.i - 1; table >= 0 {
			hand = append(hand, Hand{Table: r.tables[table].Name, Reason: HandMention, At: Place{Start: last.start, End: last.end}})
		}
	}
	return hand
}

// tableName reads the name of a table: alias is the name it goes by when it is
// given no other, table is -1 when the schema does not have it.
func (r *queryReader) tableName(c *cursor) (alias string, table int, last token) {
	last = c.next()
	parts := []string{nameOf(r.dialect, last)}
	for c.at(0, ".") && isName(c.ahead(1)) {
		c.next()
		last = c.next()
		if len(parts) < 4 {
			parts = append(parts, nameOf(r.dialect, last))
		}
	}
	alias = r.fold(parts[len(parts)-1])
	if len(parts) > 1 && (strings.EqualFold(parts[0], "public") || strings.EqualFold(parts[0], "main")) {
		parts = parts[1:]
	}
	name := strings.Join(parts, ".")
	if i, ok := r.byName[r.fold(name)]; ok && !hasHole(name) {
		return alias, i, last
	}
	return alias, -1, last
}

// query is one statement while it is read. The names are only written down in
// the first pass: what they mean is known when the last FROM has been seen.
type query struct {
	r      *queryReader
	work   int // how many steps of looking names up were taken
	toks   []token
	scopes []queryScope
	refs   []queryRef
	ctes   map[string]bool
	open   bool // it has a source whose fields are not known
	filled bool // a part of it is put in later
	frames []queryFrame
	fresh  int // an operand begins here, whatever stands before it
	ended  int // an operand ends before this one, whatever it ends with
	named  int // the name of a result has just been read

	// strange says that something is built in a way that is not known: a name
	// that no table has may then be a word of the language.
	strange bool
	first   *token // of what was not judged
}

// doubt says that something was not judged.
func (q *query) doubt(t token) {
	if q.first == nil || t.start < q.first.start {
		q.first = &t
	}
}

// queryScope is the sources whose fields can be named in one place.
type queryScope struct {
	around  reach
	level   bool // the scope around it is no further away: ON DUPLICATE KEY UPDATE
	united  bool // only the results of several SELECTs can be named here
	sources []querySource
	byAlias map[string]int
	alias   string          // of the first source
	twice   map[string]bool // names two sources of one table go by
	shared  map[string]bool // the fields of USING: one, whatever table they are of
	natural bool            // all the fields of one name are shared
	outputs map[string]bool // what AS calls the results
	implied map[string]bool // what PostgreSQL calls those without AS, and it may be more than there are
	lends   int             // the scope in whose list of results this query stands; 0 for none
	openAt  int             // the first source whose fields are not all known; noSource for none
}

const noSource = int(^uint(0) >> 1)

// reach is what a scope sees of the one around it: as many of its sources,
// from the first. A LATERAL query sees those that stand before it.
type reach struct{ scope, sources int }

var nothing = reach{scope: -1}

func all(scope int) reach { return reach{scope, noSource} }

type querySource struct {
	table int // -1: not one of the schema
	how   string
}

// queryRef is a name that stands where a field can stand.
type queryRef struct {
	kind   refKind
	scope  int
	table  int // of a tableRef and a target
	how    string
	parts  []token // the name of a field with what stands before it, dots included
	at     token   // of a starRef: where it stands
	sorted bool    // in ORDER BY, GROUP BY or HAVING: a result goes before a field
	listed bool    // where the results of its own query are not seen
	arms   []int   // of a resultRef: the SELECTs
	field  bool    // it stands where nothing but a field can
	sees   int     // of a usingRef: how many sources there are, the one just joined the last
}

type refKind int

const (
	tableRef  refKind = iota
	fieldRef          // looked for in the scope and those around it
	targetRef         // of the table that is written to, and no other
	usingRef          // of every table that has it
	starRef           // *, or t.* when it has parts
	resultRef         // of what several SELECTs give together
)

type queryClause int

const (
	atStart queryClause = iota
	inWith
	inSelect
	inFrom
	inOn
	inWhere
	inSort   // ORDER BY, GROUP BY
	inHaving // and it may see the results as well
	inLimit
	inInsert
	inValues
	inSet
	inConflict
	inReturning
	inWindow
	inRest // nothing there names a field
)

type frameKind int

const (
	wholeQuery frameKind = iota // the statement, or a query in brackets
	fromList                    // brackets around tables: FROM (a JOIN b ON …)
	expression
	insertList // INSERT INTO t (a, b)
	setList    // SET (a, b) = …
	usingList  // USING (a)
	skipped
)

// queryFrame is a pair of brackets, or the statement itself.
type queryFrame struct {
	kind   frameKind
	clause queryClause
	scope  int
	outer  reach  // what the query sees around it
	target int    // the scope of INSERT, UPDATE, DELETE; -1 for none
	verb   string // INSERT, UPDATE, DELETE, SELECT
	expect bool   // a source comes next, or the name of a WITH
	slot   bool   // the other name of the last source may come next
	left   bool   // of "=" in SET
	united bool   // it has UNION or the like
	call   string // the function whose arguments these are, in capitals
	into   token  // the name of the table INSERT writes to
	arms   []int  // the scopes of the SELECTs before ORDER BY
	lends  int    // see queryScope
	unit   bool   // INTERVAL was read, and a unit may follow
	either bool   // an OR stands beside this
	where  int    // the first of the refs that an OR here stands beside
}

// Words that are never the name of a field unless they are in quotes.
var reservedWords = wordSet(`SELECT FROM WHERE JOIN INNER LEFT RIGHT FULL CROSS NATURAL OUTER ON USING GROUP ORDER HAVING LIMIT
	UNION EXCEPT INTERSECT AS SET VALUES INTO BY CASE WHEN THEN ELSE END AND OR NOT NULL IS IN LIKE ILIKE GLOB BETWEEN EXISTS
	DISTINCT ALL ANY SOME ASC DESC COLLATE ESCAPE INTERVAL TRUE FALSE REGEXP RLIKE ISNULL NOTNULL DEFAULT CAST ARRAY LATERAL
	STRAIGHT_JOIN HIGH_PRIORITY SQL_NO_CACHE SQL_CACHE SQL_CALC_FOUND_ROWS SQL_SMALL_RESULT SQL_BIG_RESULT SQL_BUFFER_RESULT
	BINARY DIV XOR SIMILAR TO WITH DISTINCTROW RETURNING SEPARATOR DO INDEXED
	CURRENT_TIMESTAMP CURRENT_DATE CURRENT_TIME CURRENT_USER CURRENT_ROLE SESSION_USER LOCALTIME LOCALTIMESTAMP`)

// Of them, the ones an expression ends with.
var endingWords = wordSet(`END NULL TRUE FALSE ASC DESC ISNULL NOTNULL DEFAULT CURRENT_TIMESTAMP CURRENT_DATE CURRENT_TIME
	CURRENT_USER CURRENT_ROLE SESSION_USER LOCALTIME LOCALTIMESTAMP`)

// Words that may name a field and may be part of the language, and names the
// databases give a row themselves. Such a one is a field when a table has it,
// and is never missing.
var softWords = wordSet(`FIRST LAST NEXT ROW ROWS RANGE GROUPS OVER FILTER PARTITION WINDOW OFFSET FETCH FOR ONLY TIES NULLS AT TIME
	ZONE UPDATE SHARE OF SKIP LOCKED NOWAIT BOTH LEADING TRAILING CURRENT UNBOUNDED PRECEDING FOLLOWING EXCLUDE OTHERS NO MODE
	LANGUAGE EXPANSION QUERY PLACING VARIADIC WITHIN ROLLUP CUBE GROUPING SETS ORDINALITY MATERIALIZED RECURSIVE CONFLICT
	NOTHING CONSTRAINT DUPLICATE KEY VALUE IGNORE FORCE USE INDEX LOCK UNKNOWN DOCUMENT CONTENT NORMALIZED JSON SCALAR OBJECT
	MICROSECOND SECOND MINUTE HOUR DAY WEEK MONTH QUARTER YEAR DECADE CENTURY EPOCH DOW DOY ISODOW ISOYEAR
	SYMMETRIC ASYMMETRIC OPERATOR MATCH AGAINST SOUNDS MEMBER ROWID _ROWID_ OID CTID XMIN XMAX CMIN CMAX TABLEOID RANK
	EXCLUDED NEW OLD USER CURRENT_CATALOG CURRENT_SCHEMA SYSDATE SYSTIMESTAMP ROWNUM LEVEL UTC_TIMESTAMP UTC_DATE UTC_TIME
	NEXTVAL CURRVAL MAXVALUE MINVALUE INSERTING UPDATING DELETING RAISE FOUND
	TOP PRIOR PREWHERE FINAL SAMPLE`)

// Words without quotes that are a value by themselves.
var valueWords = map[string]map[string]bool{
	Postgres: wordSet("USER SYSTEM_USER CURRENT_CATALOG CURRENT_SCHEMA"),
	MySQL:    wordSet("UTC_DATE UTC_TIME UTC_TIMESTAMP"),
}

// Reserved words an expression can have in it. The others are looked at where
// they stand, see atHome.
var operandWords = wordSet(`SELECT AND OR NOT NULL IS IN LIKE ILIKE GLOB BETWEEN EXISTS DISTINCT ALL ANY SOME ASC DESC COLLATE ESCAPE
	INTERVAL TRUE FALSE REGEXP RLIKE ISNULL NOTNULL CASE WHEN THEN ELSE END CAST ARRAY BINARY DIV XOR SIMILAR AS
	CURRENT_TIMESTAMP CURRENT_DATE CURRENT_TIME CURRENT_USER CURRENT_ROLE SESSION_USER LOCALTIME LOCALTIMESTAMP`)

var selectWords = wordSet(`DISTINCTROW STRAIGHT_JOIN HIGH_PRIORITY SQL_NO_CACHE SQL_CACHE SQL_CALC_FOUND_ROWS SQL_SMALL_RESULT SQL_BIG_RESULT
	SQL_BUFFER_RESULT`)

var joinWords = wordSet("INNER LEFT RIGHT FULL CROSS NATURAL OUTER INDEXED LATERAL")

// Words that go on with an operand when another one follows them.
var goesOn = wordSet("OVER FILTER WITHIN MATCH AGAINST SOUNDS MEMBER OF OVERLAPS PLACING FOR SETS OPERATOR RESPECT IGNORE")

var unitWords = wordSet(`MICROSECOND SECOND MINUTE HOUR DAY WEEK MONTH QUARTER YEAR SECOND_MICROSECOND MINUTE_MICROSECOND MINUTE_SECOND
	HOUR_MICROSECOND HOUR_SECOND HOUR_MINUTE DAY_MICROSECOND DAY_SECOND DAY_MINUTE DAY_HOUR YEAR_MONTH`)

// What PostgreSQL calls a result, where it is not the word that is written.
var impliedNames = map[string][]string{
	"int": {"int4"}, "integer": {"int4"}, "smallint": {"int2"}, "bigint": {"int8"}, "boolean": {"bool"}, "char": {"bpchar"},
	"character": {"bpchar", "varchar"}, "real": {"float4"}, "float": {"float4", "float8"}, "double": {"float8"}, "decimal": {"numeric"}, "dec": {"numeric"},
	"time": {"timetz"}, "timestamp": {"timestamptz"}, "trim": {"btrim", "ltrim", "rtrim"}, "extract": {"date_part"},
	"at": {"timezone"}, "similar": {"similar_escape"}, "bit": {"varbit"},
}

// Words that end the place where a table can get another name.
var afterSource = wordSet(`WHERE JOIN INNER LEFT RIGHT FULL CROSS NATURAL OUTER ON USING GROUP ORDER HAVING LIMIT OFFSET FETCH FOR
	UNION EXCEPT INTERSECT MINUS RETURNING WINDOW INDEXED NOT SET PARTITION TABLESAMPLE FORCE USE IGNORE STRAIGHT_JOIN LATERAL
	INTO LOCK SELECT VALUES DEFAULT WITH AS DO QUALIFY`)

func (q *query) top() *queryFrame { return &q.frames[len(q.frames)-1] }

func (q *query) newScope(around reach) int {
	// PostgreSQL calls a result "?column?" when it has no better name.
	implied := map[string]bool{"?column?": q.r.dialect == Postgres || q.r.dialect == ""}
	q.scopes = append(q.scopes, queryScope{around: around, byAlias: map[string]int{}, outputs: map[string]bool{}, implied: implied, openAt: noSource})
	return len(q.scopes) - 1
}

// opened says that the fields of the last source of a scope are not all known.
func (q *query) opened(scope int) {
	sc := &q.scopes[scope]
	sc.openAt, q.open = min(sc.openAt, max(len(sc.sources)-1, 0)), true
}

// addSource puts a source into a scope. Of two with one name the first stays;
// if they are not the same table, the name says nothing.
func (q *query) addSource(scope int, alias string, s querySource) {
	sc := &q.scopes[scope]
	sc.sources = append(sc.sources, s)
	if s.table < 0 || q.r.open(s.table) {
		q.opened(scope)
	}
	if alias != "" {
		if len(sc.sources) == 1 {
			sc.alias = alias
		}
		if old, ok := sc.byAlias[alias]; ok && old != len(sc.sources)-1 {
			if sc.twice == nil {
				sc.twice = map[string]bool{}
			}
			sc.twice[alias] = true
		}
		if old, ok := sc.byAlias[alias]; ok && sc.sources[old].table != s.table {
			sc.sources = append(sc.sources, querySource{table: -1})
			q.opened(scope)
			sc.byAlias[alias] = len(sc.sources) - 1
			return
		}
		sc.byAlias[alias] = len(sc.sources) - 1
	}
}

// endsExpression reports whether an operand can end with the token before i: a
// name after it is then another name of it, a unit or a word of the language.
func (q *query) endsExpression(i int) bool {
	if i == 0 || i == q.fresh {
		return false
	}
	if i == q.ended {
		return true
	}
	t := q.toks[i-1]
	switch t.kind {
	case punct:
		return t.text == ")" || t.text == "]"
	case word:
		return !t.in(reservedWords) || t.in(endingWords)
	}
	return true
}

func (q *query) is(i int, keyword string) bool {
	return i >= 0 && i < len(q.toks) && q.toks[i].is(keyword)
}

func (q *query) sign(i int, s string) bool {
	return i >= 0 && i < len(q.toks) && q.toks[i].kind == punct && q.toks[i].text == s
}

// opensQuery reports whether the "(" at i begins a query.
func (q *query) opensQuery(i int) bool {
	return q.is(i+1, "SELECT") || q.is(i+1, "WITH") || q.is(i+1, "VALUES") ||
		q.is(i+1, "TABLE") && i+2 < len(q.toks) && isName(q.toks[i+2]) ||
		(q.is(i+1, "INSERT") || q.is(i+1, "UPDATE") || q.is(i+1, "DELETE")) && !q.sign(i+2, "(")
}

// walk goes over the tokens once. It is false for what cannot be followed.
func (q *query) walk() bool {
	q.ctes = map[string]bool{}
	for i := range q.toks {
		q.filled = q.filled || q.filledIn(i)
	}
	nowhere := q.newScope(nothing)
	q.frames = []queryFrame{{scope: nowhere, outer: nothing, target: -1}}
	for i := 0; i < len(q.toks); {
		if len(q.frames) > maxQueryDepth {
			return false
		}
		t, f := q.toks[i], q.top()
		switch {
		case t.kind == punct && t.text == "(":
			q.push(i)
			i++
		case t.kind == punct && t.text == ")":
			if len(q.frames) == 1 {
				return false
			}
			closed := *f
			q.frames = q.frames[:len(q.frames)-1]
			i++
			q.popped(closed, i)
		case f.kind == skipped:
			i++
		case f.kind == insertList, f.kind == setList:
			if isName(t) && !q.sign(i-1, ".") && !q.sign(i+1, ".") {
				q.refs = append(q.refs, queryRef{kind: targetRef, scope: f.scope, how: "write", parts: q.toks[i : i+1]})
			}
			i++
		case f.kind == usingList:
			if isName(t) {
				sc := &q.scopes[f.scope]
				if sc.shared == nil {
					sc.shared = map[string]bool{}
				}
				sc.shared[q.r.fold(nameOf(q.r.dialect, t))] = true
				q.refs = append(q.refs, queryRef{kind: usingRef, scope: f.scope, sees: len(sc.sources), how: "join", parts: q.toks[i : i+1]})
			}
			i++
		case t.kind == word && (f.kind == wholeQuery || f.kind == fromList):
			if n := q.keyword(i); n > 0 {
				i += n
				q.fresh = i
				continue
			}
			i += q.operand(i)
		default:
			i += q.operand(i)
		}
	}
	return len(q.frames) == 1
}

// filledIn reports whether something is put in here before the database sees
// it, by the code or by a tool: a hole, {name}, %(name)s, :"name" of psql.
func (q *query) filledIn(i int) bool {
	t := q.toks[i]
	if t.kind != punct {
		return hasHole(t.text)
	}
	next := i+1 < len(q.toks) && q.toks[i+1].start == t.end
	switch t.text {
	case "{", "}":
		return true
	case "%":
		return next && (q.toks[i+1].text == "(" || q.is(i+1, "s") || q.is(i+1, "d") || q.is(i+1, "v"))
	case ":":
		return next && (q.toks[i+1].kind == quoted || q.toks[i+1].kind == text)
	}
	return false
}

// push opens the brackets at i.
func (q *query) push(i int) {
	f := *q.top()
	in := f
	in.call = ""
	switch {
	case f.kind == skipped:
	case q.opensQuery(i):
		in = queryFrame{outer: all(f.scope), target: -1}
		if f.clause == inSelect {
			in.lends = f.scope
		}
		switch {
		case f.clause == inWith:
			in.outer = f.outer
		case f.clause == inFrom && f.expect && q.is(i-1, "LATERAL"):
			in.outer.sources = len(q.scopes[f.scope].sources)
		case f.clause == inFrom && f.expect:
			in.outer = q.scopes[f.scope].around // not the tables beside it
		}
		in.scope = q.newScope(in.outer)
		q.strange = q.strange || q.scopes[f.scope].united
		if f.clause == inInsert {
			q.wholeRow(&f)
		}
		if f.expect && f.clause == inFrom {
			q.addSource(f.scope, "", querySource{table: -1})
			q.top().expect, q.top().slot = false, true
		}
	case f.kind == expression:
		q.call(&in, i)
	case f.clause == atStart:
		// (SELECT …) UNION (SELECT …), in brackets again
		in.arms, in.lends = nil, f.lends
	case f.clause == inWith, f.clause == inRest:
		in.kind = skipped
	case f.clause == inLimit:
		in.kind = expression
	case f.clause == inFrom && f.expect:
		in.kind = fromList
		q.top().expect, q.top().slot = false, true
	case f.clause == inFrom:
		in.kind = skipped
		if q.is(i-1, "USING") {
			in.kind = usingList
		} else if f.slot && q.endsExpression(i) && !q.is(i-1, "PARTITION") {
			// The fields get other names: t AS x (a, b).
			q.opened(f.scope)
		}
	case f.clause == inInsert && q.is(i-1, "PARTITION"):
		in.kind = skipped
	case f.clause == inInsert:
		in.kind, in.scope = insertList, f.target
		q.top().clause = inValues
	case f.clause == inSet && f.left && !q.endsExpression(i):
		in.kind = setList
	default:
		in.kind = expression
		q.call(&in, i)
	}
	q.frames = append(q.frames, in)
}

// wholeRow writes down that INSERT names no fields: it means all of them.
func (q *query) wholeRow(f *queryFrame) {
	if f.target >= 0 {
		q.refs = append(q.refs, queryRef{kind: starRef, scope: f.target, how: "write", at: f.into})
	}
}

// call says of brackets in an expression whose arguments they hold.
func (q *query) call(in *queryFrame, i int) {
	in.slot, in.expect, in.left, in.unit = false, false, false, false
	in.where = len(q.refs)
	if i == 0 || q.toks[i-1].kind != word {
		return
	}
	in.either = in.either || q.is(i-1, "NOT")
	in.call = strings.ToUpper(q.toks[i-1].text)
	switch {
	case in.call == "OPERATOR":
		in.kind = skipped
	case in.call == "XMLELEMENT", in.call == "XMLPI":
		q.doubt(q.toks[i-1])
		in.kind = skipped
	case q.sign(i-2, ".") && q.is(i-3, "sqlc"):
		in.kind = skipped // sqlc.arg(name): a parameter
	}
}

// popped goes on after brackets are closed.
func (q *query) popped(in queryFrame, i int) {
	f := q.top()
	switch {
	case in.kind == fromList && f.clause == inFrom:
		f.slot = true
	case in.call == "ON" && f.clause == inSelect:
		q.fresh = i // DISTINCT ON (a) b
	}
}

// keyword takes in a word that changes what comes after it. It gives how many
// tokens it has read, 0 when the word is nothing of the kind here.
func (q *query) keyword(i int) int {
	f, t := q.top(), q.toks[i]
	if q.sign(i-1, ".") || q.sign(i+1, ".") {
		return 0
	}
	upper := strings.ToUpper(t.text)
	starts := f.clause == atStart || f.clause == inWith
	inserts := f.verb == "INSERT" && (f.clause == inInsert || f.clause == inValues)
	enter := func(c queryClause, n int) int {
		f.clause, f.expect, f.slot, f.left = c, false, false, false
		return n
	}
	from := func(n int) int {
		enter(inFrom, n)
		f.expect = true
		return n
	}
	switch upper {
	case "WITH":
		if !starts && !inserts {
			q.strange = q.strange || !q.is(i+1, "ROLLUP") && !q.is(i+1, "ORDINALITY")
			return 1
		}
		if f.clause == inInsert {
			q.wholeRow(f)
		}
		q.open = true
		n := enter(inWith, 1)
		f.expect = true
		if q.is(i+1, "RECURSIVE") {
			n++
		}
		return n
	case "SELECT":
		if f.kind == fromList {
			return 0
		}
		if f.clause == inInsert {
			q.wholeRow(f)
		}
		q.selects(f)
		if f.verb == "" {
			f.verb = upper
		}
		return enter(inSelect, 1)
	case "TABLE":
		if !starts && f.clause != inInsert || i+1 >= len(q.toks) || !isName(q.toks[i+1]) {
			break
		}
		if f.clause == inInsert {
			q.wholeRow(f)
		}
		q.selects(f)
		q.refs = append(q.refs, queryRef{kind: starRef, scope: f.scope, how: "read", at: q.toks[i+1]})
		return from(1)
	case "USE", "FORCE", "IGNORE":
		if f.clause == inFrom && (q.is(i+1, "INDEX") || q.is(i+1, "KEY")) {
			// USE INDEX FOR ORDER BY (a): names of indexes.
			c := &cursor{toks: q.toks, i: i + 2}
			if c.take("FOR") {
				_ = c.take("JOIN") || c.take("ORDER", "BY") || c.take("GROUP", "BY")
			}
			c.group()
			f.slot = false
			return c.i - i
		}
	case "INSERT", "REPLACE":
		if starts {
			return q.insert(i)
		}
	case "UPDATE":
		if !starts {
			break
		}
		f.verb = upper
		f.scope = q.newScope(f.outer)
		f.target = f.scope
		n := from(1)
		if q.is(i+1, "OR") {
			n += 2
		}
		for q.is(i+n, "LOW_PRIORITY") || q.is(i+n, "IGNORE") {
			n++
		}
		return n
	case "DELETE":
		if !starts {
			break
		}
		f.verb = upper
		f.scope = q.newScope(f.outer)
		f.target = f.scope
		return enter(inRest, 1) // up to its FROM
	case "FROM":
		if q.is(i-1, "DISTINCT") && (q.is(i-2, "IS") || q.is(i-2, "NOT")) {
			return 1
		}
		return from(1)
	case "JOIN", "STRAIGHT_JOIN":
		if f.clause == inFrom || f.clause == inOn {
			return from(1)
		}
	case "USING":
		if f.clause == inFrom && f.verb == "DELETE" && !q.sign(i+1, "(") {
			return from(1)
		}
		if f.clause == inFrom {
			return 1
		}
	case "ON":
		switch {
		case q.is(i+1, "CONFLICT"):
			f.scope = q.only(f.target, nothing)
			if sc := &q.scopes[f.scope]; len(sc.sources) > 0 && sc.alias != "excluded" {
				sc.byAlias["excluded"] = 0 // the row that could not be inserted has the same fields
			}
			enter(inConflict, 0)
			if q.is(i+2, "ON") && q.is(i+3, "CONSTRAINT") {
				return 5
			}
			return 2
		case q.is(i+1, "DUPLICATE"):
			f.scope = q.only(f.target, all(f.scope))
			q.scopes[f.scope].level = true
			n := enter(inSet, 4)
			f.left = true
			return n
		case f.clause == inFrom:
			return enter(inOn, 1)
		}
		q.strange = q.strange || !q.is(i-1, "DISTINCT") && f.clause != inOn
		return 1
	case "DO":
		if f.clause == inConflict || f.clause == inWhere && f.verb == "INSERT" {
			return enter(inRest, 1)
		}
	case "SET":
		if f.verb == "INSERT" || f.verb == "UPDATE" {
			if f.clause == inInsert {
				f.scope = q.only(f.target, nothing) // MySQL: INSERT INTO t SET a = 1
			}
			n := enter(inSet, 1)
			f.left = true
			return n
		}
	case "VALUES":
		if q.sign(i+1, "(") && f.clause == inSet {
			break // MySQL: a = VALUES(a)
		}
		if f.clause == inInsert && !q.is(i-1, "DEFAULT") {
			q.wholeRow(f)
		}
		f.scope = q.newScope(f.outer)
		return enter(inValues, 1)
	case "WHERE":
		f.either, f.where = false, len(q.refs)
		return enter(inWhere, 1)
	case "OR", "XOR":
		if f.clause == inWhere {
			q.beside(f)
		}
	case "GROUP", "ORDER":
		if q.is(i+1, "BY") {
			enter(inSort, 0)
			if upper == "ORDER" && f.united {
				f.scope = q.newScope(nothing)
				q.scopes[f.scope].united = true
			}
			return 2
		}
	case "HAVING":
		return enter(inHaving, 1)
	case "UNION", "EXCEPT", "INTERSECT", "MINUS":
		if upper == "MINUS" && !q.is(i+1, "SELECT") && !q.sign(i+1, "(") {
			break
		}
		f.united = true
		f.scope = q.newScope(f.outer)
		return enter(atStart, 1)
	case "INTO":
		if f.scope > 0 && f.clause != inInsert && f.clause != atStart && f.clause != inWith {
			return enter(inRest, 1)
		}
	case "LIMIT", "OFFSET", "FETCH", "FOR", "LOCK":
		if q.endsExpression(i) && (f.clause != inSelect || upper == "LIMIT") && f.clause != inWith {
			if upper == "LIMIT" || upper == "OFFSET" {
				return enter(inLimit, 1)
			}
			return enter(inRest, 1)
		}
		if upper == "OFFSET" && f.clause == inLimit {
			return 1
		}
	case "WINDOW":
		if q.endsExpression(i) && q.is(i+2, "AS") {
			return enter(inWindow, 1)
		}
	case "RETURNING":
		if f.target >= 0 {
			f.scope = q.only(f.target, nothing)
			if f.verb != "INSERT" && q.r.dialect != SQLite {
				f.scope = f.target // with the tables of FROM and USING
			}
			if q.is(i+1, "WITH") && q.sign(i+2, "(") {
				// RETURNING WITH (OLD AS o, NEW AS n): the row before and after.
				c := &cursor{toks: q.toks, i: i + 2}
				in, _ := c.group()
				for n := 2; n < len(in); n++ {
					if in[n-1].is("AS") && isName(in[n]) && len(q.scopes[f.scope].sources) > 0 {
						q.scopes[f.scope].byAlias[q.r.fold(nameOf(q.r.dialect, in[n]))] = 0
					}
				}
				return enter(inReturning, c.i-i)
			}
			return enter(inReturning, 1)
		}
	}
	return 0
}

// selects opens the scope of a SELECT.
func (q *query) selects(f *queryFrame) {
	f.scope = q.newScope(f.outer)
	q.scopes[f.scope].lends = f.lends
	f.arms = append(f.arms, f.scope)
}

// beside says that an OR stands in the frame: a row that is not found by the
// one side may be found by the other.
func (q *query) beside(f *queryFrame) {
	for i := f.where; i < len(q.refs); i++ {
		if q.refs[i].how == HowLookup {
			q.refs[i].how = "filter"
		}
	}
	f.either, f.where = true, len(q.refs)
}

// only is a scope with the table that is written to, and nothing beside it.
func (q *query) only(target int, around reach) int {
	n := q.newScope(around)
	if target >= 0 && len(q.scopes[target].sources) > 0 {
		if alias := q.scopes[target].alias; alias != "" && q.scopes[target].byAlias[alias] == 0 {
			q.scopes[n].alias, q.scopes[n].byAlias[alias] = alias, 0
		}
		q.scopes[n].sources = q.scopes[target].sources[:1:1]
		if q.scopes[target].openAt == 0 {
			q.opened(n)
		}
	}
	return n
}

// insert reads INSERT [OR x] INTO t [AS y].
func (q *query) insert(i int) int {
	f := q.top()
	f.verb = "INSERT"
	c := &cursor{toks: q.toks, i: i + 1}
	if c.take("OR") {
		c.next()
	}
	for c.take("IGNORE") || c.take("LOW_PRIORITY") || c.take("DELAYED") || c.take("HIGH_PRIORITY") {
	}
	c.take("INTO")
	f.target = q.newScope(nothing)
	f.scope = q.newScope(f.outer)
	f.clause, f.expect, f.slot = inInsert, false, false
	if !isName(c.peek()) {
		q.open = true
		return c.i - i
	}
	alias, table := q.source(c, "write", f.target)
	f.into = q.toks[c.i-1]
	if c.take("AS") && isName(c.peek()) {
		alias = q.r.fold(nameOf(q.r.dialect, c.next()))
	}
	q.addSource(f.target, alias, querySource{table: table, how: "write"})
	return c.i - i
}

// source reads the name of a table and writes its use down.
func (q *query) source(c *cursor, how string, scope int) (alias string, table int) {
	first := c.peek()
	alias, table, last := q.r.tableName(c)
	if first.start == last.start && q.ctes[alias] {
		return alias, -1
	}
	if table >= 0 {
		q.refs = append(q.refs, queryRef{kind: tableRef, scope: scope, table: table, how: how, parts: []token{last}})
	}
	return alias, table
}

// howOf is what is done to a field that stands in the frame.
func (f *queryFrame) howOf() string {
	switch f.clause {
	case inOn:
		return "join"
	case inWhere, inConflict:
		return "filter"
	}
	return "read"
}

// operand takes in a token that is no keyword of the frame, and gives how many
// tokens it has read.
func (q *query) operand(i int) int {
	f, t := q.top(), q.toks[i]
	inFrame := f.kind == wholeQuery || f.kind == fromList
	if t.kind == punct {
		switch t.text {
		case ",":
			switch {
			case !inFrame:
				if f.call == "CONVERT" {
					f.kind = skipped // the type comes next
				}
			case f.clause == inFrom, f.clause == inOn:
				f.clause, f.expect, f.slot = inFrom, true, false
			case f.clause == inWith:
				f.expect = true
			case f.clause == inSet:
				f.left = true
			}
			f.unit = false
		case "=", ":=":
			if inFrame && f.clause == inSet {
				f.left = false
			}
		case "*":
			if inFrame && (f.clause == inSelect || f.clause == inReturning) && !q.endsExpression(i) && !q.sign(i-1, ".") {
				q.refs = append(q.refs, queryRef{kind: starRef, scope: f.scope, how: "read", at: t})
			}
		case "::":
			n := 1 + q.typeName(i+1)
			if n > 1 {
				q.ended = i + n
				c := &cursor{toks: q.toks, i: i + 2}
				for c.at(0, ".") && c.i+1 < i+n {
					c.i += 2
				}
				q.imply(q.toks[c.i-1])
			}
			return n
		}
		return 1
	}
	if !isName(t) {
		if t.kind == text && inFrame && f.clause == inFrom && f.expect {
			q.addSource(f.scope, "", querySource{table: -1})
			f.expect, f.slot = false, true
			return 1
		}
		// 'a' 'b' is one text; count(*) 'total' is a result and its name.
		if q.endsExpression(i) && f.clause != inRest && (t.kind != text || q.toks[i-1].kind != text) {
			if t.kind == text && f.kind == wholeQuery && f.clause == inSelect && q.named != i {
				q.output(f.scope, t)
				q.named = i + 1
			} else {
				q.strange = true
			}
		}
		return 1
	}
	if inFrame {
		switch f.clause {
		case atStart, inRest, inInsert:
			return 1
		case inLimit:
			if q.endsExpression(i) || q.is(i, "ALL") || q.is(i, "ROW") || q.is(i, "ROWS") {
				return 1
			}
			if !q.sign(i+1, "(") {
				q.doubt(t)
			}
			return 1
		case inWith:
			if f.expect {
				q.ctes[q.r.fold(nameOf(q.r.dialect, t))] = true
				f.expect = false
			}
			return 1
		case inFrom:
			return q.fromName(i)
		case inValues:
			// MySQL gives the new row a name: VALUES (1) AS new
			if q.is(i-1, "AS") && f.target >= 0 {
				q.addSource(f.target, "", querySource{table: -1})
				return 1
			}
		case inWindow:
			if q.is(i+1, "AS") {
				return 1
			}
		}
	}
	return q.name(i)
}

// fromName reads a name that stands among the sources.
func (q *query) fromName(i int) int {
	f, t := q.top(), q.toks[i]
	c := &cursor{toks: q.toks, i: i}
	switch {
	case f.expect && (t.is("LATERAL") || t.is("ONLY")):
		return 1
	case f.expect && t.in(reservedWords):
		q.strange = q.strange || !t.in(joinWords)
		return 1 // FROM a LEFT JOIN: not where a table is wanted; and it is no table
	case f.expect:
		f.expect, f.slot = false, true
		how := "read"
		if f.verb == "UPDATE" && len(q.scopes[f.scope].sources) == 0 || f.verb == "DELETE" && len(q.scopes[f.scope].sources) == 0 {
			how = "write"
		}
		before, sees := len(q.refs), all(f.scope)
		if q.r.dialect != SQLite {
			sees.sources = len(q.scopes[f.scope].sources)
		}
		alias, table := q.source(c, how, f.scope)
		if c.at(0, "(") {
			// A function that gives rows. Its arguments are read as expressions.
			q.refs = q.refs[:before]
			q.addSource(f.scope, alias, querySource{table: -1})
			q.frames = append(q.frames, queryFrame{kind: expression, clause: inSelect, scope: q.newScope(sees), outer: f.outer, target: -1})
			return c.i - i + 1
		}
		q.pending(f.scope, alias, querySource{table: table, how: how}, c)
		if q.natural(i) {
			q.scopes[f.scope].natural = true
		}
		if q.natural(i) && table >= 0 {
			q.refs = append(q.refs, queryRef{kind: starRef, scope: f.scope, how: "join", table: table, at: t})
		}
		return c.i - i
	case t.is("AS") && f.slot:
		if isName(c.ahead(1)) {
			q.rename(f.scope, q.r.fold(nameOf(q.r.dialect, c.ahead(1))))
			return 2
		}
		return 1
	case f.slot && !t.in(afterSource):
		q.rename(f.scope, q.r.fold(nameOf(q.r.dialect, t)))
		f.slot = f.slot && q.sign(i+1, "(") // t x (a, b)
		return 1
	}
	if !q.sign(i+1, "(") {
		f.slot = false
	}
	return 1
}

// natural reports whether the table at i is joined by all the fields that have
// the same names.
func (q *query) natural(i int) bool {
	for i--; i > 0 && (q.is(i, "JOIN") || q.is(i, "INNER") || q.is(i, "LEFT") || q.is(i, "RIGHT") || q.is(i, "FULL") || q.is(i, "OUTER")); i-- {
	}
	return q.is(i, "NATURAL")
}

// pending adds a table with the other name that may follow it.
func (q *query) pending(scope int, alias string, s querySource, c *cursor) {
	f := q.top()
	if c.see("AS") && isName(c.ahead(1)) {
		c.next()
		alias = q.r.fold(nameOf(q.r.dialect, c.next()))
	} else if t := c.peek(); t.text == hole {
		c.next() // the rest of the query, sooner than a name
	} else if isName(t) && !t.in(afterSource) {
		alias = q.r.fold(nameOf(q.r.dialect, c.next()))
	}
	f.slot = c.at(0, "(")
	q.addSource(scope, alias, s)
}

// rename gives the last source of a scope a name: that of a query, of a
// function, of tables in brackets. None of them has fields that are known.
func (q *query) rename(scope int, alias string) {
	q.addSource(scope, alias, querySource{table: -1})
}

// typeName passes the name of a type.
func (q *query) typeName(i int) int {
	c := &cursor{toks: q.toks, i: i}
	if !isName(c.peek()) {
		return 0
	}
	c.next()
	for c.at(0, ".") && isName(c.ahead(1)) {
		c.i += 2
	}
	_ = c.take("PRECISION") || c.take("VARYING") || c.take("UNSIGNED")
	if c.at(0, "(") && c.ahead(1).kind == number {
		c.group()
	}
	_ = c.take("WITH", "TIME", "ZONE") || c.take("WITHOUT", "TIME", "ZONE")
	return c.i - i
}

// The functions whose first argument is a word and no field.
var unitFirst = map[string]bool{"EXTRACT": true, "TIMESTAMPDIFF": true, "TIMESTAMPADD": true, "DATEDIFF": true, "DATEADD": true, "DATEPART": true}

// atHome reports whether the reserved word at i can stand there in an
// expression, or in the clause it stands in.
func (q *query) atHome(i int, upper string) bool {
	f := q.top()
	in := func(calls ...string) bool { return f.kind == expression && slices.Contains(calls, f.call) }
	switch upper {
	case "FROM":
		return q.is(i-1, "DISTINCT") || in("EXTRACT", "TRIM", "SUBSTRING", "SUBSTR", "OVERLAY")
	case "TO":
		return q.is(i-1, "SIMILAR")
	case "BY":
		return q.is(i-1, "ORDER") || q.is(i-1, "GROUP") || q.is(i-1, "PARTITION")
	case "ORDER":
		return q.is(i+1, "BY")
	case "GROUP":
		return q.is(i-1, "WITHIN")
	case "WHERE":
		return in("FILTER")
	case "SEPARATOR":
		return in("GROUP_CONCAT")
	case "VALUES":
		return q.sign(i+1, "(") && f.clause == inSet
	case "DEFAULT":
		return f.clause == inValues || f.clause == inSet
	case "LEFT", "RIGHT":
		if q.sign(i+1, "(") {
			return true // left(a, 2)
		}
	case "JOIN", "ON", "USING":
		return false
	}
	return operandWords[upper] || f.kind != expression && (f.clause == inOn && joinWords[upper] || f.clause == inSelect && selectWords[upper])
}

// name reads a name in an expression.
func (q *query) name(i int) int {
	f, t := q.top(), q.toks[i]
	c := &cursor{toks: q.toks, i: i + 1}
	inFrame := f.kind == wholeQuery
	results := inFrame && (f.clause == inSelect || f.clause == inReturning)
	if t.kind == word && !c.at(0, ".") && !q.sign(i-1, ".") {
		switch upper := strings.ToUpper(t.text); upper {
		case "AS":
			if results {
				if isName(c.peek()) || c.peek().kind == text {
					q.output(f.scope, c.next())
					q.named = c.i
				}
				return c.i - i
			}
			if f.kind == expression && f.call != "" {
				if f.call == "CAST" || f.call == "TRY_CAST" {
					q.imply(c.peek())
					f.kind = skipped
				} else if isName(c.peek()) {
					return 2 // xmlforest(a AS b): a name that is given is never a field
				}
			}
			return 1
		case "COLLATE":
			return 1 + q.typeName(i+1)
		case "OVER":
			if isName(c.peek()) && q.endsExpression(i) {
				q.ended = i + 2
				return 2
			}
		case "NULLS":
			if c.see("FIRST") || c.see("LAST") {
				return 2
			}
		case "RESPECT", "IGNORE":
			if c.see("NULLS") && q.endsExpression(i) {
				q.ended = i + 2
				return 2
			}
		case "AT":
			if c.take("TIME", "ZONE") {
				q.imply(t)
				q.fresh = i + 3
				return 3
			}
		case "ROWS", "RANGE", "GROUPS":
			if f.kind == expression && (c.see("BETWEEN") || c.see("UNBOUNDED") || c.see("CURRENT") || c.ahead(1).is("PRECEDING")) {
				f.kind = skipped // the frame of a window, to its end
				return 1
			}
		case "USING":
			if f.kind == expression && isName(c.peek()) {
				return 2 // CONVERT(a USING utf8mb4), CHAR(77 USING utf8mb4)
			}
		case "INTERVAL":
			f.unit = true
		case "OR", "XOR":
			if f.kind == expression && f.clause == inWhere {
				q.beside(f)
			}
		case "COLUMNS":
			if f.kind == expression && q.endsExpression(i) {
				q.doubt(t) // JSON_TABLE(… COLUMNS (a INT PATH '$.a')): fields that are made here
				f.kind = skipped
				return 1
			}
		case "BOTH", "LEADING", "TRAILING":
			if f.kind == expression && f.call == "TRIM" && q.sign(i-1, "(") {
				q.fresh = i + 1
				return 1
			}
		case "VARIADIC":
			if f.kind == expression && (q.sign(i-1, "(") || q.sign(i-1, ",")) && isName(c.peek()) {
				q.fresh = i + 1
				return 1
			}
		case "SYMMETRIC", "ASYMMETRIC":
			if q.is(i-1, "BETWEEN") && q.r.dialect != SQLite {
				q.fresh = i + 1
				return 1
			}
		case "GROUPING":
			if c.see("SETS") {
				return 2
			}
		case "NFC", "NFD", "NFKC", "NFKD":
			if f.call == "NORMALIZE" && q.sign(i-1, ",") {
				return 1
			}
		case "U":
			// U&'\0041' and U&"\0041" are one word of PostgreSQL.
			if c.at(0, "&") && c.peek().start == t.end && (c.ahead(1).kind == text || c.ahead(1).kind == quoted) && c.ahead(1).start == c.peek().end &&
				q.r.dialect != SQLite && q.r.dialect != MySQL {
				if c.ahead(1).kind == quoted || q.r.dialect == "" {
					q.doubt(c.ahead(1))
				}
				return 3
			}
		}
		if f.call == "AGAINST" && f.kind == expression && (t.is("IN") || t.is("WITH")) {
			f.kind = skipped // IN BOOLEAN MODE
			return 1
		}
		if t.in(reservedWords) {
			q.imply(t)
			q.strange = q.strange || !q.atHome(i, strings.ToUpper(t.text))
			return 1
		}
		if (q.is(i-1, "IS") || q.is(i-1, "NOT") && q.is(i-2, "IS")) && q.r.dialect != SQLite {
			if q.r.dialect != "" || t.is("UNKNOWN") || t.is("DOCUMENT") {
				q.strange = q.strange || !t.is("UNKNOWN") && !t.is("DOCUMENT") && !t.is("NORMALIZED")
				return 1 // no field can stand here
			}
			q.strange = true // SQLite compares with IS
		}
	}
	if q.sign(i-1, ".") {
		q.imply(t)
		return 1 // (a).b: a field of a value
	}
	if q.endsExpression(i) {
		// Two operands in a row are a result and its name, or a word of the
		// language: INTERVAL ? DAY.
		next := c.peek()
		switch {
		case t.in(unitWords) && f.unit:
			f.unit = false
		case t.in(goesOn) && (next.kind == text || next.kind == number || next.kind == param || c.at(0, "(") || isName(next) && !next.in(afterSource) && !next.in(reservedWords) || t.is("SOUNDS")):
			if !c.at(0, "(") {
				q.fresh = i + 1
			}
		case results && q.named != i:
			q.output(f.scope, t)
			q.named = i + 1
		default:
			q.strange = true
			q.doubt(t)
		}
		return 1
	}
	for c.at(0, ".") && isName(c.ahead(1)) {
		c.i += 2
	}
	parts := q.toks[i:c.i]
	q.strange = q.strange || q.r.dialect == "" && c.peek().kind == text // a type, or a field and its name
	if c.at(0, ".") && c.at(1, "*") {
		q.refs = append(q.refs, queryRef{kind: starRef, scope: f.scope, how: "read", parts: parts, at: c.ahead(1)})
		return c.i + 2 - i
	}
	switch {
	case c.at(0, "("):
		q.imply(parts[len(parts)-1])
		return c.i - i // a function
	case c.at(0, "=") && c.at(1, ">") && f.kind == expression, c.at(0, ":=") && f.kind == expression:
		return c.i - i // the name of an argument
	case c.peek().kind == text && t.kind == word && q.typed(parts):
		q.imply(parts[len(parts)-1])
		q.fresh = c.i
		return c.i - i // date '2020-01-01'
	case f.kind == expression && unitFirst[f.call] && q.sign(i-1, "("):
		return c.i - i
	case f.kind == expression && q.sign(i-1, "(") && (f.call == "OVER" || f.call == "AS" && f.clause == inWindow):
		q.ended = 0
		if t.is("PARTITION") {
			q.fresh = c.i
		}
		return c.i - i // OVER (w ORDER BY a): another window, or a word of this one
	}
	ref := queryRef{kind: fieldRef, scope: f.scope, how: f.howOf(), parts: parts}
	ref.sorted = f.clause == inSort || f.clause == inHaving && q.r.dialect != Postgres
	ref.listed = f.clause == inSelect || f.clause == inReturning || f.clause == inOn && q.r.dialect != SQLite
	if ref.how == "filter" && f.clause == inWhere && !f.either && (inFrame || f.call == "" || f.call == "AND" || f.call == "WHERE") && q.looksUp(i, c) {
		ref.how = HowLookup
	}
	switch {
	case q.scopes[f.scope].united:
		ref.kind, ref.arms = resultRef, f.arms
	case inFrame && f.clause == inSet && f.left:
		ref.kind, ref.how = targetRef, "write"
		if len(parts) > 1 || f.verb == "UPDATE" && len(q.scopes[f.scope].sources) > 1 {
			ref.kind, ref.field = fieldRef, true // UPDATE a JOIN b SET b.x = 1
		}
	case f.kind == expression && f.clause == inSet && f.call == "VALUES":
		ref.kind = targetRef // MySQL: what was to be put into the field
	}
	if results && f.clause == inSelect && f.scope > 0 {
		q.lend(f.scope, q.r.fold(nameOf(q.r.dialect, parts[len(parts)-1])))
	}
	q.refs = append(q.refs, ref)
	return c.i - i
}

// typed reports whether a name with a text after it is the type of that text.
func (q *query) typed(parts []token) bool {
	switch q.r.dialect {
	case Postgres:
		return true // any type can be written so
	case SQLite:
		return false // date 'x' is a field and its name
	}
	return len(parts) == 1 && (parts[0].in(typeWords) || strings.HasPrefix(parts[0].text, "_"))
}

// looksUp reports whether the name at i, which ends at c, is compared by "="
// or IN with something, and is a side of it by itself.
func (q *query) looksUp(i int, c *cursor) bool {
	begins := q.is(i-1, "WHERE") || q.is(i-1, "AND") || q.sign(i-1, "(")
	if c.at(0, "=") || c.at(0, "==") || c.see("IN") {
		return begins
	}
	return (q.sign(i-1, "=") || q.sign(i-1, "==")) && (c.done() || c.see("AND") || c.at(0, ")") || c.peek().in(afterSource))
}

func (q *query) output(scope int, t token) {
	name := q.r.fold(nameOf(q.r.dialect, t))
	q.scopes[scope].outputs[name] = true
	q.lend(scope, name)
}

// imply writes down a word that PostgreSQL may call a result by, when nothing
// else does: that of its last function, of its type, "case".
func (q *query) imply(t token) {
	f := q.top()
	if f.clause != inSelect || f.scope <= 0 || q.r.dialect == SQLite || q.r.dialect == MySQL || !isName(t) {
		return
	}
	name := q.r.fold(nameOf(q.r.dialect, t))
	for _, name := range append([]string{name}, impliedNames[name]...) {
		q.scopes[f.scope].implied[name] = true
		q.lend(f.scope, name)
	}
}

// lend gives a name to the query in whose results this one stands: there it is
// the name of the result, SELECT (SELECT max(a) FROM b).
func (q *query) lend(scope int, name string) {
	if q.r.dialect == SQLite || q.r.dialect == MySQL {
		return
	}
	for n := 0; q.scopes[scope].lends > 0; n++ {
		if n == 8 {
			q.strange = true
			return
		}
		scope = q.scopes[scope].lends
		q.scopes[scope].implied[name] = true
	}
}

// answers is what the names of a statement turn out to mean.
type answers struct {
	q       *query
	uses    []Use
	hand    []Hand
	gone    []Use            // the fields no table has
	all     []int            // the tables of the statement
	inScope []map[int]seenAt // the tables of every scope
	owners  map[string][]int // the tables that have a field, by its folded name

	rowAsked, rowDoubt bool // see rowSure
}

// seenAt is the first two sources of a scope that are one table.
type seenAt struct{ first, second int }

// resolve says what every name written down means. It is false when that would
// take too long.
func (q *query) resolve() (uses, missing []Use, hand []Hand, ok bool) {
	a := &answers{q: q, owners: map[string][]int{}, inScope: make([]map[int]seenAt, len(q.scopes))}
	seen := map[int]bool{}
	for i, s := range q.scopes {
		a.inScope[i] = map[int]seenAt{}
		for n, src := range s.sources {
			if src.table < 0 {
				continue
			}
			if at, ok := a.inScope[i][src.table]; !ok {
				a.inScope[i][src.table] = seenAt{n, noSource}
			} else if at.second == noSource {
				a.inScope[i][src.table] = seenAt{at.first, n}
			}
			if !seen[src.table] {
				seen[src.table] = true
				a.all = append(a.all, src.table)
			}
		}
	}
	if len(a.all) > maxQueryTables {
		return nil, nil, nil, false
	}
	for _, ref := range q.refs {
		if a.answer(ref); q.work > maxQueryWork {
			return nil, nil, nil, false
		}
	}
	for _, u := range a.gone {
		// A field written without a table is given to the only one there is; of
		// several it cannot be told whose it was to be.
		if u.Table == "" && len(a.all) == 1 {
			u.Table = q.r.tables[a.all[0]].Name
		}
		if q.strange {
			a.hand = append(a.hand, Hand{Table: u.Table, Column: u.Column, Reason: HandUnsure, At: u.At})
		} else {
			missing = append(missing, u)
		}
	}
	if q.first != nil {
		a.hand = append(a.hand, unjudged(*q.first))
	}
	return a.uses, missing, a.hand, true
}

// spend takes n steps of the work there may be, and is false when there are
// not so many left.
func (a *answers) spend(n int) bool {
	a.q.work += n
	return a.q.work <= maxQueryWork
}

func (a *answers) use(table int, column, how string, t token) {
	a.uses = append(a.uses, Use{Table: a.q.r.tables[table].Name, Column: column, How: how, At: Place{Start: t.start, End: t.end}})
}

// lookAt says that a field may be meant and may be not.
func (a *answers) lookAt(tables []int, name string, t token) {
	const shown = 8
	for _, table := range tables[:min(len(tables), shown)] {
		column, _ := a.q.r.column(table, name)
		a.hand = append(a.hand, Hand{Table: a.q.r.tables[table].Name, Column: column, Reason: HandAmbiguous, At: Place{Start: t.start, End: t.end}})
	}
}

// lost says that no table has the field, unless something here is not known.
func (a *answers) lost(table string, t token) {
	if a.q.open {
		a.q.doubt(t)
		return
	}
	a.lose(table, t)
}

// lose is lost when only the table itself matters.
func (a *answers) lose(table string, t token) {
	if a.q.filled || hasHole(t.text) {
		a.q.doubt(t)
		return
	}
	a.gone = append(a.gone, Use{Table: table, Column: nameOf(a.q.r.dialect, t), At: Place{Start: t.start, End: t.end}})
}

// lostWord is lost for a name with nothing before it: it may be no name at all.
func (a *answers) lostWord(t token) {
	q := a.q
	switch {
	case t.kind == word && valueWords[q.r.dialect][strings.ToUpper(t.text)]:
		return
	case q.r.dialect == "" && (t.in(valueWords[Postgres]) || t.in(valueWords[MySQL])):
		q.strange = true
	case a.maybeText(t):
		if q.r.dialect == "" {
			q.doubt(t)
		}
		return
	case t.in(softWords), t.in(typeWords):
		q.strange = true
	}
	a.lost("", t)
}

// maybeText reports whether "x" may be a text here: MySQL reads it as one, and
// SQLite does when there is no such field.
func (a *answers) maybeText(t token) bool {
	return t.kind == quoted && t.text[0] == '"' && a.q.r.dialect != Postgres
}

func (a *answers) ownersOf(name string) []int {
	owners, ok := a.owners[name]
	if !ok {
		a.spend(len(a.all))
		for _, table := range a.all {
			if _, has := a.q.r.column(table, name); has {
				owners = append(owners, table)
			}
		}
		a.owners[name] = owners
	}
	return owners
}

// rowNames is the names every row has, although no table is made with them.
var rowNames = map[string]map[string]bool{
	SQLite:   {"rowid": true, "oid": true, "_rowid_": true},
	Postgres: {"ctid": true, "xmin": true, "xmax": true, "cmin": true, "cmax": true, "tableoid": true},
	MySQL:    {"_rowid": true},
}

// mayLackRowid reports whether a table of SQLite looks as one WITHOUT ROWID
// does: it has an index for its key, and no field of the key can be empty. The
// table itself does not say. All its fields are gone over, but only once.
func (r *queryReader) mayLackRowid(table int) bool {
	lacks, known := r.lacks[table]
	if known {
		return lacks
	}
	t := &r.tables[table]
	r.walked += len(t.Columns) + len(t.Indexes)
	if len(t.Key) > 0 && slices.ContainsFunc(t.Indexes, func(x Index) bool { return x.Implicit && slices.Equal(x.Columns, t.Key) }) {
		key := make(map[string]bool, len(t.Key))
		for _, name := range t.Key {
			key[name] = true
		}
		lacks = !slices.ContainsFunc(t.Columns, func(c Column) bool { return !c.NotNull && key[c.Name] })
	}
	r.lacks[table] = lacks
	return lacks
}

// ofRow reports whether every row has the name, in one of the dialects this
// may be.
func (a *answers) ofRow(name string) bool {
	if dialect := a.q.r.dialect; dialect != "" {
		return rowNames[dialect][name]
	}
	return rowNames[SQLite][name] || rowNames[Postgres][name] || rowNames[MySQL][name]
}

// rowSure reports whether a name of ofRow is there for certain: not when the
// dialect is not known, nor when a table may be WITHOUT ROWID. It is worked out
// once for a statement, and costs it the same whether the tables were looked at
// for another one or not.
func (a *answers) rowSure() bool {
	if !a.rowAsked {
		a.rowAsked = true
		a.rowDoubt = a.q.r.dialect == "" || a.q.r.dialect == SQLite && slices.ContainsFunc(a.all, func(table int) bool {
			t := &a.q.r.tables[table]
			return a.spend(1+len(t.Columns)+len(t.Indexes)) && a.q.r.mayLackRowid(table)
		})
	}
	return !a.rowDoubt
}

// found is what looking for a field from a scope outwards has come to.
type found struct {
	near    []int // the tables that have it in the first scope where one does
	unsure  bool  // a scope before that one may have it too
	beside  bool  // another source beside them may have it too: the query is then wrong
	several bool  // it is of one table that is there more than once
	result  bool  // a result is called by this name
	sources int   // how many the scopes that were looked at have
}

func (a *answers) nearest(ref queryRef, name string, owners []int) (f found) {
	ofRow := a.ofRow(name)
	for at := all(ref.scope); at.scope >= 0; {
		sc := &a.q.scopes[at.scope]
		if !a.spend(1 + len(owners)) {
			return f
		}
		for _, table := range owners {
			if i, ok := a.inScope[at.scope][table]; ok && i.first < at.sources && !slices.Contains(f.near, table) {
				f.near = append(f.near, table)
				if i.second < at.sources {
					joined := sc.shared[name] || sc.natural
					f.several = f.several || !joined
					f.beside = f.beside || joined && (sc.natural || len(sc.sources) > 2)
				}
			}
		}
		if len(f.near) > 0 && !sc.level {
			f.beside = f.beside || sc.openAt < at.sources
			return f
		}
		f.sources += min(len(sc.sources), at.sources)
		f.unsure = f.unsure || sc.openAt < at.sources || len(sc.sources) > 0 && ofRow
		if at.scope != ref.scope || !ref.listed || a.q.r.dialect == "" {
			f.result = f.result || sc.outputs[name]
		}
		at = sc.around
	}
	return f
}

func (a *answers) answer(ref queryRef) {
	q, r := a.q, a.q.r
	switch ref.kind {
	case tableRef:
		a.use(ref.table, "", ref.how, ref.parts[0])
		return
	case starRef:
		a.star(ref)
		return
	}
	last := ref.parts[len(ref.parts)-1]
	if hasHole(last.text) {
		q.doubt(last)
		return
	}
	name := r.fold(nameOf(r.dialect, last))
	switch ref.kind {
	case resultRef:
		if owners := a.ownersOf(name); len(owners) > 0 {
			a.lookAt(owners, name, last)
			return
		}
		if !a.spend(len(ref.arms)) {
			return
		}
		if !slices.ContainsFunc(ref.arms, func(arm int) bool { return q.scopes[arm].outputs[name] || q.scopes[arm].implied[name] }) {
			q.doubt(last)
		}
	case usingRef:
		sources := q.scopes[ref.scope].sources
		found, before, joined := false, false, false
		owners := a.ownersOf(name)
		if !a.spend(keptWork * len(owners)) {
			return
		}
		for _, table := range owners {
			if at, ok := a.inScope[ref.scope][table]; ok && at.first < ref.sees {
				column, _ := r.column(table, name)
				a.use(table, column, ref.how, last)
				found = true
				before = before || at.first < ref.sees-1
				joined = joined || sources[ref.sees-1].table == table
			}
		}
		if !found && q.scopes[ref.scope].openAt == noSource {
			a.lost("", last)
		} else if !before || !joined {
			q.doubt(last) // both sides of the join have to have it
		}
	case targetRef:
		if len(q.scopes[ref.scope].sources) == 0 || q.scopes[ref.scope].sources[0].table < 0 {
			q.doubt(last)
			return
		}
		table := q.scopes[ref.scope].sources[0].table
		column, ok := r.column(table, name)
		switch {
		case ok:
			a.use(table, column, ref.how, last)
		case a.ofRow(name):
			if !a.rowSure() {
				q.doubt(last)
			}
		case r.open(table), a.maybeText(last) && r.dialect != SQLite:
			q.doubt(last)
		default:
			// What else the statement reads from does not matter to this one.
			a.lose(r.tables[table].Name, last)
		}
	case fieldRef:
		if len(ref.parts) > 1 {
			a.qualified(ref, name, last)
		} else {
			a.plain(ref, name, last)
		}
	}
}

// of takes a field of a source that is known by name; table is -1 for one the
// schema does not have. PostgreSQL reads u.f as f(u) when there is no field f
// and a function of that name takes the row: such a one is called missing, for
// what functions there are is not known here.
func (a *answers) of(table int, name, how string, t token) {
	if table < 0 {
		a.q.doubt(t)
		return
	}
	if column, ok := a.q.r.column(table, name); ok {
		a.use(table, column, how, t)
	} else if a.ofRow(name) {
		if !a.rowSure() {
			a.q.doubt(t)
		}
	} else {
		a.lost(a.q.r.tables[table].Name, t)
	}
}

// source finds a source by the name it goes by, from a scope outwards. twice is
// true when the name is given to more than one.
func (a *answers) source(scope int, alias string) (table int, twice, ok bool) {
	for at := all(scope); at.scope >= 0 && a.spend(1); at = a.q.scopes[at.scope].around {
		sc := &a.q.scopes[at.scope]
		if i, found := sc.byAlias[alias]; found && i < at.sources {
			return sc.sources[i].table, sc.twice[alias], true
		}
	}
	return -1, false, false
}

// elsewhere reports whether the table that goes by the alias does not have the
// field, and another one further out that goes by it too may: SQLite then takes
// that one.
func (a *answers) elsewhere(scope int, alias, name string, table int) bool {
	if table < 0 {
		return false
	}
	if _, has := a.q.r.column(table, name); has {
		return false
	}
	for at := all(scope); at.scope >= 0 && a.spend(1); at = a.q.scopes[at.scope].around {
		sc := &a.q.scopes[at.scope]
		if i, found := sc.byAlias[alias]; found && i < at.sources {
			other := sc.sources[i].table
			if other < 0 {
				return true
			}
			if _, has := a.q.r.column(other, name); has {
				return true
			}
		}
	}
	return false
}

func (a *answers) qualified(ref queryRef, name string, last token) {
	before := ref.parts[len(ref.parts)-3] // the "." is between them
	alias := a.q.r.fold(nameOf(a.q.r.dialect, before))
	if table, twice, ok := a.source(ref.scope, alias); ok {
		if twice {
			a.q.doubt(last)
		}
		if a.elsewhere(ref.scope, alias, name, table) {
			a.q.doubt(last)
			return
		}
		a.of(table, name, ref.how, last)
		return
	}
	if before.is("NEW") || before.is("OLD") || before.is("EXCLUDED") || hasHole(before.text) {
		a.q.doubt(last)
		return
	}
	if owners := a.ownersOf(alias); len(owners) > 0 {
		a.lookAt(owners, alias, before) // a.b may be the part b of the value a
		return
	}
	if owners := a.ownersOf(name); len(owners) > 0 {
		a.lookAt(owners, name, last)
		return
	}
	a.lost("", last)
}

// plain finds whose field a name without a table is.
func (a *answers) plain(ref queryRef, name string, last token) {
	q, dialect := a.q, a.q.r.dialect
	owners := a.ownersOf(name)
	f := a.nearest(ref, name, owners)
	// ORDER BY total, of SELECT sum(x) AS total: a field of that name may be
	// meant as well, and the databases do not agree when. PostgreSQL knows the
	// names of results nowhere else, and names them itself: ORDER BY sum.
	sc := &q.scopes[ref.scope]
	own := ref.sorted && (sc.outputs[name] || sc.implied[name])
	named := own || f.result && dialect != Postgres
	switch {
	case len(f.near) == 1 && !f.unsure && !named && !f.several && !(a.maybeText(last) && dialect != SQLite):
		column, _ := q.r.column(f.near[0], name)
		a.use(f.near[0], column, ref.how, last)
		if f.beside {
			q.doubt(last)
		}
	case len(f.near) > 0:
		a.lookAt(f.near, name, last)
	case named && !f.unsure:
		// SQLite knows them in WHERE too, but only those of the query itself,
		// and in ON not every time.
		switch {
		case own && (dialect != "" || sc.outputs[name]):
		case dialect == "":
			q.strange = true
			q.doubt(last)
		case !(dialect == SQLite && sc.outputs[name] && !ref.listed && ref.how != "join"):
			q.doubt(last)
		}
	case len(owners) > 0:
		a.lookAt(owners, name, last)
	case f.result:
		q.strange = q.strange || dialect == ""
		q.doubt(last)
	default:
		if table, _, ok := a.source(ref.scope, name); ok && dialect != SQLite && dialect != MySQL {
			if table >= 0 { // PostgreSQL: the whole row, row_to_json(u)
				a.use(table, "*", "read", last)
			}
			if dialect == "" {
				q.strange = true
				q.doubt(last)
			}
			return
		}
		if a.ofRow(name) && f.sources > 0 {
			if !a.rowSure() || f.sources > 1 || q.open {
				q.doubt(last)
			}
			q.strange = q.strange || dialect == ""
			return
		}
		if ref.field {
			a.lost("", last)
			return
		}
		a.lostWord(last)
	}
}

// star is all the fields: of one source, of all of them, or of the table a row
// is put into without saying which.
func (a *answers) star(ref queryRef) {
	q := a.q
	switch {
	case ref.how == "join":
		a.use(ref.table, "*", ref.how, ref.at)
	case len(ref.parts) > 0:
		alias := q.r.fold(nameOf(q.r.dialect, ref.parts[len(ref.parts)-1]))
		table, twice, _ := a.source(ref.scope, alias)
		if table >= 0 {
			a.use(table, "*", ref.how, ref.at)
		}
		// Of the table of a query around this one, SQLite does not take it.
		if _, here := q.scopes[ref.scope].byAlias[alias]; !here || twice {
			q.doubt(ref.at)
		}
	default:
		if !a.spend(keptWork * len(q.scopes[ref.scope].sources)) {
			return
		}
		if len(q.scopes[ref.scope].twice) > 0 {
			q.doubt(ref.at)
		}
		for _, s := range q.scopes[ref.scope].sources {
			if s.table >= 0 {
				a.use(s.table, "*", ref.how, ref.at)
			}
		}
	}
}
