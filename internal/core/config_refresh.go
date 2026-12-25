package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

// configFiles is when each of the files the settings are read from was last
// changed; 0 is a file that is not there.
type configFiles struct{ project, local, user int64 }

func configFilesAt(path string) configFiles {
	changed := func(path string) int64 {
		st, err := os.Stat(path)
		if err != nil {
			return 0
		}
		return st.ModTime().UnixNano()
	}
	return configFiles{
		project: changed(path),
		local:   changed(filepath.Join(filepath.Dir(path), config.LocalOverlayName)),
		user:    changed(config.GlobalConfigPath()),
	}
}

// noteConfigFiles records how the files of the settings are after this process
// loaded them, so RefreshConfigIfChanged can tell when another program (TUI in
// a terminal, CLI, manual edits) changed one.
func (c *Core) noteConfigFiles() {
	if c == nil {
		return
	}
	path := c.configFilePath()
	if strings.TrimSpace(path) == "" {
		return
	}
	now := configFilesAt(path)
	c.cfgMu.Lock()
	c.cfgFiles = now
	c.cfgMu.Unlock()
}

func (c *Core) knownConfigFiles() configFiles {
	c.cfgMu.RLock()
	defer c.cfgMu.RUnlock()
	return c.cfgFiles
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

// RefreshConfigIfChanged reloads the settings when another client modified one
// of their files while this core process is running. Every frontend of the same project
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
	now := configFilesAt(path)
	if now.project == 0 || (now == c.knownConfigFiles() && !c.trustChanged(path)) {
		return
	}
	// Not with the rest: a turn that is running has to know where the tasks
	// are now, and its config stays what it started with.
	c.refreshRecords()
	if !c.runMu.TryLock() {
		return // agent turn in flight; retried on the next RPC
	}
	defer c.runMu.Unlock()

	trustedAt := config.TrustStoreTime()
	fresh, err := config.Load(path)
	if err != nil {
		// Half-written file (concurrent save) — keep the current config;
		// the next RPC retries because the time still differs.
		return
	}
	oldLLM := c.cfg.LLM
	c.cfgMu.Lock()
	c.cfg = fresh
	c.cfgFiles, c.trustMTime = now, trustedAt
	c.cfgMu.Unlock()

	// Rebuild the LLM client when the active model/provider changed on disk.
	// Through BuildClient, so the rebuilt client keeps the standby and the
	// router: rebuilding it bare is how saving any setting used to switch
	// llm.fallback_provider off for the rest of the process.
	if !c.llmClientInjected && !reflect.DeepEqual(oldLLM, fresh.LLM) {
		c.setClient(llm.BuildClient(fresh.LLM, fresh.LLMRegistry(), c.newLLMLogger()))
	}
	c.publishSamplingTarget()
	c.refreshRecords()
	// Push refreshed exclude dirs + embed credentials into the tools runner.
	c.applyEmbedRuntime()
}
