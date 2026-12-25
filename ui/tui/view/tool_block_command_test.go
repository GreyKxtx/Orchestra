package view

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/ui/tui/state"
)

// A command's result is up to 16 KiB: the box shows its end as lines of text,
// and is no taller than the 256 bytes of JSON it used to print.
func TestCommandBlock_ShowsTheEndAndStaysSmall(t *testing.T) {
	result, err := json.Marshal(map[string]any{
		"exit_code": 1,
		"stdout":    strings.Repeat("=== RUN a test with a long enough name\n", 400) + strings.Repeat("x", 3000) + "\nlast of stdout\n",
		"stderr":    "\x1b[31merror: it failed\x1b[0m\r\n\tat main.go:3\x07\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	block := func(res string) state.ToolBlock {
		return state.ToolBlock{Name: "bash", Status: state.ToolBlockCompleted, Expanded: true,
			ArgsRaw: `{"command":"go test ./..."}`, Result: res}
	}
	for _, width := range []int{40, 80, 200} {
		before := renderBlockTool(block(string(result[:256])+"...(truncated)"), width, 0)
		got := renderBlockTool(block(string(result)), width, 0)
		if rows, was := strings.Count(got, "\n"), strings.Count(before, "\n"); rows > max(was, 9) {
			t.Errorf("width %d: %d rows, %d before", width, rows, was)
		}
		for _, want := range []string{"exit 1", "last of stdout", "error: it failed", "at main.go:3", "earlier lines"} {
			if !strings.Contains(got, want) {
				t.Errorf("width %d: no %q in\n%s", width, want, got)
			}
		}
		if strings.ContainsAny(got, "\x07\r\t") || strings.Contains(got, "\x1b[31m") || strings.Contains(got, `\n`) {
			t.Errorf("width %d: the output's own control bytes or JSON reached the screen", width)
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
