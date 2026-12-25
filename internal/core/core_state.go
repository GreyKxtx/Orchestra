package core

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/mcp"
	"github.com/orchestra/orchestra/internal/projectcheck"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol"
)

// coreState is what every view of a core shares: its locks and what changes
// while it runs. A Core value itself is a view — the config and the client it
// was given, and pointers — so that a turn can hold the pair it started with
// (Core.pinned) while the settings move on.
type coreState struct {
	// root is the core New made. Its cfg and llmClient are the published
	// ones; everybody else reads a pinned copy.
	root *Core

	// longCalls counts the calls under way that live on their connection's
	// context (see Busy).
	longCalls atomic.Int32

	initMu      sync.Mutex
	initialized bool
	initParams  *InitializeParams
	// protocolVersion is the one initialize negotiated: the newest both
	// sides speak.
	protocolVersion int

	// cfgMu guards root.cfg, root.llmClient and cfgMTime, for the moment it
	// takes to read or replace them: never across file I/O, a network call or
	// an MCP server's start. The config behind the pointer is immutable once
	// published — a change is made to a clone (configEdit) — so a reader needs
	// the lock only to pick the pointer up.
	cfgMu    sync.RWMutex
	cfgMTime time.Time
	// cfgWriter is held (one token) by whoever changes the config, from the
	// clone to the publish: two changes made at once both survive. A channel,
	// not a mutex, because the wait has to heed the caller's context — a
	// writer asks the model server for its limits while it holds it.
	cfgWriter chan struct{}

	// runMu is held shared by every turn (session.message, agent.run,
	// workflow.run, skill.invoke, an apply) and by a settings change, and
	// exclusively by what replaces things a turn is using: the MCP servers,
	// the workspace trust, a config reloaded from disk. Turns of different
	// sessions run at once — each stages into a tools.Turn of its own, so
	// there is no shared flag or overlay left to serialise on (ARCH-5); a
	// session's own turns are serialised by the session.
	//
	// Nobody queues on it: a waiting Lock holds back every later RLock, so
	// one settings change in one chat used to freeze all the others until
	// the slowest turn ended. The exclusive side only tries (exclusively),
	// the shared side waits with its context (shareRun).
	runMu sync.RWMutex
	// turns counts the turns in flight, for the refusal to say so.
	turns atomic.Int32
	// indexStale says the exclude dirs or the embedding settings changed
	// while turns were reading the runner's; flushIndexRuntime hands them
	// over when none is.
	indexStale atomic.Bool

	// warm tracks the background LSP warmups: Close cancels them and waits,
	// so none is still reading the runner — or os.Stderr — after it.
	warm      warmups
	closeOnce sync.Once
	closeErr  error

	// housekeeping runs at most every housekeepEvery, on session.start.
	houseMu   sync.Mutex
	lastHouse time.Time

	// mcpMu guards the MCP manager and what kept a server from starting:
	// mcp.list reads them while a restart is under way.
	mcpMu        sync.RWMutex
	mcpManager   *mcp.Manager
	mcpStartErrs map[string]string // last ReplaceMCP/New failures by server name

	// sampling is the (client, model) an MCP server samples with: a published
	// snapshot, read by an MCP goroutine outside every lock above. Writers
	// call publishSamplingTarget.
	sampling samplingTarget

	// What the LLM server reported as the model's context window, found in
	// the background after New — see model_limits.go. limitsMu guards it;
	// the writer is the discovery goroutine, the reader the RPC pre-dispatch
	// hook, which applies it to the config.
	limitsMu         sync.Mutex
	discoveredLimits *llm.ModelLimits
	limitsCancel     context.CancelFunc
}

func newCoreState() *coreState {
	return &coreState{cfgWriter: make(chan struct{}, 1), mcpStartErrs: map[string]string{}}
}

// mcpServers is the running MCP manager, nil when there is none.
func (c *Core) mcpServers() *mcp.Manager {
	if c == nil || c.coreState == nil {
		return nil
	}
	c.mcpMu.RLock()
	defer c.mcpMu.RUnlock()
	return c.mcpManager
}

// pinned is the core with the config and the client published right now, for
// as long as the caller keeps it: a change made meanwhile is published beside
// it. A turn pins once and runs on that pair to its end; an RPC that reads
// settings pins so that it reads one state of them.
func (c *Core) pinned() *Core {
	if c == nil || c.coreState == nil || c.root == nil {
		return c
	}
	c.cfgMu.RLock()
	defer c.cfgMu.RUnlock()
	view := *c.root
	return &view
}

// setClient replaces the published client.
func (c *Core) setClient(client llm.Client) {
	c.cfgMu.Lock()
	defer c.cfgMu.Unlock()
	c.root.llmClient = client
}

