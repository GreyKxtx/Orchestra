package tui

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
)

// fakeCore is a scripted in-memory coreClient. It records every call so App
// flows (turns, permissions, diff apply, workflows) can be asserted without
// spawning the core subprocess.
type fakeCore struct {
	mu sync.Mutex

	eventsCh chan rpcclient.Event
	closed   bool

	// Recorded calls.
	sessionMessages []fakeTurnCall
	agentRuns       []fakeTurnCall
	uiSyncs         []fakeSync
	uiSyncErr       error
	rewinds         []int // the row each session.rewind was given
	rewindErr       error
	// afterRewind is what session.get says once the chat was taken back.
	afterRewind *rpcclient.SessionGetResult
	appliedOps  [][]map[string]any
	toolCalls   []string // tool names
	discarded   []fakeDiscard

	// MCP prompts.
	mcpPrompts    []rpcclient.MCPPromptCommand
	mcpPromptText string
	mcpPromptErr  error
	mcpPromptGot  string

	// Skills.
	skills            []rpcclient.SkillSummary
	skillInvokeName   string
	skillInvokeArgs   string
	skillInvokeResult *rpcclient.SkillInvokeResult
	skillInvokeErr    error

	permAnswers           []fakePermAnswer
	questionAnswers       []fakeQuestionAnswer
	ruleSuggestionAnswers []fakeRuleSuggestionAnswer
	ruleSuggestionErr     error

	// resumableTurnID is what session.start of a reopened session names.
	resumableTurnID string
	// trust is what workspace.trust_status answers; trustCalls records each
	// workspace.trust (its revoke flag).
	trust      *rpcclient.WorkspaceTrust
	trustCalls []bool

	// Scripted responses.
	sessionGetResult *rpcclient.SessionGetResult
	sessionStartID   string

	// SessionFork.
	forkedSessionID string
	forkedIndex     int
	forkErr         error
}

type fakeSync struct {
	SessionID string
	Rows      []sessionfile.UIMessage
}

type fakeTurnCall struct {
	SessionID string
	Query     string
	Mode      string
	Opts      rpcclient.AgentRunOptions
}

type fakePermAnswer struct {
	ReqID    int64
	Decision rpcclient.PermissionDecision
}

type fakeQuestionAnswer struct {
	ReqID   int64
	Answers []string
}

type fakeRuleSuggestionAnswer struct {
	Accept bool
	Sug    rpcclient.RuleSuggestion
}

var _ coreClient = (*fakeCore)(nil)

func newFakeCore() *fakeCore {
	return &fakeCore{eventsCh: make(chan rpcclient.Event, 64)}
}

func (f *fakeCore) Events() <-chan rpcclient.Event { return f.eventsCh }

func (f *fakeCore) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.closed {
		f.closed = true
		close(f.eventsCh)
	}
	return nil
}

func (f *fakeCore) SessionStart(_ context.Context, sessionID string) (rpcclient.SessionStartInfo, error) {
	if sessionID != "" {
		return rpcclient.SessionStartInfo{SessionID: sessionID, Restored: true, ResumableTurnID: f.resumableTurnID}, nil
	}
	if f.sessionStartID != "" {
		return rpcclient.SessionStartInfo{SessionID: f.sessionStartID}, nil
	}
	return rpcclient.SessionStartInfo{SessionID: "fake-session"}, nil
}

func (f *fakeCore) SessionGet(_ context.Context, _ string) (*rpcclient.SessionGetResult, error) {
	if f.sessionGetResult != nil {
		return f.sessionGetResult, nil
	}
	return &rpcclient.SessionGetResult{}, nil
}

func (f *fakeCore) SessionUISync(_ context.Context, sessionID string, rows []sessionfile.UIMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uiSyncs = append(f.uiSyncs, fakeSync{SessionID: sessionID, Rows: rows})
	return f.uiSyncErr
}

func (f *fakeCore) SessionRewind(_ context.Context, _ string, uiMessageIndex int) (*rpcclient.SessionRewindResult, error) {
	if f.rewindErr != nil {
		return nil, f.rewindErr
	}
	f.rewinds = append(f.rewinds, uiMessageIndex)
	if f.afterRewind != nil {
		f.sessionGetResult = f.afterRewind
	}
	return &rpcclient.SessionRewindResult{}, nil
}

func (f *fakeCore) SessionFork(ctx context.Context, sessionID string, uiMessageIndex int) (*rpcclient.SessionForkResult, error) {
	f.forkedSessionID = sessionID
	f.forkedIndex = uiMessageIndex
	if f.forkErr != nil {
		return nil, f.forkErr
	}
	return &rpcclient.SessionForkResult{
		SessionID:  "forked-session-id",
		ParentID:   sessionID,
		UIMessages: uiMessageIndex,
	}, nil
}

func (f *fakeCore) SessionCompact(_ context.Context, _, _ string) (*rpcclient.SessionCompactResult, error) {
	return &rpcclient.SessionCompactResult{}, nil
}

