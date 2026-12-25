// Package secretscan finds the secrets a text holds and hides them. It owns
// the patterns of keys: whoever has to tell a key from other text asks here.
//
// It errs towards hiding. What it does not recognise stays in the text, so a
// caller that sends text away must not promise that no secret is in it.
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

// maxValue is how far a value is read. Without a bound a file of one long line
// would be read again from every name in it.
const maxValue = 16 << 10

// reach is text from i, at most maxValue of it, not cut inside a character.
func reach(text string, i int) string {
	end := min(len(text), i+maxValue)
	for back := 0; back < utf8.UTFMax && end < len(text) && !utf8.RuneStart(text[end]); back++ {
		end--
	}
	return text[i:end]
}

// window is text from i to the end of its line, at most maxValue of it.
func window(text string, i int) string {
	rest := reach(text, i)
	if end := strings.IndexByte(rest, '\n'); end >= 0 {
		rest = strings.TrimSuffix(rest[:end], "\r")
	}
	return rest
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

func syntaxOf(path string) syntax {
	name := strings.ToLower(path[strings.LastIndexAny(path, `/\`)+1:])
	switch {
	case name == "":
		return prose
	case strings.HasPrefix(name, ".env") || strings.HasSuffix(name, ".env") || strings.HasPrefix(name, "makefile"):
		return config
	case strings.Contains(name, "dockerfile"):
		return shell
	}
	switch name[strings.LastIndexByte(name, '.')+1:] {
	case "yml", "yaml":
		return yaml
	case "toml", "ini", "cfg", "conf", "config", "properties", "json", "jsonc", "json5", "tfvars",
		"npmrc", "pypirc", "netrc", "credentials", "mk":
		return config
	case "sh", "bash", "zsh", "fish", "ps1", "bat", "cmd":
		return shell
	case "md", "markdown", "mdx", "txt", "rst", "adoc", "log":
		return prose
	}
	return code
}

const typeName = `(?:&(?:'static )?)?[A-Za-z*\[][\w.*\[\]<>|? ]{0,60}`

var (
	// From the end of a name to the opening quote of its value. A name in
	// quotes is a key of a map; a bare one may have a type before the "=".
	reQuoted = regexp.MustCompile("^(?:\\\\*[\"'`]\\]?[ \\t]*(?:=>|:=|[:=])|[ \\t]*(?:=>|:=|\\?=|[:=]|:?[ \\t]*" + typeName + "=))" +
		`[ \t]*(?:\[\]byte\(|Some\(|String::from\(|Buffer\.from\(|SecretStr\()?[A-Za-z]{0,2}` + "(\\\\*)(\"\"\"|'''|[\"'`])")
	rePlus = regexp.MustCompile("^[ \\t]*\\+[ \\t]*(?:\\r?\\n[ \\t]*)?[\"'`]")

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

// appendNamed adds the values given to the names of secrets.
func appendNamed(found []span, path, text string) []span {
	if isLockFile(path) {
		return found // names of packages, not of secrets
	}
	how := syntaxOf(path)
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
			// The letter of an escape before a name is not a part of it.
			if start == 0 || text[start-1] != '\\' || strings.IndexByte("nrt", text[start]) < 0 || !isSecretName(text[start+1:i]) {
				continue
			}
			start++
		}
		end := start + len(strings.TrimRight(text[start:i], ".-"))
		line.read(text, start)
		if spans, ok := quotedValue(text, end, line.open); ok {
			found = append(found, spans...)
		} else if from, to := bareValue(how, text, line, start, end); from < to {
			found = appendValue(found, text, from, to)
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
	open      byte // 0 outside of quotes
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

// quotedValue reads the value in quotes that follows a name ending at i, and
// whatever is added to it. It says false when no quote follows, or when the
// quote closes the string the name stands in: "token=" + t.
func quotedValue(text string, i int, open byte) ([]span, bool) {
	m := reQuoted.FindStringSubmatchIndex(text[i:min(len(text), i+256)])
	if m == nil {
		return nil, false
	}
	var found []span
	closing := text[i+m[2] : i+m[5]] // with the backslashes of a string inside a string
	i += m[5]
	if len(closing) == 1 && closing[0] == open && (i == len(text) || strings.IndexByte(" \t\r\n+,;:.)]}`'\"", text[i]) >= 0) {
		return nil, true
	}
	for {
		end, after := closingQuote(text, i, closing)
		found = appendValue(found, text, i, end)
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
func closingQuote(text string, i int, closing string) (end, after int) {
	rest := window(text, i)
	if closing == "`" || len(closing) == 3 && closing[0] != '\\' {
		rest = reach(text, i)
		if !strings.Contains(rest, closing) {
			rest = window(text, i)
		}
	}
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
func bareValue(how syntax, text string, at lineReader, start, end int) (from, to int) {
	line := window(text, end)
	if how == yaml {
		if m := reYAMLValue.FindString(text[end:min(len(text), end+256)]); m != "" {
			return trimmed(text, end+len(m), end+len(m)+len(window(text, end+len(m))))
		}
	}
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
	if at := strings.IndexAny(value, stops); at >= 0 {
		value = value[:at]
	}
	if strings.HasPrefix(value, "$(") || strings.HasPrefix(value, "(") {
		return 0, 0 // what a command says
	}
	if how == code && !quoted && !comment && (strings.ContainsAny(value, "([{") || reDotted.MatchString(value)) {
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
		line := window(text, i)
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

var (
	// What stands for a value from elsewhere: ${NAME}, $NAME, $1, {{ x }}, %s.
	reReference = regexp.MustCompile(`\$?\{\{.*?\}\}|<%.*?%>|[$#]\{[^{}]*\}|\$\([^()]*\)|\$[A-Z_][A-Z0-9_]*\b|\$[a-z_]+(?:[A-Z][a-z]+)*\b|\$[0-9@*]|%[A-Z_]+%|%[svdqwx]|\{[A-Za-z_][\w.]*\}|` + reMark.String())
	reDefault   = regexp.MustCompile(`^\$\{\w+:?[-=]?([^{}]*)\}$`)
	reNothing   = regexp.MustCompile(`^(?i:null|nil|none|undefined|true|false|read|write|[0-9]{1,3}|bearer|basic)$`)
)

// appendValue adds text[from:to] unless it is empty or names a value that
// stands elsewhere.
func appendValue(found []span, text string, from, to int) []span {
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
		own := strings.TrimSpace(reReference.ReplaceAllString(value, ""))
		if own == "" || len(own) < 4 && !hasWord(own) {
			return found
		}
		if own != strings.TrimSpace(value) && (!hasWord(own) || reNothing.MatchString(own) || isExample(own)) {
			return found
		}
	}
	return append(found, span{start: from, end: to, kind: "named", example: example})
}
