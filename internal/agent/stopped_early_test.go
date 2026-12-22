package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/schema"
)

func previewRunner(t *testing.T, files map[string]string) (*tools.Runner, *schema.Validator) {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := tools.NewRunner(root, tools.RunnerOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tr.Close() })
	return tr, v
}

// The breaker said "the changes it already made are kept" and in a preview
// returned a result without them: the session took "no pending changes" from
// it, and there was nothing left to apply.
func TestBreaker_APreviewReturnsWhatItStaged(t *testing.T) {
	tr, v := previewRunner(t, map[string]string{
		"host.go": "package main\n\nfunc Host() string {\n\treturn \"localhost\"\n}\n",
	})
	ag, err := New(&stuckAfterWorkLLM{}, v, tr, Options{MaxSteps: 12})
	if err != nil {
		t.Fatal(err)
	}
	_, res, err := ag.Run(context.Background(), nil, "change Host to api.example.com")
	if err != nil || res == nil {
		t.Fatalf("res=%v err=%v", res, err)
	}
	if res.StopReason != "blocked" {
		t.Fatalf("StopReason = %q", res.StopReason)
	}
	if len(res.Ops) != 1 || res.ApplyResponse == nil {
		t.Fatalf("the staged edit is not in the result: ops=%d response=%v", len(res.Ops), res.ApplyResponse)
	}
	why, stopped := res.Incomplete()
	if !stopped || !strings.Contains(why, "circuit breaker") || !strings.Contains(why, "failing tool calls") {
		t.Fatalf("Incomplete() = %q, %v: want what stopped it", why, stopped)
	}
}

func TestResult_Incomplete(t *testing.T) {
	for _, tc := range []struct {
		res  *Result
		want string
	}{
		{nil, ""},
		{&Result{StopReason: "completed"}, ""},
		{&Result{StopReason: "partial"}, ""},
		{&Result{Steps: 7, StopReason: "max_steps", MaxStepsExceeded: true}, "stopped at the step limit after 7 steps"},
		{&Result{Steps: 3, StopReason: "blocked", StopDetail: "why"}, "stopped by the circuit breaker after 3 steps: why"},
	} {
		got, stopped := tc.res.Incomplete()
		if got != tc.want || stopped != (tc.want != "") {
			t.Errorf("%+v: %q, %v", tc.res, got, stopped)
		}
	}
}

// liveTasks is a task runner with children still at work when the turn stops.
type liveTasks struct {
	SubtaskRunner
	stopped bool
	onStop  func()
}

func (l *liveTasks) StopRunning(context.Context) []TaskBoardEntry {
	if l.stopped {
		return nil
	}
	l.stopped = true
	if l.onStop != nil {
		l.onStop()
	}
	return []TaskBoardEntry{{TaskID: "task_7", Agent: "engineering/api", Status: "running", Goal: "write the handler"}}
}

// A turn that ran out of steps left its children running and said nothing of
// them: their edits were dropped with the turn, and the next one believed they
// had been made (ORC-2).
func TestRun_MaxStepsStopsTheTasksStillRunning(t *testing.T) {
	tr, v := previewRunner(t, nil)
	live := &liveTasks{}
	client := &recordingLLM{steps: []string{
		`{"type":"tool_call","tool":{"name":"write","input":{"path":"a.txt","content":"a\n"}}}`,
		`{"type":"tool_call","tool":{"name":"write","input":{"path":"b.txt","content":"b\n"}}}`,
	}}
	ag, err := New(client, v, tr, Options{MaxSteps: 2, SubtaskRunner: live})
	if err != nil {
		t.Fatal(err)
	}
	// What a child commits on its way out is in the result: the tasks stop
	// before the staged edits are taken.
	live.onStop = func() {
		_, _ = tr.FSWrite(context.Background(), tools.FSWriteRequest{Path: "late.txt", Content: "late\n"})
	}
	hist, res, err := ag.Run(context.Background(), nil, "write files")
	if err != nil || res == nil {
		t.Fatalf("res=%v err=%v", res, err)
	}
	if !live.stopped {
		t.Fatal("the tasks were left running")
	}
	if len(res.CancelledTasks) != 1 || !strings.Contains(res.CancelledTasks[0], "task_7") || !strings.Contains(res.CancelledTasks[0], "write the handler") {
		t.Fatalf("CancelledTasks = %v", res.CancelledTasks)
	}
	last := hist[len(hist)-1]
	if last.Role != llm.RoleUser || !strings.Contains(last.Content, "task_7") || !strings.Contains(last.Content, "cancelled") {
		t.Fatalf("the next turn is not told: %+v", last)
	}
	if len(res.Ops) != 3 {
		t.Fatalf("ops = %d, want the two edits and the late one", len(res.Ops))
	}
}

// The same when the breaker ends a turn that changed nothing: the error is the
// whole answer, so it names them and stays the error it was.
func TestBreaker_TheErrorNamesTheTasksItStopped(t *testing.T) {
	tr, v := previewRunner(t, nil)
	live := &liveTasks{}
	ag, err := New(&loopingReadLLM{}, v, tr, Options{MaxSteps: 12, SubtaskRunner: live})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = ag.Run(context.Background(), nil, "loop")
	if err == nil || !live.stopped {
		t.Fatalf("err=%v stopped=%v", err, live.stopped)
	}
	if !strings.Contains(err.Error(), "task_7") {
		t.Fatalf("err = %v, want the cancelled task named", err)
	}
	var pe *protocol.Error
	if !errors.As(err, &pe) {
		t.Fatalf("err = %T, the breaker's own error is lost", err)
	}
	if _, ok := protocol.AsError(err); !ok {
		t.Fatalf("err = %T: the RPC layer no longer sees its code", err)
	}
}
