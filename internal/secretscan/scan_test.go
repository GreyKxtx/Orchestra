package secretscan

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Every value here that looks like a key is put together while the test runs:
// a scanner that reads this repository must find none in it.

// noise is n characters no word is made of; the same seed gives the same ones.
func noise(alphabet string, n int, seed uint32) string {
	var b strings.Builder
	for range n {
		seed = seed*1664525 + 1013904223
		b.WriteByte(alphabet[int(seed>>16)%len(alphabet)])
	}
	return b.String()
}

const (
	digits  = "0123456789"
	hexes   = digits + "abcdef"
	lowers  = "abcdefghijklmnopqrstuvwxyz"
	uppers  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	letters = digits + lowers + uppers
)

func pemKey(kind, eol string) string {
	name := kind + "PRIVATE" + " KEY"
	lines := []string{"-----BEGIN " + name + "-----"}
	for i := range 4 {
		lines = append(lines, noise(letters+"+/", 64, uint32(i+1)))
	}
	lines = append(lines, noise(letters, 22, 9)+"==", "-----END "+name+"-----")
	return strings.Join(lines, eol)
}

func jwt() string {
	return "ey" + "J" + noise(letters, 30, 3) + ".ey" + "J" + noise(letters, 60, 4) + "." + noise(letters+"_-", 43, 5)
}

// leaks is the first piece of value longer than limit that text still holds.
func leaks(text, value string, limit int) string {
	for i := 0; i+limit < len(value); i++ {
		piece := value[i : i+limit+1]
		if !strings.ContainsAny(piece, "\r\n") && strings.Contains(text, piece) {
			return piece
		}
	}
	return ""
}

type knownKind struct {
	kind, value string
	known       bool // a source says that keys of this kind look so
}

func knownKinds() []knownKind {
	n := func(size int, seed uint32) string { return noise(letters, size, seed) }
	hex := func(size int, seed uint32) string { return noise(hexes, size, seed) }
	caps := func(size int, seed uint32) string { return noise(uppers+"234567", size, seed) }
	uuid := hex(8, 60) + "-" + hex(4, 61) + "-" + hex(4, 62) + "-" + hex(4, 63) + "-" + hex(12, 64)
	return []knownKind{
		{"anthropic", "sk-" + "ant-api03-" + n(93, 1) + "AA", true},
		{"openai", "sk-" + "proj-" + n(74, 2) + "T3Blbk" + "FJ" + n(74, 3), true},
		{"openai", "sk-" + "svcacct-" + n(58, 3) + "T3Blbk" + "FJ" + n(58, 4), true},
		{"openai", "sk-" + n(20, 5) + "T3Blbk" + "FJ" + n(20, 6), true},
		{"openrouter", "sk-" + "or-v1-" + hex(64, 4), true},
		{"model_key", "sk-" + n(48, 5), false},
		{"model_key", "sk-" + hex(32, 6), false},
		{"model_key", "sk-" + "ab-" + uuid, false},
		{"google", "AI" + "za" + n(35, 7), true},
		{"groq", "gs" + "k_" + n(52, 8), false},
		{"xai", "xa" + "i-" + n(80, 9), false},
		{"huggingface", "h" + "f_" + noise(lowers+uppers, 34, 10), true},
		{"replicate", "r" + "8_" + n(37, 11), true},
		{"perplexity", "pp" + "lx-" + n(48, 12), true},
		{"nvidia", "nv" + "api-" + n(64, 13), true},
		{"aws_id", "AK" + "IA" + caps(16, 14), true},
		{"aws_id", "AS" + "IA" + caps(16, 15), true},
		{"aws_id", "AB" + "IA" + caps(16, 16), true},
		{"aws_id", "AC" + "CA" + caps(16, 17), true},
		{"aws", "AB" + "SK" + n(112, 18), true},
		{"google", "GOC" + "SPX-" + n(28, 16), false},
		{"google", "ya" + "29." + n(80, 17), false},
		{"azure", "abc" + "8Q" + "~" + n(31, 18), true},
		{"azure", "UR" + "R7Q" + "~" + n(34, 19), true},
		{"azure", "x1~" + "8Q" + "~" + n(33, 20), true},
		{"alibaba", "LT" + "AI" + n(20, 19), true},
		{"digitalocean", "do" + "p_v1_" + hex(64, 20), true},
		{"databricks", "da" + "pi" + hex(32, 21), true},
		{"vault", "hv" + "s." + n(95, 22), true},
		{"supabase", "sb" + "p_" + hex(40, 23), true},
		{"supabase", "sb_" + "secret_" + n(22, 23) + "_" + n(8, 24), true},
		{"github", "gh" + "p_" + n(36, 24), true},
		{"github", "gh" + "s_" + n(36, 25), true},
		{"github", "github" + "_pat_" + n(22, 26) + "_" + n(59, 27), true},
		{"gitlab", "gl" + "pat-" + n(20, 28), true},
		{"gitlab", "gl" + "cbt-" + "64_" + n(20, 29), true},
		{"gitlab", "gl" + "ft-" + n(20, 30), true},
		{"gitlab", "gl" + "imt-" + n(25, 31), true},
		{"gitlab", "gl" + "soat-" + n(20, 32), true},
		{"gitlab", "gl" + "rtr-" + n(20, 33), true},
		{"gitlab", "gl" + "ffct-" + n(20, 34), true},
		{"gitlab", "gl" + "oas-" + n(64, 35), true},
		{"gitlab", "gl" + "agent-" + n(50, 36), true},
		{"gitlab", "gl" + "wt-" + n(20, 37), true},
		{"gitlab", "gl" + "jsrt-" + n(20, 38), true},
		{"gitlab", "gl" + "hcat-" + n(20, 39), true},
		{"bitbucket", "AT" + "BB" + n(32, 29), true},
		{"bitbucket", "ATC" + "TT3" + n(120, 30), true},
		{"atlassian", "ATA" + "TT3" + n(186, 30), true},
		{"npm", "np" + "m_" + n(36, 31), true},
		{"pypi", "py" + "pi-" + "AgE" + "IcHlwaS5vcmc" + n(80, 32), true},
		{"gems", "ruby" + "gems_" + hex(48, 33), true},
		{"docker", "dck" + "r_pat_" + n(27, 34), true},
		{"docker", "dck" + "r_oat_" + n(27, 35), true},
		{"stripe", "sk" + "_live_" + n(24, 35), true},
		{"stripe", "sk" + "_prod_" + n(24, 34), true},
		{"stripe_test", "rk" + "_test_" + n(24, 36), true},
		{"stripe", "wh" + "sec_" + n(32, 37), true},
		{"square", "sq0" + "atp-" + n(22, 38), true},
		{"square", "sq0" + "csp-" + n(43, 38), false},
		{"shopify", "shp" + "at_" + hex(32, 39), true},
		{"braintree", "access_token$" + "production$" + noise(lowers+digits, 16, 41) + "$" + hex(32, 42), false},
		{"yookassa", "li" + "ve_" + n(43, 43), false},
		{"mailgun", "ke" + "y-" + hex(32, 44), false},
		{"slack", "xo" + "xb-" + noise(digits, 12, 44) + "-" + n(24, 45), true},
		{"slack", "xo" + "xe-" + "1-" + n(146, 46), true},
		{"slack", "xw" + "fp-" + noise(digits, 12, 47) + "-" + n(24, 48), true},
		{"sendgrid", "S" + "G." + n(22, 46) + "." + n(43, 47), true},
		{"private_key", pemKey("", "\n"), true},
		{"private_key", pemKey("RSA ", "\n"), true},
		{"jwt", jwt(), true},
	}
}

