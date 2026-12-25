package llm

import (
	"strings"
	"testing"
)

// made is n characters of a made-up key. The tests hold no whole key: a value
// is put together from pieces, or a scanner of the repository would take it
// for a real one.
func made(alphabet string, n int, seed uint32) string {
	var b strings.Builder
	for range n {
		seed = seed*1664525 + 1013904223
		b.WriteByte(alphabet[int(seed>>16)%len(alphabet)])
	}
	return b.String()
}

const (
	madeHex  = "0123456789abcdef"
	madeWord = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	madeCaps = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
)

func madePEM(kind, eol string) string {
	name := kind + "PRIVATE" + " KEY"
	return strings.Join([]string{"-----BEGIN " + name + "-----", made(madeWord+"+/", 64, 1), made(madeWord+"+/", 64, 2), made(madeWord, 18, 3) + "==", "-----END " + name + "-----"}, eol)
}

func TestRedactSecrets_KeyForms(t *testing.T) {
	word := func(n int) string { return made(madeWord, n, uint32(n)) }
	jwt := "ey" + "J" + word(30) + ".ey" + "J" + word(60) + "." + word(43)
	for _, value := range []string{
		"AK" + "IA" + made(madeCaps, 16, 4),
		"AS" + "IA" + made(madeCaps, 16, 5),
		"AB" + "SK" + word(112),
		"abc" + "8Q" + "~" + word(34),
		"LT" + "AI" + word(20),
		"do" + "p_v1_" + made(madeHex, 64, 6),
		"da" + "pi" + made(madeHex, 32, 7),
		"hv" + "s." + word(95),
		"sb" + "p_" + made(madeHex, 40, 8),
		"r" + "8_" + word(37),
		"nv" + "api-" + word(64),
		"gl" + "cbt-" + "64_" + word(20),
		"ATA" + "TT3" + word(186),
		"py" + "pi-" + "AgE" + word(80),
		"dck" + "r_pat_" + word(27),
		"sk" + "_live_" + word(24),
		"wh" + "sec_" + word(32),
		"shp" + "at_" + made(madeHex, 32, 9),
		"xo" + "xb-" + "123456789012-" + word(24),
		"S" + "G." + word(22) + "." + word(43),
		jwt,
		madePEM("", "\n"), madePEM("RSA ", "\r\n"), madePEM("EC ", `\n`), madePEM("", " "),
	} {
		for _, frame := range []string{"12:00:01 ERROR request with %s was refused", `{"note":"first\n%s","code":401}`, "x-custom: %s\nnext", "see?a%3D%s."} {
			before, after, _ := strings.Cut(frame, "%s")
			if got, want := RedactSecrets(before+value+after), before+"***"+after; got != want {
				t.Errorf("%.12s… in %q became %q", value, frame, got)
			}
		}
	}
}

func TestRedactSecrets_AKeyCutShort(t *testing.T) {
	pem := madePEM("RSA ", "\n")
	for _, cut := range []int{75, 100, 130, len(pem) - 20} {
		if got := RedactSecrets("key: " + pem[:cut]); got != "key: ***" {
			t.Errorf("cut at %d: %q", cut, got)
		}
	}
	if got := RedactSecrets(pem[:140] + "\nand then the parser gave up\n"); got != "***\nand then the parser gave up\n" {
		t.Errorf("%q", got)
	}
	if got := RedactSecrets("PRIVATE_KEY=" + pem + "\nPORT=1"); strings.Contains(got, pem[80:90]) || !strings.Contains(got, "PORT=1") {
		t.Errorf("%q", got)
	}
}

func TestRedactSecrets_PasswordInAnAddress(t *testing.T) {
	const word = "hunter2" + "hunter"
	for _, frame := range []string{
		"dial postgres://app:%s@db.local:5432/x?sslmode=off: refused",
		"redis://:%s@cache:6379",
		`{"url":"https:\/\/app:%s@host\/x"}`,
		`{"log":"amqp://app:%s@mq\nretry a@b"}`,
		"fatal: unable to access 'https://bot:%s@git.local/a.git/': 403",
		"postgres://app:%s/x@db.local/x",
	} {
		before, after, _ := strings.Cut(frame, "%s")
		if strings.HasPrefix(after, "/x@") {
			after = after[2:]
		}
		in := strings.Replace(frame, "%s", word, 1)
		if got, want := RedactSecrets(in), before+"***"+after; got != want {
			t.Errorf("%q became %q", in, got)
		}
	}
}

// A person reads these texts to find out what went wrong: what is only long
// or random stays.
func TestRedactSecrets_LeavesWhatIsRead(t *testing.T) {
	for _, text := range []string{
		"commit " + made(madeHex, 40, 1) + " sha256:" + made(madeHex, 64, 2),
		"request id 3f2b8c1a-90de-4f11-8a4e-5b6c7d8e9f01, trace " + made(madeWord, 32, 3),
		"-----BEGIN CERTIFICATE-----\n" + made(madeWord, 64, 4) + "\n-----END CERTIFICATE-----",
		"a file must begin with -----BEGIN " + "PRIVATE KEY----- and end with -----END " + "PRIVATE KEY-----",
		"GET http://localhost:8080/users/a@b: 404",
		"GET http://h:8080?email=a@b and http://127.0.0.1:9 a@b",
		"clone https://git@github.com/x/y and ssh://git@host:22/x",
		"DSN is postgres://app:${DB_PASS}@db/x or postgres://app:%s@db/x or postgres://app:<password>@db/x",
		"ACCA" + "ACGTTGCAACGTTGCA AK" + "IA is a prefix",
		"dapi.go:12: hvs.Close undefined; SG.Wait(); LTAIR; npm_config_registry; eyJ",
		"def r8_loader(xoxb): pass",
	} {
		if got := RedactSecrets(text); got != text {
			t.Errorf("%q became %q", text, got)
		}
	}
}

func BenchmarkRedactSecrets(b *testing.B) {
	line := `12:00:01 INFO {"event":"tool_result","path":"internal/agent/agent_run.go","text":"sample.go:12: undefined: apiKey\n\tat https://host.local/a/b?x=1"}` + "\n"
	for name, text := range map[string]string{
		"log":       line,
		"addresses": "a://b:",
		"headers":   "-----BEGIN " + "PRIVATE KEY-----",
		"prefixes":  "sk" + "_live_ xoxb- eyJ AKIA ",
	} {
		text = strings.Repeat(text, (1<<20)/len(text)+1)[:1<<20]
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(text)))
			for b.Loop() {
				RedactSecrets(text)
			}
		})
	}
}
