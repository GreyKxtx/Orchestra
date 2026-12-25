package lsp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/orchestra/orchestra/internal/lsp/provision"
	"github.com/orchestra/orchestra/internal/lsp/registry"
	"github.com/orchestra/orchestra/internal/permission"
)

// LSPServerConfig is the configuration for one language server.
// Imported inline to avoid a dependency on internal/config from this package.
type LSPServerConfig struct {
	Language    string            `yaml:"language"`
	Extensions  []string          `yaml:"extensions"`
	Command     []string          `yaml:"command"`
	Env         map[string]string `yaml:"env,omitempty"`
	Disabled    bool              `yaml:"disabled,omitempty"`
	InitOptions map[string]any    `yaml:"init_options,omitempty"`
}

// LSPConfig is the top-level LSP configuration block.
type LSPConfig struct {
	Enabled              *bool             `yaml:"enabled,omitempty"`
	Servers              []LSPServerConfig `yaml:"servers,omitempty"`
	DiagnosticsTimeoutMS int               `yaml:"diagnostics_timeout_ms,omitempty"`
	InitializeTimeoutMS  int               `yaml:"initialize_timeout_ms,omitempty"`
	// LazyStart: when true (default), servers spawn on first use instead of NewManager.
	LazyStart *bool `yaml:"lazy_start,omitempty"`
	// IdleTTLSeconds: shutdown idle servers after N seconds; nil → 300; 0 → disabled.
	IdleTTLSeconds *int `yaml:"idle_ttl_seconds,omitempty"`
	// AutoInstall: ask | true | false (default ask). Ensure wiring is phase B.
	AutoInstall string `yaml:"auto_install,omitempty"`
	// EnsureSyncBudgetMS: how long tryEnsure waits for a sync install before
	// continuing in the background (v2 async). Default 2500. 0 = always async
	// after consent; <0 = always wait (v1 sync).
	EnsureSyncBudgetMS int `yaml:"ensure_sync_budget_ms,omitempty"`
}

func (cfg LSPConfig) EffectiveAutoInstall() string {
	switch strings.ToLower(strings.TrimSpace(cfg.AutoInstall)) {
	case "true", "yes", "1", "always":
		return "true"
	case "false", "no", "0", "never", "off":
		return "false"
	case "ask":
		return "ask"
	case "":
		// Default true: after language detect, install automated servers without a prompt.
		return "true"
	default:
		return "ask"
	}
}

func (cfg LSPConfig) effectiveAutoInstall() string {
	return cfg.EffectiveAutoInstall()
}

// ToolLocation is an LSP location converted to workspace-relative, 1-based coordinates.
type ToolLocation struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	StartCol  int    `json:"start_col"`
	EndLine   int    `json:"end_line"`
	EndCol    int    `json:"end_col"`
}

// ToolDiagnostic is a diagnostic with 1-based positions and a string severity.
type ToolDiagnostic struct {
	StartLine int    `json:"start_line"`
	StartCol  int    `json:"start_col"`
	EndLine   int    `json:"end_line"`
	EndCol    int    `json:"end_col"`
	Severity  string `json:"severity"` // "error" | "warning" | "information" | "hint"
	Source    string `json:"source,omitempty"`
	Message   string `json:"message"`
}

// ToolSymbol is a document symbol in workspace-relative, 1-based coordinates.
type ToolSymbol struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"` // "function", "method", "type", etc.
	Detail    string `json:"detail,omitempty"`
	StartLine int    `json:"start_line"`
	StartCol  int    `json:"start_col"`
	EndLine   int    `json:"end_line"`
	EndCol    int    `json:"end_col"`
}

// ProposedEdit is one proposed rename edit returned to the agent.
type ProposedEdit struct {
	Path      string `json:"path"` // workspace-relative
	StartLine int    `json:"start_line"`
	StartCol  int    `json:"start_col"`
	EndLine   int    `json:"end_line"`
	EndCol    int    `json:"end_col"`
	NewText   string `json:"new_text"`
}

type serverEntry struct {
	cfg   LSPServerConfig
	diags *DiagnosticsCache
	exts  map[string]bool

	// mu guards client + restartCount on the slow / restart path.
	// The fast path (alive client) reads client without the lock and is
	// safe because client is never set to nil after construction — only
	// replaced atomically while mu is held. N1 in audit ledger (Sprint 6).
	mu           sync.Mutex
	client       *Client
	restartCount int // H6 in audit ledger: bounded lazy restart on crash
	lastActivity time.Time

	// recent is the documents this server has open, least recently touched
	// first. Past maxOpenDocs the oldest that is not staged is closed: a
	// document opened for one edit used to stay open for the life of the
	// server, so its memory grew with every file a session touched (DATA-8).
	docsMu sync.Mutex
	recent []string
	// sent is, per open document, the hash of the content the server was
	// last given: a request finds out whether the document changed under
	// the server — on disk, or in the overlay without a sync — and sends it
	// again before asking (audit phase 7).
	sent map[string]string
}

