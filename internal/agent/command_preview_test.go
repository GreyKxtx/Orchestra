package agent

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/cmdresult"
)

type commandResult struct {
	ExitCode   int    `json:"exit_code"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	DurationMS int64  `json:"duration_ms"`
	Truncated  bool   `json:"truncated"`
}

func commandEvent(t *testing.T, name string, res any) string {
	t.Helper()
	out, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	return toolCallCompletedStreamEvent(name, "c1", out, nil).Content
}

var leftOut = regexp.MustCompile(`\n\[\.\.\. (\d+) bytes left out \.\.\.\]\n`)

// checkCut holds got to be the two ends of whole, with the right count of what
// is between them, and more of the end than of the start.
func checkCut(t *testing.T, field, whole, got string) {
	t.Helper()
	at := leftOut.FindStringSubmatchIndex(got)
	if at == nil {
		t.Fatalf("%s: no line says what was left out", field)
	}
	head, tail := got[:at[0]], got[at[1]:]
	n, _ := strconv.Atoi(got[at[2]:at[3]])
	if !strings.HasPrefix(whole, head) || !strings.HasSuffix(whole, tail) {
		t.Fatalf("%s: not the two ends of the output", field)
	}
	if n != len(whole)-len(head)-len(tail) {
		t.Fatalf("%s: says %d bytes left out, %d are", field, n, len(whole)-len(head)-len(tail))
	}
	if len(head) == 0 || len(tail) <= len(head) {
		t.Fatalf("%s: %d bytes of the start, %d of the end", field, len(head), len(tail))
	}
	if !utf8.ValidString(head) || !utf8.ValidString(tail) || strings.ContainsRune(got, utf8.RuneError) {
		t.Fatalf("%s: a letter was cut", field)
	}
}

func TestCommandResult_ArrivesWholeWhenItFits(t *testing.T) {
	res := commandResult{ExitCode: 1, Stdout: strings.Repeat("a <b> & c\n", 500), Stderr: "boom\n", DurationMS: 1234}
	out, _ := json.Marshal(res)
	for _, name := range []string{"bash", "exec", "exec.run"} {
		if got := toolCallCompletedStreamEvent(name, "c1", out, nil).Content; got != string(out) {
			t.Errorf("%s: the result was changed (%d of %d bytes)", name, len(got), len(out))
		}
	}
}

func TestCommandResult_IsCutToBothEnds(t *testing.T) {
	long := func(word string) string { return "start " + strings.Repeat(word, 20_000) + " end" }
	for _, tc := range []struct {
		name           string
		stdout, stderr string
	}{
		{"a long stdout and a short error", long("ы"), "error: it failed\n"},
		{"both long", long("o "), long("ж€")},
		{"a long stderr alone", "", long("e ")},
		{"control characters", long("\x1b[31m\"q\"\n"), "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := commandResult{ExitCode: 2, Stdout: tc.stdout, Stderr: tc.stderr, DurationMS: 4200}
			content := commandEvent(t, "bash", in)
			var got commandResult
			if err := json.Unmarshal([]byte(content), &got); err != nil {
				t.Fatalf("not a result: %v", err)
			}
			if got.ExitCode != 2 || got.DurationMS != 4200 || !got.Truncated {
				t.Fatalf("exit %d, %d ms, truncated %v", got.ExitCode, got.DurationMS, got.Truncated)
			}
			if n := len(got.Stdout) + len(got.Stderr); n > cmdresult.EventLimit {
				t.Fatalf("%d bytes of output", n)
			}
			if len(got.Stderr) > cmdresult.EventLimit/2 {
				t.Fatalf("stderr took %d bytes", len(got.Stderr))
			}
			if len(tc.stderr) <= cmdresult.EventLimit/2 {
				if got.Stderr != tc.stderr {
					t.Fatalf("stderr = %q", got.Stderr)
				}
			} else {
				checkCut(t, "stderr", tc.stderr, got.Stderr)
			}
			if tc.stdout != "" {
				checkCut(t, "stdout", tc.stdout, got.Stdout)
				if len(got.Stdout) < cmdresult.EventLimit-len(got.Stderr)-64 {
					t.Fatalf("stdout got only %d bytes", len(got.Stdout))
				}
			}
			// Keys as the tool wrote them, in its order.
			if !strings.HasPrefix(content, `{"exit_code":2,"stdout":`) {
				t.Errorf("starts %.40s", content)
			}
		})
	}
}

func TestCommandResult_KeepsWhatElseItSays(t *testing.T) {
	content := commandEvent(t, "bash", map[string]any{
		"exit_code": 0, "stdout": strings.Repeat("a", 40_000), "stderr": "", "shell": "bash",
	})
	var got map[string]any
	if err := json.Unmarshal([]byte(content), &got); err != nil {
		t.Fatal(err)
	}
	if got["shell"] != "bash" || got["truncated"] != true {
		t.Fatalf("shell %v, truncated %v", got["shell"], got["truncated"])
	}
}

// Anything that is not a command's result keeps the 256 bytes.
func TestCommandResult_OtherShapesKeepThePreview(t *testing.T) {
	long := strings.Repeat("a", 40_000)
	short := func(what, content string) {
		t.Helper()
		if len(content) > toolCompletedPreviewMax+len("...(truncated)") {
			t.Errorf("%s: %d bytes", what, len(content))
		}
	}
	command := commandResult{Stdout: long}
	short("another tool", commandEvent(t, "read", command))
	short("background output", commandEvent(t, "bash.output", command))
	short("a background start", commandEvent(t, "bash", map[string]any{"bg_id": long, "status": "running"}))
	short("no stderr", commandEvent(t, "bash", map[string]any{"exit_code": 0, "stdout": long}))
	short("not an object", commandEvent(t, "bash", []string{long}))
	short("an error", toolCallCompletedStreamEvent("bash", "c1", nil, errors.New(long)).Content)
}
