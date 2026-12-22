package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/checkpoint"
	"github.com/orchestra/orchestra/internal/config"
	coresession "github.com/orchestra/orchestra/internal/core/session"
	"github.com/orchestra/orchestra/internal/hooks"
	"github.com/orchestra/orchestra/internal/memory"
	promptpkg "github.com/orchestra/orchestra/internal/prompt"
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/patch/patches"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// ── Session API ──────────────────────────────────────────────────────────────

// SessionStart creates or reopens a session and returns its canonical id.
func (c *Core) SessionStart(params SessionStartParams) (*SessionStartResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	id := strings.TrimSpace(params.SessionID)
	var s *coresession.Session
	var restored bool
	if id != "" {
		if !sessionfile.ValidID(id) {
			return nil, protocol.NewError(protocol.InvalidParams,
				"session_id may contain only letters, digits, '.', '_' and '-'", map[string]any{"session_id": id})
		}
		var err error
		s, err = c.sessions.LoadOrCreate(c.workspaceRoot, id)
		if err != nil {
			return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": id})
		}
		s.Lock()
		restored = sessionLooksRestoredLocked(s)
		s.Unlock()
	} else {
		s = c.sessions.Create()
	}
	c.fireLifecycleHook(context.Background(), hooks.EventSessionStart, s.ID, map[string]any{
		"restored":       restored,
		"workspace_root": c.workspaceRoot,
	})
	c.housekeep()
	out := &SessionStartResult{SessionID: s.ID, Restored: restored}
	if restored {
		out.ResumableTurnID = c.resumableTurnOf(s.ID)
	}
	return out, nil
}

const (
	// housekeepEvery is the least time between two housekeeping passes.
	housekeepEvery = 10 * time.Minute
	// sessionIdleUnload is how long a session sits untouched in memory
	// before it is dropped to its snapshot.
	sessionIdleUnload = 30 * time.Minute
)

// housekeep bounds what a core holds and what the project keeps (DATA-11):
// idle sessions leave memory, and the snapshot store is pruned to
// retention.sessions / retention.session_max_age_days. It runs on
// session.start, at most every housekeepEvery; the sessions this core holds
// are never pruned, so a session just started is safe.
func (c *Core) housekeep() {
	c.houseMu.Lock()
	if time.Since(c.lastHouse) < housekeepEvery {
		c.houseMu.Unlock()
		return
	}
	c.lastHouse = time.Now()
	c.houseMu.Unlock()

	c.sessions.EvictIdle(sessionIdleUnload)
	keep, maxAge := config.DefaultRetentionSessions, time.Duration(0)
	if c.cfg != nil {
		keep = c.cfg.Retention.Sessions
		maxAge = time.Duration(c.cfg.Retention.SessionMaxAgeDays) * 24 * time.Hour
	}
	protect := map[string]bool{}
	for _, id := range c.sessions.IDs() {
		protect[id] = true
	}
	removed, err := sessionfile.Prune(c.workspaceRoot, keep, maxAge, protect)
	if err != nil {
		fmt.Fprintf(os.Stderr, "core: session retention: %v\n", err)
	} else if len(removed) > 0 {
		fmt.Fprintf(os.Stderr, "core: session retention removed %d old session(s)\n", len(removed))
	}
}

// sessionLooksRestoredLocked reports whether a loaded session carries any
// durable state worth a TUI SessionGet (history, UI, todos, or plan path).
// Caller must hold sess.Lock.
func sessionLooksRestoredLocked(s *coresession.Session) bool {
	if s == nil {
		return false
	}
	return len(s.History) > 0 || len(s.UIMessages()) > 0 || len(s.CopyTodos()) > 0 || s.PlanPath() != ""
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

type SessionGetResult struct {
	SessionID  string                  `json:"session_id"`
	Title      string                  `json:"title,omitempty"`
	Model      string                  `json:"model,omitempty"`
	UIMessages []sessionfile.UIMessage `json:"ui_messages"`
	Todos      []tools.TodoItem        `json:"todos,omitempty"`
	PlanPath   string                  `json:"plan_path,omitempty"`
	CostUSD    float64                 `json:"cost_usd,omitempty"`
	HistoryLen int                     `json:"history_len"`
	HasPending bool                    `json:"has_pending,omitempty"`
	Restored   bool                    `json:"restored,omitempty"`
	// ExternalTurn is true while another core process (detached background
	// core) is still running a turn on this session. UIs should show a
	// neutral notice and poll session.get until it clears — the refreshed
	// history is picked up automatically.
	ExternalTurn bool `json:"external_turn,omitempty"`
	ExternalPID  int  `json:"external_pid,omitempty"`
	// Interrupted is true when a previous turn holder died mid-turn (stale
	// lock reclaimed). History is preserved up to the last persisted step.
	Interrupted bool `json:"interrupted,omitempty"`
}

// SessionGet returns the unified v2 session view for TUI reopen.
func (c *Core) SessionGet(params SessionGetParams) (*SessionGetResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	if strings.TrimSpace(params.SessionID) == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "session_id is empty", nil)
	}
	// Pick up snapshots written by a detached background core since we
	// last loaded this session.
	c.sessions.RefreshFromDiskIfNewer(c.workspaceRoot, params.SessionID)

	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}

	// Turn-lock state: is another process still finishing a turn here?
	externalTurn := false
	externalPID := 0
	interrupted := false
	if info, stale := coresession.CheckTurnLock(c.workspaceRoot, params.SessionID); info != nil {
		switch {
		case stale:
			// Holder died mid-turn. History is intact up to the last
			// persisted step (mid-turn snapshots); reclaim the lock.
			coresession.ClearStaleTurnLock(c.workspaceRoot, params.SessionID)
			interrupted = true
		case info.PID != os.Getpid():
			externalTurn = true
			externalPID = info.PID
		}
	}

	sess.Lock()
	defer sess.Unlock()
	ui := withToolArgs(sess.UIMessages(), sess.History)
	return &SessionGetResult{
		SessionID:    sess.ID,
		Title:        sess.Title(),
		Model:        sess.Model(),
		UIMessages:   ui,
		Todos:        sess.CopyTodos(),
		PlanPath:     sess.PlanPath(),
		CostUSD:      sess.CostUSD(),
		HistoryLen:   len(sess.History),
		HasPending:   sess.HasPending(),
		Restored:     sessionLooksRestoredLocked(sess),
		ExternalTurn: externalTurn,
		ExternalPID:  externalPID,
		Interrupted:  interrupted,
	}, nil
}

