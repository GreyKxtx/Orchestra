package backlog

import "testing"

func TestShownState(t *testing.T) {
	idle, running := Chat{Status: "idle"}, Chat{Status: "running"}
	waiting, interrupted := Chat{Status: "waiting"}, Chat{Status: "interrupted"}
	pending, runningPending := Chat{Status: "idle", HasPending: true}, Chat{Status: "running", HasPending: true}
	unknown := Chat{Status: "something newer"}
	for _, c := range []struct {
		name  string
		chats []Chat
		want  Shown // "" for as it is written
	}{
		{"no chats", nil, ""},
		{"idle", []Chat{idle}, ""},
		{"a status not known here", []Chat{unknown}, ""},
		{"running", []Chat{running}, ShownDoing},
		{"waiting", []Chat{waiting}, ShownWaiting},
		{"interrupted", []Chat{interrupted}, ShownWaiting},
		{"edits not accepted", []Chat{pending}, ShownWaiting},
		{"running over edits not accepted", []Chat{runningPending}, ShownWaiting},
		{"idle and running", []Chat{idle, running}, ShownDoing},
		{"running and waiting", []Chat{running, waiting}, ShownWaiting},
		{"waiting and running", []Chat{waiting, running}, ShownWaiting},
		{"running and edits not accepted", []Chat{running, pending}, ShownWaiting},
	} {
		for _, stored := range []State{StateInbox, StateTodo, StateDone} {
			want := c.want
			if want == "" || stored == StateDone {
				want = Shown(stored)
			}
			if got := ShownState(stored, c.chats); got != want {
				t.Errorf("%s, %s: %q, want %q", stored, c.name, got, want)
			}
		}
	}
}
