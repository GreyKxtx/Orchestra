package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/browser"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/embedindex"
	"github.com/orchestra/orchestra/internal/lsp"
	"github.com/orchestra/orchestra/internal/lsp/provision"
	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/plan"
	"github.com/orchestra/orchestra/internal/tools/exec"
	"github.com/orchestra/orchestra/internal/tools/fs"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// MCPCaller routes mcp:<server>:<tool> calls to the appropriate MCP server.
type MCPCaller interface {
	Call(ctx context.Context, prefixedName string, input json.RawMessage) (json.RawMessage, error)
}

// Runner executes vNext tools inside a workspace (no network tools).
type Runner struct {
	workspaceRoot string
	excludeDirs   []string

	// Defaults for exec.run safety contract.
	execTimeout     time.Duration
	execOutputLimit int // bytes, combined stdout+stderr
	// execEnvPassthrough names secret-looking variables a command still gets
	// (exec.env_passthrough); every other one is removed from its environment.
	execEnvPassthrough []string
	// architecture is what project_check judges the structure by. The core puts
	// new rules in while turns run (SetArchitecture); never nil.
	architecture atomic.Pointer[architecture]

	mcpCaller MCPCaller

	// ckgMu guards ckgStore + ckgProvider against concurrent
	// FetchCKGContext / ExploreCodebase readers and Close writers
	// (child subagent goroutines outlive their parent's t.Cleanup,
	// so reads can race with the cleanup-time Close).
	ckgMu    sync.RWMutex
	ckgStore *ckg.Store
	// ckgWatcher follows the workspace for the store's refreshes
	// (RunnerOptions.WatchCKG); nil when the tree is walked instead.
	ckgWatcher  *ckg.Watcher
	ckgProvider *ckg.Provider
	// ckgErr is why there is no ckgStore; set once, by NewRunner.
	ckgErr error

	// The embedding passes a graph refresh starts (WarmupEmbeddings): one
	// at a time, cancelled and waited for by Close.
	embedMu     sync.Mutex
	embedCancel context.CancelFunc
	embedWG     sync.WaitGroup
	embedding   atomic.Bool

	// seenInstructionDirs tracks, per agent of a run, which directories have
	// already had their ORCHESTRA.md injected into a tool result (lazy
	// discovery; see instructionSeen).
	seenInstructionDirs instructionSeen

	// turn is the runner's default turn: the state a call carries when its
	// context names no turn of its own (the CLI's direct path, tool.call).
	// turns are the ones started with NewTurn and not yet closed, for the
	// language servers' view of what is staged (see Turn).
	turn    *Turn
	turnsMu sync.Mutex
	turns   map[*Turn]struct{}
	astGate bool

	// Web fetch settings.
	webFetchTimeout    time.Duration
	webMaxContentBytes int

	// Web search settings.
	webSearchCfg            config.WebSearchConfig
	embedCfg                config.EmbedConfig
	webSearchTavilyEndpoint string // override for tests; empty → real Tavily URL
	webSearchBraveEndpoint  string // override for tests; empty → real Brave URL

	lspManager     *lsp.Manager
	lspAutoInstall string
	lspConsent     lspConsentMemory

	browserClient    *browser.Client
	allowBrowserEval bool

	// shadowExec runs a preview turn's commands in a shadow of the workspace
	// with the turn's staged edits (shadowFor) instead of refusing them.
	shadowExec bool
	// shadows is one shadow workspace per overlay that ran a command or a
	// verification in a preview: a turn's, or a task layer's — parallel
	// workers must not run in one another's copy.
	// shadowUse is held while one is made, brought up to date or removed,
	// shadowMu only to look at the map.
	shadowUse     oneAtATime[*fs.Overlay]
	shadowMu      sync.Mutex
	shadows       map[*fs.Overlay]*shadowWorkspace
	shadowsClosed bool
	// blockExecInDryRun refuses commands in a turn that previews (the core);
	// the per-turn flags live on Turn.
	blockExecInDryRun bool
	fsTools           *fs.Client
	onGateGraph       func(file string) // a test counts the boundary gate's questions to the graph

	// records is what only its own tool changes (Records), and resultChecks
	// what looks at a file before it is written (AddResultCheck).
	records      atomic.Pointer[plan.Records]
	recordsDue   func()
	resultChecks []namedCheck

	// forceDiagnosticsForTest is appended to every write/edit diagnostic response.
	// Only used in tests — nil in production.
	forceDiagnosticsForTest []lsp.ToolDiagnostic
	// forceDiagnosticsHook, when set, receives staged content and returns extra
	// diagnostics (E2E: simulate LSP only while broken code remains).
	forceDiagnosticsHook func(content string) []lsp.ToolDiagnostic

	// bg holds all background processes launched via bash run_in_background=true.
	// Killed on Close().
	bg *exec.BackgroundRegistry
}

