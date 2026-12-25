package llm

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// maxPEM is how far the end of a private key is looked for.
const maxPEM = 64 << 10

const (
	// A character of base64; JSON can write a slash as \/.
	pemChar = `(?:[A-Za-z0-9+/=]|\\+/)`
	// The headers that can stand before the base64.
	pemHeader = `(?:Proc-Type|DEK-Info|Version|Comment|Hash|Charset|MessageID): [^\r\n\\"]*`
	// Two strings that a program puts together, or lists.
	pemPlus = "\\\\*[\"'`][\\s+\\\\]*[\"'`]"
	pemJoin = "\\\\*[\"'`](?:\\\\+[rnt]|[\\s,+\\\\])*[\"'`]"
	// What a program or a tool puts between the lines.
	pemGap = "(?:\\\\+[rnt]|[\\s|>#*+,]|"
)

var (
	rePEMMark = regexp.MustCompile(`-----(?:BEGIN|END) [A-Z0-9 ]{0,40}PRIVATE KEY(?: BLOCK)?-----`)
	rePEMBody = regexp.MustCompile(pemChar + `{40}`)
	rePEMJoin = regexp.MustCompile(pemJoin)
	rePEMHead = regexp.MustCompile(pemHeader)
	// An escape, or a word with what may be its length.
	rePEMWord = regexp.MustCompile(`\\+[rnt]|` + pemChar + `+`)
	// What still reads as a key that is cut short: lines of base64 and the
	// headers before them, and at the end of the text a line that is only
	// begun, be it the last one. What comes next in a list need not belong to the
	// key: listedLines looks at it string by string.
	rePEMCut = regexp.MustCompile(`^(?:` + pemGap + pemPlus + `)*(?:` + pemHeader + `|` + pemChar + `{16,}))+` +
		`(?:` + pemGap + pemPlus + `)*(?:-[A-Z0-9 \-]*|[A-Za-z0-9+/=\\]*)$)?`)
	// From the end of a string of a list to the next one.
	rePEMNext = regexp.MustCompile("^(?:\\\\+[rnt]|\\s)*\\\\*[\"'`](?:\\\\+[rnt]|[\\s,+])*\\\\*[\"'`]")
	// A string that is a line of a key or a header, and one that is empty.
	rePEMString = regexp.MustCompile("^(?:\\\\+[rnt]|\\s)*(?:[A-Z][A-Za-z\\-]{3,}: [^\r\n\\\\\"'`]*|(" + pemChar + "+))?(?:\\\\+[rnt]|\\s)*")
	// The same in a line that has something before it.
	rePEMLine = regexp.MustCompile("^(?:[A-Z][A-Za-z\\-]{3,}: [^\r\n\\\\\"'`]*|(" + pemChar + "+))?")
	// The line behind a cut key that is only begun, at the end of a string.
	rePEMLastBegun = regexp.MustCompile("^(?:\\\\+[rnt]|\\s)+([A-Za-z0-9+/=]{1,15}|-[A-Z0-9 \\-]*)\\\\*[\"'`]")
	// The lines before the last one of a key, up to the end of the text.
	rePEMTail = regexp.MustCompile(`(?:^|\\+[rnt]|[^\\A-Za-z0-9+/=])(` + pemChar + `{16,}(?:` + pemGap + pemJoin + `)+` + pemChar + `{16,})*` +
		`(?:` + pemGap + pemJoin + `)+` + pemChar + `{1,15}){0,2}` + pemGap + pemJoin + `)*)$`)
	// The lines of a key from its first one on.
	rePEMLines = regexp.MustCompile(`^` + pemChar + `{16,}(?:` + pemGap + pemPlus + `)+` + pemChar + `{40,})*(?:` + pemGap + pemPlus + `)+[A-Za-z0-9+/]{1,63}={1,2})?`)
)

// pemStarts are pieces of what the base64 of a private key begins with, and
// how far from its beginning they stand: the numbers and names that come
// before the key itself in PKCS #8, PKCS #1, SEC 1 and OpenSSH. A certificate
// and a public key begin otherwise.
var pemStarts = []struct {
	text   string
	before int
}{
	{"IBADANBgkqhkiG9w0", 6}, {"IBAAKC", 6}, {"MHcCAQEE", 0}, {"MIGkAgEBBD", 0}, {"MIHcAgEBBE", 0},
	{"MIGHAgEAMBMGByqGSM49", 0}, {"MIG2AgEAMBAGByqGSM49", 0}, {"MC4CAQAwBQYDK2Vw", 0}, {"b3BlbnNzaC1rZXktdjE", 0},
}

