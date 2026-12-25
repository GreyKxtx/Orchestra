package secretscan

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/orchestra/orchestra/internal/execpolicy"
)

// key is a form of keys that begins with a fixed prefix.
type key struct {
	kind   string
	prefix string
	rest   *regexp.Regexp // what follows the prefix
	must   func(string) bool
	known  bool              // its provider or a public list of rules says that keys look so
	sure   func(string) bool // of a known form: what else must be true to be certain; nil is nothing
	named  bool              // the prefix is a name, not a part of the key; it stays
}

func compiled(kind, prefix, rest string, must func(string) bool) key {
	return key{kind: kind, prefix: prefix, rest: regexp.MustCompile("^(?:" + rest + ")"), must: must}
}

// form is for a prefix no word begins with.
func form(kind, prefix, rest string) key {
	k := compiled(kind, prefix, rest, func(string) bool { return true })
	k.known = true
	return k
}

// mixedForm is for a prefix that a word may have: what follows has letters and
// digits, or capitals among small letters.
func mixedForm(kind, prefix, rest string) key {
	k := form(kind, prefix, rest)
	k.must = isMixed
	return k
}

// randomForm is for a prefix that names of many words have.
func randomForm(kind, prefix, rest string) key {
	k := form(kind, prefix, rest)
	k.must = hasRandomTail
	return k
}

// guessedForm is for a form no source describes: such a key is hidden, but
// nobody should be told for certain that it is one.
func guessedForm(kind, prefix, rest string) key {
	return compiled(kind, prefix, rest, hasRandomTail)
}

func afterName(kind, name, rest string) key {
	k := compiled(kind, name, rest, isMixed)
	k.named = true
	return k
}

