package llm

import (
	"regexp"
	"slices"
	"strings"
)

// redacted stands where a secret was.
const redacted = "***"

// RedactSecrets is s without what must not reach a log or a collector:
// private keys, keys of the forms their providers give them, JSON web tokens,
// passwords in addresses, bearer tokens, and values given to the names of
// keys. A person has to read what is left, so a string that is only long and
// random stays: it may be a commit or the id of a request.
//
// Only the inside of a string changes in a text that is JSON, or in a line
// that is or ends in it, so it stays JSON. A second pass changes nothing.
//
// The program has a second list of forms, in internal/secretscan, which this
// module cannot import. A test there runs every form of that list through
// RedactSecrets.
func RedactSecrets(s string) string { return sanitizeSecrets(s) }

// Bare provider key material that can be echoed back in error bodies:
// OpenAI/OpenRouter (sk-, sk-or-v1-), Anthropic (sk-ant-), Google (AIza…),
// GitHub (ghp_/gho_/github_pat_), GitLab, npm, Hugging Face, Groq, xAI.
var reBareKey = regexp.MustCompile(`\b(sk-[A-Za-z0-9_\-]{8,}|AIza[A-Za-z0-9_\-]{20,}|gh[pousr]_[A-Za-z0-9]{20,}|(?:github_pat_|glpat-|npm_|hf_|gsk_|xai-)[A-Za-z0-9_\-]{20,})\b`)

// maxPasses bounds how often a text is gone over. What a pass hides can bring
// together what the next one reads as a value; a text without a secret takes
// one pass, one with secrets nearly always two.
const maxPasses = 8

// sanitizeSecrets removes key material from strings before they land in
// llm_log.jsonl. The forms go first: the rules by name take a value up to a
// space, and a private key has some.
func sanitizeSecrets(s string) string {
	for range maxPasses {
		before := s
		s = hide(s, secretForms(s))
		s = hide(s, namedValues(s))
		if s == before {
			break
		}
	}
	return s
}

// place is a part of a text that is a secret.
type place struct{ from, to int }

// hide is s with one mark for all places that touch each other.
func hide(s string, found []place) string {
	if len(found) == 0 {
		return s
	}
	slices.SortFunc(found, func(a, b place) int { return a.from - b.from })
	var b strings.Builder
	done := 0
	for i, p := range found {
		if i == 0 || p.from > done {
			b.WriteString(s[done:p.from])
			b.WriteString(redacted)
		}
		done = max(done, p.to)
	}
	b.WriteString(s[done:])
	return b.String()
}

// keyForm is keys that begin with one of some prefixes and go on with at
// least size characters of a kind.
type keyForm struct {
	prefixes []string
	// body is what the key consists of. Letters and digits are the least of
	// it: behind enough of them - and _ belong to the key too.
	body charset
	size int
	// mixed: a word can begin so too. A key has digits among letters, or
	// capitals among small ones.
	mixed bool
}

type charset [256]bool

func charsetOf(extra string) charset {
	var c charset
	for _, b := range []byte("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ" + extra) {
		c[b] = true
	}
	return c
}

var (
	alnumSet  = charsetOf("")
	wordSet   = charsetOf("_-")
	dottedSet = charsetOf("_-.")
	base64Set = charsetOf("+/=")
)