type RunnerOptions struct {
	ExcludeDirs []string
	// WatchCKG follows the workspace through file notifications (ckg.Watch)
	// so the code graph refreshes from what changed instead of walking the
	// tree on every explore and every run. The core turns it on; a
	// short-lived runner walks. ORCHESTRA_CKG_WATCH=0 turns it off.
	WatchCKG bool

	ExecTimeout     time.Duration
	ExecOutputLimit int // bytes, combined stdout+stderr
	// ExecEnvPassthrough keeps these secret-looking variables in the
	// environment of the commands bash runs (exec.env_passthrough).
	ExecEnvPassthrough []string

	WebFetchTimeout    time.Duration
	WebMaxContentBytes int

	WebSearch config.WebSearchConfig

	Embed config.EmbedConfig

	// Architecture are the rules project_check judges by, as
	// projectcheck.RulesFor makes them.
	Architecture arch.Rules

	LSP config.LSPConfig

	Browser      config.BrowserConfig
	AllowBrowser bool
	// BrowserCommand replaces the command that starts the browser MCP server.
	// For tests only.
	BrowserCommand []string

	// DryRun enables staging mode: write/edit accumulate in memory instead of disk.
	// FSRead serves staged content. StagedOps() returns write_atomic ops for plan.json.
	DryRun bool

	// ShadowExec runs the commands of a preview turn that BlockExecInDryRun
	// would refuse in a shadow of the workspace carrying the turn's staged
	// edits (exec.shadow): the command sees the model's edits, its writes
	// come back as staged edits, the workspace is untouched.
	ShadowExec bool

	// BlockExecInDryRun, when true, refuses ExecRun calls while r.dryRun is set.
	// This closes the "exec.run bypasses the staging overlay" hole that lets a
	// model `echo > file` / `rm` its way around the dry-run contract.
	//
	// Off by default to preserve the CLI plan-mode UX: `orchestra apply` without
	// `--apply` constructs a dry-run Runner so write/edit are staged, but the
	// agent legitimately needs `git status`, `go test`, etc. for inspection.
	// Core's JSON-RPC entry (where the staging contract is a hard promise to
	// remote clients) enables this — see `internal/core/core.go::New`.
	BlockExecInDryRun bool

	// DisableASTGate turns off tree-sitter syntax validation before staging
	// (dry-run write/edit and ApplyPatchesToStaged). Default: gate enabled.
	DisableASTGate bool

	// ForceDiagnosticsForTest, if non-nil, is appended to every FSWrite/FSEdit
	// diagnostic response. Only for use in tests.
	ForceDiagnosticsForTest []lsp.ToolDiagnostic

	// ForceDiagnosticsHook, when set, receives staged file content after each
	// dry-run write/edit and may return synthetic LSP diagnostics.
	ForceDiagnosticsHook func(content string) []lsp.ToolDiagnostic
}

