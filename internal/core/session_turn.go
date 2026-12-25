package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/checkpoint"
	coresession "github.com/orchestra/orchestra/internal/core/session"
	"github.com/orchestra/orchestra/internal/hooks"
	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/permission"
	promptpkg "github.com/orchestra/orchestra/internal/prompt"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/tools/fs"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/patch/patches"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

type SessionMessageParams struct {
	SessionID string `json:"session_id"`
	Content   string `json:"content"`
	// Resume continues a turn of this session its core did not finish — a
	// crash, a kill — from its checkpoint: the turn's id (session.message's
	// turn_id, session.start's resumable_turn_id) or "last". The turn is the
	// one the checkpoint recorded — its message, mode, apply — and content
	// may be empty; consent comes from this request. (ProtocolVersion 25.)
	Resume string `json:"resume,omitempty"`

	// Access is how much the turn does by itself: "ask", "auto" or "full"
	// (permission.Access). Set, it decides apply and allow_exec, whatever
	// they say; empty leaves the turn to them. (ProtocolVersion 29.)
	Access string `json:"access,omitempty"`

	// Provider, Model and ReasoningEffort are the chat's own model, from this
	// turn on: the chat keeps them. An absent one leaves what the chat has, an
	// empty one takes it away, and the chat follows the project again
	// (chosenModel). (ProtocolVersion 29.)
	Provider        *string `json:"provider,omitempty"`
	Model           *string `json:"model,omitempty"`
	ReasoningEffort *string `json:"reasoning_effort,omitempty"`

	Apply     bool `json:"apply,omitempty"`
	Backup    bool `json:"backup,omitempty"`
	AllowExec bool `json:"allow_exec,omitempty"`
	// AllowBrowser gives the turn browser.* tools (ProtocolVersion 19).
	AllowBrowser bool `json:"allow_browser,omitempty"`
	// BrowserPanel says the client has a browser view of its own open and
	// this turn may use it: browser.* then act on the page the person is
	// looking at, through the client, instead of on a browser started here.
	// Ignored without allow_browser, and by a client that never answers
	// "browser/call". (ProtocolVersion 21.)
	BrowserPanel bool `json:"browser_panel,omitempty"`
	// AllowBrowserDrive lets those tools act on the panel rather than only
	// read it: navigate, click, type, fill, select. Off by default, because
	// looking at the page a person has open and pressing things on it are
	// different acts against their session. Panel only — a browser the core
	// starts for itself is empty and ours. (ProtocolVersion 21.)
	AllowBrowserDrive bool `json:"allow_browser_drive,omitempty"`
	// AllowBrowserEval lets browser.eval run the model's own script in the
	// panel. Its own switch, off even when driving: arbitrary code with the
	// person's cookies is stronger than every other op together.
	// (ProtocolVersion 21.)
	AllowBrowserEval bool `json:"allow_browser_eval,omitempty"`

	MaxSteps          int `json:"max_steps,omitempty"`
	MaxInvalidRetries int `json:"max_invalid_retries,omitempty"`
	MaxPromptBytes    int `json:"max_prompt_bytes,omitempty"`

	// Mode selects the agent mode or custom agent name (from agents: in .orchestra.yml).
	Mode string `json:"mode,omitempty"`

	// ApplyOutput / PatchPath / Profile mirror agent.run (see AgentRunParams).
	ApplyOutput string `json:"apply_output,omitempty"`
	PatchPath   string `json:"patch_path,omitempty"`
	Profile     string `json:"profile,omitempty"`

	// OnEvent is set programmatically by the RPC handler for streaming notifications.
	OnEvent func(method string, params any) `json:"-"`
	// OnFailure is told, when a turn that began ends in an error, whether a
	// resume can go on with it.
	OnFailure func(canResume bool) `json:"-"`

	// PermissionRequester, if non-nil, is consulted before exec.run/bash runs.
	// Set programmatically by the RPC handler.
	PermissionRequester PermissionRequester `json:"-"`

	// QuestionAsker enables question tool and plan_exit approval in sessions.
	QuestionAsker tools.QuestionAsker `json:"-"`

	// Attachments are optional files/images for multimodal turns.
	Attachments []MessageAttachment `json:"attachments,omitempty"`
}

type SessionMessageResult struct {
	Steps   int  `json:"steps"`
	Applied bool `json:"applied"`
	// TurnID names the turn: its checkpoint for resume, its lines in the
	// session's event log. (ProtocolVersion 25.)
	TurnID string `json:"turn_id,omitempty"`

	Patches       []patches.Patch           `json:"patches,omitempty"`
	Ops           []ops.AnyOp               `json:"ops,omitempty"`
	ApplyResponse *tools.FSApplyOpsResponse `json:"apply_response,omitempty"`

	SwitchToBuild bool             `json:"switch_to_build,omitempty"`
	Todos         []tools.TodoItem `json:"todos,omitempty"`
	PlanPath      string           `json:"plan_path,omitempty"`
	PatchPath     string           `json:"patch_path,omitempty"`

	// Usage summarises token consumption for this turn.
	Usage *UsageSnapshot `json:"usage,omitempty"`
	// SessionCostUSD is the accumulated spend for the whole session so far.
	SessionCostUSD float64 `json:"session_cost_usd,omitempty"`

	EffectiveMode string `json:"effective_mode,omitempty"`
	RoutedFrom    string `json:"routed_from,omitempty"`

	// StopReason: completed | partial | max_steps — for TUI status notices.
	StopReason       string `json:"stop_reason,omitempty"`
	MaxStepsExceeded bool   `json:"max_steps_exceeded,omitempty"`
	OpenTodos        int    `json:"open_todos,omitempty"`

	// Memory reports what the end-of-turn memory writer did, so a client can
	// show it instead of the operator having to open .orchestra/memory by hand.
	// Nil when auto_summary_memory is off.
	Memory *MemoryNoteStatus `json:"memory,omitempty"`

	// RuleSuggestion is set when this turn's anti-pattern repeated on the
	// same file often enough to offer a rule for ORCHESTRA.md. The client
	// answers via lesson.rule_respond. Nil on every other turn.
	RuleSuggestion *RuleSuggestionPayload `json:"rule_suggestion,omitempty"`
}

