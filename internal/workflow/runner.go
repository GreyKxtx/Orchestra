package workflow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/patch/patches"
)

// StageInvoker runs one stage: a skill, as a child agent (skillrun.Runner).
// The interface keeps this package free of agent and skill imports.
type StageInvoker interface {
	// InvokeStage runs the stage's skill on call.Query and returns what came
	// of it. A child stopped before it finished — by its step limit, by the
	// circuit breaker — is an error; the outcome beside the error is then
	// Incomplete and carries what the child had by that point.
	InvokeStage(ctx context.Context, call StageCall) (*StageOutcome, error)
}

// StageCall is one attempt of one stage, as the invoker is asked to run it.
type StageCall struct {
	StageID string
	// Attempt counts the stage's rounds from 1.
	Attempt int
	Skill   string
	// Query is the child's user turn: the stage's inputs, filled in.
	Query string
	// MaxSteps is the stage's own step limit; 0 leaves the project's.
	MaxSteps int
}

// StageOutcome is what one attempt of a stage came to.
type StageOutcome struct {
	// Output is the child's answer: its task_result, else its closing words.
	Output string
	// Answered: the child gave Output through task_result. Otherwise it is
	// what the child happened to close with.
	Answered bool
	Steps    int

	// Incomplete: the child was stopped before it finished, and Reason says
	// by what.
	Incomplete bool
	Reason     string

	// Patches are the patches of the child's final answer; Ops everything it
	// staged, through those and through its tools.
	Patches []patches.Patch
	Ops     []ops.AnyOp
	// Removed are the files the run has deleted so far, still on disk until it
	// applies.
	Removed []string
}

// RunOptions controls Run behaviour.
type RunOptions struct {
	// Arguments is substituted for $ARGUMENTS in every stage input.
	Arguments string
	// RuntimeEvidence is substituted for $RUNTIME_EVIDENCE: what a trace the
	// user named says happened. Empty without one.
	RuntimeEvidence string

	// OnStageStart, if non-nil, is called before each stage begins.
	// stageID identifies the stage; attempt is 1-based (for looped stages).
	OnStageStart func(stageID string, attempt int)

	// OnStageDone, if non-nil, is called after a stage produces output.
	// marker is the completion marker detected in output (may be empty when
	// no skill marker matched). nextAction is one of "advance" | "loop" |
	// "redo:<id>" | "fail" to surface routing decisions for logging. A stage
	// that goes on because its attempts ran out (on_exhausted: accept) says
	// "advance"; RunResult.Exhausted tells it apart.
	OnStageDone func(stageID string, attempt int, output, marker, nextAction string)
}

// RunResult is the aggregate outcome of a workflow.
type RunResult struct {
	// Outputs maps stage_id → final output text. Multiple parallel runs are
	// joined into a single string with `\n\n---\n\n` separators.
	Outputs map[string]string

	// Stages records the order stages actually executed in (includes redos
	// so post-mortem can reconstruct the loop trace).
	StagesExecuted []StageExecution

	// FinalStage is the last stage that ran; useful for callers that want
	// to print its output as the "main" result.
	FinalStage string

	// Exhausted names the stages that ran out of attempts before their
	// loop_until_marker appeared, in the order it happened. With
	// on_exhausted: accept the workflow went on past them all the same.
	Exhausted []string

	// FailureReason is non-empty when the workflow aborted before finishing
	// (max_attempts exhausted, unknown marker with fail action, etc.).
	FailureReason string
}

// StageExecution records one invocation of a stage.
type StageExecution struct {
	StageID  string
	Attempt  int
	Marker   string
	Action   string // advance | loop | redo:<id> | fail
	OutputKB int    // size of the output text in KB, for logging
	// Exhausted: this was the last attempt max_attempts allows, and Action is
	// what on_exhausted says.
	Exhausted bool
	// Outcome is what the attempt came to: its answer, its steps, its edits.
	Outcome *StageOutcome
}