func NewRunner(workspaceRoot string, opts RunnerOptions) (*Runner, error) {
	if strings.TrimSpace(workspaceRoot) == "" {
		return nil, fmt.Errorf("workspaceRoot is empty")
	}
	rootAbs, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("abs workspaceRoot: %w", err)
	}

	exclude := append([]string(nil), opts.ExcludeDirs...)
	if len(exclude) == 0 {
		exclude = []string{".git", "node_modules", "dist", "build", ".orchestra"}
	}

	timeout := opts.ExecTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	limit := opts.ExecOutputLimit
	if limit <= 0 {
		limit = 100 * 1024
	}

	orchDir := filepath.Join(rootAbs, ".orchestra")
	if err := os.MkdirAll(orchDir, 0755); err != nil {
		return nil, fmt.Errorf("mkdir .orchestra: %w", err)
	}
	dbPath := filepath.Join(orchDir, "ckg.db")
	// The graph is a cache, and what it answers can be had with grep: nothing
	// about its database keeps the runner from starting.
	store, note, ckgErr := ckg.OpenOrRebuild(dbPath)
	var provider *ckg.Provider
	if ckgErr != nil {
		fmt.Fprintf(os.Stderr, "orchestra: working without the code graph (%s): %v\n", dbPath, ckgErr)
	} else {
		provider = ckg.NewProvider(store, rootAbs)
	}
	if note != "" {
		fmt.Fprintf(os.Stderr, "orchestra: %s\n", note)
	}
	var watcher *ckg.Watcher
	if store != nil && opts.WatchCKG && ckgWatchEnabled() {
		w, err := ckg.Watch(rootAbs, exclude)
		if err != nil {
			fmt.Fprintf(os.Stderr, "orchestra: code graph refreshes walk the tree (watcher unavailable: %v)\n", err)
		} else {
			store.SetChangeFeed(w)
			watcher = w
		}
	}

	webTimeout := opts.WebFetchTimeout
	if webTimeout <= 0 {
		webTimeout = 30 * time.Second
	}
	webMaxBytes := opts.WebMaxContentBytes
	if webMaxBytes <= 0 {
		webMaxBytes = 512 * 1024
	}

	var lspMgr *lsp.Manager
	lspCfg := mergeLSPConfig(rootAbs, opts.LSP)
	if len(lspCfg.Servers) > 0 {
		mgr, lspErrs := lsp.NewManager(rootAbs, lspCfg)
		for _, e := range lspErrs {
			fmt.Fprintf(os.Stderr, "orchestra: lsp startup warning: %v\n", e)
		}
		lspMgr = mgr
	}

	var browserCli *browser.Client
	if opts.AllowBrowser {
		browserCli = browser.New(browser.Config{
			Headless:       opts.Browser.Headless,
			TimeoutMS:      opts.Browser.TimeoutMS,
			ViewportWidth:  opts.Browser.ViewportWidth,
			ViewportHeight: opts.Browser.ViewportHeight,
			AllowEval:      opts.Browser.AllowEval,
			WorkDir:        rootAbs,
			CmdOverride:    opts.BrowserCommand,
		})
	}

	r := &Runner{
		workspaceRoot:           rootAbs,
		excludeDirs:             exclude,
		bg:                      exec.NewBackgroundRegistry(),
		execTimeout:             timeout,
		execOutputLimit:         limit,
		execEnvPassthrough:      opts.ExecEnvPassthrough,
		ckgStore:                store,
		ckgProvider:             provider,
		ckgErr:                  ckgErr,
		ckgWatcher:              watcher,
		webFetchTimeout:         webTimeout,
		webMaxContentBytes:      webMaxBytes,
		webSearchCfg:            opts.WebSearch,
		embedCfg:                opts.Embed,
		lspManager:              lspMgr,
		lspAutoInstall:          lspCfg.EffectiveAutoInstall(),
		browserClient:           browserCli,
		allowBrowserEval:        opts.Browser.AllowEval,
		blockExecInDryRun:       opts.BlockExecInDryRun,
		shadowExec:              opts.ShadowExec,
		forceDiagnosticsForTest: opts.ForceDiagnosticsForTest,
		forceDiagnosticsHook:    opts.ForceDiagnosticsHook,
		astGate:                 !opts.DisableASTGate,
		turns:                   map[*Turn]struct{}{},
	}
	r.SetArchitecture(opts.Architecture, false)
	r.AddResultCheck(recordsCheck, r.checkOwnedValues)
	r.initFSClient(rootAbs, exclude, opts.DryRun, !opts.DisableASTGate)
	r.turn = newTurn(r, r.fsTools.Overlay, TurnOptions{DryRun: opts.DryRun, Memory: memory.DefaultConfig()})
	if lspMgr != nil {
		lspMgr.SetContentProvider(r)
	}
	return r, nil
}