// SessionMessage runs one agent turn in the named session, streaming events via OnEvent.
//
// Its phases are sessionTurn's methods. Each one that takes something is
// followed by the defer that gives it back, so a turn ends from the inside out:
// the launch (its children, its log), the overlay, the core's shared state, the
// session, and last the lock other processes see.
func (c *Core) SessionMessage(ctx context.Context, params SessionMessageParams) (res *SessionMessageResult, err error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	// The chat is marked as working only later: a prompt hook can take long.
	defer c.working()()
	t := &sessionTurn{c: c.pinned(), params: params}
	if err := t.resolve(ctx); err != nil {
		return nil, err
	}
	unlock, err := t.claim()
	if err != nil {
		return nil, err
	}
	defer unlock()
	idle, err := t.open(ctx)
	if err != nil {
		return nil, err
	}
	defer idle()
	if params.OnFailure != nil {
		defer func() {
			if err != nil {
				cp, cerr := checkpoint.Load(c.workspaceRoot, t.id)
				params.OnFailure(cerr == nil && cp.Resumable())
			}
		}()
	}
	// Whatever ends the turn from here on — a refusal, the model, the person, a
	// panic — the chat keeps what was said and why it stopped.
	defer func() {
		if p := recover(); p != nil {
			t.endRecord(fmt.Errorf("the turn panicked: %v", p))
			panic(p)
		}
		t.endRecord(err)
	}()
	t.announce()
	leave, err := t.begin()
	if err != nil {
		return nil, err
	}
	defer leave()
	defer t.turn.End()
	if err := t.prepare(ctx); err != nil {
		t.neverRan(err)
		return nil, err
	}
	defer t.launch.Close()
	if err := t.run(); err != nil {
		t.neverRan(err)
		return nil, err
	}
	t.finish(ctx)
	return t.result(ctx)
}

// sessionTurn is one turn of a session on its way through session.message.
type sessionTurn struct {
	// c is pinned: the config and the client this turn runs on.
	c      *Core
	params SessionMessageParams
	id     string // a resumed turn keeps its own

	// resolve: what the turn is to do, and how much of it by itself.
	turnInput
	access permission.Access
	chosen chosenModel // the chat's own model, with what this message says of it

	// claim and open: the session, and what the turn takes from it.
	sess          *coresession.Session
	ctx           context.Context // the turn's own: session.cancel ends it
	interjections *coresession.Interjections
	history       []llm.Message
	todos         []tools.TodoItem
	planPath      string
	earlier       string
	startsAt      int // where the turn begins in the history

	// place is the index of the turn's message in the chat, record what writes
	// the answer below it.
	place  int
	record *turnRecord

	// begin and prepare: the turn's state and its agent's launch.
	turn   *tools.Turn
	news   *pendingNews
	ck     *turnCheckpoint
	launch *agentLaunch

	// run: how it ended.
	out    []llm.Message
	res    *agent.Result
	runErr error
}

// resolve settles what the turn is to do, before anything is spent on it or
// changed: a refusal here leaves the chat alone.
func (t *sessionTurn) resolve(ctx context.Context) error {
	if strings.TrimSpace(t.params.SessionID) == "" {
		return protocol.NewError(protocol.InvalidLLMOutput, "session_id is empty", nil)
	}
	access, err := permission.ParseAccess(t.params.Access)
	if err != nil {
		return protocol.NewError(protocol.InvalidParams, err.Error(), nil)
	}
	c := t.c
	if err := t.resume(c, t.params.Resume, t.params.SessionID); err != nil {
		return err
	}
	if t.resumed != nil {
		t.params = t.recorded.applyToSession(t.params)
		access = t.recorded.resumedLevel(access)
	}
	t.access = access
	if err := t.chooseModel(); err != nil {
		return err
	}
	c = t.c
	p := &t.params
	if access != "" {
		p.Apply, p.AllowExec = access.Acts(), access.Acts()
	}
	if err := t.settle(c, "content", p.Content, p.Mode, p.Attachments, p.ApplyOutput, p.PatchPath, &p.Apply, &p.Backup); err != nil {
		return err
	}
	if t.resumed != nil {
		t.id = t.resumed.RunID
		return nil
	}
	t.id = NewTurnID()
	// Before anything is spent: a user_prompt_submit hook may refuse the turn
	// or add context the model cannot know.
	t.query, err = c.applyUserPromptHooks(ctx, p.SessionID, t.query)
	return err
}

