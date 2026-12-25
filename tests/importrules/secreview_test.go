package importrules

import "testing"

// TestSecreviewStaysALeaf: the review of a project's code gets plain values and
// reaches nothing it could change something with. What stores and starts it is
// above it.
func TestSecreviewStaysALeaf(t *testing.T) {
	const module = "github.com/orchestra/orchestra/internal/"
	found := false
	for _, e := range listPackages(t, repoRoot(t), "./internal/secreview/...") {
		found = true
		for _, banned := range []string{"core", "app", "agent", "tools", "projectcheck", "cli"} {
			if importHasPrefix(e.Imports, module+banned) {
				t.Errorf("%s must not import internal/%s", e.ImportPath, banned)
			}
		}
		for _, imp := range e.Imports {
			if imp == "net/http" || imp == "net" || imp == "os/exec" {
				t.Errorf("%s must not import %s", e.ImportPath, imp)
			}
		}
	}
	if !found {
		t.Error("there is no such package")
	}
}
