package checks

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// kindsIn are the kinds of findings in a project, with their subjects, in the
// order of the lines.
func kindsIn(t *testing.T, sub string, files map[string]string) []string {
	t.Helper()
	c := registered(t, sub)
	if sub == "errors.swallowed" {
		c.Langs = swallowedLangs // a test may turn scripts on
	}
	o := outcomeOf(t, c, files)
	if o.State != rules.StateDone || len(o.Unseen) > 0 {
		t.Fatalf("%s: %s, unseen %q\n%v", o.State, o.Why, o.Unseen, files)
	}
	out := []string{}
	for _, f := range o.Findings {
		out = append(out, fmt.Sprintf("%s %s", f.Kind, f.Subject))
	}
	return out
}

func inGo(imports, body string) map[string]string {
	src := "package a\n\nimport (\n"
	for _, i := range strings.Fields(imports) {
		src += "\t\"" + i + "\"\n"
	}
	return map[string]string{"a.go": src + ")\n\n" + body + "\n"}
}

func inTS(body string) map[string]string { return map[string]string{"a.ts": body + "\n"} }

type weakCase struct {
	name  string
	files map[string]string
	want  []string
}

func testWeak(t *testing.T, cases []weakCase) {
	t.Helper()
	for _, c := range cases {
		if got := kindsIn(t, "security.weak_protection", c.files); !slices.Equal(got, append([]string{}, c.want...)) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSecurityWeak_HashOfAPassword(t *testing.T) {
	testWeak(t, []weakCase{
		{"MD5 of a password", inGo("crypto/md5", `func f(password string) { _ = md5.Sum([]byte(password)) }`), []string{"weak_hash MD5 of password"}},
		{"SHA-1 of a field with salt", inGo("crypto/sha1", `func f(u U, salt string) { _ = sha1.Sum([]byte(u.Password + salt)) }`), []string{"weak_hash SHA-1 of Password"}},
		{"one SHA-256", inGo("crypto/sha256", `func f(userPwd string) { _ = sha256.Sum256([]byte(userPwd)) }`), []string{"weak_hash SHA-256 of userPwd"}},
		{"by another name", inGo("crypto/md5 fmt", `func f(password, salt string) { data := []byte(fmt.Sprintf("%s%s", password, salt)); _ = md5.Sum(data) }`), []string{"weak_hash MD5 of password"}},
		{"written into it", inGo("crypto/md5 io", `func f(password string) { h := md5.New(); io.WriteString(h, "x"); io.WriteString(h, password) }`), []string{"weak_hash MD5 of password"}},
		{"the function says it and the value too", inGo("crypto/md5", `func hashPassword(password, more string) { a := md5.Sum([]byte(password)); _ = md5.Sum([]byte(string(a[:]) + more)) }`), []string{"weak_hash MD5 of password"}},
		{"the function says it", inGo("crypto/md5", `func hashPassword(s string) { _ = md5.Sum([]byte(s)) }`), []string{"weak_hash MD5 in hashPassword"}},
		{"an import by another name", map[string]string{"a.go": "package a\n\nimport weak \"crypto/md5\"\n\nfunc f(password string) { _ = weak.Sum([]byte(password)) }\n"}, []string{"weak_hash MD5 of password"}},

		{"another hash by the same name", inGo("crypto/md5 crypto/sha512", `func f(password string) { h := md5.New(); h.Write(data); h = sha512.New(); h.Write([]byte(password)) }`), nil},
		{"a hash many times over", inGo("crypto/sha256", `func f(password string) { sum := sha256.Sum256([]byte(password)); for i := 0; i < 100000; i++ { sum = sha256.Sum256(sum[:]) } }`), nil},
		{"content", inGo("crypto/md5 os", `func f(name string) { data, _ := os.ReadFile(name); _ = md5.Sum(data) }`), nil},
		{"the name of a file with passwords", inGo("crypto/md5", `func f(passwordFile string) { _ = md5.Sum([]byte(passwordFile)) }`), nil},
		{"what is a hash already", inGo("crypto/sha256", `func f(passwordHash string) { _ = sha256.Sum256([]byte(passwordHash)) }`), nil},
		{"the working folder", inGo("crypto/md5", `func f(pwd string) { _ = md5.Sum([]byte(pwd)) }`), nil},
		{"how long it is", inGo("crypto/md5 strconv", `func f(password string) { _ = md5.Sum([]byte(strconv.Itoa(len(password)))) }`), nil},
		{"two hashes to compare in the same time", inGo("crypto/sha256 crypto/subtle", `func f(password, want string) bool { a, b := sha256.Sum256([]byte(password)), sha256.Sum256([]byte(want)); return subtle.ConstantTimeCompare(a[:], b[:]) == 1 }`), nil},
		{"what a protocol asks for", inGo("crypto/md5", `func f(user, realm, password string) { _ = md5.Sum([]byte(user + ":" + realm + ":" + password)) }`), nil},
		{"a local called md5", inGo("crypto/md5", `func f(md5 hasher, password string) { md5.Sum([]byte(password)) }`), nil},

		{"MD5 in TypeScript", inTS("const h = createHash('md5').update(salt).update(user.password).digest('hex')"), []string{"weak_hash MD5 of password"}},
		{"a hash kept first", inTS("function f(password: string) { const h = crypto.createHash('sha1'); h.update(Buffer.from(password)) }"), []string{"weak_hash SHA-1 of password"}},
		{"a library", inTS("const h = CryptoJS.SHA256(newPassword + salt); const g = md5(`${password}:x`)"), []string{"weak_hash SHA-256 of newPassword", "weak_hash MD5 of password"}},
		{"the browser's own", inTS("async function f(password: string) { return crypto.subtle.digest('SHA-256', new TextEncoder().encode(password)) }"), []string{"weak_hash SHA-256 of password"}},
		{"the function says it in TypeScript", inTS("const encryptPassword = (s: string) => createHash('sha256').update(s).digest('hex')"), []string{"weak_hash SHA-256 in encryptPassword"}},
		{"another hash by the same name in TypeScript", inTS("function f(password: string) { let h = createHash('md5'); h.update(x); h = createHash('sha512'); h.update(password) }"), nil},
		{"content in TypeScript", inTS("const h = createHash('md5').update(content).digest('hex')"), nil},
		{"a strong one", inTS("const h = createHash('sha512').update(password); bcrypt.hash(password, 10)"), nil},
		{"many times over in TypeScript", inTS("function f(password: string) { let h = sha256(password); for (let i = 0; i < 100000; i++) h = sha256(h); return h }"), nil},
		{"asking whether it leaked", inTS("async function f(password: string) { const h = createHash('sha1').update(password).digest('hex'); return fetch('https://api.pwnedpasswords.com/range/' + h.slice(0, 5)) }"), nil},
	})
}

func TestSecurityWeak_TLSOff(t *testing.T) {
	testWeak(t, []weakCase{
		{"in a literal", inGo("crypto/tls", `var c = tls.Config{InsecureSkipVerify: true}`), []string{"tls_off InsecureSkipVerify"}},
		{"set after", inGo("crypto/tls", `func f(c *tls.Config) { c.InsecureSkipVerify = true }`), []string{"tls_off InsecureSkipVerify"}},
		{"on", inGo("crypto/tls", `var c = tls.Config{InsecureSkipVerify: false}`), nil},
		{"checked in another way", inGo("crypto/tls", `var c = tls.Config{InsecureSkipVerify: true, VerifyPeerCertificate: check}`), nil},
		{"checked in another way after", inGo("crypto/tls", `func f(c *tls.Config) { c.InsecureSkipVerify = true; c.VerifyConnection = check }`), nil},
		{"one of the ways to connect", inGo("crypto/tls", `func f(sslmode string) *tls.Config { switch sslmode { case "prefer": return &tls.Config{InsecureSkipVerify: true} }; return nil }`), nil},
		{"an address that asks for it", inGo("crypto/tls", `func f(c *tls.Config, u U) { if u.Scheme == "https+insecure" { c.InsecureSkipVerify = true } }`), nil},
		{"because somebody asked", inGo("crypto/tls", `func f(c *tls.Config, o O) { if o.Insecure { c.InsecureSkipVerify = true } }`), nil},
		{"a function to ask for it", inGo("crypto/tls", `func WithInsecureSkipVerify(c *tls.Config) { c.InsecureSkipVerify = true }`), nil},
		{"a file of a test", map[string]string{"a_test.go": "package a\n\nimport \"crypto/tls\"\n\nvar c = tls.Config{InsecureSkipVerify: true}\n"}, nil},
		{"in TypeScript", inTS("const a = new Agent({ rejectUnauthorized: false })"), []string{"tls_off rejectUnauthorized"}},
		{"set after in TypeScript", inTS("options.rejectUnauthorized = false"), []string{"tls_off rejectUnauthorized"}},
		{"because somebody asked in TypeScript", inTS("if (argv.insecure) { options.rejectUnauthorized = false }; if (secure && this.ignoreSslError) { agent = { rejectUnauthorized: false } }"), nil},
		{"as the settings say", inTS("const a = new Agent({ rejectUnauthorized: settings.strict })"), nil},
		{"a test in TypeScript", map[string]string{"a.test.ts": "const a = new Agent({ rejectUnauthorized: false })\n"}, nil},
	})
}

func TestSecurityWeak_RandomSecrets(t *testing.T) {
	testWeak(t, []weakCase{
		{"a token", inGo("math/rand strconv", `func f() { token := strconv.Itoa(rand.Int()); use(token) }`), []string{"weak_random token"}},
		{"a key byte by byte", inGo("math/rand/v2", `func f(key []byte) { for i := range key { key[i] = byte(rand.IntN(256)) } }`), []string{"weak_random key"}},
		{"a field", inGo("math/rand fmt", `func f() U { return U{ResetCode: fmt.Sprintf("%06d", rand.Intn(1000000))} }`), []string{"weak_random ResetCode"}},
		{"the function says it", inGo("math/rand", `func newSalt() string { b := []byte{}; for i := 0; i < 8; i++ { b = append(b, byte(rand.Intn(256))) }; return string(b) }`), []string{"weak_random newSalt"}},
		{"a source of one's own", inGo("math/rand", `func f() { r := rand.New(rand.NewSource(1)); apiKey := r.Int63(); use(apiKey) }`), []string{"weak_random apiKey"}},
		{"filled", inGo("math/rand", `func f(secret []byte) { rand.Read(secret) }`), []string{"weak_random secret"}},
		{"a key of a map in quotes", inGo("math/rand", `var m = map[string]int{"session-token": rand.Int()}`), []string{"weak_random session-token"}},
		{"words are no name", inGo("math/rand", `var m = map[string]int{"hunter2 is the admin password, or token": rand.Int()}`), nil},
		{"crypto/rand", inGo("crypto/rand", `func f(secret []byte) { rand.Read(secret) }`), nil},
		{"a delay", inGo("math/rand time", `func f() { delay := time.Duration(rand.Intn(100)); time.Sleep(delay) }`), nil},
		{"how many tokens", inGo("math/rand", `func f() { maxTokens, tokenCount, statusCode := rand.Intn(9), rand.Intn(9), rand.Intn(9); use(maxTokens, tokenCount, statusCode) }`), nil},
		{"a key of a map", inGo("math/rand", `func f() { key := rand.Intn(9); use(key) }`), nil},
		{"a token got with a random delay", inGo("math/rand", `func f() { token := fetch(rand.Intn(9)); use(token) }`), nil},

		{"a token in TypeScript", inTS("const token = Math.random().toString(36).slice(2) + Math.random().toString(36)"), []string{"weak_random token"}},
		{"a code of six digits", inTS("const code = Math.floor(100000 + Math.random() * 900000).toString()"), []string{"weak_random code"}},
		{"letter by letter", inTS("function f() { let password = ''; for (let i = 0; i < 9; i++) password += chars[Math.floor(Math.random() * chars.length)]; return password }"), []string{"weak_random password"}},
		{"the function says it in TypeScript", inTS("function generateToken() { let s = ''; for (let i = 0; i < 9; i++) { s += chars.charAt(Math.floor(Math.random() * 62)) } return s }"), []string{"weak_random generateToken"}},
		{"a list of letters", inTS("const secret = Array.from({ length: 32 }, () => chars[Math.floor(Math.random() * 62)]).join('')"), []string{"weak_random secret"}},
		{"words are no name in TypeScript", inTS("const o = { 'hunter2 is the admin password, or token': Math.random(), 'api-token': Math.random(), 'hunter2 has a token': () => Math.random() }"), []string{"weak_random api-token"}},
		{"a key of a list", map[string]string{"a.tsx": "const a = <Row key={Math.random()} />\nconst key = Math.random().toString(36)\nconst o = { key: Math.random() }\n"}, nil},
		{"an address nobody may keep", inTS("const token = await get('/t?' + Math.random())"), nil},
		{"a delay in TypeScript", inTS("const delay = Math.random() * 100; const statusCode = Math.floor(Math.random() * 5)"), nil},
	})
}

func TestSecurityWeak_AnotherNameIsOfItsFunction(t *testing.T) {
	testWeak(t, []weakCase{
		{"Go", inGo("crypto/md5", "func f(password string) { data := []byte(password); use(data) }\n\nfunc g(data []byte) { _ = md5.Sum(data) }"), nil},
		{"TypeScript", inTS("function f(password) { const data = password; use(data) }\nfunction g(data) { return md5(data) }"), nil},
	})
}

// A name is cut between two characters.
func TestSecurityWeak_ALongNameIsWholeCharacters(t *testing.T) {
	for _, name := range []string{"hashPassword_" + strings.Repeat("ж", 60), "hashPasswordA_" + strings.Repeat("ж", 60)} {
		got := kindsIn(t, "security.weak_protection", inTS("function "+name+"(s: string) { return md5(s) }"))
		if len(got) != 1 || !utf8.ValidString(got[0]) || len(got[0]) > 130 {
			t.Errorf("%s: got %q", name, got)
		}
	}
}
