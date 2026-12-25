package tools

import (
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

func silentServer(started string) config.LSPConfig {
	eager := false
	c := zzServer("zz")
	c.LazyStart = &eager
	c.Servers[0].Command = []string{os.Args[0], "-test.run=TestSilentServerHelper$", "silent-server", started}
	return c
}

// Servers that start at once start beside the turns: whoever changes the
// settings holds every new turn off meanwhile.
func TestReconfigure_DoesNotWaitForServersToStart(t *testing.T) {
	s := settingsForTest()
	r := settingsRunner(t, s)
	dir := t.TempDir()
	quick := func(what string, do func()) {
		t.Helper()
		from := time.Now()
		do()
		if d := time.Since(from); d > 6*time.Second {
			t.Errorf("%s took %v", what, d)
		}
	}
	started := func(file string) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if _, err := os.Stat(file); err == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("the server was not started")
			}
		}
	}

	first, second := filepath.Join(dir, "first"), filepath.Join(dir, "second")
	s.LSP = silentServer(first)
	quick("the change", func() { r.Reconfigure(s) })
	started(first)
	// The next change closes a server in the middle of its start.
	s.LSP = silentServer(second)
	quick("the change after it", func() { r.Reconfigure(s) })
	started(second)
	quick("closing the runner", func() { _ = r.Close() })
}

// No folders to leave out means the usual ones, for a new runner and for one
// that is told later.
func TestSetIndexRuntime_NoneAreTheDefaults(t *testing.T) {
	r := settingsRunner(t, RunnerSettings{})
	atStart := r.navClient().ExcludeDirs
	if len(atStart) == 0 {
		t.Fatal("setup: a new runner leaves nothing out")
	}
	r.SetIndexRuntime([]string{}, config.EmbedConfig{})
	if got := r.navClient().ExcludeDirs; len(got) != len(atStart) {
		t.Errorf("got %q, want %q", got, atStart)
	}
	r.SetIndexRuntime([]string{"only"}, config.EmbedConfig{})
	if got := r.navClient().ExcludeDirs; len(got) != 1 || got[0] != "only" {
		t.Errorf("got %q", got)
	}
}
