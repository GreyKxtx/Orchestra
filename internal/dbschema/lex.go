package dbschema

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type tokenKind int

const (
	word    tokenKind = iota // a keyword or a name without quotes
	quoted                   // "x", `x`, [x]: a name, or a text where MySQL and SQLite take one
	text                     // 'x', E'x', $$x$$, and what is passed over whole, see lexer.delimited
	number                   // 1.5
	punct                    // one sign, or one operator of several
	param                    // $1, ?, :a, @a
	comment                  // -- x, /* x */, # x, a command of psql, the rows of COPY
)

// token is a piece of SQL: sql[start:end] is its text, quotes included.
type token struct {
	kind       tokenKind
	text       string
	start, end int
}

// is reports whether the token is this keyword. A quoted name is never one.
func (t token) is(keyword string) bool {
	return t.kind == word && strings.EqualFold(t.text, keyword)
}

// lex cuts SQL of any dialect into tokens; between two of them there is only
// white space. ok is false when a string or a comment is not closed: the last
// token is then the rest of the text.
//
// The dialect is not known yet, so where they disagree the text decides. A
// backslash in a string is a letter in the standard and an escape in MySQL;
// the reading that closes every string and leaves no backslash outside is taken.
func lex(sql string) (toks []token, ok bool) {
	standard := lexer{sql: sql}
	standard.run()
	if !standard.unclosed && !standard.stray {
		return standard.toks, true
	}
	escaped := lexer{sql: sql, escapes: true}
	escaped.run()
	if !escaped.unclosed && !escaped.stray || standard.unclosed && !escaped.unclosed {
		return escaped.toks, true
	}
	return standard.toks, !standard.unclosed
}

type lexer struct {
	sql      string
	pos      int
	toks     []token
	escapes  bool // a backslash in a string escapes
	unclosed bool
	stray    bool // a backslash stands outside of a string
	first    int  // the first token of the statement being read
}

func (l *lexer) run() {
	for l.pos < len(l.sql) {
		r, size := utf8.DecodeRuneInString(l.sql[l.pos:])
		if unicode.IsSpace(r) || r == '\ufeff' {
			l.pos += size
			continue
		}
		start := l.pos
		kind := l.next(r)
		l.toks = append(l.toks, token{kind, l.sql[start:l.pos], start, l.pos})
		if kind == punct && l.sql[start:l.pos] == ";" {
			l.rows()
			l.first = len(l.toks)
		}
	}
}

// next moves pos past the token that begins there and says what it is.
func (l *lexer) next(r rune) tokenKind {
	rest := l.sql[l.pos:]
	switch {
	case strings.HasPrefix(rest, "--"):
		l.line()
		return comment
	case strings.HasPrefix(rest, "/*"):
		l.block()
		return comment
	case r == '#' && !hasAnyPrefix(rest, "#>", "#-", "#=") && (l.atLineStart() || !strings.HasPrefix(rest, "##")):
		// The others are operators of PostgreSQL.
		l.line()
		return comment
	case r == '\\':
		if l.atLineStart() && len(rest) > 1 && isLetter(rune(rest[1])) {
			l.line()
			return comment
		}
		l.stray = true
	case r == '\'':
		l.quote(1, '\'', l.escapes)
		return text
	case len(rest) > 1 && rest[1] == '\'' && strings.ContainsRune("eExXbBnN", r):
		l.quote(2, '\'', l.escapes || r == 'e' || r == 'E')
		return text
	case r == '"':
		l.quote(1, '"', l.escapes)
		return quoted
	case r == '`':
		l.quote(1, '`', false)
		return quoted
	case r == '[' && l.opensName(rest):
		l.pos += strings.IndexByte(rest, ']') + 1
		return quoted
	case r == '$':
		return l.dollar(rest)
	case r == '?':
		l.pos++
		l.digits()
		return param
	case (r == ':' || r == '@') && len(rest) > 1:
		n := 1
		if strings.HasPrefix(rest, "@@") {
			n = 2
		}
		if next, _ := utf8.DecodeRuneInString(rest[n:]); isLetter(next) && rest[n:] != "" {
			l.pos += n
			l.word()
			return param
		}
	case isDigit(r), r == '.' && len(rest) > 1 && isDigit(rune(rest[1])):
		return l.number()
	case isLetter(r):
		if l.atLineStart() && l.delimited(rest) {
			return text
		}
		l.word()
		return word
	}
	for _, op := range []string{"->>", "::", ":=", "||", "->", "<=", ">=", "<>", "!=", "=="} {
		if strings.HasPrefix(rest, op) {
			l.pos += len(op)
			return punct
		}
	}
	l.pos += utf8.RuneLen(r)
	return punct
}

func (l *lexer) line() {
	if n := strings.IndexByte(l.sql[l.pos:], '\n'); n >= 0 {
		l.pos += n
	} else {
		l.pos = len(l.sql)
	}
	for l.sql[l.pos-1] == '\r' {
		l.pos--
	}
}