func TestMask_KnownKindsAreHidden(t *testing.T) {
	for i, c := range knownKinds() {
		// In a string, after an escape, alone in a comment, and percent-encoded before.
		for _, frame := range []string{`x := "%s"`, `s = "line\n%s"`, "// %s", "see ?a%%3D%s here", `"\u0022%s"`, "\x1b[32m%s\x1b[0m"} {
			text := strings.ReplaceAll(strings.Replace(frame, "%s", c.value, 1), "%%", "%")
			for _, path := range []string{"main.go", ""} {
				masked, hidden := Mask(path, text)
				if hidden != 1 {
					t.Errorf("%d %s in %q: %d hidden, want 1", i, c.kind, frame, hidden)
				}
				if piece := leaks(masked, c.value, 6); piece != "" {
					t.Errorf("%d %s in %q: %d characters of the value are left", i, c.kind, frame, len(piece))
				}
				if !strings.Contains(masked, "‹скрыто:"+c.kind+"›") {
					t.Errorf("%d %s in %q: the mark does not name the kind", i, c.kind, frame)
				}
				found := Find(path, text)
				if len(found) != 1 || found[0].Kind != c.kind || found[0].Known != c.known || found[0].Example {
					t.Errorf("%d %s in %q: found %+v", i, c.kind, frame, found)
				}
			}
		}
	}
}

func TestMask_UnnamedValues(t *testing.T) {
	for _, c := range []struct{ kind, frame, value string }{
		{"url_password", "db := `postgres://app:%s@db.local/x`", "s3" + "cr/et!pw"},
		{"url_password", `u = "redis://:%s@cache:6379"`, "hunter" + "2hunter"},
		{"url_password", `"url":"https:\/\/app:%s@host\/x"`, "hunter" + "2hunter"},
		{"bearer", `curl -H "Authorization: Bearer %s"`, noise(letters, 24, 50)},
		{"azure", "x=1;AccountKey=%s;y=2", noise(letters+"+/", 86, 51) + "=="},
		{"random", `v := "%s"`, noise(letters, 40, 52)},
		{"random", `v := "%s"`, noise(lowers+digits, 40, 53)},
		{"random", `v := "%s"`, noise(hexes, 64, 54)},
		{"random", `v := "%s"`, noise(hexes, 40, 55)},
		{"random", `{"commit":"abc","x":"%s"}`, noise(letters, 40, 56)},
	} {
		text := strings.Replace(c.frame, "%s", c.value, 1)
		masked, hidden := Mask("main.go", text)
		if want := strings.Replace(c.frame, "%s", "‹скрыто:"+c.kind+"›", 1); masked != want || hidden != 1 {
			t.Errorf("%s: %q, %d hidden; want %q", c.frame, masked, hidden, want)
		}
		if found := Find("main.go", text); len(found) != 1 || found[0].Known {
			t.Errorf("%s: found %+v", c.frame, found)
		}
	}
}

func TestMask_KeepsTheLines(t *testing.T) {
	for _, eol := range []string{"\n", "\r\n"} {
		key := pemKey("EC ", eol)
		text := strings.Join([]string{"first", `k := "` + "AK" + "IA" + noise(uppers, 16, 1) + `"`, "third", key, "after", "password: `a" + eol + "b`", "last"}, eol)
		masked, hidden := Mask("notes.md", text)
		if hidden != 3 {
			t.Errorf("%d hidden, want 3", hidden)
		}
		was, is := strings.Split(text, eol), strings.Split(masked, eol)
		if len(was) != len(is) || strings.Count(masked, "\n") != strings.Count(text, "\n") {
			t.Fatalf("%d lines became %d", len(was), len(is))
		}
		for i, line := range was {
			switch line {
			case "first", "third", "after", "last":
				if is[i] != line {
					t.Errorf("line %d: %q became %q", i+1, line, is[i])
				}
			}
		}
		if piece := leaks(masked, key, 6); piece != "" {
			t.Errorf("a piece of the key is left: %q", piece)
		}
		found := Find("notes.md", text)
		if len(found) != 3 || found[1].Kind != "private_key" || found[1].Line != 4 || found[1].EndLine != 10 || found[2].Line != 12 || found[2].EndLine != 13 {
			t.Errorf("found %+v", found)
		}
	}
}

func TestMask_PrivateKeyForms(t *testing.T) {
	key := pemKey("", "\n")
	lines := strings.Split(key, "\n")
	cut := strings.Join(lines[:4], "\n")
	oneLine := strings.Join(lines, `\n`)
	added := strings.Join(lines, "\\n\" +\n\t\"")
	for name, c := range map[string]struct{ text, want string }{
		"one line":     {`{"k": "` + oneLine + `", "a": 1}`, `{"k": "‹скрыто:private_key›", "a": 1}`},
		"put together": {`k := "` + added + `"` + "\nf()", `k := "‹скрыто:private_key›` + strings.Repeat("\n", 6) + `"` + "\nf()"},
		"cut short":    {cut + "\n\nfunc main() {}", "‹скрыто:private_key›\n\n\n\n\nfunc main() {}"},
	} {
		if masked, hidden := Mask("a.go", c.text); masked != c.want || hidden != 1 {
			t.Errorf("%s: %d hidden, %q", name, hidden, masked)
		}
	}
	mention := "if strings.HasPrefix(s, \"" + lines[0] + "\") {\n\treturn parse(s)\n}\nend := \"" + lines[6] + "\""
	if masked, hidden := Mask("a.go", mention); masked != mention || hidden != 0 {
		t.Errorf("a mention of the header is no key: %q", masked)
	}
}