// withToolArgs fills a tool block saved without its arguments from the
// call of the same id in the history. A Claude turn's argument deltas named
// no call until 2026-10 and both hosts dropped them, so its blocks were saved
// bare: a reopened chat showed every subagent as "agent · Task". ui is a copy
// of the session's messages; the blocks it changes are copied too.
func withToolArgs(ui []sessionfile.UIMessage, history []llm.Message) []sessionfile.UIMessage {
	args := map[string]string{}
	for _, m := range history {
		for _, tc := range m.ToolCalls {
			if raw := tc.Function.Arguments.Raw(); tc.ID != "" && len(raw) > 0 {
				args[tc.ID] = string(raw)
			}
		}
	}
	if len(args) == 0 {
		return ui
	}
	fill := func(blocks []sessionfile.UIToolBlock) []sessionfile.UIToolBlock {
		var out []sessionfile.UIToolBlock
		for i, b := range blocks {
			a, ok := args[b.ID]
			if !ok || b.ID == "" || b.ArgsRaw != "" || b.ArgsPreview != "" {
				continue
			}
			if out == nil {
				out = append([]sessionfile.UIToolBlock(nil), blocks...)
			}
			out[i].ArgsRaw = a
		}
		if out == nil {
			return blocks
		}
		return out
	}
	for i := range ui {
		ui[i].ToolBlocks = fill(ui[i].ToolBlocks)
		if len(ui[i].Segments) == 0 {
			continue
		}
		segs := append([]sessionfile.UISegment(nil), ui[i].Segments...)
		for j := range segs {
			segs[j].Tools = fill(segs[j].Tools)
		}
		ui[i].Segments = segs
	}
	return ui
}

type SessionListResult struct {
	Sessions []sessionfile.Meta `json:"sessions"`
}

// SessionList returns session picker metadata from on-disk v2 snapshots.
func (c *Core) SessionList(_ SessionListParams) (*SessionListResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	metas, err := sessionfile.ListMeta(c.workspaceRoot)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	if metas == nil {
		metas = []sessionfile.Meta{}
	}
	return &SessionListResult{Sessions: metas}, nil
}

type SessionUISyncParams struct {
	SessionID  string                  `json:"session_id"`
	Title      string                  `json:"title,omitempty"`
	Model      string                  `json:"model,omitempty"`
	UIMessages []sessionfile.UIMessage `json:"ui_messages"`
	CostUSD    float64                 `json:"cost_usd,omitempty"`
}

// SessionUISync persists the TUI chat projection into the unified v2 snapshot.
func (c *Core) SessionUISync(params SessionUISyncParams) (*SessionUISyncResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	if strings.TrimSpace(params.SessionID) == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "session_id is empty", nil)
	}
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}
	sess.Lock()
	sess.SetTitle(params.Title)
	if strings.TrimSpace(params.Model) != "" {
		sess.SetModel(params.Model)
	}
	sess.SetUIMessages(params.UIMessages)
	if params.CostUSD > 0 {
		sess.SetCostUSD(params.CostUSD)
	}
	sess.LastActivity = time.Now()
	snapErr := sess.Snapshot(c.workspaceRoot)
	sess.Unlock()
	if snapErr != nil {
		return nil, protocol.NewError(protocol.ExecFailed, snapErr.Error(), map[string]any{"session_id": params.SessionID})
	}
	return &SessionUISyncResult{SessionID: params.SessionID, Saved: true}, nil
}