// block passes a /* comment */. PostgreSQL's nest and the others' do not: one
// that never closes as a nest is closed by its first end.
func (l *lexer) block() {
	depth, first := 1, -1
	for i := l.pos + 2; i+1 < len(l.sql); i++ {
		switch l.sql[i : i+2] {
		case "/*":
			depth++
			i++
		case "*/":
			depth--
			i++
			if first < 0 {
				first = i + 1
			}
			if depth == 0 {
				l.pos = i + 1
				return
			}
		}
	}
	if first < 0 {
		l.toTheEnd()
		return
	}
	l.pos = first
}

// quote passes a quoted piece whose first letter inside is skip bytes on. A
// quote inside is written twice, or after a backslash where that escapes.
func (l *lexer) quote(skip int, q byte, escapes bool) {
	for i := l.pos + skip; i < len(l.sql); i++ {
		switch {
		case l.sql[i] == '\\' && escapes:
			i++
		case l.sql[i] == q:
			if i+1 < len(l.sql) && l.sql[i+1] == q {
				i++
				continue
			}
			l.pos = i + 1
			return
		}
	}
	l.toTheEnd()
}

// opensName tells [a name] of SQLite from the brackets of an array: those
// stand right after what they belong to, or hold nothing, a number or a text.
func (l *lexer) opensName(rest string) bool {
	end := strings.IndexAny(rest, "]\n")
	if end < 2 || rest[end] != ']' || isDigit(rune(rest[1])) || strings.ContainsRune("'\"$?:", rune(rest[1])) {
		return false
	}
	if len(l.toks) == 0 {
		return true
	}
	last := l.toks[len(l.toks)-1]
	return last.end != l.pos || last.kind == comment || last.kind == punct && last.text != "]" && last.text != ")"
}

// dollar passes $1, $name and a $tag$ text $tag$.
func (l *lexer) dollar(rest string) tokenKind {
	n := 1
	for n < len(rest) {
		r, size := utf8.DecodeRuneInString(rest[n:])
		if r == '$' || !isLetter(r) && !isDigit(r) {
			break
		}
		n += size
	}
	if n < len(rest) && rest[n] == '$' && (n == 1 || !isDigit(rune(rest[1]))) {
		tag := rest[:n+1]
		if end := strings.Index(rest[len(tag):], tag); end >= 0 {
			l.pos += end + 2*len(tag)
		} else {
			l.toTheEnd()
		}
		return text
	}
	l.pos += n
	if n == 1 {
		return punct
	}
	return param
}

func (l *lexer) number() tokenKind {
	start := l.pos
	if hasAnyPrefix(l.sql[l.pos:], "0x", "0X") {
		l.word()
		return number
	}
	l.digits()
	if l.pos < len(l.sql) && l.sql[l.pos] == '.' {
		l.pos++
		l.digits()
	}
	if e := l.sql[l.pos:]; len(e) > 1 && (e[0] == 'e' || e[0] == 'E') {
		n := 1
		if e[1] == '+' || e[1] == '-' {
			n = 2
		}
		if len(e) > n && isDigit(rune(e[n])) {
			l.pos += n
			l.digits()
		}
	}
	// MySQL lets a name begin with a digit: 2fa_codes.
	if r, _ := utf8.DecodeRuneInString(l.sql[l.pos:]); l.pos < len(l.sql) && isLetter(r) && !strings.Contains(l.sql[start:l.pos], ".") {
		l.word()
		return word
	}
	return number
}

func (l *lexer) digits() {
	for l.pos < len(l.sql) && isDigit(rune(l.sql[l.pos])) {
		l.pos++
	}
}

func (l *lexer) word() {
	for l.pos < len(l.sql) {
		r, size := utf8.DecodeRuneInString(l.sql[l.pos:])
		if !isLetter(r) && !isDigit(r) && r != '$' {
			return
		}
		l.pos += size
	}
}

// delimited passes what stands between "DELIMITER $$" and "DELIMITER ;", the
// way MySQL's client is told where a routine ends. It becomes one text up to
// the last ";", which then ends the statement as any other does.
func (l *lexer) delimited(rest string) bool {
	line, _, _ := strings.Cut(rest, "\n")
	f := strings.Fields(line)
	if len(f) != 2 || !strings.EqualFold(f[0], "DELIMITER") || f[1] == ";" {
		return false
	}
	for i := len(line); i < len(rest); {
		i++ // the end of the line before
		line, _, _ := strings.Cut(rest[i:], "\n")
		f := strings.Fields(line)
		if len(f) == 2 && strings.EqualFold(f[0], "DELIMITER") && f[1] == ";" {
			l.pos += i + strings.IndexByte(line, ';')
			return true
		}
		i += len(line)
	}
	l.pos = len(l.sql)
	return true
}

