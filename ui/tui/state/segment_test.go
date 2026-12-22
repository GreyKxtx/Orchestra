package state_test

import (
	"testing"

	"github.com/orchestra/orchestra/ui/tui/state"
)

func TestNormalizeSegments_FromFlat(t *testing.T) {
	m := state.Message{
		Role:      state.RoleAssistant,
		Reasoning: "think",
		Text:      "answer",
		ToolBlocks: []state.ToolBlock{
			{ID: "1", Name: "read", Status: state.ToolBlockCompleted},
		},
	}
	m.NormalizeSegments()
	if len(m.Segments) != 3 {
		t.Fatalf("want 3 synthetic segments, got %+v", m.Segments)
	}
	if m.Segments[0].Kind != state.SegmentReasoning || m.Segments[1].Kind != state.SegmentTools || m.Segments[2].Kind != state.SegmentText {
		t.Fatalf("legacy order mismatch: %+v", m.Segments)
	}
}