func TestMask_NamedValues(t *testing.T) {
	word := "Tr0ub" + "4dor&3"
	for _, c := range []struct{ path, frame string }{
		{"a.go", `dbPassword := "%s"`},
		{"a.go", `const apiKey string = "%s"`},
		{"a.go", `cfg := Config{APIKey: "%s", Port: 1}`},
		{"a.go", `jwtSecret = []byte("%s")`},
		{"a.go", `body := "{\"password\": \"%s\"}"`},
		{"a.go", "s.token = `%s`"},
		{"a.go", `// password: %s`},
		{"a.go", `dsn := "host=db password=%s"`},
		{"a.go", `s := "host=x\ntoken=%s"`},
		{"a.go", `s := "\tapi_key=%s"`},
		{"a.go", `s := "a=1\u0026token=%s"`},
		{"a.go", `s := "a%3D1%26token=%s"`},
		{"a.log", "\x1b[32mtoken=%s"},
		{"a.json", `{"Authorization": "%s"}`},
		{"a.ts", `const password: string = '%s';`},
		{"a.py", `PASSWORD = """%s"""`},
		{"a.rs", `let access_token: &str = "%s";`},
		{"a.php", `$config['db_password'] = '%s';`},
		{"a.json", `{"client_secret": "%s", "a": 1}`},
		{"a.json", `{"x-api-key":"%s"}`},
		{"a.go", `args := []string{"-H", "X-Api-Key: %s"}`},
		{".env", `API_TOKEN=%s`},
		{".env.local", `export API_TOKEN=%s # ours`},
		{"a.sh", `API_TOKEN=%s ./run`},
		{"Dockerfile", `ENV API_TOKEN=%s`},
		{"a.yaml", `password: %s`},
		{"a.yaml", `  - password: '%s'`},
		{"a.yaml", `db: {user: app, password: %s}`},
		{"a.yaml", "- name: DB_PASSWORD\n  value: %s"},
		{"a.yaml", "password: |\n  %s\nport: 1"},
		{"a.toml", `password = "%s"`},
		{"a.properties", `db.password=%s`},
		{".npmrc", `//registry.local/:_authToken=%s`},
		{"README.md", "Password: %s"},
		{"", `API_TOKEN=%s`},
		{"", `token: "%s"`},
		{"a.yml", `password: ${DB_PASSWORD:-%s}`},
	} {
		for _, value := range []string{word, "мойСекретныйПароль", "‹скрыто:x›" + word} {
			text := strings.Replace(c.frame, "%s", value, 1)
			masked, hidden := Mask(c.path, text)
			if want := strings.Replace(c.frame, "%s", "‹скрыто:named›", 1); masked != want || hidden != 1 {
				t.Errorf("%s %s: %q, %d hidden", c.path, c.frame, masked, hidden)
			}
			if found := Find(c.path, text); len(found) != 1 || found[0].Kind != "named" || found[0].Known || found[0].Example {
				t.Errorf("%s %s: found %+v", c.path, c.frame, found)
			}
		}
	}
	for text, want := range map[string]string{
		`fmt.Errorf("token: %w", err)`:               `fmt.Errorf("token: %w", err)`,
		`{"password": 12345678, "a": 1}`:             `{"password": ‹скрыто:named›, "a": 1}`,
		`get("https://host/x?a=1&key=ab12cd34&b=2")`: `get("https://host/x?a=1&key=‹скрыто:named›&b=2")`,
		`fail("token: want 2 words")`:                `fail("token: want 2 words")`,
		`password = "ab\"cd12"; x("y")`:              `password = "‹скрыто:named›"; x("y")`,
		"// password: ab12cd34 for staging":          "// password: ‹скрыто:named› for staging",
		"password: 'it''s 12'\nx: 1":                 "password: '‹скрыто:named›'\nx: 1",
		`password := "ab12" + "cd34"; f()`:           `password := "‹скрыто:named›" + "‹скрыто:named›"; f()`,
		"password = \"never closed 1\nnext":          "password = \"‹скрыто:named›\nnext",
	} {
		if masked, _ := Mask("a.txt", text); masked != want {
			t.Errorf("%q became %q", text, masked)
		}
	}
}

// A value longer than one reading of it is hidden to its end.
func TestMask_LongValue(t *testing.T) {
	value := strings.Repeat("пароль", 40<<10/12)
	masked, _ := Mask("a.go", `password = "`+value+`"`+"\nnext")
	if masked != "password = \"‹скрыто:named›\"\nnext" {
		t.Errorf("%d bytes are left of %d", len(masked), len(value))
	}
}

func TestMask_LeavesCodeAlone(t *testing.T) {
	sum := noise(letters+"+/", 43, 60) + "="
	for _, c := range []struct{ path, text string }{
		{"a.go", `password := r.FormValue("password")`},
		{"a.go", `token := os.Getenv("TOKEN")`},
		{"a.go", `if token == "" || password != other {`},
		{"a.go", `password := ""`},
		{"a.go", "type Login struct {\n\tPassword string `json:\"password\"`\n\tToken string\n}"},
		{"a.go", `url := fmt.Sprintf("https://%s:%s@host/", user, password)`},
		{"a.go", `return "Bearer " + token`},
		{"a.go", `func TestAStoreThatIsClosedAnswersWithAnError_2(t *testing.T) {`},
		{"a.go", `import "github.com/example/project/internal/Something2/deeper/version3"`},
		{"a.go", `const alphabet = "` + uppers + lowers + digits + `"`},
		{"a.go", `v := "12` + `3e4567-e89b-12d3-a456-426614174000"`},
		{"a.go", `const wantSHA256 = "` + noise(hexes, 64, 61) + `"`},
		{"a.go", `if !strings.HasPrefix(key, "sk-") {`},
		{"a.ts", `function login(password: string, token?: string) {`},
		{"a.ts", "const token = `${prefix}-${id}`"},
		{"a.go", `u := base + "/?token=" + token + "&x=" + x`},
		{"a.js", `drafts("apiBase:" + key, "apiKey:" + key)`},
		{"a.md", "a page opened with `?token=`, which the server takes"},
		{"a.md", "\tToken:  token,\n\tSecret: cfg.Secret,\n\tRefreshToken: true,\n\ttoken := strings.TrimSpace(x)"},
		{"a.json", `{"name": "Some-Llama-4-Maverick-17B-128E-Instruct-FP8"}`},
		{"a.go", `func TestExtractScreenshotImagePart_InvalidBase64(t *testing.T) {`},
		{"a.py", `connect(password=password, token=get_token())`},
		{"a.css", `.sk-fading-circle .sk-circle12:before { color: red }`},
		{"a.html", `<img src="http://localhost:8080/@scope/x">`},
		{"a.html", `<script integrity="sha384-` + noise(letters, 64, 62) + `"></script>`},
		{"go.sum", "example.com/a v1.0.0 h1:" + sum + "\nexample.com/a v1.0.0/go.mod h1:" + sum},
		{"yarn.lock", `  resolved "https://registry.local/a.tgz#` + noise(hexes, 40, 63) + `"`},
		{".github/workflows/ci.yml", "uses: actions/checkout@" + noise(hexes, 40, 64)},
		{"a.yaml", "token: ${{ secrets.DEPLOY }}\npassword: ${DB_PASSWORD}\nsecret: null\napi_key:\nnext: 1"},
		{".env", "API_TOKEN=\nHOST=db\nDB_PASSWORD=$OTHER"},
		{"a.sh", `API_TOKEN=$(cat /run/token) PASSWORD=$1 ./run`},
	} {
		if masked, hidden := Mask(c.path, c.text); masked != c.text || hidden != 0 {
			t.Errorf("%s: %q became %q", c.path, c.text, masked)
		}
		if found := Find(c.path, c.text); len(found) != 0 {
			t.Errorf("%s: %q: found %+v", c.path, c.text, found)
		}
	}
	for _, value := range []string{"changeme", "your-key-here", "YOUR_API_KEY", "<your token>", "xxxxxxxx", "********"} {
		text := `password = "` + value + `"`
		if masked, hidden := Mask("a.go", text); masked != text || hidden != 0 {
			t.Errorf("%q became %q", text, masked)
		}
		if found := Find("a.go", text); len(found) != 1 || found[0].Known || !found[0].Example {
			t.Errorf("%q: found %+v", text, found)
		}
	}
}

// Only a value that is a stand-in as a whole is one, and a key of a known
// form is hidden whatever it says of itself.
func TestMask_AnExampleInsideAValueHidesNothingLess(t *testing.T) {
	if _, hidden := Mask("a.go", `password = "example-`+"h7Kq"+`"`); hidden != 1 {
		t.Error("a value that only begins like a stand-in must be hidden")
	}
	text := `id = "` + "AK" + "IA" + "IOSFODNN7" + "EXAMPLE" + `"`
	if _, hidden := Mask("a.go", text); hidden != 1 {
		t.Error("a key of a known form must be hidden")
	}
	if found := Find("a.go", text); len(found) != 1 || !found[0].Known || !found[0].Example {
		t.Errorf("found %+v", found)
	}
}

