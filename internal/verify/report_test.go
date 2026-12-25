package verify

import (
	"encoding/json"
	"testing"
)

// The JSON goes into the Lead's prompt and into the events of a turn: the
// samples were recorded before the checks had a package of their own.
func TestCheck_JSONIsWhatTheLeadReads(t *testing.T) {
	failed := Report{Checks: []Check{
		{Name: "lsp", Path: "internal/a.go", OK: true},
		{Name: NameGoBuild, Path: "./internal", Detail: `internal/a.go:3:5: undefined: "x" <y>`},
		{Name: NameGoTest, Path: "./internal", OK: true, Skip: true, Detail: "no go.mod"},
		{Name: NameAcceptance, Path: "rm x", Skip: true, NotApproved: true, Detail: "not run: denied by a rule in permissions.rules"},
	}}
	for _, tc := range []struct {
		name   string
		report Report
		want   string
	}{
		{"failed", failed, `{"passed":false,"checks":[{"name":"lsp","path":"internal/a.go","ok":true},{"name":"go_build","path":"./internal","ok":false,"detail":"internal/a.go:3:5: undefined: \"x\" \u003cy\u003e"},{"name":"go_test","path":"./internal","ok":true,"detail":"no go.mod","skip":true},{"name":"acceptance_check","path":"rm x","ok":false,"detail":"not run: denied by a rule in permissions.rules","skip":true,"not_approved":true}]}`},
		{"nothing to check", Report{Passed: true}, `{"passed":true,"checks":null}`},
	} {
		got, err := json.Marshal(tc.report)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
	if got, want := failed.Summary(), "verification failed:\n- go_build (./internal): internal/a.go:3:5: undefined: \"x\" <y>"; got != want {
		t.Errorf("summary:\n got %q\nwant %q", got, want)
	}
}
