package state_test

import (
	"testing"

	"github.com/orchestra/orchestra/ui/tui/state"
)

func TestSession_AppendMessage(t *testing.T) {
	var s state.Session
	s.AppendMessage(state.Message{Role: state.RoleUser, Text: "hi"})
	s.AppendMessage(state.Message{Role: state.RoleAssistant, Text: "hello"})

	if len(s.Messages) != 2 {
		t.Fatalf("want 2 messages, got %d", len(s.Messages))
	}
	if s.Messages[0].Role != state.RoleUser || s.Messages[1].Role != state.RoleAssistant {
		t.Errorf("roles in wrong order: %+v", s.Messages)
	}
}

func TestSession_AppendMessageOrder(t *testing.T) {
	var s state.Session
	texts := []string{"first", "second", "third"}
	for _, txt := range texts {
		s.AppendMessage(state.Message{Role: state.RoleUser, Text: txt})
	}

	if len(s.Messages) != 3 {
		t.Fatalf("want 3 messages, got %d", len(s.Messages))
	}
	for i, txt := range texts {
		if s.Messages[i].Text != txt {
			t.Errorf("messages[%d].Text = %q, want %q", i, s.Messages[i].Text, txt)
		}
	}
}

func TestSession_ZeroValue(t *testing.T) {
	var s state.Session
	if s.Messages != nil {
		t.Errorf("zero-value Session should have nil Messages, got %v", s.Messages)
	}
}

func TestAddRemoveDiff(t *testing.T) {
	s := state.NewSession()
	s.AppendMessage(state.Message{Role: state.RoleUser, Text: "hi"})
	s.AddDiffFiles([]state.DiffFile{{Path: "a.txt", Before: "old", After: "new"}})
	if !s.HasDiff() {
		t.Fatal("HasDiff should be true")
	}
	if s.Messages[len(s.Messages)-1].Role != state.RoleDiff {
		t.Fatal("last message should be diff")
	}
	if !s.ToggleLastDiff() || !s.Messages[len(s.Messages)-1].DiffExpanded {
		t.Fatal("ToggleLastDiff should expand")
	}
	s.RemoveDiff()
	if s.HasDiff() {
		t.Fatal("HasDiff should be false after RemoveDiff")
	}
}

func TestNormalizeSegments_MigratesFlatNotices(t *testing.T) {
	m := state.Message{
		Role: state.RoleAssistant,
		Text: "hello",
		Segments: []state.Segment{
			{Kind: state.SegmentText, Text: "hello"},
		},
		Notices: []state.SystemNotice{
			{Kind: state.SystemKindInfo, Text: "Контекст сжат"},
		},
	}
	m.NormalizeSegments()
	if len(m.Segments) != 2 || m.Segments[1].Kind != state.SegmentNotice {
		t.Fatalf("want notice migrated to segments, got %+v", m.Segments)
	}
}
