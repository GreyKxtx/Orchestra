package sessionfile

import (
	"encoding/json"
	"strings"
	"testing"
)

func user(turn, text string) UIMessage { return UIMessage{Role: "user", TurnID: turn, Text: text} }
func answer(turn, text string) UIMessage {
	return UIMessage{Role: "assistant", TurnID: turn, Text: text}
}
func said(turn, text string) UIMessage {
	return UIMessage{Role: "system", SystemKind: SystemKindInterjection, TurnID: turn, Text: text}
}
func info(turn, text string) UIMessage {
	return UIMessage{Role: "system", SystemKind: "info", TurnID: turn, Text: text}
}
func diffRow(path string) UIMessage {
	return UIMessage{Role: "diff", DiffFiles: []UIDiffFile{{Path: path, ReviewStatus: "accepted"}}}
}

// brief writes a chat in one line: who, in which turn, what.
func brief(rows []UIMessage) string {
	var b strings.Builder
	for i, r := range rows {
		if i > 0 {
			b.WriteString(" | ")
		}
		who := map[string]string{"user": "U", "assistant": "A", "system": "S", "diff": "D"}[r.Role]
		if r.SystemKind == SystemKindInterjection {
			who = "I"
		}
		b.WriteString(who)
		if r.TurnID != "" {
			b.WriteString("[" + r.TurnID + "]")
		}
		b.WriteString(" " + r.Text)
		for _, f := range r.DiffFiles {
			b.WriteString(f.Path)
		}
	}
	return b.String()
}

// withoutIDs is a list that went through a client that does not know turn_id.
func withoutIDs(rows []UIMessage) []UIMessage {
	out := append([]UIMessage(nil), rows...)
	for i := range out {
		out[i].TurnID = ""
	}
	return out
}