func TestMask_Twice(t *testing.T) {
	texts := []string{
		"https://" + "‹скрыто:github›" + "@host/x", "a://u:" + "p4ssw0rd" + "@h password=" + "p4ssw0rd",
	}
	for _, c := range knownKinds() {
		texts = append(texts, `apiKey = "`+c.value+`"`, "token: "+c.value, "https://u:"+c.value+"@host", c.value)
	}
	for _, path := range []string{"a.go", "a.yaml", ".env", "a.md", ""} {
		once, _ := Mask(path, strings.Join(texts, "\n"))
		if twice, hidden := Mask(path, once); twice != once || hidden != 0 {
			t.Errorf("%s: %d hidden the second time\n%s\n%s", path, hidden, once, twice)
		}
	}
}

func TestFind_GivesNoValue(t *testing.T) {
	fields := reflect.TypeOf(Match{})
	for i := range fields.NumField() {
		if f := fields.Field(i); f.Type.Kind() == reflect.String && !slices.Contains([]string{"Kind", "Name", "Digest"}, f.Name) {
			t.Errorf("the field %s could hold a value", f.Name)
		}
	}
	for _, c := range knownKinds() {
		found := Find("a.go", `secret := "`+c.value+`"`)
		if len(found) != 1 {
			t.Errorf("%s: %d found", c.kind, len(found))
		}
		if piece := leaks(fmt.Sprintf("%+v", found), c.value, 6); piece != "" {
			t.Errorf("%s: the match shows %d characters of the value", c.kind, len(piece))
		}
	}
}

func FuzzMask(f *testing.F) {
	for _, path := range []string{"a.go", "a.yaml", ".env", ""} {
		f.Add(path, "password: |\n  a1\r\n\tb2\ntoken = \"a\\\"b\" + 'c'")
		f.Add(path, "a://b:c@d `password=${X:-y}` ‹скрыто:x›=z secret:'''")
		f.Add(path, "passwd:0token=\"0000 0000")
		f.Add(path, pemKey("", "\r\n")+"\n"+jwt())
	}
	f.Fuzz(func(t *testing.T, path, text string) {
		masked, hidden := Mask(path, text)
		if strings.Count(masked, "\n") != strings.Count(text, "\n") {
			t.Fatalf("the lines are not the same: %q became %q", text, masked)
		}
		if utf8.ValidString(text) && !utf8.ValidString(masked) {
			t.Fatalf("%q is not UTF-8 any more: %q", text, masked)
		}
		if (hidden == 0) != (masked == text) {
			t.Fatalf("%d hidden, %q became %q", hidden, text, masked)
		}
		if twice, again := Mask(path, masked); twice != masked || again != 0 {
			t.Fatalf("%q became %q and then %q", text, masked, twice)
		}
		for _, m := range Find(path, text) {
			if m.Line < 1 || m.EndLine < m.Line || m.EndLine > strings.Count(text, "\n")+1 {
				t.Fatalf("%+v is outside the text %q", m, text)
			}
		}
	})
}

func BenchmarkMask(b *testing.B) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		b.Fatal(err)
	}
	var source strings.Builder
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			b.Fatal(err)
		}
		source.Write(data)
	}
	const size = 1 << 20
	code := strings.Repeat(source.String(), size/source.Len()+1)[:size]
	for name, text := range map[string]string{
		"code":     code,
		"one line": strings.Repeat(`{"password":"p4ss","token":x,`, size/29),
		"open":     strings.Repeat("token=\"", size/7),
	} {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(text)))
			for b.Loop() {
				Mask("a.go", text)
			}
		})
	}
}

func TestMask_IdentifiersAreNoKeys(t *testing.T) {
	for _, c := range []struct{ path, text string }{
		{"a.py", "def test_authentication_fails_when_token_is_expired_2(self):"},
		{"a.py", "live_updates_are_sent_to_the_client_when_v2_is_on = 1"},
		{"a.c", "gsk_vulkan_image_new_for_d3d12_resource(gsk_gl_shader_args_builder_set_vec2(a))"},
		{"a.css", ".sk-cube-grid-animation-delay-2, .sk-folding-cube-item-number2 {}"},
		{"a.go", "x := npm_config_registry_for_version_2 + hf_transformers_model_name_v2"},
		{"a.go", "const EnvToken = \"GITHUB_TOKEN\""},
		{"a.go", "const EnvSecret = \"SERVICE_CREDENTIALS\""},
		{"a.go", "const HeaderAuthorization = \"Authorization\""},
		{"a.sh", "TOKEN=`cat /run/token`"},
	} {
		if masked, _ := Mask(c.path, c.text); masked != c.text {
			t.Errorf("%q became %q", c.text, masked)
		}
	}
}

func TestMask_ValueOnTheNextLine(t *testing.T) {
	const word = "hunter2" + "hunter"
	for _, c := range []struct{ path, frame string }{
		{"a.ts", "const apiToken =\n  \"%s\";"},
		{"a.ts", "x = {\n  password:\n    \"%s\",\n}"},
		{"a.json", "{\"password\":\r\n \"%s\"}"},
		{"a.py", "password = (\n    '%s'\n)"},
		{"a.py", "password = \\\n    '%s'"},
		{"a.go", "const apiToken string =\n\t\"%s\""},
		{"a.ts", "const token = process.env.API_TOKEN || \"%s\";"},
		{"a.ts", "const token = process.env.API_TOKEN ??\n  '%s';"},
		{"a.ts", "const token = process.env['API_TOKEN'] || '%s';"},
		{"a.py", "token = os.getenv('API_TOKEN') or '%s'"},
		{"a.ts", "const token = process.env.X || \"%s\";"},
		{"a.ts", "const token: string = process.env[\"X\"] ?? opts.x\n    ?? \"%s\";"},
		{"a.ts", "run({ token: opts.t || '%s' })"},
		{"a.ts", "const t = process.env.API_TOKEN || '%s';"},
		{"a.py", "password = os.environ.get('X', '') or '%s'"},
		{"README.md", "    const token = process.env.X || '%s'"},
		{"a.py", "d = {\n    'password':\n        '%s'}"},
		{"", "{\"password\":\n \"%s\"}"},
		{"a.md", "```json\n{\n  \"a\": 1, \"password\":\n    \"%s\"\n}\n```"},
		{"", "{'password':\n '%s'}"},
		{"a.md", "{\n  \"password\":\r\n    \"%s\",\n}"},
	} {
		text := strings.Replace(c.frame, "%s", word, 1)
		if masked, hidden := Mask(c.path, text); masked != strings.Replace(c.frame, "%s", "‹скрыто:named›", 1) || hidden != 1 {
			t.Errorf("%s: %q, %d hidden", c.path, masked, hidden)
		}
	}
	for _, text := range []string{"password:\n  \"min_length\": 8\n", "token:\n  'a': 1\n"} {
		if masked, _ := Mask("a.yaml", text); masked != text {
			t.Errorf("%q became %q", text, masked)
		}
	}
}

