package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
)

// TestSilentServerHelper is a language server that never answers: the test
// binary, which leaves a file to say that it was started.
func TestSilentServerHelper(t *testing.T) {
	args := os.Args
	if len(args) < 2 || args[len(args)-2] != "silent-server" {
		return
	}
	_ = os.WriteFile(args[len(args)-1], []byte("x"), 0o644)
	time.Sleep(time.Minute)
}

// The window asks for the state of the core every few seconds, and a server may
// take half a minute to start.
func TestCoreHealth_DoesNotWaitForAServerToStart(t *testing.T) {
	isolateHome(t)
	c, h := setupInitializedCore(t, t.TempDir(), &fixedLLM{})
	started := filepath.Join(t.TempDir(), "started")
	on, eager := true, false
	changeConfig(t, c, func(cfg *config.ProjectConfig) {
		cfg.LSP.Enabled, cfg.LSP.LazyStart = &on, &eager
		cfg.LSP.Servers = []config.LSPServerConfig{{Language: "zz", Extensions: []string{".zz"},
			Command: []string{os.Args[0], "-test.run=TestSilentServerHelper$", "silent-server", started}}}
	})
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the server was not started")
		}
	}
	from := time.Now()
	out, err := h.Handle(context.Background(), "core.health", nil)
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(from); d > 4*time.Second {
		t.Errorf("core.health took %v", d)
	}
	if got := c.Health().LSPStatus; got != "idle" {
		t.Errorf("a server that has not answered is %q in %T", got, out)
	}
}
