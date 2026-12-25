package dbschema

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// The words a statement of SQL begins with, as far as it matters to a schema.
var sqlStarts = wordSet(`SELECT INSERT UPDATE DELETE REPLACE MERGE WITH VALUES CREATE ALTER DROP RENAME TRUNCATE
	PRAGMA COMMENT DO BEGIN START SET EXPLAIN COPY ANALYZE GRANT REVOKE ATTACH`)

// blank reports whether a text is white space and comments.
func blank(s string) bool {
	if strings.TrimSpace(s) == "" {
		return true
	}
	if t := strings.TrimSpace(s); !strings.HasPrefix(t, "--") && !strings.HasPrefix(t, "/*") {
		return false
	}
	toks, ok := lex(s)
	return ok && !slices.ContainsFunc(toks, func(t token) bool { return t.kind != comment || executable(t) })
}

// asks reports whether the first statement is one that more can be put to: a
// JOIN, a condition. One that makes or changes a table is what it is, wherever
// its text goes.
func asks(toks []token) bool {
	for _, t := range toks {
		if t.kind == comment || t.text == hole || t.text == ";" || t.is("EXPLAIN") {
			continue
		}
		return t.is("SELECT") || t.is("WITH") || t.is("INSERT") || t.is("REPLACE") || t.is("UPDATE") || t.is("DELETE") || t.is("MERGE") || t.is("VALUES")
	}
	return false
}

// beginsSQL is the first look at a string: whether its first word begins a
// statement. Comments before it are passed.
func beginsSQL(s string) bool {
	for {
		s = strings.TrimLeft(s, " \t\r\n;\ufeff")
		var end string
		switch {
		case strings.HasPrefix(s, "--"):
			end = "\n"
		case strings.HasPrefix(s, "/*"):
			end = "*/"
		default:
			n := 0
			for n < len(s) && n < 10 && (s[n]|0x20 >= 'a' && s[n]|0x20 <= 'z') {
				n++
			}
			return n > 0 && sqlStarts[strings.ToUpper(s[:n])]
		}
		_, rest, ok := strings.Cut(s, end)
		if !ok {
			return false
		}
		s = rest
	}
}

// A verb of fmt, as it is seen in a text that may be no format at all, and a
// name in braces that a template or a Replace will fill in.
var (
	verbInText = regexp.MustCompile(`^%[-+# 0-9.*\[\]]*[sdvqwtxT]`)
	inBraces   = regexp.MustCompile(`^\{\{?[^{}\n]{1,200}\}\}?`)
)

// gaps finds what is filled in later in a text that does not say so itself: a
// constant that some Sprintf takes, a template. In a string of SQL it is a
// value, '%d' or '%s', and changes nothing.
func gaps(sql string) [][2]int {
	if !strings.ContainsAny(sql, "%{") {
		return nil
	}
	toks, _ := lex(sql)
	var out [][2]int
	done := 0
	add := func(from int, m []int) {
		if m != nil {
			out = append(out, [2]int{from, from + m[1]})
			done = from + m[1]
		}
	}
	for _, t := range toks {
		if t.start < done {
			continue
		}
		switch {
		case t.kind == punct && t.text == "%":
			m := verbInText.FindStringIndex(sql[t.start:])
			if m != nil {
				if next, _ := utf8.DecodeRuneInString(sql[t.start+m[1]:]); t.start+m[1] < len(sql) && (isLetter(next) || isDigit(next)) {
					continue // a % size
				}
			}
			add(t.start, m)
		case t.kind == punct && t.text == "{":
			add(t.start, inBraces.FindStringIndex(sql[t.start:]))
		case t.kind == quoted:
			for i := t.start + 1; i < t.end-1; i++ {
				if i < done {
					continue
				}
				switch sql[i] {
				case '%':
					add(i, verbInText.FindStringIndex(sql[i:t.end-1]))
				case '{':
					add(i, inBraces.FindStringIndex(sql[i:t.end-1]))
				}
			}
		}
	}
	return out
}

// Words of English that stand in a sentence and name nothing in SQL.
var english = wordSet(`THE AN YOUR THIS THAT THESE THOSE THEM THEIR ITS YOU WE PLEASE CANNOT MUST SHOULD BECAUSE
	ARE WAS WERE WILL WOULD`)