// DryRun reports the default turn's staging flag.
func (r *Runner) DryRun() bool {
	return r.turn.DryRun()
}

// SetDryRun enables or disables staging on the default turn. Disabling
// clears its staged state.
func (r *Runner) SetDryRun(v bool) {
	r.turn.SetDryRun(v)
}

// SetAllowExecDespiteDryRun lets exec.run proceed on the default turn while
// file tools stay in the staging overlay.
func (r *Runner) SetAllowExecDespiteDryRun(v bool) {
	if r == nil {
		return
	}
	r.turn.SetAllowExecDespiteDryRun(v)
}

// convertLSPConfig translates config.LSPConfig to lsp.LSPConfig and merges
// workspace language detection so empty yaml still gets the right servers.
func convertLSPConfig(c config.LSPConfig) lsp.LSPConfig {
	servers := make([]lsp.LSPServerConfig, len(c.Servers))
	for i, s := range c.Servers {
		servers[i] = lsp.LSPServerConfig{
			Language:    s.Language,
			Extensions:  s.Extensions,
			Command:     s.Command,
			Env:         s.Env,
			Disabled:    s.Disabled,
			InitOptions: s.InitOptions,
		}
	}
	return lsp.LSPConfig{
		Enabled:              c.Enabled,
		Servers:              servers,
		DiagnosticsTimeoutMS: c.DiagnosticsTimeoutMS,
		InitializeTimeoutMS:  c.InitializeTimeoutMS,
		LazyStart:            c.LazyStart,
		IdleTTLSeconds:       c.IdleTTLSeconds,
		AutoInstall:          c.AutoInstall,
		EnsureSyncBudgetMS:   c.EnsureSyncBudgetMS,
	}
}

func mergeLSPConfig(workspaceRoot string, c config.LSPConfig) lsp.LSPConfig {
	// ORCHESTRA_LSP_AUTO_INSTALL overrides lsp.auto_install for the whole
	// process, the way ORCHESTRA_LSP_CACHE moves the install directory: a CI
	// runner or an offline machine has no business downloading language
	// servers because a workspace holds a .go or .yml file.
	if v := strings.TrimSpace(os.Getenv("ORCHESTRA_LSP_AUTO_INSTALL")); v != "" {
		c.AutoInstall = v
	}
	base := convertLSPConfig(c)
	if c.Enabled != nil && !*c.Enabled {
		base.Servers = nil
		return base
	}
	configured := make([]provision.ServerSpec, 0, len(base.Servers))
	for _, s := range base.Servers {
		configured = append(configured, provision.ServerSpec{
			Language:   s.Language,
			Extensions: s.Extensions,
			Command:    s.Command,
			Disabled:   s.Disabled,
		})
	}
	merged := provision.MergeServersForWorkspace(configured, workspaceRoot)
	out := make([]lsp.LSPServerConfig, 0, len(merged))
	for _, s := range merged {
		out = append(out, lsp.LSPServerConfig{
			Language:   s.Language,
			Extensions: s.Extensions,
			Command:    s.Command,
			Disabled:   s.Disabled,
		})
	}
	base.Servers = out
	return base
}

func (r *Runner) WorkspaceRoot() string { return r.workspaceRoot }

// LSPStatus returns off | idle | installing | active for status UI.
func (r *Runner) LSPStatus() string {
	if r == nil || r.lspManager == nil {
		return "off"
	}
	return r.lspManager.RuntimeStatus()
}

// LSPInstallProgress returns current ensure progress for health/UI, or nil.
func (r *Runner) LSPInstallProgress() *lsp.InstallProgress {
	if r == nil || r.lspManager == nil {
		return nil
	}
	return r.lspManager.GetInstallProgress()
}