// What is used when a variable is not set is a secret wherever it goes, and
// not only behind a name of its own.
func TestMask_FallbackThatIsPassedOn(t *testing.T) {
	const word = "hunter2" + "hunter"
	for _, c := range []struct{ path, frame string }{
		{"a.js", "jwt.sign(payload, process.env.JWT_SECRET || \"%s\")"},
		{"a.js", "return process.env.API_TOKEN || \"%s\";"},
		{"a.ts", "app.use(session(process.env.SESSION_SECRET ?? '%s'))"},
		{"a.ts", "const f = () => process.env.API_TOKEN || \"%s\""},
		{"a.ts", "const c = make(a, process.env.API_TOKEN || \"%s\")"},
		{"a.ts", "const t =\n  process.env.API_TOKEN || '%s'"},
		{"a.ts", "const c = make<Client>(process.env.API_TOKEN || '%s')"},
		{"a.js", "if (!a) return process.env.API_TOKEN || '%s'"},
		{"a.js", "if (!a) connect(process.env.API_TOKEN || '%s')"},
		{"a.js", "if (!jwt.verify(t, process.env.JWT_SECRET || '%s')) {"},
		{"a.js", "if (verify(process.env.JWT_SECRET || '%s')) {"},
		{"a.py", "return os.environ.get(\"API_TOKEN\") or \"%s\""},
		{"a.py", "connect(os.getenv(\"DB_PASSWORD\") or \"%s\")"},
		{"a.js", "if (req.key !== (process.env.API_TOKEN || \"%s\")) return"},
		{"a.js", "const ok = req.key === (process.env.API_TOKEN || '%s')"},
		{"a.js", "return key === (process.env.API_TOKEN || '%s');"},
		{"a.js", "if (a < (process.env.API_TOKEN || '%s')) {"},
		{"a.py", "if token != (os.getenv(\"API_TOKEN\") or \"%s\"):"},
		{"a.py", "assert key == (os.getenv(\"API_TOKEN\") or \"%s\")"},
		{"a.py", "if key is not (os.getenv(\"API_TOKEN\") or \"%s\"):"},
		{"a.py", "ok = key in (os.getenv(\"API_TOKEN\") or \"%s\")"},
		{"a.pl", "return $key eq ($token || \"%s\");"},
		{"a.js", "const token = process.env.X || '%s'\nis.ok()"},
		{"a.js", "const token = process.env.X || '%s'\nin_use()"},
		{"a.js", "if ((process.env.API_TOKEN || \"%s\") !== a) {"},
		{"a.js", "if (a && (process.env.API_TOKEN ?? '%s') === b) {"},
		{"a.js", "if (((process.env.API_TOKEN || '%s')) == a) {"},
		{"a.py", "if (os.getenv(\"API_TOKEN\") or \"%s\") != key:"},
		{"a.py", "if (os.getenv(\"API_TOKEN\") or \"%s\") not in keys:"},
		{"a.rb", "unless (ENV['API_TOKEN'] || '%s') == key"},
		{"a.js", "if (a !== ((token || \"%s\"))) {"},
		{"a.js", "if (a !== ( (token || '%s') )) {"},
		{"a.js", "if (verify((token || '%s'))) {"},
		{"a.py", "return os.environ.get('API_TOKEN', '') or \"%s\""},
		{"a.py", "connect(os.getenv(\"DB_PASSWORD\", None) or '%s')"},
		{"a.py", "return os.environ.get(\"API_TOKEN\", \"\") or opts.t or \"%s\""},
		{"a.js", "return process.env.API_TOKEN || opts.t || \"%s\""},
		{"a.js", "connect(process.env.API_TOKEN || env['X'] ||\n  read('x') || \"%s\")"},
		{"a.php", "return getenv('API_TOKEN') ?: $this->t ?: '%s';"},
		{"a.js", "token ??= \"%s\""},
		{"a.js", "opts.token ||= '%s';"},
		{"a.js", "this.token ??= process.env.X ?? '%s';"},
		{"a.rb", "@token ||= \"%s\""},
		{"a.rb", "ENV['API_TOKEN'] ||= '%s'"},
		{"a.rb", "@token ||= ENV['X'] || '%s'"},
		{"a.rb", "ENV.fetch('API_TOKEN') { \"%s\" }"},
		{"a.rb", "connect(ENV.fetch(\"DB_PASSWORD\") { |name| '%s' })"},
		{"a.rb", "ENV.fetch('API_TOKEN') do\n  '%s'\nend"},
		{"a.pl", "return $ENV{API_TOKEN} || \"%s\";"},
		{"a.pl", "connect($ENV{'DB_PASSWORD'} || '%s');"},
		{"a.pl", "return $opts->{token} // $ENV{X} // '%s';"},
		{"a.pl", "if ($key eq ($ENV{API_TOKEN} || '%s')) {"},
		{"a.py", "if a: return os.getenv(\"API_TOKEN\") or \"%s\""},
		{"a.rb", "return ENV['API_TOKEN'] || '%s'"},
		{"a.rb", "connect(ENV[\"DB_PASSWORD\"] || \"%s\")"},
		{"a.php", "return getenv('API_TOKEN') ?: '%s';"},
		{"a.php", "connect($host, $_ENV['DB_PASSWORD'] ?? '%s');"},
		{"a.php", "return $this->token ?: '%s';"},
		{"a.kt", "return System.getenv(\"API_TOKEN\") ?: \"%s\""},
		{"a.kt", "connect(System.getenv(\"DB_PASSWORD\") ?: \"%s\")"},
		{"a.cs", "return Environment.GetEnvironmentVariable(\"API_TOKEN\") ?? \"%s\";"},
		{"a.cs", "Connect(config[\"Password\"] ?? \"%s\");"},
		{"a.js", "return !!process.env." + strings.Repeat("ab_", 34) + ".token || '%s'"},
		{"a.pl", "$token //= '%s';"},
		{"a.pl", "$ENV{API_TOKEN} ||= \"%s\";"},
		{"a.pl", "$ENV{'API_TOKEN'} //= '%s';"},
		{"a.pl", "$self->{token} = $ENV{X} // '%s';"},
		{"a.pm", "$self->{token} = '%s';"},
		{"a.py", "return os.getenv(\"API_TOKEN\", \"%s\")"},
		{"a.py", "t = os.environ.get('API_TOKEN', '%s')"},
		{"a.py", "t = env.str('API_TOKEN', default='%s')"},
		{"a.py", "t = os.environ.get('API_TOKEN',\n    '%s')"},
		{"a.py", "return os.environ.get('API_TOKEN', default='') or '%s'"},
		{"a.py", "if os.getenv('API_TOKEN', '%s') == key:"},
		{"a.rb", "connect(ENV.fetch('DB_PASSWORD', '%s'))"},
		{"a.js", "const t = getEnv('API_TOKEN', '%s')"},
		{"a.ts", "connect(env.get(\"API_TOKEN\", \"%s\"))"},
		{"a.ts", "connect(env(`API_TOKEN`, `%s`))"},
	} {
		text := strings.Replace(c.frame, "%s", word, 1)
		if masked, hidden := Mask(c.path, text); masked != strings.Replace(c.frame, "%s", "‹скрыто:named›", 1) || hidden != 1 {
			t.Errorf("%s: %q, %d hidden", c.path, masked, hidden)
		}
	}
}

func TestMask_DollarByLanguage(t *testing.T) {
	const mark = "‹скрыто:named›"
	for _, c := range []struct{ path, text, want string }{
		{"a.go", `password := "$ecret` + `pass"`, `password := "` + mark + `"`},
		{"a.go", `password := "$uper` + `Man"`, `password := "` + mark + `"`},
		{"a.go", `password := "Your$` + `ecret"`, `password := "` + mark + `"`},
		{"a.json", `{"password":"$ecret` + `pass"}`, `{"password":"` + mark + `"}`},
		{"a.toml", `password = "$ecret` + `pass"`, `password = "` + mark + `"`},
		{"a.sh", `PASSWORD='$ecret` + `pass'`, `PASSWORD='` + mark + `'`},
		{"a.php", `$password = '$ecret` + `pass';`, `$password = '` + mark + `';`},
		{"a.yaml", "password: $ecret" + "pass", "password: " + mark},
		{"a.sh", `PASSWORD="$db_password"`, ""},
		{"a.php", `$password = "$secret";`, ""},
		{"a.kt", `val token = "$token"`, ""},
		{".env", `DB_PASSWORD="$OTHER_NAME"`, ""},
		{"a.yaml", "password: $DB_PASS", ""},
		{"README.md", `DB_PASSWORD="$OTHER_NAME" ./run`, ""},
		{"a.ts", "const token = `${prefix}`", ""},
		{"a.go", `cmd := "password=$DB_PASS ./run"`, ""},
	} {
		if c.want == "" {
			c.want = c.text
		}
		if masked, _ := Mask(c.path, c.text); masked != c.want {
			t.Errorf("%s: %q became %q", c.path, c.text, masked)
		}
	}
}