// keys are the forms that are known. The lengths are lower bounds below the
// real ones: a key that grew or lost a character must still be hidden. A
// longer prefix stands before the shorter one it begins with.
var keys = []key{
	// Providers of models.
	form("anthropic", "sk-ant-", `[\w\-]{16,}`),
	form("openai", "sk-proj-", `[\w\-]{16,}`),
	form("openai", "sk-svcacct-", `[\w\-]{16,}`),
	form("openai", "sk-admin-", `[\w\-]{16,}`),
	form("openai", "sk-", `[A-Za-z0-9]{16,}T3BlbkFJ[A-Za-z0-9]{16,}`),
	form("openrouter", "sk-or-v1-", `[\w\-]{16,}`),
	guessedForm("model_key", "sk-", `[\w\-]{20,}`),
	form("google", "AIza", `[\w\-]{20,}`),
	guessedForm("groq", "gsk_", `[A-Za-z0-9]{40,}`),
	guessedForm("xai", "xai-", `[\w\-]{40,}`),
	mixedForm("huggingface", "hf_", `[A-Za-z0-9]{30,}[\w\-]*`),
	mixedForm("huggingface", "api_org_", `[A-Za-z0-9]{30,}`),
	mixedForm("replicate", "r8_", `[A-Za-z0-9]{30,}`),
	mixedForm("perplexity", "pplx-", `[A-Za-z0-9]{40,}`),
	randomForm("nvidia", "nvapi-", `[\w\-]{40,}`),

	// Clouds.
	awsID("AKIA"),
	awsID("ASIA"),
	awsID("ABIA"),
	awsID("ACCA"),
	mixedForm("aws", "ABSK", `[A-Za-z0-9+/]{100,}={0,2}`),
	compiled("google", "GOCSPX-", `[\w\-]{24,}`, isMixed),
	guessedForm("google", "ya29.", `[\w\-.]{40,}`),
	afterName("azure", "AccountKey=", `[A-Za-z0-9+/]{40,}={0,2}`),
	mixedForm("alibaba", "LTAI", `[A-Za-z0-9]{16,}`),
	form("digitalocean", "dop_v1_", `[a-f0-9]{32,}`),
	form("digitalocean", "doo_v1_", `[a-f0-9]{32,}`),
	form("digitalocean", "dor_v1_", `[a-f0-9]{32,}`),
	form("databricks", "dapi", `[a-f0-9]{32,}`),
	randomForm("vault", "hvs.", `[\w\-]{40,}`),
	randomForm("vault", "hvb.", `[\w\-]{40,}`),
	mixedForm("supabase", "sbp_", `[A-Za-z0-9]{32,}`),
	mixedForm("supabase", "sb_secret_", `[A-Za-z0-9\-]{16,}[\w\-]*`),

	// Where code and packages are kept.
	form("github", "github_pat_", `\w{20,}`),
	form("github", "ghp_", `[A-Za-z0-9]{20,}`),
	form("github", "gho_", `[A-Za-z0-9]{20,}`),
	form("github", "ghu_", `[A-Za-z0-9]{20,}`),
	form("github", "ghs_", `[\w\-.]{20,}`),
	form("github", "ghr_", `[A-Za-z0-9]{20,}`),
	gitlab("glpat-"), gitlab("gloas-"), gitlab("gldt-"), gitlab("glrt-"), gitlab("glrtr-"), gitlab("glcbt-"),
	gitlab("gljsrt-"), gitlab("glptt-"), gitlab("glft-"), gitlab("glimt-"), gitlab("glagent-"), gitlab("glwt-"),
	gitlab("glsoat-"), gitlab("glffct-"), gitlab("glhcat-"), gitlab("GR1348941"),
	mixedForm("bitbucket", "ATBB", `[A-Za-z0-9]{24,}`),
	form("bitbucket", "ATCTT3", `[\w\-=]{40,}`),
	form("atlassian", "ATATT3", `[\w\-=]{40,}`),
	mixedForm("npm", "npm_", `[A-Za-z0-9]{30,}[\w\-]*`),
	form("pypi", "pypi-AgE", `[\w\-]{40,}`),
	form("gems", "rubygems_", `[a-f0-9]{32,}`),
	mixedForm("docker", "dckr_pat_", `[\w\-]{16,}`),
	mixedForm("docker", "dckr_oat_", `[\w\-]{16,}`),

	// Payments.
	form("stripe", "sk_live_", `[A-Za-z0-9]{10,}`),
	form("stripe_test", "sk_test_", `[A-Za-z0-9]{10,}`),
	form("stripe", "sk_prod_", `[A-Za-z0-9]{10,}`),
	form("stripe", "rk_live_", `[A-Za-z0-9]{10,}`),
	form("stripe_test", "rk_test_", `[A-Za-z0-9]{10,}`),
	form("stripe", "rk_prod_", `[A-Za-z0-9]{10,}`),
	mixedForm("stripe", "whsec_", `[A-Za-z0-9+/]{24,}=*`),
	form("square", "sq0atp-", `[\w\-]{20,}`),
	guessedForm("square", "sq0csp-", `[\w\-]{40,}`),
	form("shopify", "shpat_", `[A-Fa-f0-9]{32,}`),
	form("shopify", "shpca_", `[A-Fa-f0-9]{32,}`),
	form("shopify", "shppa_", `[A-Fa-f0-9]{32,}`),
	form("shopify", "shpss_", `[A-Fa-f0-9]{32,}`),
	guessedForm("braintree", "access_token$", `(?:production|sandbox)\$[a-z0-9]{12,}\$[a-f0-9]{32,}`),
	guessedForm("yookassa", "live_", `[\w\-]{40,}`),
	guessedForm("yookassa", "test_", `[\w\-]{40,}`),

	// Messages.
	form("slack", "xoxb-", `[A-Za-z0-9\-]{20,}`),
	form("slack", "xoxp-", `[A-Za-z0-9\-]{20,}`),
	form("slack", "xoxa-", `[A-Za-z0-9\-]{16,}`),
	form("slack", "xoxr-", `[A-Za-z0-9\-]{16,}`),
	form("slack", "xoxs-", `[A-Za-z0-9\-]{20,}`),
	form("slack", "xoxo-", `[A-Za-z0-9\-]{20,}`),
	form("slack", "xoxe-", `[A-Za-z0-9\-]{20,}`),
	form("slack", "xoxe.xox", `[bp]-[A-Za-z0-9\-]{20,}`),
	form("slack", "xapp-", `[A-Za-z0-9\-]{20,}`),
	form("slack", "xwfp-", `[A-Za-z0-9\-]{20,}`),
	form("sendgrid", "SG.", `[\w\-]{16,}\.[\w\-]{30,}`),
	guessedForm("mailgun", "key-", `[a-f0-9]{32}\b`),

	form("jwt", "eyJ", `[\w\-]{8,}(?:\.[\w\-]*){2,4}`),

	afterName("bearer", "Bearer ", `[\w.~+/\-]{16,}=*`),
	afterName("bearer", "bearer ", `[\w.~+/\-]{16,}=*`),
	afterName("bearer", "Basic ", `[\w.~+/\-]{16,}=*`),
	{kind: "bearer", prefix: "basic ", rest: regexp.MustCompile(`^[\w.~+/\-]{16,}=*`), must: hasRandomTail, named: true},
}