func hashText(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// remember records the content the server was last given for uri.
func (s *serverEntry) remember(uri, content string) {
	s.docsMu.Lock()
	defer s.docsMu.Unlock()
	if s.sent == nil {
		s.sent = map[string]string{}
	}
	s.sent[uri] = hashText(content)
}

func (s *serverEntry) sentHash(uri string) string {
	s.docsMu.Lock()
	defer s.docsMu.Unlock()
	return s.sent[uri]
}

// DefaultMaxOpenDocs is how many documents a server keeps open at once.
const DefaultMaxOpenDocs = 64

// Manager manages one LSP client per language, routing by file extension.
type Manager struct {
	workspaceRoot string
	servers       []*serverEntry
	diagTimeoutMS int
	initTimeoutMS int
	content       ContentProvider
	lazyStart     bool
	idleTTL       time.Duration
	stopCh        chan struct{}
	closeOnce     sync.Once
	// closed makes the Manager terminal: no server is spawned after Close, so a
	// warmup still in flight when the owner shuts down cannot leak a process.
	// servers itself is immutable after construction and is never nil-ed, so
	// concurrent readers need no lock.
	closed      atomic.Bool
	autoInstall string // ask | true | false (mutable when user picks Always)
	installing  atomic.Bool

	ensureSyncBudget time.Duration // see LSPConfig.EnsureSyncBudgetMS
	// maxOpenDocs caps the documents open per server (DefaultMaxOpenDocs).
	maxOpenDocs int

	progressMu sync.Mutex
	progress   *InstallProgress // last/current install progress for health/UI

	pendingMu      sync.Mutex
	pendingEnsures map[string]*ensureJob // id → in-flight install

	// startServerHook replaces Start() in tests (package lsp only).
	startServerHook func(cfg LSPServerConfig, rootURI string) (*Client, error)
}

// InstallProgress is exposed via core.health for TUI status hints.
type InstallProgress struct {
	ID      string `json:"id"`
	Phase   string `json:"phase,omitempty"`
	Percent int    `json:"percent"`
	Message string `json:"message,omitempty"`
}

type ensureJob struct {
	done chan struct{}
	err  error
}

// SetAutoInstall updates the in-memory auto-install policy (session).
func (m *Manager) SetAutoInstall(policy string) {
	if m == nil {
		return
	}
	m.autoInstall = strings.ToLower(strings.TrimSpace(policy))
}

// SetContentProvider wires a staging overlay (or other in-memory source) so
// ensureOpen / readLineText / LSP tools see effective content before --apply.
func (m *Manager) SetContentProvider(p ContentProvider) {
	if m == nil {
		return
	}
	m.content = p
}

// NewManager registers LSP servers and optionally starts them eagerly.
// With lazy_start (default true), no subprocesses are spawned until the first
// tool call for that language. Returns per-server start errors only in eager mode.
func NewManager(workspaceRoot string, cfg LSPConfig) (*Manager, []error) {
	m := newManager(workspaceRoot, cfg)
	var errs []error
	if !m.lazyStart {
		errs = m.startAll()
	}
	m.watchIdle()
	return m, errs
}

// RegisterServers is NewManager that starts nothing, lazy_start or not: with
// lazy_start off the caller has WarmupStart do it when it can wait.
func RegisterServers(workspaceRoot string, cfg LSPConfig) *Manager {
	m := newManager(workspaceRoot, cfg)
	m.watchIdle()
	return m
}

func newManager(workspaceRoot string, cfg LSPConfig) *Manager {
	m := &Manager{
		// Expanded once, here, so every URI the manager builds from this root
		// is the spelling the server itself uses. A short 8.3 root makes the
		// server place every file outside the workspace and report nothing
		// diagnosable — see longpath_windows.go.
		workspaceRoot:    longWorkspacePath(workspaceRoot),
		diagTimeoutMS:    cfg.DiagnosticsTimeoutMS,
		initTimeoutMS:    cfg.InitializeTimeoutMS,
		lazyStart:        cfg.lazyStartEnabled(),
		idleTTL:          cfg.idleTTLDuration(),
		maxOpenDocs:      DefaultMaxOpenDocs,
		autoInstall:      cfg.effectiveAutoInstall(),
		ensureSyncBudget: cfg.ensureSyncBudget(),
		pendingEnsures:   make(map[string]*ensureJob),
		stopCh:           make(chan struct{}),
	}
	if m.diagTimeoutMS <= 0 {
		m.diagTimeoutMS = 1500
	}
	if m.initTimeoutMS <= 0 {
		m.initTimeoutMS = int(DefaultInitializeTimeout / time.Millisecond)
	}
	if cfg.Enabled != nil && !*cfg.Enabled {
		return m
	}

	for _, sc := range cfg.Servers {
		if sc.Disabled || len(sc.Command) == 0 {
			continue
		}
		diags := NewDiagnosticsCache()
		exts := make(map[string]bool, len(sc.Extensions))
		for _, ext := range sc.Extensions {
			exts[strings.ToLower(ext)] = true
		}
		entry := &serverEntry{cfg: sc, diags: diags, exts: exts, lastActivity: time.Now()}

		m.servers = append(m.servers, entry)
	}

	return m
}

func (m *Manager) watchIdle() {
	if m.idleTTL > 0 && len(m.servers) > 0 {
		go m.idleWatcher()
	}
}

const lspStartTimeout = 30 * time.Second

// startAll starts the servers of a manager nobody else has yet. One that does
// not start is dropped.
func (m *Manager) startAll() (errs []error) {
	started := m.servers[:0]
	for _, s := range m.servers {
		startCtx, cancel := context.WithTimeout(context.Background(), lspStartTimeout)
		c, err := m.startServer(s, PathToURI(m.workspaceRoot), startCtx)
		cancel()
		if err != nil {
			errs = append(errs, fmt.Errorf("lsp server %q: %w", s.cfg.Language, err))
			continue
		}
		c.DiagCache = s.diags
		go dispatchNotifications(c, s.diags)
		s.client = c
		started = append(started, s)
	}
	m.servers = started
	return errs
}

func (cfg LSPConfig) lazyStartEnabled() bool {
	if cfg.LazyStart == nil {
		return true
	}
	return *cfg.LazyStart
}

func (cfg LSPConfig) idleTTLDuration() time.Duration {
	if cfg.IdleTTLSeconds == nil {
		return 5 * time.Minute
	}
	if *cfg.IdleTTLSeconds <= 0 {
		return 0
	}
	return time.Duration(*cfg.IdleTTLSeconds) * time.Second
}

func (cfg LSPConfig) ensureSyncBudget() time.Duration {
	ms := cfg.EnsureSyncBudgetMS
	if ms < 0 {
		return -1 // always sync
	}
	if ms == 0 {
		// Default: wait briefly, then continue async (v2).
		return 2500 * time.Millisecond
	}
	return time.Duration(ms) * time.Millisecond
}

func (m *Manager) startServer(entry *serverEntry, rootURI string, ctx context.Context) (*Client, error) {
	cfg := entry.cfg
	// Test hooks with dummy/unknown commands skip real resolve/ensure entirely.
	if m.startServerHook != nil && len(cfg.Command) > 0 {
		if _, known := registry.ByBinaryName(filepath.Base(cfg.Command[0])); !known {
			return m.startServerHook(cfg, rootURI)
		}
	}
	res, err := provision.Resolve(cfg.Command)
	if err != nil {
		res, err = m.tryEnsureAndResolve(ctx, cfg, err)
		if err != nil {
			// Async install in flight — do not fall through to test hooks.
			if provision.IsEnsurePending(err) {
				return nil, err
			}
			fmt.Fprintf(os.Stderr, "lsp: resolve %q: %v\n", cfg.Language, err)
			return nil, err
		}
	}
	if res.Source == provision.SourceCache {
		fmt.Fprintf(os.Stderr, "lsp: using cached %s (%s)\n", cfg.Language, res.Command[0])
	}
	cfg.Command = res.Command
	if m.startServerHook != nil {
		return m.startServerHook(cfg, rootURI)
	}
	initTimeout := time.Duration(m.initTimeoutMS) * time.Millisecond
	return Start(ctx, cfg.Language, cfg.Command, cfg.Env, rootURI, cfg.InitOptions, initTimeout)
}

func (m *Manager) tryEnsureAndResolve(ctx context.Context, cfg LSPServerConfig, resolveErr error) (provision.Result, error) {
	if len(cfg.Command) == 0 {
		return provision.Result{}, resolveErr
	}
	entry, ok := registry.ByBinaryName(filepath.Base(cfg.Command[0]))
	if !ok {
		// Custom/unknown binary name — do not infer a catalog server by language.
		return provision.Result{}, resolveErr
	}
	if !provision.CanEnsure(entry.ID) {
		// No automated installer for this language yet.
		return provision.Result{}, resolveErr
	}

	policy := m.autoInstall
	if policy == "" {
		policy = "ask"
	}
	switch policy {
	case "false":
		return provision.Result{}, resolveErr
	case "ask":
		// The consent is the caller's: the turn behind ctx carries the client
		// that answers for it (permission.WithRequester). It used to be set
		// on the manager by whichever turn started last, so a prompt raised
		// by one session's tool call could reach another session's client.
		consent := permission.RequesterFrom(ctx)
		if consent == nil {
			return provision.Result{}, fmt.Errorf("%w (no interactive consent; set lsp.auto_install: true or run orchestra lsp ensure %s)", resolveErr, entry.Language)
		}
		desc := fmt.Sprintf("Установить %s (%s) в ~/.orchestra/lsp?\n%s", entry.ID, entry.Version, entry.InstallHint)
		resp, perr := consent.RequestPermission(ctx, permission.Request{
			Tool:        "lsp.install",
			Kind:        "lsp.install",
			Description: desc,
			Reason:      entry.ID,
		})
		if perr != nil {
			return provision.Result{}, fmt.Errorf("lsp install consent: %w", perr)
		}
		if !resp.Approved {
			return provision.Result{}, fmt.Errorf("%w (install declined)", resolveErr)
		}
		if resp.Always {
			m.autoInstall = "true"
		}
	case "true":
		// silent ensure
	default:
		return provision.Result{}, resolveErr
	}

	m.installing.Store(true)
	fmt.Fprintf(os.Stderr, "lsp: ensuring %s…\n", entry.ID)

	ensureCtx := provision.WithProgress(context.Background(), func(ev provision.ProgressEvent) {
		m.setInstallProgress(&InstallProgress{
			ID:      ev.ID,
			Phase:   ev.Phase,
			Percent: ev.Percent,
			Message: ev.Message,
		})
	})
	ensureCtx, cancel := context.WithTimeout(ensureCtx, 10*time.Minute)

	job, started := m.beginEnsureJob(entry.ID)
	if !started {
		cancel()
		// Another caller already installing this id.
		m.installing.Store(true) // keep status until that job finishes
		return provision.Result{}, provision.ErrEnsurePending
	}

	go func() {
		defer cancel()
		err := provision.Ensure(ensureCtx, entry.ID)
		m.finishEnsureJob(entry.ID, job, err)
		if err != nil {
			fmt.Fprintf(os.Stderr, "lsp: ensure %s failed: %v\n", entry.ID, err)
		} else {
			fmt.Fprintf(os.Stderr, "lsp: ensure %s done\n", entry.ID)
		}
		if !m.hasPendingEnsures() {
			m.installing.Store(false)
		}
	}()

	budget := m.ensureSyncBudget
	if budget < 0 {
		// v1: wait until finished
		select {
		case <-job.done:
		case <-ctx.Done():
			return provision.Result{}, ctx.Err()
		}
		if job.err != nil {
			return provision.Result{}, job.err
		}
		return provision.Resolve(cfg.Command)
	}
	if budget == 0 {
		return provision.Result{}, provision.ErrEnsurePending
	}

	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case <-job.done:
		if job.err != nil {
			return provision.Result{}, job.err
		}
		return provision.Resolve(cfg.Command)
	case <-timer.C:
		return provision.Result{}, provision.ErrEnsurePending
	case <-ctx.Done():
		return provision.Result{}, ctx.Err()
	}
}

