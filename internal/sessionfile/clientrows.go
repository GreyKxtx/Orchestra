package sessionfile

import "strings"

// SystemKindInterjection marks the row of a message sent to a running turn.
const SystemKindInterjection = "interjection"

func (m UIMessage) is(role string) bool { return strings.EqualFold(strings.TrimSpace(m.Role), role) }

// IsClientRow reports whether a chat row is a client's own — a notice of the
// TUI, a diff under review — and not part of the conversation, which is the
// core's to keep.
func IsClientRow(m UIMessage) bool {
	return m.TurnID == "" && (m.is("diff") || (m.is("system") && m.SystemKind != SystemKindInterjection))
}

// MergeClientRows is what a chat becomes when a client sends its picture of it
// (session.ui_sync): the conversation stays as the core has it, in its order,
// and the client's own rows are the ones client has, each after the row it
// followed there. What the client folded and unfolded goes with it.
//
// client may be the whole list, as clients older than protocol 27 send it:
// their copy of the core's rows, with or without its turn_id, and an answer of
// their own making. Such an answer is taken only for a message from before the
// core recorded answers, when there is none; a message is never added, so what
// follows one the chat does not have — a command of the TUI's, a message
// rewound since — is not taken either.
//
// Neither slice is changed.
func MergeClientRows(rows, client []UIMessage) []UIMessage {
	core := make([]UIMessage, 0, len(rows))
	for _, r := range rows {
		if !IsClientRow(r) {
			core = append(core, r)
		}
	}
	m := clientMerge{core: core, at: -1, question: -1, after: map[int][]UIMessage{}}
	for _, r := range client {
		m.take(r)
	}
	out := append(make([]UIMessage, 0, len(core)+len(client)), m.after[-1]...)
	for i, r := range core {
		out = append(append(out, r), m.after[i]...)
	}
	return out
}

// clientMerge walks a client's list beside the core's rows.
type clientMerge struct {
	core []UIMessage
	// at is the core's row the client's list has come to, -1 before the first;
	// question the message that row belongs to, -1 when the client's last
	// message is not in the chat.
	at, question int
	after        map[int][]UIMessage // what goes in behind a core's row
}

func (m *clientMerge) take(r UIMessage) {
	switch {
	case IsClientRow(r):
		if i := m.find(func(c UIMessage) bool { return c.TurnID != "" && sameLine(c, r) }); i >= 0 {
			m.at = i // the core's own line, its turn_id lost on the way
			return
		}
		m.after[m.at] = append(m.after[m.at], r)
	case r.is("user"):
		m.question = -1
		for i := m.at + 1; i < len(m.core); i++ {
			if m.core[i].is("user") && sameMessage(m.core[i], r) {
				m.at, m.question = i, i
				return
			}
		}
	case r.is("assistant"):
		i := m.find(func(c UIMessage) bool {
			return c.is("assistant") && (r.TurnID == "" || c.TurnID == r.TurnID)
		})
		if i >= 0 {
			m.core[i] = KeepView(m.core[i], r)
			m.at = i
		} else if m.unanswered() && r.TurnID == "" {
			m.after[m.at] = append(m.after[m.at], r)
		}
	default:
		if i := m.find(func(c UIMessage) bool { return sameLine(c, r) }); i >= 0 {
			m.at = i
		}
	}
}

// find looks for the client's row among the core's that follow, up to the next
// message: the parts of an answer have no names of their own, only a place.
func (m *clientMerge) find(same func(UIMessage) bool) int {
	if m.question < 0 && m.at >= 0 {
		return -1
	}
	for i := m.at + 1; i < len(m.core) && !m.core[i].is("user"); i++ {
		if same(m.core[i]) {
			return i
		}
	}
	return -1
}

// unanswered: the message is from before the core recorded answers, and it has
// none. One with a turn_id gets its answer from the core, though it may not
// have come yet.
func (m *clientMerge) unanswered() bool {
	if m.question < 0 || m.core[m.question].TurnID != "" {
		return false
	}
	for i := m.question + 1; i < len(m.core) && !m.core[i].is("user"); i++ {
		if m.core[i].is("assistant") {
			return false
		}
	}
	return true
}

func sameMessage(a, b UIMessage) bool {
	if a.TurnID != "" && b.TurnID != "" {
		return a.TurnID == b.TurnID
	}
	return strings.TrimSpace(a.Text) == strings.TrimSpace(b.Text)
}

func sameLine(a, b UIMessage) bool {
	return a.is(strings.TrimSpace(b.Role)) && a.SystemKind == b.SystemKind && strings.TrimSpace(a.Text) == strings.TrimSpace(b.Text)
}

// KeepView gives row what the person folded and unfolded in seen, a client's or
// an earlier copy of it.
func KeepView(row, seen UIMessage) UIMessage {
	row.ToolsExpanded, row.ReasoningExpanded = seen.ToolsExpanded, seen.ReasoningExpanded
	open := map[string]bool{}
	note := func(calls []UIToolBlock) {
		for _, c := range calls {
			if c.ID != "" {
				open[c.ID] = c.Expanded
			}
		}
	}
	note(seen.ToolBlocks)
	for _, s := range seen.Segments {
		note(s.Tools)
	}
	apply := func(calls []UIToolBlock) []UIToolBlock {
		changed := false
		for _, c := range calls {
			if want, ok := open[c.ID]; ok && want != c.Expanded {
				changed = true
			}
		}
		if !changed {
			return calls
		}
		out := append([]UIToolBlock(nil), calls...)
		for i := range out {
			if want, ok := open[out[i].ID]; ok {
				out[i].Expanded = want
			}
		}
		return out
	}
	row.ToolBlocks = apply(row.ToolBlocks)
	for i := range row.Segments {
		if tools := apply(row.Segments[i].Tools); len(tools) > 0 && &tools[0] != &row.Segments[i].Tools[0] {
			segs := append([]UISegment(nil), row.Segments...)
			segs[i].Tools = tools
			row.Segments = segs
		}
	}
	return row
}
