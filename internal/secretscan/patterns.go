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
	mixed  bool           // the prefix alone says little: what follows must not read as a word
	named  bool           // the prefix is a name, not a part of the key; it stays
}

func form(kind, prefix, rest string) key {
	return key{kind: kind, prefix: prefix, rest: regexp.MustCompile("^(?:" + rest + ")")}
}

func mixedForm(kind, prefix, rest string) key {
	k := form(kind, prefix, rest)
	k.mixed = true
	return k
}

func afterName(kind, name, rest string) key {
	k := mixedForm(kind, name, rest)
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
	form("openrouter", "sk-or-", `[\w\-]{16,}`),
	mixedForm("model_key", "sk-", `[\w\-]{20,}`),
	form("google", "AIza", `[\w\-]{20,}`),
	mixedForm("groq", "gsk_", `[\w\-]{20,}`),
	mixedForm("xai", "xai-", `[\w\-]{20,}`),
	mixedForm("huggingface", "hf_", `[A-Za-z0-9]{20,}`),
	mixedForm("replicate", "r8_", `[A-Za-z0-9]{20,}`),
	mixedForm("perplexity", "pplx-", `[A-Za-z0-9]{20,}`),
	mixedForm("nvidia", "nvapi-", `[\w\-]{20,}`),

	// Clouds.
	form("aws", "AKIA", `[A-Z0-9]{16}\b`),
	form("aws", "ASIA", `[A-Z0-9]{16}\b`),
	form("google", "GOCSPX-", `[\w\-]{20,}`),
	form("google", "ya29.", `[\w\-.]{20,}`),
	mixedForm("azure", "8Q~", `[\w\-.~]{30,}`),
	mixedForm("azure", "7Q~", `[\w\-.~]{30,}`),
	afterName("azure", "AccountKey=", `[A-Za-z0-9+/]{40,}={0,2}`),
	mixedForm("alibaba", "LTAI", `[A-Za-z0-9]{12,}`),
	form("digitalocean", "dop_v1_", `[a-f0-9]{32,}`),
	form("digitalocean", "doo_v1_", `[a-f0-9]{32,}`),
	form("digitalocean", "dor_v1_", `[a-f0-9]{32,}`),
	form("databricks", "dapi", `[a-f0-9]{32,}`),
	mixedForm("vault", "hvs.", `[\w\-]{20,}`),
	mixedForm("vault", "hvb.", `[\w\-]{20,}`),
	mixedForm("supabase", "sbp_", `[A-Za-z0-9]{32,}`),
	mixedForm("supabase", "sb_secret_", `[\w\-]{20,}`),

	// Where code and packages are kept.
	form("github", "github_pat_", `\w{20,}`),
	form("github", "ghp_", `[A-Za-z0-9]{20,}`),
	form("github", "gho_", `[A-Za-z0-9]{20,}`),
	form("github", "ghu_", `[A-Za-z0-9]{20,}`),
	form("github", "ghs_", `[\w\-.]{20,}`),
	form("github", "ghr_", `[A-Za-z0-9]{20,}`),
	form("gitlab", "glpat-", `[\w\-.]{20,}`),
	form("gitlab", "gldt-", `[\w\-.]{20,}`),
	form("gitlab", "glrt-", `[\w\-.]{20,}`),
	form("gitlab", "glptt-", `[\w\-.]{20,}`),
	mixedForm("bitbucket", "ATBB", `[A-Za-z0-9]{24,}`),
	form("atlassian", "ATATT3", `[\w\-=]{40,}`),
	mixedForm("npm", "npm_", `[A-Za-z0-9]{20,}`),
	form("pypi", "pypi-AgE", `[\w\-]{40,}`),
	form("gems", "rubygems_", `[a-f0-9]{32,}`),
	form("docker", "dckr_pat_", `[\w\-]{20,}`),

	// Payments.
	form("stripe", "sk_live_", `[A-Za-z0-9]{10,}`),
	form("stripe", "sk_test_", `[A-Za-z0-9]{10,}`),
	form("stripe", "rk_live_", `[A-Za-z0-9]{10,}`),
	form("stripe", "rk_test_", `[A-Za-z0-9]{10,}`),
	mixedForm("stripe", "whsec_", `[A-Za-z0-9+/]{24,}=*`),
	form("square", "sq0atp-", `[\w\-]{20,}`),
	form("square", "sq0csp-", `[\w\-]{20,}`),
	form("shopify", "shpat_", `[A-Fa-f0-9]{32,}`),
	form("shopify", "shpca_", `[A-Fa-f0-9]{32,}`),
	form("shopify", "shppa_", `[A-Fa-f0-9]{32,}`),
	form("shopify", "shpss_", `[A-Fa-f0-9]{32,}`),
	form("razorpay", "rzp_live_", `[A-Za-z0-9]{10,}`),
	form("razorpay", "rzp_test_", `[A-Za-z0-9]{10,}`),
	form("braintree", "access_token$", `(?:production|sandbox)\$[a-z0-9]{12,}\$[a-f0-9]{32,}`),
	mixedForm("yookassa", "live_", `[\w\-]{40,}`),
	mixedForm("yookassa", "test_", `[A-Za-z0-9][A-Za-z0-9\-]{12,}[\w\-]{27,}`),

	// Messages.
	form("slack", "xoxb-", `[A-Za-z0-9\-]{20,}`),
	form("slack", "xoxp-", `[A-Za-z0-9\-]{20,}`),
	form("slack", "xoxa-", `[A-Za-z0-9\-]{20,}`),
	form("slack", "xoxr-", `[A-Za-z0-9\-]{20,}`),
	form("slack", "xoxs-", `[A-Za-z0-9\-]{20,}`),
	form("slack", "xapp-", `[A-Za-z0-9\-]{20,}`),
	form("sendgrid", "SG.", `[\w\-]{16,}\.[\w\-]{30,}`),

	form("jwt", "eyJ", `[\w\-]{8,}(?:\.[\w\-]*){2,4}`),

	afterName("bearer", "Bearer ", `[\w.~+/\-]{16,}=*`),
	afterName("bearer", "bearer ", `[\w.~+/\-]{16,}=*`),
	afterName("bearer", "Basic ", `[\w.~+/\-]{16,}=*`),
}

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
			if rest == "" || k.mixed && !isMixed(rest) {
				continue
			}
			if k.named {
				start = i
			}
			i += len(rest)
			found = append(found, span{start: start, end: i, kind: k.kind, known: !k.named, example: saysExample(rest)})
		}
	}
	return found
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