type SessionMessageParams struct {
	SessionID string `json:"session_id"`
	Content   string `json:"content"`
	// Resume continues a turn of this session its core did not finish — a
	// crash, a kill — from its checkpoint: the turn's id (session.message's
	// turn_id, session.start's resumable_turn_id) or "last". The turn is the
	// one the checkpoint recorded — its message, mode, apply — and content
	// may be empty; consent comes from this request. (ProtocolVersion 25.)
	Resume string `json:"resume,omitempty"`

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
func (c *Core) SessionMessage(ctx context.Context, params SessionMessageParams) (*SessionMessageResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	if strings.TrimSpace(params.SessionID) == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "session_id is empty", nil)
	}
	// A resumed turn is the turn its checkpoint recorded: its message, mode
	// and apply. The request brings only the consent (checkpoint.go).
	var resumed *checkpoint.Checkpoint
	var rp resumableParams
	if ref := strings.TrimSpace(params.Resume); ref != "" {
		cp, err := c.loadResumable(ref, params.SessionID)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(cp.Params, &rp); err != nil {
			return nil, protocol.NewError(protocol.InvalidParams, fmt.Sprintf("resume %q: %v", cp.RunID, err), nil)
		}
		if rp.PatchPath, err = c.resumedPatchPath(params.PatchPath, rp.PatchPath); err != nil {
			return nil, err
		}
		params = rp.applyToSession(params)
		resumed = cp
	}
	if strings.TrimSpace(params.Content) == "" && len(params.Attachments) == 0 {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "content is empty", nil)
	}
	if err := validateTurnInput(params.Content, params.Attachments); err != nil {
		return nil, err
	}
	if err := c.validateTurnMode(params.Mode); err != nil {
		return nil, err
	}

	imageParts, err := loadAttachmentImages(c.cfg, c.workspaceRoot, params.Attachments)
	if err != nil {
		return nil, err
	}
	agentQuery := rp.Query
	if resumed == nil {
		agentQuery = resolveTurnQuery(params.Content, params.Attachments, c.cfg != nil && c.cfg.LLM.Multimodal)
		agentQuery = enrichQueryWithImageHints(agentQuery, params.Attachments)

		// Before anything is spent: a user_prompt_submit hook may refuse the turn
		// or add context the model cannot know.
		agentQuery, err = c.applyUserPromptHooks(ctx, params.SessionID, agentQuery)
		if err != nil {
			return nil, err
		}
	}

	applyOutput, err := resolveApplyOutput(c.cfg, params.ApplyOutput, &params.Apply, &params.Backup)
	if err != nil {
		return nil, err
	}
	if err := c.checkPatchExport(applyOutput, params.PatchPath); err != nil {
		return nil, err
	}

	// A detached background core may have finished a turn and written a newer
	// snapshot since we loaded this session — pick it up before starting.
	c.sessions.RefreshFromDiskIfNewer(c.workspaceRoot, params.SessionID)

	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}

	// Cross-process turn lock: refuse to run a second turn on the same
	// session while a detached core is still finishing one — two parallel
	// agents would burn tokens twice and race on the snapshot file.
	releaseTurnLock, lockErr := coresession.AcquireTurnLock(c.workspaceRoot, params.SessionID)
	if lockErr != nil {
		var active *coresession.TurnActiveError
		if errors.As(lockErr, &active) {
			msg := "session is busy"
			if active.PID != os.Getpid() {
				msg = fmt.Sprintf("предыдущий ход этой сессии ещё завершается в фоновом процессе (pid %d) — подождите несколько секунд и повторите", active.PID)
			}
			return nil, protocol.NewError(protocol.ExecFailed, msg, map[string]any{
				"session_id": params.SessionID,
				"holder_pid": active.PID,
			})
		}
		// Lock is advisory: a filesystem error must not block the turn.
		fmt.Fprintf(os.Stderr, "core: session %s turn lock: %v\n", params.SessionID, lockErr)
		releaseTurnLock = func() {}
	}
	defer releaseTurnLock()

	// Prevent concurrent turns on the same session.
	sess.Lock()
	if sess.IsBusy() {
		sess.Unlock()
		return nil, protocol.NewError(protocol.ExecFailed, "session is busy", map[string]any{"session_id": params.SessionID})
	}
	// Snapshot history and todos for this turn (under lock).
	inHistory := sess.CopyHistory()
	inTodos := sess.CopyTodos()
	planPath := sessionPlanPathLocked(sess, params.Mode)
	turnStart := len(inHistory)
	// What came before this message, for the auto-router: taken before the
	// message itself joins the chat.
	earlier := earlierExchange(sess.UIMessages())
	if resumed == nil {
		sess.AppendUIMessage(buildUserUIMessage(params.Content, params.Attachments))
		// Record where this user turn's agent output will begin. This is the only
		// link between the UI projection and the LLM history: the agent builds a
		// fresh system+user+history slice per request (agent_step.go), so the
		// prompt just appended to the UI is never appended to History, and the
		// agent does inject synthetic role=user messages mid-run. Recorded at
		// turn *start* rather than turn end because OnStepHistory below replaces
		// History with partial-turn content — a turn-end computation would be
		// wrong for every turn during which a mid-turn snapshot fired.
		sess.AppendTurnStart(turnStart)
		// The user's message opens the turn in History. The agent rebuilds the
		// current query into every request, but nothing else kept it, so the next
		// turn saw only the model's replies — "use the name I gave you" had no name
		// to use. Same <user_query> wrapping as the prompt, which is also what
		// compaction reads to carry the user's words into its checkpoint. The turn
		// start recorded above points at this message, so rewind and fork cut the
		// question together with its answer.
		inHistory = append(inHistory, llm.Message{
			Role:    llm.RoleUser,
			Content: promptpkg.UserQueryBlock(agentQuery),
		})
	} else {
		// The turn's message and its boundary went in when the turn began;
		// a crash before a snapshot took them leaves the chat without its
		// question, so they are put back. The history is the checkpoint's,
		// restored below once the task runner exists.
		turnStart = rp.TurnStart
		if !sessionShowsTurnLocked(sess, rp.UIText) {
			sess.AppendUIMessage(buildUserUIMessage(rp.UIText, nil))
			sess.AppendTurnStart(turnStart)
		}
		sess.AppendUIMessage(sessionfile.UIMessage{Role: "system", SystemKind: "info", Text: "the turn was resumed from its checkpoint"})
	}
	// Create a cancellable context for this turn and store its cancel in the session.
	turnCtx, cancel := context.WithCancel(ctx)
	sess.SetCancel(cancel)
	// What the user sends while this turn works (session.interject) waits
	// here for the agent's next step.
	interjections := sess.BeginInterjections()
	sess.Unlock()

	// Ensure cancel and session state are cleaned up on exit.
	defer func() {
		// A message the turn never took (a cancel, an error, the step limit)
		// is the client's to send again: it knows what it sent and which of
		// those the user_message events confirmed.
		sess.EndInterjections()
		sess.Lock()
		sess.ClearCancel()
		sess.Unlock()
		cancel()
	}()

	// Same staging contract as AgentRun, on this session's own turn: tools
	// stage write/edit there; params.Apply commits at end and unlocks bash.
	// runMu is held shared — turns of different sessions run at once, and
	// only a change to the core's shared state waits for them.
	c.runMu.RLock()
	defer c.runMu.RUnlock()
	turn := sess.Turn(c.tools)
	turn.Begin(params.Apply, params.SessionID, memory.ConfigFrom(c.cfg.Memory))
	defer turn.End()

	// The turn's checkpoint: after each step and each change of the task
	// graph, the history, the staged edits and the graph, for
	// session.message{resume} after a crash (checkpoint.go). A resumed turn
	// keeps its id.
	turnID := NewTurnID()
	if resumed != nil {
		turnID = resumed.RunID
	} else {
		checkpoint.Prune(c.workspaceRoot, checkpoint.MaxKeep-1)
	}
	ck := newTurnCheckpoint(c.workspaceRoot, turnID, resumableParams{
		Query: agentQuery, Mode: params.Mode, Profile: params.Profile,
		Apply: params.Apply, Backup: params.Backup, ApplyOutput: params.ApplyOutput, PatchPath: params.PatchPath,
		MaxSteps: params.MaxSteps, MaxInvalidRetries: params.MaxInvalidRetries, MaxPromptBytes: params.MaxPromptBytes,
		SessionID: params.SessionID, TurnStart: turnStart, UIText: params.Content,
	}, turn)
	if resumed != nil {
		ck.resumeFrom(resumed)
	}

	launch, err := c.prepareAgentLaunch(ctx, agentLaunchSpec{
		Mode:                params.Mode,
		Profile:             params.Profile,
		PlanPath:            planPath,
		SessionID:           params.SessionID,
		Query:               agentQuery,
		Earlier:             earlier,
		Apply:               params.Apply,
		Backup:              params.Backup,
		AllowExec:           params.AllowExec,
		AllowBrowser:        params.AllowBrowser,
		Debug:               c.debug,
		MaxSteps:            params.MaxSteps,
		MaxInvalidRetries:   params.MaxInvalidRetries,
		MaxPromptBytes:      params.MaxPromptBytes,
		InitialTodos:        inTodos,
		AutoSessionMemory:   c.cfg.Agent.ResolvedAutoSessionMemory(),
		UsageLabel:          "session.turn",
		OnEvent:             params.OnEvent,
		EventEnvelope:       EventEnvelope{SessionID: params.SessionID, TurnID: turnID},
		PermissionRequester: params.PermissionRequester,
		QuestionAsker:       params.QuestionAsker,
		Attachments:         params.Attachments,
		UserImages:          imageParts,
		Multimodal:          len(imageParts) > 0,
		OnGraphChange:       ck.graphChanged,
	})
	if err != nil {
		return nil, err
	}
	defer launch.Close()
	// The mode the router chose is the turn's: a resumed turn does not route
	// again.
	ck.setMode(launch.EffectiveMode)
	ck.setTasks(launch.TaskRunner)
	if resumed != nil {
		inHistory = restoreRun(turnCtx, resumed, turn, launch.TaskRunner)
	}

	// Persist todos as soon as todowrite succeeds so a crash / cancel mid-turn
	// (or reopen before SessionMessage returns) does not lose the checklist.
	innerOnEvent := launch.Opts.OnEvent
	launch.Opts.OnEvent = func(ev agent.AgentEvent) {
		if ev.Stream.Kind == llm.StreamEventTodosUpdated {
			persistSessionTodos(c.workspaceRoot, sess, ev.Stream.Content)
		}
		if !params.Apply && ev.Stream.Kind == llm.StreamEventPendingOps {
			persistSessionPendingFromEvent(c.workspaceRoot, sess, ev.Stream.Content)
		}
		if innerOnEvent != nil {
			innerOnEvent(ev)
		}
	}

	// Mid-turn history persistence (resilience audit P2): snapshot the
	// accumulated agent history after tool steps (throttled) so a crash or
	// kill mid-turn loses at most a few seconds of LLM work instead of the
	// whole turn. persistSessionTurn below remains authoritative at turn end.
	// OnStepHistory is invoked synchronously from the single agent-loop
	// goroutine, so lastStepPersist needs no lock.
	const stepPersistInterval = 5 * time.Second
	var lastStepPersist time.Time
	// The throttle is safe against the rewrite flag: it can only skip a write,
	// and the flag is cumulative for the turn, so the next tick that does write
	// still carries it.
	launch.Opts.OnStepHistory = func(step int, hist []llm.Message, rewritten bool) {
		ck.stepHistory(step, hist, rewritten)
		if time.Since(lastStepPersist) < stepPersistInterval {
			return
		}
		lastStepPersist = time.Now()
		persistMidTurnHistory(c.workspaceRoot, sess, hist, rewritten)
	}

	env := EventEnvelope{SessionID: params.SessionID, TurnID: turnID}
	launch.Opts.Interjections = func(final bool) []string {
		return c.takeInterjections(sess, interjections.Drain(final), params.OnEvent, env)
	}

	ag, err := agent.New(launch.Custom.llmClient, c.validator, c.tools, launch.Opts)
	if err != nil {
		return nil, err
	}

	turnCtx = launch.RunContext(tools.WithTurn(turnCtx, turn))
	outHistory, res, err := ag.Run(turnCtx, inHistory, agentQuery)
	// A mode switch the user approved continues below as another agent run the user did
	// not ask for by name; a message sent during it goes as the next turn.
	sess.EndInterjections()
	if err == nil {
		outHistory, res, err = continueInSwitchedMode(turnCtx, launch, params.OnEvent, launch.Custom.llmClient, c.validator, c.tools, outHistory, res)
	}
	launch.noteOutcome(res, err)
	ck.finish(err)
	finalizeAgentUsage(launch.Usage, c.workspaceRoot)
	profileName := launch.Profile

	// Accumulate this turn's spend into the session before the snapshot so
	// clients (VS Code, TUI reopen) see the running total. TUI's ui_sync may
	// later overwrite with its own accumulated value — both track the same
	// per-turn usage, so last-writer-wins is fine.
	if _, _, _, _, turnCost := launch.Usage.Total(); turnCost > 0 {
		sess.Lock()
		sess.SetCostUSD(sess.CostUSD() + turnCost)
		sess.Unlock()
	}

	// Always persist whatever history we have — including failed turns.
	// Previously err != nil skipped ReplaceHistory, so TUI reopen showed the
	// chat (ui_sync) while agent history was empty and the model re-explored.
	c.persistSessionTurn(sess, outHistory, res, launch.Opts.PlanPath, profileName, applyOutput, params.Apply)

	// turn_end fires for failed turns too: an audit or notification hook that
	// only ever hears about successes reports a quiet day when the turn died.
	c.fireLifecycleHook(ctx, hooks.EventTurnEnd, params.SessionID, turnEndPayload(res, err))

	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "agent returned nil result", nil)
	}

	memoryStatus := c.maybeAutoSummaryMemory(ctx, sess.ID, outHistory, res)

	out := &SessionMessageResult{
		TurnID:           turnID,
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
		SessionCostUSD:   sess.CostUSD(),
		EffectiveMode:    launch.EffectiveMode,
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
	if strings.EqualFold(launch.RequestedMode, string(agent.ModeAgent)) && launch.EffectiveMode != "" {
		out.RoutedFrom = string(agent.ModeAgent)
	}
	if applyOutput == config.ApplyOutputPatch {
		path, werr := c.writeAgentPatch(params.PatchPath, res)
		if werr != nil {
			return nil, protocol.NewError(protocol.ExecFailed, werr.Error(), nil)
		}
		out.PatchPath = path
		out.Applied = false
	}
	return out, nil
}

