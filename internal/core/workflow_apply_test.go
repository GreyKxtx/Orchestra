package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/orchestra/orchestra/llm"
)

// workflow.run with apply writes what its stages did. It used to answer that
// every stage advanced and leave the edits in the turn's staging, which went
// with the call: no stage applies, and nobody applied the turn.
func TestWorkflowRun_ApplyWritesWhatTheStagesDid(t *testing.T) {
	c := noterProject(t, &noteTakerLLM{}, nil)
	note := filepath.Join(c.workspaceRoot, "note.txt")

	if _, err := c.WorkflowRun(context.Background(), WorkflowRunParams{Name: "note", Arguments: "take a note"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(note); !os.IsNotExist(err) {
		t.Fatalf("a run without apply wrote note.txt (%v)", err)
	}

	c = noterProject(t, &noteTakerLLM{}, nil)
	note = filepath.Join(c.workspaceRoot, "note.txt")
	if _, err := c.WorkflowRun(context.Background(), WorkflowRunParams{Name: "note", Arguments: "take a note", Apply: true}); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(note); err != nil || string(body) != "noted\n" {
		t.Fatalf("apply: note.txt = %q, %v", body, err)
	}
}

// A workflow that fails leaves the project as it was.
func TestWorkflowRun_AFailedRunWritesNothing(t *testing.T) {
	c := noterProject(t, &noteTakerLLM{fail: errors.New("the model refused")}, nil)
	if _, err := c.WorkflowRun(context.Background(), WorkflowRunParams{Name: "note", Arguments: "take a note", Apply: true}); err == nil {
		t.Fatal("a workflow whose stage failed succeeded")
	}
	if _, err := os.Stat(filepath.Join(c.workspaceRoot, "note.txt")); !os.IsNotExist(err) {
		t.Fatalf("a failed workflow wrote note.txt (%v)", err)
	}
}

// pipelineStagesLLM plays the built-in pipeline over RPC: the coder writes
// note.txt with its tools, the critic accepts, and note.txt is looked for on
// disk while the critic reads.
type pipelineStagesLLM struct {
	noteTakerLLM
	note  string
	early bool
	// users, when set, is what the user saves as note.txt while the critic
	// reads.
	users string
}

func (p *pipelineStagesLLM) Complete(ctx context.Context, req llm.CompleteRequest) (*llm.CompleteResponse, error) {
	offered := map[string]bool{}
	for _, d := range req.Tools {
		offered[d.Function.Name] = true
	}
	switch {
	case offered["write"]:
		return p.noteTakerLLM.Complete(ctx, req)
	case offered["runtime_query"]:
		return toolCall("task_result", `{"content":"note.txt is missing"}`), nil
	}
	if _, err := os.Stat(p.note); err == nil {
		p.early = true
	}
	if p.users != "" {
		if err := os.WriteFile(p.note, []byte(p.users), 0o600); err != nil {
			return nil, err
		}
	}
	return toolCall("task_result", `{"content":"{\"status\":\"accept\",\"reason\":\"fine\"}"}`), nil
}

// The built-in pipeline runs over RPC like any workflow, and writes once the
// critic is done.
func TestWorkflowRun_TheBuiltInPipeline(t *testing.T) {
	client := &pipelineStagesLLM{}
	c := noterProject(t, client, nil)
	client.note = filepath.Join(c.workspaceRoot, "note.txt")
	res, err := c.WorkflowRun(context.Background(), WorkflowRunParams{Name: "pipeline", Arguments: "take a note", Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Stages) != 3 || res.FinalStage != "critic" || res.Outputs["critic"] != "fine" || res.Stages[2].Marker != "## ACCEPTED" {
		t.Errorf("result = %+v", res)
	}
	if client.early {
		t.Error("note.txt was on disk before the critic had read it")
	}
	if body, err := os.ReadFile(client.note); err != nil || string(body) != "noted\n" {
		t.Errorf("note.txt = %q, %v", body, err)
	}
}

// The write at the end is refused when the user has saved the same file since
// the stage did its work.
func TestWorkflowRun_ApplyKeepsWhatTheUserSavedMeanwhile(t *testing.T) {
	client := &pipelineStagesLLM{users: "the user's\n"}
	c := noterProject(t, client, nil)
	client.note = filepath.Join(c.workspaceRoot, "note.txt")
	if _, err := c.WorkflowRun(context.Background(), WorkflowRunParams{Name: "pipeline", Arguments: "take a note", Apply: true}); err == nil {
		t.Error("the run reported success")
	}
	if body, err := os.ReadFile(client.note); err != nil || string(body) != "the user's\n" {
		t.Errorf("note.txt = %q, %v", body, err)
	}
}
