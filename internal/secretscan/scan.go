// Package secretscan finds the secrets a text holds and hides them. It owns
// the patterns of keys: whoever has to tell a key from other text asks here.
//
// It errs towards hiding. What it does not recognise stays in the text, so a
// caller that sends text away must not promise that no secret is in it. Unless
// the value has a known form or is a long random string, it does not see
//   - a value handed to a call: Setenv("API_TOKEN", "v");
//   - a second literal behind a fallback: token || "v" || "w" is hidden up to "v";
//   - a literal behind a name and one more operand, when no name of a secret is
//     given the result: return env.API_TOKEN || opts.t || "v";
//   - the same behind a call with a default of its own: return get("API_TOKEN", "") or "v";
//   - the same behind a name in braces: return $ENV{API_TOKEN} || "v";
//   - a literal given only where there is none yet: token ??= "v", token ||= "v";
//   - what a block returns: ENV.fetch("API_TOKEN") { "v" };
//   - a value compared with: password == "v";
//   - the text of an XML element: <password>v</password>;
//   - a name and its value in fields of their own: {"name": "API_TOKEN", "value": "v"};
//   - the members of a list: "tokens": ["v"];
//   - a name execpolicy.IsSecretEnvName does not take for one: pwd, DB_PASS.
package secretscan

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

// Match is one secret in a text. It says where and of what kind, never what:
// a match goes into reports and logs.
type Match struct {
	Kind          string // "github", "private_key", "named", …
	Line, EndLine int    // from 1
	Known         bool   // the form itself says it is a key, not only a name beside it
	Example       bool   // a stand-in such as your-key-here
}

// Find is the secrets of text in the order they stand. The path only says how
// to read the text (a value has no quotes in YAML) and may be empty.
func Find(path, text string) []Match {
	spans := scan(path, text)
	if len(spans) == 0 {
		return nil
	}
	var ends []int // of the lines
	for i := range len(text) {
		if text[i] == '\n' {
			ends = append(ends, i)
		}
	}
	matches := make([]Match, len(spans))
	for i, s := range spans {
		matches[i] = Match{
			Kind:    s.kind,
			Line:    sort.SearchInts(ends, s.start) + 1,
			EndLine: sort.SearchInts(ends, s.end-1) + 1,
			Known:   s.known,
			Example: s.example,
		}
	}
	return matches
}

const (
	markOpen  = "‹скрыто:"
	markClose = "›"
)

// Mask is text with a mark in the place of every secret, and how many it hid.
// The lines keep their numbers. A stand-in stays, unless it has the form of a
// real key: it is no secret, and a reader of the code should see it.
func Mask(path, text string) (masked string, hidden int) {
	for {
		next, marks := maskOnce(path, text)
		if marks == 0 {
			return text, hidden
		}
		// What stood beside a secret can read differently beside its mark, so
		// look again until nothing is left to hide. A later mark can take in
		// earlier ones: they are not counted twice.
		if hidden > 0 {
			marks = strings.Count(next, markOpen) - strings.Count(text, markOpen)
		}
		hidden += marks
		text = next
	}
}

func maskOnce(path, text string) (masked string, hidden int) {
	var b strings.Builder
	last := 0
	for _, s := range scan(path, text) {
		if s.example && !s.known {
			continue
		}
		b.WriteString(text[last:s.start])
		b.WriteString(markOpen + s.kind + markClose)
		for i := s.start; i < s.end; i++ {
			if text[i] != '\n' {
				continue
			}
			if i > s.start && text[i-1] == '\r' {
				b.WriteByte('\r')
			}
			b.WriteByte('\n')
		}
		last = s.end
		hidden++
	}
	if hidden == 0 {
		return text, 0
	}
	b.WriteString(text[last:])
	return b.String(), hidden
}

// span is a secret in the bytes [start, end) of a text.
type span struct {
	start, end     int
	kind           string
	known, example bool
}

