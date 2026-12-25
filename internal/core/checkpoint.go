package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/checkpoint"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tasks"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/tools/fs"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
)

// resumableParams is what a checkpoint records of its request: what the run is,
// not what it may do. A checkpoint lives in the project, and a project must not
// be able to hand a run the user's consent: what is recorded can hold the
// resumed turn back and never lets it do more than the request that resumes it.
// Exec, web and browser come from that request alone. Edits are written when
// both say so (Apply), and the level is the stricter one (resumedLevel). The
// limits are the recorded ones: they bound the work and consent to nothing.
type resumableParams struct {
	Query             string `json:"query"`
	Mode              string `json:"mode,omitempty"`
	Profile           string `json:"profile,omitempty"`
	Apply             bool   `json:"apply,omitempty"`
	Backup            bool   `json:"backup,omitempty"`
	ApplyOutput       string `json:"apply_output,omitempty"`
	MaxSteps          int    `json:"max_steps,omitempty"`
	MaxInvalidRetries int    `json:"max_invalid_retries,omitempty"`
	MaxPromptBytes    int    `json:"max_prompt_bytes,omitempty"`

	// SessionID names the session whose turn this is; empty for agent.run.
	// A session resumes its own turns, and agent.run resumes its own runs.
	SessionID string `json:"session_id,omitempty"`
	// Access is the level the session's turn ran at, empty when it had none.
	Access recordedLevel `json:"access,omitempty"`
	// Tainted is the first untrusted source the turn read (agent/taint.go).
	// Always written: a checkpoint without it is an older core's (taintOfOlder).
	Tainted agent.TaintSource `json:"tainted"`
	// TurnStart is where the turn began in the session's history, and UIText
	// the user's message as the session's chat shows it: put back on resume
	// when the crash came before a snapshot took them.
	TurnStart int    `json:"turn_start,omitempty"`
	UIText    string `json:"ui_text,omitempty"`
}

// recordedLevel is an access level read back from a checkpoint. What it does not
// know is the strictest level, not an error: the turn can still go on, and
// a word nobody knows is no consent.
type recordedLevel permission.Access

func (l *recordedLevel) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		return nil
	}
	var word string
	if err := json.Unmarshal(raw, &word); err != nil {
		*l = recordedLevel(permission.AccessAsk)
		return nil
	}
	access, err := permission.ParseAccess(word)
	if err != nil {
		access = permission.AccessAsk
	}
	*l = recordedLevel(access)
	return nil
}

// taintOfOlder is what a turn had read by the marks in its history, when its
// checkpoint is of a core that did not record it. "" when nothing is marked, or
// when the checkpoint says it itself.
func taintOfOlder(cp *checkpoint.Checkpoint) agent.TaintSource {
	var p struct {
		Tainted json.RawMessage `json:"tainted"`
	}
	if json.Unmarshal(cp.Params, &p) != nil || len(p.Tainted) > 0 {
		return ""
	}
	return agent.MarkedSource(cp.History)
}

// resumedLevel is the level a turn goes on at: the stricter of the one it ran at
// and the one the resume sends. A turn that ran at a level goes on at ask when
// the resume sends none: the record alone would be the project's word for it.
// Without either it has none. What began as a preview stays one: no level applies
// edits the person was to look at first.
func (p resumableParams) resumedLevel(sent permission.Access) permission.Access {
	level := permission.Stricter(sent, permission.Access(p.Access))
	if level != "" && (sent == "" || !p.Apply) {
		return permission.AccessAsk
	}
	return level
}

// sessionOf is the session a checkpoint's turn belongs to; "" for a run.
func sessionOf(cp *checkpoint.Checkpoint) string {
	var p resumableParams
	if cp == nil || json.Unmarshal(cp.Params, &p) != nil {
		return ""
	}
	return p.SessionID
}

// applyTo makes req the run the checkpoint recorded, keeping the request's
// consent and callbacks. Attachments are not carried: their text is in the
// recorded query.
func (p resumableParams) applyTo(req AgentRunParams) AgentRunParams {
	req.Query = p.Query
	req.Mode = p.Mode
	req.Profile = p.Profile
	req.Apply = req.Apply && p.Apply
	req.Backup = req.Backup || p.Backup
	req.ApplyOutput = p.ApplyOutput
	req.MaxSteps = p.MaxSteps
	req.MaxInvalidRetries = p.MaxInvalidRetries
	req.MaxPromptBytes = p.MaxPromptBytes
	req.Attachments = nil
	req.UserImages = nil
	return req
}

// turnCheckpoint keeps an agent.run's checkpoint current: after each step of
// the top-level agent and each change of its task graph it writes the
// history, the turn's staged edits and the graph (internal/checkpoint).
// Writing is best-effort — a checkpoint that cannot be written must not fail
// the work it records — and reported once.
type turnCheckpoint struct {
	mu     sync.Mutex
	root   string
	cp     checkpoint.Checkpoint
	turn   *tools.Turn
	tasks  *tasks.TaskRunner
	warned bool
	// beforeSave records the session's pending edits and says whether they are
	// saved. A resume then takes the staged edits from there
	// (sessionTurn.prepare), so a checkpoint must not know a file the session
	// does not.
	beforeSave func() bool
}

