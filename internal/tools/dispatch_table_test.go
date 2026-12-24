package tools

import (
	"testing"

	"github.com/orchestra/orchestra/internal/toolspec"
)

// A model reaches the dispatch table by naming its keys. Each is a tool in
// toolspec, which knows its consent, or one of the runtime's own entries here,
// which the agent refuses to a model (agent/unoffered_tool_test.go).
func TestDispatchTableHoldsToolsAndTheRuntimesOwnEntries(t *testing.T) {
	runtimeOnly := map[string]bool{"fs.apply_ops": true}
	for name := range toolDispatchTable {
		_, tool := toolspec.Lookup(name)
		if tool == runtimeOnly[name] {
			t.Errorf("%q: in toolspec=%v, the runtime's own=%v", name, tool, runtimeOnly[name])
		}
		if !Dispatches(name) || !Dispatches(" "+name+"\n") {
			t.Errorf("Dispatches does not know %q as Call does", name)
		}
	}
	if Dispatches("no.such.tool") {
		t.Error("Dispatches knows a tool that is none")
	}
}
