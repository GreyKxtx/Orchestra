package core

import (
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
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

// trustChanged reports whether another program has trusted the workspace, or
// taken the trust back, since the config was loaded (orchestra trust in a
// terminal): what a chat is refused for want of trust goes by the config, and
// workspace.trust_status by the store.
func (c *Core) trustChanged(path string) bool {
	at := config.TrustStoreTime()
	c.cfgMu.RLock()
	known, trusted := c.trustMTime, c.root.cfg.Trust().Trusted
	c.cfgMu.RUnlock()
	if at.Equal(known) {
		return false
	}
	st, err := config.WorkspaceTrustStatus(path)
	if err != nil {
		return false
	}
	if st.Trusted != trusted {
		return true
	}
	c.cfgMu.Lock() // the store is every project's, and this one's is as it was
	c.trustMTime = at
	c.cfgMu.Unlock()
	return false
}

// RefreshConfigIfChanged reloads .orchestra.yml when another client modified
// it while this core process is running. Every frontend of the same project
// (VS Code extension, TUI, CLI) then works against one shared config instead
// of clobbering each other's changes with stale in-memory copies. It reloads it
// too when the workspace's trust has changed (trustChanged).
//
// Called from the RPC handler before dispatch. Skipped while an agent turn
// holds runMu: hot-swapping config mid-turn would race the running agent.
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
	if st.ModTime().Equal(c.knownConfigMTime()) && !c.trustChanged(path) {
		return
	}
	if !c.runMu.TryLock() {
		return // agent turn in flight; retried on the next RPC
	}
	defer c.runMu.Unlock()

	trustedAt := config.TrustStoreTime()
	fresh, err := config.Load(path)
	if err != nil {
		// Half-written file (concurrent save) — keep the current config;
		// the next RPC retries because mtime still differs.
		return
	}
	oldLLM := c.cfg.LLM
	c.cfgMu.Lock()
	c.cfg = fresh
	c.cfgMTime, c.trustMTime = st.ModTime(), trustedAt
	c.cfgMu.Unlock()

	// Rebuild the LLM client when the active model/provider changed on disk.
	// Through BuildClient, so the rebuilt client keeps the standby and the
	// router: rebuilding it bare is how saving any setting used to switch
	// llm.fallback_provider off for the rest of the process.
	if !c.llmClientInjected && !reflect.DeepEqual(oldLLM, fresh.LLM) {
		c.setClient(llm.BuildClient(fresh.LLM, fresh.LLMRegistry(), c.newLLMLogger()))
	}
	c.publishSamplingTarget()
	// Push refreshed exclude dirs + embed credentials into the tools runner.
	c.applyEmbedRuntime()
}