func (m *Manager) beginEnsureJob(id string) (*ensureJob, bool) {
	m.pendingMu.Lock()
	defer m.pendingMu.Unlock()
	if m.pendingEnsures == nil {
		m.pendingEnsures = make(map[string]*ensureJob)
	}
	if j, ok := m.pendingEnsures[id]; ok {
		return j, false
	}
	j := &ensureJob{done: make(chan struct{})}
	m.pendingEnsures[id] = j
	return j, true
}

func (m *Manager) finishEnsureJob(id string, job *ensureJob, err error) {
	m.pendingMu.Lock()
	defer m.pendingMu.Unlock()
	job.err = err
	close(job.done)
	delete(m.pendingEnsures, id)
}

func (m *Manager) hasPendingEnsures() bool {
	m.pendingMu.Lock()
	defer m.pendingMu.Unlock()
	return len(m.pendingEnsures) > 0
}

// EnsurePendingFor reports whether an async install is in flight for the
// language server that handles relPath.
func (m *Manager) EnsurePendingFor(relPath string) bool {
	if m == nil || m.IsEmpty() {
		return false
	}
	ext := strings.ToLower(filepath.Ext(relPath))
	m.pendingMu.Lock()
	defer m.pendingMu.Unlock()
	if len(m.pendingEnsures) == 0 {
		return false
	}
	for _, s := range m.servers {
		if !s.exts[ext] {
			continue
		}
		entry, ok := registry.ByBinaryName(filepath.Base(s.cfg.Command[0]))
		if !ok {
			entry, ok = registry.ByLanguage(s.cfg.Language)
		}
		if ok {
			if _, pending := m.pendingEnsures[entry.ID]; pending {
				return true
			}
		}
		// Also match by language id keys used in pending map.
		if _, pending := m.pendingEnsures[s.cfg.Language]; pending {
			return true
		}
	}
	return m.installing.Load()
}