// chooseModel puts the config of the chat's model into c. It comes before the
// message is read: whether images go along is the model's to say. The session is
// not this turn's yet, so chooseAgain looks at what it has once more, and nothing
// that takes time is done here: session.cancel would not end it (begin).
func (t *sessionTurn) chooseModel() error {
	var has sessionfile.ModelChoice
	if sess, err := t.c.sessions.GetOrLoad(t.c.workspaceRoot, t.params.SessionID); err == nil { // claim reports it
		sess.Lock()
		has = sess.ModelChoice()
		sess.Unlock()
	}
	var err error
	if t.chosen, err = t.c.choose(has, t.params); err != nil {
		return err
	}
	t.c = t.c.chatView(t.chosen)
	return nil
}

// chooseAgain is chooseModel for a session that another turn had until claim, if
// that turn left it another choice. Nobody else changes the choice now.
func (t *sessionTurn) chooseAgain() (err error) {
	t.sess.Lock()
	has := t.sess.ModelChoice()
	t.sess.Unlock()
	if has != t.chosen.has {
		t.chosen, err = t.c.choose(has, t.params)
	}
	return err
}

// claim takes the session's turn lock and finds the session; release gives the
// lock back.
func (t *sessionTurn) claim() (release func(), err error) {
	t.sess, release, err = t.c.claimSession(t.params.SessionID)
	return release, err
}

// open makes the session busy with this turn and takes from it what the turn
// starts from, with the user's message added to the chat and to the history.
// idle ends that.
func (t *sessionTurn) open(ctx context.Context) (idle func(), err error) {
	sess := t.sess
	if err := t.chooseAgain(); err != nil {
		return nil, err
	}
	// Prevent concurrent turns on the same session.
	sess.Lock()
	defer sess.Unlock()
	if sess.IsBusy() {
		return nil, protocol.NewError(protocol.ExecFailed, "session is busy", map[string]any{"session_id": t.params.SessionID})
	}
	// Snapshot history and todos for this turn (under lock).
	t.history = sess.CopyHistory()
	t.todos = sess.CopyTodos()
	t.planPath = sessionPlanPathLocked(sess, t.params.Mode)
	t.startsAt = len(t.history)
	if err := t.fillEmptyCheckpoint(); err != nil {
		return nil, err
	}
	// What came before this message, for the auto-router: taken before the
	// message itself joins the chat.
	t.earlier = earlierExchange(sess.UIMessages())
	sess.SetModelChoice(t.chosen.choice)
	// The session is this turn's alone now: a call an earlier one left running
	// — its core died — runs no more.
	sess.InterruptUnfinishedCalls()
	if t.resumed == nil {
		t.openNewLocked()
	} else {
		t.openResumedLocked()
	}
	t.record = newTurnRecord(sess, t.id)
	c := t.c
	t.record.save = func() { c.saveRunning(sess, t.id) }
	// Create a cancellable context for this turn and store its cancel in the session.
	turnCtx, cancel := context.WithCancel(ctx)
	t.ctx = turnCtx
	sess.SetCancel(cancel)
	sess.SetRunningTurn(t.id)
	// The message is on disk before the model is asked: the first snapshot of
	// the turn itself comes with its first step, which can be minutes away.
	if err := sess.Snapshot(t.c.workspaceRoot); err != nil {
		fmt.Fprintf(os.Stderr, "core: session %s snapshot failed: %v\n", sess.ID, err)
	}
	// What the user sends while this turn works (session.interject) waits
	// here for the agent's next step.
	t.interjections = sess.BeginInterjections()

	return func() {
		// A message the turn never took (a cancel, an error, the step limit)
		// is the client's to send again: it knows what it sent and which of
		// those the user_message events confirmed.
		sess.EndInterjections()
		sess.Lock()
		sess.ClearCancel()
		sess.Unlock()
		cancel()
	}, nil
}

// openNewLocked opens the turn of a new message. The caller holds the
// session's lock.
func (t *sessionTurn) openNewLocked() {
	t.placeMessageLocked(t.params.Content, t.params.Attachments)
	// Record where this user turn's agent output will begin. This is the only
	// link between the UI projection and the LLM history: the agent builds a
	// fresh system+user+history slice per request (agent_step.go), so the
	// prompt just appended to the UI is never appended to History, and the
	// agent does inject synthetic role=user messages mid-run. Recorded at
	// turn *start* rather than turn end because OnStepHistory (listen) replaces
	// History with partial-turn content — a turn-end computation would be
	// wrong for every turn during which a mid-turn snapshot fired.
	t.sess.AppendTurnStart(t.startsAt)
	// The user's message opens the turn in History. The agent rebuilds the
	// current query into every request, but nothing else kept it, so the next
	// turn saw only the model's replies — "use the name I gave you" had no name
	// to use. Same <user_query> wrapping as the prompt, which is also what
	// compaction reads to carry the user's words into its checkpoint. The turn
	// start recorded above points at this message, so rewind and fork cut the
	// question together with its answer.
	t.history = append(t.history, llm.Message{
		Role:    llm.RoleUser,
		Content: promptpkg.UserQueryBlock(t.query),
	})
}

