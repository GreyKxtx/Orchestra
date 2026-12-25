package importrules

import (
	"strings"
	"testing"
)

// TestDefuseStaysALeaf: whatever puts somebody else's text into a request can use
// it, from the agent's loop down to a leaf.
func TestDefuseStaysALeaf(t *testing.T) {
	for _, dep := range listDeps(t, repoRoot(t), "./internal/defuse") {
		if strings.HasPrefix(dep, modulePath+"/") && dep != modulePath+"/internal/defuse" {
			t.Errorf("internal/defuse links %s", dep)
		}
	}
}
