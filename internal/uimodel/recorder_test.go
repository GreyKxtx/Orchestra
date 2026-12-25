package uimodel_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/uimodel"
	"github.com/orchestra/orchestra/protocol/wire"
)

var update = flag.Bool("update", false, "write the rows of testdata/turns.json from what the recorder makes")

// turnFixture is testdata/turns.json: what a turn sends and the rows it leaves.
type turnFixture struct {
	About     string     `json:"about"`
	TurnID    string     `json:"turn_id"`
	Mode      string     `json:"mode"`
	Model     string     `json:"model"`
	StartedAt time.Time  `json:"started_at"`
	Cases     []turnCase `json:"cases"`
}

type turnCase struct {
	Name   string      `json:"name"`
	Events []turnEvent `json:"events"`
	Finish struct {
		AtMS      int    `json:"at_ms"`
		Error     string `json:"error,omitempty"`
		Cancelled bool   `json:"cancelled,omitempty"`
	} `json:"finish"`
	Rows []sessionfile.UIMessage `json:"rows"`
}

type turnEvent struct {
	AtMS   int             `json:"at_ms"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

const fixturePath = "testdata/turns.json"

func loadFixture(t *testing.T) *turnFixture {
	t.Helper()
	data, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	var fx turnFixture
	if err := json.Unmarshal(data, &fx); err != nil {
		t.Fatal(err)
	}
	return &fx
}

func (fx *turnFixture) play(c turnCase, params func(turnEvent) any) *uimodel.TurnRecorder {
	at := func(ms int) time.Time { return fx.StartedAt.Add(time.Duration(ms) * time.Millisecond) }
	r := uimodel.NewTurnRecorder(fx.TurnID, fx.StartedAt)
	r.SetAgent(fx.Mode, fx.Model)
	for _, ev := range c.Events {
		r.Notify(at(ev.AtMS), ev.Method, params(ev))
	}
	var err error
	if c.Finish.Error != "" {
		err = errors.New(c.Finish.Error)
	}
	r.Finish(at(c.Finish.AtMS), err, c.Finish.Cancelled)
	return r
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTurnRecorder_Fixture(t *testing.T) {
	fx := loadFixture(t)
	for i := range fx.Cases {
		c := &fx.Cases[i]
		r := fx.play(*c, func(ev turnEvent) any { return ev.Params })
		rows := uimodel.ToSessionfile(r.Rows())
		if *update {
			c.Rows = append([]sessionfile.UIMessage{}, rows...)
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			if got, want := asJSON(t, rows), asJSON(t, c.Rows); got != want && len(rows)+len(c.Rows) > 0 {
				t.Errorf("rows:\n%s\nwant:\n%s", got, want)
			}
		})
	}
	if *update {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", " ")
		if err := enc.Encode(fx); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fixturePath, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// The core hands the recorder its own typed values, the TUI the JSON they
// became: a payload read on one side only would be lost on the other.
func TestTurnRecorder_TypedAndDecodedNotificationsMakeTheSameRows(t *testing.T) {
	fx := loadFixture(t)
	for _, c := range fx.Cases {
		typed := fx.play(c, func(ev turnEvent) any {
			if ev.Method == wire.NotifyExecOutputChunk {
				var v wire.ExecOutputChunk
				if err := json.Unmarshal(ev.Params, &v); err != nil {
					t.Fatal(err)
				}
				return v
			}
			var v wire.AgentEvent
			if err := json.Unmarshal(ev.Params, &v); err != nil {
				t.Fatal(err)
			}
			if v.Type == wire.EventStepUsage {
				var u wire.Usage
				if err := v.DecodeData(&u); err != nil {
					t.Fatal(err)
				}
				v.Data = u
			}
			return v
		})
		plain := fx.play(c, func(ev turnEvent) any { return ev.Params })
		if !reflect.DeepEqual(typed.Rows(), plain.Rows()) {
			t.Errorf("%s: typed %+v, decoded %+v", c.Name, typed.Rows(), plain.Rows())
		}
	}
}

func TestTurnRecorder_RowsWhileTheTurnRuns(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	r := uimodel.NewTurnRecorder("t1", at)
	if rows := r.Rows(); len(rows) != 0 {
		t.Fatalf("a turn that said nothing yet has rows: %+v", rows)
	}
	r.Event(at, wire.AgentEvent{Type: wire.EventToolCallStart, Step: 1, ToolCallID: "c1", ToolCallName: "bash"})
	r.ExecOutput(at, wire.ExecOutputChunk{Step: 1, Chunk: "half"})
	before := r.Rows()
	if len(before) != 1 || !before[0].Streaming || before[0].ToolBlocks[0].Status != uimodel.ToolBlockRunning || before[0].ToolBlocks[0].Result != "half" {
		t.Fatalf("running row = %+v", before)
	}
	r.Event(at.Add(time.Second), wire.AgentEvent{Type: wire.EventToolCallCompleted, Step: 1, ToolCallID: "c1", ToolCallName: "bash", Content: "whole", DurationMS: new(int64(400))})
	if before[0].Segments[0].Tools[0].Status != uimodel.ToolBlockRunning {
		t.Fatal("rows handed out earlier changed under their reader")
	}
	after := r.Rows()
	if tb := after[0].ToolBlocks[0]; tb.Result != "whole" || tb.Duration != 400*time.Millisecond {
		t.Fatalf("finished call = %+v, want the tool's own time", tb)
	}
}

// The wait for the person is not the call's time: without the core's figure
// there is none to tell.
func TestTurnRecorder_NoTimeOfItsOwn(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	r := uimodel.NewTurnRecorder("t1", at)
	for _, id := range []string{"answered", "stopped"} {
		r.Event(at, wire.AgentEvent{Type: wire.EventToolCallStart, Step: 1, ToolCallID: id, ToolCallName: "question"})
	}
	r.Event(at.Add(21*time.Second), wire.AgentEvent{Type: wire.EventToolCallCompleted, Step: 1, ToolCallID: "answered", ToolCallName: "question", Content: "{}"})
	r.Finish(at.Add(30*time.Second), errors.New("context canceled"), true)
	for _, tb := range r.Rows()[0].ToolBlocks {
		if tb.Duration != 0 {
			t.Errorf("%s took %v", tb.ID, tb.Duration)
		}
	}
}

func TestCallStatus_InterruptedIsNotCompleted(t *testing.T) {
	for _, result := range []string{"interrupted", "ok pkg/a\n[interrupted]"} {
		if got := uimodel.CallStatus(result); got != uimodel.ToolBlockFailed {
			t.Errorf("%q: %s", result, got)
		}
	}
}

func TestTurnRecorder_LongOutputKeepsItsTail(t *testing.T) {
	r := uimodel.NewTurnRecorder("t1", time.Time{})
	now := time.Now()
	r.Event(now, wire.AgentEvent{Type: wire.EventToolCallStart, Step: 1, ToolCallID: "c1", ToolCallName: "bash"})
	for i := 0; i < 50; i++ {
		r.ExecOutput(now, wire.ExecOutputChunk{Step: 1, Chunk: strings.Repeat("ы", 100_000)})
	}
	r.ExecOutput(now, wire.ExecOutputChunk{Step: 1, Chunk: "the end"})
	got := []rune(r.Rows()[0].ToolBlocks[0].Result)
	if len(got) > 32_001 || !strings.HasSuffix(string(got), "the end") || got[0] != '…' {
		t.Fatalf("kept %d runes, starts %q", len(got), string(got[:3]))
	}
}

// Nothing said after the end belongs to the answer.
func TestTurnRecorder_FinishIsTheEnd(t *testing.T) {
	r := uimodel.NewTurnRecorder("t1", time.Time{})
	now := time.Now()
	r.Event(now, wire.AgentEvent{Type: wire.EventMessageDelta, Content: "Hi"})
	r.Finish(now, nil, false)
	r.Event(now, wire.AgentEvent{Type: wire.EventMessageDelta, Content: " there"})
	r.Finish(now, errors.New("late"), false)
	if rows := r.Rows(); len(rows) != 1 || rows[0].Text != "Hi" || rows[0].Streaming || len(rows[0].Notices) != 0 {
		t.Fatalf("rows = %+v", rows)
	}
}

// Two commands of one step print at once, and each chunk names its call.
func TestTurnRecorder_OutputGoesToTheCallItNames(t *testing.T) {
	now := time.Now()
	r := uimodel.NewTurnRecorder("t", now)
	for _, id := range []string{"c1", "c2"} {
		r.Event(now, wire.AgentEvent{Type: wire.EventToolCallStart, ToolCallID: id, ToolCallName: "bash"})
	}
	r.ExecOutput(now, wire.ExecOutputChunk{ToolCallID: "c1", Chunk: "one"})
	r.ExecOutput(now, wire.ExecOutputChunk{ToolCallID: "c2", Chunk: "two"})
	// A core before the field says the step only.
	r.ExecOutput(now, wire.ExecOutputChunk{Chunk: "!"})
	tools := r.Rows()[0].Segments[0].Tools
	if tools[0].Result != "one" || tools[1].Result != "two!" {
		t.Fatalf("results %q and %q", tools[0].Result, tools[1].Result)
	}
}

func TestTurnRecorder_KeepsACallsAttachments(t *testing.T) {
	now := time.Now()
	r := uimodel.NewTurnRecorder("t", now)
	r.Event(now, wire.AgentEvent{Type: wire.EventToolCallCompleted, ToolCallID: "s", ToolCallName: "browser.screenshot",
		Content: "{}", Attachments: []wire.EventAttachment{{Path: "p.png", MIME: "image/png"}}})
	back := uimodel.FromSessionfile(uimodel.ToSessionfile(r.Rows()))
	got := back[0].Segments[0].Tools[0].Attachments
	if len(got) != 1 || got[0] != (uimodel.ToolAttachment{Path: "p.png", MIME: "image/png"}) {
		t.Fatalf("attachments %+v", got)
	}
}