// persistSessionTurn writes agent history (+ todos/pending when present) to the
// in-memory session and snapshots to disk. Safe to call after failed turns —
// empty outHistory is a no-op for ReplaceHistory only when nil; we still want
// to keep prior history if the agent returned nothing.
func persistSessionPendingFromEvent(workspaceRoot string, sess *coresession.Session, content string) {
	if sess == nil || strings.TrimSpace(content) == "" {
		return
	}
	var payload struct {
		Ops     []ops.AnyOp `json:"ops"`
		Applied bool        `json:"applied"`
	}
	if err := json.Unmarshal([]byte(content), &payload); err != nil {
		return
	}
	if payload.Applied || len(payload.Ops) == 0 {
		return
	}
	sess.Lock()
	sess.SetPending(payload.Ops)
	sess.Unlock()
	if snapErr := sess.Snapshot(workspaceRoot); snapErr != nil {
		fmt.Fprintf(os.Stderr, "core: session %s pending snapshot failed: %v\n", sess.ID, snapErr)
	}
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

// applyCompactedHistory installs a compacted history and marks every recorded
// turn boundary unknown.
//
// Compaction rewrites history wholesale — internal/agent/compact.go replaces
// the array with a summary plus a verbatim tail — so every index recorded
// before it points into an array that no longer exists. Keeping them would
// make fork and rewind cut at a position that means nothing; marking them
// makes fork refuse honestly and rewind fall back to its pre-boundary
// behaviour.
//
// Marked rather than cleared, because TurnStarts is positional: entry k
// describes user turn k+1 and is reached by counting user messages in the UI
// projection, which /compact does not touch. Clearing left the array
// permanently shorter than that count, so every turn AFTER the compaction
// failed to resolve too and the session lost forking for good. The slots stay,
// the turns the compaction ran under refuse by name, and the next turn appends
// a real boundary that resolves. See sessionfile.TurnStartUnknown.
func applyCompactedHistory(sess *coresession.Session, compacted []llm.Message) {
	if sess == nil {
		return
	}
	sess.ReplaceHistory(compacted)
	sess.SetTurnStarts(sessionfile.MarkTurnStartsUnknown(sess.TurnStarts()))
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

func (c *Core) persistSessionTurn(
	sess *coresession.Session,
	outHistory []llm.Message,
	res *agent.Result,
	planPath, profileName, applyOutput string,
	apply bool,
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
		if !apply && len(res.Ops) > 0 {
			sess.SetPending(res.Ops)
		} else {
			sess.SetPending(nil)
		}
	}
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

type SessionApplyPendingResult struct {
	Applied       bool                      `json:"applied"`
	ApplyResponse *tools.FSApplyOpsResponse `json:"apply_response,omitempty"`
	RemainingOps  []ops.AnyOp               `json:"remaining_ops,omitempty"`
}

type SessionDiscardPendingResult struct {
	Discarded    bool        `json:"discarded"`
	RemainingOps []ops.AnyOp `json:"remaining_ops,omitempty"`
}

// SessionDiscardPending drops staged overlay changes and session pending ops
// without writing to disk (VS Code / TUI "reject all"). With Paths set it
// drops only those files and leaves the rest of the turn pending, so a
// reviewer can throw away one bad edit without losing the good ones — the
// mirror of the Paths filter session.apply_pending already had.
func (c *Core) SessionDiscardPending(params SessionDiscardPendingParams) (*SessionDiscardPendingResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	if strings.TrimSpace(params.SessionID) == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "session_id is empty", nil)
	}
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}

	c.runMu.RLock()
	defer c.runMu.RUnlock()
	turn := sess.Turn(c.tools)

	sess.Lock()
	// With no Paths this returns (everything, nil) — the reject-all behaviour.
	dropped, remaining := filterPendingOpsByPaths(sess.CopyPending(), params.Paths)
	sess.SetPending(remaining)
	sess.Unlock()

	hadStaging := false
	if turn != nil {
		if len(params.Paths) > 0 {
			// Drop only the named files from the overlay; the others stay
			// staged so a later apply still has them.
			for _, p := range filterStagedPaths(turn.ListStagedPaths(), params.Paths) {
				hadStaging = true
				turn.UnstagePath(p)
			}
		} else {
			hadStaging = turn.HasStagedChanges()
			turn.ClearStaged()
		}
	}

	if snapErr := sess.Snapshot(c.workspaceRoot); snapErr != nil {
		fmt.Fprintf(os.Stderr, "core: session %s discard snapshot failed: %v\n", sess.ID, snapErr)
	}
	return &SessionDiscardPendingResult{
		Discarded:    len(dropped) > 0 || hadStaging,
		RemainingOps: remaining,
	}, nil
}