// startsWord says whether a word can begin at i. The letter of an escape
// ("\n" in a literal, "%3D" in an address) is not a part of the word after it.
func startsWord(text string, i int) bool {
	if i == 0 || !isLetter(text[i-1]) && !isDigit(text[i-1]) {
		return true
	}
	if i >= 2 && text[i-2] == '\\' && strings.IndexByte("nrt", text[i-1]) >= 0 {
		return true
	}
	return i >= 3 && text[i-3] == '%' && isHex(text[i-3+1:i])
}

// saysExample: the keys that documentation prints say so inside.
func saysExample(value string) bool {
	upper := strings.ToUpper(value)
	return strings.Contains(upper, "EXAMPLE") || strings.Contains(upper, "XXXXXX") || isExample(value)
}

var (
	reKeyBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	reKeyEnd   = regexp.MustCompile(`-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----`)
	reKeyBody  = regexp.MustCompile(`[A-Za-z0-9+/=]{40}`)
	reKeyLine  = regexp.MustCompile(`^(?:[A-Za-z0-9+/=]*|[A-Z][A-Za-z\-]+: .*)$`)
	reKeyBreak = regexp.MustCompile(`\\r\\n|\\n|\r?\n`)
)

// appendPrivateKeys adds the private keys written out as PEM, whole: on lines
// of their own, on one line with \n between, or put together from strings.
func appendPrivateKeys(found []span, text string) []span {
	for i := 0; ; {
		m := reKeyBegin.FindStringIndex(text[i:])
		if m == nil {
			return found
		}
		start, body := i+m[0], i+m[1]
		rest := text[body:min(len(text), body+maxValue)]
		if next := reKeyBegin.FindStringIndex(rest); next != nil {
			rest = rest[:next[0]]
		}
		end := reKeyEnd.FindStringIndex(rest)
		if end != nil && reKeyBody.MatchString(rest[:end[0]]) {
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

var rePort = regexp.MustCompile(`^[0-9]{1,5}/`)

// appendURLPasswords adds the password of an address scheme://user:pass@host.
func appendURLPasswords(found []span, text string) []span {
	for _, slashes := range []string{"://", `:\/\/`} {
		for i := 0; ; {
			at := strings.Index(text[i:], slashes)
			if at < 0 {
				break
			}
			i += at + len(slashes)
			rest := text[i:min(len(text), i+maxValue)]
			if end := strings.IndexAny(rest, " \t\r\n\"'`"); end >= 0 {
				rest = rest[:end]
			}
			colon := strings.IndexAny(rest, ":/@?#[")
			if colon < 0 || rest[colon] != ':' {
				continue
			}
			authority := rest
			if end := strings.IndexAny(rest, "/?#"); end >= 0 && strings.Contains(rest[:end], "@") {
				authority = rest[:end]
			}
			last := strings.LastIndexByte(authority, '@')
			if last <= colon || rePort.MatchString(rest[colon+1:]) {
				continue
			}
			before := len(found)
			found = appendValue(found, text, i+colon+1, i+last)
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
)

var (
	// A checksum says so before it, on its line.
	reDigestName   = regexp.MustCompile(`(?i)sha-?\d|md5|digest|checksum|integrity|hash|commit|revision|etag|fingerprint|\bh1:|\bsum\b|\brev\b`)
	reDigestPrefix = regexp.MustCompile(`^(?i:sha\d{1,3}|md5)-`)
	reUUID         = regexp.MustCompile(`^[0-9A-Fa-f]{8}(?:-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}$`)
	lockFiles      = []string{"go.sum", "go.work.sum", "package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml",
		"cargo.lock", "poetry.lock", "pipfile.lock", "uv.lock", "composer.lock", "gemfile.lock", "pubspec.lock", "flake.lock"}
)

// appendRandom adds the long strings that no one would write by hand.
func appendRandom(found []span, path, text string) []span {
	if isLockFile(path) {
		return found
	}
	for i := 0; i < len(text); i++ {
		start := i
		for i < len(text) && (isLetter(text[i]) || isDigit(text[i]) || strings.IndexByte("+/_-", text[i]) >= 0) {
			i++
		}
		if i-start < minRandom {
			continue
		}
		end := i
		for end < len(text) && end < i+2 && text[end] == '=' {
			end++
		}
		run := text[start:i]
		switch {
		case isDigest(text, start, run):
		case isRandom(run):
			found = append(found, span{start: start, end: end, kind: "random"})
		default:
			// The key can be one part of a path.
			for at := start; at < i; {
				part, _, _ := strings.Cut(text[at:i], "/")
				if len(part) >= minRandom && len(part) < len(run) && isRandom(part) {
					found = append(found, span{start: at, end: at + len(part), kind: "random"})
				}
				at += len(part) + 1
			}
		}
	}
	return found
}

func isLockFile(path string) bool {
	return slices.Contains(lockFiles, strings.ToLower(path[strings.LastIndexAny(path, `/\`)+1:]))
}

// isDigest says whether run is a checksum, a commit or a UUID: it has the
// shape of one, and what stands right before it says so.
func isDigest(text string, start int, run string) bool {
	if reUUID.MatchString(run) {
		return true
	}
	before := text[max(0, start-60):start]
	before = before[strings.LastIndexByte(before, '\n')+1:]
	if strings.HasSuffix(before, ";base64,") {
		return true // a picture inside a page
	}
	name := reDigestPrefix.FindString(run)
	size := len(run) - len(name)
	switch {
	case isHex(run[len(name):]):
		if size == 40 && (strings.HasSuffix(before, "@") || strings.HasSuffix(before, "#")) {
			return true
		}
		if !slices.Contains([]int{32, 40, 56, 64, 96, 128}, size) {
			return false
		}
	case !slices.Contains([]int{43, 64, 86}, size): // base64 of 32, 48 and 64 bytes
		return false
	}
	return name != "" || reDigestName.MatchString(before)
}

func isRandom(s string) bool {
	var count [256]int
	var small, capital, digit, turns, part, longest, row, inWords int
	last := byte(0)
	for i := range len(s) {
		c := s[i]
		count[c]++
		class := byte(0)
		if c >= 'a' && c <= 'z' {
			row++
			if row == 3 {
				inWords += 3
			} else if row > 3 {
				inWords++
			}
		} else {
			row = 0
		}
		switch {
		case isDigit(c):
			digit++
			class = 'd'
		case c >= 'a' && c <= 'z':
			small++
			class = 's'
		case c >= 'A' && c <= 'Z':
			capital++
			class = 'c'
		default:
			part = 0
			continue // a separator is no turn: it stands between words
		}
		if last != 0 && last != class && !(last == 'c' && class == 's') {
			turns++
		}
		last = class
		part++
		longest = max(longest, part)
	}
	if longest < randomPart || digit == 0 || small+capital == 0 {
		return false
	}
	if capital > 0 && float64(inWords) > randomWords*float64(len(s)) {
		return false
	}
	bits := 0.0
	for _, n := range count {
		if n > 0 {
			p := float64(n) / float64(len(s))
			bits -= p * math.Log2(p)
		}
	}
	if isHex(s) {
		return bits >= hexBits
	}
	return bits >= randomBits && float64(turns) >= randomTurns*float64(len(s))
}

// isSecretName says whether a value given to name is a secret: by the names
// execpolicy keeps out of a command's environment, written in any case, and by
// those that code runs together.
func isSecretName(name string) bool {
	name = strings.TrimRight(name, "0123456789_.-")
	if len(name) > 100 {
		name = name[len(name)-100:]
	}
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
	snake := strings.ToUpper(b.String())
	if execpolicy.IsSecretEnvName(snake) {
		return true
	}
	for _, end := range []string{"PASSWORD", "PASSWD", "PASSPHRASE", "APIKEY", "AUTHTOKEN", "ACCESSTOKEN", "AUTHORIZATION"} {
		if strings.HasSuffix(snake, end) {
			return true
		}
	}
	return false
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
		value string str text required optional inherit`) {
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
