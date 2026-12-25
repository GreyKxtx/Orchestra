package uimodel

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/cmdresult"
	"github.com/orchestra/orchestra/protocol/wire"
)

// A chat keeps less of a command's output than the event carries, in both
// places a row has it.
func TestRecorder_KeepsLessOfACommandsOutput(t *testing.T) {
	result, err := json.Marshal(map[string]any{"exit_code": 1, "stdout": strings.Repeat("o", 15_000), "stderr": "no\n"})
	if err != nil {
		t.Fatal(err)
	}
	r := NewTurnRecorder("t", time.Now())
	for id, name := range map[string]string{"c": "bash", "r": "read"} {
		r.Event(time.Now(), wire.AgentEvent{Type: wire.EventToolCallCompleted, ToolCallID: id, ToolCallName: name, Content: string(result)})
	}
	rows := ToSessionfile(r.Rows())
	seen := 0
	check := func(id, kept string) {
		t.Helper()
		seen++
		if id == "r" {
			if kept != string(result) {
				t.Errorf("another tool's result was changed")
			}
			return
		}
		var got struct {
			Stdout, Stderr string
			Truncated      bool
		}
		if err := json.Unmarshal([]byte(kept), &got); err != nil {
			t.Fatalf("not a result: %v", err)
		}
		if n := len(got.Stdout) + len(got.Stderr); n > cmdresult.StoredLimit || !got.Truncated || got.Stderr != "no\n" {
			t.Errorf("%d bytes, truncated %v, stderr %q", n, got.Truncated, got.Stderr)
		}
	}
	for _, m := range rows {
		for _, tb := range m.ToolBlocks {
			check(tb.ID, tb.Result)
		}
		for _, seg := range m.Segments {
			for _, tb := range seg.Tools {
				check(tb.ID, tb.Result)
			}
		}
	}
	if seen != 4 {
		t.Fatalf("%d copies of the two results", seen)
	}
}
