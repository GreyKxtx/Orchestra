package checks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// The keys of these tests are put together when they run: nothing in the
// repository looks like one.

const (
	secretsWord = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	secretsHex  = "0123456789abcdef"
)

// secretsMade is a string of n characters that looks random and is the same
// each time.
func secretsMade(from string, n int, seed uint32) string {
	out := make([]byte, n)
	for i := range out {
		seed = seed*1664525 + 1013904223
		out[i] = from[int(seed>>16)%len(from)]
	}
	return string(out)
}

var (
	secretsGitHub       = "gh" + "p_" + secretsMade(secretsWord, 36, 11)
	secretsAWS          = "AK" + "IA" + "Q7" + secretsMade("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", 14, 12)
	secretsStripe       = "sk_" + "live_" + secretsMade(secretsWord, 24, 13)
	secretsValue        = secretsMade(secretsWord, 32, 14)
	secretsOther        = secretsMade(secretsWord, 28, 15)
	secretsToken        = "ey" + "J" + secretsMade(secretsWord, 30, 16) + ".ey" + "J" + secretsMade(secretsWord, 60, 17) + "." + secretsMade(secretsWord, 43, 18)
	secretsAWSKey       = secretsMade(secretsWord, 40, 22)
	secretsGoogle       = "AI" + "za" + secretsMade(secretsWord, 35, 23)
	secretsTest         = "sk_" + "test_" + secretsMade(secretsWord, 24, 24)
	secretsLetters      = "h" + "f_" + secretsMade(secretsWord[:52], 34, 44)
	secretsOtherLetters = "h" + "f_" + secretsMade(secretsWord[:52], 34, 45)
	secretsSecond       = "gh" + "p_" + secretsMade(secretsWord, 36, 41)
	secretsLines        = []string{secretsMade(secretsWord, 64, 19), secretsMade(secretsWord, 64, 20), secretsMade(secretsWord, 24, 21)}
	secretsPEM          = "-----BEGIN " + "PRIVATE KEY-----\n" + strings.Join(secretsLines, "\n") + "\n-----END " + "PRIVATE KEY-----\n"

	// What must never be seen outside of the files.
	secretsAll = append([]string{secretsGitHub, secretsAWS, secretsStripe, secretsValue, secretsOther, secretsToken, secretsAWSKey, secretsGoogle, secretsTest, secretsSecond, secretsLetters, secretsOtherLetters}, secretsLines...)
)

