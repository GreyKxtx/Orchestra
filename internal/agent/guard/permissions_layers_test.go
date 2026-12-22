package guard

import (
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// The user's rules and the project's are two lists, each read top down. A deny
// in either is final; otherwise the project's answer goes before the user's.
func TestCheckPermissions_UserAndProjectRules(t *testing.T) {
	user := func(tool, pattern, action string) config.PermissionRule {
		return config.PermissionRule{Tool: tool, Pattern: pattern, Action: action, User: true}
	}
	project := func(tool, pattern, action string) config.PermissionRule {
		return config.PermissionRule{Tool: tool, Pattern: pattern, Action: action}
	}
	cases := []struct {
		name    string
		rules   []config.PermissionRule
		subject string
		want    string
	}{
		{"project allow does not lift a user deny",
			[]config.PermissionRule{project("read", "", "allow"), user("read", "*.pem", "deny")}, "a.pem", "deny"},
		{"nor the other way round",
			[]config.PermissionRule{project("read", "*.pem", "deny"), user("read", "", "allow")}, "a.pem", "deny"},
		{"the user's exception to their own deny still holds",
			[]config.PermissionRule{project("bash", "", "ask"), user("read", "ok.pem", "allow"), user("read", "*.pem", "deny")}, "ok.pem", "allow"},
		{"the project's answer goes first",
			[]config.PermissionRule{project("read", "", "allow"), user("read", "", "ask")}, "a.go", "allow"},
		{"the user's fills in",
			[]config.PermissionRule{project("bash", "", "deny"), user("read", "", "ask")}, "a.go", "ask"},
		{"neither", []config.PermissionRule{project("bash", "", "deny"), user("write", "", "ask")}, "a.go", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, matched := CheckPermissions(c.rules, "read", c.subject)
			if got != c.want || matched != (c.want != "") {
				t.Fatalf("got %q (%v), want %q", got, matched, c.want)
			}
		})
	}
}
