package skillrun

import (
	"context"
	"fmt"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/skills"
	"github.com/orchestra/orchestra/internal/workflow"
)

var (
	_ agent.SkillRunner     = (*Runner)(nil)
	_ workflow.StageInvoker = (*Runner)(nil)
)

// InvokeStage runs one stage of a workflow: its skill, as a child of the
// workflow's turn. A child stopped before it finished is an error, and the
// outcome beside it says so and carries what it had said by then.
//
// The name of a stage's skill is not held to CheckSkillNameFree. That rule is
// for doors where a skill and a mode answer to the same name; `skill:` in a
// workflow can only mean a skill, and docs/examples uses one called verifier.
func (r *Runner) InvokeStage(ctx context.Context, call workflow.StageCall) (*workflow.StageOutcome, error) {
	s := skills.Find(r.c.Skills, call.Skill)
	if s == nil {
		return nil, fmt.Errorf("unknown skill %q", call.Skill)
	}
	child := childCall{kind: "stage:" + s.Name, task: call.Query, maxSteps: call.MaxSteps, tainted: r.stagesRead(""), onTaint: func(source string) { r.stagesRead(source) }}
	if sink := r.c.OnStageEvent; sink != nil {
		child.onEvent = func(ev agent.AgentEvent) { sink(call.StageID, ev) }
	}
	out, err := r.runChild(ctx, s, child)
	o := stageOutcome(out)
	if o != nil {
		o.Removed = r.c.Runner.RemovedPaths(ctx)
	}
	return o, err
}

// stagesRead notes what a stage read, if anything, and returns the first source
// the run's stages have read so far.
func (r *Runner) stagesRead(source string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.read == "" {
		r.read = source
	}
	return r.read
}

func stageOutcome(out *app.ChildOutcome) *workflow.StageOutcome {
	if out == nil {
		return nil
	}
	o := &workflow.StageOutcome{
		Output:     out.Text(),
		Steps:      out.Steps(),
		Incomplete: out.Incomplete,
		Reason:     out.Reason,
	}
	if out.Result != nil {
		o.Answered = out.Result.SubtaskResult != ""
		o.Patches, o.Ops = out.Result.Patches, out.Result.Ops
	}
	return o
}
