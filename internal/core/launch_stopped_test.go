package core

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/tasks"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/protocol/schema"
	"github.com/orchestra/orchestra/protocol/wire"
)

// A task the turn's context does not reach (a worker relayed from a Lead's
// batch) ends with the turn, and by what ended the turn.
func TestAgentLaunch_ItsTasksEndAsTheTurnDid(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"stopped", fmt.Errorf("chat request: %w", context.Canceled), "context canceled"},
		{"failed", errors.New("the model went away"), tasks.ErrCauseShutdown.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, err := schema.NewValidator()
			if err != nil {
				t.Fatal(err)
			}
			tr, err := tools.NewRunner(t.TempDir(), tools.RunnerOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer tr.Close()
			ended := make(chan wire.AgentEvent, 4)
			client := &blockingLLM{entered: make(chan struct{}, 1)}
			l := &agentLaunch{TaskRunner: tasks.New(client, v, tr, tasks.ChildAgentConfig{NotifyAgentEvent: func(ev wire.AgentEvent) {
				if ev.Type == wire.EventChildDone {
					ended <- ev
				}
			}})}
			if _, err := l.TaskRunner.Spawn(context.Background(), agent.SubtaskSpawnRequest{Goal: "edit", TimeoutMS: 60_000}); err != nil {
				t.Fatal(err)
			}
			<-client.entered
			l.noteOutcome(nil, tc.err)
			l.closeTasks()
			if ev := <-ended; ev.Status != "cancelled" || ev.Error != tc.want {
				t.Errorf("status %q, error %q, want %q", ev.Status, ev.Error, tc.want)
			}
		})
	}
}
