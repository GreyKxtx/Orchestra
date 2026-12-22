package tui

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/uimodel"
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
	"github.com/orchestra/orchestra/ui/tui/state"
)

// turnFixture is internal/uimodel/testdata/turns.json: what a turn sends and
// the rows the core keeps of it.
type turnFixture struct {
	TurnID    string    `json:"turn_id"`
	Mode      string    `json:"mode"`
	Model     string    `json:"model"`
	StartedAt time.Time `json:"started_at"`
	Cases     []struct {
		Name   string `json:"name"`
		Events []struct {
			AtMS   int             `json:"at_ms"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		} `json:"events"`
		Finish struct {
			AtMS      int    `json:"at_ms"`
			Error     string `json:"error"`
			Cancelled bool   `json:"cancelled"`
		} `json:"finish"`
		Rows []sessionfile.UIMessage `json:"rows"`
	} `json:"cases"`
}

// The chat a turn is watched in and the one it is read back in are one chat.
func TestTurnFixture_LiveAndFromHistory(t *testing.T) {
	data, err := os.ReadFile("../../internal/uimodel/testdata/turns.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx turnFixture
	if err := json.Unmarshal(data, &fx); err != nil {
		t.Fatal(err)
	}
	if len(fx.Cases) == 0 {
		t.Fatal("no cases in the fixture")
	}
	for _, c := range fx.Cases {
		t.Run(c.Name, func(t *testing.T) {
			live, f := testCoreApp(t)
			live.coreSessionID, live.currentSessionID = "s1", "s1"
			live.cfg.Mode, live.cfg.Model = fx.Mode, fx.Model
			clock := fx.StartedAt
			live.now = func() time.Time { return clock }
			execCmdTree(live.submitUserMessage("question"))
			live.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventTurnStarted, SessionID: "s1", TurnID: fx.TurnID})
			for _, n := range c.Events {
				ev, ok := rpcclient.DecodeNotification(n.Method, n.Params)
				if !ok {
					t.Fatalf("not decoded: %s %s", n.Method, n.Params)
				}
				clock = fx.StartedAt.Add(time.Duration(n.AtMS) * time.Millisecond)
				live.handleRPCEvent(ev)
			}
			clock = fx.StartedAt.Add(time.Duration(c.Finish.AtMS) * time.Millisecond)
			switch {
			case c.Finish.Cancelled:
				live.turnCancelled = true
				live.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventError, Err: "context canceled"})
			case c.Finish.Error != "":
				live.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventError, Err: c.Finish.Error})
			}
			execCmdTree(live.handleRPCEvent(rpcclient.Event{Kind: rpcclient.EventAgentRunCompleted}))

			var answer []state.Message
			for _, m := range live.session.Messages {
				if m.TurnID == fx.TurnID && m.Role != state.RoleUser {
					answer = append(answer, m)
				}
			}
			got, want := rowsJSON(t, uimodel.ToSessionfile(answer)), rowsJSON(t, c.Rows)
			if got != want {
				t.Fatalf("the turn as it was watched:\n%s\nas the core keeps it:\n%s", got, want)
			}
			for _, s := range f.uiSyncs {
				for _, r := range s.Rows {
					if r.TurnID != "" && (len(r.Segments) > 0 || r.Role != string(state.RoleSystem) && r.Text != "") {
						t.Errorf("the client wrote the core's row: %+v", r)
					}
				}
			}
			if len(c.Rows) == 0 {
				return // the TUI says so with a line of its own
			}

			question := sessionfile.UIMessage{Role: "user", Text: "question", TurnID: fx.TurnID, Mode: fx.Mode, Model: fx.Model}
			back := testChromeApp(t)
			back.showChat(&rpcclient.SessionGetResult{UIMessages: append([]sessionfile.UIMessage{question}, c.Rows...)})
			// When a call began is not kept, only how long it took: read back, a
			// group of calls does not say what they took together.
			for i := range answer {
				for _, seg := range answer[i].Segments {
					for j := range seg.Tools {
						seg.Tools[j].StartedAt = time.Time{}
					}
				}
			}
			live.session.SetMessages(append(live.session.Messages[:1:1], answer...))
			if a, b := drawn(live), drawn(back); a != b {
				t.Fatalf("watched:\n%s\nread back:\n%s", a, b)
			}
		})
	}
}

// drawn is the whole conversation on one screen, without what stands beside it
// while a turn runs.
func drawn(a *App) string {
	a.chat.SetSubagents(nil)
	a.chat.SetSize(90, 200)
	a.chat.SetMessages(a.session.Messages)
	return stripANSIForTest(a.chat.View())
}

func rowsJSON(t *testing.T, rows []sessionfile.UIMessage) string {
	t.Helper()
	if len(rows) == 0 {
		return "[]"
	}
	b, err := json.MarshalIndent(rows, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