// likeSQL tells SQL from a sentence that begins with the same word. It looks
// at how the statement is built, not at whether it is right. whole is false
// when parts of the text are missing.
func likeSQL(toks []token, whole bool) bool {
	n := 0
	for _, stmt := range split(toks) {
		if stmt = code("", stmt); len(stmt) == 0 {
			continue
		}
		if n++; n > 8 {
			return false
		}
		if statementLikeSQL(stmt, whole) {
			return true
		}
		// BEGIN; CREATE TABLE …
		if first := stmt[0]; !first.is("BEGIN") && !first.is("START") && !first.is("SET") {
			return false
		}
	}
	return false
}

// inSentence reports whether the word at i goes on with another one, or begins
// or ends what is said about a table. A field called so has signs or words of
// the language on both sides.
func inSentence(toks []token, i int) bool {
	of := func(n int) (token, bool) {
		if n < 0 || n >= len(toks) {
			return token{}, false
		}
		return toks[n], true
	}
	before, some := of(i - 1)
	after, more := of(i + 1)
	if some && before.text == "." || more && after.text == "." {
		return false
	}
	speaks := func(t token) bool {
		return t.kind == word && !t.in(queryWords) && !t.in(betweenWords) && !hasHole(t.text)
	}
	return more && speaks(after) || some && i > 1 && speaks(before) || before.is("FROM") || before.is("INTO") || before.is("UPDATE") || before.is("TABLE") || before.is("JOIN")
}

func statementLikeSQL(toks []token, whole bool) bool {
	for len(toks) > 0 && toks[0].text == hole {
		toks = toks[1:] // "%s SELECT …"
	}
	if len(toks) == 0 {
		return false
	}
	for i, t := range toks {
		if t.in(english) && inSentence(toks, i) {
			return false
		}
	}
	c := &cursor{toks: toks}
	verb := c.next()
	loud := verb.text == strings.ToUpper(verb.text)
	name := func() bool { return passName(c) }
	switch strings.ToUpper(verb.text) {
	case "SELECT":
		return selectLikeSQL(c, loud, whole)
	case "WITH":
		c.take("RECURSIVE")
		if !name() {
			return false
		}
		c.group()
		return c.take("AS") && (c.at(0, "(") || c.see("MATERIALIZED") || c.see("NOT", "MATERIALIZED") || hasHole(c.peek().text)) || !whole && loud
	case "INSERT", "REPLACE":
		if c.take("OR") {
			c.next()
		}
		for c.take("IGNORE") || c.take("LOW_PRIORITY") || c.take("DELAYED") || c.take("HIGH_PRIORITY") {
		}
		if !c.take("INTO") || !name() {
			return false
		}
		if c.take("AS") {
			c.next()
		}
		return c.done() && !whole || c.at(0, "(") || hasHole(c.peek().text) ||
			c.see("VALUES") || c.see("VALUE") || c.see("SELECT") || c.see("DEFAULT", "VALUES") || c.see("SET") || c.see("WITH")
	case "UPDATE":
		if c.take("OR") {
			c.next()
		}
		c.take("ONLY")
		if !name() {
			return false
		}
		for !c.done() && !c.take("SET") {
			if c.peek().text == ";" {
				return false
			}
			c.pass()
		}
		set := c.toks[c.i-1].is("SET")
		if c.done() {
			return !whole && (set || hasHole(textOf(toks[1:])))
		}
		if c.at(0, "(") {
			return true
		}
		return hasHole(c.peek().text) || name() && (c.at(0, "=") || c.at(0, "[") || !whole && (c.done() || hasHole(c.peek().text)))
	case "DELETE":
		if !c.take("FROM") {
			// MySQL: DELETE a FROM a JOIN b
			return name() && c.take("FROM") && name() && (c.see("JOIN") || c.see("INNER") || c.see("LEFT") || c.see("AS") || c.see("USING"))
		}
		c.take("ONLY")
		if !name() {
			return false
		}
		if !c.take("AS") && isName(c.peek()) && !c.peek().in(queryWords) {
			c.next() // its other name
		} else if c.toks[c.i-1].is("AS") {
			c.next()
		}
		return c.done() || c.peek().text == ";" || hasHole(c.peek().text) || c.peek().in(queryWords)
	case "MERGE":
		return c.take("INTO") && name() && (c.see("USING") || c.see("AS") || !whole)
	case "VALUES":
		return c.at(0, "(")
	case "CREATE":
		return createLikeSQL(c, loud, whole)
	case "ALTER":
		if !c.take("TABLE") {
			return loud && len(toks) > 3 && c.peek().in(harmlessThings)
		}
		c.take("IF", "EXISTS")
		c.take("ONLY")
		if !name() {
			return false
		}
		return hasHole(c.peek().text) || c.done() && !whole || c.peek().in(alterWords)
	case "DROP":
		thing := c.next()
		if !thing.is("TABLE") && !thing.is("INDEX") && !thing.is("VIEW") && !thing.is("TRIGGER") {
			return loud && thing.in(harmlessThings) && !c.done()
		}
		c.take("CONCURRENTLY")
		c.take("IF", "EXISTS")
		for {
			if !name() {
				return false
			}
			if !c.sign(",") {
				break
			}
		}
		return c.done() || c.peek().text == ";" || c.see("CASCADE") || c.see("RESTRICT") || c.see("ON") || hasHole(c.peek().text)
	case "RENAME":
		return c.take("TABLE") && name() && c.take("TO")
	case "TRUNCATE":
		return (c.take("TABLE") || loud) && name() && (c.done() || c.at(0, ",") || c.see("CASCADE") || c.see("RESTART") || c.see("RESTRICT"))
	case "PRAGMA":
		if !name() {
			return false
		}
		return c.done() || c.at(0, "=") || c.at(0, "(") || hasHole(c.peek().text)
	case "COMMENT":
		return c.take("ON") && loud && slices.ContainsFunc(toks, func(t token) bool { return t.is("IS") })
	case "DO":
		return c.peek().kind == text || c.see("LANGUAGE")
	case "SET":
		c.take("LOCAL")
		c.take("SESSION")
		return name() && loud && (c.at(0, "=") || c.see("TO"))
	case "EXPLAIN", "ANALYZE":
		for c.take("QUERY") || c.take("PLAN") || c.take("ANALYZE") || c.take("VERBOSE") {
		}
		c.group()
		// Not by itself again: EXPLAIN EXPLAIN … would go as deep as it is long.
		if rest := c.rest(); len(rest) > 0 && !rest[0].is("EXPLAIN") {
			return statementLikeSQL(rest, whole)
		}
		return false
	case "COPY":
		if !name() {
			return false
		}
		c.group()
		return c.take("FROM") || c.take("TO")
	case "GRANT", "REVOKE":
		return loud && slices.ContainsFunc(toks, func(t token) bool { return t.is("ON") }) && len(toks) > 4
	case "ATTACH":
		return loud && len(toks) > 2 && slices.ContainsFunc(toks, func(t token) bool { return t.is("AS") })
	}
	return false
}

