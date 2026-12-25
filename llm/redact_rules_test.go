package llm

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// The whole value goes, whatever a known form in it covers.
func TestRedactSecrets_BearerIsHiddenWhole(t *testing.T) {
	word := func(n int, seed uint32) string { return made(madeWord, n, seed) }
	tail := word(20, 90)
	for _, key := range []string{
		"sk-" + "ant-" + word(30, 1), "gh" + "p_" + word(36, 2), "h" + "f_" + word(34, 3), "np" + "m_" + word(36, 4),
		"pp" + "lx-" + word(48, 5), "sk" + "_live_" + word(24, 6), "xo" + "xb-" + word(24, 7), "AK" + "IA" + made(madeCaps, 16, 8),
		"ey" + "J" + word(20, 9) + "." + word(20, 10) + "." + word(20, 11) + "." + word(20, 12) + "." + word(20, 13),
		word(20, 14) + "/" + word(20, 15) + "+" + word(20, 16) + "==", word(12, 17) + "~" + word(12, 18),
	} {
		for _, sep := range []string{"", ".", "-", "_"} {
			value := key
			if sep != "" {
				value = strings.TrimRight(key, "=") + sep + tail
			}
			for _, frame := range []string{"Authorization: Bearer %s", "sent bearer %s to it", `{"h":"Bearer %s","n":1}`} {
				if got, want := RedactSecrets(strings.Replace(frame, "%s", value, 1)), strings.Replace(frame, "%s", "***", 1); got != want {
					t.Errorf("%.9s… with %q in %q became %q", key, sep, frame, got)
				}
			}
		}
	}
	for _, value := range []string{"h" + "f_" + word(34, 20) + "-" + tail, "np" + "m_" + word(36, 21) + "_" + tail, "gh" + "p_" + word(36, 22) + "-" + tail} {
		if got := RedactSecrets("key " + value + " refused"); got != "key *** refused" {
			t.Errorf("%q", got)
		}
	}
	if got := RedactSecrets("Bearer " + madePEM("", "\n")); strings.Contains(got, made(madeWord+"+/", 64, 2)[:20]) {
		t.Errorf("%q", got)
	}
}

func TestRedactSecrets_GoogleAndBasic(t *testing.T) {
	basic := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	for _, c := range []struct{ frame, value string }{
		{"client %s refused", "GOC" + "SPX-" + made(madeWord+"-_", 28, 1)},
		{"token %s refused", "ya" + "29." + made(madeWord+"-_", 60, 2)},
		{"Authorization: Basic %s\r\nHost: x", basic("a:b")},
		{"authorization: basic %s", basic("user:hunter2hunter")},
		{`curl -H "Authorization: Basic %s" x`, basic("user:pass")},
		{`{"headers":{"Proxy-Authorization":["Basic %s"]}}`, basic("user:pass word")},
		{"the header was Basic %s, refused", basic("user:hunter2")},
	} {
		if got, want := RedactSecrets(strings.Replace(c.frame, "%s", c.value, 1)), strings.Replace(c.frame, "%s", "***", 1); got != want {
			t.Errorf("%q became %q", c.frame, got)
		}
	}
	for _, text := range []string{"a basic configuration", "Basic authentication failed", "Visual Basic 6"} {
		if got := RedactSecrets(text); got != text {
			t.Errorf("%q became %q", text, got)
		}
	}
}

// Go writes & < > as escapes in JSON, whole or cut or inside a line of a log.
func TestRedactSecrets_EscapedCharactersInAValue(t *testing.T) {
	for _, word := range []string{"s3cret&pw77", "s3<cret>pw77", "s3>cret&&pw<77"} {
		for _, text := range []string{"dial postgres://app:" + word + "@db.local/x: refused", "API_TOKEN=" + word + " in env", `DB_PASSWORD="` + word + ` x" in env`} {
			line, _ := json.Marshal(map[string]string{"err": text, "z": "end"})
			for _, in := range []string{string(line), "12:00 INFO " + string(line), string(line[:len(line)-3])} {
				got := RedactSecrets(in)
				if strings.Contains(got, "cret") || strings.Contains(got, "pw") || strings.Contains(got, "77") || !strings.Contains(got, `"z":"e`) {
					t.Errorf("%q became %q", in, got)
				}
			}
		}
	}
}

