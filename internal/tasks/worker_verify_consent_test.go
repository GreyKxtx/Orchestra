package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
)

// The typecheck starts node_modules/.bin/tsc, a program of the project's: it
// needs the consent the acceptance checks and go test need. It ran without.
func TestFrontendTypecheckNeedsExecConsent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("ORCHESTRA_LSP_AUTO_INSTALL", "false")
	root := t.TempDir()
	for name, body := range map[string]string{"tsconfig.json": "{}", "a.ts": "export const a = 1;\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// No toolchain on PATH: were the check to run it would say so, and start
	// nothing.
	t.Setenv("PATH", t.TempDir())
	r, err := tools.NewRunner(root, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	for _, consent := range []bool{false, true} {
		report := VerifyWorkerOutcome(t.Context(), r, []string{"a.ts"}, WorkerVerifyOptions{FrontendTypecheck: true, AllowExec: consent})
		found := false
		for _, c := range report.Checks {
			if c.Name != "frontend_typecheck" {
				continue
			}
			found = true
			if !c.Skip || strings.Contains(c.Detail, "consent") == consent {
				t.Errorf("consent=%v: %+v", consent, c)
			}
		}
		if !found || !report.Passed {
			t.Errorf("consent=%v: %+v", consent, report)
		}
	}
}