// awsID is an id of an AWS credential. Four letters begin a word or a string
// of DNA too: only an id with a digit is certain.
func awsID(prefix string) key {
	k := form("aws_id", prefix, `[A-Z0-9]{16}\b`)
	k.must = func(rest string) bool { return strings.Trim(rest, "ACGT") != "" }
	k.sure = func(rest string) bool { return strings.ContainsAny(rest, "0123456789") }
	return k
}

func gitlab(prefix string) key { return mixedForm("gitlab", prefix, `[\w\-.]{20,}`) }

// appendPrefixed adds the keys that a prefix gives away.
func appendPrefixed(found []span, text string) []span {
	for _, k := range keys {
		for i := 0; ; {
			at := strings.Index(text[i:], k.prefix)
			if at < 0 {
				break
			}
			start := i + at
			i = start + len(k.prefix)
			if !startsWord(text, start) {
				continue
			}
			rest := k.rest.FindString(text[i:])
			from := start
			if k.named {
				from = i
			}
			// What is no key as a whole has none inside: go on behind it.
			i += len(rest)
			if rest == "" && k.kind == "jwt" {
				// No token begins in the same part: it would have as few
				// parts behind it.
				for i < len(text) && (isWordByte(text[i]) || text[i] == '-') {
					i++
				}
			}
			if rest != "" && k.must(rest) {
				found = append(found, span{start: from, end: i, kind: k.kind, prefix: start + len(k.prefix) - from, known: k.known && (k.sure == nil || k.sure(rest)), example: saysExample(rest)})
			}
		}
	}
	return found
}

var reEntra = regexp.MustCompile(`^[\w.~]{3}[0-9]Q~[\w.~\-]{30,}`)

// appendEntra adds the client secrets of Microsoft Entra: their mark, a digit
// and "Q~", stands after three characters of the secret.
func appendEntra(found []span, text string) []span {
	for i := 0; ; {
		at := strings.Index(text[i:], "Q~")
		if at < 0 {
			return found
		}
		start := i + at - 4
		i += at + 2
		if start < 0 || !startsWord(text, start) {
			continue
		}
		if secret := reEntra.FindString(text[start:]); secret != "" {
			i = start + len(secret)
			found = append(found, span{start: start, end: i, kind: "azure", known: true, example: saysExample(secret)})
		}
	}
}

// isMixed says whether s has two of small letters, capitals inside, and digits.
func isMixed(s string) bool {
	small, capital, digit := false, false, false
	for i := range len(s) {
		small = small || s[i] >= 'a' && s[i] <= 'z'
		capital = capital || i > 0 && isCapital(s[i])
		digit = digit || isDigit(s[i])
	}
	return small && capital || digit && (small || capital)
}

var reUUIDInside = regexp.MustCompile(`[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}`)

// hasRandomTail says whether s, or a long part of it, is no name.
func hasRandomTail(s string) bool {
	if isRandom(s) || reUUIDInside.MatchString(s) {
		return true
	}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune("-_.$", r) }) {
		if len(part) < minTail {
			continue
		}
		if c := count(part); c.digit > 0 && c.small+c.capital > 0 && (isHex(part) || c.turned() && !c.wordy()) {
			return true
		}
	}
	return false
}