// keyForms has the lengths a little below the real ones: a key that lost a
// character is still one.
var keyForms = []keyForm{
	// Providers of models.
	{[]string{"sk-ant-", "sk-proj-", "sk-svcacct-", "sk-admin-", "sk-or-v1-"}, wordSet, 16, false},
	{[]string{"sk-"}, wordSet, 32, true},
	{[]string{"AIza"}, wordSet, 20, false},
	{[]string{"GOCSPX-"}, wordSet, 20, true},
	{[]string{"ya29."}, dottedSet, 20, true},
	{[]string{"hf_", "api_org_", "r8_"}, alnumSet, 30, true},
	{[]string{"pplx-"}, alnumSet, 40, true},
	{[]string{"nvapi-"}, wordSet, 40, true},
	// Clouds. The ids of AWS have a rule of their own.
	{[]string{"ABSK"}, base64Set, 100, true},
	{[]string{"LTAI"}, alnumSet, 16, true},
	{[]string{"dop_v1_", "doo_v1_", "dor_v1_", "dapi"}, alnumSet, 32, true},
	{[]string{"hvs.", "hvb."}, wordSet, 40, true},
	{[]string{"sbp_"}, alnumSet, 32, true},
	{[]string{"sb_secret_"}, wordSet, 16, true},
	// Where code and packages are kept.
	{[]string{"ghp_", "gho_", "ghu_", "ghr_"}, alnumSet, 20, false},
	{[]string{"ghs_"}, dottedSet, 20, false},
	{[]string{"github_pat_"}, wordSet, 20, false},
	{[]string{"glpat-", "gloas-", "gldt-", "glrt-", "glrtr-", "glcbt-", "gljsrt-", "glptt-", "glft-", "glimt-",
		"glagent-", "glwt-", "glsoat-", "glffct-", "glhcat-", "GR1348941"}, dottedSet, 20, true},
	{[]string{"ATBB"}, alnumSet, 24, true},
	{[]string{"ATCTT3", "ATATT3"}, charsetOf("_-="), 40, false},
	{[]string{"npm_"}, alnumSet, 30, true},
	{[]string{"pypi-AgE"}, wordSet, 40, false},
	{[]string{"rubygems_"}, alnumSet, 32, true},
	{[]string{"dckr_pat_", "dckr_oat_"}, wordSet, 16, true},
	// Payments.
	{[]string{"sk_live_", "sk_test_", "sk_prod_", "rk_live_", "rk_test_", "rk_prod_"}, alnumSet, 10, false},
	{[]string{"whsec_"}, base64Set, 24, true},
	{[]string{"sq0atp-"}, wordSet, 20, false},
	{[]string{"shpat_", "shpca_", "shppa_", "shpss_"}, alnumSet, 32, true},
	// Messages.
	{[]string{"xoxb-", "xoxp-", "xoxa-", "xoxr-", "xoxs-", "xoxo-", "xoxe-", "xoxe.xoxb-", "xoxe.xoxp-", "xapp-", "xwfp-"}, wordSet, 16, false},
}

// The forms that are more than a prefix and one kind of characters.
var (
	reSendGrid = regexp.MustCompile(`^SG\.[\w\-]{16,}\.[\w\-]{30,}`)
	reJWT      = regexp.MustCompile(`^eyJ[\w\-]{8,}(?:\.[\w\-]*){2,4}`)
	// An id of AWS; a string of DNA can begin with the same letters.
	reAWSID = regexp.MustCompile(`^A(?:KIA|SIA|BIA|CCA)[A-Z0-9]{16}\b`)
	// Microsoft Entra: the mark stands after three characters of the secret.
	reEntra = regexp.MustCompile(`^[\w.~]{3}[0-9]Q~[\w.~\-]{30,}`)
	// An escape that ends in a letter or a digit, right before a key: \n and
	// \u0026 in JSON, %3D in an address, the colour of a terminal.
	reEscapeEnd = regexp.MustCompile(`(?:\\(?:[abefnrtv]|u[0-9A-Fa-f]{4}|x[0-9A-Fa-f]{2})|%[0-9A-Fa-f]{2}|\[[0-9;]{1,12}m)$`)
)

