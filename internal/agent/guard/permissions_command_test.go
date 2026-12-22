package guard

import (
	"encoding/json"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// bash takes a command and its arguments apart or as one line; a rule means
// the same command either way. With the arguments apart a rule saw the
// program's name alone: `deny: rm -rf*` let `rm` with `-rf` through, and
// `allow: git status` allowed git status and anything appended to it.
func TestRulesSeeTheWholeCommand(t *testing.T) {
	rules := []config.PermissionRule{
		{Tool: "bash", Pattern: "rm -rf*", Action: "deny"},
		{Tool: "bash", Pattern: "git status", Action: "allow"},
		{Tool: "bash", Pattern: "go test*", Action: "allow"},
	}
	for input, want := range map[string]string{
		`{"command":"rm -rf build"}`:                      "deny",
		`{"command":"rm","args":["-rf","build"]}`:         "deny",
		`{"command":"git status"}`:                        "allow",
		`{"command":"git","args":["status"]}`:             "allow",
		`{"command":"git status","args":["--porcelain"]}`: "",
		`{"command":"go","args":["test","./..."]}`:        "allow",
	} {
		act, matched := CheckPermissions(rules, "bash", SubjectForTool("bash", json.RawMessage(input)))
		if !matched {
			act = ""
		}
		if string(act) != want {
			t.Errorf("%s: %q, want %q", input, act, want)
		}
	}
}
