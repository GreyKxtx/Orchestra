package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheck_ShowsACircleAndAcceptsIt(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		".orchestra.yml": "project_root: .\narchitecture:\n  layers: [ui, core]\n",
		"ui/a.ts":        `import b from "../core/b"`,
		"core/b.ts":      `import a from "../ui/a"`,
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	run := func() string {
		t.Helper()
		var out bytes.Buffer
		checkCmd.SetOut(&out)
		checkCmd.SetErr(&out)
		checkCmd.SetContext(context.Background())
		if err := runCheck(checkCmd, nil); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	got := run()
	for _, want := range []string{"Architecture     2 problems", "circle of 2: core/b.ts → ui/a.ts → core/b.ts", "against the order of layers: core/b.ts → ui/a.ts", "core/b.ts:1", "typescript 100%"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	i := strings.Index(got, "[cycle:")
	id, _, _ := strings.Cut(got[i+1:], "]")
	checkFlags.accept, checkFlags.reason = id, "on purpose"
	run()
	checkFlags.accept, checkFlags.reason = "", ""
	if got := run(); !strings.Contains(got, "1 accepted") || !strings.Contains(got, "ACCEPTED") {
		t.Errorf("after --accept:\n%s", got)
	}
}