func TestMergeClientRows(t *testing.T) {
	// Two turns the core recorded, the second one interrupted by a message,
	// after one from an older version whose answer was never saved.
	chat := []UIMessage{
		user("", "old question"),
		user("t1", "fix it"), answer("t1", "Fixed."),
		user("t2", "test it"), answer("t2", "Testing."), said("t2", "quickly"), answer("t2", "Passed."),
	}
	const whole = "U old question | U[t1] fix it | A[t1] Fixed. | U[t2] test it | A[t2] Testing. | I[t2] quickly | A[t2] Passed."
	own := append(append([]UIMessage(nil), chat[:3]...), diffRow("a.go"), info("", "written"))
	own = append(own, chat[3:]...)
	running := []UIMessage{user("t1", "fix it"), answer("t1", "Look")}

	for _, tc := range []struct {
		name         string
		rows, client []UIMessage
		want         string
	}{
		// What each client older than protocol 27 sends after a turn.
		{"web: the list it was given and an answer of its own", chat, append(append([]UIMessage(nil), chat...), answer("", "Testing.\n\nPassed.")), whole},
		{"vscode: the same, its own fields over the last answer", chat,
			append(append([]UIMessage(nil), chat[:6]...), UIMessage{Role: "assistant", TurnID: "t2", Text: "Passed.", PromptCtx: 7}), whole},
		{"tui: everything redrawn, no turn_id, its notices and commands between", chat,
			[]UIMessage{
				info("", "the project is not trusted"), user("", "old question"),
				user("", "fix it"), answer("", "Fixed."), diffRow("a.go"),
				user("", "/skill review"), answer("", "Reviewed."), info("", "skill done"),
				user("", "test it"), answer("", "Testing. Passed."), info("", "memory written"),
			},
			"S the project is not trusted | U old question | U[t1] fix it | A[t1] Fixed. | D a.go | S skill done | U[t2] test it | A[t2] Testing. | S memory written | I[t2] quickly | A[t2] Passed."},

		// The same while the turn runs and nothing or half of it is said.
		{"web, before the answer began", running[:1], []UIMessage{user("t1", "fix it"), answer("", "Fixed.")}, "U[t1] fix it"},
		{"web, in the middle of the answer", running, []UIMessage{user("t1", "fix it"), answer("t1", "Loo"), answer("", "Look")}, "U[t1] fix it | A[t1] Look"},
		{"tui, before the answer began", running[:1], []UIMessage{user("", "fix it"), answer("", "Fix"), info("", "note")}, "U[t1] fix it | S note"},

		// The same from a client that has not heard the chat was rewound.
		{"web, after a rewind", chat[:3], append(append([]UIMessage(nil), chat...), answer("", "Passed.")), "U old question | U[t1] fix it | A[t1] Fixed."},
		{"tui, after a rewind", chat[:3], withoutIDs(chat), "U old question | U[t1] fix it | A[t1] Fixed."},
		{"tui, after a rewind to the first message", nil, withoutIDs(chat), ""},

		{"an answer the older core never had is taken, once", chat[:1], []UIMessage{user("", "old question"), answer("", "old answer"), answer("", "and more")},
			"U old question | A old answer | A and more"},
		{"and sent again it is the same answer", []UIMessage{user("", "old question"), answer("", "old answer")},
			[]UIMessage{user("", "old question"), answer("", "old answer"), info("", "x")}, "U old question | A old answer | S x"},
		{"an answer without a question is not", chat[:1], []UIMessage{answer("", "hello")}, "U old question"},

		// A client's own rows.
		{"they are the ones the client has now", own, append(append([]UIMessage(nil), chat[:3]...), info("", "new")),
			"U old question | U[t1] fix it | A[t1] Fixed. | S new | U[t2] test it | A[t2] Testing. | I[t2] quickly | A[t2] Passed."},
		{"an empty list has none", own, []UIMessage{}, whole},
		{"the core's own line comes back without its turn_id", []UIMessage{user("t1", "go"), info("t1", "resumed"), answer("t1", "Done.")},
			[]UIMessage{user("", "go"), info("", "resumed"), answer("", "Done."), info("", "note")}, "U[t1] go | S[t1] resumed | A[t1] Done. | S note"},
		{"a message said twice is two messages", []UIMessage{user("t1", "go on"), answer("t1", "1"), user("t2", "go on"), answer("t2", "2")},
			[]UIMessage{user("", "go on"), answer("", "1"), info("", "a"), user("", "go on"), answer("", "2"), info("", "b")},
			"U[t1] go on | A[t1] 1 | S a | U[t2] go on | A[t2] 2 | S b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := brief(tc.rows)
			if got := brief(MergeClientRows(tc.rows, tc.client)); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
			if brief(tc.rows) != before {
				t.Error("the chat's own list was changed")
			}
		})
	}
}

func TestMergeClientRows_ViewOnly(t *testing.T) {
	call := func(open bool, result string) []UIToolBlock {
		return []UIToolBlock{{ID: "c1", Name: "read", Status: "completed", Result: result, Expanded: open}}
	}
	row := func(turn string, open bool, result string) UIMessage {
		return UIMessage{Role: "assistant", TurnID: turn, Text: "x", ToolsExpanded: open, ToolBlocks: call(open, result),
			Segments: []UISegment{{Kind: "tools", Tools: call(open, result)}, {Kind: "text", Text: "x"}}}
	}
	chat := []UIMessage{user("t1", "go"), row("t1", false, "real")}
	was, _ := json.Marshal(chat)
	got := MergeClientRows(chat, []UIMessage{user("t1", "go"), row("", true, "the client's idea of it")})
	a := got[1]
	if !a.ToolsExpanded || !a.ToolBlocks[0].Expanded || !a.Segments[0].Tools[0].Expanded {
		t.Errorf("what the person unfolded was lost: %+v", a)
	}
	if a.ToolBlocks[0].Result != "real" || a.Segments[0].Tools[0].Result != "real" {
		t.Errorf("the client rewrote a result: %+v", a)
	}
	if now, _ := json.Marshal(chat); string(now) != string(was) {
		t.Error("the rows handed in were changed: another reader may hold them")
	}
}