func newTurnCheckpoint(root, runID string, params resumableParams, turn *tools.Turn) *turnCheckpoint {
	raw, _ := json.Marshal(params)
	return &turnCheckpoint{
		root: root,
		turn: turn,
		cp: checkpoint.Checkpoint{
			RunID:       runID,
			ProjectRoot: root,
			Status:      checkpoint.StatusRunning,
			Params:      raw,
		},
	}
}

// openWith is the history the turn begins from. The agent goes on with its own
// copy, so a step it did not complete is not in it.
func (k *turnCheckpoint) openWith(history []llm.Message) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.cp.History = append([]llm.Message(nil), history...)
}

// resumeFrom carries a resumed run's history and resume count forward.
func (k *turnCheckpoint) resumeFrom(prev *checkpoint.Checkpoint) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.cp.History = prev.History
	k.cp.Resumes = prev.Resumes + 1
}

// setMode records the mode the run actually runs in — the router's choice
// for mode=agent — so a resumed run does not route again.
func (k *turnCheckpoint) setMode(mode string) {
	if strings.TrimSpace(mode) == "" {
		return
	}
	k.editParams(func(p *resumableParams) { p.Mode = mode })
}

// readUntrusted records what the turn read (agent.Options.OnTaint). It is in the
// file no later than the history that has the text.
func (k *turnCheckpoint) readUntrusted(source string) {
	k.editParams(func(p *resumableParams) { p.Tainted = agent.TaintSource(source) })
}

func (k *turnCheckpoint) editParams(edit func(*resumableParams)) {
	k.mu.Lock()
	defer k.mu.Unlock()
	var p resumableParams
	if json.Unmarshal(k.cp.Params, &p) == nil {
		edit(&p)
		if raw, err := json.Marshal(p); err == nil {
			k.cp.Params = raw
		}
	}
}

func (k *turnCheckpoint) setTasks(r *tasks.TaskRunner) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.tasks = r
}

// stepHistory is agent.Options.OnStepHistory: the top-level agent completed
// a step.
func (k *turnCheckpoint) stepHistory(_ int, history []llm.Message, _ bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.cp.History = history
	k.saveLocked()
}

// graphChanged is tasks.ChildAgentConfig.OnGraphChange.
func (k *turnCheckpoint) graphChanged() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.saveLocked()
}

func (k *turnCheckpoint) save() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.saveLocked()
}

// finish records how the run ended. A failed run stays resumable: it goes on
// from its last completed step.
func (k *turnCheckpoint) finish(runErr error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if runErr != nil {
		k.cp.Status = checkpoint.StatusFailed
		k.cp.Error = runErr.Error()
	} else {
		k.cp.Status = checkpoint.StatusDone
		k.cp.Error = ""
	}
	k.saveLocked()
}

func (k *turnCheckpoint) saveLocked() {
	// In this order: what a task stages between the two is in the session.
	k.cp.Staged = stagedToCheckpoint(k.turn.StagedSnapshot())
	k.cp.StagedInSession = k.beforeSave != nil && k.beforeSave()
	if k.tasks != nil {
		if raw, err := json.Marshal(k.tasks.Records()); err == nil {
			k.cp.Tasks = raw
		}
	}
	if err := checkpoint.Save(k.root, &k.cp); err != nil && !k.warned {
		k.warned = true
		fmt.Fprintf(os.Stderr, "core: run %s checkpoint not written (the run cannot be resumed after a crash): %v\n", k.cp.RunID, err)
	}
}

func stagedToCheckpoint(in []fs.StagedSnapshot) []checkpoint.StagedFile {
	out := make([]checkpoint.StagedFile, 0, len(in))
	for _, f := range in {
		out = append(out, checkpoint.StagedFile{Path: f.Path, Content: f.Content, DiskHash: f.DiskHash, IsNew: f.IsNew, Carried: f.Carried, Waited: f.Waited, Rewritten: f.Rewritten, Owes: f.Owes})
	}
	return out
}

func stagedFromCheckpoint(in []checkpoint.StagedFile) []fs.StagedSnapshot {
	out := make([]fs.StagedSnapshot, 0, len(in))
	for _, f := range in {
		out = append(out, fs.StagedSnapshot{Path: f.Path, Content: f.Content, DiskHash: f.DiskHash, IsNew: f.IsNew, Carried: f.Carried, Waited: f.Waited, Rewritten: f.Rewritten, Owes: f.Owes})
	}
	return out
}

