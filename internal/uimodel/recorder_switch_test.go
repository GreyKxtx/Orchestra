package uimodel

import (
	"testing"
	"time"

	"github.com/orchestra/orchestra/protocol/wire"
)

// Who answers in whose place stays in the chat, where it was said and once.
func TestRecorder_KeepsWhoAnswersInWhosePlace(t *testing.T) {
	r := NewTurnRecorder("t", time.Now())
	moved := wire.AgentEvent{Type: wire.EventProviderSwitched, Data: wire.ProviderSwitched{From: "lab", To: "spare", Reason: wire.SwitchUnreachable}}
	for _, ev := range []wire.AgentEvent{
		{Type: wire.EventMessageDelta, Content: "before"}, moved, moved,
		{Type: wire.EventMessageDelta, Content: "after"},
		{Type: wire.EventProviderSwitched, Scope: "child", Data: moved.Data},
	} {
		r.Event(time.Now(), ev)
	}
	r.Finish(time.Now(), nil, false)
	rows := ToSessionfile(r.Rows())
	if len(rows) != 1 || len(rows[0].Segments) != 3 {
		t.Fatalf("rows %+v", rows)
	}
	if s := rows[0].Segments[1]; s.Kind != string(SegmentNotice) || s.NoticeKind != string(SystemKindInfo) || s.Text != "provider: lab → spare (unreachable)" {
		t.Errorf("the notice is %+v", s)
	}
}