// fillEmptyCheckpoint gives a checkpoint without a history the one its turn
// began from. An older core kept none until the turn's first step was done,
// and going on from nothing would write nothing over the session's conversation.
// It can be told only while the session still ends where the turn began;
// otherwise the resume is refused and the session is left as it is.
func (t *sessionTurn) fillEmptyCheckpoint() error {
	if t.resumed == nil || len(t.resumed.History) > 0 {
		return nil
	}
	start, asked := t.recorded.TurnStart, promptpkg.UserQueryBlock(t.query)
	var note []llm.Message
	if n := len(t.history); start == n-2 && strings.HasPrefix(t.history[start+1].Content, pendingNoteOpen) {
		// The turn was told of the edits that waited when it began (prepare).
		note = t.history[start+1:]
	}
	if end := start + len(note); end != len(t.history) && (end != len(t.history)-1 || t.history[start].Content != asked) {
		return protocol.NewError(protocol.InvalidParams, fmt.Sprintf("resume %q: its checkpoint has no conversation and the chat has changed since; there is nothing to resume", t.id), nil)
	}
	t.resumed.History = append(append([]llm.Message(nil), t.history[:start]...), llm.Message{Role: llm.RoleUser, Content: asked})
	t.resumed.History = append(t.resumed.History, note...)
	if source := taintOfOlder(t.resumed); source != "" {
		t.recorded.Tainted = source
	}
	return nil
}

// openResumedLocked opens a turn its core did not finish. Its message and its
// boundary went in when it began; a crash before a snapshot took them leaves
// the chat without its question, so they are put back. The history is the
// checkpoint's, restored once the task runner exists (prepare). The caller
// holds the session's lock.
func (t *sessionTurn) openResumedLocked() {
	t.startsAt = t.recorded.TurnStart
	if t.place = turnMessageLocked(t.sess, t.id, t.recorded.UIText); t.place < 0 {
		t.placeMessageLocked(t.recorded.UIText, nil)
		t.sess.AppendTurnStart(t.startsAt)
	}
	t.sess.AppendUIMessage(sessionfile.UIMessage{Role: "system", SystemKind: "info", TurnID: t.id, Text: "the turn was resumed from its checkpoint"})
}

// placeMessageLocked puts the person's message into the chat, which is named
// after its first one. The caller holds the session's lock.
func (t *sessionTurn) placeMessageLocked(text string, atts []MessageAttachment) {
	row := buildUserUIMessage(text, atts)
	row.TurnID = t.id
	t.place = len(t.sess.UIMessages())
	t.sess.AppendUIMessage(row)
	if t.sess.Title() == "" {
		t.sess.SetTitle(sessionfile.TitleFromUIMessages(t.sess.UIMessages()))
	}
}

// announce puts the record between the turn and its client — every
// notification of the turn passes it, once — and tells the client where its
// message is: it can be rewound to and branched from at once.
func (t *sessionTurn) announce() {
	t.params.OnEvent = t.record.tee(t.params.OnEvent)
	t.params.OnEvent(wire.NotifyAgentEvent, t.envelope().stamp(wire.AgentEvent{
		Type: wire.EventTurnStarted,
		Data: wire.TurnStarted{TurnID: t.id, UIMessageIndex: t.place},
	}, nil))
}

// endRecord ends the answer in the chat, with the reason when it stopped short,
// and saves it. A turn that got as far as finish has both by then.
func (t *sessionTurn) endRecord(err error) {
	if t.finishRecord(err) {
		t.c.saveSession(t.sess, "at the end of the turn")
	}
}

func (t *sessionTurn) finishRecord(err error) (first bool) {
	// A turn that broke as Stop was on its way has a reason worth reading.
	stopped := t.ctx.Err() != nil && saysCancelled(err)
	if err != nil {
		err = turnFailure(err)
	}
	return t.record.finish(err, stopped)
}

// begin enters the core's shared state and starts the session's own turn on it.
//
// Same staging contract as AgentRun: tools stage write/edit there; params.Apply
// commits at end and unlocks bash. runMu is held shared — turns of different
// sessions run at once. The config and the client are the ones published now,
// for the whole turn, with the chat's own model in their place when it has one.
func (t *sessionTurn) begin() (leave func(), err error) {
	leave, err = t.c.enterTurn(t.ctx)
	if err != nil {
		return nil, err
	}
	said := func(s *string) bool { return s != nil && strings.TrimSpace(*s) != "" }
	named := said(t.params.Provider) || said(t.params.Model)
	c, err := t.c.pinned().forChat(t.ctx, t.chosen, named)
	if err != nil {
		leave()
		return nil, err
	}
	if named {
		// They ask for this provider now, so that another one answers is news.
		t.sess.SetSwitched(nil)
	}
	t.c = c
	t.turn = t.sess.Turn(t.c.tools)
	t.turn.Begin(t.params.Apply, t.params.SessionID, memory.ConfigFrom(t.c.cfg.Memory), t.c.cfg.MayEmbed)
	return leave, nil
}

// prepare readies the agent: what it is told of the edits still waiting for
// the user, the turn's checkpoint, the launch and what listens to it.
//
// The launch gets the request's context: session.cancel ends the turn, and a
// turn is not half-prepared.
func (t *sessionTurn) prepare(ctx context.Context) error {
	t.news = t.c.newPendingNews(t.sess, t.turn)
	if t.resumed == nil {
		// Inside this turn, after the message that opens it: a rewind to the
		// message takes the note away with everything that followed.
		if note := t.c.pendingEditsNote(t.turn, t.params.Apply); note != "" {
			t.history = append(t.history, llm.Message{Role: llm.RoleUser, Content: note})
		}
	}
	t.newCheckpoint()

	launch, err := t.c.prepareAgentLaunch(ctx, t.launchSpec())
	if err != nil {
		return err
	}
	t.launch = launch
	// The mode the router chose is the turn's: a resumed turn does not route
	// again.
	t.ck.setMode(launch.EffectiveMode)
	t.record.setAgent(firstNonEmpty(t.params.Mode, launch.EffectiveMode), firstNonEmpty(launch.Opts.ModelLabel, t.c.cfg.LLM.Model))
	t.ck.setTasks(launch.TaskRunner)
	launch.Opts.OnTaint = t.ck.readUntrusted
	if t.access != "" {
		launch.Opts.Tainted = string(t.recorded.Tainted)
	}
	if t.resumed != nil {
		// The session keeps its staged edits as pending ones, and between the
		// crash and the resume the user may have accepted or discarded some, or
		// sent another message: the edits are the session's, and only which of
		// them are this turn's own is the checkpoint's to say.
		if !t.resumed.StagedInSession {
			// The session never got them.
			t.turn.RestoreStaged(ownEdits(t.resumed.Staged))
			t.c.keepPending(t.sess)
		}
		t.turn.Overlay().OwnStaged(stagedFromCheckpoint(t.resumed.Staged))
		// The tasks it starts again are this turn's: they write into its
		// overlay and ask its client.
		ctx := launch.RunContext(tools.WithTurn(t.ctx, t.turn))
		t.history = resumeHistory(ctx, t.resumed, len(t.turn.PendingOps()), launch.TaskRunner)
	}
	t.listen()
	return nil
}