// privateKeys adds the private keys written as PEM, with their headers, and
// what is left of one that is cut. A text that only speaks of the headers has
// none.
func privateKeys(found []place, s string) []place {
	marks := rePEMMark.FindAllStringIndex(s, -1)
	begins := func(n int) bool { return strings.HasPrefix(s[marks[n][0]:], "-----B") }
	last := 0 // where what is not looked at yet begins
	for n := 0; n < len(marks); n++ {
		from, to := marks[n][0], marks[n][1]
		if !begins(n) {
			// The beginning of the key is cut off.
			if start := pemTail(s, last, from); start < from {
				found = appendPieces(found, s, start, to)
			}
			last = to
			continue
		}
		stop, whole := len(s), false
		if n+1 < len(marks) {
			stop = marks[n+1][0]
			whole = !begins(n+1) && stop-to <= maxPEM
		}
		body := s[to:min(stop, to+maxPEM)]
		last = to
		if whole && isKeyBody(body) {
			n++
			last = marks[n][1]
			found = appendPieces(found, s, from, last)
			continue
		}
		cut := cutKey(body)
		if cut > 0 {
			last = to + cut
			found = appendPieces(found, s, from, last)
		}
		lines := listedLines(s[last : to+len(body)])
		if len(lines) == 0 && cut == 0 && !whole {
			lines = prefixedLines(s[max(0, from-maxLineBegin):from], body)
		}
		if len(lines) > 0 {
			found = append(found, place{from, to})
			for _, line := range lines {
				found = append(found, place{last + line.from, last + line.to})
			}
			last += lines[len(lines)-1].to
		}
		if cut == 0 && whole && pemTail(s, to, stop) == stop {
			for _, line := range fieldLines(body) {
				found = append(found, place{to + line.from, to + line.to})
			}
		}
	}
	plain, codes := withoutColours(s)
	tail, _ := tailLines(nil, plain)
	for _, p := range tail {
		found = codes.appendAround(found, p)
	}
	if len(codes) > 0 {
		// Without its code a word can stick to the line of a key.
		found, _ = tailLines(found, reColour.ReplaceAllStringFunc(s, func(code string) string { return strings.Repeat(" ", len(code)) }))
	}
	for _, start := range pemStarts {
		for i := 0; ; {
			at := strings.Index(s[i:], start.text)
			if at < 0 {
				break
			}
			from := i + at - start.before
			i += at + len(start.text)
			if from < 0 || start.before > 0 && s[from:from+3] != "MII" || !startsKey(s, from) {
				continue
			}
			lines := rePEMLines.FindString(s[from:min(len(s), from+maxPEM)])
			if rePEMBody.MatchString(lines) {
				found = appendPieces(found, s, from, from+len(lines))
				i = max(i, from+len(lines))
			}
		}
	}
	return found
}

// appendPieces adds a key without what stands between the strings it is put
// together from.
func appendPieces(found []place, s string, from, to int) []place {
	piece := from
	for _, join := range rePEMJoin.FindAllStringIndex(s[from:to], -1) {
		if from+join[0] > piece {
			found = append(found, place{piece, from + join[0]})
		}
		piece = from + join[1]
	}
	if piece == to {
		return found
	}
	return append(found, place{piece, to})
}

// pemTail is where the lines begin that end at to and read as the end of a
// key, or to when there are none. None is before from.
func pemTail(s string, from, to int) int {
	from = max(from, to-maxPEM)
	if m := rePEMTail.FindStringSubmatchIndex(s[from:to]); m != nil && isRandom(s[from+m[2]:to]) {
		return from + m[2]
	}
	return to
}

// cutKey is how much of body reads as a key that is cut short, 0 when nothing
// does.
func cutKey(body string) int {
	cut := rePEMCut.FindString(body)
	if !rePEMBody.MatchString(cut) {
		return 0
	}
	if m := rePEMLastBegun.FindStringSubmatchIndex(body[len(cut):]); m != nil {
		return len(cut) + m[3]
	}
	return len(cut)
}

