package tasks

import (
	"context"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// access is the turn's access level; empty when it runs without one.
func (r *TaskRunner) access() permission.Access {
	if r.child.Settings == nil {
		return ""
	}
	return r.child.Settings.Access
}

// offeredCaps are the capabilities a child's tools are chosen by. At an access
// level with someone to ask they are wider than its consent (Caps): each call
// is put to the person. Commands stay out where the turn could never run one.
func (r *TaskRunner) offeredCaps(ctx context.Context) tools.Capabilities {
	caps := r.child.Caps
	if r.access() != "" && r.child.PermissionRequester != nil {
		caps.Web = true
		caps.Exec = caps.Exec || !r.toolRunner.ExecRefusedByDryRunIn(ctx)
	}
	return caps
}

// askerName is who a question asked under ctx comes from: the address of its
// task. A child that runs in another mode inside the task, the verifier of a
// worker, is named after the mode.
func (r *TaskRunner) askerName(ctx context.Context, mode agent.Mode) string {
	if r.graph != nil {
		if e := r.graph.lookup(llm.TraceFrom(ctx).TaskID); e != nil && modeForSubagent(e.role) == mode {
			return e.address
		}
	}
	return string(mode)
}
