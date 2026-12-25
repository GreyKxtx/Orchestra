package rpcclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/jsonrpc"
	"github.com/orchestra/orchestra/protocol/wire"
)

// Config configures the spawn + initialize handshake.
type Config struct {
	Binary        string // path to the orchestra executable
	WorkspaceRoot string // project root for `--workspace-root`
	ProjectID     string // optional, passed to initialize
}

// Client wraps a running `orchestra core` subprocess.
type Client struct {
	// protocolVersion and capabilities are what the handshake settled on.
	protocolVersion int
	capabilities    wire.Capabilities

	cfg Config

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr io.ReadCloser

	rpc *jsonrpc.Client

	events chan Event
	// done is closed on Close. It unblocks any producer goroutine that is
	// blocked delivering a critical event into the (full) events channel,
	// so Close can safely wait for in-flight sends before closing events.
	done chan struct{}

	closeOnce sync.Once
	// sendMu serializes send() against Close(): senders hold RLock for the
	// whole delivery, Close takes Lock after closing done — guaranteeing no
	// goroutine can be mid-send when the events channel is closed (which
	// would panic with "send on closed channel").
	sendMu sync.RWMutex
	closed bool

	coalesceMu sync.Mutex
	coalesce   []Event // FIFO of merged deltas when events channel is saturated

	// reqMu guards correlation state for server-initiated requests
	// (permission/request, question/ask). Each in-flight request gets its
	// own id + response channel so a stale answer can never be delivered
	// to a different request.
	reqMu           sync.Mutex
	reqSeq          int64
	permWaiters     map[int64]chan PermissionDecision
	questionWaiters map[int64]chan []string

	// stopped: the last session.message was cancelled from here.
	stopped atomic.Bool
}

// PermissionDecision is the TUI answer to permission/request.
type PermissionDecision struct {
	Approved bool
	Always   bool
}