func TestMask_Addresses(t *testing.T) {
	commit, key := noise(hexes, 40, 70), noise(letters, 40, 71)
	for _, text := range []string{
		"https://github.com/x/y/commit/" + commit,
		"https://github.com/x/y/blob/" + commit + "/a/b.go#L3",
		"see https://github.com/x/y/tree/" + commit + " there",
		"https://raw.githubusercontent.com/x/y/" + commit + "/README.md",
		"https://github.com/x/y/compare/" + commit + "..." + noise(hexes, 40, 72),
		"http://h:8080?email=a@b",
		"http://localhost:8080#x@y",
		"fetch(`http://localhost:${port}/users/@me`)",
		"get(\"http://127.0.0.1:%d/users/a@b\")",
	} {
		if masked, _ := Mask("a.go", text); masked != text {
			t.Errorf("%q became %q", text, masked)
		}
	}
	text := "https://host.example/some/long/path/of/words/" + key + "/more?x=1"
	if masked, _ := Mask("a.go", text); masked != strings.Replace(text, key, "‹скрыто:random›", 1) {
		t.Errorf("only the key must go: %q", masked)
	}
	if masked, hidden := Mask("a.go", "http://u:8080"+"abc@h/x"); hidden != 1 {
		t.Errorf("a password of digits first: %q", masked)
	}
}

func TestMask_ChecksumIsNamedSo(t *testing.T) {
	hex32, hex40, hex64 := noise(hexes, 32, 80), noise(hexes, 40, 81), noise(hexes, 64, 82)
	for _, text := range []string{
		`hashKey := "` + hex64 + `"`,
		`HashKey: []byte("` + hex32 + `"),`,
		`rehash(1); k := "` + hex64 + `"`,
		`{"commit":"abc","sessionid":"` + hex40 + `"}`,
		`passwordHash := "` + hex64 + `"`,
		`x := "` + hex32 + `" // the hash`,
	} {
		if masked, hidden := Mask("a.go", text); hidden != 1 {
			t.Errorf("%q", masked)
		}
	}
	for _, text := range []string{
		`const wantSHA256 = "` + hex64 + `"`,
		`{"commit": "` + hex40 + `", "file_hash":"` + hex64 + `"}`,
		`digest := "sha256:` + hex64 + `"`,
		"git show commit " + hex40,
		"sha256sum: " + hex64,
		"image: a@sha256:" + hex64,
	} {
		if masked, _ := Mask("a.go", text); masked != text {
			t.Errorf("%q became %q", text, masked)
		}
	}
}

func TestMask_PublicKeysStay(t *testing.T) {
	body := make([]string, 30)
	for i := range body {
		body[i] = noise(letters+"+/", 64, uint32(100+i))
	}
	lines := strings.Join(body, "\n")
	for _, text := range []string{
		"-----BEGIN CERTIFICATE-----\n" + lines + "\n-----END CERTIFICATE-----\n",
		"-----BEGIN CERTIFICATE----- " + strings.Join(body, " ") + " " + body[0][:20] + "== -----END CERTIFICATE-----",
		"-----BEGIN PUBLIC KEY-----\n" + lines + "\n-----END PUBLIC KEY-----\n",
		"ca := \"-----BEGIN CERTIFICATE-----\\n" + strings.Join(body, "\\n") + "\\n-----END CERTIFICATE-----\"",
		"ssh-ed25519 AAAAC3Nza" + noise(letters, 60, 5) + " me@host",
		"ssh-rsa AAAAB3Nza" + noise(letters+"+/", 360, 6) + "== me@host",
		"ecdsa-sha2-nistp256 AAAAE2Vj" + noise(letters, 130, 7) + "=",
	} {
		if masked, hidden := Mask("a.txt", text); hidden != 0 {
			t.Errorf("%.40q: %d hidden", text, hidden)
		} else if found := Find("a.txt", text); masked != text || len(found) != 0 {
			t.Errorf("%.40q: found %+v", text, found)
		}
	}
	both := "-----BEGIN CERTIFICATE-----\n" + lines + "\n-----END CERTIFICATE-----\n" + pemKey("", "\n")
	if found := Find("a.pem", both); len(found) != 1 || found[0].Kind != "private_key" {
		t.Errorf("found %+v", found)
	}
}

// The time grows with the text and not with its square: from every name a
// value could be read again to the end of a line that never ends.
func TestMask_LongLinesTakeNoLongTime(t *testing.T) {
	const size = 1 << 17
	repeat := func(s string) string { return strings.Repeat(s, size/len(s)) }
	for name, c := range map[string]struct{ path, text string }{
		"one value":        {"a.go", `password = "` + repeat("ab12") + `"`},
		"one env value":    {".env", "PASSWORD=" + repeat("ab12")},
		"references":       {"a.yaml", repeat("token=$x ")},
		"yaml names":       {"a.yaml", repeat("token:")},
		"names in a chain": {"a.md", repeat("token=")},
		"calls":            {"a.go", repeat("TOKEN=a(")},
		"unclosed":         {"a.go", repeat(`token="`)},
		"unclosed of two":  {"a.go", `token='` + repeat(`token="a\"`)},
		"backticks":        {"a.go", repeat("token=`\n")},
		"triple":           {"a.py", repeat(`token="""a`)},
		"addresses":        {"a.go", repeat("a://a:")},
		"prefixes":         {"a.go", repeat("sk-")},
		"key headers":      {"a.go", repeat("-----BEGIN PRIVATE KEY-----")},
		"public headers":   {"a.go", repeat("-----BEGIN CERTIFICATE-----")},
		"slashes":          {"a.go", repeat("a1/")},
		"fallbacks":        {"a.js", repeat("f(a.token || 'b1',")},
		"tokens":           {"a.js", repeat("-eyJ")},
		"names and signs":  {"a.pl", repeat("token//")},
		"key ends":         {"a.go", repeat("-----END PRIVATE KEY-----")},
		"json":             {"a.json", repeat(`{"password":"p4ss","token":x,`)},
	} {
		began := time.Now()
		masked, _ := Mask(c.path, c.text)
		took := time.Since(began)
		t.Logf("%s: %v", name, took)
		if took > 10*time.Second {
			t.Errorf("%s: %v for 128 KiB", name, took)
		}
		if strings.HasPrefix(name, "one") && strings.Contains(masked, "ab12") {
			t.Errorf("%s: a part of it is left", name)
		}
	}
}

