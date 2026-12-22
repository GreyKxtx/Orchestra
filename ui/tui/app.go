// Package tui implements the Orchestra terminal UI client.
//
// The code is split into focused files for maintainability:
//
//	app.go              — Config, App struct, tea.Msg types, NewApp, Init, Run
//	app_update.go       — Update dispatcher
//	app_keys.go         — routeKey / Enter / selection / scroll
//	app_chrome_keys.go  — Ctrl+T/R, bare d/t, chrome cascade
//	app_mouse.go        — mouse handlers
//	app_layout.go       — layout()
//	app_diff.go         — commit diff toggle / restore
//	app_status.go       — chromeMetrics sync + prefs
//	app_view.go         — View + input chrome + hints
//	app_rpc.go          — RPC stream handlers
//	app_dialogs.go      — dialog stack
//	app_palette.go      — slash/mention palettes
//	app_onboarding.go   — provider/model wizard
//	app_session.go      — session persist/load
//	app_todos/turn/…    — chrome helpers
package tui

import (
	"context"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/llm/lmstudio"
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
	"github.com/orchestra/orchestra/ui/tui/state"
	"github.com/orchestra/orchestra/ui/tui/theme"
	"github.com/orchestra/orchestra/ui/tui/view"
)

// Config carries one-time settings into the App.
type Config struct {
	Binary          string // path to orchestra binary for spawning core subprocess (empty → echo mode)
	WorkspaceRoot   string // project root passed to core
	ProjectID       string // passed to initialize handshake
	Model           string
	Mode            string
	CWD             string
	NeedsOnboarding bool     // true when no model is configured
	ConfigPath      string   // path to .orchestra.yml for saving onboarding result
	Theme           string   // registered theme name; empty → default
	AllowExec       bool     // allow bash/exec.run in TUI agent runs
	Profile         string   // agent.profile: fast | precision | ""
	ExcludeDirs     []string // from .orchestra.yml exclude_dirs
	// ReviewBeforeApply holds a turn's edits in the staging overlay instead of
	// committing them when the agent finishes; only files the user accepts are
	// written. Set from ui.auto_apply: false in .orchestra.yml.
	//
	// Phrased as the opt-in rather than as AutoApply so the zero value is the
	// established behaviour — a caller or test that leaves it alone gets what
	// the TUI has always done, instead of silently switching the product into
	// review mode.
	ReviewBeforeApply bool
}