// loadResumable finds the checkpoint a resume names: a run id, or "last" for
// the most recent one that can be resumed — among agent.run's runs when
// sessionID is empty, among the session's own turns otherwise.
func (c *Core) loadResumable(ref, sessionID string) (*checkpoint.Checkpoint, error) {
	var cp *checkpoint.Checkpoint
	var err error
	if strings.EqualFold(ref, "last") {
		cp, err = checkpoint.LatestWhere(c.workspaceRoot, func(cp *checkpoint.Checkpoint) bool { return sessionOf(cp) == sessionID })
	} else {
		cp, err = checkpoint.Load(c.workspaceRoot, ref)
	}
	if errors.Is(err, checkpoint.ErrNotFound) {
		return nil, protocol.NewError(protocol.InvalidParams, fmt.Sprintf("resume %q: no checkpoint of a run that can be resumed", ref), nil)
	}
	if err != nil {
		return nil, protocol.NewError(protocol.InvalidParams, fmt.Sprintf("resume %q: %v", ref, err), nil)
	}
	if owner := sessionOf(cp); owner != sessionID {
		if owner == "" {
			return nil, protocol.NewError(protocol.InvalidParams, fmt.Sprintf("resume %q: that is an agent.run run, not a turn of session %s", cp.RunID, sessionID), nil)
		}
		return nil, protocol.NewError(protocol.InvalidParams, fmt.Sprintf("resume %q: that turn belongs to session %s", cp.RunID, owner), nil)
	}
	if !cp.Resumable() {
		return nil, protocol.NewError(protocol.InvalidParams, fmt.Sprintf("resume %q: the run finished; there is nothing to resume", cp.RunID), nil)
	}
	return cp, nil
}

// resumableTurnOf is the session's most recent turn that can be resumed, or
// "" — what session.start tells a client so it can offer to go on.
func (c *Core) resumableTurnOf(sessionID string) string {
	cp, err := checkpoint.LatestWhere(c.workspaceRoot, func(cp *checkpoint.Checkpoint) bool { return sessionOf(cp) == sessionID })
	if err != nil {
		return ""
	}
	return cp.RunID
}

// leftUnfinished reports a checkpoint of a turn that never came to an end: one
// still running when its core died. A failed turn ended, and resuming it opens
// a turn that has to end like any other.
func leftUnfinished(cp *checkpoint.Checkpoint) bool {
	return cp != nil && cp.Status == checkpoint.StatusRunning
}

// restoreRun puts an agent.run checkpoint back: the staged edits into the
// turn's overlay, the task graph into the runner.
func restoreRun(ctx context.Context, cp *checkpoint.Checkpoint, turn *tools.Turn, runner *tasks.TaskRunner) []llm.Message {
	turn.RestoreStaged(stagedFromCheckpoint(cp.Staged))
	return resumeHistory(ctx, cp, len(cp.Staged), runner)
}

// resumeHistory puts the checkpoint's task graph into the runner and returns
// the history the agent goes on from, with a note that says what came back.
func resumeHistory(ctx context.Context, cp *checkpoint.Checkpoint, staged int, runner *tasks.TaskRunner) []llm.Message {
	var records []tasks.TaskRecord
	if len(cp.Tasks) > 0 {
		if json.Unmarshal(cp.Tasks, &records) != nil {
			// What could be read is there, and which field could not is not
			// said: it may be the one that says what the task had read.
			for i := range records {
				rec := &records[i]
				if rec.Request.Tainted == "" {
					rec.Request.Tainted = agent.UnreadableTaint
				}
				if rec.Result != nil && rec.Result.Tainted == "" {
					rec.Result.Tainted = agent.UnreadableTaint
				}
			}
		}
	}
	// Neither did that core record what a task was started with, nor whether
	// the turn had read by then.
	if source := taintOfOlder(cp); source != "" {
		for i := range records {
			if records[i].Request.Tainted == "" {
				records[i].Request.Tainted = source
			}
		}
	}
	historyJSON, _ := json.Marshal(cp.History)
	// A whole id, not a prefix of a longer one: task_1_8 is not task_1_83.
	known := func(id string) bool {
		re, err := regexp.Compile(regexp.QuoteMeta(id) + `\b`)
		return err == nil && re.Match(historyJSON)
	}
	rep := runner.Restore(ctx, records, known)

	history := append([]llm.Message(nil), cp.History...)
	return append(history, llm.Message{Role: llm.RoleUser, Content: resumeNotice(staged, rep)})
}

func resumeNotice(staged int, rep tasks.RestoreReport) string {
	var b strings.Builder
	b.WriteString("<resume_notice>\nThe core stopped in the middle of this turn, and the turn was resumed from its checkpoint. Your history above is intact up to your last completed step; anything after it did not happen.\n")
	fmt.Fprintf(&b, "- staged edits restored: %d file(s)\n", staged)
	if len(rep.Kept) > 0 {
		fmt.Fprintf(&b, "- finished tasks, results kept (task_wait returns them): %s\n", strings.Join(rep.Kept, ", "))
	}
	if len(rep.Restarted) > 0 {
		fmt.Fprintf(&b, "- interrupted tasks, started again under the same ids: %s\n", strings.Join(rep.Restarted, ", "))
	}
	if len(rep.Dropped) > 0 {
		fmt.Fprintf(&b, "- interrupted tasks not restarted (spawn them again if you still need them): %s\n", strings.Join(rep.Dropped, ", "))
	}
	for id, why := range rep.Failed {
		fmt.Fprintf(&b, "- %s could not start again: %s\n", id, why)
	}
	b.WriteString("Continue the turn.\n</resume_notice>")
	return b.String()
}
