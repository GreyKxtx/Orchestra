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
// The program has a second list of forms, in internal/secretscan, which this
// module cannot import. A test there runs every form of that list through
// RedactSecrets.
func RedactSecrets(s string) string { return sanitizeSecrets(s) }

var (
	reBearer    = regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._\-]+`)
	reAPIKeyDbl = regexp.MustCompile(`(?i)("(?:api_key|apikey|api-key|authorization|x-api-key)"\s*:\s*")[^"]*("?)`)
	reAPIKeySgl = regexp.MustCompile(`(?i)('(?:api_key|apikey|api-key|authorization|x-api-key)'\s*:\s*')[^']*('?)`)
	// Bare provider key material that can be echoed back in error bodies:
	// OpenAI/OpenRouter (sk-, sk-or-v1-), Anthropic (sk-ant-), Google (AIza…),
	// GitHub (ghp_/gho_/github_pat_), GitLab, npm, Hugging Face, Groq, xAI.
	reBareKey  = regexp.MustCompile(`\b(sk-[A-Za-z0-9_\-]{8,}|AIza[A-Za-z0-9_\-]{20,}|gh[pousr]_[A-Za-z0-9]{20,}|(?:github_pat_|glpat-|npm_|hf_|gsk_|xai-)[A-Za-z0-9_\-]{20,})\b`)
	reURLToken = regexp.MustCompile(`(?i)([?&](?:key|api_key|apikey|token|access_token)=)[^&\s"']+`)
	// NAME=value as env, export and an .env file print it, for the names
	// internal/execpolicy keeps out of a command's environment.
	reEnvAssign = regexp.MustCompile(`\b([A-Z0-9_]*(?:API_?KEY|SECRET|SECRET_KEY|ACCESS_KEY|PRIVATE_KEY|TOKEN|PASSWORD|PASSWD)=)(?:\\?"[^"]*"?|'[^']*'?|[^\s"'\\]+)`)
)

// sanitizeSecrets removes key material from strings before they land in
// llm_log.jsonl. The forms go first: the rules by name take a value up to a
// space, and a private key has some.
func sanitizeSecrets(s string) string {
	s = redactForms(s)
	s = reBearer.ReplaceAllString(s, "${1}***")
	s = reAPIKeyDbl.ReplaceAllString(s, "${1}***${2}")
	s = reAPIKeySgl.ReplaceAllString(s, "${1}***${2}")
	s = reBareKey.ReplaceAllString(s, "***")
	s = reURLToken.ReplaceAllString(s, "${1}***")
	s = reEnvAssign.ReplaceAllString(s, "${1}***")
	return s
}

// keyForm is keys that begin with one of some prefixes and go on with at
// least size characters of a kind.
type keyForm struct {
	prefixes []string
	body     charset
	size     int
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

	rePEMBegin = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]{0,40}PRIVATE KEY(?: BLOCK)?-----`)
	rePEMEnd   = regexp.MustCompile(`-----END [A-Z0-9 ]{0,40}PRIVATE KEY(?: BLOCK)?-----`)
	rePEMBody  = regexp.MustCompile(`[A-Za-z0-9+/=]{40}`)
	// What still reads as a key that is cut short: lines of base64 and the
	// headers before them, with what a program puts between, and at the end
	// of the text a line that is only begun, be it the last one.
	rePEMCut = regexp.MustCompile("^(?:(?:\\\\+[rnt]|[\\s\"'`+,|>#*])*(?:(?:Proc-Type|DEK-Info|Version|Comment): [^\\r\\n\\\\]*|[A-Za-z0-9+/=]{16,}))+(?:(?:\\\\+[rnt]|[\\s\"'`+,|>#*])*(?:-[A-Z0-9 \\-]*|[A-Za-z0-9+/=\\\\]*)$)?")
)

// place is a part of a text that is a secret.
type place struct{ from, to int }