// listedLines are the lines of a key that is cut short and written as a list
// of strings: those behind the string that body begins in, up to the first one
// that is no line of a key.
func listedLines(body string) []place {
	var key cutLines
	for at := 0; ; {
		next := rePEMNext.FindString(body[at:])
		if next == "" {
			break
		}
		at += len(next)
		m := rePEMString.FindStringSubmatchIndex(body[at:])
		to := at + m[1]
		end := to + backslashes(body, to)
		// The text ends in the string, or something else goes on in it: a
		// program that cuts a text can say so.
		cut := end == len(body) || strings.IndexByte("\"'`", body[end]) < 0
		if !key.add(body, at, m, cut) {
			break
		}
		at = to
	}
	return key.lines[:key.kept]
}

// maxLineBegin is how long what stands before each line of a key can be.
const maxLineBegin = 512

// prefixedLines are the lines of a key that is cut short when each has
// something before it, as in a numbered listing, the output of a search or one
// record for each line. before is what stands before the first line of the key,
// body what stands behind it.
func prefixedLines(before, body string) []place {
	_, second := lineEnd(body)
	if second < 0 {
		return nil
	}
	for _, prefix := range prefixesIn(before) {
		if lines, _ := linesBehind(prefix, body, second, false); len(lines) > 0 {
			return lines
		}
	}
	return nil
}

// prefixesIn are what may stand before a line of a key, when before is the
// text up to it. The line can be the first one of a string: which of the places
// it can begin at is right shows in the next line.
func prefixesIn(before string) (prefixes []string) {
	begins := []int{0}
	for i := 0; i < len(before); {
		n := backslashes(before, i)
		if at := i + n; at < len(before) && strings.IndexByte("\"'`", before[at]) >= 0 {
			i = at + 1
			begins = append(begins, i)
		} else if to := lineEndAt(before, i); to > i {
			i = to
			begins = append(begins, i)
		} else {
			i += max(n, 1)
		}
	}
	for _, begin := range begins[max(0, len(begins)-32):] {
		if begin < len(before) {
			prefixes = append(prefixes, before[begin:])
		}
	}
	return prefixes
}

var (
	// What stands before a checksum in base64.
	reSumName = regexp.MustCompile(`(?i)(?:sha-?[0-9]+|integrity|digest|checksum|hash|etag)[^A-Za-z0-9]*$`)
	// How pictures, fonts and documents begin in base64, and the word before.
	rePicture  = regexp.MustCompile(`base64,|(?:iVBORw0KGgo|/9j/|R0lGOD|UklGR|PHN2Zy|PD94bW|AAABAA|d09GM|T1RUTw|AAEAAAA|JVBERi0)`)
	reBoundary = regexp.MustCompile(`^-----(?:BEGIN ([A-Z0-9 ]{1,40})|END )`)
	reOtherEnd = regexp.MustCompile(`^-----(BEGIN|END) [A-Z0-9 ]{0,40}-----`)
)

// reColour is a colour or the like as a terminal is told it, written as it is
// or as a string has it.
var reColour = regexp.MustCompile(`(?:\x1b|\\+(?:u001[bB]|x1[bB]|033))\[[0-9;]*[mK]`)

// colours are the codes that were taken out of a text: at is where each of them
// stood in what is left, past how long it is together with those before it.
type colours []struct{ at, past int }

// withoutColours is s without its codes. They stand between what a line begins
// with and the rest, and one line can have other ones than the next.
func withoutColours(s string) (plain string, codes colours) {
	if !strings.Contains(s, "\x1b[") && !strings.Contains(s, "1b[") && !strings.Contains(s, "1B[") && !strings.Contains(s, "033[") {
		return s, nil
	}
	var b strings.Builder
	from, past := 0, 0
	for _, m := range reColour.FindAllStringIndex(s, -1) {
		b.WriteString(s[from:m[0]])
		from = m[1]
		past += m[1] - m[0]
		codes = append(codes, struct{ at, past int }{b.Len(), past})
	}
	b.WriteString(s[from:])
	return b.String(), codes
}

// appendAround adds what p, a place in the text without the codes, is in the
// text with them. The codes in it stay.
func (c colours) appendAround(found []place, p place) []place {
	n := sort.Search(len(c), func(i int) bool { return c[i].at > p.from })
	past := 0
	if n > 0 {
		past = c[n-1].past
	}
	for ; n < len(c) && c[n].at < p.to; n++ {
		if c[n].at > p.from {
			found = append(found, place{p.from + past, c[n].at + past})
		}
		p.from, past = c[n].at, c[n].past
	}
	return append(found, place{p.from + past, p.to + past})
}

// maxOther is how far behind its first line the lines of a certificate are
// still taken for its own.
const maxOther = 16 << 10

