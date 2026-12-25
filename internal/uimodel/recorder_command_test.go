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

// The same when the core told of the stop itself: the result is then no JSON.
func TestRecorder_AStoppedCommandKeepsLittle(t *testing.T) {
	r := NewTurnRecorder("t", time.Now())
	r.Event(time.Now(), wire.AgentEvent{Type: wire.EventToolCallStart, ToolCallID: "c", ToolCallName: "bash", Step: 1})
	r.Event(time.Now(), wire.AgentEvent{Type: wire.EventToolCallCompleted, ToolCallID: "c", ToolCallName: "bash", Step: 1,
		Content: wire.Interrupted("first line\n" + strings.Repeat("o", 15_000) + "\nlast line")})
	got := r.Rows()[0].ToolBlocks[0].Result
	if len(got) > cmdresult.StoredLimit+len("\n["+InterruptedResult+"]") || !strings.HasPrefix(got, "first line") ||
		!strings.Contains(got, "bytes left out") || !strings.HasSuffix(got, "last line\n["+InterruptedResult+"]") {
		t.Errorf("%d bytes, %.40q … %q", len(got), got, got[max(0, len(got)-40):])
	}
	r.Event(time.Now(), wire.AgentEvent{Type: wire.EventToolCallCompleted, ToolCallID: "d", ToolCallName: "bash", Step: 1, Content: wire.Interrupted("little")})
	if got := r.Rows()[0].ToolBlocks[1].Result; got != "little\n[interrupted]" {
		t.Errorf("%q", got)
	}
}

// What a command had printed when its turn ended without it is kept as any
// command's output is: 4 KiB of it, its two ends.
func TestRecorder_AnInterruptedCommandKeepsLittle(t *testing.T) {
	r := NewTurnRecorder("t", time.Now())
	r.Event(time.Now(), wire.AgentEvent{Type: wire.EventToolCallStart, ToolCallID: "c", ToolCallName: "exec", Step: 1})
	r.Event(time.Now(), wire.AgentEvent{Type: wire.EventToolCallStart, ToolCallID: "r", ToolCallName: "read", Step: 1})
	// With no id the output is the step's command's, an exec's too.
	r.ExecOutput(time.Now(), wire.ExecOutputChunk{Step: 1, Chunk: "first line\n" + strings.Repeat("o", 20_000) + "\nlast line"})
	check := func(where, got string) {
		t.Helper()
		if len(got) > cmdresult.StoredLimit+len("\n["+InterruptedResult+"]") || !strings.HasPrefix(got, "first line") ||
			!strings.Contains(got, "bytes left out") || !strings.HasSuffix(got, "last line\n["+InterruptedResult+"]") {
			t.Errorf("%s: %d bytes, %.40q … %q", where, len(got), got, got[max(0, len(got)-40):])
		}
	}
	saved := ToSessionfile(r.Rows()) // a mid-turn snapshot, its calls running
	r.Finish(time.Now(), nil, true)
	for _, m := range ToSessionfile(r.Rows()) {
		for _, tb := range m.ToolBlocks {
			if tb.ID == "c" {
				check("flat", tb.Result)
			}
		}
		for _, seg := range m.Segments {
			for _, tb := range seg.Tools {
				if tb.ID == "c" {
					check("segment", tb.Result)
				}
			}
		}
	}
	// The same when the core that ran it died and the snapshot is read back.
	row, ok := InterruptCalls(saved[0])
	if !ok {
		t.Fatal("no running call in the snapshot")
	}
	for _, tb := range row.ToolBlocks {
		if tb.ID == "c" {
			check("read back", tb.Result)
		}
	}
}