func TestMask_WhatFollowsANameIsNoValue(t *testing.T) {
	sum := noise(letters+"+/", 40, 90)
	for _, c := range []struct{ path, text string }{
		{"a.py", "async def login(form) -> Token:\n    \"\"\"Log the user in.\n\n    More of it.\n    \"\"\"\n"},
		{"a.py", "class ApiToken:\n    'What a client sends'\n"},
		{"a.py", "os.environ.get('API_TOKEN', '')"},
		{"a.py", "os.getenv('API_TOKEN', None)"},
		{"a.py", "parser.add_argument('--token', 'the token of the user')"},
		{"a.py", "monkeypatch.delenv('API_TOKEN', 'it is not needed')"},
		{"a.js", "t('login.password', 'Enter it here')"},
		{"a.pl", "if ($h{token} == 'none of them') {"},
		{"a.pyi", "class Token:\r\n    \"What a client sends\"\r\n"},
		{"a.py", "if password:\n    \"\"\"nothing to do\"\"\"\n"},
		{"a.py", "except BadToken:\n    \"ignored on purpose\"\n"},
		{"a.md", "The password:\n\"it must be long\"\n"},
		{"", "The \"password\":\n\"it must be long\"\n"},
		{"a.md", "Enter the token or 'q' to quit"},
		{"a.txt", "note: the token or 'quit it' ends this"},
		{"a.py", "if token or \"abc def\" in name:"},
		{"a.js", "if (!token || 'x1y2' === y) {"},
		{"a.js", "if (a === token || 'x1y2' === y) {"},
		{"a.js", "if (token || 'x1y2') {"},
		{"a.js", "} else if (a && process.env.API_TOKEN || 'x1y2') {"},
		{"a.js", "while (!a.token || 'x1y2' in seen) {"},
		{"a.js", "return token || 'x1y2' === y"},
		{"a.js", "const ok = a.b !== this.token || 'x1y2'"},
		{"a.js", "const ok = !process.env['API_TOKEN'] || 'x1y2'"},
		{"a.py", "elif os.getenv(\"API_TOKEN\") or 'x1y2':"},
		{"a.py", "return token or 'x1y2' in names"},
		{"a.py", "return token or 'x1y2' not in names"},
		{"a.py", "ok = not token or 'x1y2'"},
		{"a.py", "ok = not (token or 'x1y2')"},
		{"a.py", "ok = a is not token or 'x1y2'"},
		{"a.py", "ok = a in token or 'x1y2'"},
		{"a.js", "const ok = !(token || 'x1y2')"},
		{"a.js", "if (a && (token || 'x1y2')) {"},
		{"a.js", "if ((token || 'x1y2')) {"},
		{"a.js", "if ((a === b) && ((token || 'x1y2'))) {"},
		{"a.js", "if ((token || 'x1y2') && a === b) {"},
		{"a.js", "if (token || a.b || 'x1y2') {"},
		{"a.js", "return token || a || 'x1y2' === y"},
		{"a.js", "const ok = !token || a || 'x1y2'"},
		{"a.py", "if os.environ.get('API_TOKEN', '') or 'x1y2':"},
		{"a.py", "ok = not os.environ.get('API_TOKEN', '') or 'x1y2'"},
		{"a.rb", "describe('token') { 'x1y2' }"},
		{"a.rb", "it 'has a token' do\n  'x1y2'\nend"},
		{"a.pl", "if ($ENV{API_TOKEN} || 'x1y2') {"},
		{"a.pl", "if ($h{a} && $ENV{API_TOKEN} || 'x1y2') {"},
		{"a.pl", "return !$ENV{API_TOKEN} || 'x1y2';"},
		{"a.pl", "return $a eq $ENV{API_TOKEN} || 'x1y2';"},
		{"a.md", "Use the token || a key || 'x1y2z3' here"},
		{"a.rb", "if ENV['API_TOKEN'] || 'x1y2'"},
		{"a.php", "if ($this->token ?: 'x1y2') {"},
		{"a.php", "return $a == $this->token || 'x1y2';"},
		{"a.kt", "while (token ?: 'x1y2') {"},
		{"a.cs", "if (a > b.Token || \"x1y2\" != c)"},
		{"a.md", "Use your token || 'x1y2z3' here"},
		{"a.json", `{"scripts": {"release": "npm publish --token=$NPM_TOKEN"}}`},
		{"a.ini", "password = $DB_PASS"},
		{"Jenkinsfile", `def token = "$TOKEN_X"`},
		{"a.scala", `val token = s"$prefix"`},
		{"a.swift", `let token = "\(prefix)"`},
		{"a.txt", "ACCA" + "ACGTTGCAACGTTGCA"},
		{"a.html", "<img src=\"data:image/png;base64," + sum + "/EA" + "AA" + noise(letters, 60, 91) + "\">"},
	} {
		if masked, _ := Mask(c.path, c.text); masked != c.text {
			t.Errorf("%s: %q became %q", c.path, c.text, masked)
		}
	}
}

func TestMask_SecretsThatLookLikeSomethingElse(t *testing.T) {
	key := noise(letters, 64, 92)
	for _, c := range []struct{ path, frame, value, kind string }{
		{"a.go", `password = "%s"`, "TOP_SECRET" + "_123", "named"},
		{"a.py", `api_hash = "%s"`, noise(hexes, 32, 93), "named"},
		{"a.py", `apiHash = "%s"`, noise(hexes, 32, 94), "named"},
		{"a.swift", `let token = "\(prefix)%s"`, "hunter2hunter", "named"},
		{"a.go", "begin := \"-----BEGIN CERTIFICATE-----\"\nk := \"%s\"\nend := \"-----END CERTIFICATE-----\"", key, "random"},
		{"a.go", "x := \"%s\"", "AK" + "IA" + "QWERTYUIOPASDFGH", "aws_id"},
	} {
		text := strings.Replace(c.frame, "%s", c.value, 1)
		if masked, hidden := Mask(c.path, text); hidden != 1 || strings.Contains(masked, c.value) {
			t.Errorf("%s: %q, %d hidden", c.frame, masked, hidden)
		}
		if found := Find(c.path, text); len(found) != 1 || found[0].Kind != c.kind || found[0].Known {
			t.Errorf("%s: found %+v", c.frame, found)
		}
	}
	// The mark of a client secret is enough: its tail can be cut by "-" and "_".
	for seed := range uint32(2000) {
		if value := "GOC" + "SPX-" + noise(letters+"-_", 28, seed); len(Find("a.go", "x := \""+value+"\"")) != 1 {
			t.Errorf("the client secret of seed %d is missed", seed)
		}
	}
}

// What stands between the two lines of a key has to read as one, and the last
// line is enough to know the lines before it.
func TestMask_PrivateKeyLines(t *testing.T) {
	const mark = "‹скрыто:private_key›"
	key := pemKey("RSA ", "\n")
	begin, rest, _ := strings.Cut(key, "\n")
	end := key[strings.LastIndex(key, "\n")+1:]
	commit := noise(hexes, 40, 200)
	for _, text := range []string{
		"want " + begin + "\ncommit " + commit + " fixes it\nwant " + end,
		`{"a":"want ` + begin + `","commit":"` + commit + `","c":"want ` + end + `"}`,
		"commit " + commit + "\nends with " + end,
	} {
		if masked, hidden := Mask("a.md", text); hidden != 0 {
			t.Errorf("%q became %q", text, masked)
		}
	}
	for _, text := range []string{key, rest, rest[20:], rest[70:], strings.ReplaceAll(rest, "\n", "\\n"), strings.ReplaceAll(key, "\n", "\n 12 | "), "\"" + strings.ReplaceAll(rest, "\n", "\",\n\"")} {
		masked, _ := Mask("a.md", "it printed:\n"+text+"\nand stopped")
		if !strings.Contains(masked, mark) || leaks(masked, key, 9) != "" && !strings.Contains(masked, "-----") || !strings.HasPrefix(masked, "it printed:\n") || !strings.HasSuffix(masked, "\nand stopped") {
			t.Errorf("%q became %q", text, masked)
		}
		for _, line := range strings.Split(rest, "\n")[:2] {
			if leaks(masked, line, 9) != "" {
				t.Errorf("a line is left in %q", masked)
			}
		}
	}
}