// Run executes the workflow as a DAG: at each step every stage whose
// dependencies are satisfied runs concurrently (a "cohort"). Each stage's
// completion marker is mapped to advance / loop / redo:<id> / fail. A redo
// resets the target stage and every transitive descendant, so cohort siblings
// that already finished are also re-executed if they depend on the redo
// target.
//
// max_attempts is counted per stage across its whole lifetime, not per
// redo cycle — that means a loop_until_marker stage with max_attempts=3 can
// ask for another round, of itself or of an earlier stage, at most twice. When
// its attempts are used up the stage ends the way its on_exhausted says.
//
// ctx is checked between cohorts; long-running stage internals must honour
// ctx themselves (the invoker takes it).
func Run(ctx context.Context, w *Workflow, inv StageInvoker, markersFor func(skill string) []string, opts RunOptions) (*RunResult, error) {
	if w == nil {
		return nil, errors.New("workflow: nil workflow")
	}
	if inv == nil {
		return nil, errors.New("workflow: nil invoker")
	}
	order, err := TopoSort(w)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*Stage, len(w.Stages))
	topoIdx := make(map[string]int, len(w.Stages))
	for i := range w.Stages {
		byID[w.Stages[i].ID] = &w.Stages[i]
	}
	for i, id := range order {
		topoIdx[id] = i
	}
	descendants := buildDescendants(w)
	inputs := newStageInputs(w, opts)

	result := &RunResult{Outputs: make(map[string]string, len(w.Stages))}
	done := make(map[string]bool, len(w.Stages))
	attempts := make(map[string]int, len(w.Stages))
	last := make(map[string]*StageOutcome, len(w.Stages))

	for {
		if ctx.Err() != nil {
			result.FailureReason = "cancelled: " + ctx.Err().Error()
			return result, ctx.Err()
		}
		if len(done) == len(w.Stages) {
			return result, nil
		}

		cohort := readyCohort(w, done)
		if len(cohort) == 0 {
			// Should never happen: TopoSort would've caught a cycle. Defensive.
			result.FailureReason = "internal: no ready stages but workflow not complete"
			return result, errors.New(result.FailureReason)
		}

		// Run cohort concurrently.
		type stageResult struct {
			id      string
			attempt int
			out     *StageOutcome
			marker  string
			action  string
			spent   bool
			err     error
		}
		resultsCh := make(chan stageResult, len(cohort))
		var wg sync.WaitGroup
		for _, s := range cohort {
			s := s
			attempts[s.ID]++
			attempt := attempts[s.ID]
			query := inputs.query(s, attempt, last)
			maxAttempts := effectiveMaxAttempts(s)
			markers := markersFor(s.Skill)
			wg.Add(1)
			go func() {
				defer wg.Done()
				if opts.OnStageStart != nil {
					opts.OnStageStart(s.ID, attempt)
				}
				out, runErr := runStage(ctx, inv, s, StageCall{StageID: s.ID, Attempt: attempt, Skill: s.Skill, Query: query, MaxSteps: s.MaxSteps})
				if runErr != nil {
					resultsCh <- stageResult{id: s.ID, attempt: attempt, err: runErr}
					return
				}
				var marker string
				if s.Verdict {
					marker, out.Output = readVerdict(out)
				} else {
					marker = detectMarker(out.Output, markers, s.OnMarker, s.LoopUntilMarker)
				}
				action, spent := decideAction(s, marker, attempt, maxAttempts)
				if opts.OnStageDone != nil {
					opts.OnStageDone(s.ID, attempt, out.Output, marker, action)
				}
				resultsCh <- stageResult{id: s.ID, attempt: attempt, out: out, marker: marker, action: action, spent: spent}
			}()
		}
		// Cancel-aware wait: a non-ctx-honouring stage shouldn't be able to
		// hang the whole workflow. We still block on wg in a goroutine (we
		// can't actually force a runaway goroutine to stop) but the cohort
		// loop returns immediately on ctx.Done so the caller isn't stuck.
		// Any in-flight stages keep running orphaned until they finish or
		// crash; an inv implementation that respects ctx will unwind quickly.
		waitDone := make(chan struct{})
		go func() {
			wg.Wait()
			close(waitDone)
		}()
		select {
		case <-waitDone:
			close(resultsCh)
		case <-ctx.Done():
			// Orphaned cohort goroutines keep writing into the buffered
			// resultsCh (cap=len(cohort)) until they exit; the channel is
			// GC'd when the last writer releases it, so no leak. We don't
			// close here because closing while writers still hold the
			// channel would panic on send.
			result.FailureReason = "cancelled: " + ctx.Err().Error()
			return result, ctx.Err()
		}

		// Collect & route.
		var redoTargets []string
		for r := range resultsCh {
			if r.err != nil {
				result.FailureReason = fmt.Sprintf("stage %q attempt %d failed: %v", r.id, r.attempt, r.err)
				return result, fmt.Errorf("stage %q: %w", r.id, r.err)
			}
			result.StagesExecuted = append(result.StagesExecuted, StageExecution{
				StageID: r.id, Attempt: r.attempt, Marker: r.marker,
				Action: r.action, OutputKB: (len(r.out.Output) + 1023) / 1024, Exhausted: r.spent,
				Outcome: r.out,
			})
			if r.spent {
				result.Exhausted = append(result.Exhausted, r.id)
			}
			result.Outputs[r.id] = r.out.Output
			last[r.id] = r.out
			// FinalStage tracks the highest-topo-index stage we've completed.
			if cur, ok := topoIdx[result.FinalStage]; !ok || topoIdx[r.id] > cur {
				result.FinalStage = r.id
			}
			switch {
			case r.action == "advance":
				done[r.id] = true
			case r.action == "loop":
				// Stay not-done; it will reappear in the next cohort because
				// its deps are still satisfied. attempts[] enforces the cap.
			case r.action == "fail" && r.spent:
				result.FailureReason = fmt.Sprintf("stage %q: %q did not appear in %d attempt(s), the last one ended with %q",
					r.id, byID[r.id].LoopUntilMarker, r.attempt, r.marker)
				return result, errors.New(result.FailureReason)
			case r.action == "fail":
				result.FailureReason = fmt.Sprintf("stage %q: emitted %q (action=fail) after %d attempt(s)",
					r.id, r.marker, r.attempt)
				return result, errors.New(result.FailureReason)
			case strings.HasPrefix(r.action, "redo:"):
				redoTargets = append(redoTargets, strings.TrimPrefix(r.action, "redo:"))
				done[r.id] = true
			}
		}

		// Apply redos: reset target + transitive descendants (which includes
		// the redo emitter, so it re-runs after the target).
		for _, tgt := range redoTargets {
			if _, ok := byID[tgt]; !ok {
				result.FailureReason = fmt.Sprintf("redo target %q not in workflow", tgt)
				return result, errors.New(result.FailureReason)
			}
			delete(done, tgt)
			for _, d := range descendants[tgt] {
				delete(done, d)
			}
		}
	}
}

