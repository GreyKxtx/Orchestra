package tasks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/plan"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

// oneWriteLLM writes one file and keeps the answer.
type oneWriteLLM struct{ answer string }

func (l *oneWriteLLM) Plan(context.Context, string) (string, error) { return "{}", nil }

func (l *oneWriteLLM) Complete(_ context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	for _, m := range req.Messages {
		if m.Role == llm.RoleTool {
			l.answer = m.Content
			return mkToolCall("r", "task_result", `{"content":"done"}`), nil
		}
	}
	return mkToolCall("w", "write", `{"path":"tasks/ORC-1.md","content":"x"}`), nil
}

// A task meets the refusal its caller meets, by the list of the runner they
// share.
func TestRecordsGate_ChildrenAndSkills(t *testing.T) {
	v, err := schema.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	tr, err := tools.NewRunner(t.TempDir(), tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	tr.SetRecords(plan.BuiltinRecords().With([]plan.Record{{Path: "tasks", Dir: true, Route: "ROUTE-OF-A-TASK"}}, nil))
	model := &oneWriteLLM{}
	r := New(model, v, tr, ChildAgentConfig{})
	t.Cleanup(func() {
		r.Close()
		_ = tr.Close()
	})
	id, err := r.Spawn(context.Background(), agent.SubtaskSpawnRequest{Goal: "write a task", SubagentType: "general"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Wait(context.Background(), id, 30000); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(model.answer, "ROUTE-OF-A-TASK") {
		t.Errorf("the write answered %q", model.answer)
	}
	if _, err := os.Stat(filepath.Join(tr.WorkspaceRoot(), "tasks")); err == nil {
		t.Error("the task wrote the record")
	}
}