// startsWord says whether a word can begin at i: behind something that is no
// letter or digit, or behind an escape.
func startsWord(text string, i int) bool {
	if i == 0 || !isLetter(text[i-1]) && !isDigit(text[i-1]) {
		return true
	}
	for n := 1; n <= 5 && n < i; n++ {
		if escapeLen(text, i-n) == n {
			return true
		}
	}
	return false
}

// escapeLen is how many letters and digits at i end an escape that began
// before them: "\n" and "\u0026" in a literal, "%3D" in an address, the colour
// of a terminal.
func escapeLen(text string, i int) int {
	hex := func(from, n int) bool { return from+n <= len(text) && isHex(text[from:from+n]) }
	switch {
	case i == 0:
		return 0
	case text[i-1] == '\\':
		switch c := text[i]; {
		case c == 'u' && hex(i+1, 4):
			return 5
		case c == 'x' && hex(i+1, 2):
			return 3
		case strings.IndexByte("abefnrtv", c) >= 0:
			return 1
		}
	case text[i-1] == '%' && hex(i, 2):
		return 2
	case i >= 2 && text[i-2] == '%' && hex(i-1, 2):
		return 1
	case text[i] == 'm':
		from := i
		for from > 0 && i-from < 16 && (isDigit(text[from-1]) || text[from-1] == ';') {
			from--
		}
		if from < i && from > 0 && text[from-1] == '[' {
			return 1
		}
	}
	return 0
}

// saysExample: the keys that documentation prints say so inside.
func saysExample(value string) bool {
	upper := strings.ToUpper(value)
	return strings.Contains(upper, "EXAMPLE") || strings.Contains(upper, "XXXXXX") || isExample(value)
}

// keyGap is what a program or a tool puts between the lines of a key.
const keyGap = "(?:\\\\+[rnt]|[\\s\"'`+,;|>#*])"

