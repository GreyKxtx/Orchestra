package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	agenthistory "github.com/orchestra/orchestra/internal/agent/history"
	"github.com/orchestra/orchestra/internal/tools/fs"
	"github.com/orchestra/orchestra/llm"
)

// statusIncomplete is a task whose agent was stopped before it finished, by
// the step limit or the circuit breaker. Its run returns no error — the work
// it did is real — and used to end the task as "done": the spawner took a half
// for the whole, and dependents started on top of it.
const statusIncomplete = "incomplete"

// What became of a stopped task's edits.
const (
	editsNone      = "none"
	editsKept      = "kept"      // committed to the spawner's view
	editsDiscarded = "discarded" // dropped with the task's layer
	editsOnDisk    = "on_disk"   // outside a dry run they never were in a layer
)

// partialWork is a stopped task's edits, judged.
type partialWork struct {
	edits string
	files []string
	// why explains a discard.
	why string
	// report is what the worker's checks said; nil when none ran.
	report *WorkerVerifyReport
}

func (p partialWork) sentence() string {
	files := strings.Join(p.files, ", ")
	switch p.edits {
	case editsKept:
		return "Its edits so far were kept: " + files + "."
	case editsOnDisk:
		return "Its edits so far are on disk: " + files + "."
	case editsDiscarded:
		return "Its edits were discarded (" + files + "): " + p.why + "."
	}
	return "It changed no files."
}

// childIncomplete is the result of a child that was stopped before it
// finished: what it did is judged and kept or dropped, and the spawner is told
// that it is not all of the work.
func (r *TaskRunner) childIncomplete(ctx context.Context, c *childRun, hist []llm.Message, res *agent.Result, why string) *agent.SubtaskResult {
	work := r.judgePartialWork(ctx, c, hist)
	if work.edits == editsKept || work.edits == editsOnDisk {
		if c.worker() {
			recordDocDebt(r.toolRunner.WorkspaceRoot(), work.files)
		}
		r.recordEdited(c.taskID, work.files)
	}
	progress := agenthistory.FormatSubagentProgress(c.subagentType, c.req.Goal, hist, r.child.ToolDigestBytes)
	out := &agent.SubtaskResult{TaskID: c.taskID, Status: statusIncomplete, Error: why + "; the work may be unfinished"}
	if !c.worker() {
		var b strings.Builder
		fmt.Fprintf(&b, "%s; the work may be unfinished. %s", why, work.sentence())
		if len(res.CancelledTasks) > 0 {
			b.WriteString("\nTasks it had started were cancelled with it:\n- " + strings.Join(res.CancelledTasks, "\n- "))
		}
		if progress != "" {
			b.WriteString("\n\n" + progress)
		}
		out.Result = b.String()
		return out
	}
	out.Result = wrapWorkerIncomplete(why, work, res.CancelledTasks, progress)
	r.recordWorkerToDeptScratchpad(c.workOrder, out.Result, statusIncomplete, why)
	if hint := recordWorkerLesson(r.toolRunner.WorkspaceRoot(), c.workOrder, hist, why, statusIncomplete); hint != "" {
		out.Result = annotateLessonPromoteSuggestion(out.Result, hint)
	}
	return out
}