func (m *Manager) setInstallProgress(p *InstallProgress) {
	m.progressMu.Lock()
	defer m.progressMu.Unlock()
	m.progress = p
}

// GetInstallProgress returns a copy of the latest ensure progress, if any.
func (m *Manager) GetInstallProgress() *InstallProgress {
	if m == nil {
		return nil
	}
	m.progressMu.Lock()
	defer m.progressMu.Unlock()
	if m.progress == nil {
		return nil
	}
	cp := *m.progress
	return &cp
}

// lockedSoon takes the entry's lock unless somebody keeps it: a start holds it
// until the server has answered, every other holder for a moment.
func (s *serverEntry) lockedSoon() bool {
	for range 10 {
		if s.mu.TryLock() {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

// RuntimeStatus reports LSP readiness for UI: off | idle | installing | active.
// It does not wait: a server that is starting is not active yet.
func (m *Manager) RuntimeStatus() string {
	if m.IsEmpty() {
		return "off"
	}
	if m.installing.Load() || m.hasPendingEnsures() {
		return "installing"
	}
	for _, s := range m.servers {
		if !s.lockedSoon() {
			continue
		}
		alive := s.client != nil && !s.client.IsDead()
		s.mu.Unlock()
		if alive {
			return "active"
		}
	}
	return "idle"
}

// Close shuts down all managed servers and stops the idle watcher.
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.closed.Store(true)
	m.closeOnce.Do(func() {
		if m.stopCh != nil {
			close(m.stopCh)
		}
	})
	for _, s := range m.servers {
		s.mu.Lock()
		if s.client != nil && !s.client.IsDead() {
			_ = s.client.Close()
		}
		s.client = nil
		s.mu.Unlock()
	}
}

// IsEmpty reports whether any LSP servers are configured (not whether they are running).
func (m *Manager) IsEmpty() bool { return m == nil || len(m.servers) == 0 }

// WarmupStart spawns every registered language server when lazy_start is false.
// With lazy_start (default), servers spawn on first tool touch per extension.
func (m *Manager) WarmupStart(ctx context.Context) {
	if m == nil || m.IsEmpty() || m.lazyStart || m.closed.Load() {
		return
	}
	for _, s := range m.servers {
		if ctx.Err() != nil || m.closed.Load() {
			return
		}
		if s == nil || s.cfg.Disabled {
			continue
		}
		if err := m.ensureClient(ctx, s); err != nil {
			fmt.Fprintf(os.Stderr, "lsp: warmup start %q: %v\n", s.cfg.Language, err)
		}
	}
}

// ForTest creates a Manager from a pre-started *Client, for use in tests.
// The client is assumed to have already completed the initialize handshake.
func ForTest(workspaceRoot string, c *Client, extensions []string, diagTimeoutMS int) *Manager {
	exts := make(map[string]bool, len(extensions))
	for _, ext := range extensions {
		exts[strings.ToLower(ext)] = true
	}
	diags := NewDiagnosticsCache()
	c.DiagCache = diags
	go dispatchNotifications(c, diags)
	if diagTimeoutMS <= 0 {
		diagTimeoutMS = 1500
	}
	m := &Manager{
		workspaceRoot: workspaceRoot,
		diagTimeoutMS: diagTimeoutMS,
		lazyStart:     false,
		maxOpenDocs:   DefaultMaxOpenDocs,
		stopCh:        make(chan struct{}),
	}
	m.servers = append(m.servers, &serverEntry{
		cfg:    LSPServerConfig{Extensions: extensions},
		client: c,
		diags:  diags,
		exts:   exts,
	})
	return m
}

// dispatchNotifications reads notifications from c and routes them to diags.
func dispatchNotifications(c *Client, diags *DiagnosticsCache) {
	for msg := range c.Notifications() {
		if msg.Method == "textDocument/publishDiagnostics" {
			diags.HandleNotification(msg.Params)
		}
	}
}

// maxLSPRestarts caps how many times serverForPath will try to lazily
// restart a dead server per Core lifetime. After this, the language is
// considered unsupported for the rest of the session. H6 in audit ledger.
const maxLSPRestarts = 3

func (m *Manager) serverForPath(ctx context.Context, relPath string) (*serverEntry, error) {
	if m.IsEmpty() {
		return nil, fmt.Errorf("lsp: no servers configured (add lsp.servers to .orchestra.yml)")
	}
	ext := strings.ToLower(filepath.Ext(relPath))
	for _, s := range m.servers {
		if !s.exts[ext] {
			continue
		}
		if err := m.ensureClient(ctx, s); err != nil {
			return nil, err
		}
		return s, nil
	}
	return nil, fmt.Errorf("lsp: no server configured for %q files (ext=%q)", relPath, ext)
}

// ensureClient starts or revives the LSP client for s. Serializes concurrent
// start attempts per entry. TTL shutdown sets client=nil without bumping
// restartCount; unexpected death increments restartCount (H6).
func (m *Manager) ensureClient(ctx context.Context, s *serverEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if m.closed.Load() {
		return fmt.Errorf("lsp server %q: manager closed", s.cfg.Language)
	}
	if s.client != nil && !s.client.IsDead() {
		s.lastActivity = time.Now()
		return nil
	}
	if s.client != nil && s.client.IsDead() {
		s.restartCount++
		_ = s.client.Close()
		s.client = nil
	}
	if s.restartCount >= maxLSPRestarts {
		return fmt.Errorf("lsp server %q: exceeded max restarts (%d)", s.cfg.Language, maxLSPRestarts)
	}

	rootURI := PathToURI(m.workspaceRoot)
	// The start outlives the call that needed the server, but a server it
	// has to install first asks the caller's client.
	startCtx, cancel := context.WithTimeout(
		permission.WithRequester(context.Background(), permission.RequesterFrom(ctx)), lspStartTimeout)
	// Close waits for s.mu, so it ends the start first.
	go func() {
		select {
		case <-m.stopCh:
			cancel()
		case <-startCtx.Done():
		}
	}()
	fresh, err := m.startServer(s, rootURI, startCtx)
	cancel()
	if err != nil {
		s.restartCount++
		return fmt.Errorf("lsp server %q: %w", s.cfg.Language, err)
	}
	fresh.DiagCache = s.diags
	go dispatchNotifications(fresh, s.diags)
	s.client = fresh
	s.lastActivity = time.Now()
	go m.reopenStaged(s)
	return nil
}

func (m *Manager) idleWatcher() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			m.checkIdleShutdown()
		}
	}
}