// SessionApplyPending applies ops stored from the last dry-run turn of the session.
func (c *Core) SessionApplyPending(ctx context.Context, params SessionApplyPendingParams) (*SessionApplyPendingResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	if strings.TrimSpace(params.SessionID) == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "session_id is empty", nil)
	}
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}

	sess.Lock()
	allPending := sess.CopyPending()
	sess.Unlock()

	c.runMu.RLock()
	defer c.runMu.RUnlock()
	turn := sess.Turn(c.tools)

	// The session's staging overlay is authoritative while it holds the
	// turn's edits; the pending ops in the snapshot are the fallback after a
	// core restart.
	if turn.HasStagedChanges() {
		return c.sessionApplyFromStaging(ctx, sess, turn, params, allPending)
	}

	pendingOps, remaining := filterPendingOpsByPaths(allPending, params.Paths)
	if len(pendingOps) == 0 {
		return &SessionApplyPendingResult{Applied: false}, nil
	}
	refreshPendingWriteHashes(c.workspaceRoot, pendingOps)

	resp, err := c.tools.FSApplyOps(ctx, tools.FSApplyOpsRequest{
		Ops:    pendingOps,
		Backup: params.Backup,
	})
	if err != nil {
		// Restore pending so the user can retry. Prepend original ops to any
		// newer ops that a concurrent turn may have added while we were applying.
		sess.Lock()
		newer := sess.TakePending()
		sess.SetPending(append(allPending, newer...))
		sess.Unlock()
		return nil, rpcApplyError(err)
	}

	sess.Lock()
	if len(params.Paths) > 0 {
		sess.SetPending(remaining)
	} else {
		sess.SetPending(nil)
	}
	sess.Unlock()

	if len(remaining) == 0 {
		turn.ClearStaged()
	} else {
		for _, op := range pendingOps {
			if p := strings.TrimSpace(op.Path); p != "" {
				turn.UnstagePath(p)
			}
		}
	}
	snapshotSettledPending(c.workspaceRoot, sess)

	return &SessionApplyPendingResult{
		Applied:       true,
		ApplyResponse: resp,
		RemainingOps:  remaining,
	}, nil
}