// judgePartialWork decides what becomes of a stopped task's edits. A worker's
// are held to the checks a finished one's are — the build, the tests of what
// it touched, the WorkOrder's acceptance checks — and dropped when they fail:
// a half that does not build is no help to whoever finishes the job. Everyone
// else's are kept, as a finished task's are.
func (r *TaskRunner) judgePartialWork(ctx context.Context, c *childRun, hist []llm.Message) partialWork {
	layer := fs.OverlayFrom(ctx)
	work := partialWork{edits: editsKept, files: layer.OwnPaths()}
	if layer == nil {
		work = partialWork{edits: editsOnDisk, files: appliedEditPaths(hist)}
	}
	if len(work.files) == 0 {
		work.edits = editsNone
		return work
	}
	discard := func(why string) partialWork {
		work.why = why
		if layer != nil { // the task's DropLayer takes them
			work.edits = editsDiscarded
		}
		return work
	}
	if c.worker() {
		if c.workOrder != nil && r.child.GuardContractRefs != nil {
			if err := r.child.GuardContractRefs(ctx, c.workOrder.ContractRefs); err != nil {
				return discard("the contract changed while it ran: " + err.Error())
			}
		}
		if r.resolvedWorkerVerifyEnabled() {
			report := VerifyWorkerOutcome(ctx, r.toolRunner, work.files, r.resolvedWorkerVerifyOptions())
			if report.Passed {
				checks := r.runAcceptanceChecksUnless(ctx, acceptanceChecksFromGoal(c.req.Goal), map[string]string{}, c.taint.current())
				report.Checks = append(report.Checks, checks...)
				_, report.Passed = acceptanceOutcome(checks)
			}
			work.report = &report
			if !report.Passed {
				return discard("they did not pass verification: " + report.Summary())
			}
		}
	}
	if err := r.commitLayer(ctx); err != nil {
		return discard(err.Error())
	}
	return work
}

// wrapWorkerIncomplete is the Lead-facing payload of a stopped worker.
func wrapWorkerIncomplete(why string, work partialWork, cancelled []string, progress string) string {
	payload := map[string]any{
		"status":  statusIncomplete,
		"reason":  why,
		"message": why + "; the work may be unfinished. " + work.sentence(),
		"edits":   work.edits,
	}
	next := "Do not count this as done. Read what was kept, then issue a WorkOrder for the rest, narrower or with a higher max_steps."
	if work.edits == editsDiscarded || work.edits == editsNone {
		next = "Do not count this as done. Re-issue the WorkOrder split into smaller ones, or with a higher max_steps."
	}
	payload["suggestion_for_lead"] = next
	if len(work.files) > 0 {
		payload["files"] = work.files
	}
	if work.report != nil {
		payload["verification"] = work.report
	}
	if len(cancelled) > 0 {
		payload["cancelled_tasks"] = cancelled
	}
	if progress != "" {
		payload["progress"] = progress
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return `{"status":"incomplete"}`
	}
	return string(b)
}

// StopRunning implements agent.SubtaskStopper for the top-level agent, which
// answers for every task of the turn.
func (r *TaskRunner) StopRunning(ctx context.Context) []agent.TaskBoardEntry {
	return r.stopRunning(ctx, "")
}

// StopRunning implements agent.SubtaskStopper for a child: its own tasks and
// what they started, not its siblings'.
func (sr *scopedRunner) StopRunning(ctx context.Context) []agent.TaskBoardEntry {
	return sr.r.stopRunning(ctx, sr.s.taskID)
}

// stopRunning cancels the unfinished tasks under owner ("" is the whole turn)
// and waits until they are gone, for childReapTimeout at most: a tool stuck in
// a syscall must not hold the turn's end. It returns them as they stood.
func (r *TaskRunner) stopRunning(ctx context.Context, owner string) []agent.TaskBoardEntry {
	var out []agent.TaskBoardEntry
	deadline := time.NewTimer(childReapTimeout)
	defer deadline.Stop()
	stopped := map[string]bool{}
	for {
		rows, entries := r.graph.unfinishedUnder(owner)
		fresh := entries[:0]
		for i, e := range entries {
			if !stopped[e.id] {
				stopped[e.id] = true
				out = append(out, rows[i])
				fresh = append(fresh, e)
			}
		}
		// A task on its way out may have started another one meanwhile: look
		// again until nothing new shows up.
		if len(fresh) == 0 {
			return out
		}
		for _, e := range fresh {
			e.cancel(ErrCauseSpawnerStopped)
		}
		for _, e := range fresh {
			select {
			case <-e.done:
			case <-ctx.Done():
				return out
			case <-deadline.C:
				fmt.Fprintf(os.Stderr, "tasks: child %s did not exit %s after cancel — abandoning\n", e.id, childReapTimeout)
				return out
			}
		}
	}
}