// readyCohort returns every stage whose dependencies are all in `done`
// and that isn't itself done. Order is deterministic by topo index.
func readyCohort(w *Workflow, done map[string]bool) []*Stage {
	out := make([]*Stage, 0, 4)
	for i := range w.Stages {
		s := &w.Stages[i]
		if done[s.ID] {
			continue
		}
		ready := true
		for _, dep := range s.DependsOn {
			if !done[dep] {
				ready = false
				break
			}
		}
		if ready {
			out = append(out, s)
		}
	}
	return out
}

// buildDescendants returns, for each stage id, the list of all stages that
// transitively depend on it (children, grandchildren, …). Used by redo to
// know which downstream cohort siblings must also be reset.
func buildDescendants(w *Workflow) map[string][]string {
	children := make(map[string][]string, len(w.Stages))
	for _, s := range w.Stages {
		for _, dep := range s.DependsOn {
			children[dep] = append(children[dep], s.ID)
		}
	}
	out := make(map[string][]string, len(w.Stages))
	for _, s := range w.Stages {
		seen := map[string]bool{}
		var walk func(id string)
		walk = func(id string) {
			for _, c := range children[id] {
				if seen[c] {
					continue
				}
				seen[c] = true
				walk(c)
			}
		}
		walk(s.ID)
		desc := make([]string, 0, len(seen))
		for c := range seen {
			desc = append(desc, c)
		}
		out[s.ID] = desc
	}
	return out
}