func init() {
	const sub = "security.secrets"
	example(sub, "fires", "go", map[string]string{
		"main.go": "package main\n\nconst apiToken = \"" + secretsValue + "\"\n\nfunc main() { call(\"" + secretsGitHub + "\", apiToken) }\n",
	})
	example(sub, "fires", "typescript", map[string]string{
		"src/pay.ts": "export const pay = connect({ key: '" + secretsStripe + "' })\nexport const db = { password: '" + secretsOther + "' }\n",
	})
	example(sub, "fires", "python", map[string]string{
		"app/settings.py": "SECRET_KEY = '" + secretsValue + "'\nAWS = '" + secretsAWS + "'\n",
	})
	example(sub, "fires", "private key", map[string]string{"deploy/server.key": secretsPEM})
	example(sub, "fires", "documents and settings", map[string]string{
		"README.md":       "Run it with\n\n    TOKEN=" + secretsGitHub + " make\n",
		"config/app.yaml": "db:\n  password: " + secretsValue + "\n  url: postgres://app:" + secretsOther + "@db.example.com/app\n",
	})
	example(sub, "fires", "generated", map[string]string{"web/app.min.js": "var a={key:\"" + secretsStripe + "\"};\n"})
	example(sub, "fires", "test data", map[string]string{"testdata/answer.json": "{\"key\": \"" + secretsGitHub + "\"}\n"})

	example(sub, "fires", "both halves of a key", map[string]string{
		"deploy/aws.ini": "[default]\naws_access_key_id = " + secretsAWS + "\naws_secret_access_key = " + secretsAWSKey + "\n",
	})
	example(sub, "fires", "one half of a key", map[string]string{"event.go": "package a\n\n// \"accessKeyId\": \"" + secretsAWS + "\"\n"})
	example(sub, "fires", "a web configuration", map[string]string{
		"src/firebase.js":          "export const app = initializeApp({ apiKey: '" + secretsGoogle + "' })\n",
		"app/google-services.json": "{\"current_key\": \"" + secretsGoogle + "\"}\n",
	})

	example(sub, "silent", "hashes", map[string]string{
		"go.mod":            "module example.com/a\n",
		"go.sum":            "example.com/b v1.0.0 h1:" + secretsMade(secretsWord, 43, 31) + "=\n",
		"package-lock.json": "{\"integrity\": \"sha512-" + secretsMade(secretsWord, 86, 32) + "==\", \"token\": \"" + secretsMade(secretsWord, 32, 33) + "\"}\n",
		"files.txt":         secretsMade(secretsHex, 64, 34) + "  a.tar.gz\n",
		"deploy.yaml":       "image: app@sha256:" + secretsMade(secretsHex, 64, 35) + "\ncommit: " + secretsMade(secretsHex, 40, 36) + "\n",
		"a.go":              "package a\n\nconst sum = \"" + secretsMade(secretsHex, 64, 37) + "\"\n",
	})
	example(sub, "silent", "left out by git", map[string]string{
		".gitignore": "local/\n", "local/keys.txt": secretsGitHub + "\n", "a.txt": "nothing\n",
	})
	example(sub, "silent", "tests", map[string]string{
		"a_test.go":         "package a\n\nconst password = \"" + secretsValue + "\"\n",
		"src/login.test.ts": "login({ password: '" + secretsOther + "', token: '" + secretsToken + "' })\n",
	})
}

func secretsFound(t *testing.T, files map[string]string) []arch.Finding {
	t.Helper()
	o := outcomeOf(t, registered(t, "security.secrets"), files)
	if o.State != rules.StateDone {
		t.Fatalf("%s: %s", o.State, o.Why)
	}
	return o.Findings
}

func TestSecrets_WhatIsSaid(t *testing.T) {
	const fact, suspicion = arch.CertaintyFact, arch.CertaintySuspicion
	line := func(value string) string { return "\nhttp_header = " + value + "\n" }
	for _, c := range []struct {
		name, file, body    string
		kind, subject, sure string
		grave               bool
	}{
		{"a key by its form", "a.txt", line(secretsGitHub), "known_key", "github " + secretsDigest(secretsGitHub), fact, true},
		{"a key that may be public", "src/a.js", "\nf({ apiKey: '" + secretsGoogle + "' })\n", "known_key", "google " + secretsDigest(secretsGoogle), suspicion, false},
		{"the name of a key", "a.txt", line(secretsAWS), "known_key", "aws_id " + secretsDigest(secretsAWS), suspicion, false},
		{"a key for tests", "a.txt", line(secretsTest), "known_key", "stripe_test " + secretsDigest(secretsTest), fact, false},
		{"a private key", "a.txt", "\n" + secretsPEM, "known_key", "private_key " + secretsDigest(secretsBody), fact, true},
		{"a key in test data", "testdata/a.txt", line(secretsGitHub), "known_key", "github " + secretsDigest(secretsGitHub), suspicion, false},
		{"a private key in a test", "a_test.go", "package a\n\nconst k = `" + secretsPEM + "`\n", "known_key", "private_key " + secretsDigest(secretsBody), suspicion, false},
		{"a random value of a secret's name", "a.yml", "\napi_key: " + secretsValue + "\n", "secret_like", "named api_key", suspicion, false},
		{"a random password in an address", "a.yml", "\ndb: postgres://app:" + secretsValue + "@db/app\n", "secret_like", "url_password", suspicion, false},
		{"a signed token", "a.txt", line(secretsToken), "secret_like", "jwt", suspicion, false},
	} {
		got := secretsFound(t, map[string]string{c.file: c.body})
		if len(got) != 1 {
			t.Errorf("%s: %d findings", c.name, len(got))
			continue
		}
		f := got[0]
		at := 2
		if c.file == "a_test.go" {
			at = 3
		}
		if f.Kind != c.kind || f.Subject != c.subject || f.Certainty != c.sure || f.Grave != c.grave || f.Note == "" || f.ByHand || f.Places[0].Line != at {
			t.Errorf("%s: %+v", c.name, f)
		}
	}
}