func TestRedactSecrets_LeavesJSONWhole(t *testing.T) {
	pem, commit := madePEM("", "\n"), made(madeHex, 40, 1)
	for _, c := range []struct {
		in   any
		want string
	}{
		{map[string]any{"key": pem[:120], "privateKeyPassword": "x", "z": 1}, `{"key":"***","privateKeyPassword":"x","z":1}`},
		{[]string{pem[:120], commit, "end"}, `["***","` + commit + `","end"]`},
		{pem[:120], `"***"`},
		{map[string]any{"x": "API_TOKEN=", "y": "b"}, `{"x":"API_TOKEN=","y":"b"}`},
		{map[string]any{"api_key": `a"b`, "y": "b"}, `{"api_key":"***","y":"b"}`},
		{map[string]any{"a": "want " + pem[:27], "b": commit, "c": "want " + pem[len(pem)-25:]}, ""},
		{map[string]any{"body": `{"api_key":"a\"b","n":[1,2]}`}, `{"body":"{\"api_key\":\"***\",\"n\":[1,2]}"}`},
		{strings.Split(pem, "\n"), `["***","***","***","***","***"]`},
	} {
		line, _ := json.Marshal(c.in)
		if c.want == "" {
			c.want = string(line)
		}
		if got := RedactSecrets(string(line)); got != c.want {
			t.Errorf("%s became %s", line, got)
		}
		indented, _ := json.MarshalIndent(c.in, "", "  ")
		var short bytes.Buffer
		if got := RedactSecrets(string(indented)); json.Compact(&short, []byte(got)) != nil || short.String() != c.want {
			t.Errorf("%s became %s", indented, got)
		}
	}
}

func TestRedactSecrets_KeyWithoutItsBeginning(t *testing.T) {
	pem := madePEM("RSA ", "\n")
	end := "-----END " + "RSA PRIVATE" + " KEY-----"
	for _, cut := range []int{40, 60, 100} {
		if got := RedactSecrets(pem[cut:] + "\nserver stopped"); got != "***\nserver stopped" {
			t.Errorf("cut at %d: %q", cut, got)
		}
	}
	body := pem[strings.Index(pem, "\n")+1:]
	if got := RedactSecrets("it printed:\n" + body + "\nand stopped"); got != "it printed:\n***\nand stopped" {
		t.Errorf("%q", got)
	}
	if got := RedactSecrets(`log: {"tail":"printed\n` + strings.ReplaceAll(body, "\n", `\n`) + `\nand stopped"}`); got != `log: {"tail":"printed\n***\nand stopped"}` {
		t.Errorf("%q", got)
	}
	// Neither line, but only the base64 of a private key begins so.
	for _, begin := range []string{"MIIEvQ" + "IBADANBgkqhkiG9w0", "MIIEpA" + "IBAAKCAQEA", "MHcCAQ" + "EEI", "b3BlbnNz" + "aC1rZXktdjEAAAAA"} {
		if got := RedactSecrets("found " + begin + made(madeWord+"+/", 48, 3) + "\n" + made(madeWord+"+/", 64, 4) + "\nmore text"); got != "found ***\nmore text" {
			t.Errorf("%.8s: %q", begin, got)
		}
	}
	for _, text := range []string{
		"ends with " + end, made(madeHex, 64, 1) + "\n" + end, "sum " + made(madeHex, 40, 1) + "\nwant " + end,
		"want -----BEGIN " + "PRIVATE KEY-----\ncommit " + made(madeHex, 40, 1) + " fixes it\nwant -----END " + "PRIVATE KEY-----",
		made(madeWord+"+/", 64, 5) + "\n" + made(madeWord+"+/", 64, 6) + "\n-----END CERTIFICATE-----",
		"MIIDdzCCAl+gAwIBAgIEAgAAuTANBgkqhkiG9w0BAQUFADBaMQswCQYDVQQGEwJJ",
	} {
		if got := RedactSecrets(text); got != text {
			t.Errorf("%q became %q", text, got)
		}
	}
}

func TestRedactSecrets_AssignedValues(t *testing.T) {
	for in, want := range map[string]string{
		`API_TOKEN=""-`:                     `API_TOKEN=***`,
		`A_TOKEN="a b",B_TOKEN="c d",N="e"`: `A_TOKEN=***"e"`,
		`A_TOKEN=a,B_TOKEN='c d' z`:         `A_TOKEN=*** z`,
		`API_TOKEN=""`:                      `API_TOKEN=""`,
		`API_TOKEN="a b"c d`:                `API_TOKEN=*** d`,
		`log {"x":"API_TOKEN=","y":"b"}`:    `log {"x":"API_TOKEN=","y":"b"}`,
		`log {"x":"API_TOKEN=\"a b\" z"}`:   `log {"x":"API_TOKEN=*** z"}`,
		`{"m":"GET /x?token=abc\nDB_PASSWORD=s3cr\u0026etword9\nPORT=1"}`: `{"m":"GET /x?token=***\nDB_PASSWORD=***\nPORT=1"}`,
		`{"m":"{\"u\":\"/x?token=abc\\r\\nA_SECRET=d\\tnext\"}"}`:         `{"m":"{\"u\":\"/x?token=***\\r\\nA_SECRET=***\\tnext\"}"}`,
		`log {"api_key":"a\"b","y":"b"}`:                                  `log {"api_key":"***","y":"b"}`,
		`log "{\"api_key\":\"abc\",\"y\":\"b\"}"`:                         `log "{\"api_key\":\"***\",\"y\":\"b\"}"`,
		`log {"u":"https://h/?token=abc\u0026y=b"}`:                       `log {"u":"https://h/?token=***\u0026y=b"}`,
	} {
		if got := RedactSecrets(in); got != want {
			t.Errorf("%s became %s, want %s", in, got, want)
		}
	}
}