// wideRuns are the places of base64 as wide as a line of a key, or more; which
// it is, isKeyWide says. A slash can have backslashes before it. Every text that
// is logged is read here, so this is no expression.
func wideRuns(s string) (runs [][]int) {
	from, size := 0, 0
	for i := 0; i <= len(s); i++ {
		to := i // behind the backslashes
		for to < len(s) && s[to] == '\\' {
			to++
		}
		if to < len(s) && (s[to] == '/' || to == i && isBase64(s[i])) {
			if size == 0 {
				from = i
			}
			size++
			i = to
			continue
		}
		if size >= 64 {
			runs = append(runs, []int{from, i})
		}
		size, i = 0, max(i, to-1)
	}
	return runs
}

func isBase64(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '+' || c == '/'
}

// isKeyWide says whether a line is as wide as those of a key: 64 characters in
// PEM, 70 in the files of OpenSSH.
func isKeyWide(line string) bool {
	n := len(line) - strings.Count(line, `\`)
	return (n == 64 || n == 70) && isRandom(line)
}

// tailLines adds the lines of a private key whose first line is not in the
// text, as in the last lines of a log. Neighbouring lines that begin alike and
// go on with base64 as wide as that of a key are taken for one: two of them, or
// one with the last line of a key behind it. What stands before them must have
// a letter or a digit; a list or an indented text can be any data. A certificate
// that is named so, a checksum and a picture that begins there are none.
func tailLines(found []place, s string) (all []place, read int) {
	wide := wideRuns(s)
	for _, w := range wide {
		if w[0] > 0 && s[w[0]-1] == '\\' && strings.IndexByte("rnt", s[w[0]]) >= 0 {
			w[0]++ // the letter of an escape
		}
	}
	past := 0 // what is looked at
	// Where the last certificate or the like that has not ended begins.
	seen, other := 0, -maxOther
	stop := -1 // where the next line of PEM is
	for n, w := range wide {
		if w[0] < past || !isKeyWide(s[w[0]:w[1]]) {
			continue
		}
		behind := s[w[1]:min(len(s), w[1]+maxPEM)]
		if n+1 < len(wide) {
			// Without a line end before the next one there is none to follow.
			behind = s[w[1]:min(len(s), wide[n+1][0])]
		}
		if at, _ := lineEnd(behind); at < 0 {
			continue
		}
		for {
			at := strings.Index(s[seen:w[0]], "-----")
			if at < 0 {
				seen = max(seen, w[0]-len("-----"))
				break
			}
			seen += at
			m := reBoundary.FindStringSubmatch(s[seen:min(w[0], seen+64)])
			if m == nil {
				seen++
				continue
			}
			other = -maxOther
			if m[1] != "" && !strings.Contains(m[1], "PRIVATE") {
				other = seen
			}
			seen += len(m[0])
		}
		if stop < w[1] {
			stop = len(s)
			if at := strings.Index(s[w[1]:], "-----"); at >= 0 {
				stop = w[1] + at
			}
		}
		before := s[max(0, w[0]-maxLineBegin):w[0]]
		body := s[w[1]:min(len(s), w[1]+maxPEM)]
		lines, end, n := prefixedTail(before, body, min(len(body), stop-w[1]))
		read += n
		if len(lines) > 0 {
			past = w[1] + lines[len(lines)-1].to
		}
		full := 1
		for full <= len(lines) && isKeyWide(s[w[1]+lines[full-1].from:w[1]+lines[full-1].to]) {
			full++
		}
		private := strings.Contains(end, "PRIVATE")
		if !private && (full < 2 || end != "" || w[0]-other < maxOther) || isOtherData(before, s[w[0]:w[1]]) {
			continue
		}
		if !private && arePaths(s[w[1]:], s[w[0]:w[1]], lines[:full-1]) {
			continue
		}
		found = append(found, place{w[0], w[1]})
		for _, line := range lines {
			found = append(found, place{w[1] + line.from, w[1] + line.to})
		}
	}
	return found, read
}

// prefixedTail is prefixedLines up to stop, where the next line of PEM is, and
// that line when it is right behind the last of them.
func prefixedTail(before, body string, stop int) (lines []place, end string, read int) {
	_, second := lineEnd(body)
	if second < 0 || second > stop {
		return nil, "", 0
	}
	for _, prefix := range prefixesIn(before) {
		if !strings.ContainsFunc(prefix, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			continue
		}
		var n int
		lines, n = linesBehind(prefix, body[:stop], second, true)
		read += n
		at := 0
		if len(lines) > 0 {
			at = lines[len(lines)-1].to
		}
		if _, next := lineEnd(body[at:]); next >= 0 {
			at += next
			if size := samePrefix(prefix, body[at:]); size >= 0 {
				at += size
				end = reOtherEnd.FindString(body[at:min(len(body), at+64)])
			}
		}
		if len(lines) > 0 || end != "" {
			return lines, end, read
		}
	}
	return nil, "", read
}

// isOtherData says whether wide lines are something else than a key by what
// they begin with or what stands before them.
func isOtherData(before, line string) bool {
	return reSumName.MatchString(before) || rePicture.MatchString(before) || rePicture.MatchString(line[:16])
}

var rePathWord = regexp.MustCompile(`^(?:[A-Z]?[a-z]+|[A-Z]+|[0-9]+){0,3}$`)

// isPath says whether line reads as a path: names between slashes, of which one
// may be an id.
func isPath(line string) bool {
	names := strings.Split(strings.ReplaceAll(line, `\`, ""), "/")
	ids := 0
	for _, name := range names {
		if !rePathWord.MatchString(name) {
			ids++
		}
	}
	return len(names) > 3 && ids <= 1 && !strings.Contains(line, "+")
}

// arePaths says whether first and the lines in body behind it are paths that
// begin alike, down to a slash. Their width alone makes no key of them.
func arePaths(body, first string, lines []place) bool {
	if !isPath(first) || strings.HasPrefix(body, "=") {
		return false
	}
	for _, line := range lines {
		next, same := body[line.from:line.to], 0
		for same < min(len(first), len(next)) && first[same] == next[same] {
			same++
		}
		if !isPath(next) || strings.LastIndexByte(first[:same], '/') < 6 {
			return false
		}
		first = next
	}
	return true
}

// linesBehind are the lines of a cut key in body from at on, up to the first
// one that does not begin like prefix or is no line of a key. The headers of a
// key can be among them. In its tail only one line in a row can be empty or
// something else: a beginning that fits every line would have the whole text
// read for each of them. read is how many lines were looked at.
func linesBehind(prefix, body string, at int, tail bool) (lines []place, read int) {
	var key cutLines
	other := false // the line before is an empty one, or none of a key
	for {
		read++
		size := samePrefix(prefix, body[at:])
		from, next := lineEnd(body[at:]) // an expression takes longer the more text it is given
		if size >= 0 {
			at += size
			if from -= size; from < 0 { // what stands before it has a line end
				from, _ = lineEnd(body[at:])
			}
			line := body[at:]
			if from >= 0 {
				line = line[:from]
			}
			m := rePEMLine.FindStringSubmatchIndex(line)
			if tail && m[2] < 0 && other {
				break
			}
			other = m[2] < 0
			to := at + m[1]
			end := to + backslashes(body, to)
			// A code for the terminal can stand behind the line.
			cut := end == len(body) || end == to && strings.IndexByte("\"'` \t\r\n\x1b", body[end]) < 0
			if !key.add(body, at, m, cut) {
				break
			}
			at = to
			from, next = lineEnd(body[at:])
		}
		// The end of a record can stand on a line of its own.
		if next < 0 || size < 0 && strings.ContainsFunc(body[at:at+from], unicode.IsLetter) {
			break
		}
		at += next
	}
	return key.lines[:key.kept], read
}

