package tui

import (
	"testing"

	"github.com/orchestra/orchestra/ui/tui/state"
)

func TestRewindCheckpoints_listsUserMessages(t *testing.T) {
	a := testChromeApp(t)
	a.session.AppendMessage(state.Message{Role: state.RoleUser, Text: "alpha"})
	a.session.AppendMessage(state.Message{Role: state.RoleAssistant, Text: "beta"})
	a.session.AppendMessage(state.Message{Role: state.RoleUser, Text: "gamma"})
	cps := a.rewindCheckpoints()
	if len(cps) != 2 {
		t.Fatalf("want 2 checkpoints, got %d", len(cps))
	}
	if cps[1].Label != "gamma" {
		t.Fatalf("second=%q", cps[1].Label)
	}
}