// secretForms finds what is a secret by its own form.
func secretForms(s string) []place {
	found := privateKeys(nil, s)
	found = addressPasswords(found, s)
	for _, f := range keyForms {
		for _, prefix := range f.prefixes {
			found = eachPrefix(found, s, prefix, func(at int) (int, bool) { return f.read(s, at+len(prefix)) })
		}
	}
	found = eachPrefix(found, s, "SG.", func(at int) (int, bool) {
		n := len(reSendGrid.FindString(s[at:]))
		return at + n, n > 0
	})
	found = eachPrefix(found, s, "eyJ", func(at int) (int, bool) {
		if n := len(strings.TrimRight(reJWT.FindString(s[at:]), ".")); n > 0 {
			return at + n, true
		}
		// No other token begins in the same part: it would have as few
		// parts behind it.
		return runEnd(s, at, &wordSet), false
	})
	for _, prefix := range []string{"AKIA", "ASIA", "ABIA", "ACCA"} {
		found = eachPrefix(found, s, prefix, func(at int) (int, bool) {
			id := reAWSID.FindString(s[at:])
			return at + len(id), id != "" && strings.Trim(id[4:], "ACGT") != ""
		})
	}
	for i := 0; ; {
		at := strings.Index(s[i:], "Q~")
		if at < 0 {
			break
		}
		from := i + at - 4
		i += at + 2
		if from >= 0 && startsKey(s, from) {
			if n := len(strings.TrimRight(reEntra.FindString(s[from:]), ".")); n > 0 {
				i = from + n
				found = append(found, place{keyStart(s, from), i})
			}
		}
	}
	for _, m := range reBareKey.FindAllStringIndex(s, -1) {
		found = append(found, place{keyStart(s, m[0]), m[1]})
	}
	return found
}

// read is where the key ends whose prefix ends at from, and whether it is one.
func (f *keyForm) read(s string, from int) (end int, ok bool) {
	end = runEnd(s, from, &f.body)
	if body := s[from:end]; len(body) < f.size || f.mixed && !isMixed(body) {
		return end, false
	}
	if !f.body['_'] && !f.body['/'] {
		// Unless it is a name with a value of its own.
		if tail := runEnd(s, end, &wordSet); tail == len(s) || s[tail] != '=' {
			end = tail
		}
	}
	for f.body['.'] && s[end-1] == '.' {
		end-- // of the sentence
	}
	return end, true
}

// runEnd is where the characters of a kind end that begin at i. A slash can
// be written \/ in JSON.
func runEnd(s string, i int, kind *charset) int {
	for i < len(s) {
		if kind[s[i]] {
			i++
		} else if n := backslashes(s, i); n > 0 && kind['/'] && i+n < len(s) && s[i+n] == '/' {
			i += n + 1
		} else {
			break
		}
	}
	return i
}

// backslashes is how many of them stand at i.
func backslashes(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == '\\' {
		n++
	}
	return n
}

// eachPrefix adds the keys that begin with prefix. end says how far what
// begins at a place was read and whether it is a key; no other one with this
// prefix begins in what was read.
func eachPrefix(found []place, s, prefix string, end func(at int) (int, bool)) []place {
	for i := 0; ; {
		at := strings.Index(s[i:], prefix)
		if at < 0 {
			return found
		}
		at += i
		i = at + len(prefix)
		if !startsKey(s, at) {
			continue
		}
		to, ok := end(at)
		if ok {
			found = append(found, place{keyStart(s, at), to})
		}
		i = max(i, to)
	}
}

// startsKey says whether a word can begin at i: no letter or digit is before
// it, or one that belongs to an escape.
func startsKey(s string, i int) bool {
	return i == 0 || !alnumSet[s[i-1]] || reEscapeEnd.MatchString(s[max(0, i-16):i])
}

// keyStart is i, or the place behind it when the letter at i ends an escape:
// \npm_ can be a line that begins with pm_, and the escape has to stay whole.
func keyStart(s string, i int) int {
	n := 0
	for n < i && s[i-1-n] == '\\' {
		n++
	}
	if n%2 == 1 && strings.IndexByte("bfnrt", s[i]) >= 0 {
		return i + 1
	}
	return i
}

// isMixed says whether s has two of small letters, capitals and digits.
func isMixed(s string) bool {
	var small, capital, digit int
	for i := range len(s) {
		switch c := s[i]; {
		case c >= 'a' && c <= 'z':
			small = 1
		case c >= 'A' && c <= 'Z' && i > 0:
			capital = 1
		case c >= '0' && c <= '9':
			digit = 1
		}
	}
	return small+capital+digit > 1
}