// neverRan ends the checkpoint of a turn that got no further than its launch,
// or it would say for ever that the turn runs. A refused resume leaves the
// record as it found it.
func (t *sessionTurn) neverRan(err error) {
	if t.resumed == nil {
		t.ck.finish(err)
	}
}

// ownEdits is what the turn itself staged. The edits it only carried were in
// the session before it began.
func ownEdits(staged []checkpoint.StagedFile) []fs.StagedSnapshot {
	var own []checkpoint.StagedFile
	for _, f := range staged {
		if !f.Carried {
			own = append(own, f)
		}
	}
	return stagedFromCheckpoint(own)
}

// newCheckpoint starts the turn's checkpoint: after each step and each change
// of the task graph, the history, the staged edits and the graph, for
// session.message{resume} after a crash (checkpoint.go).
func (t *sessionTurn) newCheckpoint() {
	if t.resumed == nil {
		checkpoint.Prune(t.c.workspaceRoot, checkpoint.MaxKeep-1)
	}
	p := t.params
	t.ck = newTurnCheckpoint(t.c.workspaceRoot, t.id, resumableParams{
		Query: t.query, Mode: p.Mode, Profile: p.Profile,
		Apply: t.startedWithApply(p.Apply), Backup: p.Backup, ApplyOutput: p.ApplyOutput,
		MaxSteps: p.MaxSteps, MaxInvalidRetries: p.MaxInvalidRetries, MaxPromptBytes: p.MaxPromptBytes,
		SessionID: p.SessionID, Access: recordedLevel(t.access), TurnStart: t.startsAt, UIText: p.Content,
		Tainted: t.recorded.Tainted,
	}, t.turn)
	t.ck.beforeSave = func() bool { return t.c.keepPending(t.sess) }
	if t.resumed != nil {
		t.ck.resumeFrom(t.resumed)
		return
	}
	// The conversation and the message that opens the turn: one that ends before
	// its first step is done goes on from here, not from nothing.
	// On disk before the model is asked: its first answer can be minutes away.
	t.ck.openWith(t.history)
	t.ck.save()
}

func (t *sessionTurn) launchSpec() agentLaunchSpec {
	p := t.params
	return agentLaunchSpec{
		Mode:                p.Mode,
		Profile:             p.Profile,
		PlanPath:            t.planPath,
		SessionID:           p.SessionID,
		Query:               t.query,
		Earlier:             t.earlier,
		Apply:               p.Apply,
		Backup:              p.Backup,
		AllowExec:           p.AllowExec,
		Access:              t.access,
		AllowBrowser:        p.AllowBrowser,
		Debug:               t.c.debug,
		MaxSteps:            p.MaxSteps,
		MaxInvalidRetries:   p.MaxInvalidRetries,
		MaxPromptBytes:      p.MaxPromptBytes,
		InitialTodos:        t.todos,
		AutoSessionMemory:   t.c.cfg.Agent.ResolvedAutoSessionMemory(),
		UsageLabel:          "session.turn",
		OnEvent:             p.OnEvent,
		EventEnvelope:       t.envelope(),
		PermissionRequester: p.PermissionRequester,
		QuestionAsker:       p.QuestionAsker,
		Session:             t.sess,
		Resumed:             leftUnfinished(t.resumed),
		Attachments:         p.Attachments,
		UserImages:          t.images,
		Multimodal:          len(t.images) > 0,
		OnGraphChange:       t.ck.graphChanged,
	}
}

func (t *sessionTurn) envelope() EventEnvelope {
	return EventEnvelope{SessionID: t.params.SessionID, TurnID: t.id}
}

