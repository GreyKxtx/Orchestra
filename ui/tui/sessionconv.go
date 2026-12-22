package tui

import (
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/uimodel"
	"github.com/orchestra/orchestra/ui/tui/state"
)

func stateMessagesFromUI(msgs []sessionfile.UIMessage) []state.Message {
	return uimodel.FromSessionfile(msgs)
}

// ownRows is the chat as session.ui_sync takes it: the TUI's own rows whole,
// and between them the core's by name only, for their place and for what is
// unfolded in them. A core before ProtocolVersion 27 names no rows and keeps no
// answers: it gets every row whole, as it needs them. own reports whether there
// is anything in it the core does not know.
func ownRows(msgs []state.Message) (rows []sessionfile.UIMessage, own bool) {
	for _, m := range msgs {
		if m.Streaming {
			continue // the running turn has not said it all, and the core records it
		}
		if m.TurnID == "" {
			rows = append(rows, uimodel.ToSessionfile([]state.Message{m})...)
			own = true
			continue
		}
		rows = append(rows, sessionfile.UIMessage{
			Role: string(m.Role), TurnID: m.TurnID, SystemKind: string(m.SystemKind),
			ToolsExpanded: m.ToolsExpanded, ReasoningExpanded: m.ReasoningExpanded,
			Text: placeText(m),
		})
		own = own || m.ToolsExpanded || m.ReasoningExpanded
	}
	return rows, own
}

// placeText is the text a row of the core's is found by: a line inside a turn
// has no name of its own.
func placeText(m state.Message) string {
	if m.Role == state.RoleSystem {
		return m.Text
	}
	return ""
}