func TestSecrets_IsSilent(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"a stand-in":                      {"a.yml": "api_key: your-key-here\npassword: xxxxxxxxxxxxxxxxxxxxxxxx\ntoken: <your token>\n"},
		"the example of a provider":       {"a.txt": "AK" + "IA" + "IOSFODNN7" + "EXAMPLE\n"},
		"what is read":                    {"a.js": "const token = process.env.API_TOKEN\n", "a.sh": "PASSWORD=${DB_PASSWORD}\n"},
		"a password made of words":        {"a.yml": "password: correct-horse-battery\n", "b.sh": "export DB_PASSWORD=postgres\n"},
		"a random string of no name":      {"a.txt": secretsValue + "\n"},
		"a value of a name in a document": {"README.md": "    password = " + secretsValue + "\n", "docs/run.sh": "export API_TOKEN=" + secretsValue + "\n", "examples/a.py": "token = '" + secretsValue + "'\n"},
		"a value of a name in a test":     {"b_test.py": "password = '" + secretsValue + "'\n"},
	} {
		if got := secretsFound(t, files); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// secretsDigest is what names a key nobody can guess.
func secretsDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:4])
}

// secretsBody is the private key as it is named: however its lines are written.
var secretsBody = strings.NewReplacer("\n", "", " ", "").Replace(secretsPEM)

// An id of AWS is a key once its secret stands beside it.
func TestSecrets_BothHalvesOfAKey(t *testing.T) {
	secret := "aws_secret_access_key = " + secretsAWSKey + "\n"
	for name, c := range map[string]struct {
		body string
		fact bool
	}{
		"the secret below":          {"id = " + secretsAWS + "\n" + secret, true},
		"the secret above":          {secret + "\nid = " + secretsAWS + "\n", true},
		"far away":                  {"id = " + secretsAWS + strings.Repeat("\n", 30) + secret, false},
		"another random value":      {"id = " + secretsAWS + "\nsession_token = " + secretsValue + "\n", false},
		"a stand-in for it":         {"id = " + secretsAWS + "\naws_secret_access_key = your-secret-here\n", false},
		"another secret":            {"AWS_ACCESS_KEY_ID=" + secretsAWS + "\nAWS_SECRET_ACCESS_KEY=\nJWT_SECRET=" + secretsValue + "\nGITHUB_CLIENT_SECRET=" + secretsMade(secretsHex, 40, 42) + "\n", false},
		"both in a line of a table": {"Access key ID,Secret access key\n" + secretsAWS + "," + secretsAWSKey + "\n", true},
		"both given to a call":      {"f(\"" + secretsAWS + "\", \"" + secretsAWSKey + "\")\n", true},
		"far away in the line":      {"f(\"" + secretsAWS + "\"); " + strings.Repeat("g(1); ", 40) + "f(\"" + secretsAWSKey + "\")\n", false},
		"far before in the line":    {"f(\"" + secretsAWSKey + "\"); " + strings.Repeat("g(1); ", 40) + "f(\"" + secretsAWS + "\")\n", false},
		"named, far in the line":    {"f(\"" + secretsAWS + "\"); " + strings.Repeat("g(1); ", 40) + "x.secret = \"" + secretsAWSKey + "\"\n", false},
		"named, near in the line":   {"f({id: \"" + secretsAWS + "\", secret: \"" + secretsAWSKey + "\"})\n", true},
		"some way off in the line":  {"f(\"" + secretsAWS + "\"); " + strings.Repeat("g(1); ", 25) + "f(\"" + secretsAWSKey + "\")\n", true},
		"below a long line":         {"id = " + secretsAWS + strings.Repeat(" # a", 600) + "\n" + secret, false},
		"above a long line":         {secret + strings.Repeat("# a ", 600) + "id = " + secretsAWS + "\n", false},
		"comments between them":     {"id = " + secretsAWS + strings.Repeat("\n# "+strings.Repeat("of the account ", 25), 4) + "\n" + secret, true},
		"no name, on another line":  {secretsAWS + "\n" + secretsAWSKey + "\n", false},
		"a commit in the line":      {secretsAWS + " " + secretsMade(secretsHex, 40, 43) + "\n", false},
		"a secret of few words":     {"id = " + secretsAWS + "\naws_secret_access_key = correct-horse\n", false},
	} {
		seen := false
		for _, f := range secretsFound(t, map[string]string{"a.ini": c.body}) {
			if f.Kind != "known_key" {
				continue
			}
			seen = true
			if (f.Certainty == arch.CertaintyFact) != c.fact || f.Grave != c.fact {
				t.Errorf("%s: %+v", name, f)
			}
		}
		if !seen {
			t.Errorf("%s: the id is not found", name)
		}
	}
}

