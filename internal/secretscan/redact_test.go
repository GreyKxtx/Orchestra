package secretscan

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/llm"
)

// llm.RedactSecrets has a list of its own, as llm is a module that cannot
// import this package. The two are held together here: what this package
// calls certain, a log must not hold.

// moreForms is an example of every certain prefix knownKinds has none of.
func moreForms() []knownKind {
	n := func(size int, seed uint32) string { return noise(letters, size, seed) }
	hex := func(size int, seed uint32) string { return noise(hexes, size, seed) }
	return []knownKind{
		{"openai", "sk-" + "admin-" + n(74, 101), true},
		{"huggingface", "api" + "_org_" + n(34, 102), true},
		{"digitalocean", "do" + "o_v1_" + hex(64, 103), true},
		{"digitalocean", "do" + "r_v1_" + hex(64, 104), true},
		{"vault", "hv" + "b." + n(95, 105), true},
		{"github", "gh" + "o_" + n(36, 106), true},
		{"github", "gh" + "u_" + n(36, 107), true},
		{"github", "gh" + "r_" + n(36, 108), true},
		{"gitlab", "gl" + "dt-" + n(20, 109), true},
		{"gitlab", "gl" + "rt-" + n(20, 110), true},
		{"gitlab", "gl" + "ptt-" + n(40, 111), true},
		{"gitlab", "GR" + "1348941" + n(20, 112), true},
		{"stripe_test", "sk" + "_test_" + n(24, 113), true},
		{"stripe", "rk" + "_live_" + n(24, 114), true},
		{"stripe", "rk" + "_prod_" + n(24, 115), true},
		{"shopify", "shp" + "ca_" + hex(32, 116), true},
		{"shopify", "shp" + "pa_" + hex(32, 117), true},
		{"shopify", "shp" + "ss_" + hex(32, 118), true},
		{"slack", "xo" + "xp-" + noise(digits, 12, 119) + "-" + n(24, 119), true},
		{"slack", "xo" + "xa-" + "2-" + n(24, 120), true},
		{"slack", "xo" + "xr-" + n(24, 121), true},
		{"slack", "xo" + "xs-" + n(24, 122), true},
		{"slack", "xo" + "xo-" + n(24, 123), true},
		{"slack", "xo" + "xe.xo" + "xp-1-" + n(60, 124), true},
		{"slack", "xa" + "pp-1-" + n(60, 125), true},
	}
}

func TestRedactSecrets_HidesEveryCertainKind(t *testing.T) {
	var certain []knownKind
	for _, c := range append(knownKinds(), moreForms()...) {
		if c.known {
			certain = append(certain, c)
		}
	}

	// Every certain form has an example: of the table by its prefix, and of
	// what the package finds without the table by its kind.
	for _, k := range keys {
		if k.known && !slices.ContainsFunc(certain, func(c knownKind) bool { return c.kind == k.kind && strings.HasPrefix(c.value, k.prefix) }) {
			t.Errorf("no example of the %s keys that begin with %q: add one here, and the form to llm/redact.go", k.kind, k.prefix)
		}
	}
	var kinds int
	for _, file := range []string{"patterns.go", "scan.go"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`span\{[^\n]*kind: "(\w+)"[^\n]*known: true`).FindAllStringSubmatch(string(source), -1) {
			kinds++
			if !slices.ContainsFunc(certain, func(c knownKind) bool { return c.kind == m[1] }) {
				t.Errorf("no example of the kind %s", m[1])
			}
		}
	}
	if kinds < 2 {
		t.Errorf("%d certain kinds without a prefix are found in the source, want the private keys and Entra at least", kinds)
	}

	// The shortest key that is certain here is no less one in a log.
	for _, c := range certain {
		if c.kind == "private_key" {
			continue
		}
		for n := 1; n < len(c.value); n++ {
			if found := Find("", c.value[:n]); len(found) == 0 || !found[0].Known {
				continue
			}
			if got := llm.RedactSecrets("refused: " + c.value[:n] + " by it"); strings.ReplaceAll(got, "***.", "***") != "refused: *** by it" {
				t.Errorf("%s %.8s… of %d characters: %q", c.kind, c.value, n, got)
			}
			break
		}
	}

	for _, c := range certain {
		if found := Find("", c.value); len(found) != 1 || !found[0].Known || found[0].Kind != c.kind {
			t.Errorf("%s: the example is no certain key: %+v", c.kind, found)
		}
		body, err := json.Marshal(map[string]any{"code": 401, "note": "refused:\n" + c.value + "\nask the owner"})
		if err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{
			"log line":   "2026-01-02T03:04:05Z ERROR refused: " + c.value + " ask the owner",
			"error text": `call failed: refused: "` + c.value + `": ask the owner`,
			"JSON body":  string(body),
			"header":     "HTTP/1.1 401\r\nX-Custom: refused: " + c.value + "\r\nX-Next: ask the owner\r\n",
		} {
			got := llm.RedactSecrets(text)
			if piece := leaks(got, c.value, 6); piece != "" {
				t.Errorf("%s %.8s… in a %s: %d characters or more are left", c.kind, c.value, name, len(piece))
			}
			// A key with line breaks stands escaped in JSON.
			if quoted, _ := json.Marshal(c.value); leaks(got, strings.Trim(string(quoted), `"`), 12) != "" {
				t.Errorf("%s %.8s… in a %s: a part is left", c.kind, c.value, name)
			}
			if !strings.Contains(got, "refused:") || !strings.Contains(got, "ask the owner") {
				t.Errorf("%s in a %s: the text around it is gone: %q", c.kind, name, got)
			}
		}
	}
}

func TestRedactSecrets_HidesThePasswordOfAnAddress(t *testing.T) {
	const word = "s3" + "cret-pw"
	for _, text := range []string{
		"dial postgres://app:" + word + "@db.local/x: refused",
		`{"url":"https:\/\/app:` + word + `@host\/x"}`,
		"Location: https://app:" + word + "@host/x\r\n",
	} {
		if found := Find("", text); len(found) != 1 || found[0].Kind != "url_password" {
			t.Errorf("%q: found %+v", text, found)
		}
		if got := llm.RedactSecrets(text); strings.Contains(got, word) || !strings.Contains(got, "host") && !strings.Contains(got, "db.local") {
			t.Errorf("%q became %q", text, got)
		}
	}
}
