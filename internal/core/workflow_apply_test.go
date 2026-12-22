package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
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