// What a person accepted is that key. One written above it is another.
func TestSecrets_ANewKeyDoesNotTakeOverAnAcceptance(t *testing.T) {
	password := func(name, value string) string { return name + ": " + value + "\n" }
	for name, c := range map[string]struct{ old, new string }{
		"keys of a known form":  {secretsGitHub + "\n", secretsSecond + "\n"},
		"keys of letters alone": {"HF_TOKEN: " + secretsLetters + "\n", "OLD_HF_TOKEN: " + secretsOtherLetters + "\n"},
		"values of other names": {password("db_password", secretsValue), password("api_token", secretsOther)},
	} {
		was := secretsFound(t, map[string]string{"a.yml": c.old})
		baseline := arch.BaselineOf(was, arch.Baseline{})
		baseline.Findings[0].Accepted = "it is revoked"
		now := secretsFound(t, map[string]string{"a.yml": c.new + "\n" + c.old})
		gone := arch.Compare(now, baseline)
		if len(now) != 2 || len(gone) != 0 || now[0].Status != arch.StatusNew || now[1].Status != arch.StatusAccepted {
			t.Errorf("%s: %+v, gone %+v", name, now, gone)
		}
	}
	// Nor does one that is written in its place.
	was := arch.BaselineOf(secretsFound(t, map[string]string{"a.yml": "HF_TOKEN: " + secretsLetters + "\n"}), arch.Baseline{})
	was.Findings[0].Accepted = "it is revoked"
	now := secretsFound(t, map[string]string{"a.yml": "HF_TOKEN: " + secretsOtherLetters + "\n"})
	if gone := arch.Compare(now, was); len(now) != 1 || now[0].Status != arch.StatusNew || len(gone) != 1 {
		t.Errorf("another key in the place of an accepted one: %+v", now)
	}
	// Of what can be guessed there is no trace to tell equal ones apart by.
	same := secretsFound(t, map[string]string{"a.yml": password("a_token", secretsValue) + password("a_token", secretsOther)})
	if len(same) != 2 || same[0].Subject != same[1].Subject || same[0].ID == same[1].ID {
		t.Errorf("%+v", same)
	}
}

// Whoever accepts a finding is told what that covers: a value without a digest
// can be replaced by another, and nobody would see it.
func TestSecrets_WhatAcceptingCovers(t *testing.T) {
	short := "sk_" + "live_" + secretsMade(secretsWord, 16, 46)
	for text, want := range map[string]string{
		"db_password: " + secretsValue:                 "any value under this name in this file",
		"db: postgres://app:" + secretsValue + "@db/a": "any value of this kind in this file",
		"token: " + secretsToken:                       "any value under this name in this file",
		"pay_token: " + short:                          "any value under this name in this file",
		"x: " + secretsGitHub:                          "",
		"x: " + secretsGoogle:                          "",
		"x: " + secretsAWS:                             "",
	} {
		got := secretsFound(t, map[string]string{"a.yml": text + "\n"})
		if len(got) != 1 {
			t.Fatalf("%d found", len(got))
		}
		note := got[0].Note
		if strings.Contains(note, "accepting it") != (want != "") || !strings.Contains(note, want) || strings.HasSuffix(note, "…") {
			t.Errorf("%s: %q", got[0].Subject, note)
		}
	}
}