func (c *Core) sessionApplyFromStaging(
	ctx context.Context,
	sess *coresession.Session,
	turn *tools.Turn,
	params SessionApplyPendingParams,
	allPending []ops.AnyOp,
) (*SessionApplyPendingResult, error) {
	ctx = tools.WithTurn(ctx, turn)
	paths := turn.ListStagedPaths()
	if len(params.Paths) > 0 {
		paths = filterStagedPaths(paths, params.Paths)
	}
	if len(paths) == 0 {
		return &SessionApplyPendingResult{Applied: false}, nil
	}

	merged := &tools.FSApplyOpsResponse{
		Diffs:        make([]applier.FileDiff, 0, len(paths)),
		ChangedFiles: make([]string, 0, len(paths)),
	}
	for _, path := range paths {
		resp, err := c.tools.CommitStagedPath(ctx, path, params.Backup)
		if err != nil {
			return nil, rpcApplyError(err)
		}
		if resp == nil {
			continue
		}
		merged.Diffs = append(merged.Diffs, resp.Diffs...)
		merged.ChangedFiles = append(merged.ChangedFiles, resp.ChangedFiles...)
	}
	if len(merged.ChangedFiles) == 0 && len(merged.Diffs) == 0 {
		return &SessionApplyPendingResult{Applied: false}, nil
	}

	var remaining []ops.AnyOp
	sess.Lock()
	if len(params.Paths) > 0 {
		_, remaining = filterPendingOpsByPaths(allPending, params.Paths)
		sess.SetPending(remaining)
	} else {
		sess.SetPending(nil)
	}
	sess.Unlock()
	snapshotSettledPending(c.workspaceRoot, sess)

	return &SessionApplyPendingResult{
		Applied:       true,
		ApplyResponse: merged,
		RemainingOps:  remaining,
	}, nil
}

