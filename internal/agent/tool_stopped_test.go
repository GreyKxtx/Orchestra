package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

// askedThenStopped is a person who presses Stop instead of an answer.
type askedThenStopped struct{ stop context.CancelFunc }

func (p askedThenStopped) Ask(ctx context.Context, _ []tools.QuestionItem) ([]string, error) {
	p.stop()
	<-ctx.Done()
	return nil, ctx.Err()
}

// A call that the turn's stop cut short did not fail: its event says so in the
// word a chat keeps for it.
func TestToolEvent_AQuestionOfAStoppedTurnIsInterrupted(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	_, tr := projectWith(t, nil)
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	log := &eventLog{}
	ag, err := New(&stepsLLM{steps: [][]llm.ToolCall{step(toolCall("q", "question", `{"questions":[{"question":"Which?"}]}`))}}, v, tr,
		Options{Mode: ModeBuild, QuestionAsker: askedThenStopped{stop}, OnEvent: log.add, MaxSteps: 3})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ag.Run(ctx, nil, "work"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run: %v", err)
	}
	if got := log.one(t, llm.StreamEventToolCallCompleted, "q").Stream.Content; got != "interrupted" {
		t.Fatalf("the question ended with %q", got)
	}
}

func TestReportCallEnd_StoppedOrFailed(t *testing.T) {
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	late, done := context.WithTimeout(context.Background(), 0)
	defer done()
	killed, _ := json.Marshal(map[string]any{"exit_code": 1, "stdout": "ok pkg/a\n", "stderr": "", "duration_ms": 5})
	for _, tc := range []struct {
		name, tool string
		ctx        context.Context
		out        string
		err        error
		want       string
	}{
		{"any tool's error", "webfetch", stopped, "", errors.New("get: context canceled"), "interrupted"},
		{"what a command had printed stays", "bash", stopped, string(killed), nil, "ok pkg/a\n[interrupted]"},
		{"a silent command", "bash", stopped, `{"exit_code":-1,"stdout":"","stderr":""}`, nil, "interrupted"},
		{"a task that tells of it in its result", "task", stopped, `{"description":"x","error":"context canceled"}`, nil, "interrupted"},
		{"a wait for several tasks", "task_wait", stopped, `{"results":[{"task_id":"1","status":"done","result":"x"},{"task_id":"2","status":"cancelled","error":"context canceled"}]}`, nil, "interrupted"},
		{"a wait that had ended", "task_wait", stopped, `{"results":[{"task_id":"1","status":"done"}]}`, nil, `{"results":[{"task_id":"1","status":"done"}]}`},
		{"a call that had ended", "read", stopped, `{"content":"x"}`, nil, `{"content":"x"}`},
		{"a command that had ended", "bash", stopped, `{"exit_code":0,"stdout":"x","stderr":""}`, nil, `{"exit_code":0,"stdout":"x","stderr":""}`},
		{"nobody stopped it", "webfetch", context.Background(), "", errors.New("context canceled"), "error: context canceled"},
		{"out of time is a failure", "webfetch", late, "", errors.New("too slow"), "error: too slow"},
	} {
		var got string
		a := &Agent{opts: Options{OnEvent: func(ev AgentEvent) { got = ev.Stream.Content }}}
		a.reportCallEnd(&callReport{name: tc.tool, ctx: tc.ctx}, []byte(tc.out), tc.err)
		if got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