// lineEnd is where the first line of s ends and where the next one begins, or -1
// and -1.
func lineEnd(s string) (from, to int) {
	for i := 0; i < len(s); {
		if to := lineEndAt(s, i); to > i {
			return i, to
		}
		i += max(backslashes(s, i), 1)
	}
	return -1, -1
}

// lineEndAt is where the line ends that stand in s at i end, those among them
// that a string has as \n, or i when there are none.
func lineEndAt(s string, i int) int {
	for i < len(s) {
		n := backslashes(s, i)
		switch {
		case n == 0 && (s[i] == '\r' || s[i] == '\n'):
			i++
		case n > 0 && i+n < len(s) && (s[i+n] == 'r' || s[i+n] == 'n'):
			i += n + 1
		default:
			return i
		}
	}
	return i
}

// samePrefix is how much of s is prefix with other numbers, other ids of
// as many hexadecimal digits and other spaces, -1 when s does not begin so. A
// search marks the lines around what it found with - in place of :.
func samePrefix(prefix, s string) int {
	digit := func(c byte) bool { return '0' <= c && c <= '9' }
	skip := func(s string, i int, of func(byte) bool) int {
		for i < len(s) && of(s[i]) {
			i++
		}
		return i
	}
	space := func(c byte) bool { return c == ' ' }
	hex := func(c byte) bool { return digit(c) || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F' }
	i, j := 0, 0
	for {
		i, j = skip(prefix, i, space), skip(s, j, space)
		if i == 0 || !hex(prefix[i-1]) {
			if to, end := skip(prefix, i, hex), skip(s, j, hex); to-i >= 4 && to-i == end-j {
				i, j = to, end
				continue
			}
		}
		switch {
		case i == len(prefix):
			return j
		case j == len(s):
			return -1
		case digit(prefix[i]) && digit(s[j]):
			i, j = skip(prefix, i, digit), skip(s, j, digit)
		case prefix[i] == s[j] || prefix[i] == ':' && s[j] == '-':
			i, j = i+1, j+1
		default:
			return -1
		}
	}
}

// cutLines are the lines of a key that is cut short, as they are read.
type cutLines struct {
	lines []place
	kept  int  // lines up to the last one that is of a key for certain
	full  bool // the line before is a whole one: the last line can be short
}

// add takes what stands in body at from, where m is a match with the line
// itself as its group. cut says that the line is cut off there. The result is
// false when the key ends here.
func (k *cutLines) add(body string, from int, m []int, cut bool) bool {
	to := from + m[1]
	if isFieldName(body[to:]) {
		return false
	}
	if to > from {
		k.lines = append(k.lines, place{from, to})
	}
	if m[2] < 0 {
		return true // a header, or nothing: what follows says whose it is
	}
	before := k.full
	line := body[from+m[2] : from+m[3]]
	size, random := len(line), isRandom(line)
	k.full = size >= 40 && random
	// A piece of a line need not have a digit.
	random = random || before && cut && isRandom(line+"0")
	last := before && strings.HasSuffix(line, "=")
	ends := to+backslashes(body, to) == len(body)
	// Behind a whole line a short one is the last, and at the end of the text a
	// line is only begun.
	if !k.full && !last && !(before && ends) && !(size >= 16 && random && (before || cut)) {
		return false
	}
	k.kept = len(k.lines)
	return !cut
}

// isKeyBody says whether what stands between the first and the last line of a
// key is one, and not a text about these lines or the fields of an object.
func isKeyBody(body string) bool {
	if !rePEMBody.MatchString(body) || strings.Contains(rePEMJoin.ReplaceAllString(body, " "), `"`) {
		return false
	}
	body = rePEMHead.ReplaceAllString(body, " ")
	var long strings.Builder
	var words, short, size int // letters in short words, and in the last two
	for _, word := range rePEMWord.FindAllString(body, -1) {
		switch {
		case strings.Trim(word, `\rnt`) == "": // an escape
		case len(word) < 16:
			words += len(word)
			short, size = size, len(word)
		default:
			long.WriteString(word)
			short, size = 0, 0
		}
	}
	words -= short + size
	// Numbers of lines or times can stand before the lines of a key. A hash
	// among words is a hash.
	return words == 0 || isRandom(long.String()) && words <= long.Len()
}

// fieldLines are the lines of a key that has each of them in a field of its
// own.
func fieldLines(body string) []place {
	var lines []place
	full := false // the line before is one: the last line can be short
	for _, w := range rePEMWord.FindAllStringIndex(body, -1) {
		if w[1]-w[0] < 16 {
			continue
		}
		before := full
		full = w[1]-w[0] >= 40
		if (full || before) && isRandom(body[w[0]:w[1]]) && !isFieldName(body[w[1]:]) {
			lines = append(lines, place{w[0], w[1]})
		}
	}
	return lines
}

// isFieldName says whether what stands before rest is the name of a field.
func isFieldName(rest string) bool {
	rest = strings.TrimLeft(rest, `\`)
	return rest != "" && (rest[0] == '"' || rest[0] == '\'') && strings.HasPrefix(strings.TrimLeft(rest[1:], " \t\r\n\f"), ":")
}

// isRandom says whether s has small letters, capitals and digits, as base64
// of some length does and a hash does not.
func isRandom(s string) bool {
	return strings.ContainsAny(s, "abcdefghijklmnopqrstuvwxyz") && strings.ContainsAny(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") && strings.ContainsAny(s, "0123456789")
}
