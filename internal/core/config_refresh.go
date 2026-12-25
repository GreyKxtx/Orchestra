package core

import (
	"context"
	"os"
	"strings"
	"time"
)

// noteConfigMTime records the on-disk mtime of .orchestra.yml after this
// process loaded or saved it, so RefreshConfigIfChanged can tell our own
// writes apart from external ones (TUI in a terminal, CLI, manual edits).
func (c *Core) noteConfigMTime() {
	if c == nil {
		return
	}
	path := c.configFilePath()
	if strings.TrimSpace(path) == "" {
		return
	}
	if st, err := os.Stat(path); err == nil {
		c.setConfigMTime(st.ModTime())
	}
}

func (c *Core) setConfigMTime(at time.Time) {
	c.cfgMu.Lock()
	c.cfgMTime = at
	c.cfgMu.Unlock()
}

func (c *Core) knownConfigMTime() time.Time {
	c.cfgMu.RLock()
	defer c.cfgMu.RUnlock()
	return c.cfgMTime
}

// RefreshConfigIfChanged reloads .orchestra.yml when another client modified
// it while this core process is running. Every frontend of the same project
// (VS Code extension, TUI, CLI) then works against one shared config instead
// of clobbering each other's changes with stale in-memory copies.
//
// Called from the RPC handler before dispatch. It is an edit like one made
// here, with the file as what was changed: the turns that run keep the config
// they started with, the next one has the new, and what the tools have once for
// all turns waits for the running ones (flushIndexRuntime). A chat that runs for
// an hour used to hold the file back from every chat beside it, a variable taken
// out of exec.env_passthrough included. Skipped while something holds runMu
// exclusively or another change is being made; the next RPC looks again.
func (c *Core) RefreshConfigIfChanged() {
	if c == nil || c.pinned().cfg == nil {
		return
	}
	path := c.configFilePath()
	if strings.TrimSpace(path) == "" {
		return
	}
	st, err := os.Stat(path)
	if err != nil {
		return
	}
	if st.ModTime().Equal(c.knownConfigMTime()) {
		return
	}
	once, cancel := context.WithCancel(context.Background())
	cancel() // one try, no wait
	e, err := c.editConfig(once)
	if err != nil {
		return
	}
	defer e.done()
	if e.rebased {
		e.publish()
	}
	// Else the file was half-written (concurrent save) and what is in effect
	// stays; the next RPC retries because its time still differs.
}
