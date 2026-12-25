package backlog

// Shown is what the window calls a task: its State, unless a chat that works
// on it says more.
type Shown string

const (
	ShownInbox   Shown = "inbox"
	ShownTodo    Shown = "todo"
	ShownDoing   Shown = "doing"
	ShownWaiting Shown = "waiting" // for the person
	ShownDone    Shown = "done"
)

// Chat is a chat linked to the task, as wire.SessionMeta has it.
type Chat struct {
	ID, Status string // Status: idle, running, waiting, interrupted
	HasPending bool   // edits of the chat wait to be accepted
}

// ShownState never brings back a closed task: only the person opens it again.
// Of several chats the one that waits for the person counts.
func ShownState(stored State, chats []Chat) Shown {
	if stored == StateDone {
		return ShownDone
	}
	shown := Shown(stored)
	for _, c := range chats {
		switch {
		case c.HasPending || c.Status == "waiting" || c.Status == "interrupted":
			return ShownWaiting
		case c.Status == "running":
			shown = ShownDoing
		}
	}
	return shown
}