func (f *fakeCore) SessionMessage(_ context.Context, sessionID, query, mode string, opts rpcclient.AgentRunOptions) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sessionMessages = append(f.sessionMessages, fakeTurnCall{SessionID: sessionID, Query: query, Mode: mode, Opts: opts})
	return nil
}

func (f *fakeCore) AgentRun(_ context.Context, query, mode string, opts rpcclient.AgentRunOptions) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.agentRuns = append(f.agentRuns, fakeTurnCall{Query: query, Mode: mode, Opts: opts})
	return nil
}

func (f *fakeCore) ApplyOps(_ context.Context, rawOps []map[string]any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.appliedOps = append(f.appliedOps, rawOps)
	return nil
}

func (f *fakeCore) SessionDiscardPending(_ context.Context, sessionID string, paths []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discarded = append(f.discarded, fakeDiscard{SessionID: sessionID, Paths: paths})
	return nil
}

func (f *fakeCore) ToolCall(_ context.Context, tool string, _ json.RawMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.toolCalls = append(f.toolCalls, tool)
	return nil
}

func (f *fakeCore) WorkflowList(_ context.Context) ([]rpcclient.WorkflowSummary, error) {
	return nil, nil
}

func (f *fakeCore) WorkflowRun(_ context.Context, _, _ string, _ rpcclient.WorkflowRunOptions) (*rpcclient.WorkflowRunResult, error) {
	return &rpcclient.WorkflowRunResult{}, nil
}

func (f *fakeCore) SkillList(_ context.Context) ([]rpcclient.SkillSummary, error) {
	return f.skills, nil
}

func (f *fakeCore) SkillInvoke(_ context.Context, name, args string, _ rpcclient.SkillInvokeOptions) (*rpcclient.SkillInvokeResult, error) {
	f.mu.Lock()
	f.skillInvokeName = name
	f.skillInvokeArgs = args
	f.mu.Unlock()
	if f.skillInvokeErr != nil {
		return nil, f.skillInvokeErr
	}
	if f.skillInvokeResult != nil {
		return f.skillInvokeResult, nil
	}
	return &rpcclient.SkillInvokeResult{}, nil
}

func (f *fakeCore) MCPPromptList(_ context.Context) ([]rpcclient.MCPPromptCommand, error) {
	return f.mcpPrompts, nil
}

func (f *fakeCore) MCPPromptGet(_ context.Context, server, name, args string) (string, error) {
	if f.mcpPromptErr != nil {
		return "", f.mcpPromptErr
	}
	f.mcpPromptGot = server + ":" + name + " " + args
	return f.mcpPromptText, nil
}

func (f *fakeCore) QueryLSPStatusDetail(_ context.Context) (string, int, string, error) {
	return "idle", 0, "", nil
}

func (f *fakeCore) WorkspaceTrustStatus(_ context.Context) (*rpcclient.WorkspaceTrust, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.trust == nil {
		return &rpcclient.WorkspaceTrust{Enforced: true, Trusted: true}, nil
	}
	cp := *f.trust
	return &cp, nil
}

func (f *fakeCore) WorkspaceTrust(_ context.Context, revoke bool) (*rpcclient.WorkspaceTrust, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trustCalls = append(f.trustCalls, revoke)
	if f.trust == nil {
		f.trust = &rpcclient.WorkspaceTrust{Enforced: true}
	}
	f.trust.Trusted = !revoke
	if !revoke {
		f.trust.Ignored = nil
	}
	cp := *f.trust
	return &cp, nil
}

func (f *fakeCore) RespondPermission(reqID int64, approved bool) {
	f.RespondPermissionDecision(reqID, rpcclient.PermissionDecision{Approved: approved})
}

func (f *fakeCore) RespondPermissionDecision(reqID int64, d rpcclient.PermissionDecision) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.permAnswers = append(f.permAnswers, fakePermAnswer{ReqID: reqID, Decision: d})
}

func (f *fakeCore) RespondQuestion(reqID int64, answers []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.questionAnswers = append(f.questionAnswers, fakeQuestionAnswer{ReqID: reqID, Answers: answers})
}

func (f *fakeCore) RespondRuleSuggestion(_ context.Context, accept bool, s rpcclient.RuleSuggestion) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ruleSuggestionAnswers = append(f.ruleSuggestionAnswers, fakeRuleSuggestionAnswer{Accept: accept, Sug: s})
	return f.ruleSuggestionErr
}

// snapshot helpers (lock once, copy out).

func (f *fakeCore) recordedSessionMessages() []fakeTurnCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeTurnCall(nil), f.sessionMessages...)
}

func (f *fakeCore) recordedPermAnswers() []fakePermAnswer {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakePermAnswer(nil), f.permAnswers...)
}

type fakeDiscard struct {
	SessionID string
	Paths     []string
}