// Words that go on with a query after the name of a table.
var queryWords = wordSet(`WHERE JOIN INNER LEFT RIGHT FULL CROSS NATURAL OUTER ON USING GROUP ORDER HAVING LIMIT OFFSET
	FETCH FOR UNION EXCEPT INTERSECT RETURNING WINDOW INDEXED NOT AS SET PARTITION TABLESAMPLE FORCE USE IGNORE STRAIGHT_JOIN
	LATERAL INTO PROCEDURE LOCK SELECT VALUES FROM QUALIFY`)

var alterWords = wordSet(`ADD DROP RENAME ALTER MODIFY CHANGE SET OWNER ENABLE DISABLE VALIDATE ATTACH DETACH ENGINE
	AUTO_INCREMENT CONVERT INHERIT NO REPLICA CLUSTER RESET COMMENT ORDER FORCE DEFAULT CHARACTER`)

// Words no table can be called by without quotes, and a sentence often has there.
var noNames = wordSet(`IS NOT AND OR NULL IN LIKE BETWEEN EXISTS TO CASE THEN ELSE ALL DISTINCT`)

// passName passes a name, with its schema before it.
func passName(c *cursor) bool {
	if t := c.peek(); !isName(t) && (t.kind != text || t.text[0] != '\'') || t.in(queryWords) || t.in(noNames) {
		return false
	}
	c.next()
	for c.at(0, ".") && isName(c.ahead(1)) {
		c.i += 2
	}
	return true
}