func (m *Manager) checkIdleShutdown() {
	if m.idleTTL <= 0 {
		return
	}
	cutoff := time.Now().Add(-m.idleTTL)
	for _, s := range m.servers {
		s.mu.Lock()
		if s.client != nil && !s.client.IsDead() && s.lastActivity.Before(cutoff) {
			_ = s.client.Close()
			s.client = nil
		}
		s.mu.Unlock()
	}
}

// reopenStaged didOpens all staged overlay paths matching s's extensions.
func (m *Manager) reopenStaged(s *serverEntry) {
	if m.content == nil {
		return
	}
	sp, ok := m.content.(StagedPathsProvider)
	if !ok {
		return
	}
	s.mu.Lock()
	c := s.client
	exts := s.exts
	s.mu.Unlock()
	if c == nil || c.IsDead() {
		return
	}
	ctx := context.Background()
	for _, relPath := range sp.ListStagedPaths() {
		ext := strings.ToLower(filepath.Ext(relPath))
		if !exts[ext] {
			continue
		}
		content, err := m.fileContent(relPath)
		if err != nil {
			continue
		}
		absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
		uri := PathToURI(absPath)
		if c.IsOpen(uri) {
			_ = c.DidChange(ctx, uri, content)
			s.remember(uri, content)
			s.touch(uri)
			continue
		}
		_ = c.DidOpen(ctx, uri, langIDFromExt(ext), content)
		s.remember(uri, content)
		s.touch(uri)
	}
}

// CheckIdleShutdownForTest runs one idle-TTL sweep (tests only).
func (m *Manager) CheckIdleShutdownForTest() { m.checkIdleShutdown() }

// SetEnsureSyncBudgetForTest sets the sync→async budget (tests only).
// Negative = always sync; 0 = always async after consent.
func (m *Manager) SetEnsureSyncBudgetForTest(d time.Duration) {
	if m == nil {
		return
	}
	m.ensureSyncBudget = d
}

// SetLazyStartForTest toggles lazy_start after construction (tests only).
func (m *Manager) SetLazyStartForTest(v bool) {
	if m == nil {
		return
	}
	m.lazyStart = v
}

// SetStartServerHookForTest replaces Start() during ensureClient (tests only).
func (m *Manager) SetStartServerHookForTest(hook func(cfg LSPServerConfig, rootURI string) (*Client, error)) {
	if m == nil {
		return
	}
	m.startServerHook = hook
}

// SetLastActivityForTest sets lastActivity for the first server matching language (tests only).
func (m *Manager) SetLastActivityForTest(language string, t time.Time) {
	for _, s := range m.servers {
		if s.cfg.Language != language {
			continue
		}
		s.mu.Lock()
		s.lastActivity = t
		s.mu.Unlock()
		return
	}
}

// ClientRunningForTest reports whether the server for language has a live client (tests only).
func (m *Manager) ClientRunningForTest(language string) bool {
	for _, s := range m.servers {
		if s.cfg.Language != language {
			continue
		}
		s.mu.Lock()
		ok := s.client != nil && !s.client.IsDead()
		s.mu.Unlock()
		return ok
	}
	return false
}

// ensureOpen has the server hold relPath as the caller sees it before a
// request about it: opened when it is not, sent again when it changed under
// the server since — on disk, or in the overlay without a sync — so the
// answer is about the version that exists, not the one the server was given
// first.
func (m *Manager) ensureOpen(ctx context.Context, s *serverEntry, relPath string) error {
	absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
	uri := PathToURI(absPath)
	content, err := m.fileContent(relPath)
	if err != nil {
		if s.client.IsOpen(uri) {
			return nil
		}
		return fmt.Errorf("lsp: read %s: %w", relPath, err)
	}
	if s.client.IsOpen(uri) {
		if s.sentHash(uri) == hashText(content) {
			return nil
		}
		if err := s.client.DidChange(ctx, uri, content); err != nil {
			return fmt.Errorf("lsp: didChange %s: %w", relPath, err)
		}
		s.remember(uri, content)
		s.touch(uri)
		return nil
	}
	if err := s.client.DidOpen(ctx, uri, langIDFromExt(filepath.Ext(relPath)), content); err != nil {
		return err
	}
	s.remember(uri, content)
	s.touch(uri)
	m.evictOpenDocs(ctx, s)
	return nil
}