// App is the root Bubble Tea Model.
type App struct {
	cfg       Config
	cfgStore  *configStore // single write path to .orchestra.yml
	session   *state.Session
	chat      view.Chat
	input     view.Input
	statusBar view.StatusBar

	taskPanel *view.TaskPanel
	todos     []rpcclient.TodoItem

	msgQueue []string // FIFO prompts submitted while the core cannot take them: a turn runs, see mustWait

	stagedAttachments []state.Attachment // files/images for the next user turn

	width       int
	height      int
	initialized bool

	rpc       coreClient // *rpcclient.Client in production; fake in tests
	rpcCancel context.CancelFunc
	rpcGen    int // bumped on every client swap; stale listener msgs are dropped

	providerName string // cached display name for View(); refreshed by loadConfigPrefs

	lastCommitDiff []rpcclient.FileDiff // diff from last auto-commit (for /diff)
	review         state.DiffReview     // FSM: diff panel visibility, cursor, pending dry-run ops

	turn      *state.TurnFSM // turn lifecycle FSM (M3)
	turnError string
	// turnCancelled marks a turn the user stopped with Esc, so the
	// cancellation the core reports back is not shown as a failure.
	turnCancelled bool
	subagents     *state.SubagentTracker

	chrome chromeMetrics

	permModal     *view.Modal         // non-nil while the front permission request is shown
	perms         state.PermQueue     // FSM: current permission request + FIFO behind it
	questionModal *view.QuestionModal // non-nil while question/ask RPC is pending
	questionReqID int64               // correlation id of the request shown in questionModal

	// ruleSuggestion backs permModal when permModal.Kind == "lesson_rule" —
	// not routed through perms (that FIFO's session-allow/tool-always
	// semantics don't apply here), so it needs its own slot for the typed
	// payload lesson.rule_respond needs to answer with.
	ruleSuggestion *rpcclient.RuleSuggestion

	slashPalette  *view.SlashPalette
	paletteActive bool
	skillNames    []string // loaded skill names, for "/<name> args" matching

	mentionPalette *view.MentionPalette
	mentionActive  bool
	workspaceFiles []string // lazily populated on first @-mention

	// workflowProgress renders a sticky one-line widget above the input that
	// shows per-stage status while a workflow.run is in flight. Driven by
	// EventWorkflowStageStart/Done events; cleared on workflowResultMsg.
	workflowProgress *view.WorkflowProgress

	// activeCancel cancels the currently in-flight long-running RPC
	// (agent.run / workflow.run / skill.invoke). Set when the call starts,
	// cleared when it completes. Bound to Esc while the turn is busy so the user
	// can abort a stuck run; the rpcclient's Call sends $/cancelRequest to
	// the core so the server-side ctx is cancelled too.
	activeCancel context.CancelFunc

	history *state.InputHistory

	commandModal   *view.PaletteModal   // Ctrl+K modal
	onboarding     *view.OnboardingView // 3-step wizard
	showOnboarding bool
	showWelcome    bool      // true on every startup until user sends first message
	cursorBlink    bool      // toggles every ~500ms while turn is running/applying
	lastBlinkAt    time.Time // wall-clock of the last cursorBlink toggle (adaptive tick)
	spinFrame      int       // monotonically increments every tick — drives all spinners
	turnStartedAt  time.Time // moment the current agent.run was kicked off

	coreSessionID string // JSON-RPC session for multi-turn agent history
	// resumableTurnID is the session's turn the core did not finish, which
	// /resume continues; "" when there is none.
	resumableTurnID string

	// dialogStack holds dialogs opened from the Ctrl+K palette
	// (/provider → ProviderDialog → ModelDialog → SettingsDialog).
	// Top of stack receives input and is rendered on top of everything else.
	dialogStack []view.Dialog

	// orchFlow is set while nested provider/model dialogs edit an Orchestra role
	// (must not save into global llm: / settings).
	orchFlow      bool
	orchRoleIdx   int
	orchPending   string // provider key while picking model; "" = main
	orchPendingP  view.ProviderEntry
	pendingAPIKey string // from EndpointDialog; used for /v1/models fetch

	// now is the clock the running turn's record goes by.
	now func() time.Time

	// turnWrote: the turn has written its edits to disk, and the diff on screen
	// is theirs.
	turnWrote bool

	// currentSessionID is the id of the open chat; coreSessionID is it too once
	// the core has it open. startingSession: the core was asked for it and has
	// not answered, and a message typed now waits in the queue.
	currentSessionID string
	startingSession  bool
	// rewindingSession is the chat the core is cutting; "" when none is.
	rewindingSession string
	// coreFailed: the core did not start, and nothing is starting it.
	coreFailed bool

	// ownRowsKept: the core has rows of the TUI's own in this chat, or what it
	// unfolded, so an empty list is news to it.
	ownRowsKept bool

	// chatDirty is set by handleRPCEvent whenever a streaming delta has been
	// recorded into the session, and cleared by the next tick that flushes
	// it to chat.SetMessages. Lets us avoid full re-renders on quiet ticks.
	chatDirty      bool
	lastChatRender time.Time

	toastText string // non-empty while toast is visible
	toastTick int    // countdown ticks until toast clears

	// Mouse state for click-to-cursor and drag selection.
	inputRowY         int  // absolute screen row of textarea content
	inputBoxTopY      int  // absolute screen row of input box top (chat mode)
	inputColX         int  // absolute screen column where textarea content starts
	chatTopY          int  // absolute screen row of the first viewport content line
	statusBarRowY     int  // status bar content row (tasks chip click target)
	mouseDown         bool // true while left button held in input area
	mouseLastClickAt  time.Time
	mouseLastClickPos int
	mouseClickCount   int

	// mousePassthrough disables mouse reporting so the terminal can handle
	// native text selection (toggled with Ctrl+G).
	mousePassthrough bool

	// pasteBurstUntil marks the end of an in-progress terminal paste. While
	// active, Enter/Space are inserted as text (not submit / word-break), so
	// multi-line clipboard content is not truncated mid-paste.
	pasteBurstUntil time.Time
	lastRuneAt      time.Time
	// floodRunCount counts consecutive sub-pasteFloodGap single runes; a
	// paste burst arms only after pasteFloodArmCount of them (fast typing
	// bursts must not swallow the following Enter).
	floodRunCount int

	allowExec bool // allow bash/exec.run in agent runs
	// allowBrowser gives turns browser.* tools (/browser). Not persisted.
	allowBrowser bool

	// routeBadge is set when mode=agent auto-routes (e.g. "agent→build").
	routeBadge string

	// sessionToolAllow remembers tools approved with [t] for this TUI session
	// (ask mode still on; these tools skip the permission modal).
	sessionToolAllow map[string]bool

	// stickyTasksTopY / stickyTasksHeight track the pinned checklist for layout.
	stickyTasksTopY   int
	stickyTasksHeight int
}

// rpcEventMsg wraps an rpcclient.Event for the Bubble Tea event loop.
// gen ties the message to the client generation that produced it: after a
// core respawn, events from the old client's listener are dropped instead of
// corrupting the new session (and the stale listener is not re-armed).
type rpcEventMsg struct {
	gen int
	ev  rpcclient.Event
}

// rpcBatchMsg delivers several RPC events in one Update (reduces UI thread churn).
type rpcBatchMsg struct {
	gen int
	evs []rpcclient.Event
}

// tickMsg drives the spinner and streaming cursor animation.
type tickMsg time.Time

// modelsLoadedMsg carries model list fetched from LM Studio.
type modelsLoadedMsg struct {
	models []lmstudio.RemoteModel
	err    error
}