// Objects as a program writes them: whatever is in them, the line parses
// after it, what is no secret stays as it was, and a second pass finds
// nothing.
func TestRedactSecrets_AnyJSON(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	word := func(n int) string { return made(madeWord, n, r.Uint32()) }
	pick := func(from ...string) string { return from[r.IntN(len(from))] }
	const mark = "\x01"
	secret := func() (text string, hidden []string) {
		v := word(24)
		odd := pick("", "&", "<", ">", "&<") // characters that JSON escapes
		switch r.IntN(12) {
		case 0:
			p := madePEM(pick("", "RSA ", "EC "), pick("\n", "\r\n", `\n`))
			return "k " + p + " z", []string{p[45:70], p[len(p)-60 : len(p)-40]}
		case 1:
			p := madePEM("", "\n")
			return p[:100+r.IntN(40)], []string{p[45:70]}
		case 2:
			v = v[:9] + odd + v[9:]
			return "dial pg://app:" + v + "@db/x: no", []string{v[:9], v[len(v)-9:]}
		case 3:
			v = v[:9] + odd + v[9:]
			return "in API_TOKEN=" + v + " there", []string{v[:9], v[len(v)-9:]}
		case 4:
			return `in DB_PASSWORD="` + v[:9] + ` ` + v[9:] + `" there`, []string{v[:9], v[9:]}
		case 5:
			return "Bearer " + "gh" + "p_" + word(36) + "." + v, []string{v}
		case 6:
			return "Bearer " + v[:12] + "/" + v[12:] + "+=", []string{v[:12], v[12:]}
		case 7:
			return `{"api_key":"` + v[:9] + `\"` + v[9:] + `","n":1}`, []string{v[:9], v[9:]}
		case 8:
			return "GET /?a=1&token=" + v + "&b=2", []string{v}
		case 9:
			return "id\tAK" + "IA" + "Q2" + v[:0] + made(madeCaps, 14, 5) + "\n", []string{made(madeCaps, 14, 5)}
		case 10:
			p := madePEM("", "\n")
			return p[60:], []string{p[70:90]}
		default:
			return "np" + "m_" + word(36) + "_" + v, []string{v}
		}
	}
	plain := func() any {
		switch r.IntN(9) {
		case 0:
			return "commit " + made(madeHex, 40, r.Uint32())
		case 1:
			return made(madeHex, 64, r.Uint32())
		case 2:
			return pick(`a "quoted" text`, `C:\new\table`, "a & b < c > d", "ключ — нет", "API_TOKEN=", "-----BEGIN "+"PRIVATE KEY-----", "-----END "+"PRIVATE KEY-----", `","`, "\\", `\"`)
		case 3:
			return float64(r.IntN(1000))
		case 4:
			return nil
		case 5:
			return r.IntN(2) == 0
		default:
			return word(20)
		}
	}
	for n := range 1500 {
		in, want := map[string]any{}, map[string]any{}
		var hidden []string
		for i := range 1 + r.IntN(5) {
			name := pick("key", "privateKeyPassword", "note", "abcdefghijklmnopqrst", "x-y") + fmt.Sprint(i)
			if r.IntN(2) == 0 {
				text, gone := secret()
				hidden = append(hidden, gone...)
				want[name] = mark
				switch r.IntN(4) {
				case 0:
					in[name] = []any{text, "next"}
				case 1:
					inner, _ := json.Marshal(map[string]string{"in": text, "z": "z"})
					in[name] = string(inner)
				default:
					in[name] = text
				}
				continue
			}
			in[name] = plain()
			want[name] = in[name]
		}
		line, _ := json.Marshal(in)
		indented, _ := json.MarshalIndent(in, "", "\t")
		for _, text := range []string{string(line), string(indented), "starting\n" + string(line) + "\nAPI_TOKEN=abc\n"} {
			got := RedactSecrets(text)
			for _, piece := range hidden {
				if strings.Contains(got, piece) {
					t.Fatalf("%d: %q is left:\n%s\n%s", n, piece, text, got)
				}
			}
			if again := RedactSecrets(got); again != got {
				t.Fatalf("%d: a second pass changes\n%s\n%s", n, got, again)
			}
			if rest, ok := strings.CutPrefix(got, "starting\n"); ok {
				got, _, _ = strings.Cut(rest, "\n")
			}
			var out map[string]any
			if err := json.Unmarshal([]byte(got), &out); err != nil {
				t.Fatalf("%d: %v:\n%s\n%s", n, err, text, got)
			}
			if len(out) != len(want) {
				t.Fatalf("%d: fields are lost:\n%s\n%s", n, text, got)
			}
			for name, value := range want {
				if value != mark && !reflect.DeepEqual(out[name], value) {
					t.Fatalf("%d: %s was %q and is %q:\n%s\n%s", n, name, value, out[name], text, got)
				}
			}
		}
	}
}

