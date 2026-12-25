package checks

import (
	"context"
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
	secretsGitHub = "gh" + "p_" + secretsMade(secretsWord, 36, 11)
	secretsAWS    = "AK" + "IA" + "Q7" + secretsMade("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", 14, 12)
	secretsStripe = "sk_" + "live_" + secretsMade(secretsWord, 24, 13)
	secretsValue  = secretsMade(secretsWord, 32, 14)
	secretsOther  = secretsMade(secretsWord, 28, 15)
	secretsToken  = "ey" + "J" + secretsMade(secretsWord, 30, 16) + ".ey" + "J" + secretsMade(secretsWord, 60, 17) + "." + secretsMade(secretsWord, 43, 18)
	secretsLines  = []string{secretsMade(secretsWord, 64, 19), secretsMade(secretsWord, 64, 20), secretsMade(secretsWord, 24, 21)}
	secretsPEM    = "-----BEGIN " + "PRIVATE KEY-----\n" + strings.Join(secretsLines, "\n") + "\n-----END " + "PRIVATE KEY-----\n"

	// What must never be seen outside of the files.
	secretsAll = append([]string{secretsGitHub, secretsAWS, secretsStripe, secretsValue, secretsOther, secretsToken}, secretsLines...)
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
		{"a key by its form", "a.txt", line(secretsGitHub), "known_key", "github", fact, true},
		{"a private key", "a.txt", "\n" + secretsPEM, "known_key", "private_key", fact, true},
		{"a key in test data", "testdata/a.txt", line(secretsGitHub), "known_key", "github", suspicion, false},
		{"a private key in a test", "a_test.go", "package a\n\nconst k = `" + secretsPEM + "`\n", "known_key", "private_key", suspicion, false},
		{"a random value of a secret's name", "a.yml", "\napi_key: " + secretsValue + "\n", "secret_like", "named", suspicion, false},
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

// Two keys of a kind in a file are two findings, and one stays the one it was
// when lines come before it.
func TestSecrets_TheNumberIsTheKindTheFileAndTheOrder(t *testing.T) {
	second := "gh" + "p_" + secretsMade(secretsWord, 36, 41)
	before := secretsFound(t, map[string]string{"a.txt": secretsGitHub + "\n" + second + "\n"})
	after := secretsFound(t, map[string]string{"a.txt": "\n\n" + second + "\n\n" + secretsGitHub + "\n"})
	if len(before) != 2 || len(after) != 2 || before[0].ID == before[1].ID || before[0].ID != after[0].ID || before[1].ID != after[1].ID {
		t.Errorf("before %+v\nafter  %+v", before, after)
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
