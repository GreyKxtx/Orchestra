package llm

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	// The stars are a key inside the value that is hidden already.
	reBearer = regexp.MustCompile(`(?i)bearer\s+((?:[\w.\-]|[+/~][\w+/]|\*\*\*)(?:[\w.~+/=*\-]|\\+/)*)`)
	// The user and the password in base64: behind the name of the header
	// whatever stands there, elsewhere what reads as such.
	reBasicHeader = regexp.MustCompile(`(?i)authorization[\\"']*\s*[:=][\s\[\\"']*basic\s+((?:[\w.~+/=*\-]|\\+/)+)`)
	reBasic       = regexp.MustCompile(`(?i)\bbasic\s+((?:[A-Za-z0-9+/_\-]|\\+/){4,}={0,2})`)
	reNamed       = regexp.MustCompile(`(?i)["'](?:api_key|apikey|api-key|authorization|x-api-key)(\\*)(["'])\s*:\s*(\\*)(["'])`)
)

// envNames are the ends of the names whose values are hidden in NAME=value,
// as env, export and an .env file print it: the names internal/execpolicy
// keeps out of a command's environment.
var envNames = []string{"API_KEY", "APIKEY", "SECRET", "SECRET_KEY", "ACCESS_KEY", "PRIVATE_KEY", "TOKEN", "PASSWORD", "PASSWD"}

// namedValues finds what is a secret by the name before it.
func namedValues(s string) []place {
	var found []place
	group := func(re *regexp.Regexp, ok func(value string) bool) {
		for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
			if ok == nil || ok(s[m[2]:m[3]]) {
				found = append(found, place{m[2], m[3]})
			}
		}
	}
	group(reBearer, nil)
	group(reBasicHeader, nil)
	group(reBasic, isUserAndPassword)
	parts := jsonParts{s: s}
	for _, m := range reNamed.FindAllStringSubmatchIndex(s, -1) {
		// Quotes that are not alike are not of one string and the next.
		if s[m[2]:m[3]] == s[m[6]:m[7]] && s[m[4]] == s[m[8]] {
			end, _ := quotedEnd(s, m[9], m[7]-m[6], s[m[8]], &parts)
			found = append(found, place{m[9], end})
		}
	}
	for i := 0; ; {
		at := strings.IndexByte(s[i:], '=')
		if at < 0 {
			return found
		}
		at += i
		i = at + 1
		var to int
		switch {
		case isEnvName(s[:at]):
			to = envValueEnd(s, i, &parts)
		case isURLName(s[:at]):
			to = valueEnd(s, i, "&", true)
		}
		if to <= i {
			continue
		}
		found = append(found, place{i, to})
		// The value can go up to the quote of the next one: A=a,B="b". One in
		// quotes is looked through, as it may be read wrongly.
		if quote := i + backslashes(s, i); quote < len(s) && (s[quote] == '"' || s[quote] == '\'') {
			continue
		}
		i = to
		if s[to-1] == '=' {
			i--
		}
	}
}

