package importrules

import (
	"strings"
	"testing"
)

// Whatever starts a program in the workspace can say so to its turn, from a
// small package too: the mark links nothing of the module, and the hooks do not
// link the tools for its sake.
func TestDiskrunStaysALeaf(t *testing.T) {
	root := repoRoot(t)
	for _, dep := range listDeps(t, root, "./internal/diskrun") {
		if strings.HasPrefix(dep, modulePath+"/") && dep != modulePath+"/internal/diskrun" {
			t.Errorf("internal/diskrun links %s", dep)
		}
	}
	for _, dep := range listDeps(t, root, "./internal/hooks") {
		if dep == modulePath+"/internal/tools" {
			t.Errorf("internal/hooks links %s", dep)
		}
	}
}