// Spawn starts the orchestra core subprocess and runs the initialize handshake.
// On any error during spawn or initialize, the subprocess is killed and the
// error is returned.
func Spawn(ctx context.Context, cfg Config) (*Client, error) {
	if cfg.Binary == "" {
		return nil, fmt.Errorf("rpcclient: Config.Binary is empty")
	}
	if cfg.WorkspaceRoot == "" {
		return nil, fmt.Errorf("rpcclient: Config.WorkspaceRoot is empty")
	}

	// Deliberately NOT exec.CommandContext (resilience audit P3): the core
	// must be able to outlive the TUI to finish an in-flight agent turn.
	// Closing stdin (Close) makes the core's Serve loop return; the core
	// finishes the running turn, persists session snapshots and exits on
	// its own. A ctx-bound command would hard-kill it mid-write instead.
	cmd := exec.Command(cfg.Binary, "core", "--workspace-root", cfg.WorkspaceRoot)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("rpcclient: stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("rpcclient: stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("rpcclient: stderr pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("rpcclient: start: %w", err)
	}

	c := &Client{
		cfg:             cfg,
		cmd:             cmd,
		stdin:           stdin,
		stdout:          stdout,
		stderr:          stderr,
		rpc:             jsonrpc.NewClient(stdout, stdin),
		events:          make(chan Event, 64),
		done:            make(chan struct{}),
		permWaiters:     map[int64]chan PermissionDecision{},
		questionWaiters: map[int64]chan []string{},
	}

	// Drain stderr to avoid pipe blocking. A panic here must never crash the
	// host process (the terminal would be left in raw/alt-screen mode).
	go func() {
		defer func() { _ = recover() }()
		buf := make([]byte, 4096)
		for {
			_, err := stderr.Read(buf)
			if err != nil {
				return
			}
		}
	}()

	c.rpc.SetNotificationHandler(c.handleNotification)
	c.rpc.SetRequestHandler(c.handleRequest)

	c.send(Event{Kind: EventConnecting})
	initResult, initErr := c.initialize(ctx, wire.InitializeParams{
		ProjectRoot:        cfg.WorkspaceRoot,
		ProjectID:          cfg.ProjectID,
		ProtocolVersion:    protocol.ProtocolVersion,
		MinProtocolVersion: protocol.MinProtocolVersion,
		OpsVersion:         protocol.OpsVersion,
		ToolsVersion:       protocol.ToolsVersion,
	})
	if initErr != nil {
		// Handshake failure: nothing valuable is running yet — hard-kill so
		// a broken core cannot linger in the background.
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = c.Close()
		return nil, fmt.Errorf("rpcclient: initialize: %w", initErr)
	}
	c.protocolVersion = initResult.ProtocolVersion
	c.capabilities = initResult.Capabilities
	c.send(Event{Kind: EventInitialized, LSPStatus: initResult.Health.LSPStatus})

	return c, nil
}

// initialize runs the handshake, asking for the range this client speaks.
// A core before ProtocolVersion 24 compares the version exactly and names
// its own in the refusal; when this client speaks that version too, it asks
// for exactly it, so the TUI of one release drives the core of the previous.
func (c *Client) initialize(ctx context.Context, params wire.InitializeParams) (wire.InitializeResult, error) {
	var res wire.InitializeResult
	err := c.rpc.Call(ctx, wire.MethodInitialize, params, &res)
	if v, ok := olderCoreVersion(err); ok {
		params.ProtocolVersion, params.MinProtocolVersion = v, 0
		res = wire.InitializeResult{}
		err = c.rpc.Call(ctx, wire.MethodInitialize, params, &res)
	}
	if err == nil && res.ProtocolVersion == 0 {
		// A core before v24 does not say which version it took: the one asked for.
		res.ProtocolVersion = params.ProtocolVersion
	}
	return res, err
}

// olderCoreVersion reads the refusal of a core that checks the protocol
// version exactly: its data names the core's version. ok is true when that
// version is one this client still speaks.
func olderCoreVersion(err error) (v int, ok bool) {
	var re *jsonrpc.RPCError
	if !errors.As(err, &re) || re.Code != protocol.ProtocolMismatch.RPCCode() {
		return 0, false
	}
	data, _ := re.Data.(map[string]any)
	switch n := data["core"].(type) {
	case float64: // JSON numbers decode as float64
		v = int(n)
	case int:
		v = n
	default:
		return 0, false
	}
	if v >= protocol.ProtocolVersion || v < protocol.MinProtocolVersion {
		return 0, false
	}
	return v, true
}

// ProtocolVersion is the version the handshake settled on.
func (c *Client) ProtocolVersion() int {
	if c == nil {
		return 0
	}
	return c.protocolVersion
}

// Capabilities is what the core said it serves. Empty for a core before
// ProtocolVersion 24.
func (c *Client) Capabilities() wire.Capabilities {
	if c == nil {
		return wire.Capabilities{}
	}
	return c.capabilities
}

// Events returns the channel of streaming events.
// Closed when the connection terminates (subprocess exit or Close).
func (c *Client) Events() <-chan Event {
	return c.events
}

// AgentRunOptions controls an agent.run or session.message call from the TUI.
type AgentRunOptions struct {
	Apply     bool
	AllowExec bool
	// Resume continues the session's interrupted turn from its checkpoint
	// (session.message resume, protocol 25): the turn's id or "last".
	Resume string
	// AllowBrowser gives the turn browser.* tools (protocol 19).
	AllowBrowser bool
	Profile      string
	Attachments  []RPCAttachment
}

// addTurnFlags puts the consent flags of a turn into agent.run or
// session.message params. allow_browser goes out only when on.
func addTurnFlags(params map[string]any, opts AgentRunOptions) {
	params["apply"] = opts.Apply
	params["backup"] = opts.Apply
	params["allow_exec"] = opts.AllowExec
	if opts.AllowBrowser {
		params["allow_browser"] = true
	}
}

// RPCAttachment mirrors core message attachment params.
type RPCAttachment struct {
	Path string `json:"path"`
	Kind string `json:"kind,omitempty"`
	MIME string `json:"mime,omitempty"`
	Name string `json:"name,omitempty"`
}

// SessionStartInfo is session.start's answer.
type SessionStartInfo struct {
	SessionID string `json:"session_id"`
	Restored  bool   `json:"restored"`
	// ResumableTurnID names the session's turn its core did not finish,
	// which SessionMessage with Resume continues (protocol 25).
	ResumableTurnID string `json:"resumable_turn_id"`
}

// SessionStart creates or reopens a core session.
func (c *Client) SessionStart(ctx context.Context, sessionID string) (SessionStartInfo, error) {
	params := map[string]any{}
	if strings.TrimSpace(sessionID) != "" {
		params["session_id"] = strings.TrimSpace(sessionID)
	}
	var res SessionStartInfo
	if err := c.rpc.Call(ctx, "session.start", params, &res); err != nil {
		return SessionStartInfo{}, err
	}
	if strings.TrimSpace(res.SessionID) == "" {
		return SessionStartInfo{}, fmt.Errorf("session.start returned empty session_id")
	}
	return res, nil
}

// SessionGetResult mirrors core.SessionGetResult.
type SessionGetResult struct {
	SessionID  string                  `json:"session_id"`
	Title      string                  `json:"title,omitempty"`
	Model      string                  `json:"model,omitempty"`
	UIMessages []sessionfile.UIMessage `json:"ui_messages"`
	Todos      []TodoItem              `json:"todos,omitempty"`
	PlanPath   string                  `json:"plan_path,omitempty"`
	CostUSD    float64                 `json:"cost_usd,omitempty"`
	HistoryLen int                     `json:"history_len"`
	// Pending is the edits that wait for the user's word, as a pending_ops
	// event has them (nil when none do, or from a core that only says so).
	Pending  *PendingOpsPayload `json:"pending,omitempty"`
	Restored bool               `json:"restored,omitempty"`
	// ExternalTurn: a detached background core is still finishing a turn on
	// this session. Interrupted: the previous turn holder died mid-turn.
	ExternalTurn bool `json:"external_turn,omitempty"`
	ExternalPID  int  `json:"external_pid,omitempty"`
	Interrupted  bool `json:"interrupted,omitempty"`
}

// SessionGet returns the unified v2 session view.
func (c *Client) SessionGet(ctx context.Context, sessionID string) (*SessionGetResult, error) {
	var res SessionGetResult
	if err := c.rpc.Call(ctx, "session.get", map[string]any{
		"session_id": sessionID,
	}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// SessionUISync has the core keep the TUI's own rows of the chat. rows is the
// chat as the TUI has it: the core takes its own rows in it for their place.
func (c *Client) SessionUISync(ctx context.Context, sessionID string, rows []sessionfile.UIMessage) error {
	params := map[string]any{
		"session_id":  sessionID,
		"ui_messages": rows,
	}
	var res map[string]any
	return c.rpc.Call(ctx, "session.ui_sync", params, &res)
}

// SessionRewindResult is the wire's (protocol/wire).
type SessionRewindResult = wire.SessionRewindResult

// SessionRewind truncates UI projection and LLM history to a user checkpoint.
func (c *Client) SessionRewind(ctx context.Context, sessionID string, uiMessageIndex int) (*SessionRewindResult, error) {
	var res SessionRewindResult
	err := c.rpc.Call(ctx, "session.rewind", map[string]any{
		"session_id":       sessionID,
		"ui_message_index": uiMessageIndex,
	}, &res)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// SessionForkResult is the wire's (protocol/wire).
type SessionForkResult = wire.SessionForkResult

// SessionFork branches a session at a user checkpoint, leaving the original intact.
func (c *Client) SessionFork(ctx context.Context, sessionID string, uiMessageIndex int) (*SessionForkResult, error) {
	var res SessionForkResult
	err := c.rpc.Call(ctx, "session.fork", map[string]any{
		"session_id":       sessionID,
		"ui_message_index": uiMessageIndex,
	}, &res)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// SessionMessage runs one agent turn in an existing session. Streaming events
// arrive via Events(). Replaces one-shot agent.run for multi-turn chat.
func (c *Client) SessionMessage(ctx context.Context, sessionID, query, mode string, opts AgentRunOptions) error {
	if strings.TrimSpace(sessionID) == "" {
		return fmt.Errorf("session_id is required")
	}
	params := map[string]any{
		"session_id": sessionID,
		"content":    query,
	}
	addTurnFlags(params, opts)
	if opts.Resume != "" {
		params["resume"] = opts.Resume
	}
	if mode != "" {
		params["mode"] = mode
	}
	if opts.Profile != "" {
		params["profile"] = opts.Profile
	}
	if len(opts.Attachments) > 0 {
		params["attachments"] = opts.Attachments
	}
	var result struct {
		Usage            *UsageTurnPayload  `json:"usage"`
		Todos            []TodoItem         `json:"todos"`
		StopReason       string             `json:"stop_reason"`
		MaxStepsExceeded bool               `json:"max_steps_exceeded"`
		OpenTodos        int                `json:"open_todos"`
		Memory           *MemoryNotePayload `json:"memory"`
		RuleSuggestion   *RuleSuggestion    `json:"rule_suggestion"`
	}
	err := c.rpc.Call(ctx, "session.message", params, &result)
	for wait := time.Now().Add(stoppingTurnWait); c.turnStopping(err) && time.Now().Before(wait) && ctx.Err() == nil; {
		time.Sleep(stoppingTurnRetry)
		err = c.rpc.Call(ctx, "session.message", params, &result)
	}
	c.stopped.Store(ctx.Err() != nil)
	if err != nil {
		c.send(Event{Kind: EventError, Err: FailureText(err)})
	} else {
		if result.Usage != nil {
			c.send(Event{Kind: EventTurnUsage, Usage: result.Usage})
		}
		if result.Memory != nil {
			c.send(Event{Kind: EventTurnMemory, Memory: result.Memory})
		}
		if result.RuleSuggestion != nil {
			c.send(Event{Kind: EventRuleSuggestion, RuleSuggestion: result.RuleSuggestion})
		}
		c.send(Event{
			Kind:       EventTurnTodos,
			Todos:      result.Todos,
			StopReason: result.StopReason,
			OpenTodos:  result.OpenTodos,
			Content:    result.StopReason,
		})
	}
	c.send(Event{Kind: EventAgentRunCompleted})
	return err
}

// A stopped call returns at once, and the turn it began takes a moment to
// end: the next message waits for that.
const (
	stoppingTurnWait  = 15 * time.Second
	stoppingTurnRetry = 100 * time.Millisecond
)

// turnStopping reports whether err only says that the turn stopped before this
// one has not ended yet.
func (c *Client) turnStopping(err error) bool {
	var re *jsonrpc.RPCError
	return c.stopped.Load() && errors.As(err, &re) && re.Message == "session is busy"
}

// FailureText is why a call failed, in the words the core gives (and records a
// failed turn with).
func FailureText(err error) string {
	var re *jsonrpc.RPCError
	const internal = -32603
	if errors.As(err, &re) && re.Code != internal && re.Message != "" {
		return re.Message
	}
	return err.Error()
}

// RespondRuleSuggestion answers a RuleSuggestion via lesson.rule_respond:
// accept puts s.RuleLine into the project's instructions, decline touches no
// file. The core clears the (dept, file, verify) repeat signal once that is
// done; after an error the rule is suggested again.
func (c *Client) RespondRuleSuggestion(ctx context.Context, accept bool, s RuleSuggestion) error {
	params := map[string]any{
		"accept":    accept,
		"dept":      s.Dept,
		"file":      s.File,
		"verify":    s.Verify,
		"rule_line": s.RuleLine,
	}
	return c.rpc.Call(ctx, "lesson.rule_respond", params, nil)
}

// AgentRun calls agent.run on the core (one-shot, no session history).
// Prefer SessionMessage for interactive TUI chat.
func (c *Client) AgentRun(ctx context.Context, query, mode string, opts AgentRunOptions) error {
	params := map[string]any{
		"query": query,
	}
	addTurnFlags(params, opts)
	if mode != "" {
		params["mode"] = mode
	}
	if len(opts.Attachments) > 0 {
		params["attachments"] = opts.Attachments
	}
	var result map[string]any
	err := c.rpc.Call(ctx, "agent.run", params, &result)
	if err != nil {
		c.send(Event{Kind: EventError, Err: err.Error()})
	}
	c.send(Event{Kind: EventAgentRunCompleted})
	return err
}

// WorkflowSummary is the wire's (protocol/wire).
type WorkflowSummary = wire.WorkflowSummary

// WorkflowList calls workflow.list on the core and returns the list.
func (c *Client) WorkflowList(ctx context.Context) ([]WorkflowSummary, error) {
	var res struct {
		Workflows []WorkflowSummary `json:"workflows"`
	}
	if err := c.rpc.Call(ctx, "workflow.list", map[string]any{}, &res); err != nil {
		return nil, err
	}
	return res.Workflows, nil
}

// WorkflowRunOptions controls a workflow.run call.
type WorkflowRunOptions struct {
	Apply        bool
	AllowExec    bool
	AllowWeb     bool
	AllowBrowser bool
}

// WorkflowRunResult is the wire's (protocol/wire).
type WorkflowRunResult = wire.WorkflowRunResult

// WorkflowRun invokes workflow.run on the core. Streaming stage events
// arrive via Events() (EventWorkflowStageStart / EventWorkflowStageDone).
func (c *Client) WorkflowRun(ctx context.Context, name, arguments string, opts WorkflowRunOptions) (*WorkflowRunResult, error) {
	params := map[string]any{
		"name":          name,
		"arguments":     arguments,
		"apply":         opts.Apply,
		"allow_exec":    opts.AllowExec,
		"allow_web":     opts.AllowWeb,
		"allow_browser": opts.AllowBrowser,
	}
	var res WorkflowRunResult
	if err := c.rpc.Call(ctx, "workflow.run", params, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// SkillSummary is the wire's (protocol/wire).
type SkillSummary = wire.SkillSummary

// SkillList calls skill.list on the core and returns the list.
func (c *Client) SkillList(ctx context.Context) ([]SkillSummary, error) {
	var res struct {
		Skills []SkillSummary `json:"skills"`
	}
	if err := c.rpc.Call(ctx, "skill.list", map[string]any{}, &res); err != nil {
		return nil, err
	}
	return res.Skills, nil
}

// SkillInvokeOptions controls a skill.invoke call.
type SkillInvokeOptions struct {
	AllowExec    bool
	AllowWeb     bool
	AllowBrowser bool
}

// SkillInvokeResult is the wire's (protocol/wire).
type SkillInvokeResult = wire.SkillInvokeResult

// SkillInvoke calls skill.invoke on the core.
func (c *Client) SkillInvoke(ctx context.Context, name, arguments string, opts SkillInvokeOptions) (*SkillInvokeResult, error) {
	params := map[string]any{
		"name":          name,
		"arguments":     arguments,
		"allow_exec":    opts.AllowExec,
		"allow_web":     opts.AllowWeb,
		"allow_browser": opts.AllowBrowser,
	}
	var res SkillInvokeResult
	if err := c.rpc.Call(ctx, "skill.invoke", params, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// ApplyOps sends the given ops to the core for application (no LLM re-run).
func (c *Client) ApplyOps(ctx context.Context, rawOps []map[string]any) error {
	params := map[string]any{
		"ops":    rawOps,
		"backup": true,
	}
	var result map[string]any
	return c.rpc.Call(ctx, "ops.apply", params, &result)
}

// SessionDiscardPending drops the session's pending edits, all of them or only
// the named files. They wait across messages, so a client that only forgot
// them would see them again after the next turn.
func (c *Client) SessionDiscardPending(ctx context.Context, sessionID string, paths []string) error {
	params := map[string]any{"session_id": strings.TrimSpace(sessionID)}
	if len(paths) > 0 {
		params["paths"] = paths
	}
	var result map[string]any
	return c.rpc.Call(ctx, "session.discard_pending", params, &result)
}

// ToolCall invokes a core tool synchronously (e.g. fs.delete for diff revert).
func (c *Client) ToolCall(ctx context.Context, tool string, input json.RawMessage) error {
	params := map[string]any{
		"name":  tool,
		"input": json.RawMessage(input),
	}
	var result map[string]any
	return c.rpc.Call(ctx, "tool.call", params, &result)
}

// coreDetachGrace is how long Close waits for the core subprocess to exit
// after stdin EOF before detaching (leaving it to finish in the background).
var coreDetachGrace = 2 * time.Second

// Close closes the subprocess stdin (EOF makes the core's Serve loop return)
// and waits briefly for it to exit. If the core is still busy — e.g. an agent
// turn is in flight — it is deliberately NOT killed: the core finishes the
// turn, persists session snapshots and exits on its own (resilience audit P3).
func (c *Client) Close() error {
	c.closeOnce.Do(func() {
		// Unblock producers first: any goroutine blocked in a critical-event
		// send selects on done and bails out.
		close(c.done)
		// Wait for all in-flight sends to finish, then flip closed so no new
		// send can touch the channel after this point.
		c.sendMu.Lock()
		c.closed = true
		c.sendMu.Unlock()

		// Deny all outstanding permission/question requests so the core-side
		// turn unwinds instead of waiting forever.
		c.failPendingRequests()

		_ = c.stdin.Close()
		if c.cmd != nil && c.cmd.Process != nil {
			exited := make(chan struct{})
			go func() {
				defer close(exited)
				_, _ = c.cmd.Process.Wait()
			}()
			select {
			case <-exited:
				// Fast path: idle core exits right after EOF.
			case <-time.After(coreDetachGrace):
				// Turn still running — detach. The core self-terminates once
				// the turn completes (Serve's dispatchWG drains, defers run).
			}
		}
		close(c.events)
	})
	return nil
}

// send delivers an event to the TUI. Coalescable stream deltas may be merged
// when the channel is saturated; every other event kind is delivered
// reliably (blocking until the consumer drains the channel or the client is
// closed) — losing e.g. EventAgentRunCompleted or EventPermissionRequest
// would wedge the UI or deadlock the agent turn.
func (c *Client) send(ev Event) {
	c.sendMu.RLock()
	defer c.sendMu.RUnlock()
	if c.closed {
		return
	}
	c.flushCoalesce()
	if c.trySend(ev) {
		return
	}
	if c.mergeCoalesce(ev) {
		return
	}
	// Critical event with a full channel: deliver pending deltas first so
	// ordering is preserved, then block on the event itself.
	c.drainCoalesceBlocking()
	select {
	case c.events <- ev:
	case <-c.done:
	}
}

func (c *Client) trySend(ev Event) bool {
	select {
	case c.events <- ev:
		return true
	default:
		return false
	}
}

// isCoalescable reports whether consecutive events of this kind can be merged
// into one without losing information.
func isCoalescable(k EventKind) bool {
	switch k {
	case EventMessageDelta, EventReasoningDelta, EventToolCallDelta, EventExecOutputChunk:
		return true
	}
	return false
}

// flushCoalesce pushes as many queued deltas as fit into the channel (FIFO).
func (c *Client) flushCoalesce() {
	c.coalesceMu.Lock()
	defer c.coalesceMu.Unlock()
	for len(c.coalesce) > 0 {
		select {
		case c.events <- c.coalesce[0]:
			c.coalesce = c.coalesce[1:]
		default:
			return
		}
	}
}

// drainCoalesceBlocking delivers every queued delta, blocking on a full
// channel. Used right before a blocking critical-event send.
func (c *Client) drainCoalesceBlocking() {
	for {
		c.coalesceMu.Lock()
		if len(c.coalesce) == 0 {
			c.coalesceMu.Unlock()
			return
		}
		pending := c.coalesce[0]
		c.coalesce = c.coalesce[1:]
		c.coalesceMu.Unlock()
		select {
		case c.events <- pending:
		case <-c.done:
			return
		}
	}
}

// mergeCoalesce appends ev to the delta queue, merging with the queue tail
// when kinds (and tool-call ids) match. Returns false for non-coalescable
// kinds — the caller must deliver those reliably.
func (c *Client) mergeCoalesce(ev Event) bool {
	if !isCoalescable(ev.Kind) {
		return false
	}
	c.coalesceMu.Lock()
	defer c.coalesceMu.Unlock()
	if n := len(c.coalesce); n > 0 {
		last := &c.coalesce[n-1]
		// Of one speaker: a subagent's words run beside the answer's.
		if last.Kind == ev.Kind && last.Step == ev.Step && last.TaskID == ev.TaskID && last.TurnID == ev.TurnID {
			switch ev.Kind {
			case EventMessageDelta, EventReasoningDelta, EventExecOutputChunk:
				last.Content += ev.Content
				return true
			case EventToolCallDelta:
				if last.ToolCallID == ev.ToolCallID {
					last.ArgsDelta += ev.ArgsDelta
					return true
				}
			}
		}
	}
	c.coalesce = append(c.coalesce, ev)
	return true
}

func (c *Client) handleNotification(method string, params json.RawMessage) {
	if ev, ok := DecodeNotification(method, params); ok {
		c.send(ev)
	}
}

// DecodeNotification reads a notification of the core; ok is false for one the
// TUI does not know or cannot read.
func DecodeNotification(method string, params json.RawMessage) (_ Event, ok bool) {
	switch method {
	case wire.NotifyAgentEvent:
		return decodeAgentEvent(params)
	case wire.NotifyExecOutputChunk:
		return decodeExecOutput(params)
	case string(EventWorkflowStageStart), string(EventWorkflowStageDone):
		var p WorkflowStagePayload
		if err := json.Unmarshal(params, &p); err != nil {
			return Event{}, false
		}
		return Event{Kind: EventKind(method), Stage: &p}, true
	}
	return Event{}, false
}

func decodeAgentEvent(params json.RawMessage) (Event, bool) {
	var p wire.AgentEvent
	if err := json.Unmarshal(params, &p); err != nil {
		return Event{}, false
	}
	ev := Event{
		Kind:                      EventKind(p.Type),
		Step:                      p.Step,
		SessionID:                 p.SessionID,
		TurnID:                    p.TurnID,
		Content:                   p.Content,
		ToolCallID:                p.ToolCallID,
		ToolCallName:              p.ToolCallName,
		ArgsDelta:                 p.ArgsDelta,
		Diagnostics:               p.Diagnostics,
		DurationMS:                p.DurationMS,
		TaskID:                    p.TaskID,
		SubagentType:              p.SubagentType,
		ChildStatus:               p.Status,
		Scope:                     strings.TrimSpace(p.Scope),
		WaitingFor:                p.WaitingFor,
		WaitingReason:             strings.TrimSpace(p.Reason),
		LessonPromoteSuggestion:   strings.TrimSpace(p.LessonPromoteSuggestion),
		PlaybookPromoteSuggestion: strings.TrimSpace(p.PlaybookPromoteSuggestion),
	}
	switch ev.Kind {
	case EventPendingOps:
		var payload PendingOpsPayload
		if err := p.DecodeData(&payload); err == nil {
			ev.PendingOps = &payload
		}
	case EventStepUsage, EventContextEstimate:
		var usage UsageTurnPayload
		if err := p.DecodeData(&usage); err == nil {
			ev.Usage = &usage
		}
	case EventModeRoute:
		var route ModeRoutePayload
		if err := p.DecodeData(&route); err == nil {
			ev.ModeRoute = &route
		}
	case EventError:
		ev.Err = strings.TrimSpace(p.Error)
		if ev.Err == "" {
			ev.Err = strings.TrimSpace(p.Content)
		}
	case EventChildDone:
		ev.Err = strings.TrimSpace(p.Error)
	case EventTodosUpdated:
		if strings.TrimSpace(p.Content) != "" {
			var items []TodoItem
			if err := json.Unmarshal([]byte(p.Content), &items); err == nil {
				ev.Todos = items
			}
		}
	}
	return ev, true
}

func decodeExecOutput(params json.RawMessage) (Event, bool) {
	var p wire.ExecOutputChunk
	if err := json.Unmarshal(params, &p); err != nil {
		return Event{}, false
	}
	return Event{
		Kind:      EventExecOutputChunk,
		Step:      p.Step,
		SessionID: p.SessionID,
		TurnID:    p.TurnID,
		Content:   p.Chunk,
		Scope:     p.Scope,
		TaskID:    p.TaskID,
	}, true
}

func (c *Client) handleRequest(ctx context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case "permission/request":
		var req PermissionRequestPayload
		if err := json.Unmarshal(params, &req); err != nil {
			return map[string]any{"approved": false}, nil
		}
		id, ch := c.registerPermWaiter()
		defer c.unregisterPermWaiter(id)
		req.ReqID = id
		c.send(Event{Kind: EventPermissionRequest, ReqID: id, PermReq: &req})
		select {
		case d := <-ch:
			return map[string]any{"approved": d.Approved, "always": d.Always}, nil
		case <-ctx.Done():
			return map[string]any{"approved": false}, nil
		case <-c.done:
			return map[string]any{"approved": false}, nil
		}
	case "question/ask":
		var req struct {
			Questions []QuestionItemPayload `json:"questions"`
		}
		if err := json.Unmarshal(params, &req); err != nil || len(req.Questions) == 0 {
			return map[string]any{"answers": []string{}}, nil
		}
		id, ch := c.registerQuestionWaiter()
		defer c.unregisterQuestionWaiter(id)
		c.send(Event{Kind: EventQuestionAsked, ReqID: id, Questions: req.Questions})
		select {
		case answers := <-ch:
			return map[string]any{"answers": answers}, nil
		case <-ctx.Done():
			return map[string]any{"answers": []string{}}, nil
		case <-c.done:
			return map[string]any{"answers": []string{}}, nil
		}
	default:
		return nil, fmt.Errorf("unsupported server request: %s", method)
	}
}

func (c *Client) registerPermWaiter() (int64, chan PermissionDecision) {
	c.reqMu.Lock()
	defer c.reqMu.Unlock()
	c.reqSeq++
	id := c.reqSeq
	ch := make(chan PermissionDecision, 1)
	if c.permWaiters == nil {
		c.permWaiters = map[int64]chan PermissionDecision{}
	}
	c.permWaiters[id] = ch
	return id, ch
}

func (c *Client) unregisterPermWaiter(id int64) {
	c.reqMu.Lock()
	delete(c.permWaiters, id)
	c.reqMu.Unlock()
}

func (c *Client) registerQuestionWaiter() (int64, chan []string) {
	c.reqMu.Lock()
	defer c.reqMu.Unlock()
	c.reqSeq++
	id := c.reqSeq
	ch := make(chan []string, 1)
	if c.questionWaiters == nil {
		c.questionWaiters = map[int64]chan []string{}
	}
	c.questionWaiters[id] = ch
	return id, ch
}

func (c *Client) unregisterQuestionWaiter(id int64) {
	c.reqMu.Lock()
	delete(c.questionWaiters, id)
	c.reqMu.Unlock()
}

// failPendingRequests denies every outstanding permission/question request.
// Called from Close so core-side turns unwind instead of waiting forever.
func (c *Client) failPendingRequests() {
	c.reqMu.Lock()
	defer c.reqMu.Unlock()
	for id, ch := range c.permWaiters {
		select {
		case ch <- PermissionDecision{Approved: false}:
		default:
		}
		delete(c.permWaiters, id)
	}
	for id, ch := range c.questionWaiters {
		select {
		case ch <- nil:
		default:
		}
		delete(c.questionWaiters, id)
	}
}

// RespondPermission answers the permission/request identified by reqID.
// A stale or duplicate answer (unknown id) is silently dropped — it can
// never be misdelivered to a different request.
func (c *Client) RespondPermission(reqID int64, approved bool) {
	c.RespondPermissionDecision(reqID, PermissionDecision{Approved: approved})
}

// RespondPermissionDecision answers with approved + always (lsp.auto_install).
func (c *Client) RespondPermissionDecision(reqID int64, d PermissionDecision) {
	c.reqMu.Lock()
	ch, ok := c.permWaiters[reqID]
	if ok {
		delete(c.permWaiters, reqID)
	}
	c.reqMu.Unlock()
	if !ok {
		return
	}
	select {
	case ch <- d:
	default:
	}
}

// RespondQuestion answers the question/ask identified by reqID.
func (c *Client) RespondQuestion(reqID int64, answers []string) {
	c.reqMu.Lock()
	ch, ok := c.questionWaiters[reqID]
	if ok {
		delete(c.questionWaiters, reqID)
	}
	c.reqMu.Unlock()
	if !ok {
		return
	}
	select {
	case ch <- answers:
	default:
	}
}

// QueryLSPStatus calls core.health and returns lsp_status (off|idle|installing|active).
func (c *Client) QueryLSPStatus(ctx context.Context) (string, error) {
	st, _, _, err := c.QueryLSPStatusDetail(ctx)
	return st, err
}

// QueryLSPStatusDetail returns lsp_status plus optional install progress %.
func (c *Client) QueryLSPStatusDetail(ctx context.Context) (status string, percent int, id string, err error) {
	if c == nil || c.rpc == nil {
		return "", 0, "", fmt.Errorf("rpcclient: not connected")
	}
	var h struct {
		LSPStatus          string `json:"lsp_status"`
		LSPInstallProgress *struct {
			ID      string `json:"id"`
			Percent int    `json:"percent"`
			Message string `json:"message"`
		} `json:"lsp_install_progress"`
	}
	if err := c.rpc.Call(ctx, "core.health", map[string]any{}, &h); err != nil {
		return "", 0, "", err
	}
	st := strings.TrimSpace(h.LSPStatus)
	if h.LSPInstallProgress != nil {
		return st, h.LSPInstallProgress.Percent, h.LSPInstallProgress.ID, nil
	}
	return st, 0, "", nil
}

// WorkspaceTrust is workspace.trust_status's answer, and workspace.trust's:
// whether the workspace's own machine-level settings are in effect and which
// are left out until it is trusted (docs/security.md).
type WorkspaceTrust struct {
	Enforced bool     `json:"enforced"`
	Trusted  bool     `json:"trusted"`
	Ignored  []string `json:"ignored"`
	Hash     string   `json:"hash"`
	Warnings []string `json:"warnings"`
}

// Untrusted reports whether settings of the workspace are being ignored.
func (w *WorkspaceTrust) Untrusted() bool {
	return w != nil && w.Enforced && !w.Trusted && len(w.Ignored) > 0
}

// WorkspaceTrustStatus asks the core whether this workspace is trusted.
func (c *Client) WorkspaceTrustStatus(ctx context.Context) (*WorkspaceTrust, error) {
	if c == nil || c.rpc == nil {
		return nil, fmt.Errorf("rpcclient: not connected")
	}
	var res WorkspaceTrust
	if err := c.rpc.Call(ctx, "workspace.trust_status", map[string]any{}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// WorkspaceTrust trusts the workspace's current settings (or, with revoke,
// forgets them); the core reloads its config without a restart.
func (c *Client) WorkspaceTrust(ctx context.Context, revoke bool) (*WorkspaceTrust, error) {
	if c == nil || c.rpc == nil {
		return nil, fmt.Errorf("rpcclient: not connected")
	}
	params := map[string]any{}
	if revoke {
		params["revoke"] = true
	}
	var res WorkspaceTrust
	if err := c.rpc.Call(ctx, "workspace.trust", params, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// SessionCompactResult is the wire's (protocol/wire).
type SessionCompactResult = wire.SessionCompactResult

// SessionCompact forces LLM history compaction for the session.
func (c *Client) SessionCompact(ctx context.Context, sessionID, query string) (*SessionCompactResult, error) {
	if c == nil || c.rpc == nil {
		return nil, fmt.Errorf("rpcclient: not connected")
	}
	params := map[string]any{"session_id": strings.TrimSpace(sessionID)}
	if q := strings.TrimSpace(query); q != "" {
		params["query"] = q
	}
	var res SessionCompactResult
	if err := c.rpc.Call(ctx, "session.compact", params, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// MCPPromptCommand is the wire's (protocol/wire).
type MCPPromptCommand = wire.MCPPromptCommand

// MCPPromptList asks the core which prompts the running MCP servers offer.
func (c *Client) MCPPromptList(ctx context.Context) ([]MCPPromptCommand, error) {
	var res struct {
		Prompts []MCPPromptCommand `json:"prompts"`
	}
	if err := c.rpc.Call(ctx, "mcp.prompts", map[string]any{}, &res); err != nil {
		return nil, err
	}
	return res.Prompts, nil
}

// MCPPromptGet renders one prompt into the text to send as the user's turn.
// args is the raw text typed after the command; the core maps it onto the
// prompt's declared arguments.
func (c *Client) MCPPromptGet(ctx context.Context, server, name, args string) (string, error) {
	params := map[string]any{"server": server, "name": name, "args": args}
	var res struct {
		Text string `json:"text"`
	}
	if err := c.rpc.Call(ctx, "mcp.prompt.get", params, &res); err != nil {
		return "", err
	}
	return res.Text, nil
}
