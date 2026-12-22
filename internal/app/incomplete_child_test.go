package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

func say(text, path string) func(context.Context, llm.CompleteRequest) (*llm.CompleteResponse, error) {
	return func(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
		resp, err := writeCall(path, text)(ctx, req)
		resp.Message.Content = text
		return resp, err
	}
}

// A skill, a workflow stage or a pipeline stage that ran out of steps halfway
// was reported as finished, with its half committed: the agent's run ends
// without an error then, and nothing read why it had ended.
func TestRunChild_AChildStoppedAtTheStepLimitIsNotASuccess(t *testing.T) {
	tr, v := newChildRunner(t)
	client := &childScript{steps: []func(context.Context, llm.CompleteRequest) (*llm.CompleteResponse, error){
		say("one of two", "a.txt"), say("still working on it", "b.txt"),
	}}
	opts := writerOptions(t)
	opts.MaxSteps = 2
	var done []wire.AgentEvent
	ctx := context.Background()
	out, err := RunChild(ctx, ChildRun{Client: client, Validator: v, Tools: tr, Options: opts, Goal: "write two files", Kind: "skill:writer",
		Events: ChildEvents{Notify: func(ev wire.AgentEvent) {
			if ev.Type == wire.EventChildDone {
				done = append(done, ev)
			}
		}}})
	var incomplete *IncompleteError
	if !errors.As(err, &incomplete) {
		t.Fatalf("err = %v, want an IncompleteError", err)
	}
	for _, want := range []string{"step limit after 2 steps", "may be unfinished", "a.txt, b.txt", "discarded"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %q, want it to say %q", err, want)
		}
	}
	if out == nil || !out.Incomplete || out.Reason == "" || out.Committed != nil {
		t.Errorf("outcome = %+v", out)
	}
	if got := tr.StagedFileContent(ctx); len(got) != 0 {
		t.Errorf("a stopped child's half reached its caller: %v", got)
	}
	if len(done) != 1 || done[0].Status != "incomplete" || !strings.Contains(done[0].Error, "step limit") {
		t.Errorf("child_done = %+v", done)
	}
}

// The task runner owns the layer and decides itself: it gets the outcome, with
// what stopped the child, and no error.
func TestRunChild_AnIncompleteChildIsItsLayersOwnersToJudge(t *testing.T) {
	tr, v := newChildRunner(t)
	client := &childScript{steps: []func(context.Context, llm.CompleteRequest) (*llm.CompleteResponse, error){
		writeCall("a.txt", "a\\n"),
	}}
	opts := writerOptions(t)
	opts.MaxSteps = 1
	out, err := RunChild(context.Background(), ChildRun{Client: client, Validator: v, Tools: tr, Options: opts, Goal: "write", CallerOwnsLayer: true})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Incomplete || !strings.Contains(out.Reason, "step limit") {
		t.Fatalf("outcome = %+v", out)
	}
}