// listen has the session follow the run: its todos, its pending edits and its
// history are saved as they change, and what the user says meanwhile is handed
// to the agent.
func (t *sessionTurn) listen() {
	c, sess, opts := t.c, t.sess, &t.launch.Opts

	// Persist todos as soon as todowrite succeeds so a crash / cancel mid-turn
	// (or reopen before SessionMessage returns) does not lose the checklist.
	// The pending edits likewise, at every event that reports them.
	innerOnEvent := opts.OnEvent
	opts.OnEvent = func(ev agent.AgentEvent) {
		if ev.Stream.Kind == llm.StreamEventPendingOps {
			ev = t.news.observe(ev)
		}
		if innerOnEvent != nil {
			innerOnEvent(ev)
		}
		// Once the chat shows the checklist, which the snapshot is to have too.
		if ev.Stream.Kind == llm.StreamEventTodosUpdated {
			persistSessionTodos(c.workspaceRoot, sess, ev.Stream.Content)
		}
	}

	// Mid-turn history persistence (resilience audit P2): snapshot the
	// accumulated agent history after tool steps (throttled) so a crash or
	// kill mid-turn loses at most a few seconds of LLM work instead of the
	// whole turn. persistSessionTurn (finish) remains authoritative at turn
	// end. OnStepHistory is invoked synchronously from the single agent-loop
	// goroutine, so lastStepPersist needs no lock.
	const stepPersistInterval = 5 * time.Second
	var lastStepPersist time.Time
	// The throttle is safe against the rewrite flag: it can only skip a write,
	// and the flag is cumulative for the turn, so the next tick that does write
	// still carries it.
	opts.OnStepHistory = func(step int, hist []llm.Message, rewritten bool) {
		t.ck.stepHistory(step, hist, rewritten)
		if time.Since(lastStepPersist) < stepPersistInterval {
			return
		}
		lastStepPersist = time.Now()
		persistMidTurnHistory(c.workspaceRoot, sess, hist, rewritten)
	}

	opts.Interjections = func(final bool) []string {
		return takeInterjections(t.interjections.Drain(final), t.params.OnEvent, t.envelope())
	}
}

// run is the agent's run, with the run in another mode the user may approve at
// its end. The error is only that it could not begin; how it ended is runErr.
func (t *sessionTurn) run() error {
	ctx := t.launch.RunContext(tools.WithTurn(t.ctx, t.turn))
	var err error
	// A mode switch the user approved continues as another agent run the user
	// did not ask for by name; a message sent during it goes as the next turn.
	t.out, t.res, t.runErr, err = t.c.runLaunched(ctx, t.launch, t.ck, t.params.OnEvent, t.history, t.query, func() { t.sess.EndInterjections() })
	t.runErr = heldFallback(t.runErr)
	return err
}

// finish records how the run ended, a failed one too: its outcome and
// checkpoint, what it spent, and the session's new state.
func (t *sessionTurn) finish(ctx context.Context) {
	c, sess, launch := t.c, t.sess, t.launch
	launch.noteOutcome(t.res, t.runErr)
	t.ck.finish(t.runErr)
	// After the checkpoint, which records what was still running so a resume
	// starts it again: a task that committed its edits once the pending ones
	// were taken stock of would leave them staged with nobody told.
	launch.closeTasks()
	finalizeAgentUsage(launch.Usage, c.workspaceRoot)

	// Accumulate this turn's spend into the session before the snapshot so
	// clients (VS Code, TUI reopen) see the running total.
	if _, _, _, _, turnCost := launch.Usage.Total(); turnCost > 0 {
		sess.Lock()
		sess.SetCostUSD(sess.CostUSD() + turnCost)
		sess.Unlock()
	}

	// The answer is whole before the snapshot that keeps it.
	t.finishRecord(t.runErr)

	// Always persist whatever history we have — including failed turns.
	// Previously err != nil skipped ReplaceHistory, so TUI reopen showed the
	// chat (ui_sync) while agent history was empty and the model re-explored.
	c.persistSessionTurn(sess, t.out, t.res, launch.Opts.PlanPath, launch.Profile, t.applyOutput)
	if ev, ok := t.news.closing(); ok {
		launch.Opts.OnEvent(ev)
	}

	// turn_end fires for failed turns too: an audit or notification hook that
	// only ever hears about successes reports a quiet day when the turn died.
	c.fireLifecycleHook(tools.WithTurn(ctx, t.turn), hooks.EventTurnEnd, t.params.SessionID, turnEndPayload(t.res, t.runErr))
}

// result is the turn's answer.
func (t *sessionTurn) result(ctx context.Context) (*SessionMessageResult, error) {
	if t.runErr != nil {
		return nil, t.runErr
	}
	c, res, launch := t.c, t.res, t.launch
	if res == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "agent returned nil result", nil)
	}

	memoryStatus := c.maybeAutoSummaryMemory(launch.prep.watchSwitch(ctx), t.sess.ID, t.out, res)

	out := &SessionMessageResult{
		TurnID:           t.id,
		Memory:           memoryStatus,
		Steps:            res.Steps,
		Applied:          res.Applied,
		Patches:          res.Patches,
		Ops:              res.Ops,
		ApplyResponse:    res.ApplyResponse,
		SwitchToBuild:    res.SwitchToMode == agent.ModeBuild,
		Todos:            res.Todos,
		PlanPath:         launch.Opts.PlanPath,
		Usage:            usageSnapshotFrom(launch.Usage),
		SessionCostUSD:   t.sess.CostUSD(),
		EffectiveMode:    launch.EffectiveMode,
		RoutedFrom:       launch.routedFrom(),
		StopReason:       res.StopReason,
		MaxStepsExceeded: res.MaxStepsExceeded,
		OpenTodos:        countOpenTodoItems(res.Todos),
		RuleSuggestion:   ruleSuggestionPayload(res.RuleSuggestion),
	}
	if out.StopReason == "" {
		if res.MaxStepsExceeded {
			out.StopReason = "max_steps"
		} else if out.OpenTodos > 0 {
			out.StopReason = "partial"
		} else {
			out.StopReason = "completed"
		}
	}
	path, exported, err := t.exportPatch(c, t.params.PatchPath, res)
	if err != nil {
		return nil, err
	}
	if exported {
		out.PatchPath, out.Applied = path, false
	}
	return out, nil
}