// A file can be named by a key.
func TestSecrets_AKeyInThePathIsHidden(t *testing.T) {
	c := registered(t, "security.secrets")
	name := "keys/" + secretsSecond + ".txt"
	p := projectOf(t, map[string]string{name: secretsGitHub + "\n", "b/" + secretsGitHub + ".md": "x" + strings.Repeat("\n", rules.MaxFileBytes+1)})
	o := runOn(t, c, p)
	of, _ := rules.FileFindings(context.Background(), name, "", []byte(secretsGitHub))
	if len(o.Findings) != 1 || len(of) == 0 || len(o.Unseen) != 1 {
		t.Fatalf("%d and %d findings, %d unseen", len(o.Findings), len(of), len(o.Unseen))
	}
	for _, f := range append(of, o.Findings...) {
		if f.Kind == "known_key" && f.Places[0].File != "keys/‹скрыто:github›.txt" {
			t.Error("the path is not shown with the key hidden")
		}
	}
	if left := secretsLeft(fmt.Sprintf("%+v %+v", o, of)); left != "" {
		t.Errorf("%s are said", left)
	}
}

// secretsLeft names a piece of more than four characters of any value in text.
func secretsLeft(text string) string {
	for n, value := range secretsAll {
		for i := 0; i+5 <= len(value); i++ {
			if strings.Contains(text, value[i:i+5]) {
				return fmt.Sprintf("characters %d to %d of value %d", i, i+5, n)
			}
		}
	}
	return ""
}

func TestSecrets_TheValueIsNowhere(t *testing.T) {
	c := registered(t, "security.secrets")
	examples := map[string]map[string]string{}
	for _, kind := range []string{"fires", "silent"} {
		of, err := examplesOf("testdata", c.Sub, kind)
		if err != nil {
			t.Fatal(err)
		}
		for name, files := range of {
			examples[kind+"/"+name] = files
		}
	}
	// Files no check gets through: what is said of them is said too.
	examples["not looked at"] = map[string]string{
		"large.txt": secretsGitHub + strings.Repeat("\n", rules.MaxFileBytes+1),
		"wide.go":   "package a // \x00" + secretsGitHub + "\n",
		"torn.go":   "package a const token = \"" + secretsValue + "\"\n",
	}
	found := 0
	for name, files := range examples {
		p := projectOf(t, files)
		o := runOn(t, c, p)
		found += len(o.Findings)
		results, err := rules.RunOnly(context.Background(), p, c)
		if err != nil {
			t.Fatal(err)
		}
		report, err := json.Marshal(results)
		if err != nil {
			t.Fatal(err)
		}
		known, err := json.Marshal(arch.BaselineOf(o.Findings, arch.Baseline{}))
		if err != nil {
			t.Fatal(err)
		}
		stopped, cancel := context.WithCancel(context.Background())
		cancel()
		_, failed := rules.RunOnly(stopped, p, c)
		if failed == nil {
			t.Error("a run that was stopped has no error")
		}
		for what, text := range map[string]string{"outcome": fmt.Sprintf("%+v", o), "report": string(report), "baseline": string(known), "error": fmt.Sprint(failed)} {
			if left := secretsLeft(text); left != "" {
				t.Errorf("%s: %s are in the %s", name, left, what)
			}
		}
	}
	if found < 10 {
		t.Errorf("only %d findings were looked at", found)
	}
	// The test itself sees a value that got out.
	if secretsLeft("x"+secretsValue[7:12]+"x") == "" || !slices.Contains(secretsAll, secretsPEM[strings.Index(secretsPEM, "\n")+1:][:64]) {
		t.Error("a value in a text is not seen")
	}
}