// isUserAndPassword says whether value is user:password in base64, whole or
// cut, or at least what no word is.
func isUserAndPassword(value string) bool {
	value = strings.TrimRight(strings.ReplaceAll(value, `\`, ""), "=")
	if len(value) >= 16 && isRandom(value) {
		return true
	}
	if len(value)%4 == 1 {
		value = value[:len(value)-1]
	}
	plain, err := base64.RawStdEncoding.DecodeString(strings.NewReplacer("-", "+", "_", "/").Replace(value))
	if err != nil {
		return false
	}
	user, _, ok := strings.Cut(string(plain), ":")
	return ok && user == strings.Map(func(r rune) rune {
		if r <= ' ' || r > '~' {
			return -1
		}
		return r
	}, user)
}

// isEnvName says whether before ends in a name of envNames.
func isEnvName(before string) bool {
	known := false
	for _, name := range envNames {
		known = known || strings.HasSuffix(before, name)
	}
	if !known {
		return false
	}
	from := len(before)
	for from > 0 && (before[from-1] == '_' || before[from-1] >= 'A' && before[from-1] <= 'Z' || before[from-1] >= '0' && before[from-1] <= '9') {
		from--
	}
	return startsKey(before, from) || strings.HasSuffix(before[:from], `\u`)
}

// isURLName says whether before ends in a parameter of an address whose value
// is a key.
func isURLName(before string) bool {
	from := len(before)
	for from > 0 && len(before)-from < 16 && (before[from-1] == '_' || before[from-1]|0x20 >= 'a' && before[from-1]|0x20 <= 'z') {
		from--
	}
	switch strings.ToLower(before[from:]) {
	case "key", "api_key", "apikey", "token", "access_token":
	default:
		return false
	}
	before = before[:from]
	return strings.HasSuffix(before, "?") || strings.HasSuffix(before, "&") || strings.HasSuffix(before, "&amp;") || strings.HasSuffix(before, `\u0026`)
}

// envValueEnd is where the value ends that begins at i: a word, a string in
// quotes, or a string and what is written right behind it. It is i when there
// is none.
func envValueEnd(s string, i int, parts *jsonParts) int {
	n := backslashes(s, i)
	if i+n == len(s) || s[i+n] != '"' && s[i+n] != '\'' {
		return valueEnd(s, i, "", false)
	}
	quote := s[i+n]
	if n%2 == 0 && quote == '"' && parts.has(i) {
		return i // the quote ends the string that the name is in
	}
	from := i + n + 1
	end, closed := quotedEnd(s, from, n, quote, parts)
	if closed == end {
		return end // cut short, or ended by the string around it
	}
	if to := valueEnd(s, closed, "", false); to > closed || end > from {
		return to
	}
	return i
}

// valueEnd is where the value ends that begins at i without a quote: at a
// space, a quote or one of the characters in stops. Those that JSON writes as
// \u0026 count as themselves. Any other backslash ends the value too, unless
// it may have some: then only the end of a line or a tab does.
func valueEnd(s string, i int, stops string, slashes bool) int {
	for i < len(s) {
		if s[i] != '\\' {
			if isEnd(rune(s[i]), stops) {
				return i
			}
			i++
			continue
		}
		next := i + backslashes(s, i)
		if r, ok := unescaped(s, next); ok {
			if isEnd(r, stops) {
				return i
			}
			i = next + 5
			continue
		}
		if !slashes || next < len(s) && strings.IndexByte("\"'nrt", s[next]) >= 0 {
			return i
		}
		_, size := utf8.DecodeRuneInString(s[next:])
		if next < len(s) && isEnd(rune(s[next]), stops) {
			size = 0
		}
		i = next + size
	}
	return i
}

func isEnd(r rune, stops string) bool {
	return r == ' ' || r >= '\t' && r <= '\r' || r == '"' || r == '\'' || r < utf8.RuneSelf && strings.IndexByte(stops, byte(r)) >= 0
}

// unescaped is the character that u0026 at i stands for.
func unescaped(s string, i int) (rune, bool) {
	if i+5 > len(s) || s[i] != 'u' {
		return 0, false
	}
	n, err := strconv.ParseUint(s[i+1:i+5], 16, 16)
	return rune(n), err == nil
}

// quotedEnd is where a string ends whose inside begins at i and whose first
// quote has n backslashes before it, and the place behind the closing quote.
// The two are the same when the text ends first, or the string around it.
func quotedEnd(s string, i, n int, quote byte, parts *jsonParts) (end, closed int) {
	for i < len(s) {
		k := backslashes(s, i)
		at := i + k
		if at == len(s) {
			break
		}
		if s[at] == '"' && quote != '"' && k%2 == 0 && parts.has(at) {
			return at, at
		}
		if s[at] == quote {
			switch quoteEnds(k, n) {
			case endsThis:
				return at - n, at + 1
			case endsOuter:
				if k%2 == 0 {
					return at, at
				}
				return i, i
			}
		}
		i = at + 1
	}
	return len(s), len(s)
}

const (
	endsNone = iota
	endsThis
	endsOuter
)

// quoteEnds says what a quote with k backslashes ends in a string whose own
// quotes have n: in JSON inside JSON a quote has 1, 3, 7 of them, and every
// string around takes half away.
func quoteEnds(k, n int) int {
	switch {
	case n%2 == 0 && k%2 == 0:
		return endsThis
	case n%2 == 0:
		return endsNone
	case k%2 == 0:
		return endsOuter
	}
	return quoteEnds(k/2, n/2)
}

// jsonParts says which places of a text are in JSON: all of them, or those of
// a line from where the JSON begins that it ends in.
type jsonParts struct {
	s     string
	asked bool
	whole bool
	// The line that was looked at last, and where its JSON begins.
	from, to, start int
}

// maxJSONStarts is how many places of a line are tried: a line of a log can
// have something in brackets before its JSON.
const maxJSONStarts = 6

var reJSONStart = regexp.MustCompile(`[{\[]\s*["{\[]`)

func (p *jsonParts) has(at int) bool {
	if !p.asked {
		p.asked = true
		p.whole = json.Valid([]byte(p.s))
	}
	if p.whole {
		return true
	}
	if at < p.from || at >= p.to {
		p.from = strings.LastIndexByte(p.s[:at], '\n') + 1
		p.to = len(p.s)
		if end := strings.IndexByte(p.s[at:], '\n'); end >= 0 {
			p.to = at + end + 1
		}
		p.start = p.to
		line := []byte(p.s[p.from:p.to])
		if json.Valid(line) {
			p.start = p.from
		} else {
			for _, m := range reJSONStart.FindAllIndex(line, maxJSONStarts) {
				if json.Valid(line[m[0]:]) {
					p.start = p.from + m[0]
					break
				}
			}
		}
	}
	return at >= p.start
}

var (
	rePort = regexp.MustCompile(`^(?:[0-9]{1,5}|%[dsv]|\$?\{[^{}]*\})(?:\\*[/?#]|$)`)
	// What stands for a password in a message or a template.
	rePlaceholder = regexp.MustCompile(`^(?:\$\{[^{}]*\}|\$[A-Za-z_]\w*|\{\{?[^{}]*\}?\}|%[sdvq]|<[^<>]*>|\*+|x+|\.+)$`)
	unescapeAngle = strings.NewReplacer(`\u003c`, "<", `\u003e`, ">")
)

// addressPasswords adds the password of an address scheme://user:password@host.
func addressPasswords(found []place, s string) []place {
	for _, slashes := range []string{"://", `:\/\/`} {
		wordEnd := 0
		for i := 0; ; {
			at := strings.Index(s[i:], slashes)
			if at < 0 {
				break
			}
			i += at + len(slashes)
			colon := strings.IndexAny(s[i:], ":/@?#\\ \t\r\n\"'`<>()")
			if colon < 0 || s[i+colon] != ':' {
				continue
			}
			if i >= wordEnd {
				wordEnd = addressEnd(s, i)
			}
			rest := s[i:wordEnd]
			if colon >= len(rest) || rePort.MatchString(rest[colon+1:]) {
				continue
			}
			if !strings.Contains(rest, "@") {
				i = wordEnd // nor has any other address in this word
				continue
			}
			// A password can have a slash, though it should be encoded: only
			// then the host is looked for behind the first one.
			if end := strings.IndexAny(rest, "/?#"); end >= 0 && strings.Contains(rest[:end], "@") {
				rest = rest[:end]
			}
			if last := strings.LastIndexByte(rest, '@'); last > colon+1 && !rePlaceholder.MatchString(unescapeAngle.Replace(rest[colon+1:last])) {
				found = append(found, place{i + colon + 1, i + last})
				i += last
			}
		}
	}
	return found
}

// addressEnd is where the word ends that an address at i is in. Of what a
// backslash can begin only a slash and the characters JSON writes as \u0026
// are part of one.
func addressEnd(s string, i int) int {
	for {
		i = valueEnd(s, i, "`", false)
		n := backslashes(s, i)
		if n == 0 || i+n == len(s) || s[i+n] != '/' {
			return i
		}
		i += n + 1
	}
}