// WarmupLSP detects project languages and ensures missing automated servers.
// With lazy_start (default), subprocesses spawn on first LSP tool touch only;
// WarmupStart is skipped so a Go+TS monorepo does not eager-spawn both servers.
func (r *Runner) WarmupLSP(ctx context.Context) {
	if r == nil {
		return
	}
	if r.lspManager == nil || r.lspManager.IsEmpty() {
		return
	}
	policy := provision.EnsurePolicy(r.lspAutoInstall)
	if policy == "" {
		policy = "ask"
	}
	// Every turn runs this. One warmup at a time: a second turn started while
	// the first is still prompting or installing has nothing to add.
	if !r.lspConsent.asking.TryLock() {
		return
	}
	defer r.lspConsent.asking.Unlock()
	// Prefer silent install after detect when policy is ask but no interactive
	// consent yet — still no network without consent. With consent (the
	// turn's client, carried in ctx), one batch modal covers all missing
	// servers, and its answer holds for the rest of the runner's life.
	consent := permission.RequesterFrom(ctx)
	if policy == "ask" && r.lspConsent.silent() {
		policy = "true"
	}
	if policy == "ask" && consent != nil {
		var ids []string
		for _, e := range provision.Missing(provision.Detect(r.workspaceRoot)) {
			ids = append(ids, e.ID)
		}
		if r.lspConsent.declinedAll(ids) {
			return
		}
		consent = recordingRequester{inner: consent, memory: &r.lspConsent}
	}
	installed, skipped, err := provision.EnsureDetected(ctx, r.workspaceRoot, policy, consent)
	if err != nil {
		fmt.Fprintf(os.Stderr, "orchestra: lsp warmup: %v\n", err)
		return
	}
	if len(installed) > 0 {
		fmt.Fprintf(os.Stderr, "orchestra: lsp ensured: %s\n", strings.Join(installed, ", "))
	}
	if len(skipped) > 0 {
		fmt.Fprintf(os.Stderr, "orchestra: lsp skipped: %s\n", strings.Join(skipped, ", "))
	}
	if r.lspManager != nil {
		r.lspManager.WarmupStart(ctx)
		fmt.Fprintf(os.Stderr, "orchestra: lsp status after warmup: %s\n", r.lspManager.RuntimeStatus())
	}
}

// WarmupCKG launches a background incremental scan of the CKG store so that
// the first explore or FetchCKGContext call doesn't pay the full scan cost.
// The goroutine is bound to ctx and exits silently on completion or cancellation.
// The returned channel carries the scan result; nil when there is no store.
func (r *Runner) WarmupCKG(ctx context.Context) <-chan error {
	r.ckgMu.RLock()
	store := r.ckgStore
	excludeDirs := append([]string(nil), r.excludeDirs...)
	r.ckgMu.RUnlock()
	if store == nil {
		return nil
	}
	orch := ckg.NewOrchestratorWithIgnores(store, r.workspaceRoot, excludeDirs)
	return orch.UpdateGraphAsync(ctx)
}

// WarmupEmbeddings fills the semantic_search index in the background, once the
// graph update in after has finished. Embeddings have to wait for the graph:
// started earlier there are no nodes yet, so the pass would quietly index
// nothing and leave semantic_search looking broken rather than unprepared.
//
// The returned channel closes when the pass is done, so callers that care can
// wait on it; core does not.
func (r *Runner) WarmupEmbeddings(ctx context.Context, after <-chan error) <-chan struct{} {
	done := make(chan struct{})
	if r == nil || !r.embedCfg.ResolvedAutoIndex() {
		close(done)
		return done
	}
	go func() {
		defer close(done)
		if after != nil {
			select {
			case <-after:
			case <-ctx.Done():
				return
			}
		}
		r.ckgMu.RLock()
		store := r.ckgStore
		r.ckgMu.RUnlock()
		if store == nil {
			return
		}
		r.embedPass(ctx, store)
		// From here on, every refresh that changes the graph re-indexes what
		// it changed (the content cache keeps the rest from being sent again),
		// so semantic_search follows the tree instead of the last warmup.
		embedCtx, cancel := context.WithCancel(ctx)
		r.embedMu.Lock()
		r.embedCancel = cancel
		r.embedMu.Unlock()
		store.OnRefresh(func(ckg.RefreshStats) { r.embedChangedInBackground(embedCtx) })
	}()
	return done
}