// onboardingDoneMsg is sent when user completes onboarding and config is saved.
type onboardingDoneMsg struct {
	configPath string
}

// rpcSpawnedMsg is sent when RPC client is ready after onboarding.
type rpcSpawnedMsg struct {
	client *rpcclient.Client
	cancel context.CancelFunc
	err    error
}

// settingsSavedMsg is emitted by the dialog flow when a SettingsDialog
// completes successfully and the new config has been written to disk.
type settingsSavedMsg struct {
	provider  view.ProviderEntry
	model     view.ModelEntry
	numCtx    int64
	maxTokens int
	err       error
}

// llmProbeMsg is the result of an async LLM connectivity check.
type llmProbeMsg struct {
	phase    string // "endpoint" | "settings" | "startup"
	provider view.ProviderEntry
	apiKey   string
	result   llm.ProbeResult
}

// limitsAppliedMsg reports the server-discovered window reconciled with the config (in memory).
type limitsAppliedMsg struct {
	contextTokens int // effective num_ctx after reconcile
	serverMax     int // raw max_model_len from probe
	maxTokens     int
	clamped       bool // max_tokens reduced
	ctxClamped    bool // user num_ctx reduced to server max
	err           error
}

// NewApp constructs an App with the given config. If cfg.Binary is non-empty,
// spawns the core subprocess and runs the initialize handshake; on error,
// returns it.
func NewApp(cfg Config) (*App, error) {
	// Apply theme as early as possible so every styled component built below
	// reads from the right palette.
	if cfg.Theme != "" {
		theme.SetTheme(theme.ByName(cfg.Theme))
	}
	a := &App{
		cfg:              cfg,
		cfgStore:         newConfigStore(cfg.ConfigPath, cfg.WorkspaceRoot),
		session:          state.NewSession(),
		turn:             state.NewTurnFSM(),
		subagents:        state.NewSubagentTracker(),
		allowExec:        cfg.AllowExec,
		sessionToolAllow: map[string]bool{},
		now:              time.Now,
	}
	a.taskPanel = view.NewTaskPanel(0) // tests only; sticky checklist is live UI
	a.loadConfigPrefs()
	a.refreshOrchestraPhase()
	a.syncStatusBar()
	a.statusBar.SetModel(cfg.Model)
	a.statusBar.SetProject(cfg.CWD)
	a.showWelcome = true
	a.slashPalette = view.NewSlashPalette(0)         // width set in layout()
	a.mentionPalette = view.NewMentionPalette(0)     // width set in layout()
	a.workflowProgress = view.NewWorkflowProgress(0) // width set in layout()
	a.history = state.NewInputHistory(100)

	if cfg.NeedsOnboarding {
		a.showOnboarding = true
		a.onboarding = view.NewOnboardingView(80, 24)
		return a, nil
	}

	if cfg.Binary != "" {
		ctx, cancel := context.WithCancel(context.Background())
		client, err := rpcclient.Spawn(ctx, rpcclient.Config{
			Binary:        cfg.Binary,
			WorkspaceRoot: cfg.WorkspaceRoot,
			ProjectID:     cfg.ProjectID,
		})
		if err != nil {
			cancel()
			return nil, err
		}
		a.rpc = client
		a.rpcCancel = cancel
	}

	return a, nil
}

// Init satisfies tea.Model.
func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{textarea.Blink, tea.EnableBracketedPaste, a.listenForEvents(), a.nextTickCmd()}
	if a.rpc != nil {
		cmds = append(cmds, a.startCoreSession(), a.syncMCPPromptCommands(), a.syncSkillCommands())
	}
	return tea.Batch(cmds...)
}

// nextTickCmd schedules the next animation tick adaptively: 100ms (10 fps)
// while something is actually animating (busy spinner, streaming flush, LSP
// install progress, toast countdown), 500ms when idle — enough for cursor
// blink without burning CPU/battery on constant Update/View cycles.
func (a *App) nextTickCmd() tea.Cmd {
	d := 500 * time.Millisecond
	if a.turn.ShowBusySpinner() ||
		a.chatDirty ||
		a.toastTick > 0 ||
		a.chrome.lspStatus == "installing" ||
		(a.workflowProgress != nil && a.workflowProgress.Active()) ||
		(a.subagents != nil && a.subagents.HasActive()) {
		d = 100 * time.Millisecond
	}
	return tea.Tick(d, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// fetchModelsCmd fetches models from the given LM Studio endpoint asynchronously.
func fetchModelsCmd(endpoint string) tea.Cmd {
	return func() tea.Msg {
		client := lmstudio.NewClient(endpoint, "")
		models, err := client.ListModels()
		return modelsLoadedMsg{models: models, err: err}
	}
}

// Run starts the tea program. Blocks until quit.
func Run(cfg Config) error {
	app, err := NewApp(cfg)
	if err != nil {
		return err
	}
	defer func() {
		if app.rpc != nil {
			_ = app.rpc.Close()
		}
		if app.rpcCancel != nil {
			app.rpcCancel()
		}
	}()
	p := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err = p.Run()
	return err
}