// rows passes the rows that follow COPY … FROM stdin in a dump: they are not
// SQL, and a quote in them opens nothing.
func (l *lexer) rows() {
	copies, stdin, begun := false, false, false
	for _, t := range l.toks[l.first:] {
		if t.kind == comment {
			continue
		}
		copies = copies || !begun && t.is("COPY")
		stdin = stdin || t.is("STDIN")
		begun = true
	}
	if !copies || !stdin {
		return
	}
	start := l.pos
	if n := strings.Index(l.sql[l.pos:], "\n\\."); n >= 0 {
		l.pos += n + len("\n\\.")
	} else {
		l.toTheEnd()
	}
	if start < l.pos {
		l.toks = append(l.toks, token{comment, l.sql[start:l.pos], start, l.pos})
	}
}

func (l *lexer) toTheEnd() {
	l.pos = len(l.sql)
	l.unclosed = true
}

// atLineStart reports whether nothing but white space stands before pos in its line.
func (l *lexer) atLineStart() bool {
	if len(l.toks) == 0 {
		return true
	}
	return strings.Contains(l.sql[l.toks[len(l.toks)-1].end:l.pos], "\n")
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

// isLetter holds every sign above ASCII for a letter, as the databases do.
func isLetter(r rune) bool {
	return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
		r >= utf8.RuneSelf && !unicode.IsSpace(r) && r != '\ufeff'
}

// split cuts tokens into statements by ";". The ";" itself and a statement of
// comments alone are left out; comments inside a statement stay in it. The
// body of a trigger or a routine, BEGIN … END, does not end its statement.
func split(toks []token) [][]token {
	var out [][]token
	start, depth := 0, 0
	routine := isRoutine(toks)
	cut := func(end int) {
		stmt := toks[start:end]
		for _, t := range stmt {
			if t.kind != comment {
				out = append(out, stmt)
				return
			}
		}
	}
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch {
		case t.kind == punct && t.text == ";" && depth == 0:
			cut(i)
			start = i + 1
			routine = isRoutine(toks[start:])
		case !routine:
		case t.is("BEGIN"), t.is("CASE"):
			depth++
		case t.is("END") && i+1 < len(toks) &&
			(toks[i+1].is("IF") || toks[i+1].is("LOOP") || toks[i+1].is("WHILE") || toks[i+1].is("REPEAT")):
			// It closes what was not counted.
		case t.is("END") && depth > 0:
			depth--
			if i+1 < len(toks) && toks[i+1].is("CASE") {
				i++
			}
		}
	}
	cut(len(toks))
	return out
}

// isRoutine reports whether the statement that begins here makes something
// with a body of statements.
func isRoutine(toks []token) bool {
	created := false
	for _, t := range toks {
		switch {
		case t.kind == comment:
		case !created:
			if !t.is("CREATE") {
				return false
			}
			created = true
		case t.is("TRIGGER"), t.is("PROCEDURE"), t.is("FUNCTION"), t.is("EVENT"):
			return true
		case t.is("TABLE"), t.is("INDEX"), t.is("VIEW"), t.kind == punct && (t.text == ";" || t.text == "("):
			return false
		}
	}
	return false
}

// nameOf is the name a token gives, as the model keeps it (see the package's
// words on names). Only a word, a quoted name or a text has one.
func nameOf(dialect string, t token) string {
	name := t.text
	if t.kind == quoted || t.kind == text {
		name = unquote(name)
	}
	if t.kind == quoted && dialect == Postgres && !plainName(name) {
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	}
	return name
}

// unquote takes the quotes off a name, whichever they are.
func unquote(s string) string {
	if len(s) < 2 {
		return s
	}
	q := s[0]
	if q == '[' && s[len(s)-1] == ']' {
		return s[1 : len(s)-1]
	}
	if (q != '"' && q != '`' && q != '\'') || s[len(s)-1] != q {
		return s
	}
	return strings.ReplaceAll(s[1:len(s)-1], string([]byte{q, q}), string(q))
}

// plainName reports whether PostgreSQL reads the name the same without quotes.
func plainName(s string) bool {
	for i, r := range s {
		if !isLetter(r) && (i == 0 || !isDigit(r) && r != '$') || r >= 'A' && r <= 'Z' {
			return false
		}
	}
	return s != ""
}

// sameName compares two names, each as the model keeps it or as SQL writes it.
// Case matters only in a quoted name of PostgreSQL.
func sameName(dialect, a, b string) bool {
	if dialect == Postgres {
		return foldPostgres(a) == foldPostgres(b)
	}
	return strings.EqualFold(unquote(a), unquote(b))
}

// foldPostgres is the name the server keeps, with its parts set apart by a
// sign no name has, so that "a.b" is not b of a.
func foldPostgres(name string) string {
	if !strings.ContainsRune(name, '"') {
		return strings.ReplaceAll(strings.ToLower(name), ".", "\x00")
	}
	var b strings.Builder
	in := false
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c == '"' && in && i+1 < len(name) && name[i+1] == '"':
			b.WriteByte(c)
			i++
		case c == '"':
			in = !in
		case c == '.' && !in:
			b.WriteByte(0)
		case !in && c >= 'A' && c <= 'Z':
			b.WriteByte(c + 'a' - 'A')
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