// snapshotSettledPending writes the session after its pending ops were
// settled. The chat reloads the review bar from the session file: cleared only
// in memory, the applied edits came back as pending — and could not be applied
// again, a created file being there now.
func snapshotSettledPending(workspaceRoot string, sess *coresession.Session) {
	if err := sess.Snapshot(workspaceRoot); err != nil {
		fmt.Fprintf(os.Stderr, "core: session %s apply snapshot failed: %v\n", sess.ID, err)
	}
}

func rpcApplyError(err error) error {
	if pe, ok := protocol.AsError(err); ok {
		return pe
	}
	return protocol.NewError(protocol.ExecFailed, err.Error(), nil)
}

// refreshPendingWriteHashes re-reads disk so stored pending ops match the current
// file before apply (session reload paths where overlay was cleared).
func refreshPendingWriteHashes(workspaceRoot string, pendingOps []ops.AnyOp) {
	root := strings.TrimSpace(workspaceRoot)
	if root == "" {
		return
	}
	for i := range pendingOps {
		wa := pendingOps[i].WriteAtomic
		if wa == nil {
			continue
		}
		rel := filepath.ToSlash(strings.TrimSpace(wa.Path))
		if rel == "" {
			continue
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		b, err := os.ReadFile(abs)
		if err != nil {
			if os.IsNotExist(err) {
				wa.Conditions.FileHash = ""
				wa.Conditions.MustNotExist = true
			}
			continue
		}
		wa.Conditions.MustNotExist = false
		wa.Conditions.FileHash = fsutil.ComputeSHA256(b)
	}
}

func filterStagedPaths(staged []string, paths []string) []string {
	if len(staged) == 0 || len(paths) == 0 {
		return staged
	}
	out := make([]string, 0, len(staged))
	for _, p := range staged {
		if pendingPathMatches(p, paths) {
			out = append(out, p)
		}
	}
	return out
}

func filterPendingOpsByPaths(all []ops.AnyOp, paths []string) (toApply, remaining []ops.AnyOp) {
	if len(all) == 0 {
		return nil, nil
	}
	if len(paths) == 0 {
		return append([]ops.AnyOp(nil), all...), nil
	}
	toApply = make([]ops.AnyOp, 0, len(all))
	remaining = make([]ops.AnyOp, 0)
	for _, op := range all {
		if pendingPathMatches(op.Path, paths) {
			toApply = append(toApply, op)
		} else {
			remaining = append(remaining, op)
		}
	}
	return toApply, remaining
}

func pendingPathMatches(opPath string, paths []string) bool {
	opPath = filepath.ToSlash(strings.TrimSpace(opPath))
	if opPath == "" {
		return false
	}
	for _, raw := range paths {
		p := filepath.ToSlash(strings.TrimSpace(raw))
		if p == "" {
			continue
		}
		if pendingPathsEqual(opPath, p) {
			return true
		}
	}
	return false
}

func pendingPathsEqual(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	a = filepath.ToSlash(a)
	b = filepath.ToSlash(b)
	if runtime.GOOS == "windows" {
		if strings.EqualFold(a, b) {
			return true
		}
	} else if a == b {
		return true
	}
	if strings.HasSuffix(a, "/"+b) || strings.HasSuffix(b, "/"+a) {
		return true
	}
	baseA := filepath.Base(a)
	baseB := filepath.Base(b)
	return baseA != "" && baseA == baseB
}

type SessionHistoryResult struct {
	SessionID string        `json:"session_id"`
	Messages  []llm.Message `json:"messages"`
}

// SessionHistory returns the accumulated history for a session.
func (c *Core) SessionHistory(params SessionHistoryParams) (*SessionHistoryResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	c.sessions.RefreshFromDiskIfNewer(c.workspaceRoot, params.SessionID)
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}
	sess.Lock()
	msgs := sess.CopyHistory()
	sess.Unlock()
	return &SessionHistoryResult{SessionID: params.SessionID, Messages: msgs}, nil
}

// SessionCompact forces ModeCompaction on the session LLM history and persists
// the sticky checkpoint (UIMessages untouched).
func (c *Core) SessionCompact(ctx context.Context, params SessionCompactParams) (*SessionCompactResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	sess, err := c.sessions.GetOrLoad(c.workspaceRoot, params.SessionID)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), map[string]any{"session_id": params.SessionID})
	}
	sess.Lock()
	if sess.IsBusy() {
		sess.Unlock()
		return nil, protocol.NewError(protocol.ExecFailed, "session is busy", map[string]any{"session_id": params.SessionID})
	}
	hist := sess.CopyHistory()
	sess.Unlock()
	if len(hist) == 0 {
		return &SessionCompactResult{SessionID: params.SessionID}, nil
	}

	launch, err := c.prepareAgentLaunch(ctx, agentLaunchSpec{
		Mode:   string(agent.ModeBuild),
		Apply:  false,
		Backup: true,
		Debug:  c.debug,
	})
	if err != nil {
		return nil, err
	}
	defer launch.Close()
	ag, err := agent.New(launch.Custom.llmClient, c.validator, c.tools, launch.Opts)
	if err != nil {
		return nil, protocol.NewError(protocol.ExecFailed, err.Error(), nil)
	}
	goal := strings.TrimSpace(params.Query)
	if goal == "" {
		goal = "Summarize the session so far"
	}
	before := len(hist)
	compacted, cerr := ag.CompactNow(launch.RunContext(ctx), goal, hist)
	if cerr != nil {
		return nil, protocol.NewError(protocol.ExecFailed, cerr.Error(), nil)
	}
	sess.Lock()
	applyCompactedHistory(sess, compacted)
	_ = sess.Snapshot(c.workspaceRoot)
	sess.Unlock()
	return &SessionCompactResult{
		SessionID:  params.SessionID,
		BeforeMsgs: before,
		AfterMsgs:  len(compacted),
	}, nil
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