const (
	// lockPoll is how often a wait for runMu looks again. sync.RWMutex has no
	// wait that heeds a context, and the waits are rare: something exclusive
	// has to be under way.
	lockPoll = 5 * time.Millisecond
	// exclusiveWait is how long a change of the shared state waits for what
	// is not a turn — a tool.call, another settings change.
	exclusiveWait = 5 * time.Second
)

// lockWithin tries lock until it succeeds or ctx ends.
func lockWithin(ctx context.Context, try func() bool) error {
	if try() {
		return nil
	}
	tick := time.NewTicker(lockPoll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
			if try() {
				return nil
			}
		}
	}
}

// shareRun takes runMu shared; release undoes it.
func (c *Core) shareRun(ctx context.Context) (release func(), err error) {
	if err := lockWithin(ctx, c.runMu.TryRLock); err != nil {
		return nil, err
	}
	return c.runMu.RUnlock, nil
}

// enterTurn takes runMu shared for a turn and counts it.
func (c *Core) enterTurn(ctx context.Context) (leave func(), err error) {
	c.flushIndexRuntime()
	release, err := c.shareRun(ctx)
	if err != nil {
		return nil, err
	}
	c.turns.Add(1)
	return func() {
		c.turns.Add(-1)
		release()
	}, nil
}

// exclusively takes runMu for a change of what running turns use. It never
// waits for a turn: the caller is told one is running.
func (c *Core) exclusively(ctx context.Context, what string) (release func(), err error) {
	ctx, cancel := context.WithTimeout(ctx, exclusiveWait)
	defer cancel()
	turn := false
	err = lockWithin(ctx, func() bool {
		if turn = c.turns.Load() > 0; turn {
			return true
		}
		return c.runMu.TryLock()
	})
	switch {
	case turn:
		return nil, protocol.NewError(protocol.ExecFailed, "a turn is running; "+what+" after it ends", nil)
	case err != nil:
		return nil, protocol.NewError(protocol.ExecFailed, "the core is busy; "+what+" in a moment", nil)
	}
	return c.runMu.Unlock, nil
}

// configEdit is one change to the settings: a clone to write into, published
// when it is ready. The turns in flight keep the config they started with and
// the next one has the new.
type configEdit struct {
	c *Core
	// cfg is the clone; client, when the change needs another one, is what
	// publish puts beside it.
	cfg *config.ProjectConfig
	// base is what cfg is a copy of.
	base   *config.ProjectConfig
	client llm.Client
	// rebased: the clone is of a config another program wrote while turns kept
	// RefreshConfigIfChanged from taking it. reread is that file's time, until
	// a save of our own replaces it.
	rebased bool
	reread  time.Time
	was     *Core
	close   func()
}

// editConfig begins a change; done ends it, published or not.
func (c *Core) editConfig(ctx context.Context) (e *configEdit, err error) {
	if err := lockWithin(ctx, func() bool {
		select {
		case c.cfgWriter <- struct{}{}:
			return true
		default:
			return false
		}
	}); err != nil {
		return nil, err
	}
	// Shared: turns go on, a reload or a trust change waits its turn.
	release, err := c.shareRun(ctx)
	if err != nil {
		<-c.cfgWriter
		return nil, err
	}
	if e, err = c.newConfigEdit(); err != nil {
		release()
		<-c.cfgWriter
		return nil, err
	}
	e.close = func() {
		release()
		<-c.cfgWriter
		c.flushIndexRuntime()
	}
	return e, nil
}

// newConfigEdit is a change on the clone alone; the caller holds what keeps
// the other writers out — editConfig, or runMu exclusively.
func (c *Core) newConfigEdit() (*configEdit, error) {
	was := c.pinned()
	e := &configEdit{c: c, was: was, close: func() {}}
	base := was.cfg
	// What another program wrote since is taken up with the change. A running
	// turn is what keeps the reload from having happened already, or a mistake
	// in the file: then the change begins from what is in effect, and the save
	// writes the change alone.
	if st, serr := os.Stat(c.configFilePath()); serr == nil && !st.ModTime().Equal(c.knownConfigMTime()) {
		if fresh, lerr := config.Load(c.configFilePath()); lerr == nil {
			base, e.rebased, e.reread = fresh, true, st.ModTime()
		}
	}
	next, err := base.Edit(c.configFilePath())
	if err != nil {
		return nil, err
	}
	e.base, e.cfg = base, next
	return e, nil
}

func (e *configEdit) done() { e.close() }

// save writes what the change made to .orchestra.yml. Before publish: it records on the
// clone where each key went, and a published config is not written to.
func (e *configEdit) save() (bool, error) {
	path := e.c.configFilePath()
	if strings.TrimSpace(path) == "" {
		return false, nil
	}
	if err := saveConfigKeysOut(path, e.cfg); err != nil {
		return false, err
	}
	// A file with something in it the core has not read stays to be reloaded.
	if at, ok := e.cfg.SavedAt(); ok {
		e.c.setConfigMTime(at)
	}
	e.reread = time.Time{}
	return true, nil
}

