package cmdresult

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

type result struct {
	ExitCode  int    `json:"exit_code"`
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	Truncated bool   `json:"truncated"`
}

func cut(t *testing.T, in []byte, limit int) (result, []byte) {
	t.Helper()
	out, ok := Cut(in, limit)
	if !ok {
		t.Fatal("not taken for a command's result")
	}
	var got result
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not a result: %v", err)
	}
	return got, []byte(out)
}

var leftOut = regexp.MustCompile(`\n\[\.\.\. (\d+) bytes left out \.\.\.\]\n`)

// checkOneCut holds got to have one line about what is left out, and its number
// to be what is missing from whole, the output as the command printed it.
func checkOneCut(t *testing.T, whole, got string) {
	t.Helper()
	marks := leftOut.FindAllStringSubmatchIndex(got, -1)
	if len(marks) != 1 {
		t.Fatalf("%d lines about what was left out", len(marks))
	}
	at := marks[0]
	head, tail := got[:at[0]], got[at[1]:]
	n, _ := strconv.Atoi(got[at[2]:at[3]])
	if !strings.HasPrefix(whole, head) || !strings.HasSuffix(whole, tail) {
		t.Fatal("not the two ends of the output")
	}
	if n != len(whole)-len(head)-len(tail) {
		t.Fatalf("says %d bytes left out, %d are", n, len(whole)-len(head)-len(tail))
	}
	if !utf8.ValidString(head) || !utf8.ValidString(tail) {
		t.Fatal("a letter was cut")
	}
}

// What a chat keeps is cut from what the event had, and counts from what the
// command printed.
func TestCut_Twice(t *testing.T) {
	long := func(word string) string { return "start " + strings.Repeat(word, 30_000) + " end" }
	for _, tc := range []struct{ name, stdout, stderr string }{
		{"a long stdout", long("ы"), "error: it failed\n"},
		{"both long", long("o "), long("ж€")},
		{"a long stderr", "", long("e ")},
		{"a stderr the event had whole", long("a"), strings.Repeat("w\n", 3000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, err := json.Marshal(result{ExitCode: 1, Stdout: tc.stdout, Stderr: tc.stderr})
			if err != nil {
				t.Fatal(err)
			}
			_, event := cut(t, in, EventLimit)
			got, _ := cut(t, event, StoredLimit)
			if n := len(got.Stdout) + len(got.Stderr); n > StoredLimit {
				t.Fatalf("%d bytes of output", n)
			}
			if len(got.Stderr) > StoredLimit/2 || got.ExitCode != 1 || !got.Truncated {
				t.Fatalf("stderr %d bytes, exit %d, truncated %v", len(got.Stderr), got.ExitCode, got.Truncated)
			}
			for _, s := range []struct{ whole, got string }{{tc.stdout, got.Stdout}, {tc.stderr, got.Stderr}} {
				if len(s.whole) > StoredLimit/2 && s.whole != "" {
					checkOneCut(t, s.whole, s.got)
				} else if s.got != s.whole {
					t.Fatalf("a short stream was changed: %q", s.got)
				}
			}
		})
	}
}

// A command that prints the line itself is not taken at its word.
func TestCut_TheLineInTheOutputItself(t *testing.T) {
	printed := strings.Repeat("a", 5000) + "\n[... 123456 bytes left out ...]\n" + strings.Repeat("b", 5000)
	in, err := json.Marshal(result{Stdout: printed})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := cut(t, in, StoredLimit)
	checkOneCut(t, printed, got.Stdout)
}
