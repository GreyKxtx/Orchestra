package skillrun

import (
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/plan"
)

// A skill and a workflow stage meet the refusal their caller meets, by the list
// of the runner they share.
func TestRecordsGate_ChildrenAndSkills(t *testing.T) {
	list := plan.BuiltinRecords().With([]plan.Record{{Path: "tasks", Dir: true, Route: "ROUTE-OF-A-TASK"}}, nil)
	callFrom(t, []string{"read", "write"}, "write", `{"path":"tasks/ORC-1.md","content":"x"}`, nil,
		func(c *Config) { c.Runner.SetRecords(list) },
		func(t *testing.T, l *oneCallLLM) {
			if !refused(l.result) || !strings.Contains(l.result, "ROUTE-OF-A-TASK") {
				t.Errorf("the write answered %q", l.result)
			}
		})
}
