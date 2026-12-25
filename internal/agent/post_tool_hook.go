package agent

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/tools/fs"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/fsutil"

	agentformat "github.com/orchestra/orchestra/internal/agent/format"
	"github.com/orchestra/orchestra/internal/agent/guard"
)

// When a post_tool hook of write, edit or ast_rename runs.
//
// It works on the disk, so in a turn that applies it runs once the edit is
// there: after the commit that follows the tool, or, for an edit that is not
// committed then, when the turn writes what is staged (RunOwedHooks). In a
// preview nothing is written, and it runs right after the tool, as the hooks of
// every other tool do.

// landedEdit is what became of an edit after its tool.
type landedEdit struct {
	path string
	resp *tools.FSApplyOpsResponse // the commit's; nil when there was none
	err  error
	// hooked: the hook ran over the committed file. owed: it runs when the edit
	// is written.
	hooked, owed bool
}

// settlesHook reports that the tool's hook is not to be run now.
func (l *landedEdit) settlesHook() bool { return l != nil && (l.hooked || l.owed) }

// writtenPath is the file a call of write, edit or ast_rename wrote; "" for any
// other call, and for a rename that found nothing to rename.
func writtenPath(name string, input json.RawMessage, out []byte) string {
	switch name {
	case "write", "edit":
	case "ast_rename":
		var res struct {
			Wrote bool `json:"wrote"`
		}
		if json.Unmarshal(out, &res) != nil || !res.Wrote {
			return ""
		}
	default:
		return ""
	}
	return strings.TrimSpace(guard.ExtractWriteOrEditPath(input))
}

// landEdit writes the edit a tool has just staged to the disk, when the turn
// applies, and runs the post_tool hook over it. The answer it returns is of the
// text the hook left: its hash, its lines, its diagnostics. nil when the call
// wrote no file or the turn does not write as it goes.
//
// A commit that is refused, or fails, leaves the former text on the disk, and
// the hook is not run on it. The edit stays staged and owes its hook: the turn
// tries to write it again at its end, and the hook runs if that succeeds. If it
// does not, the edit waits for the person and no hook runs.
func (a *Agent) landEdit(ctx context.Context, name string, input json.RawMessage, out []byte) ([]byte, *landedEdit) {
	path := writtenPath(name, input, out)
	if path == "" {
		return out, nil
	}
	if !a.opts.Apply {
		// A task's: its layer goes to the disk with the turn's edits, if at all.
		if tools.InLayer(ctx) && a.tools.OweHook(ctx, path, name) {
			return out, &landedEdit{path: path, owed: true}
		}
		return out, nil
	}
	l := &landedEdit{path: path}
	if l.resp, l.err = a.tools.CommitStagedPath(ctx, path, a.opts.Backup); l.err != nil {
		l.owed = a.tools.OweHook(ctx, path, name)
		return out, l
	}
	if l.resp == nil || a.opts.HooksRunner == nil {
		return out, l // nil: the tool wrote the disk itself
	}
	l.hooked = true
	before, left, changed := hookCommitted(ctx, a.tools, a.opts.HooksRunner, name, path, out, l.resp)
	if changed {
		out = answerAfterHook(name, out, left, a.tools.AnswerAfterHook(ctx, path, before, left))
	}
	return out, l
}

// reportLanded tells the log and the client of a commit.
func (a *Agent) reportLanded(steps int, l *landedEdit) {
	if l == nil || !a.opts.Apply {
		return
	}
	if l.err != nil {
		if a.opts.AgentLogger != nil {
			a.opts.AgentLogger.LogDiskCommit(l.path, 0, l.err.Error())
		}
		a.logf("incremental commit path=%s err=%v", l.path, l.err)
		if a.opts.OnEvent != nil {
			a.opts.OnEvent(AgentEvent{Step: steps, Stream: llm.StreamEvent{
				Kind:    llm.StreamEventRecoverableError,
				Content: "commit " + l.path + ": " + l.err.Error(),
			}})
		}
		return
	}
	if l.resp == nil || len(l.resp.ChangedFiles) == 0 {
		// Not an error, and not nothing: the tool reported a change and the
		// commit moved no file. Worth a line, because a silent return here is
		// indistinguishable from a commit that worked.
		if a.opts.AgentLogger != nil {
			a.opts.AgentLogger.LogDiskCommit(l.path, 0, "commit changed no file")
		}
		return
	}
	if a.opts.AgentLogger != nil {
		for _, d := range l.resp.Diffs {
			a.opts.AgentLogger.LogDiskCommit(d.Path, len(d.After), "")
		}
	}
	a.turnCommitted = mergeApplyResponses(a.turnCommitted, l.resp)
	a.logf("incremental commit path=%s files=%d", l.path, len(l.resp.ChangedFiles))
	a.emitPendingOpsEvent(steps, a.tools.StagedOps(a.staging()), l.resp.Diffs, true)
}