// The time grows with the text, not with its square.
func TestMask_RepeatedBeginningsTakeNoLongTime(t *testing.T) {
	begins := []string{"-----BEGIN " + "PRIVATE KEY-----", "-----END " + "PRIVATE KEY-----", noise(letters, 64, 201) + "\n", "0Q" + "~", "a://b:"}
	last := ""
	for _, k := range keys {
		if k.kind != last { // the others of a kind are read the same way
			begins = append(begins, k.prefix)
		}
		last = k.kind
	}
	took := func(text string) time.Duration {
		best := time.Hour
		for range 3 { // the machine has other work
			began := time.Now()
			Mask("a.go", text)
			best = min(best, time.Since(began))
			if best < 50*time.Millisecond {
				break
			}
		}
		return best
	}
	for _, begin := range begins {
		for _, unit := range []string{begin, "-" + begin, begin + "a."} {
			long := took(strings.Repeat(unit, (16<<10)/len(unit)))
			if long < 150*time.Millisecond {
				continue
			}
			// Four times the text: 4 times as long, 16 when it is the square.
			if short := took(strings.Repeat(unit, (4<<10)/len(unit))); long > 9*short {
				t.Errorf("%q: 4 KiB take %v and 16 KiB %v", unit, short, long)
			}
		}
	}
}

func TestMask_GoogleAndBasic(t *testing.T) {
	for _, c := range []struct{ frame, value string }{
		{"client %s refused", "GOC" + "SPX-" + noise(letters, 28, 202)},
		{"it is %s, refused", "ya" + "29." + noise(letters, 60, 203)},
		{"Authorization: Basic %s", noise(letters, 24, 204)},
		{"curl -H 'authorization: basic %s' x", noise(letters, 24, 205)},
		{"h" + "f_%s refused", noise(letters, 34, 206) + "-" + noise(letters, 20, 207)},
		{"np" + "m_%s refused", noise(letters, 36, 208) + "_" + noise(letters, 20, 209)},
	} {
		if masked, _ := Mask("", strings.Replace(c.frame, "%s", c.value, 1)); leaks(masked, c.value, 6) != "" {
			t.Errorf("%q became %q", c.frame, masked)
		}
	}
}

func TestFind_TellsRandomValuesFromWords(t *testing.T) {
	const small, digits = "abcdefghijklmnopqrstuvwxyz", "0123456789"
	for value, want := range map[string]bool{
		noise(small+strings.ToUpper(small)+digits, 32, 71): true,
		noise("0123456789abcdef", 40, 72):                  true,
		"postgres":                                         false,
		"correct-horse-battery-staple":                     false,
		"minio-client-secret-2024":                         false,
		noise(small+digits, 10, 73):                        false, // too short to tell
	} {
		for _, text := range []string{"password: " + value, "db: postgres://app:" + value + "@db/app"} {
			got := Find("a.yml", text)
			if len(got) != 1 || got[0].Random != want {
				t.Errorf("%d found with %d characters, want random: %v; %+v", len(got), len(value), want, got)
			}
		}
	}
}

// A digest tells two keys of a provider apart, whatever is in them. Of what
// somebody may have thought up there is none: whoever has the digest could try
// words until one fits.
func TestFind_DigestsOnlyWhatNobodyCanGuess(t *testing.T) {
	key, other := "gh"+"p_"+noise(letters, 36, 81), "gh"+"p_"+noise(letters, 36, 82)
	digest := func(path, text string) string {
		t.Helper()
		got := Find(path, text)
		if len(got) != 1 {
			t.Fatalf("%d found", len(got))
		}
		return got[0].Digest
	}
	one := digest("a.txt", key)
	if len(one) != 8 || strings.Trim(one, hexes) != "" || one != digest("a.go", "\n\nx := \""+key+"\"") || one == digest("a.txt", other) {
		t.Errorf("%q does not name the key", one)
	}
	for _, c := range append(knownKinds(), moreForms()...) {
		short := c.kind == "alibaba" || c.kind == "gitlab" || c.kind == "square" || c.kind == "supabase"
		if d := digest("a.txt", c.value); !short && (d != "") != (c.known && c.kind != "jwt") {
			t.Errorf("%s: the digest is %q", c.kind, d)
		}
	}
	plain := pemKey("", "\n")
	if d := digest("a.key", plain); len(d) != 8 || d != digest("a.key", strings.ReplaceAll(plain, "\n", "\r\n")) ||
		d != digest("a.yml", "key: |\n  "+strings.ReplaceAll(plain, "\n", "\n  ")) || d != digest("a.go", "k = \""+strings.ReplaceAll(plain, "\n", "\\n")+"\"") {
		t.Errorf("%q: a private key is another one when it is written otherwise", d)
	}
	for _, text := range []string{
		"password: " + noise(letters, 32, 83), "password: hunter2", "db: postgres://app:" + noise(letters, 32, 84) + "@db/app",
		"token: " + jwt(), "key: sk" + "_live_" + "passwordpassword", "key: sk" + "_live_" + noise(letters, 23, 90), "x: " + noise(letters, 40, 85),
	} {
		if d := digest("a.yml", text); d != "" {
			t.Errorf("%d characters have the digest %s", len(text), d)
		}
	}
}

func TestFind_NamesWhatTheValueWasGivenTo(t *testing.T) {
	value, key := noise(letters, 32, 86), "gh"+"p_"+noise(letters, 36, 87)
	for text, want := range map[string]string{
		"api_key: " + value:                             "api_key",
		"\"dbPassword\": \"" + value + "\"":             "dbPassword",
		"db: postgres://app:" + value + "@db/app":       "",
		value + "_token: " + value:                      "", // may be a value itself
		key + "API_TOKEN=" + value:                      "",
		strings.Repeat("long_", 20) + "token: " + value: "",
	} {
		for _, m := range Find("a.yml", text) {
			if m.Name != want {
				t.Errorf("%q is the name, want %q", m.Name, want)
			}
		}
	}
}

func TestMaskKnown(t *testing.T) {
	key := "gh" + "p_" + noise(letters, 36, 88)
	for text, want := range map[string]string{
		"a/" + key + ".yml":                           "a/‹скрыто:github›.yml",
		"web/index-" + noise(letters, 32, 89) + ".js": "web/index-" + noise(letters, 32, 89) + ".js",
		"docs/password=hunter22.txt":                  "docs/password=hunter22.txt",
		"a.go":                                        "a.go",
	} {
		if got := MaskKnown(text); got != want {
			t.Errorf("%d characters became %q", len(text), got)
		}
	}
}

func TestFind_TellsTheSecretHalfOfAnAWSKey(t *testing.T) {
	for text, want := range map[string]bool{
		"aws_secret: " + noise(letters+"/+", 40, 91):     true,
		"f('" + noise(letters, 40, 92) + "')":            true,
		"aws_secret: " + noise(hexes, 40, 93):            false,
		"aws_secret: " + noise(letters, 41, 94):          false,
		"aws_secret: " + noise(letters, 32, 95):          false,
		"aws_secret: gh" + "p_" + noise(letters, 36, 96): false,
	} {
		got := Find("a.yml", text)
		if len(got) != 1 || got[0].AWSSecret != want {
			t.Errorf("%d characters, want %v: %+v", len(text), want, got)
		}
	}
}
