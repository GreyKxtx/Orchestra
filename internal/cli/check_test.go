package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/projectcheck"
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

func TestCheck_JSONShowsABoundary(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		".orchestra.yml": "project_root: .\narchitecture:\n  deny:\n    - {from: web, to: store, why: only through core}\n",
		"web/a.ts":       `import "../store/s"`,
		"store/s.ts":     "export {}",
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
	checkFlags.json = true
	defer func() { checkFlags.json = false }()
	var out, errs bytes.Buffer
	checkCmd.SetOut(&out)
	checkCmd.SetErr(&errs)
	checkCmd.SetContext(context.Background())
	if err := runCheck(checkCmd, nil); err != nil {
		t.Fatal(err)
	}
	var r projectcheck.Report
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 1 || r.Findings[0].Boundary == nil || r.Findings[0].Boundary.Why != "only through core" || r.Findings[0].Boundary.To != "store" {
		t.Errorf("%s", out.String())
	}
}
