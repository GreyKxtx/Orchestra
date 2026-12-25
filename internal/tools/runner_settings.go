package tools

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"time"

	"github.com/orchestra/orchestra/internal/browser"
	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/lsp"
)

// RunnerSettings are the runner's settings a person may change while it lives.
// What it holds is not written to once it is given to a runner.
type RunnerSettings struct {
	ExecTimeout        time.Duration
	ExecOutputLimit    int // bytes, combined stdout+stderr
	ExecEnvPassthrough []string
	ShadowExec         bool
	WebFetchTimeout    time.Duration
	WebMaxContentBytes int
	WebSearch          config.WebSearchConfig
	LSP                config.LSPConfig
	Browser            config.BrowserConfig
	ArchLayers         []string
}

// Options are the options of a new runner with these settings; the caller adds
// what does not change.
func (s RunnerSettings) Options() RunnerOptions {
	return RunnerOptions{
		ExecTimeout:        s.ExecTimeout,
		ExecOutputLimit:    s.ExecOutputLimit,
		ExecEnvPassthrough: s.ExecEnvPassthrough,
		ShadowExec:         s.ShadowExec,
		WebFetchTimeout:    s.WebFetchTimeout,
		WebMaxContentBytes: s.WebMaxContentBytes,
		WebSearch:          s.WebSearch,
		LSP:                s.LSP,
		Browser:            s.Browser,
		ArchLayers:         s.ArchLayers,
	}
}

func (o RunnerOptions) settings() RunnerSettings {
	return RunnerSettings{
		ExecTimeout:        o.ExecTimeout,
		ExecOutputLimit:    o.ExecOutputLimit,
		ExecEnvPassthrough: o.ExecEnvPassthrough,
		ShadowExec:         o.ShadowExec,
		WebFetchTimeout:    o.WebFetchTimeout,
		WebMaxContentBytes: o.WebMaxContentBytes,
		WebSearch:          o.WebSearch,
		LSP:                o.LSP,
		Browser:            o.Browser,
		ArchLayers:         o.ArchLayers,
	}
}

// withDefaults puts the runner's own values where none is given.
func (s RunnerSettings) withDefaults() RunnerSettings {
	if s.ExecTimeout <= 0 {
		s.ExecTimeout = 30 * time.Second
	}
	if s.ExecOutputLimit <= 0 {
		s.ExecOutputLimit = 100 * 1024
	}
	if s.WebFetchTimeout <= 0 {
		s.WebFetchTimeout = 30 * time.Second
	}
	if s.WebMaxContentBytes <= 0 {
		s.WebMaxContentBytes = 512 * 1024
	}
	return s
}

// sameBrowser: the same browser will do. Whether scripts may run in it is asked
// before each call and is none of its own settings.
func sameBrowser(a, b config.BrowserConfig) bool {
	a.AllowEval = b.AllowEval
	return a == b
}

// Settings are the ones in effect for a call without a turn; a turn has its own
// (Turn.Settings).
func (r *Runner) Settings() RunnerSettings {
	if r == nil {
		return RunnerSettings{}
	}
	if s := r.liveSettings.Load(); s != nil {
		return *s
	}
	return RunnerSettings{}.withDefaults()
}

// startSettings is Reconfigure for a runner that is being made.
func (r *Runner) startSettings(opts RunnerOptions) {
	s := opts.settings().withDefaults()
	r.lspManager, r.lspAutoInstall = r.newLanguageServers(s.LSP, true)
	if opts.AllowBrowser {
		r.browserCommand = opts.BrowserCommand
		r.browserClient = r.newBrowser(s.Browser)
	}
	r.liveSettings.Store(&s)
}

// Adopt puts in effect what running turns do not mind, since they have their
// own: everything but the language servers and the browser, which are there once
// for all. It reports whether those differ and wait for Reconfigure.
func (r *Runner) Adopt(s RunnerSettings) (waits bool) {
	if r == nil {
		return false
	}
	s = s.withDefaults()
	r.partsMu.Lock()
	defer r.partsMu.Unlock()
	was := r.Settings()
	waits = !reflect.DeepEqual(was.LSP, s.LSP)
	s.LSP = was.LSP
	if r.browserClient != nil && !sameBrowser(was.Browser, s.Browser) {
		waits = true
		was.Browser.AllowEval = s.Browser.AllowEval
		s.Browser = was.Browser
	}
	r.liveSettings.Store(&s)
	return waits
}

