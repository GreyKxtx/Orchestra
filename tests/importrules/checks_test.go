package importrules

import (
	"slices"
	"testing"
)

// The checks of a project's state add themselves to a registry when their
// package is linked in. One place links it, by name alone: whoever reached for
// a check directly would run it outside of the pass that keeps its failure to
// itself.
func TestOnlyProjectcheckLinksTheChecks(t *testing.T) {
	const checks = modulePath + "/internal/projectcheck/checks"
	var by []string
	for _, e := range listPackages(t, repoRoot(t), "./...") {
		if slices.Contains(e.Imports, checks) {
			by = append(by, e.ImportPath)
		}
	}
	if !slices.Equal(by, []string{modulePath + "/internal/projectcheck"}) {
		t.Errorf("%s is imported by %v, want internal/projectcheck alone", checks, by)
	}
}