// redactForms hides what is a secret by its own form.
func redactForms(s string) string {
	found := privateKeys(nil, s)
	found = addressPasswords(found, s)
	for _, f := range keyForms {
		for _, prefix := range f.prefixes {
			found = eachPrefix(found, s, prefix, func(at int) int {
				end := at + len(prefix)
				for end < len(s) && f.body[s[end]] {
					end++
				}
				if body := s[at+len(prefix) : end]; len(body) < f.size || f.mixed && !isMixed(body) {
					return at
				}
				for f.body['.'] && s[end-1] == '.' {
					end-- // of the sentence
				}
				return end
			})
		}
	}
	matching := func(re *regexp.Regexp) func(int) int {
		return func(at int) int { return at + len(re.FindString(s[at:])) }
	}
	found = eachPrefix(found, s, "SG.", matching(reSendGrid))
	found = eachPrefix(found, s, "eyJ", func(at int) int { return at + len(strings.TrimRight(reJWT.FindString(s[at:]), ".")) })
	for _, prefix := range []string{"AKIA", "ASIA", "ABIA", "ACCA"} {
		found = eachPrefix(found, s, prefix, func(at int) int {
			id := reAWSID.FindString(s[at:])
			if id == "" || strings.Trim(id[4:], "ACGT") == "" {
				return at
			}
			return at + len(id)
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
				found = append(found, place{from, i})
			}
		}
	}
	if len(found) == 0 {
		return s
	}
	slices.SortFunc(found, func(a, b place) int { return a.from - b.from })
	var b strings.Builder
	done := 0
	for _, p := range found {
		if p.from >= done {
			b.WriteString(s[done:p.from])
			b.WriteString(redacted)
		}
		done = max(done, p.to)
	}
	b.WriteString(s[done:])
	return b.String()
}

// eachPrefix adds what end says of every place where a key can begin with
// prefix: how far it goes, or the place itself when it is none.
func eachPrefix(found []place, s, prefix string, end func(at int) int) []place {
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
		if to := end(at); to > at {
			found = append(found, place{at, to})
			i = max(i, to)
		}
	}
}

// startsKey says whether a word can begin at i: no letter or digit is before
// it, or one that belongs to an escape.
func startsKey(s string, i int) bool {
	return i == 0 || !alnumSet[s[i-1]] || reEscapeEnd.MatchString(s[max(0, i-16):i])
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

// maxPEM is how far the end of a private key is looked for.
const maxPEM = 64 << 10

// privateKeys adds the private keys written as PEM, with their headers. A
// text that only speaks of the headers has none.
func privateKeys(found []place, s string) []place {
	begins := rePEMBegin.FindAllStringIndex(s, -1)
	for n, begin := range begins {
		stop := min(len(s), begin[1]+maxPEM)
		if n+1 < len(begins) {
			stop = min(stop, begins[n+1][0])
		}
		body := s[begin[1]:stop]
		if end := rePEMEnd.FindStringIndex(body); end != nil && rePEMBody.MatchString(body[:end[0]]) {
			found = append(found, place{begin[0], begin[1] + end[1]})
		} else if cut := rePEMCut.FindString(body); rePEMBody.MatchString(cut) {
			found = append(found, place{begin[0], begin[1] + len(cut)})
		}
	}
	return found
}

// maxAddress is how far an address is read.
const maxAddress = 1 << 10

var (
	rePort = regexp.MustCompile(`^(?:[0-9]{1,5}|%[dsv]|\$?\{[^{}]*\})(?:[/?#]|$)`)
	// What stands for a password in a message or a template.
	rePlaceholder = regexp.MustCompile(`^(?:\$\{[^{}]*\}|\$[A-Za-z_]\w*|\{\{?[^{}]*\}?\}|%[sdvq]|<[^<>]*>|\*+|x+|\.+)$`)
)

// addressPasswords adds the password of an address scheme://user:password@host.
func addressPasswords(found []place, s string) []place {
	for _, slashes := range []string{"://", `:\/\/`} {
		for i := 0; ; {
			at := strings.Index(s[i:], slashes)
			if at < 0 {
				break
			}
			i += at + len(slashes)
			rest := s[i:min(len(s), i+maxAddress)]
			colon := strings.IndexAny(rest, ":/@?#\\ \t\r\n\"'`<>()")
			if colon < 0 || rest[colon] != ':' || rePort.MatchString(rest[colon+1:]) {
				continue
			}
			// A backslash begins an escape: an address has none of its own.
			if end := strings.IndexAny(rest, "\\ \t\r\n\"'`"); end >= 0 {
				rest = rest[:end]
			}
			// A password can have a slash, though it should be encoded: only
			// then the host is looked for behind the first one.
			if end := strings.IndexAny(rest, "/?#"); end >= 0 && strings.Contains(rest[:end], "@") {
				rest = rest[:end]
			}
			if last := strings.LastIndexByte(rest, '@'); last > colon+1 && !rePlaceholder.MatchString(rest[colon+1:last]) {
				found = append(found, place{i + colon + 1, i + last})
			}
		}
	}
	return found
}
