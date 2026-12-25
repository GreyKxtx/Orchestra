package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/llm"
)

// A top-level agent used to be able to finish while its children were still
// working: relayed workers and task_spawn children kept staging edits after
// the final had flushed whatever half-done state existed at that moment, and
// what they staged later was lost with the turn. The final now waits for the
// turn's tasks — first by asking the model to collect them, then, if it tries
// to finish again, by collecting them itself.

// unfinishedTasks lists this turn's tasks that have no result yet. Only the
// top-level agent asks: it owns every task of the turn, the workers a Lead's
// batch relayed to it included.
func (a *Agent) unfinishedTasks() []TaskBoardEntry {
	if a == nil || a.opts.IsChild || a.opts.SubtaskRunner == nil {
		return nil
	}
	ar, ok := a.opts.SubtaskRunner.(AgencyRunner)
	if !ok {
		return nil
	}
	var out []TaskBoardEntry
	for _, e := range ar.Board() {
		if !e.Finished {
			out = append(out, e)
		}
	}
	return out
}

// stopRunningTasks ends the tasks still at work when the turn stops without a
// final — at the step limit or on the circuit breaker — and names them. The
// final waits for them; here there is no step left to use their results, and
// left alone they would go on editing after the turn, until its launch closed
// under them with nobody told (ORC-2).
func (a *Agent) stopRunningTasks(ctx context.Context) []string {
	if a == nil || a.opts.SubtaskRunner == nil {
		return nil
	}
	s, ok := a.opts.SubtaskRunner.(SubtaskStopper)
	if !ok {
		return nil
	}
	var out []string
	for _, e := range s.StopRunning(ctx) {
		out = append(out, fmt.Sprintf("%s (%s, %s): %s", e.TaskID, e.Agent, e.Status, e.Goal))
	}
	return out
}

// cancelledTasksNote tells the model of the next turn what did not happen.
func cancelledTasksNote(cancelled []string) string {
	return "The turn was stopped while these tasks were still running. They were cancelled, and the edits they had not finished were dropped:\n- " +
		strings.Join(cancelled, "\n- ")
}

// finalWithRunningTasks handles a final that arrived while tasks run. It
// returns the message to append and true when the final must wait.
func (a *Agent) finalWithRunningTasks(ctx context.Context) (llm.Message, bool) {
	pending := a.unfinishedTasks()
	if len(pending) == 0 {
		return llm.Message{}, false
	}
	a.finalsWhileTasksRun++
	ids := make([]string, 0, len(pending))
	var list strings.Builder
	for _, e := range pending {
		ids = append(ids, e.TaskID)
		fmt.Fprintf(&list, "- %s (%s, %s): %s\n", e.TaskID, e.Agent, e.Status, e.Goal)
	}
	if a.finalsWhileTasksRun == 1 {
		return llm.Message{Role: llm.RoleUser, Content: fmt.Sprintf(
			"Not final yet: %d task(s) of this turn are still running, and finishing now would drop their work.\n%s"+
				"Collect them with task_wait{task_ids:[...]} and use their results, or task_cancel the ones you no longer need; then finish.",
			len(pending), list.String())}, true
	}
	// What still runs after this wait is cancelled, so a task whose question is
	// before the person is not hurried.
	out, err := a.handleTaskWaitMany(permission.WithPatience(ctx), ids, a.childTimeoutMS())
	body := a.takeIn(untrustedSource("task_wait", out), string(out))
	if err != nil {
		body = "error: " + err.Error()
	}
	// task_wait no longer cancels what outlives its timeout, so the final
	// does it: the turn is ending, and a task left running would keep
	// editing after it.
	var cancelled []string
	for _, e := range a.unfinishedTasks() {
		if a.opts.SubtaskRunner.Cancel(ctx, e.TaskID) == nil {
			cancelled = append(cancelled, e.TaskID)
		}
	}
	if len(cancelled) > 0 {
		body += fmt.Sprintf("\nStill running after the wait, and cancelled: %s.", strings.Join(cancelled, ", "))
	}
	return llm.Message{Role: llm.RoleUser, Content: fmt.Sprintf(
		"You tried to finish while these tasks ran:\n%sThe runtime waited for them; their results follow. Take them into account, then finish.\n%s",
		list.String(), body)}, true
}