// embedPass runs one incremental embedding pass over the graph.
func (r *Runner) embedPass(ctx context.Context, store *ckg.Store) {
	res, err := embedindex.Run(ctx, embedindex.Options{
		ProjectRoot: r.workspaceRoot,
		Store:       store,
		Embed:       r.embedCfg,
	})
	switch {
	case err != nil && ctx.Err() == nil:
		fmt.Fprintf(os.Stderr, "orchestra: semantic_search index failed: %v\n", err)
	case res.Indexed > 0:
		fmt.Fprintf(os.Stderr, "orchestra: indexed %d node(s) for semantic_search (model %s, %d from cache)\n", res.Indexed, res.Model, res.Reused)
	}
}

// embedChangedInBackground starts an embedding pass unless one is running.
// Close cancels the pass and waits for it before the store goes.
func (r *Runner) embedChangedInBackground(ctx context.Context) {
	if !r.embedding.CompareAndSwap(false, true) {
		return
	}
	r.embedMu.Lock()
	if ctx.Err() != nil {
		r.embedMu.Unlock()
		r.embedding.Store(false)
		return
	}
	r.embedWG.Add(1)
	r.embedMu.Unlock()
	go func() {
		defer r.embedWG.Done()
		defer r.embedding.Store(false)
		r.ckgMu.RLock()
		store := r.ckgStore
		r.ckgMu.RUnlock()
		if store == nil {
			return
		}
		r.embedPass(ctx, store)
	}()
}

// Close releases resources held by the Runner (LSP manager, CKG store, etc).
// Safe to call multiple times.
// BrowserEnabled reports whether the Runner can serve browser.* tools. The
// client behind it starts its server only on the first browser call.
func (r *Runner) BrowserEnabled() bool {
	return r != nil && r.browserClient != nil
}

func (r *Runner) Close() error {
	r.closeBg()
	r.closeShadows()
	if r.browserClient != nil {
		_ = r.browserClient.Close()
		r.browserClient = nil
	}
	// lspManager is immutable after construction: background warmups and
	// delegates read it without a lock, so Close makes the manager inert
	// rather than nil-ing the field (lsp.Manager.Close is idempotent).
	r.lspManager.Close()
	// An embedding pass started by a refresh must finish before the store
	// closes under it.
	r.embedMu.Lock()
	if r.embedCancel != nil {
		r.embedCancel()
	}
	r.embedMu.Unlock()
	r.embedWG.Wait()
	r.ckgMu.Lock()
	store := r.ckgStore
	watcher := r.ckgWatcher
	r.ckgStore = nil
	r.ckgProvider = nil
	r.ckgWatcher = nil
	r.ckgMu.Unlock()
	// The watcher stops before the store it feeds closes.
	if watcher != nil {
		_ = watcher.Close()
	}
	if store != nil {
		return store.Close()
	}
	return nil
}

// FollowFiles calls fn when files of the project change, whoever changed them,
// until stop or Close (ckg.Watcher.OnChange). watching is false, and fn is
// never called, when nothing follows the tree.
func (r *Runner) FollowFiles(fn func(ckg.FilesChanged)) (stop func(), watching bool) {
	r.ckgMu.RLock()
	watcher := r.ckgWatcher
	r.ckgMu.RUnlock()
	if watcher == nil {
		return func() {}, false
	}
	return watcher.OnChange(fn), true
}

// ckgWatchEnabled reads ORCHESTRA_CKG_WATCH: unset or anything but
// 0/false/off keeps the watcher on.
func ckgWatchEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ORCHESTRA_CKG_WATCH"))) {
	case "0", "false", "off", "no":
		return false
	}
	return true
}

