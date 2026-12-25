package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
)

// The hook at the end of a turn runs in the workspace while the turn is not over
// yet, and the turn says so.
func TestTurnEndHook_TheTurnSaysThatItRan(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultConfig(root)
	off := false
	cfg.LSP.Enabled = &off
	if err := config.Save(filepath.Join(root, ".orchestra.yml"), cfg); err != nil {
		t.Fatal(err)
	}
	c, err := New(root, Options{LLMClient: idleLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	started, err := c.SessionStart(SessionStartParams{})
	if err != nil {
		t.Fatal(err)
	}
	sess, err := c.sessions.Get(started.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	turn := sess.Turn(c.tools)
	// Set on the published config: a project's hooks need a trusted workspace.
	t.Setenv("ORCH_CORE_HOOK_MODE", "slow")
	edit, err := c.newConfigEdit()
	if err != nil {
		t.Fatal(err)
	}
	edit.cfg.Hooks = config.HooksConfig{Enabled: true, TimeoutMS: 20000,
		TurnEnd: config.HookList{{Command: []string{os.Args[0], "-test.run=TestCoreHookHelperProcess"}}}}
	edit.publish()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = c.SessionMessage(t.Context(), SessionMessageParams{SessionID: started.SessionID, Content: "x"})
	}()
	said := false
	for running := true; running && !said; {
		select {
		case <-done:
			running = false
		case <-time.After(5 * time.Millisecond):
			said = turn.Changes().CommandsOnDisk
		}
	}
	<-done
	if !said {
		t.Error("the hook ran in the turn, and the turn did not say so")
	}
}
