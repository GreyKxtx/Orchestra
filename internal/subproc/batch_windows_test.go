package subproc

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// What cmd.exe puts in the place of a name is looked for on the whole line, and
// among the variables that the program is started with.
func TestKeepArguments_AVariableIsLookedForOnTheWholeLine(t *testing.T) {
	batch := func(folder string) string {
		dir := filepath.Join(t.TempDir(), folder)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		at := filepath.Join(dir, "tool.cmd")
		if err := os.WriteFile(at, []byte("@echo [%*]\r\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return at
	}
	t.Setenv("ORCH_OURS", "ours")
	plain := batch("plain")
	for _, c := range []struct {
		name, path string
		env, args  []string
		why        string // a part of it; "" where it starts
	}{
		{"over two arguments", plain, []string{`a" "b=x`}, []string{"1%a", "b%2"}, "argument 1 "},
		{"the second pair", plain, []string{"AB=x"}, []string{"ok", "%no%ab%"}, "argument 2 "},
		{"given to the server alone", plain, []string{"THEIRS=x"}, []string{"%THEIRS%"}, "argument 1 "},
		{"ours, not given to it", plain, []string{"THEIRS=x"}, []string{"%ORCH_OURS%"}, ""},
		{"ours, when it gets ours", plain, nil, []string{"%ORCH_OURS%"}, "argument 1 "},
		{"a folder with a sign", batch("100% of it"), []string{"AB=x"}, []string{"a"}, ""},
		{"a folder with a name", batch("%AB%"), []string{"AB=x"}, []string{"a"}, "its folder"},
	} {
		cmd := exec.Command(c.path, c.args...)
		cmd.Env = c.env
		err := KeepArguments(cmd)
		if c.why != "" {
			if err == nil || !strings.Contains(err.Error(), c.why) {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "["+strings.Join(quotedAll(c.args), " ")+"]" {
			t.Errorf("%s: %q %v", c.name, out, err)
		}
	}
}

func quotedAll(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = batchWord(a)
	}
	return out
}