var (
	reKeyBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	reKeyEnd   = regexp.MustCompile(`-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	reKeyBody  = regexp.MustCompile(`[A-Za-z0-9+/=]{40}`)
	// The lines of a key can be joined by spaces; words are shorter.
	reKeyLine   = regexp.MustCompile(`^(?:(?:[A-Za-z0-9+/]{40,} +)*[A-Za-z0-9+/=]*|[A-Z][A-Za-z\-]+: .*)$`)
	reKeyHeader = regexp.MustCompile(`(?:Proc-Type|DEK-Info|Version|Comment|Hash|Charset|MessageID): [^\r\n\\"]*`)
	reKeyWord   = regexp.MustCompile(`\\+[rnt]|[A-Za-z0-9+/=]+`)
	// The lines before the last one of a key, up to the end of the text.
	reKeyTail  = regexp.MustCompile(`(?:^|\\+[rnt]|[^\\A-Za-z0-9+/=])((?:[A-Za-z0-9+/=]{16,}` + keyGap + `+)*[A-Za-z0-9+/=]{16,}(?:` + keyGap + `+[A-Za-z0-9+/=]{1,15}){0,2}` + keyGap + `*)$`)
	reKeyBreak = regexp.MustCompile(`\\r\\n|\\n|\r?\n`)
)

// appendPrivateKeys adds the private keys written out as PEM, whole: on lines
// of their own, on one line with \n between, or put together from strings.
// The mark goes over whatever is between, so of JSON that has a key in several
// strings a caller gets no JSON back.
func appendPrivateKeys(found []span, text string) []span {
	for i := 0; ; {
		m := reKeyBegin.FindStringIndex(text[i:])
		if m == nil {
			return appendKeyEnds(found, text, i, len(text))
		}
		start, body := i+m[0], i+m[1]
		found = appendKeyEnds(found, text, i, start)
		rest := text[body:min(len(text), body+maxValue)]
		if next := reKeyBegin.FindStringIndex(rest); next != nil {
			rest = rest[:next[0]]
		}
		end := reKeyEnd.FindStringIndex(rest)
		if end != nil && isKeyBody(rest[:end[0]]) {
			i = body + end[1]
		} else {
			// A piece of a file can stop before the key does.
			i = body + unfinishedKey(rest)
		}
		if i > body {
			found = append(found, span{start: start, end: i, kind: "private_key", known: true})
		}
	}
}

// appendKeyEnds adds the private keys in text[from:to] whose beginning is cut
// off: the lines before the last one say that they are of a key.
func appendKeyEnds(found []span, text string, from, to int) []span {
	last := from // behind the end of the key before
	for _, end := range reKeyEnd.FindAllStringIndex(text[from:to], -1) {
		stop := from + end[0]
		start := max(last, stop-maxValue)
		last = from + end[1]
		if m := reKeyTail.FindStringSubmatchIndex(text[start:stop]); m != nil && isBase64(text[start+m[2]:stop]) {
			found = append(found, span{start: start + m[2], end: last, kind: "private_key", known: true})
		}
	}
	return found
}

// isKeyBody says whether what stands between the first and the last line of a
// key is one, and not a text about these lines.
func isKeyBody(body string) bool {
	if !reKeyBody.MatchString(body) {
		return false
	}
	var long strings.Builder
	var words, short, size int // letters in short words, and in the last two
	for _, word := range reKeyWord.FindAllString(reKeyHeader.ReplaceAllString(body, " "), -1) {
		switch {
		case word[0] == '\\':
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
	return words == 0 || isBase64(long.String()) && words <= long.Len()
}

// isBase64 says whether s has small letters, capitals and digits, as base64
// of some length does and a hash does not.
func isBase64(s string) bool {
	c := count(s)
	return c.small > 0 && c.capital > 0 && c.digit > 0
}

// unfinishedKey is how much of rest still reads as the lines of a key.
func unfinishedKey(rest string) int {
	end, at := 0, 0
	for at <= len(rest) {
		stop, next := len(rest), len(rest)+1
		if m := reKeyBreak.FindStringIndex(rest[at:]); m != nil {
			stop, next = at+m[0], at+m[1]
		}
		line := strings.Trim(rest[at:stop], " \t\r\"'`+,;\\#*>|-")
		if !reKeyLine.MatchString(line) {
			break
		}
		if line != "" {
			end = at + strings.Index(rest[at:stop], line) + len(line)
		}
		at = next
	}
	if !reKeyBody.MatchString(rest[:end]) {
		return 0
	}
	return end
}

// maxAddress is how far an address is read.
const maxAddress = 4 << 10

// rePort is a port, or what will be one, with the end of the host after it.
var rePort = regexp.MustCompile(`^(?:[0-9]{1,5}|\$?\{[^{}]*\}|%[dsv])(?:[/?#]|$)`)

// appendURLPasswords adds the password of an address scheme://user:pass@host.
func appendURLPasswords(found []span, text string) []span {
	for _, slashes := range []string{"://", `:\/\/`} {
		for i := 0; ; {
			at := strings.Index(text[i:], slashes)
			if at < 0 {
				break
			}
			i += at + len(slashes)
			rest := text[i:min(len(text), i+maxAddress)]
			colon := strings.IndexAny(rest, ":/@?#[ \t\r\n\"'`")
			if colon < 0 || rest[colon] != ':' || rePort.MatchString(rest[colon+1:]) {
				continue
			}
			if end := strings.IndexAny(rest, " \t\r\n\"'`"); end >= 0 {
				rest = rest[:end]
			}
			authority := rest
			if end := strings.IndexAny(rest, "/?#"); end >= 0 && strings.Contains(rest[:end], "@") {
				authority = rest[:end]
			}
			last := strings.LastIndexByte(authority, '@')
			if last <= colon {
				continue
			}
			before := len(found)
			found = appendValue(found, text, i+colon+1, i+last, reCapitalDollar)
			if len(found) > before {
				found[before].kind = "url_password"
			}
		}
	}
	return found
}

const (
	// A random string shorter than this is not told from a name.
	minRandom = 32
	// In bits a character. 32 random letters and digits have about 4.5,
	// hexadecimal ones about 3.6; an identifier has about 4 at most.
	randomBits = 3.8
	hexBits    = 3.0
	// How often a character is of another class (small, capital, digit) than
	// the one before: 4 times of 10 in a random string, 1 in words. A small
	// letter after a capital is not counted, words are written so.
	randomTurns = 0.2
	// A name of many short parts has as many turns; a random string has few
	// separators and so a long part.
	randomPart = 12
	// How much of a mixed-case string stands in runs of three small letters or
	// more: a quarter of a random one, most of ThisKindOfName_2.
	randomWords = 0.5
	// The least a part of a tail has to be to give it away as random.
	minTail = 16
)

var lockFiles = []string{"go.sum", "go.work.sum", "package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml",
	"cargo.lock", "poetry.lock", "pipfile.lock", "uv.lock", "composer.lock", "gemfile.lock", "pubspec.lock", "flake.lock"}

func isLockFile(path string) bool {
	return slices.Contains(lockFiles, strings.ToLower(path[strings.LastIndexAny(path, `/\`)+1:]))
}

// appendRandom adds the long strings that no one would write by hand.
func appendRandom(found []span, path, text string) []span {
	if isLockFile(path) {
		return found
	}
	public := publicKeys(text)
	for i := 0; i < len(text); i++ {
		start := i
		for i < len(text) && (isLetter(text[i]) || isDigit(text[i]) || strings.IndexByte("+/_-", text[i]) >= 0) {
			i++
		}
		if i-start < minRandom {
			continue
		}
		for len(public) > 0 && public[0][1] <= start {
			public = public[1:]
		}
		if len(public) > 0 && public[0][0] <= start {
			continue
		}
		run := text[start:i]
		parts := strings.Split(run, "/")
		// A path is read part by part, or its words would go with the key in
		// it. Other than there a random string may have a slash of its own.
		if len(parts) > 1 && !inAddress(text, start) && !slices.ContainsFunc(parts, isLongHex) && isRandom(run) {
			parts = []string{run}
		}
		for at := start; len(parts) > 0; parts = parts[1:] {
			from, to := at, at+len(parts[0])
			at = to + 1
			if to-from < minRandom || !isRandom(parts[0]) || isDigest(text, from, parts[0]) {
				continue
			}
			for to == i && at <= i+2 && to < len(text) && text[to] == '=' {
				to++
				i++
			}
			found = append(found, span{start: from, end: to, kind: "random"})
		}
	}
	return found
}

func isLongHex(s string) bool { return len(s) >= minRandom && isHex(s) }

// inAddress says whether i stands in the path of an address.
func inAddress(text string, i int) bool {
	before := text[max(0, i-512):i]
	before = before[strings.LastIndexAny(before, " \t\r\n\"'`<>()")+1:]
	at := strings.LastIndex(before, "://")
	return at >= 0 && !strings.Contains(before[at:], "?")
}

var (
	rePublicBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]+-----`)
	rePublicEnd   = regexp.MustCompile(`-----END [A-Z0-9 ]+-----`)
	rePublicSSH   = regexp.MustCompile(`(?:ssh-|ecdsa-sha2-)[\w@.\-]+[ \t]+AAAA[A-Za-z0-9+/]+`)
)

// publicKeys is where text holds certificates and public keys: random as they
// look, they are no secrets.
func publicKeys(text string) [][]int {
	var found [][]int
	for i := 0; ; {
		m := rePublicBegin.FindStringIndex(text[i:])
		if m == nil {
			break
		}
		start, body := i+m[0], i+m[1]
		i = body
		if strings.Contains(text[start:body], "PRIVATE KEY") {
			continue
		}
		rest := reach(text, body)
		if next := rePublicBegin.FindStringIndex(rest); next != nil {
			rest = rest[:next[0]]
		}
		// To where it reads as a block: a program names the two headers in
		// strings, and what it has between them is no certificate.
		if end := rePublicEnd.FindStringIndex(rest); end != nil {
			rest = rest[:end[0]]
		}
		i = body + unfinishedKey(rest)
		found = append(found, []int{start, i})
	}
	if strings.Contains(text, "AAAA") {
		found = append(found, rePublicSSH.FindAllStringIndex(text, -1)...)
		slices.SortFunc(found, func(a, b []int) int { return a[0] - b[0] })
	}
	return found
}

var (
	reDigestPrefix = regexp.MustCompile(`^(?i:sha\d{1,3}|md5)-`)
	reUUID         = regexp.MustCompile(`^[0-9A-Fa-f]{8}(?:-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}$`)
	// The page of a commit, or of a file as it was in one.
	reCommitLink = regexp.MustCompile(`/(?:commits?|blob|tree|blame|raw|src)/$|/compare/[^\s"']*\.\.$|/compare/$|//raw\.githubusercontent\.com/[^/\s]+/[^/\s]+/$`)
	// "commit 1f3a…", "sha256:1f3a…".
	reDigestWord = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9_\-])(?:sha-?\d{1,3}(?:sum)?|md5(?:sum)?|h1|commit|revision|rev|digest|checksum|hash|etag|fingerprint)(?::[ \t]?|[ \t])$`)
	// The name whose value begins at the end, and a word between: "const name"
	// or "name type".
	reOwnName = regexp.MustCompile("([A-Za-z_][\\w.\\-]*)[\"'`]?\\]?(?:[ \\t]+([\\w.\\[\\]]+))?[ \\t]*(?::=|=>|[:=]{1,3})[ \\t]*(?:\\[\\]byte\\()?[\"'`]?$")
	reDigest  = regexp.MustCompile(`^(?:SHA|MD|HASH|DIGEST|CHECKSUM|INTEGRITY|COMMIT|REVISION|REV|ETAG|FINGERPRINT|SUM)[0-9]*(?:SUM)?$`)
	reKeyName = regexp.MustCompile(`API_HASH|KEY|SALT|HMAC|PASS|SECRET|TOKEN|SEED|SESSION|SIGNATURE`)
)

// isDigest says whether run is a checksum, a commit or a UUID: it has the
// shape of one, and its own name or the word before it says so. A word that is
// only near is not enough: a hidden checksum costs less than a missed key.
func isDigest(text string, start int, run string) bool {
	if reUUID.MatchString(run) {
		return true
	}
	before := text[max(0, start-160):start]
	before = before[strings.LastIndexByte(before, '\n')+1:]
	if strings.HasSuffix(before, ";base64,") {
		return true // a picture inside a page
	}
	prefix := reDigestPrefix.FindString(run)
	size := len(run) - len(prefix)
	if isHex(run[len(prefix):]) {
		if !slices.Contains([]int{32, 40, 56, 64, 96, 128}, size) {
			return false
		}
		if size == 40 && (strings.HasSuffix(before, "@") || strings.HasSuffix(before, "#") || reCommitLink.MatchString(before)) {
			return true
		}
	} else if !slices.Contains([]int{43, 64, 86}, size) { // base64 of 32, 48 and 64 bytes
		return false
	}
	if prefix != "" || reDigestWord.MatchString(before) {
		return true
	}
	m := reOwnName.FindStringSubmatch(before)
	if m == nil {
		return false
	}
	name := snake(m[1]) + "_" + snake(m[2])
	return !reKeyName.MatchString(name) && slices.ContainsFunc(strings.Split(name, "_"), reDigest.MatchString)
}

// counted is what the characters of a string say about it.
type counted struct {
	size, small, capital, digit int
	turns, inWords, longest     int // see randomTurns, randomWords, randomPart
	bits                        float64
}

func (c counted) turned() bool { return float64(c.turns) >= randomTurns*float64(c.size) }
func (c counted) wordy() bool {
	return c.capital > 0 && float64(c.inWords) > randomWords*float64(c.size)
}

func count(s string) counted {
	c := counted{size: len(s)}
	var each [256]int
	var part, row int
	last := byte(0)
	for i := range len(s) {
		each[s[i]]++
		class := byte(0)
		switch {
		case isDigit(s[i]):
			c.digit++
			class = 'd'
		case isCapital(s[i]):
			c.capital++
			class = 'c'
		case isLetter(s[i]):
			c.small++
			class = 's'
		}
		if class == 's' {
			row++
			if row == 3 {
				c.inWords += 3
			} else if row > 3 {
				c.inWords++
			}
		} else {
			row = 0
		}
		if class == 0 {
			part = 0
			continue // a separator is no turn: it stands between words
		}
		if last != 0 && last != class && !(last == 'c' && class == 's') {
			c.turns++
		}
		last = class
		part++
		c.longest = max(c.longest, part)
	}
	for _, n := range each {
		if n > 0 {
			p := float64(n) / float64(len(s))
			c.bits -= p * math.Log2(p)
		}
	}
	return c
}

func isRandom(s string) bool {
	if len(s) < minRandom {
		return false
	}
	c := count(s)
	if c.longest < randomPart || c.digit == 0 || c.small+c.capital == 0 || c.wordy() {
		return false
	}
	if isHex(s) {
		return c.bits >= hexBits
	}
	return c.bits >= randomBits && c.turned()
}

// isSecretName says whether a value given to name is a secret: by the names
// execpolicy keeps out of a command's environment, written in any case, and by
// those that code runs together.
func isSecretName(name string) bool {
	name = strings.TrimRight(name, "0123456789_.-")
	if len(name) > 100 {
		name = name[len(name)-100:]
	}
	upper := snake(name)
	if execpolicy.IsSecretEnvName(upper) {
		return true
	}
	for _, end := range []string{"PASSWORD", "PASSWD", "PASSPHRASE", "APIKEY", "AUTHTOKEN", "ACCESSTOKEN", "AUTHORIZATION", "API_HASH"} {
		if strings.HasSuffix(upper, end) {
			return true
		}
	}
	return false
}

// snake is a name of any case in UPPER_SNAKE.
func snake(name string) string {
	var b strings.Builder
	for i := range len(name) {
		c := name[i]
		if c == '.' || c == '-' {
			c = '_'
		}
		if i > 0 && isCapital(c) && strings.IndexByte("_.-", name[i-1]) < 0 && (!isCapital(name[i-1]) || i+1 < len(name) && name[i+1] >= 'a' && name[i+1] <= 'z') {
			b.WriteByte('_')
		}
		b.WriteByte(c)
	}
	return strings.ToUpper(b.String())
}

// placeholders are the words a stand-in is made of. A value is one only when
// it has no other word: "example-" before a real password changes nothing.
var placeholders = func() map[string]bool {
	words := map[string]bool{}
	for _, w := range strings.Fields(`
		a an the my your our here goes with from in this to of or and
		change changeme me replace replaceme insert enter put add set fill use paste
		example sample placeholder dummy fake mock todo tbd xxx redacted hidden
		api app access auth client server user private public secret key token password passwd pass passphrase
		authorization header bearer basic value string str text required optional inherit`) {
		words[w] = true
	}
	return words
}()

var reWord = regexp.MustCompile(`[A-Z]?[a-z]+|[A-Z]+|[^A-Za-z \t_.<>\[\]\-]+`)

func isExample(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) >= 3 && strings.Trim(value, value[:1]) == "" {
		return true // xxxxxxxx, ****
	}
	if len(value) > 200 {
		return false // nobody writes a stand-in so long
	}
	words := reWord.FindAllString(value, -1)
	for _, w := range words {
		if !placeholders[strings.ToLower(w)] {
			return false
		}
	}
	return len(words) > 0
}

func hasWord(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
}

func isCapital(c byte) bool { return c >= 'A' && c <= 'Z' }
func isLetter(c byte) bool  { return isCapital(c) || c >= 'a' && c <= 'z' }
func isDigit(c byte) bool   { return c >= '0' && c <= '9' }

func isHex(s string) bool {
	for i := range len(s) {
		if !isDigit(s[i]) && !(s[i] >= 'a' && s[i] <= 'f') && !(s[i] >= 'A' && s[i] <= 'F') {
			return false
		}
	}
	return len(s) > 0
}
