package tools

import (
	"context"
	"path/filepath"

	"github.com/orchestra/orchestra/internal/memory"
)

// ForgetInstructionsGiven drops what the agent of ctx was given: the one that
// starts now under its run and task has none of it.
func (r *Runner) ForgetInstructionsGiven(ctx context.Context) {
	if r != nil {
		r.seenInstructionDirs.forgetAgent(instructionAgentKey(ctx))
	}
}

// ProjectDocGiven records that the agent of ctx has the project document at
// the head of its request, so that its first read does not bring it again. An
// agent is known by its run and task (instructionAgentKey), not by the layer
// or the turn it works in: a child without memory still gets the document when
// its caller has it.
func (r *Runner) ProjectDocGiven(ctx context.Context) {
	if r != nil {
		r.seenInstructionDirs.firstTime(instructionAgentKey(ctx), filepath.Clean(r.workspaceRoot))
	}
}

// LocalInstructionsGiven is ProjectDocGiven for the person's
// ORCHESTRA.local.md, which goes with the memory whether or not the project
// has a document.
func (r *Runner) LocalInstructionsGiven(ctx context.Context) {
	if r != nil {
		r.seenInstructionDirs.firstTime(instructionAgentKey(ctx), r.localInstructionsKey())
	}
}

// localInstructionsKey stands for ORCHESTRA.local.md among the folders an
// agent was given. No folder's path ends in a separator.
func (r *Runner) localInstructionsKey() string {
	return filepath.Clean(r.workspaceRoot) + string(filepath.Separator) + "local" + string(filepath.Separator)
}

// rootInstructions are the project document and ORCHESTRA.local.md, each if
// the agent has not been given it, the document cut as in a request's head.
func (r *Runner) rootInstructions(ctx context.Context) []string {
	who, store := instructionAgentKey(ctx), r.memoryStoreAt(ctx)
	var parts []string
	add := func(text, file string) {
		if text != "" {
			parts = append(parts, "Instructions from "+file+":\n"+text)
		}
	}
	if r.seenInstructionDirs.firstTime(who, filepath.Clean(r.workspaceRoot)) {
		add(store.ProjectDoc(memory.ProjectDocOptions{}))
	}
	if r.seenInstructionDirs.firstTime(who, r.localInstructionsKey()) {
		add(store.LocalInstructions())
	}
	return parts
}