// scan is the secrets of text, in order and apart from each other.
func scan(path, text string) []span {
	var found []span
	found = appendPrivateKeys(found, text)
	found = appendPrefixed(found, text)
	found = appendEntra(found, text)
	found = appendURLPasswords(found, text)
	found = appendNamed(found, path, text)
	found = appendRandom(found, path, text)
	return merge(leaveMarks(found, text))
}

var reMark = regexp.MustCompile(markOpen + `[a-z_]*` + markClose)

// leaveMarks drops what is a part of a mark that already stands in the text,
// and takes a mark whole when a secret reaches into it.
func leaveMarks(found []span, text string) []span {
	if !strings.Contains(text, markOpen) {
		return found
	}
	marks := reMark.FindAllStringIndex(text, -1)
	kept := found[:0]
	for _, s := range found {
		i := sort.Search(len(marks), func(i int) bool { return marks[i][1] > s.start })
		if i < len(marks) && marks[i][0] <= s.start && s.end <= marks[i][1] {
			continue
		}
		for ; i < len(marks) && marks[i][0] < s.end; i++ {
			s.start, s.end = min(s.start, marks[i][0]), max(s.end, marks[i][1])
		}
		kept = append(kept, s)
	}
	return kept
}

// merge joins the spans that overlap: all they cover is hidden, under the kind
// that knows most. The rules come in that order, and the sort keeps it.
func merge(found []span) []span {
	type ranked struct {
		span
		rank int
	}
	all := make([]ranked, len(found))
	for i, s := range found {
		all[i] = ranked{s, i}
	}
	slices.SortStableFunc(all, func(a, b ranked) int { return a.start - b.start })
	var out []ranked
	for _, s := range all {
		if len(out) == 0 || s.start >= out[len(out)-1].end {
			out = append(out, s)
			continue
		}
		into := &out[len(out)-1]
		best := *into
		if s.rank < best.rank {
			best = s
		}
		// What only a name points at is a stand-in when all of it is one.
		if !best.known {
			best.example = into.example && s.example
		}
		best.start, best.end = into.start, max(into.end, s.end)
		*into = best
	}
	spans := make([]span, len(out))
	for i, s := range out {
		spans[i] = s.span
	}
	return spans
}

// maxValue is how far a value of many lines is read.
const maxValue = 64 << 10

// reach is text from i, at most maxValue of it, not cut inside a character.
func reach(text string, i int) string {
	end := min(len(text), i+maxValue)
	for back := 0; back < utf8.UTFMax && end < len(text) && !utf8.RuneStart(text[end]); back++ {
		end--
	}
	return text[i:end]
}

// lineEnd is where the line that holds i ends.
func lineEnd(text string, i int) int {
	end := strings.IndexByte(text[i:], '\n')
	if end < 0 {
		return len(text)
	}
	if end > 0 && text[i+end-1] == '\r' {
		end--
	}
	return i + end
}

// syntax is how a file writes a value that has no quotes.
type syntax int

const (
	code   syntax = iota // it does not: a bare word is a variable
	prose                // like code, but "password: word" on a line of its own is one
	shell                // NAME=word
	config               // name = the rest of the line
	yaml                 // name: the rest of the line, or a block below it
)

// language is what the reader of values has to know about a file.
type language struct {
	syntax
	name string // the extension, or "env", "make"
}