// RunOwedHooks runs the post_tool hooks of the staged edits that were just
// written to the disk with nobody's hook over them yet: once for each file, for
// the tool that wrote it last, whose result is told as the file's path and the
// hash of its text. resp, the answer of that write, tells of what they left;
// changed are the files they left with another text.
func RunOwedHooks(ctx context.Context, r *tools.Runner, hooks HooksRunner, resp *tools.FSApplyOpsResponse) (changed []string) {
	if hooks == nil || resp == nil {
		return nil
	}
	for _, owed := range r.TakeOwedHooks(ctx) {
		result := map[string]string{"path": owed.Path}
		if text, err := r.View(ctx).ReadFile(owed.Path); err == nil {
			result["file_hash"] = fsutil.ComputeSHA256(text)
		}
		out, _ := json.Marshal(result)
		if _, _, ok := hookCommitted(ctx, r, hooks, owed.Tool, owed.Path, out, resp); ok {
			changed = append(changed, owed.Path)
		}
	}
	return changed
}

// hookCommitted runs the hook over a file resp has just written, and puts what
// it left into resp. before is the file's text before the edit.
func hookCommitted(ctx context.Context, r *tools.Runner, hooks HooksRunner, tool, path string, out []byte, resp *tools.FSApplyOpsResponse) (before string, left fs.HookedText, changed bool) {
	if _, rel, err := toolpath.ResolveWorkspacePath(r.WorkspaceRoot(), path); err == nil {
		path = rel // the call may name it by its absolute path
	}
	at := -1
	written := ""
	for i, d := range resp.Diffs {
		if fs.PathKey(r.WorkspaceRoot(), d.Path) == fs.PathKey(r.WorkspaceRoot(), path) {
			at, before, written = i, d.Before, d.After
		}
	}
	if at < 0 { // the edit is what the disk had
		text, err := r.View(ctx).ReadFile(path)
		if err != nil {
			runPostToolHook(ctx, r, hooks, tool, path, out)
			return "", left, false
		}
		before, written = string(text), string(text)
	}
	runPostToolHook(ctx, r, hooks, tool, path, out)
	if left, changed = r.AfterHook(path, written); !changed {
		return before, left, false
	}
	after := left.Text
	if !left.Held && !left.Gone {
		after = "[large file, " + humanBytes(left.Size) + ": content not shown]\n"
	}
	if at >= 0 {
		resp.Diffs[at].After = after
	} else {
		resp.Diffs = append(resp.Diffs, applier.FileDiff{Path: path, Before: before, After: after})
		resp.ChangedFiles = append(resp.ChangedFiles, path)
	}
	return before, left, true
}

// runPostToolHook runs the hook of a tool that wrote path, or, with path empty,
// of any other tool.
func runPostToolHook(ctx context.Context, r *tools.Runner, hooks HooksRunner, tool, path string, out []byte) {
	ran := func() {}
	if path != "" {
		ran = r.HookOver(ctx, path)
	}
	_ = agentformat.SafeRunErr("PostTool hook "+tool, func() error {
		hooks.RunPostTool(ctx, tool, out)
		return nil
	})
	ran()
}

// answerAfterHook puts what the hook left into the tool's answer, in the place
// of what the tool said of its own text.
func answerAfterHook(name string, out []byte, left fs.HookedText, now *tools.FSEditResponse) []byte {
	var fields map[string]json.RawMessage
	if json.Unmarshal(out, &fields) != nil {
		return out
	}
	set := func(key string, v any, there bool) {
		if !there {
			delete(fields, key)
			return
		}
		if b, err := json.Marshal(v); err == nil {
			fields[key] = b
		}
	}
	note := "a post_tool hook of the project changed the file after this " + name + ": what is said here is of the text it left"
	hashKey := "file_hash"
	if name == "ast_rename" {
		hashKey = "new_file_hash"
		note = "a post_tool hook of the project changed the file after this rename: the hash is of the text it left, the sites are the lines before it"
	} else {
		set("applied", now.Applied, now.Applied != "")
		set("changed_region", now.ChangedRegion, now.ChangedRegion != "")
		set("diagnostics", now.Diagnostics, len(now.Diagnostics) > 0)
		set("diagnostics_pending", true, now.DiagnosticsPending)
	}
	if left.Gone {
		note = "a post_tool hook of the project removed the file after this " + name
	}
	if _, ok := fields["bytes_written"]; ok {
		set("bytes_written", left.Size, true)
	}
	set(hashKey, left.Hash, left.Hash != "")
	set("note", note, true)
	b, err := json.Marshal(fields)
	if err != nil {
		return out
	}
	return b
}