// fileContent returns effective text for relPath (staging overlay when set).
func (m *Manager) fileContent(relPath string) (string, error) {
	relPath = filepath.ToSlash(relPath)
	if m != nil && m.content != nil {
		if c, ok := m.content.EffectiveContent(relPath); ok {
			return c, nil
		}
	}
	absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
	b, err := os.ReadFile(absPath)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// DidClose sends textDocument/didClose for every server that has the
// document at relPath open, and forgets cached diagnostics for that URI.
// H7 in audit ledger: previously fs.delete / fs.rename did nothing on the
// LSP side, leaving stale open-document state for the deleted file and
// stale diagnostics in DiagnosticsCache forever. Safe to call even when
// the document isn't open on any server (silent no-op).
func (m *Manager) DidClose(ctx context.Context, relPath string) {
	if m.IsEmpty() {
		return
	}
	absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
	uri := PathToURI(absPath)
	for _, s := range m.servers {
		if s.client == nil || s.client.IsDead() {
			continue
		}
		if !s.client.IsOpen(uri) {
			continue
		}
		_ = s.client.DidClose(ctx, uri)
		s.forget(uri)
		if s.diags != nil {
			s.diags.Forget(uri)
		}
	}
}

// readLineText returns the raw text of `line` (0-based) from the file at
// relPath. Returns "" on any read or out-of-range error — callers pass the
// result to pos.ToLSP where "" simply means "fall through unchanged", which
// is safe for ASCII columns. H4 in audit ledger: previously every ToLSP
// callsite passed "" hard-coded, so non-ASCII columns sent to UTF-16
// servers were wrong by the number of multi-byte runes before them.
func (m *Manager) readLineText(relPath string, line int) string {
	if line < 0 {
		return ""
	}
	content, err := m.fileContent(relPath)
	if err != nil {
		return ""
	}
	// Walk for the Nth line manually so we don't allocate the full split
	// slice for a single-line lookup.
	cur := 0
	start := 0
	for i := 0; i < len(content); i++ {
		if content[i] != '\n' {
			continue
		}
		if cur == line {
			return content[start:i]
		}
		cur++
		start = i + 1
	}
	if cur == line { // last line (no trailing newline)
		return content[start:]
	}
	return ""
}

// Definition returns the definition location(s) of the symbol at pos.
func (m *Manager) Definition(ctx context.Context, relPath string, pos ToolPosition) ([]ToolLocation, error) {
	s, err := m.serverForPath(ctx, relPath)
	if err != nil {
		return nil, err
	}
	if err := m.ensureOpen(ctx, s, relPath); err != nil {
		return nil, err
	}
	absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
	uri := PathToURI(absPath)

	raw, err := s.client.Request(ctx, "textDocument/definition", map[string]any{
		"textDocument": map[string]string{"uri": uri},
		"position":     pos.ToLSP(s.client.PosEncoding(), m.readLineText(relPath, pos.Line)),
	})
	if err != nil {
		return nil, fmt.Errorf("lsp.definition: %w", err)
	}
	locs, err := parseLocations(raw)
	if err != nil {
		return nil, fmt.Errorf("lsp.definition parse: %w", err)
	}
	return m.locsToTool(locs), nil
}

// References returns all references to the symbol at pos.
func (m *Manager) References(ctx context.Context, relPath string, pos ToolPosition, includeDecl bool) ([]ToolLocation, error) {
	s, err := m.serverForPath(ctx, relPath)
	if err != nil {
		return nil, err
	}
	if err := m.ensureOpen(ctx, s, relPath); err != nil {
		return nil, err
	}
	absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
	uri := PathToURI(absPath)

	raw, err := s.client.Request(ctx, "textDocument/references", map[string]any{
		"textDocument": map[string]string{"uri": uri},
		"position":     pos.ToLSP(s.client.PosEncoding(), m.readLineText(relPath, pos.Line)),
		"context":      map[string]bool{"includeDeclaration": includeDecl},
	})
	if err != nil {
		return nil, fmt.Errorf("lsp.references: %w", err)
	}
	var locs []Location
	if err := json.Unmarshal(raw, &locs); err != nil {
		if string(raw) == "null" {
			return []ToolLocation{}, nil
		}
		return nil, fmt.Errorf("lsp.references parse: %w", err)
	}
	return m.locsToTool(locs), nil
}

// Hover returns hover text for the symbol at pos.
func (m *Manager) Hover(ctx context.Context, relPath string, pos ToolPosition) (string, error) {
	s, err := m.serverForPath(ctx, relPath)
	if err != nil {
		return "", err
	}
	if err := m.ensureOpen(ctx, s, relPath); err != nil {
		return "", err
	}
	absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
	uri := PathToURI(absPath)

	raw, err := s.client.Request(ctx, "textDocument/hover", map[string]any{
		"textDocument": map[string]string{"uri": uri},
		"position":     pos.ToLSP(s.client.PosEncoding(), m.readLineText(relPath, pos.Line)),
	})
	if err != nil {
		return "", fmt.Errorf("lsp.hover: %w", err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	return extractHoverText(raw), nil
}

// GetDiagnostics returns current diagnostics for relPath.
// Waits briefly for the initial diagnostics push if none are cached.
func (m *Manager) GetDiagnostics(ctx context.Context, relPath string) ([]ToolDiagnostic, error) {
	s, err := m.serverForPath(ctx, relPath)
	if err != nil {
		return nil, err
	}
	if err := m.ensureOpen(ctx, s, relPath); err != nil {
		return nil, err
	}
	absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
	uri := PathToURI(absPath)

	diags := s.diags.Get(uri)
	if diags == nil {
		tctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		diags = s.diags.WaitForUpdate(tctx, uri)
	}
	return diagsToTool(diags), nil
}

// Rename returns proposed edits for renaming the symbol at pos to newName.
// The edits are returned as ProposedEdit slices; the agent applies them via fs.edit/fs.write.
func (m *Manager) Rename(ctx context.Context, relPath string, pos ToolPosition, newName string) ([]ProposedEdit, error) {
	s, err := m.serverForPath(ctx, relPath)
	if err != nil {
		return nil, err
	}
	if err := m.ensureOpen(ctx, s, relPath); err != nil {
		return nil, err
	}
	absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
	uri := PathToURI(absPath)

	raw, err := s.client.Request(ctx, "textDocument/rename", map[string]any{
		"textDocument": map[string]string{"uri": uri},
		"position":     pos.ToLSP(s.client.PosEncoding(), m.readLineText(relPath, pos.Line)),
		"newName":      newName,
	})
	if err != nil {
		return nil, fmt.Errorf("lsp.rename: %w", err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, fmt.Errorf("lsp.rename: server returned no edits")
	}
	var we WorkspaceEdit
	if err := json.Unmarshal(raw, &we); err != nil {
		return nil, fmt.Errorf("lsp.rename parse: %w", err)
	}
	return m.workspaceEditToProposed(we), nil
}

// DocumentSymbols returns the outline symbols for relPath via textDocument/documentSymbol.
// Returns nil (not an error) if no server handles the file or the server returns nothing.
func (m *Manager) DocumentSymbols(ctx context.Context, relPath string) ([]ToolSymbol, error) {
	s, err := m.serverForPath(ctx, relPath)
	if err != nil {
		return nil, err
	}
	if err := m.ensureOpen(ctx, s, relPath); err != nil {
		return nil, err
	}
	absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
	uri := PathToURI(absPath)

	raw, err := s.client.Request(ctx, "textDocument/documentSymbol", map[string]any{
		"textDocument": map[string]string{"uri": uri},
	})
	if err != nil {
		return nil, fmt.Errorf("lsp.documentSymbol: %w", err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	return parseDocSymbols(raw), nil
}

// SyncStaged pushes overlay content to LSP (didOpen or full didChange) without
// waiting for diagnostics. No-op when LSP is disabled or no server handles ext.
func (m *Manager) SyncStaged(ctx context.Context, relPath, content string) error {
	if m == nil || m.IsEmpty() {
		return nil
	}
	s, err := m.serverForPath(ctx, relPath)
	if err != nil {
		return err
	}
	absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
	uri := PathToURI(absPath)

	if s.client == nil || s.client.IsDead() {
		return fmt.Errorf("lsp: SyncStaged %s: client not ready", relPath)
	}
	if s.client.IsOpen(uri) {
		if err := s.client.DidChange(ctx, uri, content); err != nil {
			return fmt.Errorf("lsp: SyncStaged DidChange %s: %w", relPath, err)
		}
		s.remember(uri, content)
		s.touch(uri)
		return nil
	}
	langID := langIDFromExt(filepath.Ext(relPath))
	if err := s.client.DidOpen(ctx, uri, langID, content); err != nil {
		return fmt.Errorf("lsp: SyncStaged DidOpen %s: %w", relPath, err)
	}
	s.remember(uri, content)
	s.touch(uri)
	m.evictOpenDocs(ctx, s)
	return nil
}

// touch marks uri as the document most recently used on s.
func (s *serverEntry) touch(uri string) {
	s.docsMu.Lock()
	defer s.docsMu.Unlock()
	s.forgetLocked(uri)
	s.recent = append(s.recent, uri)
}

func (s *serverEntry) forget(uri string) {
	s.docsMu.Lock()
	defer s.docsMu.Unlock()
	delete(s.sent, uri)
	s.forgetLocked(uri)
}

func (s *serverEntry) forgetLocked(uri string) {
	for i, u := range s.recent {
		if u == uri {
			s.recent = append(s.recent[:i], s.recent[i+1:]...)
			return
		}
	}
}

// evictOpenDocs closes the least recently used documents past maxOpenDocs,
// staged ones excepted: their content exists only in the overlay, and a
// server that closed them would read the disk instead.
func (m *Manager) evictOpenDocs(ctx context.Context, s *serverEntry) {
	limit := m.maxOpenDocs
	if limit <= 0 {
		return
	}
	keep := map[string]bool{}
	if sp, ok := m.content.(StagedPathsProvider); ok {
		for _, rel := range sp.ListStagedPaths() {
			keep[PathToURI(filepath.Join(m.workspaceRoot, filepath.FromSlash(rel)))] = true
		}
	}
	var victims []string
	s.docsMu.Lock()
	open := len(s.recent)
	for i := 0; i < len(s.recent) && open > limit; {
		uri := s.recent[i]
		if keep[uri] {
			i++
			continue
		}
		s.recent = append(s.recent[:i], s.recent[i+1:]...)
		delete(s.sent, uri)
		victims = append(victims, uri)
		open--
	}
	s.docsMu.Unlock()
	for _, uri := range victims {
		_ = s.client.DidClose(ctx, uri)
		if s.diags != nil {
			s.diags.Forget(uri)
		}
	}
}

// SetMaxOpenDocsForTest caps the open documents per server (tests only).
func (m *Manager) SetMaxOpenDocsForTest(n int) {
	if m != nil {
		m.maxOpenDocs = n
	}
}

// SyncAndDiagnose notifies the server of new file content and waits for diagnostics.
// Returns nil (not an error) if no server handles the file or on timeout.
//
// M17 in audit ledger: DidChange / DidOpen errors are logged at the
// Manager level (via the caller's stderr through fmt.Errorf) so the
// operator at least sees them in the agent logs — the function still
// returns nil to keep the diagnostics-empty contract intact for callers
// that treat "no diagnostics" as "all clean".
func (m *Manager) SyncAndDiagnose(ctx context.Context, relPath, content string) []ToolDiagnostic {
	if err := m.SyncStaged(ctx, relPath, content); err != nil {
		if provision.IsEnsurePending(err) {
			fmt.Fprintf(os.Stderr, "lsp: SyncAndDiagnose: ensure pending for %s\n", relPath)
			return nil
		}
		fmt.Fprintf(os.Stderr, "lsp: SyncAndDiagnose: %v\n", err)
		return nil
	}
	s, err := m.serverForPath(ctx, relPath)
	if err != nil {
		return nil
	}
	absPath := filepath.Join(m.workspaceRoot, filepath.FromSlash(relPath))
	uri := PathToURI(absPath)

	timeout := time.Duration(m.diagTimeoutMS) * time.Millisecond
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	return diagsToTool(s.diags.WaitForUpdate(tctx, uri))
}

// --- helpers ---

func (m *Manager) locsToTool(locs []Location) []ToolLocation {
	out := make([]ToolLocation, 0, len(locs))
	for _, loc := range locs {
		absPath, err := URIToPath(loc.URI)
		if err != nil {
			continue
		}
		relPath, err := filepath.Rel(m.workspaceRoot, absPath)
		if err != nil {
			continue
		}
		// M20 in audit ledger: drop out-of-workspace results (stdlib defs,
		// dependency sources at $GOPATH/pkg/mod, …). Their paths come back
		// as `../../usr/local/go/src/fmt/print.go` which downstream tools
		// reject as path-traversal. The model would see them and try to
		// `fs.read` — guaranteed failure. Better to omit than to mislead.
		if relPath == ".." || strings.HasPrefix(relPath, ".."+string(os.PathSeparator)) {
			continue
		}
		out = append(out, ToolLocation{
			Path:      filepath.ToSlash(relPath),
			StartLine: int(loc.Range.Start.Line) + 1,
			StartCol:  int(loc.Range.Start.Character) + 1,
			EndLine:   int(loc.Range.End.Line) + 1,
			EndCol:    int(loc.Range.End.Character) + 1,
		})
	}
	return out
}

func diagsToTool(diags []Diagnostic) []ToolDiagnostic {
	out := make([]ToolDiagnostic, 0, len(diags))
	for _, d := range diags {
		// gopls between an edit that adds an import and its reload of the
		// package's metadata: not the code's error, and a model reverted a
		// correct fix over it. A real missing package reads differently.
		if strings.Contains(d.Message, "missing metadata for import of") {
			continue
		}
		out = append(out, ToolDiagnostic{
			StartLine: int(d.Range.Start.Line) + 1,
			StartCol:  int(d.Range.Start.Character) + 1,
			EndLine:   int(d.Range.End.Line) + 1,
			EndCol:    int(d.Range.End.Character) + 1,
			Severity:  d.Severity.String(),
			Source:    d.Source,
			Message:   d.Message,
		})
	}
	return out
}

func (m *Manager) workspaceEditToProposed(we WorkspaceEdit) []ProposedEdit {
	editsPerURI := make(map[string][]TextEdit)
	if len(we.DocumentChanges) > 0 {
		for _, dc := range we.DocumentChanges {
			editsPerURI[dc.TextDocument.URI] = append(editsPerURI[dc.TextDocument.URI], dc.Edits...)
		}
	} else {
		for uri, edits := range we.Changes {
			editsPerURI[uri] = edits
		}
	}
	var out []ProposedEdit
	for uri, edits := range editsPerURI {
		absPath, err := URIToPath(uri)
		if err != nil {
			continue
		}
		relPath, _ := filepath.Rel(m.workspaceRoot, absPath)
		for _, edit := range edits {
			out = append(out, ProposedEdit{
				Path:      filepath.ToSlash(relPath),
				StartLine: int(edit.Range.Start.Line) + 1,
				StartCol:  int(edit.Range.Start.Character) + 1,
				EndLine:   int(edit.Range.End.Line) + 1,
				EndCol:    int(edit.Range.End.Character) + 1,
				NewText:   edit.NewText,
			})
		}
	}
	return out
}

// parseLocations handles the polymorphic definition response.
func parseLocations(raw json.RawMessage) ([]Location, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var arr []Location
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr, nil
	}
	var single Location
	if err := json.Unmarshal(raw, &single); err == nil && single.URI != "" {
		return []Location{single}, nil
	}
	// LocationLink[]
	var links []LocationLink
	if err := json.Unmarshal(raw, &links); err == nil {
		out := make([]Location, 0, len(links))
		for _, l := range links {
			out = append(out, Location{URI: l.TargetURI, Range: l.TargetSelectionRange})
		}
		return out, nil
	}
	return nil, fmt.Errorf("unexpected definition response")
}

// extractHoverText converts the polymorphic hover result to a string.
func extractHoverText(raw json.RawMessage) string {
	// Try { contents: MarkupContent }
	var h struct {
		Contents json.RawMessage `json:"contents"`
	}
	if err := json.Unmarshal(raw, &h); err == nil && len(h.Contents) > 0 {
		var mc MarkupContent
		if err := json.Unmarshal(h.Contents, &mc); err == nil && mc.Value != "" {
			return mc.Value
		}
		var s string
		if err := json.Unmarshal(h.Contents, &s); err == nil {
			return s
		}
		var arr []json.RawMessage
		if err := json.Unmarshal(h.Contents, &arr); err == nil {
			parts := make([]string, 0, len(arr))
			for _, item := range arr {
				var s string
				if err := json.Unmarshal(item, &s); err == nil {
					parts = append(parts, s)
					continue
				}
				var ms struct {
					Value string `json:"value"`
				}
				if err := json.Unmarshal(item, &ms); err == nil {
					parts = append(parts, ms.Value)
				}
			}
			return strings.Join(parts, "\n\n")
		}
	}
	// Try MarkupContent directly
	var mc MarkupContent
	if err := json.Unmarshal(raw, &mc); err == nil && mc.Value != "" {
		return mc.Value
	}
	return ""
}

// parseDocSymbols handles both DocumentSymbol[] (hierarchical) and SymbolInformation[] (flat).
func parseDocSymbols(raw json.RawMessage) []ToolSymbol {
	// Probe: if first element has a "location" key → SymbolInformation[].
	var probe []struct {
		Location *Location `json:"location"`
	}
	if err := json.Unmarshal(raw, &probe); err == nil && len(probe) > 0 && probe[0].Location != nil {
		var symInfos []SymbolInformation
		if err := json.Unmarshal(raw, &symInfos); err == nil {
			return symInfosToTool(symInfos)
		}
	}
	// Otherwise → DocumentSymbol[].
	var docSyms []DocumentSymbol
	if err := json.Unmarshal(raw, &docSyms); err == nil {
		return flattenDocSymbols(docSyms, nil)
	}
	return nil
}

// flattenDocSymbols recursively flattens the hierarchical DocumentSymbol tree.
func flattenDocSymbols(syms []DocumentSymbol, out []ToolSymbol) []ToolSymbol {
	for _, s := range syms {
		out = append(out, ToolSymbol{
			Name:      s.Name,
			Kind:      s.Kind.String(),
			Detail:    s.Detail,
			StartLine: int(s.SelectionRange.Start.Line) + 1,
			StartCol:  int(s.SelectionRange.Start.Character) + 1,
			EndLine:   int(s.SelectionRange.End.Line) + 1,
			EndCol:    int(s.SelectionRange.End.Character) + 1,
		})
		if len(s.Children) > 0 {
			out = flattenDocSymbols(s.Children, out)
		}
	}
	return out
}

func symInfosToTool(syms []SymbolInformation) []ToolSymbol {
	out := make([]ToolSymbol, len(syms))
	for i, s := range syms {
		out[i] = ToolSymbol{
			Name:      s.Name,
			Kind:      s.Kind.String(),
			StartLine: int(s.Location.Range.Start.Line) + 1,
			StartCol:  int(s.Location.Range.Start.Character) + 1,
			EndLine:   int(s.Location.Range.End.Line) + 1,
			EndCol:    int(s.Location.Range.End.Character) + 1,
		}
	}
	return out
}

func langIDFromExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".go":
		return "go"
	case ".ts":
		return "typescript"
	case ".tsx":
		return "typescriptreact"
	case ".js":
		return "javascript"
	case ".jsx":
		return "javascriptreact"
	case ".py":
		return "python"
	case ".rs":
		return "rust"
	case ".java":
		return "java"
	case ".c", ".h":
		return "c"
	case ".cpp", ".cc", ".cxx", ".hpp", ".hxx":
		return "cpp"
	case ".cs":
		return "csharp"
	case ".rb", ".rake", ".gemspec":
		return "ruby"
	case ".php":
		return "php"
	case ".kt", ".kts":
		return "kotlin"
	case ".lua":
		return "lua"
	case ".yaml", ".yml":
		return "yaml"
	case ".sh", ".bash":
		return "shellscript"
	default:
		return "plaintext"
	}
}