func effectiveMaxAttempts(s *Stage) int {
	m := s.MaxAttempts
	if m == 0 && s.LoopUntilMarker != "" {
		m = 3
	}
	if m == 0 {
		m = 1
	}
	return m
}

// decideAction says what follows an attempt of s: "advance", "loop",
// "redo:<id>" or "fail". spent marks an attempt that asked for another round
// and was the last one: the action is then what the stage's on_exhausted says.
//
// A redo is another round like a loop. It used to be decided before the
// attempts were looked at, so a checker that never accepted sent its planner
// back for ever.
func decideAction(s *Stage, marker string, attempt, maxAttempts int) (action string, spent bool) {
	if s.LoopUntilMarker == "" || marker == s.LoopUntilMarker {
		return "advance", false
	}
	again := "loop"
	if act, ok := s.OnMarker[marker]; ok {
		again = act
	}
	if again == "fail" || attempt < maxAttempts {
		return again, false
	}
	if s.OnExhausted == OnExhaustedAccept {
		return "advance", true
	}
	return "fail", true
}

// runStage executes the stage, honouring Parallel > 1 by fanning out.
func runStage(ctx context.Context, inv StageInvoker, s *Stage, call StageCall) (*StageOutcome, error) {
	if s.Parallel <= 1 {
		out, err := runWorker(ctx, inv, call)
		if err == nil && !s.Verdict {
			// Nothing said is a verdict of its own.
			out.saySomething(call.Skill)
		}
		return out, err
	}
	outs := make([]*StageOutcome, s.Parallel)
	errs := make([]error, s.Parallel)
	var wg sync.WaitGroup
	for i := range outs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			outs[i], errs[i] = runWorker(ctx, inv, call)
		}()
	}
	wg.Wait()
	all := &StageOutcome{}
	parts := make([]string, len(outs))
	for i, out := range outs {
		if errs[i] != nil {
			return nil, fmt.Errorf("parallel worker %d: %w", i, errs[i])
		}
		out.saySomething(call.Skill)
		parts[i] = out.Output
		all.Steps += out.Steps
		all.Patches = append(all.Patches, out.Patches...)
		all.Ops = append(all.Ops, out.Ops...)
		all.Removed = out.Removed
	}
	all.Output = strings.Join(parts, "\n\n---\n\n")
	return all, nil
}

// runWorker is one child of a stage, as an outcome of its own to change.
func runWorker(ctx context.Context, inv StageInvoker, call StageCall) (*StageOutcome, error) {
	out, err := inv.InvokeStage(ctx, call)
	if err != nil {
		return nil, err
	}
	if out == nil {
		return &StageOutcome{}, nil
	}
	own := *out
	return &own, nil
}

// saySomething fills in the output of a child that did its work without a
// word — a coder whose answer is its patches — so that the stages after it
// hear of the work. One that did nothing either has nothing to say.
func (o *StageOutcome) saySomething(skill string) {
	if changes := o.changes(); strings.TrimSpace(o.Output) == "" && changes != "" {
		o.Output = fmt.Sprintf("skill %q finished without a text answer. It changed:\n%s", skill, changes)
	}
}

// detectMarker scans output for the first marker line that matches any known
// marker for this stage. Order of precedence:
//  1. stage.LoopUntilMarker (so the happy path is detected first),
//  2. keys of stage.OnMarker,
//  3. skill's CompletionMarkers list (markersFor).
//
// Returns the matched marker text (with the leading "## " preserved) or "".
func detectMarker(output string, skillMarkers []string, onMarker map[string]string, loopMarker string) string {
	candidates := make([]string, 0, len(skillMarkers)+len(onMarker)+1)
	if loopMarker != "" {
		candidates = append(candidates, loopMarker)
	}
	for k := range onMarker {
		candidates = append(candidates, k)
	}
	candidates = append(candidates, skillMarkers...)

	// Tokenise output into lines and look for any line that EQUALS a known
	// marker (after trimming trailing whitespace). Equality (not substring)
	// avoids matching markers inside code blocks or quoted examples.
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimRight(line, " \t\r")
		for _, c := range candidates {
			if trimmed == c {
				return c
			}
		}
	}
	return ""
}
