package view

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/ui/tui/state"
)

// A command's result is up to 16 KiB of JSON on one line: the box shows it as
// lines of text, its end, as many as any tool's box does, none wrapped.
func TestCommandBlock_ShowsTheOutputAsLines(t *testing.T) {
	var out strings.Builder
	for i := range 400 {
		fmt.Fprintf(&out, "=== RUN test %d with a long enough name\n", i)
	}
	result, err := json.Marshal(map[string]any{
		"exit_code": 1,
		"truncated": true,
		"stdout":    out.String() + strings.Repeat("x", 3000) + "\nlast of stdout\n",
		"stderr":    "\x1b[31merror: it failed\x1b[0m\r\n\tat main.go:3\x07\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	block := func(expanded bool) state.ToolBlock {
		return state.ToolBlock{Name: "bash", Status: state.ToolBlockCompleted, Expanded: expanded,
			ArgsRaw: `{"command":"go test ./..."}`, Result: string(result)}
	}
	for _, width := range []int{40, 80, 200} {
		for _, tc := range []struct {
			expanded bool
			min, max int // lines of the box
		}{{false, 15, 30}, {true, 190, 210}} {
			got := renderBlockTool(block(tc.expanded), width, 0)
			if rows := strings.Count(got, "\n"); rows < tc.min || rows > tc.max {
				t.Errorf("width %d, expanded %v: %d rows", width, tc.expanded, rows)
			}
			for _, want := range []string{"exit 1", "output truncated", "last of stdout", "error: it failed", "at main.go:3", "earlier lines"} {
				if !strings.Contains(got, want) {
					t.Errorf("width %d, expanded %v: no %q in\n%s", width, tc.expanded, want, got)
				}
			}
			if strings.ContainsAny(got, "\x07\r\t") || strings.Contains(got, "\x1b[31m") || strings.Contains(got, `\n`) {
				t.Errorf("width %d: the output's own control bytes or JSON reached the screen", width)
			}
		}
	}
}

func TestCommandBlock_OtherResultsAreAsTheyWere(t *testing.T) {
	for _, res := range []string{"error: command timed out", "partial output\nstill running", `{"bg_id":"1","status":"running"}`} {
		body := blockToolBody(state.ToolBlock{Name: "bash", Status: state.ToolBlockCompleted, Result: res}, 80)
		if body != res {
			t.Errorf("%q became %q", res, body)
		}
	}
}
