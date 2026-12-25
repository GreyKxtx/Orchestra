package secretscan

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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

type knownKind struct{ kind, value string }

func knownKinds() []knownKind {
	n := func(size int, seed uint32) string { return noise(letters, size, seed) }
	return []knownKind{
		{"anthropic", "sk-" + "ant-api03-" + n(80, 1)},
		{"openai", "sk-" + "proj-" + n(90, 2)},
		{"openai", "sk-" + "svcacct-" + n(60, 3)},
		{"openrouter", "sk-" + "or-v1-" + noise(hexes, 64, 4)},
		{"model_key", "sk-" + n(48, 5)},
		{"model_key", "sk-" + noise(hexes, 32, 6)},
		{"model_key", "sk-" + "ab-" + noise(hexes, 8, 7) + "-" + noise(hexes, 4, 8) + "-" + noise(hexes, 4, 9) + "-" + noise(hexes, 12, 10)},
		{"google", "AI" + "za" + n(35, 7)},
		{"groq", "gs" + "k_" + n(52, 8)},
		{"xai", "xa" + "i-" + n(80, 9)},
		{"huggingface", "h" + "f_" + n(34, 10)},
		{"replicate", "r" + "8_" + n(37, 11)},
		{"perplexity", "pp" + "lx-" + n(48, 12)},
		{"nvidia", "nv" + "api-" + n(64, 13)},
		{"aws", "AK" + "IA" + noise(uppers+"234567", 16, 14)},
		{"aws", "AS" + "IA" + noise(uppers+"234567", 16, 15)},
		{"google", "GOC" + "SPX-" + n(28, 16)},
		{"google", "ya" + "29." + n(80, 17)},
		{"azure", "8Q" + "~" + n(34, 18)},
		{"alibaba", "LT" + "AI" + n(20, 19)},
		{"digitalocean", "do" + "p_v1_" + noise(hexes, 64, 20)},
		{"databricks", "da" + "pi" + noise(hexes, 32, 21)},
		{"vault", "hv" + "s." + n(40, 22)},
		{"supabase", "sb" + "p_" + noise(hexes, 40, 23)},
		{"github", "gh" + "p_" + n(36, 24)},
		{"github", "gh" + "s_" + n(36, 25)},
		{"github", "github" + "_pat_" + n(22, 26) + "_" + n(59, 27)},
		{"gitlab", "gl" + "pat-" + n(20, 28)},
		{"bitbucket", "AT" + "BB" + n(32, 29)},
		{"atlassian", "ATA" + "TT3" + n(120, 30)},
		{"npm", "np" + "m_" + n(36, 31)},
		{"pypi", "py" + "pi-" + "AgE" + n(80, 32)},
		{"gems", "ruby" + "gems_" + noise(hexes, 48, 33)},
		{"docker", "dck" + "r_pat_" + n(27, 34)},
		{"stripe", "sk" + "_live_" + n(24, 35)},
		{"stripe", "rk" + "_test_" + n(24, 36)},
		{"stripe", "wh" + "sec_" + n(32, 37)},
		{"square", "sq0" + "csp-" + n(43, 38)},
		{"shopify", "shp" + "at_" + noise(hexes, 32, 39)},
		{"razorpay", "rzp" + "_live_" + n(14, 40)},
		{"braintree", "access_token$" + "production$" + noise(lowers+digits, 16, 41) + "$" + noise(hexes, 32, 42)},
		{"yookassa", "li" + "ve_" + n(43, 43)},
		{"slack", "xo" + "xb-" + noise(digits, 12, 44) + "-" + n(24, 45)},
		{"sendgrid", "S" + "G." + n(22, 46) + "." + n(43, 47)},
		{"private_key", pemKey("", "\n")},
		{"private_key", pemKey("RSA ", "\n")},
		{"jwt", jwt()},
	}
}

func TestMask_KnownKindsAreHidden(t *testing.T) {
	for i, c := range knownKinds() {
		// In a string, after an escape, alone in a comment, and percent-encoded before.
		for _, frame := range []string{`x := "%s"`, `s = "line\n%s"`, "// %s", "see ?a%%3D%s here"} {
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
				if len(found) != 1 || found[0].Kind != c.kind || !found[0].Known || found[0].Example {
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
		if f := fields.Field(i); f.Type.Kind() == reflect.String && f.Name != "Kind" {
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