// applyToSession makes req the turn the checkpoint recorded, keeping the
// request's consent and callbacks; the message is the one the chat showed.
func (p resumableParams) applyToSession(req SessionMessageParams) SessionMessageParams {
	req.Content = p.UIText
	req.Mode = p.Mode
	req.Profile = p.Profile
	req.Apply = req.Apply && p.Apply
	req.Backup = req.Backup || p.Backup
	req.ApplyOutput = p.ApplyOutput
	req.MaxSteps = p.MaxSteps
	req.MaxInvalidRetries = p.MaxInvalidRetries
	req.MaxPromptBytes = p.MaxPromptBytes
	req.Attachments = nil
	return req
}

// turnMessageLocked finds the resumed turn's message in the session's chat, -1
// when the crash came before a snapshot took it. A row from before rows carried
// their turn is the last message, saying the same. The caller holds the
// session's lock.
func turnMessageLocked(sess *coresession.Session, id, text string) int {
	msgs := sess.UIMessages()
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role != "user" {
			continue
		}
		if msgs[i].TurnID == id || (msgs[i].TurnID == "" && strings.TrimSpace(msgs[i].Text) == strings.TrimSpace(text)) {
			return i
		}
		break
	}
	return -1
}

// claimSession takes the session's cross-process turn lock: a detached core may
// still be finishing a turn on it, and two parallel agents would burn tokens
// twice and race on the snapshot file. Whatever rewrites the history claims it.
// The session is looked up once the lock is ours: before that the core that
// held it may still have been saving the answer.
func (c *Core) claimSession(id string) (sess *coresession.Session, release func(), err error) {
	// One that does not exist leaves no lock behind.
	if _, err := c.sessions.GetOrLoad(c.workspaceRoot, id); err != nil {
		return nil, nil, c.sessionError(id, err)
	}
	release, err = coresession.AcquireTurnLock(c.workspaceRoot, id)
	var active *coresession.TurnActiveError
	switch {
	case errors.As(err, &active):
		return nil, nil, c.sessionError(id, err)
	case err != nil:
		// Lock is advisory: a filesystem error must not block the turn.
		fmt.Fprintf(os.Stderr, "core: session %s turn lock: %v\n", id, err)
		release = func() {}
	}
	if sess, err = c.sessions.GetOrLoad(c.workspaceRoot, id); err != nil {
		release()
		return nil, nil, c.sessionError(id, err)
	}
	return sess, release, nil
}

// updateSession changes a session outside a turn and saves it, on top of what
// other cores wrote (coresession.Manager.Update).
func (c *Core) updateSession(id string, change func(*coresession.Session) error) error {
	return c.sessionError(id, c.sessions.Update(c.workspaceRoot, id, change))
}

// sessionError is err as the answer to a call about the session.
func (c *Core) sessionError(id string, err error) error {
	if err == nil {
		return nil
	}
	if _, ok := protocol.AsError(err); ok {
		return err
	}
	var active *coresession.TurnActiveError
	if errors.As(err, &active) {
		return sessionHeldError(id, active.PID)
	}
	return protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": id})
}

// sessionHeldError says who is at work on the session.
func sessionHeldError(id string, pid int) error {
	msg := "session is busy"
	if pid != os.Getpid() {
		msg = fmt.Sprintf("предыдущий ход этой сессии ещё завершается в фоновом процессе (pid %d) — подождите несколько секунд и повторите", pid)
	}
	return protocol.NewError(protocol.ExecFailed, msg, map[string]any{
		"session_id": id,
		"holder_pid": pid,
	})
}

// persistSessionTodos writes todowrite payload into the session snapshot.
// Best-effort: snapshot failures are logged and ignored (turn still continues).
func persistSessionTodos(workspaceRoot string, sess *coresession.Session, payload string) {
	if sess == nil || strings.TrimSpace(payload) == "" {
		return
	}
	var items []tools.TodoItem
	if err := json.Unmarshal([]byte(payload), &items); err != nil {
		return
	}
	sess.Lock()
	sess.SetTodos(items)
	if snapErr := sess.Snapshot(workspaceRoot); snapErr != nil {
		fmt.Fprintf(os.Stderr, "core: session %s mid-turn todo snapshot failed: %v\n", sess.ID, snapErr)
	}
	sess.Unlock()
}

// persistMidTurnHistory writes partial-turn history to disk so a crash mid-turn
// loses at most a few seconds of LLM work.
//
// On an APPENDING turn it deliberately does not touch the session's turn
// boundaries. The history it writes is a turn in progress, whose boundary
// SessionMessage already recorded when the turn started; appending here would
// invent a turn per tick, and recomputing here would place the current turn's
// boundary at the partial content's end.
//
// When rewritten is true the turn has replaced the history array wholesale —
// compaction, or the truncation fallback — and every recorded index now points
// into an array that no longer exists, so every entry is marked unknown, the
// same invalidation persistSessionTurn applies at turn end.
//
// Doing it here and not only at turn end is the whole point: a turn that
// rewrites at step 1 and is then killed never returns a *agent.Result, and by
// then this function has already written the new array to disk beside the old
// boundaries. Those boundaries usually survive the bounds check against the
// shortened array, so on the next load fork cuts at them silently and wrongly —
// the exact defect TurnStarts exists to prevent.
func persistMidTurnHistory(workspaceRoot string, sess *coresession.Session, hist []llm.Message, rewritten bool) {
	if sess == nil {
		return
	}
	sess.Lock()
	sess.ReplaceHistory(hist)
	if rewritten {
		sess.SetTurnStarts(sessionfile.MarkTurnStartsUnknown(sess.TurnStarts()))
	}
	snapErr := sess.Snapshot(workspaceRoot)
	sess.Unlock()
	if snapErr != nil {
		fmt.Fprintf(os.Stderr, "core: session %s mid-turn history snapshot failed: %v\n", sess.ID, snapErr)
	}
}

