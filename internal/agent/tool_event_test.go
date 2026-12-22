package agent

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/orchestra/orchestra/llm"
)

func TestToolCallCompletedStreamEvent_Diagnostics(t *testing.T) {
	out, _ := json.Marshal(map[string]any{
		"path":      "main.go",
		"file_hash": "abc",
		"diagnostics": []map[string]any{
			{"severity": "error", "message": "undefined: x", "start_line": 1, "start_col": 1},
		},
	})
	ev := toolCallCompletedStreamEvent("edit", "call_1", out, nil)
	if ev.Kind != llm.StreamEventToolCallCompleted {
		t.Fatalf("kind: %s", ev.Kind)
	}
	if len(ev.Diagnostics) == 0 {
		t.Fatal("expected diagnostics on stream event")
	}
}

func TestToolCallCompletedStreamEvent_NoDiagnosticsForRead(t *testing.T) {
	out := []byte(`{"content":"hello"}`)
	ev := toolCallCompletedStreamEvent("read", "call_1", out, nil)
	if len(ev.Diagnostics) != 0 {
		t.Fatalf("read should not carry diagnostics, got %s", ev.Diagnostics)
	}
}

// The preview is cut by its size in bytes, and a letter outside ASCII takes
// more than one: a cut through it put a "\ufffd" at the end of the row.
func TestToolCallCompletedStreamEvent_NeverCutsALetter(t *testing.T) {
	for _, lead := range []string{"", "x"} {
		text := lead + strings.Repeat("ж", toolCompletedPreviewMax)
		for name, ev := range map[string]llm.StreamEvent{
			"result": toolCallCompletedStreamEvent("read", "call_1", []byte(text), nil),
			"error":  toolCallCompletedStreamEvent("read", "call_1", nil, errors.New(text)),
		} {
			if !utf8.ValidString(ev.Content) {
				t.Errorf("%s with lead %q ends in half a letter: %q", name, lead, ev.Content[len(ev.Content)-20:])
			}
			if !strings.HasSuffix(ev.Content, "ж...(truncated)") {
				t.Errorf("%s with lead %q does not say it was cut: %q", name, lead, ev.Content[len(ev.Content)-20:])
			}
		}
	}
}
