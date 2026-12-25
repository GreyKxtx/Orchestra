package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/verify"
)

// Without exec consent neither the tests nor the typecheck run; where the
// project has not the file they need, that is the reason, not the consent.
func TestVerify_WithoutConsentTheReasonIsTheOneThatHolds(t *testing.T) {
	at := verify.Place{Root: t.TempDir()}
	check := func(when, goSays, tscSays string) {
		t.Helper()
		if c := goTestIfAllowed(t.Context(), at, "./a", "", false); !c.Skip || !c.OK || c.Name != "go_test" || c.Path != "./a" || !strings.Contains(c.Detail, goSays) {
			t.Errorf("%s: %+v, want it skipped: %s", when, c, goSays)
		}
		if c := typecheckIfAllowed(t.Context(), at, false); !c.Skip || !c.OK || c.Name != "frontend_typecheck" || !strings.Contains(c.Detail, tscSays) {
			t.Errorf("%s: %+v, want it skipped: %s", when, c, tscSays)
		}
	}
	check("an empty project", "no go.mod", "no tsconfig.json")
	for _, name := range []string{"go.mod", "tsconfig.json"} {
		if err := os.WriteFile(filepath.Join(at.Root, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check("a project with both", "needs exec consent", "needs exec consent")
}
