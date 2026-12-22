package tasks

import (
	"context"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
)

// A turn that switches modes gets a runner for the new mode, and it is the
// same turn: the tasks started before the switch are there to wait for, the
// notes reach the root once, and ending the turn ends them all.
func TestInMode_TheTurnKeepsItsTasksAndTakesTheNewSettings(t *testing.T) {
	r := newTestTaskRunner(t)
	id, err := r.Spawn(context.Background(), agent.SubtaskSpawnRequest{Goal: "look around", SubagentType: "explore"})
	if err != nil {
		t.Fatal(err)
	}
	child := r.child
	child.Agency.Enabled = true
	next := r.InMode(&mockTaskResultLLM{result: "from the planner"}, child)

	if r.AgencyInfo().Enabled || !next.AgencyInfo().Enabled {
		t.Errorf("agency: before %v, after %v", r.AgencyInfo().Enabled, next.AgencyInfo().Enabled)
	}
	res, err := next.Wait(context.Background(), id, 30_000)
	if err != nil || res == nil || res.TaskID != id {
		t.Fatalf("a task of the turn is unknown after the switch: %+v, %v", res, err)
	}
	r.leaveForRoot(agent.InboxMessage{From: "a", Message: "note"})
	if got := next.DrainInbox(); len(got) != 1 {
		t.Errorf("notes after the switch = %+v, want the one left before it", got)
	}
	next.Close()
	if _, err := r.Spawn(context.Background(), agent.SubtaskSpawnRequest{Goal: "late", SubagentType: "explore"}); err == nil {
		t.Error("the turn is over, but its first runner still starts tasks")
	}
}
