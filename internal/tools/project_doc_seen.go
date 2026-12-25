package tools

import (
	"context"
	"path"
	"path/filepath"
	"strings"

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
		r.seenInstructionDirs.label(instructionAgentKey(ctx), filepath.Clean(r.workspaceRoot), "")
	}
}

// LocalInstructionsGiven is ProjectDocGiven for the person's
// ORCHESTRA.local.md, which goes with the memory whether or not the project
// has a document.
func (r *Runner) LocalInstructionsGiven(ctx context.Context) {
	if r != nil {
		r.seenInstructionDirs.label(instructionAgentKey(ctx), r.localInstructionsKey(), "")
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
	add := func(key string) {
		if !r.seenInstructionDirs.firstTime(who, key) {
			return
		}
		if part, file := r.instructionPart(store, key); part != "" {
			r.seenInstructionDirs.label(who, key, file)
			parts = append(parts, part)
		}
	}
	add(filepath.Clean(r.workspaceRoot))
	add(r.localInstructionsKey())
	return parts
}

// instructionPart is the text an agent is given for a key of the seen set,
// under its label, and the file it is from, relative to the project.
func (r *Runner) instructionPart(store *memory.Store, key string) (part, file string) {
	root := filepath.Clean(r.workspaceRoot)
	var text string
	switch key {
	case root:
		text, file = store.ProjectDoc(memory.ProjectDocOptions{})
	case r.localInstructionsKey():
		text, file = store.LocalInstructions()
	default:
		// The folder's own file alone.
		if text, file = store.FolderInstructions(key); text != "" {
			rel, _ := filepath.Rel(root, filepath.Join(key, file))
			file = filepath.ToSlash(rel)
		}
	}
	if text == "" {
		return "", ""
	}
	// The parts are taken apart again by these two (agent.splitInstructions):
	// a folder's file must not end the block or open another file's part.
	text = strings.ReplaceAll(text, "</system-reminder", `<\/system-reminder`)
	text = strings.ReplaceAll("\n"+text, "\n"+InstructionLabel, "\n "+InstructionLabel)
	return InstructionLabel + file + ":" + text, file
}

// InstructionLabel opens each file's part and InstructionSep parts them.
const (
	InstructionLabel = "Instructions from "
	InstructionSep   = "\n\n---\n\n"
)

// InstructionSource names what a file's instructions stand for: its folder,
// whose file may be another one tomorrow, or ORCHESTRA.local.md of the
// project's root, which stands beside the document.
func InstructionSource(file string) string {
	if file == memory.LocalInstructionsFile {
		return file
	}
	return path.Dir(file)
}

func (r *Runner) instructionKey(file string) string {
	if file == memory.LocalInstructionsFile {
		return r.localInstructionsKey()
	}
	return filepath.Join(r.workspaceRoot, filepath.FromSlash(path.Dir(file)))
}

// GivenInstructions are the files whose text the agent of ctx was given in a
// message, where a cut of its history may take it.
func (r *Runner) GivenInstructions(ctx context.Context) []string {
	if r == nil {
		return nil
	}
	return r.seenInstructionDirs.files(instructionAgentKey(ctx))
}

// ForgetInstructions makes the next read below file's folder bring its
// instructions again.
func (r *Runner) ForgetInstructions(ctx context.Context, file string) {
	if r != nil {
		r.seenInstructionDirs.forget(instructionAgentKey(ctx), r.instructionKey(file))
	}
}

// AdoptInstructions records a part found in the history an agent goes on with
// as given, if it is what the file says now.
func (r *Runner) AdoptInstructions(ctx context.Context, file, part string) {
	if r == nil {
		return
	}
	key := r.instructionKey(file)
	if now, name := r.instructionPart(r.memoryStoreAt(ctx), key); now != "" && now == part {
		r.seenInstructionDirs.label(instructionAgentKey(ctx), key, name)
	}
}

// AdoptRootInstructions records the project document and ORCHESTRA.local.md
// as given in a message, unless it is known how the agent has them.
func (r *Runner) AdoptRootInstructions(ctx context.Context) {
	if r != nil {
		r.rootInstructions(ctx)
	}
}

// InstructionPart is the text of file's instructions as it is now, under its
// label.
func (r *Runner) InstructionPart(ctx context.Context, file string) string {
	if r == nil {
		return ""
	}
	part, _ := r.instructionPart(r.memoryStoreAt(ctx), r.instructionKey(file))
	return part
}