// Reconfigure puts all settings in effect. It is called while no turn runs: a
// language server or a browser in use would be closed under it. Only
// what differs is replaced: the old language servers and the old browser are
// closed, and the new ones start when they are first needed, or beside whatever
// comes next (lsp.lazy_start off): a start can take half a minute, and the
// caller keeps new turns off.
func (r *Runner) Reconfigure(s RunnerSettings) {
	if r == nil {
		return
	}
	s = s.withDefaults()
	was := r.Settings()
	newServers, newBrowser := !reflect.DeepEqual(was.LSP, s.LSP), !sameBrowser(was.Browser, s.Browser)

	// Made outside the lock: core.health asks for the status meanwhile.
	var servers *lsp.Manager
	autoInstall := ""
	if newServers {
		servers, autoInstall = r.newLanguageServers(s.LSP, false)
	}

	r.partsMu.Lock()
	if r.partsClosed {
		r.partsMu.Unlock()
		servers.Close()
		return
	}
	oldServers, oldBrowser := r.lspManager, r.browserClient
	if newServers {
		r.lspManager, r.lspAutoInstall = servers, autoInstall
		// Closing the manager ends a start under way.
		r.starting.Go(func() { servers.WarmupStart(context.Background()) })
	}
	// A run without a browser has none, whatever the settings say of it.
	newBrowser = newBrowser && oldBrowser != nil
	if newBrowser {
		r.browserClient = r.newBrowser(s.Browser)
	}
	r.liveSettings.Store(&s)
	r.partsMu.Unlock()

	if newServers {
		oldServers.Close()
	}
	if newBrowser {
		_ = oldBrowser.Close()
	}
}

// newLanguageServers gives the manager for the configured servers and the ones
// the workspace's languages call for, nil when there are none, and what to do
// about one that is not installed. With wait the
// ones that are to start at once have started.
func (r *Runner) newLanguageServers(c config.LSPConfig, wait bool) (*lsp.Manager, string) {
	merged := mergeLSPConfig(r.workspaceRoot, c)
	if len(merged.Servers) == 0 {
		return nil, merged.EffectiveAutoInstall()
	}
	var m *lsp.Manager
	var errs []error
	if wait {
		m, errs = lsp.NewManager(r.workspaceRoot, merged)
	} else {
		m = lsp.RegisterServers(r.workspaceRoot, merged)
	}
	for _, err := range errs {
		fmt.Fprintf(os.Stderr, "orchestra: lsp startup warning: %v\n", err)
	}
	m.SetContentProvider(r)
	return m, merged.EffectiveAutoInstall()
}

func (r *Runner) newBrowser(c config.BrowserConfig) *browser.Client {
	return browser.New(browser.Config{
		Headless:       c.Headless,
		TimeoutMS:      c.TimeoutMS,
		ViewportWidth:  c.ViewportWidth,
		ViewportHeight: c.ViewportHeight,
		WorkDir:        r.workspaceRoot,
		CmdOverride:    r.browserCommand,
	})
}

// languageServers is the manager of now, nil when there is none; a nil one can
// be asked whether it is empty and closed. Whoever makes several calls keeps
// the one they got: after a change it is closed and answers no more.
func (r *Runner) languageServers() *lsp.Manager {
	if r == nil {
		return nil
	}
	r.partsMu.RLock()
	defer r.partsMu.RUnlock()
	return r.lspManager
}

// autoInstallPolicy is what to do about a language server that is missing.
func (r *Runner) autoInstallPolicy() string {
	r.partsMu.RLock()
	defer r.partsMu.RUnlock()
	return r.lspAutoInstall
}

// browserTools is the browser of now, nil when the run has none.
func (r *Runner) browserTools() *browser.Client {
	if r == nil {
		return nil
	}
	r.partsMu.RLock()
	defer r.partsMu.RUnlock()
	return r.browserClient
}

// closeParts closes the servers and the browser for good. The manager stays,
// closed: background warmups may still hold it.
func (r *Runner) closeParts() {
	r.partsMu.Lock()
	r.partsClosed = true
	servers, old := r.lspManager, r.browserClient
	r.browserClient = nil
	r.partsMu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	servers.Close()
	r.starting.Wait()
}