// persistSessionTurn writes the turn's history, todos and pending edits to the
// in-memory session and snapshots to disk. Safe to call after failed turns: a
// nil outHistory keeps the history there was, and what is pending comes from
// the turn's overlay, however the turn ended.
func (c *Core) persistSessionTurn(
	sess *coresession.Session,
	outHistory []llm.Message,
	res *agent.Result,
	planPath, profileName, applyOutput string,
) {
	if c == nil || sess == nil {
		return
	}
	sess.Lock()
	defer sess.Unlock()
	if outHistory != nil {
		// Full ReplaceHistory (not append-only): compaction may rewrite the prefix.
		sess.ReplaceHistory(outHistory)
		// ...and when the run says it did, the turn boundaries recorded
		// against the OLD array no longer describe this one. They are
		// bounds-checked downstream, so a stale index still cuts — which is
		// worse than not cutting at all: fork hands back a silently wrong
		// branch, and rewind (destructive and persisted) discards history a
		// correct cut would have kept. Marking them in the same locked
		// section that installs the rewritten history makes fork refuse
		// honestly and rewind fall back to its pre-boundary behaviour.
		// SessionCompact marks them the same way for the compaction it
		// drives itself (applyCompactedHistory); this covers the compaction
		// and truncation the agent performs mid-turn, which never reach it.
		//
		// EVERY existing entry is marked, not just this turn's. The agent's
		// mid-turn rewrite is not local to the current turn: compactHistory
		// replaces the array with a summary plus a tail, and the truncation
		// fallback drops entries off the FRONT (agent_run.go: the compaction
		// branch, both convergence-failure branches, and recoverFromOverflow).
		// Marking only the current turn would leave the earlier entries
		// in-range against the shortened array and therefore still cutting —
		// e.g. turns at 0/3/6 in a 9-message history, compacted to 4 messages:
		// entry 6 falls out of range and refuses, but entry 3 still "resolves"
		// into the summary, which is exactly the silently wrong branch this
		// rule exists to prevent.
		//
		// res == nil means we have NO information: every error return in the
		// agent loop yields (history, nil, err) — cancellation, an unreachable
		// LLM, a circuit breaker, a panic — and HistoryRewritten is stamped by
		// a defer that only fires on a non-nil result. The core persists a
		// failed turn's history deliberately (see the comment at the call
		// site), so a turn that compacted at step N and then died at step N+1
		// hands us a rewritten array with no way to learn that it was
		// rewritten. Marking is the conservative answer, and unlike the
		// clearing it replaces it costs only the turns already recorded: the
		// array keeps one slot per user turn, so the next turn's boundary
		// lands in the slot fork looks in and the session is forkable again
		// from there. An interrupted turn no longer ends forking for good.
		if res == nil || res.HistoryRewritten {
			sess.SetTurnStarts(sessionfile.MarkTurnStartsUnknown(sess.TurnStarts()))
		}
	}
	if res != nil {
		sess.SetTodos(res.Todos)
	}
	sess.SyncPending()
	if planPath != "" {
		sess.SetPlanPath(planPath)
	}
	if profileName != "" {
		sess.SetProfile(profileName)
	}
	if applyOutput != "" {
		sess.SetApplyOutput(applyOutput)
	}
	if snapErr := sess.Snapshot(c.workspaceRoot); snapErr != nil {
		fmt.Fprintf(os.Stderr, "core: session %s snapshot failed: %v\n", sess.ID, snapErr)
	}
}

func countOpenTodoItems(todos []tools.TodoItem) int {
	n := 0
	for _, t := range todos {
		switch t.Status {
		case tools.TodoPending, tools.TodoInProgress:
			n++
		}
	}
	return n
}

// SessionInterject hands a message to the session's running turn. The model
// takes it at its next step; Accepted is false when no turn is running or the
// running one is past its last look, and the client sends it as a turn.
func (c *Core) SessionInterject(params wire.SessionInterjectParams) (*wire.SessionInterjectResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	sess, err := c.sessions.Get(params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}
	id, ok := sess.Interject(params.Content)
	return &wire.SessionInterjectResult{Accepted: ok, ID: id}, nil
}

// takeInterjections tells the client that the messages the agent is taking
// reached the model; the turn's record puts them into the chat where they were
// said (uimodel.TurnRecorder).
func takeInterjections(items []coresession.Interjection, notify func(string, any), env EventEnvelope) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Content)
		notify(wire.NotifyAgentEvent, env.stamp(wire.AgentEvent{
			Type:    wire.EventUserMessage,
			Content: it.Content,
			Data:    wire.UserMessage{ID: it.ID},
		}, nil))
	}
	return out
}

// SessionCancel cancels the currently running turn in a session (no-op if idle).
func (c *Core) SessionCancel(params SessionCancelParams) error {
	if c == nil {
		return protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	sess, err := c.sessions.Get(params.SessionID)
	if err != nil {
		return protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}
	sess.Cancel()
	return nil
}
