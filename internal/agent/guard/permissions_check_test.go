package guard

import (
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/toolspec"
)

// The config package checks a rule's pattern without this one, so what it takes
// for a path has to be what is matched as a path here.
func TestCheckRule_ParsesAPatternAsItIsMatched(t *testing.T) {
	var names []string
	for _, s := range toolspec.All() {
		names = append(names, s.Name)
	}
	for _, name := range append(names, "bash", "webfetch", "write", "edit", "read", "ls", "grep", "symbols", "glob", "explore") {
		key := subjectKey(name)
		refused := config.CheckRule(config.PermissionRule{Tool: name, Pattern: "[", Action: "deny"}) != nil
		if asPath := key == "path" || key == "pattern"; refused != asPath {
			t.Errorf("%s: refused %v, matched as a path %v", name, refused, asPath)
		}
	}
}