// takeInterjections records the messages the agent is taking in the chat, in
// the place they were said, and tells the client each one reached the model.
// In the chat they are system rows (SystemKind "interjection"), not user
// ones: fork and rewind find a turn by counting user rows, and a message sent
// inside a turn does not start one.
func (c *Core) takeInterjections(sess *coresession.Session, items []coresession.Interjection, notify func(string, any), env EventEnvelope) []string {
	if len(items) == 0 {
		return nil
	}
	sess.Lock()
	for _, it := range items {
		sess.AppendUIMessage(sessionfile.UIMessage{Role: "system", SystemKind: "interjection", Text: it.Content})
	}
	sess.Unlock()
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Content)
		if notify != nil {
			notify(wire.NotifyAgentEvent, env.stamp(wire.AgentEvent{
				Type:    wire.EventUserMessage,
				Content: it.Content,
				Data:    wire.UserMessage{ID: it.ID},
			}, nil))
		}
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

// SessionClose cancels any running turn and removes the session.
func (c *Core) SessionClose(params SessionCloseParams) error {
	if c == nil {
		return protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	sess, sessErr := c.sessions.Get(params.SessionID)
	if sessErr == nil {
		// Ask the turn to stop and give it a chance to release the sidecar
		// handle before the disk delete below. Cancel does not wait for the
		// turn to unwind, so this is best-effort, not a guarantee.
		sess.Cancel()
	}

	// Disk first, and only drop in-memory state if it succeeded. The reverse
	// order — which this function used — removes the session from memory,
	// discovers it cannot remove it from disk, and reports success anyway, so
	// the session the caller was told was deleted resurrects on the next
	// restart. A live turn makes that reachable rather than theoretical: the
	// trajectory writer holds the sidecar open, Cancel does not wait for the
	// turn to unwind, and on Windows an open handle makes the removal fail.
	//
	// Failing before anything is destroyed leaves the session whole and the
	// error truthful, and the caller can retry once the turn ends.
	if err := coresession.DeleteSnapshot(c.workspaceRoot, params.SessionID); err != nil {
		return protocol.NewError(protocol.ExecFailed, err.Error(),
			map[string]any{"session_id": params.SessionID})
	}

	if sessErr == nil {
		c.sessions.Delete(params.SessionID)
	}
	// Session memory (turn digests, session notes) is useless without the
	// session — deleting it here keeps .orchestra/memory/sessions/ from
	// accumulating orphan files. filepath.Base guards against path escape
	// via a crafted session_id.
	if sid := filepath.Base(strings.TrimSpace(params.SessionID)); sid != "" && sid != "." && sid != string(filepath.Separator) {
		memDir := filepath.Join(c.workspaceRoot, ".orchestra", "memory", "sessions")
		_ = os.Remove(filepath.Join(memDir, sid+".md"))
		_ = os.Remove(filepath.Join(memDir, sid+".turns.md"))
	}
	return nil
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	SessionApplyPendingParams   = wire.SessionApplyPendingParams
	SessionCancelParams         = wire.SessionCancelParams
	SessionCloseParams          = wire.SessionCloseParams
	SessionCompactParams        = wire.SessionCompactParams
	SessionCompactResult        = wire.SessionCompactResult
	SessionDiscardPendingParams = wire.SessionDiscardPendingParams
	SessionGetParams            = wire.SessionGetParams
	SessionHistoryParams        = wire.SessionHistoryParams
	SessionListParams           = wire.SessionListParams
	SessionStartParams          = wire.SessionStartParams
	SessionStartResult          = wire.SessionStartResult
	SessionUISyncResult         = wire.SessionUISyncResult
)

// applyToSession makes req the turn the checkpoint recorded, keeping the
// request's consent and callbacks; the message is the one the chat showed.
func (p resumableParams) applyToSession(req SessionMessageParams) SessionMessageParams {
	req.Content = p.UIText
	req.Mode = p.Mode
	req.Profile = p.Profile
	req.Apply = p.Apply
	req.Backup = p.Backup
	req.ApplyOutput = p.ApplyOutput
	req.PatchPath = p.PatchPath
	req.MaxSteps = p.MaxSteps
	req.MaxInvalidRetries = p.MaxInvalidRetries
	req.MaxPromptBytes = p.MaxPromptBytes
	req.Attachments = nil
	return req
}

// sessionShowsTurnLocked reports whether the session's chat already ends
// with the resumed turn's message: its snapshot took the turn's start before
// the crash. The caller holds the session's lock.
func sessionShowsTurnLocked(sess *coresession.Session, text string) bool {
	msgs := sess.UIMessages()
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			return strings.TrimSpace(msgs[i].Text) == strings.TrimSpace(text)
		}
	}
	return false
}
