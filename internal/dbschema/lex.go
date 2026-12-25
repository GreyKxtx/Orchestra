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
// the reading that closes every string and leaves no backslash outside is
// taken, the standard's first. Who knows the dialect asks lexFor.
func lex(sql string) (toks []token, ok bool) { return lexFor("", sql) }

// lexFor is lex for a dialect that is known. In MySQL a backslash is an escape
// unless that reading fails: 'user\'s -- x' closes in both.
func lexFor(dialect, sql string) (toks []token, ok bool) {
	first := lexer{sql: sql, escapes: dialect == MySQL}
	first.run()
	if !first.unclosed && !first.stray {
		return first.toks, true
	}
	second := lexer{sql: sql, escapes: !first.escapes}
	second.run()
	if !second.unclosed && !second.stray || first.unclosed && !second.unclosed {
		return second.toks, true
	}
	return first.toks, !first.unclosed
}

type lexer struct {
	sql      string
	pos      int
	toks     []token
	escapes  bool // a backslash in a string escapes
	unclosed bool
	stray    bool // a backslash stands outside of a string
	first    int  // the first token of the statement being read
	flat     bool // a comment did not close as a nest: they do not nest here
	bracket  int  // where the next "]" or end of a line stands, if past pos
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
		l.pos = l.bracket + 1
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
// that never closes as a nest is closed by its first end, and so are all that
// come after it.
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
			if depth == 0 || l.flat {
				l.pos = i + 1
				return
			}
		}
	}
	if first < 0 {
		l.toTheEnd()
		return
	}
	l.pos, l.flat = first, true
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
	if l.bracket <= l.pos {
		if n := strings.IndexAny(rest, "]\n"); n >= 0 {
			l.bracket = l.pos + n
		} else {
			l.bracket = len(l.sql)
		}
	}
	end := l.bracket - l.pos
	if end < 2 || end == len(rest) || rest[end] != ']' || isDigit(rune(rest[1])) || strings.ContainsRune("'\"$?:", rune(rest[1])) {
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
// comments alone are left out, unless MySQL runs the comment; comments inside
// a statement stay in it. The body of a trigger or a routine, BEGIN … END, does
// not end its statement. One whose body has no end is cut at its first ";"
// after all, or it would take the rest of the file along: apply sees that the
// body is open and says so.
func split(toks []token) [][]token {
	var out [][]token
	open := 0
	for start := 0; start < len(toks); {
		end := -1
		// Looking for an end that is not there costs the rest of the file, so
		// a file with many such bodies is cut at every ";".
		if open < 8 && isRoutine(toks[start:]) {
			if end = routineEnd(toks, start); end < 0 {
				open++
			}
		}
		if end < 0 {
			for end = start; end < len(toks) && !toks[end].ends(); end++ {
			}
		}
		stmt := toks[start:end]
		for _, t := range stmt {
			if t.kind != comment || executable(t) {
				out = append(out, stmt)
				break
			}
		}
		start = end + 1
	}
	return out
}

// ends reports whether the token is the ";" between statements.
func (t token) ends() bool { return t.kind == punct && t.text == ";" }

// executable reports whether the token is a comment MySQL or MariaDB runs:
// /*!50001 … */ or /*M! … */.
func executable(t token) bool {
	return t.kind == comment && (strings.HasPrefix(t.text, "/*!") || strings.HasPrefix(t.text, "/*M!"))
}

// routineEnd is where the ";" after a routine stands, or the end of the
// tokens; -1 when its body has no end.
func routineEnd(toks []token, start int) int {
	var b body
	for i := start; i < len(toks); i++ {
		if b.depth == 0 && toks[i].ends() {
			return i
		}
		b.step(toks, i)
	}
	if b.depth > 0 {
		return -1
	}
	return len(toks)
}

// body follows the statements of a trigger or a routine from token to token.
type body struct {
	depth  int  // of BEGIN and CASE
	parens int  // of brackets
	closed bool // there was a BEGIN and its END
	last   token
	skip   bool // the token belongs to the END before it
}

// step takes in the token at i. BEGIN and END are also names of fields: OF
// begin, new.begin, (begin date). A BEGIN opens the body outside of brackets,
// and one more inside only where a statement may begin.
func (b *body) step(toks []token, i int) {
	t := toks[i]
	if t.kind == comment {
		return
	}
	last := b.last
	b.last = t
	switch {
	case b.skip:
		b.skip = false
	case t.kind == punct:
		switch t.text {
		case "(":
			b.parens++
		case ")":
			b.parens--
		}
	case t.kind != word || last.kind == punct && last.text == ".":
	case t.is("BEGIN"):
		opens := b.parens <= 0 && !last.is("OF") && last.text != ","
		if b.depth > 0 {
			opens = last.ends() || last.text == ":" || last.is("BEGIN") || last.is("THEN") || last.is("ELSE") || last.is("DO") ||
				last.is("LOOP") || last.is("REPEAT") || last.is("ATOMIC")
		}
		if opens {
			b.depth++
		}
	case t.is("CASE") && b.depth > 0:
		b.depth++
	case t.is("END") && b.depth > 0:
		for i++; i < len(toks) && toks[i].kind == comment; i++ {
		}
		if i < len(toks) {
			switch next := toks[i]; {
			case next.is("IF"), next.is("LOOP"), next.is("WHILE"), next.is("REPEAT"):
				b.skip = true // it closes what was not counted
				return
			case next.is("CASE"):
				b.skip = true
			}
		}
		b.depth--
		b.closed = b.depth == 0
	}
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
	short := shortName(name)
	if t.kind == quoted && dialect == Postgres && !plainName(name) {
		return `"` + strings.ReplaceAll(short, `"`, `""`) + `"`
	}
	return short
}

// maxNameLen is how long a name may be, in bytes: no server takes a longer one.
// SQLite does, and there one could be the length of the file; it stands in the
// model at every link and every use, and all that is done with it would cost as
// much each time.
const maxNameLen = 255

// cutMark ends a name that was cut.
const cutMark = "…"

// shortName is the name, or the beginning of one that is too long. Names that
// begin alike are then one name: the table that has it is not whole.
func shortName(name string) string {
	if len(name) <= maxNameLen {
		return name
	}
	return cut(name, maxNameLen) + cutMark
}

// wasCut reports whether a name of the model is not all there.
func wasCut(name string) bool {
	return len(name) > maxNameLen && strings.Contains(name, cutMark)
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
// Case matters only in a quoted name of PostgreSQL, and of a name longer than
// it keeps only the beginning does.
func sameName(dialect, a, b string) bool {
	if dialect == Postgres {
		if easyName(a) && easyName(b) {
			return strings.EqualFold(a, b)
		}
		// Most names differ, and most of those in their last letter.
		x, y := strings.TrimSuffix(a, `"`), strings.TrimSuffix(b, `"`)
		if x != "" && y != "" && max(len(x), len(y)) <= maxName {
			if x, y := x[len(x)-1], y[len(y)-1]; x < utf8.RuneSelf && y < utf8.RuneSelf && x|0x20 != y|0x20 {
				return false
			}
		}
		return foldPostgres(a) == foldPostgres(b)
	}
	return strings.EqualFold(unquote(a), unquote(b))
}

// easyName reports whether PostgreSQL's name has no quotes and is not cut.
func easyName(name string) bool {
	return len(name) <= maxName && strings.IndexByte(name, '"') < 0
}

// foldPostgres is the name the server keeps, with its parts set apart by a
// sign no name has, so that "a.b" is not b of a.
func foldPostgres(name string) string {
	if easyName(name) {
		return strings.ReplaceAll(strings.ToLower(name), ".", "\x00")
	}
	if strings.IndexByte(name, '"') < 0 {
		parts := strings.Split(name, ".")
		for i, part := range parts {
			parts[i] = strings.ToLower(cut(part, maxName))
		}
		return strings.Join(parts, "\x00")
	}
	var b strings.Builder
	in := false
	part := make([]byte, 0, maxName+1) // one letter more is enough to see where to cut
	put := func(c byte) {
		if len(part) <= maxName {
			part = append(part, c)
		}
	}
	end := func() {
		b.WriteString(cut(string(part), maxName))
		part = part[:0]
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c == '"' && in && i+1 < len(name) && name[i+1] == '"':
			put(c)
			i++
		case c == '"':
			in = !in
		case c == '.' && !in:
			end()
			b.WriteByte(0)
		case !in && c >= 'A' && c <= 'Z':
			put(c + 'a' - 'A')
		default:
			put(c)
		}
	}
	end()
	return b.String()
}