func createLikeSQL(c *cursor, loud, whole bool) bool {
	c.take("OR", "REPLACE")
	for c.peek().in(tableKinds) || c.see("TEMP") || c.see("TEMPORARY") || c.see("MATERIALIZED") || c.see("RECURSIVE") {
		c.next()
	}
	thing := c.next()
	c.take("CONCURRENTLY")
	c.take("IF", "NOT", "EXISTS")
	switch {
	case thing.is("TABLE"):
		return passName(c) && (c.at(0, "(") || c.see("AS") || c.see("USING") || c.see("LIKE") || c.see("PARTITION") || c.see("OF") ||
			hasHole(c.peek().text) || !whole && c.done())
	case thing.is("INDEX"):
		if !c.see("ON") && !passName(c) {
			return false
		}
		if c.take("USING") {
			c.next()
		}
		return c.take("ON") && (c.take("ONLY") || true) && passName(c) && (c.at(0, "(") || c.see("USING") || !whole) || !whole && hasHole(c.peek().text)
	case thing.is("VIEW"):
		if !passName(c) {
			return false
		}
		c.group()
		return c.see("AS") || c.see("WITH") || !whole
	case thing.is("TRIGGER"):
		return slices.ContainsFunc(c.toks, func(t token) bool { return t.is("ON") }) && len(c.toks) > 6
	}
	return loud && !c.done() && thing.in(harmlessThings)
}

// Words that stand between names in an expression or a clause.
var betweenWords = wordSet(`AS CASE WHEN THEN ELSE END AND OR NOT NULL IS IN LIKE ILIKE GLOB BETWEEN EXISTS DISTINCT ALL ANY
	SOME FILTER OVER BY ASC DESC COLLATE NULLS FIRST LAST ESCAPE ROWS RANGE PRECEDING FOLLOWING UNBOUNDED CURRENT ROW
	INTERVAL AT TIME ZONE ONLY WITH TIES NEXT UPDATE SHARE OF SKIP LOCKED NOWAIT TRUE FALSE REGEXP MATCH SEPARATOR RECURSIVE`)

// selectLikeSQL looks at what stands after SELECT. No query puts three names
// in a row; a sentence soon does.
func selectLikeSQL(c *cursor, loud, whole bool) bool {
	first := c.peek()
	run, depth, from, sign := 0, 0, -1, false
	for i := c.i; i < len(c.toks); i++ {
		t := c.toks[i]
		switch {
		case t.text == hole:
			run = 0 // whatever it is, no name in a row with those before it
		case t.in(queryWords), t.in(betweenWords):
			run = 0
			if t.is("FROM") && depth == 0 && from < 0 {
				from = i
			}
		case isName(t):
			if run++; run > 2 && !strings.EqualFold(c.toks[i-1].text, "precision") {
				return false
			}
		default:
			run, sign = 0, true
			if t.kind == punct && t.text == "(" {
				depth++
			} else if t.kind == punct && t.text == ")" {
				depth--
			}
		}
	}
	if from >= 0 {
		if from == c.i {
			return false
		}
		c.i = from + 1
		_ = c.take("LATERAL") || c.take("ONLY")
		return c.at(0, "(") || passName(c) || c.done() && !whole
	}
	if !whole {
		return loud
	}
	switch first.kind {
	case number, param, text:
		return true
	case punct:
		return first.text == "(" || first.text == "*" && !c.done()
	}
	// SELECT changes(), SELECT EXISTS (…), SELECT CURRENT_TIMESTAMP; not "SELECT, then press Enter".
	return c.at(1, "(") && sign || c.see("CASE") || c.see("EXISTS") || loud && c.see("NOT", "EXISTS")
}

// The types a field can be defined with, in the dialects that are read.
var typeWords = wordSet(`INT INTEGER TINYINT SMALLINT MEDIUMINT BIGINT INT2 INT4 INT8 SERIAL BIGSERIAL SMALLSERIAL
	TEXT TINYTEXT MEDIUMTEXT LONGTEXT CHAR CHARACTER VARCHAR NVARCHAR NCHAR CLOB CITEXT BLOB TINYBLOB MEDIUMBLOB LONGBLOB
	BYTEA BINARY VARBINARY REAL DOUBLE FLOAT FLOAT4 FLOAT8 NUMERIC DECIMAL DEC MONEY BOOL BOOLEAN BIT DATE DATETIME TIME
	TIMESTAMP TIMESTAMPTZ TIMETZ INTERVAL YEAR JSON JSONB UUID XML INET CIDR ENUM ANY VECTOR`)

// definesColumn reports whether a text can stand after the name of a field.
func definesColumn(def string) bool {
	toks, ok := lex(def)
	if !ok || len(toks) == 0 || !toks[0].in(typeWords) || hasHole(def) {
		return false
	}
	return len(toks) == 1 || toks[1].in(columnWords) || toks[1].in(typeWords) || toks[1].is("PRECISION") || toks[1].is("VARYING") ||
		toks[1].is("UNSIGNED") || toks[1].is("WITH") || toks[1].is("WITHOUT") || toks[1].text == "(" || toks[1].text == "["
}