// check refuses a change that brings a fault: one the config file could not be
// read back with, when the change is to be kept, or a value that is wrong in
// itself. A fault that was there before the change is no reason.
func (e *configEdit) check(persist bool) error {
	path := e.c.configFilePath()
	if persist && strings.TrimSpace(path) != "" {
		if err := config.CheckSave(path, e.cfg); err != nil {
			if strings.HasPrefix(err.Error(), "config not saved") {
				return err
			}
			return fmt.Errorf("not saved: %w", err)
		}
	}
	// Asked of the change itself too: an older fault in the files is met first
	// and would hide a new one.
	if err := config.NewFault(e.base, e.cfg); err != nil {
		return fmt.Errorf("not taken, the config would not be valid: %w", err)
	}
	return nil
}

// commit saves the clone, when the caller wants it kept, and publishes it. A
// change that check refuses is neither. A save that failed is reported with
// the change in effect: in a folder that cannot be written the model can still
// be switched for as long as the core runs.
func (e *configEdit) commit(persist bool) (persisted bool, err error) {
	if err := e.check(persist); err != nil {
		return false, err
	}
	if persist {
		persisted, err = e.save()
	}
	if err != nil && !strings.EqualFold(strings.TrimSpace(e.was.cfg.LLM.Provider), strings.TrimSpace(e.cfg.LLM.Provider)) {
		// Another provider that the files do not name would be gone with the
		// next start, and its key with it.
		return false, err
	}
	if !persisted {
		e.cfg.NotSaved(err != nil)
	}
	e.publish()
	return persisted, err
}

// saveOrDrop is commit for a list the user edits: one that could not be saved
// is not in effect either, so the panel's error and its list agree.
func (e *configEdit) saveOrDrop(persist bool) (persisted bool, err error) {
	if err := e.check(persist); err != nil {
		return false, err
	}
	if persist {
		if persisted, err = e.save(); err != nil {
			return false, err
		}
	}
	if !persisted {
		e.cfg.NotSaved(false)
	}
	e.publish()
	return persisted, nil
}

// publish makes the clone the core's config.
func (e *configEdit) publish() {
	c := e.c
	// Nothing reloads the file after this, so the model it names is taken here.
	if e.client == nil && !c.llmClientInjected && e.rebased && !reflect.DeepEqual(e.was.cfg.LLM, e.cfg.LLM) {
		e.client = llm.BuildClient(e.cfg.LLM, e.cfg.LLMRegistry(), c.newLLMLogger())
	}
	c.putConfig(e.cfg, func() {
		if e.client != nil {
			c.root.llmClient = e.client
		}
		if !e.reread.IsZero() {
			c.cfgMTime = e.reread
		}
	})
	c.publishSamplingTarget()
	if !reflect.DeepEqual(e.was.cfg.ExcludeDirs, e.cfg.ExcludeDirs) || !reflect.DeepEqual(e.was.cfg.ResolvedEmbed(), e.cfg.ResolvedEmbed()) {
		c.indexStale.Store(true)
	}
}

// putConfig publishes cfg, and with it its rules about the project's structure:
// a turn that runs keeps its other settings, but is judged by these from its
// next call on. Every change of the published config goes through here. beside,
// if given, is what has to change in the same moment; it runs under cfgMu.
//
// The caller keeps other writers out. The rules are made before cfgMu is taken,
// which is held across no file I/O; handing them over takes no lock.
func (c *Core) putConfig(cfg *config.ProjectConfig, beside func()) {
	rules := architectureOf(c.workspaceRoot, cfg)
	c.cfgMu.Lock()
	defer c.cfgMu.Unlock()
	c.root.cfg = cfg
	c.tools.SetArchitecture(rules)
	if beside != nil {
		beside()
	}
}

// architectureOf are the rules cfg brings. What could not be read is said and
// stops nothing: the settings' own rules hold.
func architectureOf(root string, cfg *config.ProjectConfig) arch.Rules {
	rules, err := projectcheck.RulesFor(root, cfg.Architecture)
	if err != nil {
		fmt.Fprintf(os.Stderr, "orchestra: the rules of the project's structure: %v\n", err)
	}
	return rules
}

// flushIndexRuntime hands the published exclude dirs and embedding settings
// to the tools' runner, when they changed and nothing is reading its own. Run
// before each request and each turn, so a change made during a turn reaches
// the tools with the next one.
func (c *Core) flushIndexRuntime() {
	if c == nil || c.coreState == nil || !c.indexStale.Load() || !c.runMu.TryLock() {
		return
	}
	defer c.runMu.Unlock()
	c.indexStale.Store(false)
	c.pinned().applyEmbedRuntime()
}