// The time grows with the text, not with its square, whatever a text repeats.
func TestRedactSecrets_RepeatedBeginningsTakeNoLongTime(t *testing.T) {
	begins := []string{"eyJ", "SG.", "AKIA", "0Q~", "Q~", "a://b:", "bearer ", "Basic ", "API_TOKEN=", `API_TOKEN="`, `"api_key":"`, `"api_key":`, "?key=", `?key=\`, `A_TOKEN=\u0026`, `A_TOKEN=\n`, `\n`, `["` + "-----BEGIN " + "PRIVATE KEY-----" + `","`, `","` + made(madeWord, 64, 9), "[", `["`, `{"a":`, "\"", "[\"\\\"",
		"-----BEGIN " + "PRIVATE KEY-----", "-----END " + "PRIVATE KEY-----", "-----BEGIN " + "PRIVATE KEY-----\n" + made(madeWord, 64, 1) + "\n", made(madeWord, 64, 1) + "\n", "MIIEvQ" + "IBADAN", "{}\n", "1: " + made(madeWord, 64, 1) + "\n", "a" + made(madeWord, 63, 1) + ":", "a: \"" + made(madeWord, 64, 1) + "\",", "1: -----BEGIN CERTIFICATE-----\n1: " + made(madeWord, 64, 1) + "\n", "[]\n x\n",
		"1: -----BEGIN " + "PRIVATE KEY-----\n", "\"1: -----BEGIN " + "PRIVATE KEY-----\\n", "1: -----BEGIN " + "PRIVATE KEY-----\n2: " + made(madeWord, 64, 1) + "\n", "1: -----BEGIN " + "PRIVATE KEY-----\n" + "}\n}\n"}
	for _, f := range keyForms {
		begins = append(begins, f.prefixes[0]) // the others are read the same way
	}
	took := func(text string) time.Duration {
		best := time.Hour
		for range 3 { // the machine has other work
			began := time.Now()
			RedactSecrets(text)
			best = min(best, time.Since(began))
			if best < 50*time.Millisecond {
				break
			}
		}
		return best
	}
	for _, begin := range begins {
		for _, unit := range []string{begin, "-" + begin, begin + "a."} {
			repeat := func(size int) string { return strings.Repeat(unit, size/len(unit)) }
			long := took(repeat(16 << 10))
			if long < 50*time.Millisecond {
				continue
			}
			// Four times the text: 4 times as long, 16 when it is the square.
			// Other work on the machine can make one pair look like that, so it is
			// held against a longer text; the square shows there as well.
			if short := took(repeat(4 << 10)); long > 9*short {
				if longer := took(repeat(64 << 10)); longer > 9*long {
					t.Errorf("%q: 4 KiB take %v, 16 KiB %v and 64 KiB %v", unit, short, long, longer)
				}
			}
		}
	}
}

func FuzzRedactSecrets(f *testing.F) {
	for _, s := range []string{`{"a":"API_TOKEN=","b":["x\n",1]}`, "API_TOKEN=\"\"-", "Bearer a.b/c=", `log {"api_key":"a\"b"}`, "a://b:c\\u0026d@e", madePEM("", "\n"), madePEM("", `\n`)[:90], madePEM("", "\n")[50:], "\"API_TOKEN=\"\n1\n\"x\"", `"\ud83d\ude00\ud800 token=x"`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got := RedactSecrets(s)
		if again := RedactSecrets(got); again != got {
			t.Fatalf("%q became %q and then %q", s, got, again)
		}
		if utf8.ValidString(s) && !utf8.ValidString(got) {
			t.Fatalf("%q became %q", s, got)
		}
		if json.Valid([]byte(s)) && !json.Valid([]byte(got)) {
			t.Fatalf("%q was JSON and became %q", s, got)
		}
		for _, line := range strings.Split(s, "\n") {
			if !json.Valid([]byte(line)) {
				return
			}
		}
		for _, line := range strings.Split(got, "\n") {
			if !json.Valid([]byte(line)) {
				t.Fatalf("%q was lines of JSON and became %q", s, got)
			}
		}
	})
}

// A program can give a key as a list of its lines, and the text can end before
// the key does.
func TestRedactSecrets_CutListOfKeyLines(t *testing.T) {
	name := "PRIVATE" + " KEY-----"
	lines := []string{"-----BEGIN " + name}
	for i := range 48 {
		lines = append(lines, made(madeWord+"+/", 64, uint32(300+i)))
	}
	lines = append(lines, "-----END "+name)
	left := func(text string, size int) (n int) {
		for _, line := range lines[1:49] {
			for at := 0; at+size <= len(line); at++ {
				if strings.Contains(text, line[at:at+size]) || strings.Contains(text, strings.ReplaceAll(line[at:at+size], "/", "\\/")) {
					n++
					break
				}
			}
		}
		return n
	}
	ends := make([]string, len(lines))
	for i, line := range lines {
		ends[i] = line + "\n"
	}
	encrypted := append([]string{lines[0], "Proc-Type: 4,ENCRYPTED", "DEK-Info: AES-128-CBC,0123456789ABCDEF", ""}, lines[1:]...)
	forms := map[string]string{
		"python":            "['" + strings.Join(lines, "', '") + "']",
		"python, encrypted": "['" + strings.Join(encrypted, "', '") + "']",
	}
	for name, list := range map[string][]string{"list": lines, "line ends": ends, "encrypted": encrypted} {
		line, _ := json.Marshal(map[string]any{"lines": list})
		indented, _ := json.MarshalIndent(map[string]any{"lines": list}, "", "    ")
		forms[name], forms[name+", indented"] = string(line), string(indented)
		for _, inner := range []string{string(line), string(indented)} {
			nested, _ := json.Marshal(map[string]string{"content": inner})
			forms[name+fmt.Sprintf(" in a string of %d", len(inner))] = string(nested)
		}
	}
	for name, text := range forms {
		for cut := 200; cut < len(text); cut += 101 {
			// What cuts a text can say so.
			if n := left(RedactSecrets(text[:cut]), 12) + left(RedactSecrets(text[:cut]+"...(truncated)"), 20); n > 0 {
				t.Errorf("%s, cut at %d: %d lines are left: %.300q", name, cut, n, RedactSecrets(text[:cut]+"...(truncated)"))
				break
			}
		}
		if n := left(RedactSecrets(strings.Replace(text, lines[0], "first", 1)), 12); n > 0 {
			t.Errorf("%s, without its first line: %d lines are left", name, n)
		}
		if n := left(truncateAndSanitize(text, 2048), 12); n > 0 {
			t.Errorf("%s: %d lines are left in a preview", name, n)
		}
	}

	// The list ends with the key: what stands behind it is not of the key.
	commit, id := made(madeHex, 40, 1), made(madeWord, 20, 2)
	for _, c := range []struct{ in, want []string }{
		{append(lines[:4:4], commit, "end"), []string{"***", "***", "***", "***", commit, "end"}},
		{append(lines[:2:2], made("abcdefghABCDEFGH", 18, 3)+"==", "end"), []string{"***", "***", "***", "end"}},
		{append(lines[:4:4], "id "+id, lines[5]), []string{"***", "***", "***", "***", "id " + id, lines[5]}},
		{[]string{"want " + lines[0], commit, id}, []string{"want " + lines[0], commit, id}},
		{[]string{"want " + lines[0], id, "end"}, []string{"want " + lines[0], id, "end"}},
	} {
		in, _ := json.Marshal(c.in)
		want, _ := json.Marshal(c.want)
		if got := RedactSecrets(string(in)); got != string(want) {
			t.Errorf("%s became %s", in, got)
		}
	}
}

// Listings, searches and records put something before each line of a file: the
// lines of a key stay a key there, also when its last line is cut off.
func TestRedactSecrets_CutKeyWithBeginningsOfLines(t *testing.T) {
	name := "PRIVATE" + " KEY-----"
	key := []string{"-----BEGIN " + name}
	for i := range 48 {
		key = append(key, made(madeWord+"+/", 64, uint32(700+i)))
	}
	key = append(key, made(madeWord, 26, 9)+"==", "-----END "+name)
	encrypted := append([]string{key[0], "Proc-Type: 4,ENCRYPTED", "DEK-Info: AES-128-CBC,0123456789ABCDEF", ""}, key[1:]...)
	left := func(text string, size int) (n int) {
		for _, line := range key[1:50] {
			for at := 0; at+size <= len(line); at++ {
				if strings.Contains(text, line[at:at+size]) || strings.Contains(text, strings.ReplaceAll(line[at:at+size], "/", "\\/")) {
					n++
					break
				}
			}
		}
		return n
	}
	kinds := map[string]func(n int, line string) string{
		"number":      func(n int, line string) string { return fmt.Sprintf("%d: %s\n", n+8, line) },
		"width":       func(n int, line string) string { return fmt.Sprintf("%6d\t%s\n", n+98, line) },
		"arrow":       func(n int, line string) string { return fmt.Sprintf("%5d→%s\n", n+1, line) },
		"bar":         func(n int, line string) string { return fmt.Sprintf("%4d | %s\r\n", n+1, line) },
		"search":      func(n int, line string) string { return fmt.Sprintf("keys/a.pem:%d:%s\n", n+1, line) },
		"windows":     func(n int, line string) string { return fmt.Sprintf(`C:\new\a.pem:%d:%s`+"\n", n+1, line) },
		"yaml":        func(_ int, line string) string { return `  - "` + line + "\"\n" },
		"yaml, plain": func(_ int, line string) string { return "- '" + line + "'\n" },
		"record": func(n int, line string) string {
			out, _ := json.Marshal(map[string]any{"line": n, "text": line, "zone": "end"})
			return string(out) + "\n"
		},
		"record, line ends": func(n int, line string) string {
			out, _ := json.Marshal(map[string]any{"line": n, "text": line + "\n"})
			return string(out) + "\n"
		},
		"context": func(n int, line string) string {
			if n == 0 {
				return "a.pem:1:" + line + "\n"
			}
			return fmt.Sprintf("a.pem-%d-%s\n", n+1, line)
		},
		"hex id": func(n int, line string) string {
			return fmt.Sprintf("{\"id\":\"%s\",\"msg\":\"%s\"}\n", made(madeHex, 16, uint32(900+n)), line)
		},
		"log": func(n int, line string) string {
			return fmt.Sprintf("2026-01-02T10:11:%02d.5Z INFO read %s\n", n, line)
		},
	}
	for kind, write := range kinds {
		for which, lines := range map[string][]string{"": key, ", encrypted": encrypted} {
			var b strings.Builder
			for n, line := range lines {
				b.WriteString(write(n, line))
			}
			one, _ := json.Marshal(map[string]string{"content": b.String()})
			two, _ := json.Marshal(map[string]string{"content": string(one)})
			for form, text := range map[string]string{"": b.String(), " in a string": string(one), " in two": string(two)} {
				form = kind + which + form
				for cut := 400; cut < len(text); cut += 607 {
					if n := left(RedactSecrets(text[:cut]), 12) + left(RedactSecrets(text[:cut]+"...(truncated)"), 20); n > 0 {
						t.Errorf("%s, cut at %d: %d lines are left: %.300q", form, cut, n, RedactSecrets(text[:cut]+"...(truncated)"))
						break
					}
				}
				if n := left(truncateAndSanitize(text, 2048), 12); n > 0 {
					t.Errorf("%s: %d lines are left in a preview", form, n)
				}
			}
		}
	}

	// The key ends with the first line that is none, or that begins otherwise.
	commit, id := made(madeHex, 40, 1), made(madeWord, 20, 2)
	for _, c := range []struct{ in, want string }{
		{"1: " + key[0] + "\n2: " + key[1] + "\n3: " + commit + "\n4: " + key[2] + "\n", "1: ***\n2: ***\n3: " + commit + "\n4: " + key[2] + "\n"},
		{"1: " + key[0] + "\n2: " + key[1] + "\n3: id " + id + "\n", "1: ***\n2: ***\n3: id " + id + "\n"},
		{"1: " + key[0] + "\n2: " + key[1] + "\nb.txt:3: " + key[2] + "\n", "1: ***\n2: ***\nb.txt:3: " + key[2] + "\n"},
		{"1: " + key[0] + "\n2: is the first line\n3: " + key[2] + "\n", "1: " + key[0] + "\n2: is the first line\n3: " + key[2] + "\n"},
		{"1: " + key[0] + "\n2: " + commit + "\n", "1: " + key[0] + "\n2: " + commit + "\n"},
	} {
		if got := RedactSecrets(c.in); got != c.want {
			t.Errorf("%q\nbecame %q\nand not %q", c.in, got, c.want)
		}
	}
}

// The tail of a log has the last lines of a key and not the first. They are
// told by their width and by what stands before each of them.
func TestRedactSecrets_LinesOfAKeyWithoutItsBeginning(t *testing.T) {
	name := "PRIVATE" + " KEY-----"
	body := func(width int) (lines []string) {
		for i := range 12 {
			lines = append(lines, made(madeWord+"+/", width, uint32(1200+i)))
		}
		return append(lines, made(madeWord, 26, 1300)+"==")
	}
	left := func(text string, lines []string) (n int) {
		for _, line := range lines {
			if strings.Contains(strings.ReplaceAll(text, "\\", ""), line[4:20]) {
				n++
			}
		}
		return n
	}
	kinds := map[string]func(n int, line string) string{
		"number": func(n int, line string) string { return fmt.Sprintf("%6d\t%s\n", n+96, line) },
		"log": func(n int, line string) string {
			return fmt.Sprintf("2026-01-02T10:11:%02d.5Z INFO read %s\n", n, line)
		},
		"hex id": func(n int, line string) string {
			return fmt.Sprintf("{\"id\":\"%s\",\"msg\":\"%s\"}\n", made(madeHex, 16, uint32(900+n)), strings.ReplaceAll(line, "/", `\/`))
		},
		"search": func(n int, line string) string { return fmt.Sprintf("keys/a.pem:%d:%s\n", n+1, line) },
	}
	for kind, write := range kinds {
		for _, width := range []int{64, 70} {
			key := body(width)
			for _, last := range []string{"", "-----END " + name} {
				for from := range 10 {
					var b strings.Builder
					for n, line := range append(key[from:len(key):len(key)], last) {
						if line != "" {
							b.WriteString(write(n, line))
						}
					}
					in, _ := json.Marshal(map[string]string{"tail": b.String()})
					for _, text := range []string{b.String(), string(in), "started\n" + b.String() + "stopped\n"} {
						if n := left(RedactSecrets(text), key); n > 0 {
							t.Errorf("%s, %d wide, from line %d, end %q: %d lines are left in %.200q", kind, width, from, last, n, RedactSecrets(text))
						}
					}
				}
			}
		}
	}
}

// How many lines are read for the tail of a key grows with the text, also when
// a beginning inside a line fits all the lines behind it. What is counted is
// the lines, since a busy machine makes any time look long.
func TestTailLines_ReadsALineFewTimes(t *testing.T) {
	line := func(i int) string { return made(madeWord+"+/", 64, uint32(1800+i)) }
	name := func(i int) string { return strings.Repeat(string(rune('a'+i%26)), 3) + string(rune('a'+i/26%26)) }
	for what, write := range map[string]func(i int) string{
		"a quote in a bracket":  func(i int) string { return "1 (" + name(i) + " '1 " + line(i) + "\n" },
		"a quote behind a name": func(i int) string { return "1 A" + name(i) + ": '1 " + line(i) + "\n" },
		"a token in every second line": func(i int) string {
			if i%2 == 1 {
				return "[" + name(i) + "] GET /a\n"
			}
			return "[" + name(i) + "] token " + line(i) + "\n"
		},
	} {
		for _, n := range []int{100, 800} {
			var b strings.Builder
			for i := range n {
				b.WriteString(write(i))
			}
			if _, read := tailLines(nil, b.String()); read > 16*n { // a line can have some beginnings
				t.Errorf("%s: %d lines are read %d times", what, n, read)
			}
		}
	}
}

// Programs colour what they write to a terminal. The codes stay in the text.
func TestRedactSecrets_ColouredLinesOfAKey(t *testing.T) {
	for how, esc := range map[string]string{"raw": "\x1b", "json": `\u001b`, "go": `\x1b`, "octal": `\033`} {
		var in, want strings.Builder
		for i := range 6 {
			line := made(madeWord+"+/", 64, uint32(1900+i))
			write := func(b *strings.Builder, first, second string) {
				fmt.Fprintf(b, "%[1]s[%[2]dmweb-1  | %[1]s[0m%[3]s%[1]s[1;31m%[4]s%[1]s[0m\n", esc, 31+i, first, second)
			}
			if i%2 == 0 {
				write(&in, line, "")
				write(&want, "***", "")
			} else { // as a search shows what it found
				write(&in, line[:20], line[20:])
				write(&want, "***", "***")
			}
		}
		if got := RedactSecrets("start\n" + in.String()); got != "start\n"+want.String() {
			t.Errorf("%s: became %q", how, got)
		}
	}
}

// A colour code can be all that parts a key line from the word beside it.
func TestRedactSecrets_WordsGluedToAKeyByAColour(t *testing.T) {
	for _, esc := range []string{"\x1b", `\u001b`} {
		for _, around := range [][2]string{
			{"12 ", "ESC[0mok"},
			{"ESC[32mINFOESC[0m", ""},
			{"ESC[90m10:11:05ESC[0m", ""},
			{"ESC[32m12 INFOESC(BESC[m", "ESC(BESC[m"},
		} {
			for _, n := range []int{2, 3, 12} {
				var in, want strings.Builder
				before, behind := strings.ReplaceAll(around[0], "ESC", esc), strings.ReplaceAll(around[1], "ESC", esc)
				for i := range n {
					in.WriteString(before + made(madeWord+"+/", 64, uint32(2100+i)) + behind + "\n")
					want.WriteString(before + "***" + behind + "\n")
				}
				if got := RedactSecrets(in.String()); got != want.String() {
					t.Errorf("%d lines became %q", n, got)
				}
			}
		}
	}
}

// One line between the lines of a key can be empty, or hidden already.
func TestRedactSecrets_LinesOfAKeyWithOthersBetween(t *testing.T) {
	for _, other := range []string{"", "***"} {
		var in, want strings.Builder
		for i := range 6 {
			fmt.Fprintf(&in, "%d\t%s\n%d\t%s\n", 2*i, made(madeWord+"+/", 64, uint32(2000+i)), 2*i+1, other)
			fmt.Fprintf(&want, "%d\t***\n%d\t%s\n", 2*i, 2*i+1, other)
		}
		if got := RedactSecrets(in.String()); got != want.String() {
			t.Errorf("%q between: became %q", other, got)
		}
	}
}

// Paths can be exactly as wide as the lines of a key.
func TestRedactSecrets_PathsAsWideAsAKey(t *testing.T) {
	pad := func(start string, width, i int) string {
		end := fmt.Sprintf("/run%d", 100+i)
		return start + strings.Repeat("d", width-len(start)-len(end)) + end
	}
	for _, width := range []int{64, 70} {
		for _, start := range []string{"/Users/Bob/Projects/MyApp/src/", "/Users/Bob/3f9Kq2ZxT7/results/", "github/Bob/MyTool/pkg/"} {
			for _, slash := range []string{"/", `\/`} {
				var b strings.Builder
				for i := range 4 {
					fmt.Fprintf(&b, "%d open %s: no such file\n", i, strings.ReplaceAll(pad(start, width, i), "/", slash))
				}
				if got := RedactSecrets(b.String()); got != b.String() {
					t.Errorf("%s, %d wide: became %q", start, width, got)
				}
			}
		}
	}
	// The same line of a key two times is no path, whatever slashes it has.
	line := made(madeWord, 12, 7) + "/" + made(madeWord, 14, 8) + "/" + made(madeWord, 15, 9) + "/" + made(madeWord, 20, 10)
	if got := RedactSecrets("1 " + line + "\n2 " + line + "\n"); strings.Contains(got, line) {
		t.Errorf("a line of a key is left: %q", got)
	}
}

// The lines of a certificate stay when a private key follows them.
func TestRedactSecrets_ACertificateBeforeAKey(t *testing.T) {
	var b strings.Builder
	n := 0
	write := func(line string) { n++; fmt.Fprintf(&b, "%6d\t%s\n", n, line) }
	pem := func(name string, seed int) {
		write("-----BEGIN " + name + "-----")
		for i := range 8 {
			write(made(madeWord+"+/", 64, uint32(seed+i)))
		}
		write(made(madeWord+"+/", 20, uint32(seed+8)))
		write("-----END " + name + "-----")
	}
	pem("CERTIFICATE", 1600)
	certificate := b.String()
	pem("PRIVATE"+" KEY", 1700)
	if got := RedactSecrets(b.String()); !strings.HasPrefix(got, certificate) || strings.Contains(got, made(madeWord+"+/", 64, 1703)) {
		t.Errorf("became %q", got)
	}
}

// What is as wide or as random as the lines of a key, and no secret.
func TestRedactSecrets_LinesThatAreNoKey(t *testing.T) {
	wide := func(n int, seed int) string { return made(madeWord+"+/", n, uint32(seed)) }
	list := func(n int, line func(i int) string) string {
		var b strings.Builder
		for i := range n {
			b.WriteString(line(i))
		}
		return b.String()
	}
	png := "iVBORw0KGgo" + "AAAANSUhEUgAA"
	numbered := func(text string) string {
		var b strings.Builder
		for n, line := range strings.SplitAfter(strings.TrimSuffix(text, "\n"), "\n") {
			fmt.Fprintf(&b, "%6d\t%s", n+1, line)
		}
		return b.String()
	}
	certificate := "-----BEGIN CERTIFICATE-----\n" + list(8, func(i int) string { return wide(64, 1400+i) + "\n" }) + wide(20, 1410) + "\n-----END CERTIFICATE-----\n"
	for name, text := range map[string]string{
		"sha256sum":    list(6, func(i int) string { return made(madeHex, 64, uint32(1500+i)) + "  a.tar.gz\n" }),
		"sha256 named": list(6, func(i int) string { return fmt.Sprintf("file%d %s\n", i, made(madeHex, 64, uint32(1500+i))) }),
		"sha384":       list(6, func(i int) string { return fmt.Sprintf("file%d.js sha384-%s\n", i, wide(64, 1500+i)) }),
		"go.sum":       list(6, func(i int) string { return fmt.Sprintf("example.com/a v1.%d.0 h1:%s=\n", i, wide(43, 1500+i)) }),
		"package lock": list(6, func(i int) string { return fmt.Sprintf("      \"integrity\": \"sha512-%s==\",\n", wide(86, 1500+i)) }),
		"yarn.lock": list(6, func(i int) string {
			return fmt.Sprintf("a@^1.%d:\n  version \"1.%d\"\n  integrity sha384-%s\n", i, i, wide(64, 1500+i))
		}),
		"picture":     "data:image/png;base64," + png + wide(900, 1) + "\n",
		"wrapped":     "x = \"\"\"\n" + png + wide(40, 2) + "\n" + list(9, func(i int) string { return wide(64, 1500+i) + "\n" }) + "\"\"\"\n",
		"in a mail":   list(9, func(i int) string { return wide(76, 1500+i) + "\n" }),
		"source map":  "//# sourceMappingURL=data:application/json;base64," + wide(2000, 3) + "\n{\"mappings\":\"AAAA;" + strings.Repeat("AACA,SAAS;", 90) + "\"}\n",
		"certificate": certificate,
		// Lines that are not random divide the others.
		"long certificate": "-----BEGIN CERTIFICATE-----\n" + list(40, func(i int) string {
			if i%10 == 9 {
				return strings.Repeat("A", 64) + "\n"
			}
			return wide(64, 1420+i) + "\n"
		}) + "-----END CERTIFICATE-----\n",
		"paths": list(6, func(i int) string {
			return fmt.Sprintf("open %s/%s\n", made(madeHex, 20, uint32(i)), made(madeHex, 43, uint32(i)))
		}),
		"a single line": "id 7 " + wide(64, 5) + "\nid 8 done\n",
	} {
		in, _ := json.Marshal(map[string]string{"content": numbered(text)})
		for how, shown := range map[string]string{"": text, "numbered": numbered(text), "in a string": string(in)} {
			if got := RedactSecrets(shown); got != shown {
				t.Errorf("%s %s became %.200q", name, how, got)
			}
		}
	}
}
