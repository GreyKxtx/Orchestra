package llm

import (
	"regexp"
	"strings"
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
	// What stands behind the name of a field.
	reFieldName = regexp.MustCompile(`^\\*["']\s*:`)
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
		if lines := listedLines(s[last : to+len(body)]); len(lines) > 0 {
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
	var lines []place
	kept := 0     // lines up to the last one that is of a key for certain
	full := false // the line before is a whole one: the last line can be short
	for at := 0; ; {
		next := rePEMNext.FindString(body[at:])
		if next == "" {
			break
		}
		at += len(next)
		m := rePEMString.FindStringSubmatchIndex(body[at:])
		from, to := at, at+m[1]
		end := to + backslashes(body, to)
		// The text ends in the string, or something else goes on in it: a
		// program that cuts a text can say so.
		cut := end == len(body) || strings.IndexByte("\"'`", body[end]) < 0
		if reFieldName.MatchString(body[to:]) {
			break
		}
		at = to
		if to > from {
			lines = append(lines, place{from, to})
		}
		if m[2] < 0 {
			continue // a header, or nothing: what follows says whose it is
		}
		before := full
		line := body[from+m[2] : from+m[3]]
		size, random := len(line), isRandom(line)
		full = size >= 40 && random
		// A piece of a line need not have a digit.
		random = random || before && cut && isRandom(line+"0")
		last := before && strings.HasSuffix(line, "=")
		// Behind a whole line a short one is the last, and at the end of the
		// text a line is only begun.
		if !full && !last && !(before && end == len(body)) && !(size >= 16 && random && (before || cut)) {
			break
		}
		kept = len(lines)
		if cut {
			break
		}
	}
	return lines[:kept]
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
		if (full || before) && isRandom(body[w[0]:w[1]]) && !reFieldName.MatchString(body[w[1]:]) {
			lines = append(lines, place{w[0], w[1]})
		}
	}
	return lines
}

// isRandom says whether s has small letters, capitals and digits, as base64
// of some length does and a hash does not.
func isRandom(s string) bool {
	return strings.ContainsAny(s, "abcdefghijklmnopqrstuvwxyz") && strings.ContainsAny(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") && strings.ContainsAny(s, "0123456789")
}