func languageOf(path string) language {
	name := strings.ToLower(path[strings.LastIndexAny(path, `/\`)+1:])
	switch {
	case name == "":
		return language{prose, ""}
	case strings.HasPrefix(name, ".env") || strings.HasSuffix(name, ".env"):
		return language{config, "env"}
	case strings.HasPrefix(name, "makefile"):
		return language{config, "make"}
	case strings.Contains(name, "dockerfile"):
		return language{shell, ""}
	case strings.HasPrefix(name, "jenkinsfile"):
		return language{code, "groovy"}
	}
	ext := name[strings.LastIndexByte(name, '.')+1:]
	switch ext {
	case "yml", "yaml":
		return language{yaml, ext}
	case "json", "jsonc", "json5":
		return language{config, "json"}
	case "mk":
		return language{config, "make"}
	case "toml", "ini", "cfg", "conf", "config", "properties", "tfvars", "npmrc", "pypirc", "netrc", "credentials":
		return language{config, ext}
	case "sh", "bash", "zsh", "fish", "ps1", "bat", "cmd":
		return language{shell, ext}
	case "md", "markdown", "mdx", "txt", "rst", "adoc", "log":
		return language{prose, ext}
	}
	return language{code, ext}
}

// valueForm is how a name is followed by a value in quotes. The value may
// stand on the next line where a line does not end what was begun. A colon
// does not begin a value everywhere: in Python it opens a block, whose first
// string is a comment, and in prose it ends a sentence. before is the line up
// to the end of the name.
func (l language) valueForm(before string) *regexp.Regexp {
	switch {
	case l.name == "py" || l.name == "pyi":
		return rePythonValue
	case l.syntax == prose:
		if rePairName.MatchString(before) {
			return rePythonValue // JSON in a text
		}
		return reProseValue
	case l.syntax == code || l.name == "json":
		return reCodeValue
	}
	return reLineValue
}

// fallback finds the literal of token = given || "literal", and of
// f(token || "literal"); before is the line up to the end of the name. What a
// condition compares with is no secret. Code shows that it is one, in prose
// the literal has to be given to something.
func (l language) fallback(after, before string) []int {
	form := reFallback
	switch l.name {
	case "py", "pyi", "rb", "lua", "pl", "pm", "php":
		form = reWordFallback
	default:
		if l.syntax != code && l.syntax != prose {
			return nil
		}
	}
	m := form.FindStringSubmatchIndex(after)
	if m == nil {
		return nil
	}
	own := m[2] < 0 // the name itself is what may be empty
	if l.syntax == prose {
		if own && !reGiven.MatchString(before) {
			return nil
		}
	} else if own && isCondition(before) || isCompared(after[m[1]:], after[m[6]:m[7]]) {
		return nil
	}
	return append(m[:2:2], m[4:]...)
}

// isCondition says whether the name at the end of a line is a part of a
// condition: !token, a === token, if (token. The argument of a call is not,
// wherever the call stands, and neither is what follows the condition. A
// default in parentheses that something is compared with is a value as well:
// key === (token || "literal").
func isCondition(before string) bool {
	if reNegated.MatchString(before[max(0, len(before)-96):]) { // near by: it is asked for every name
		return true
	}
	m := reIf.FindStringIndex(before)
	if m == nil {
		return false
	}
	head := before[m[1]:]
	if reStatement.MatchString(head) {
		return false
	}
	var calls []bool // of the parentheses that are open: do they hold a value
	for i := range len(head) {
		switch head[i] {
		case '(':
			call := i > 0 && (isLetter(head[i-1]) || isDigit(head[i-1]) || strings.IndexByte("_>", head[i-1]) >= 0)
			calls = append(calls, call || reCompares.MatchString(head[max(0, i-16):i]))
		case ')':
			if len(calls) > 0 {
				calls = calls[:len(calls)-1]
			}
			if len(calls) == 0 && strings.HasPrefix(strings.TrimLeft(head, " \t"), "(") && reAfterIf.MatchString(head[i+1:]) && !reAndOr.MatchString(head[i+1:]) {
				return false
			}
		}
	}
	if len(calls) > 0 && reGetter.MatchString(head) {
		calls = calls[:len(calls)-1]
	}
	return len(calls) == 0 || !calls[len(calls)-1]
}

// isCompared says whether the literal at the start of text, which its quote
// closes, is compared with something: "x" === y, "x" in names.
func isCompared(text, quote string) bool {
	end := strings.Index(text, quote)
	return end >= 0 && reCompared.MatchString(text[end+len(quote):])
}

// references is what stands for a value from elsewhere between such quotes; 0
// is no quotes. "$name" is a variable in some languages and a password that
// begins with a dollar in the others. Where both are likely, only a name in
// capitals is taken for a variable.
func (l language) references(quote byte) *regexp.Regexp {
	switch l.name {
	case "php", "pl", "pm", "kt", "kts", "groovy", "gradle", "scala":
		if quote == '"' {
			return reAnyDollar
		}
		return reReference
	case "dart", "make":
		return reAnyDollar
	case "swift":
		return reSwift
	}
	switch {
	case quote == '\'':
		return reReference
	case l.syntax == shell:
		return reAnyDollar
	case l.syntax == yaml, l.syntax == prose, l.name == "env", quote == 0:
		return reCapitalDollar
	}
	return reReference
}

const typeName = `(?:&(?:'static )?)?[A-Za-z*\[][\w.*\[\]<>|? ]{0,60}`

var (
	// From the end of a name to the opening quote of its value. A name in
	// quotes is a key of a map; a bare one may have a type before the "=".
	reCodeValue   = valueAfter(wrapGap, wrapGap, wrapGap)
	rePythonValue = valueAfter(wrapGap, wrapGap, lineGap)
	reProseValue  = valueAfter(wrapGap, lineGap, lineGap)
	reLineValue   = valueAfter(lineGap, lineGap, lineGap)
	// From the end of a name to a literal that is used when there is nothing
	// in the variable the name is given, or in the name itself.
	reFallback     = fallbackAfter(`\|\||\?\?|\?:`)
	reWordFallback = fallbackAfter(`\|\||\?\?|\?:|or\b`)
	// What a line has before a name whose value goes to something.
	reGiven = regexp.MustCompile("(?:(?:^|[^=!<>])=|:)[ \\t]*[\\w.$?(\\[\"'`| ]*$")
	// What code has before a name that it only asks about.
	reNegated  = regexp.MustCompile("(?:(?:!|(?:^|[^s \\t]|[^i]s)[ \\t]*\\bnot[ \\t])[ \\t]*\\(*|(?:[=!~<>]=|(?:^|[^=\\-])[<>][ \\t]|\\b(?:is[ \\t]+not|is|in|eq|ne)[ \\t])[ \\t]*)(?:[\\w.$?@\\[\\]:\\-]|->|\\(\\))*(?:[\\[(][\"'`])?[\\w.\\-]*$")
	reCompares = regexp.MustCompile(`(?:[=!~<>]=|[<>]|\b(?:is[ \t]+not|is|in|eq|ne))[ \t]*$`)
	reIf       = regexp.MustCompile(`^[ \t]*(?:\}[ \t]*)?(?:else[ \t]+)?(?:if|elif|elsif|elseif|unless|while|until)\b`)
	// Behind these the condition is over.
	reStatement = regexp.MustCompile(`\b(?:return|throw|yield|then|do)\b|[{;]|[^=!<>~]=(?:[^=~>]|$)`)
	reAfterIf   = regexp.MustCompile(`^[ \t]*[\w$@]`)
	reAndOr     = regexp.MustCompile(`^[ \t]*(?:and|or|is|in|not|eq|ne)\b`)
	// getenv("name
	reGetter   = regexp.MustCompile("\\([\"'`][\\w.\\-]*$")
	reCompared = regexp.MustCompile(`^[ \t]*(?:[=!~]=|=~|<|>|(?:not[ \t]+)?in\b|!in\b|is\b|eq\b|ne\b)`)
	// A name in quotes that begins a line or follows a bracket or a comma.
	rePairName = regexp.MustCompile(`(?:^[ \t>]*|[{,][ \t]*)["'][\w.\-]+$`)
	rePlus     = regexp.MustCompile("^[ \\t]*\\+[ \\t]*(?:\\r?\\n[ \\t]*)?[\"'`]")

	reAssign    = regexp.MustCompile(`^["']?[ \t]*(?:=>|:=|\?=|[:=])[ \t]*`)
	reLineStart = regexp.MustCompile(`^[ \t]*(?:-[ \t]+)?(?:(?:export|set|ENV|ARG)[ \t]+)?["']?[^\s"'=#]*$`)
	reProseLine = regexp.MustCompile(`^(?:[ \t]|//|[#*>+-])*$`)
	reYAMLValue = regexp.MustCompile(`^["']?[ \t]*\r?\n[ \t]*value:[ \t]*`)
	reNumber    = regexp.MustCompile(`^[0-9]{4,}[ \t]*(?:[,}\]]|$)`)
	reHeader    = regexp.MustCompile("^[^ \\t\"'`]+[\"'`]") // one word, then the end of the string
	reBlock     = regexp.MustCompile(`^[|>][+\-0-9]*[ \t]*(?:#.*)?$`)
	reLineNote  = regexp.MustCompile(`[ \t]+[#;].*$`)
	reCode      = regexp.MustCompile(`^[\w.]+\(|^[A-Za-z_][A-Za-z_.]*,$|^[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)+,?$`)
	reDotted    = regexp.MustCompile(`^[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)+$`)
)

const (
	lineGap = `[ \t]*`
	wrapGap = `[ \t]*(?:\\?\r?\n[ \t]*)?(?:\([ \t]*(?:\r?\n[ \t]*)?)?`
	// A call that only wraps the literal, a prefix such as b"", the quote.
	openQuote = `(?:\[\]byte\(|Some\(|String::from\(|Buffer\.from\(|SecretStr\()?[A-Za-z]{0,2}` + "(\\\\*)(\"\"\"|'''|[\"'`])"
	// A variable, a member, a call or an index: process.env["X"], getenv('X', '').
	operand = "(?:[\\w.$!]|\\?\\.|\\((?:[^()\"'\n]|\"[^\"\n]*\"|'[^'\n]*')*\\)|\\[(?:[^\\[\\]\"'\n]|\"[^\"\n]*\"|'[^'\n]*')*\\])+"
)

// valueAfter takes what may stand between "=", between the colon after a name
// in quotes, between the colon after a bare one, and the value.
func valueAfter(equals, quotedColon, bareColon string) *regexp.Regexp {
	return regexp.MustCompile("^(?:\\\\*[\"'`]\\]?[ \\t]*(?:(?:=>|:=|=)" + equals + "|:" + quotedColon + ")" +
		`|[ \t]*(?:(?:=>|:=|\?=|=|:?[ \t]*` + typeName + "=)" + equals + "|:" + bareColon + "))" + openQuote)
}

func fallbackAfter(sign string) *regexp.Regexp {
	or := `[ \t]*(?:\r?\n[ \t]*)?(?:` + sign + `)[ \t]*(?:\r?\n[ \t]*)?`
	return regexp.MustCompile("^[\"'`]?(?:\\]?[ \\t]*(?::=|=|:[ \\t]*" + typeName + "=|:)" + wrapGap + "(" + operand + or + ")+|[\\])]*" + or + ")" + openQuote)
}

// appendNamed adds the values given to the names of secrets.
func appendNamed(found []span, path, text string) []span {
	if isLockFile(path) {
		return found // names of packages, not of secrets
	}
	lang := languageOf(path)
	var line lineReader
	for i := 0; i < len(text); {
		if !isLetter(text[i]) && text[i] != '_' {
			i++
			continue
		}
		start := i
		for i < len(text) && (isLetter(text[i]) || isDigit(text[i]) || strings.IndexByte("_.-", text[i]) >= 0) {
			i++
		}
		if !isSecretName(text[start:i]) && !isAddressKey(text, start, i) {
			// The letters of an escape before a name are not a part of it.
			escape := min(escapeLen(text, start), i-start)
			if escape == 0 || !isSecretName(text[start+escape:i]) {
				continue
			}
			start += escape
		}
		end := start + len(strings.TrimRight(text[start:i], ".-"))
		line.read(text, start)
		if spans, ok := quotedValue(lang, text, end, &line); ok {
			found = append(found, spans...)
		} else if from, to := bareValue(lang, text, &line, start, end); from < to {
			found = appendValue(found, text, from, to, lang.references(0))
			i = max(i, to) // a name inside a value is a part of it
		}
	}
	return found
}

// isAddressKey: "key" names a secret in the query of an address only.
func isAddressKey(text string, start, end int) bool {
	return text[start:end] == "key" && start > 0 && (text[start-1] == '?' || text[start-1] == '&') && strings.HasPrefix(text[end:], "=")
}

// lineReader goes through a text once and knows, where it stands, the start of
// the line and the quote that is open.
type lineReader struct {
	at, start int
	end       int  // of the line, once it was asked for
	open      byte // 0 outside of quotes
}

// endAfter is the end of the line that holds i. Names on one long line ask for
// it again and again.
func (l *lineReader) endAfter(text string, i int) int {
	if l.end < l.at {
		l.end = lineEnd(text, l.at)
	}
	if i <= l.end {
		return l.end
	}
	return lineEnd(text, i)
}

func (l *lineReader) read(text string, to int) {
	for ; l.at < to; l.at++ {
		switch c := text[l.at]; {
		case c == '\n':
			l.start, l.open = l.at+1, 0
		case c == '\\':
			if l.at+1 < len(text) && text[l.at+1] != '\n' {
				l.at++
			}
		case l.open != 0:
			if c == l.open {
				l.open = 0
			}
		case c == '\'' && l.at > 0 && isLetter(text[l.at-1]):
			// an apostrophe
		case c == '"' || c == '\'' || c == '`':
			l.open = c
		}
	}
}

// before is the last of the line up to i.
func (l *lineReader) before(text string, i int) string { return text[max(l.start, i-256):i] }

// quotedValue reads the value in quotes that follows a name ending at i, and
// whatever is added to it. It says false when no quote follows, or when the
// quote closes the string the name stands in: "token=" + t.
func quotedValue(lang language, text string, i int, line *lineReader) ([]span, bool) {
	after, before := text[i:min(len(text), i+256)], line.before(text, i)
	m := lang.valueForm(before).FindStringSubmatchIndex(after)
	if m == nil {
		if m = lang.fallback(after, before); m == nil {
			return nil, false
		}
	}
	var found []span
	closing := text[i+m[2] : i+m[5]] // with the backslashes of a string inside a string
	i += m[5]
	if closing == "`" && lang.syntax == shell {
		return nil, true // what a command says
	}
	if len(closing) == 1 && closing[0] == line.open && (i == len(text) || strings.IndexByte(" \t\r\n+,;:.)]}`'\"", text[i]) >= 0) {
		return nil, true
	}
	for {
		end, after := closingQuote(text, i, closing, line)
		found = appendValue(found, text, i, end, lang.references(closing[len(closing)-1]))
		next := rePlus.FindString(text[after:min(len(text), after+256)])
		if next == "" || len(closing) > 1 {
			return found, true
		}
		i = after + len(next)
		closing = next[len(next)-1:]
	}
}

// closingQuote is where the value that starts at i ends, and where the text
// goes on after its quote.
func closingQuote(text string, i int, closing string, line *lineReader) (end, after int) {
	if closing == "`" || len(closing) == 3 && closing[0] != '\\' {
		if at := strings.Index(reach(text, i), closing); at >= 0 {
			return i + at, i + at + len(closing)
		}
	}
	rest := text[i:line.endAfter(text, i)]
	if len(closing) > 1 || closing == "`" {
		if at := strings.Index(rest, closing); at >= 0 {
			return i + at, i + at + len(closing)
		}
		return i + len(rest), i + len(rest)
	}
	for at := 0; at < len(rest); at++ {
		switch {
		case rest[at] == '\\':
			at++
		case rest[at] == closing[0]:
			if at > 0 && at+1 < len(rest) && rest[at+1] == closing[0] {
				at++ // a doubled quote is one inside the value
				continue
			}
			return i + at, i + at + 1
		}
	}
	return i + len(rest), i + len(rest)
}

// bareValue is where the value without quotes of the name text[start:end]
// stands; nothing when there is none, or it is code.
func bareValue(lang language, text string, at *lineReader, start, end int) (from, to int) {
	how := lang.syntax
	if how == yaml {
		if m := reYAMLValue.FindString(text[end:min(len(text), end+256)]); m != "" {
			return trimmed(text, end+len(m), lineEnd(text, end+len(m)))
		}
	}
	line := text[end:max(end, at.endAfter(text, end))]
	m := reAssign.FindString(line)
	if m == "" {
		return 0, 0
	}
	from = end + len(m)
	value := line[len(m):]
	before := text[max(at.start, start-256):start]
	if at.start < start-256 {
		before = "…" + before // too much stands before it for the start of a line
	}

	if how == yaml && reBlock.MatchString(value) {
		return yamlBlock(text, before, end+len(line))
	}
	if (how == yaml || how == config) && reLineStart.MatchString(before) {
		if how == yaml && value != "" && strings.IndexByte("{[*!", value[0]) >= 0 {
			return 0, 0
		}
		value = strings.TrimRight(reLineNote.ReplaceAllString(value, ""), " \t,")
		return from, from + len(value)
	}

	tight := strings.HasPrefix(strings.TrimLeft(m, `"'`), "=") && strings.TrimRight(m, " \t") == m
	flow := strings.TrimRight(before, " \t")
	inFlow := how == yaml && !strings.HasSuffix(flow, "${") && (strings.HasSuffix(flow, "{") || strings.HasSuffix(flow, ","))
	comment := reProseLine.MatchString(before) && (how == prose || strings.TrimLeft(before, " \t") != "")
	upper := text[start:end] == strings.ToUpper(text[start:end])
	quoted := at.open != 0
	source := how == code && !quoted && !comment // not in a string or a comment
	if strings.HasPrefix(value, "$(") || strings.HasPrefix(value, "(") {
		return 0, 0 // what a command says
	}
	header := quoted && start > 0 && text[start-1] == at.open && strings.Contains(m, ":")
	stops := " \t\"'`"
	switch {
	case reNumber.MatchString(value) && strings.HasPrefix(m, "\""):
		stops += ",}]" // a number in JSON
	case header && !tight:
		if !reHeader.MatchString(value) {
			return 0, 0 // a message about it
		}
	case comment && !tight:
		word, note, _ := strings.Cut(value, " ")
		if strings.TrimSpace(note) != "" && !isMixed(word) {
			return 0, 0 // a sentence about it
		}
		if reCode.MatchString(word) {
			return 0, 0 // a line of a program shown in a document
		}
		value = strings.TrimSuffix(word, ",")
	case inFlow:
		stops += ",}"
	case tight && (how == shell || how == config || how == yaml || comment):
	case tight && before != "" && strings.IndexByte("?&", before[len(before)-1]) >= 0:
		stops += "&#;<>\\" // a part of an address
	case tight && (quoted || how == prose):
		stops += ";\\"
	case tight && upper:
		stops += ",;)}]"
	default:
		return 0, 0
	}
	if source {
		stops += "([{"
	}
	if stop := strings.IndexAny(value, stops); stop >= 0 {
		if source && strings.IndexByte("([{", value[stop]) >= 0 {
			return 0, 0 // a call
		}
		value = value[:stop]
	}
	if source && reDotted.MatchString(value) {
		return 0, 0
	}
	if isSecretName(value) && strings.Trim(value, "_-.") == value && !strings.ContainsAny(value, digitsAndMarks) {
		return 0, 0 // password=password hands a variable on
	}
	return from, from + len(value)
}

const digitsAndMarks = "0123456789!@#$%^&*+/=:,;?|~"

// yamlBlock is the lines below i that stand deeper than the line that starts
// with before.
func yamlBlock(text, before string, i int) (from, to int) {
	depth := len(before) - len(strings.TrimLeft(before, " -"))
	limit := min(len(text), i+maxValue)
	for i < limit {
		next := strings.IndexByte(text[i:limit], '\n')
		if next < 0 {
			break
		}
		i += next + 1
		line := text[i:lineEnd(text, i)]
		body := strings.TrimLeft(line, " ")
		if body != "" && len(line)-len(body) <= depth {
			break
		}
		if body != "" {
			if from == 0 {
				from = i + len(line) - len(body)
			}
			to = i + len(strings.TrimRight(line, " \t"))
		}
	}
	return from, to
}

func trimmed(text string, from, to int) (int, int) {
	value := text[from:to]
	inner := strings.TrimSpace(reLineNote.ReplaceAllString(value, ""))
	from += strings.Index(value, inner)
	if len(inner) > 1 && (inner[0] == '"' || inner[0] == '\'') && inner[len(inner)-1] == inner[0] {
		return from + 1, from + len(inner) - 1
	}
	return from, from + len(inner)
}

var anyReference = `\$?\{\{.*?\}\}|<%.*?%>|[$#]\{[^{}]*\}|%[A-Z_]+%|%[svdqwx]|\{[A-Za-z_][\w.]*\}|` + reMark.String()

var (
	// What stands for a value from elsewhere: ${NAME}, {{ x }}, %s, and with a
	// dollar alone $NAME, $1, $(command).
	reReference     = regexp.MustCompile(anyReference)
	reCapitalDollar = regexp.MustCompile(anyReference + `|\$\([^()]*\)|\$[0-9@*]|\$[A-Z_][A-Z0-9_]*\b`)
	reAnyDollar     = regexp.MustCompile(anyReference + `|\$\([^()]*\)|\$[0-9@*]|\$[A-Za-z_]\w*`)
	reSwift         = regexp.MustCompile(anyReference + `|\\\([^()]*\)`)

	reDefault  = regexp.MustCompile(`^\$\{\w+:?[-=]?([^{}]*)\}$`)
	reVariable = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$`)
	reNothing  = regexp.MustCompile(`^(?i:null|nil|none|undefined|true|false|read|write|[0-9]{1,3}|bearer|basic)$`)
)

// appendValue adds text[from:to] unless it is empty or names a value that
// stands elsewhere.
func appendValue(found []span, text string, from, to int, references *regexp.Regexp) []span {
	value := text[from:to]
	if m := reDefault.FindStringSubmatchIndex(value); m != nil && strings.ContainsAny(value, "-=") && !strings.Contains(value, ":?") {
		from, to = from+m[2], from+m[3]
		value = text[from:to]
	}
	if strings.TrimSpace(value) == "" || reNothing.MatchString(value) {
		return found
	}
	example := isExample(value)
	if !example {
		if reVariable.MatchString(value) && !strings.ContainsAny(value, "0123456789") {
			return found // the name of a variable
		}
		own := strings.TrimSpace(references.ReplaceAllString(value, ""))
		if own == "" || len(own) < 4 && !hasWord(own) {
			return found
		}
		if own != strings.TrimSpace(value) && (!hasWord(own) || reNothing.MatchString(own) || isExample(own)) {
			return found
		}
	}
	return append(found, span{start: from, end: to, kind: "named", example: example})
}
