package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/llm"
)

// deletingPipelineLLM is a pipeline whose coder deletes keep.txt; the critic
// then fails, or accepts.
type deletingPipelineLLM struct {
	coder         int
	criticAccepts bool
}

func (p *deletingPipelineLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (p *deletingPipelineLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	offered := map[string]bool{}
	for _, d := range req.Tools {
		offered[d.Function.Name] = true
	}
	switch {
	case offered["write"]:
		if p.coder++; p.coder == 1 {
			return toolCall("fs.delete", `{"path":"keep.txt"}`), nil
		}
		return finalText("deleted it"), nil
	case offered["runtime_query"]:
		return toolCall("task_result", `{"content":"look at keep.txt"}`), nil
	case p.criticAccepts:
		return toolCall("task_result", `{"content":"{\"status\":\"accept\"}"}`), nil
	}
	return nil, errors.New("the model refused")
}

// A workflow that applies writes once, at its end, and a deletion is part of
// that: one that failed after its coder's stage left the file gone.
func TestWorkflowRun_DeletesOnlyWhenItIsDone(t *testing.T) {
	for _, accepts := range []bool{false, true} {
		c := noterProject(t, &deletingPipelineLLM{criticAccepts: accepts}, nil)
		keep := filepath.Join(c.workspaceRoot, "keep.txt")
		if err := os.WriteFile(keep, []byte("mine\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := c.WorkflowRun(context.Background(), WorkflowRunParams{Name: "pipeline", Arguments: "x", Apply: true})
		if (err == nil) != accepts {
			t.Fatalf("setup: critic accepts=%v, run: %v", accepts, err)
		}
		if _, err := os.Stat(keep); (err == nil) == accepts {
			t.Errorf("critic accepts=%v: keep.txt there=%v", accepts, err == nil)
		}
	}
}