// SetMCPCaller registers an MCP manager for routing mcp:* tool calls.
func (r *Runner) SetMCPCaller(caller MCPCaller) { r.mcpCaller = caller }

// memoryStoreAt is the memory store of the turn behind ctx.
func (r *Runner) memoryStoreAt(ctx context.Context) *memory.Store {
	if r == nil {
		return memory.NewStore("", "", memory.DefaultConfig())
	}
	t := r.TurnAt(ctx)
	return memory.NewStore(r.workspaceRoot, t.SessionID(), t.MemoryConfig())
}

// ForgetInstructionsOf drops what the agents of the run were given (see
// instructionSeen): the run is over, its launch closing.
func (r *Runner) ForgetInstructionsOf(runID string) {
	if r == nil {
		return
	}
	r.seenInstructionDirs.forgetRun(runID)
}

// discoverInstructions walks from dir up to workspaceRoot collecting ORCHESTRA.md files
// in directories this agent has not been given yet (the agent is the run and
// task in ctx). Returns the combined text, or empty string if nothing new.
func (r *Runner) discoverInstructions(ctx context.Context, dir string) string {
	who := instructionAgentKey(ctx)
	root := filepath.Clean(r.workspaceRoot)
	dir = filepath.Clean(dir)

	var parts []string
	for {
		if !strings.HasPrefix(dir+string(filepath.Separator), root+string(filepath.Separator)) && dir != root {
			break
		}

		if r.seenInstructionDirs.firstTime(who, dir) {
			text, foundFile := r.memoryStoreAt(ctx).LazyOrchestraFile(dir)
			if text != "" {
				candidate := filepath.Join(dir, foundFile)
				// LazyOrchestraFile walks up to the root itself, so for a
				// directory with no file of its own it hands back an
				// ancestor's text. This loop walks up too, so that text was
				// injected twice — once under a label naming a file that does
				// not exist ("Instructions from internal/api/ORCHESTRA.md") and
				// once under its real name. Only the directory's own file
				// belongs at this level, and one that leads out of the
				// project was not the source of the text.
				if _, readErr := fsutil.ReadInWorkspace(root, candidate); readErr == nil {
					rel, _ := filepath.Rel(root, candidate)
					parts = append(parts, "Instructions from "+filepath.ToSlash(rel)+":\n"+text)
				}
			}
		}

		if dir == root {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return strings.Join(parts, "\n\n---\n\n")
}

// --- exec.run types moved to internal/tools/exec; see aliases.go ---

func (r *Runner) extraTestDiagnostics(content string) []lsp.ToolDiagnostic {
	if r == nil {
		return nil
	}
	var out []lsp.ToolDiagnostic
	if len(r.forceDiagnosticsForTest) > 0 {
		out = append(out, r.forceDiagnosticsForTest...)
	}
	if r.forceDiagnosticsHook != nil {
		out = append(out, r.forceDiagnosticsHook(content)...)
	}
	return out
}

// ResetDeptLessonBudget clears the per-run cap on memory_write dept scopes
// for the turn behind ctx.
func (r *Runner) ResetDeptLessonBudget(ctx context.Context) {
	if r == nil {
		return
	}
	r.TurnAt(ctx).resetDeptLessonBudget()
}

// SetCommitsToDisk records whether this run applies its changes, so the
// filesystem tools that cannot stage — delete and rename, which the strict op
// format has no op for — can tell a real run from a preview. Set from the same
// Apply flag that drives SetAllowExecDespiteDryRun and the per-tool commit.
func (r *Runner) SetCommitsToDisk(v bool) {
	if r == nil {
		return
	}
	r.turn.SetCommitsToDisk(v)
}

// SetAppliesAtEnd marks a run on the default turn that stages everything and
// writes it once, with ApplyStaged (TurnOptions.AtEnd).
func (r *Runner) SetAppliesAtEnd(v bool) {
	if r == nil {
		return
	}
	r.turn.overlay.SetAppliesAtEnd(v)
}
