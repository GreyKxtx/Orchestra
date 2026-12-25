package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/protocol"
)

// A chat that runs for an hour does not keep what somebody wrote into the
// config meanwhile from the chats started after it: a variable taken out of the
// list reaches none of their commands. The running one keeps what it started
// with.
func TestOutsideConfig_ReachesTheNextTurnWhileAnotherRuns(t *testing.T) {
	t.Run("another program of ours", func(t *testing.T) {
		outsideConfigReaches(t, func(path string) {
			editOutside(t, path, func(cfg *config.ProjectConfig) { cfg.Exec.EnvPassthrough = nil })
		})
	})
	// By hand it is not what was trusted any more, which lets no variable
	// through either.
	t.Run("an editor", func(t *testing.T) {
		outsideConfigReaches(t, func(path string) {
			text, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			changed := strings.Replace(string(text), passedName, "SOME_OTHER_NAME", 1)
			if changed == string(text) {
				t.Fatal("setup: the variable is not in the file")
			}
			if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
				t.Fatal(err)
			}
			later := time.Now().Add(2 * time.Second)
			if err := os.Chtimes(path, later, later); err != nil {
				t.Fatal(err)
			}
		})
	})
}

func outsideConfigReaches(t *testing.T, edit func(path string)) {
	t.Helper()
	isolateHome(t)
	t.Setenv("ORCHESTRA_PASSED_HELPER", "1")
	t.Setenv(passedName, "secret")
	root := accessProject(t, func(cfg *config.ProjectConfig) { cfg.Exec.EnvPassthrough = []string{passedName} })
	path := filepath.Join(root, ".orchestra.yml")
	if _, err := config.TrustWorkspace(path); err != nil {
		t.Fatal(err)
	}
	model := newOverlapLLM()
	c, err := New(root, Options{LLMClient: model})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	h := NewRPCHandler(c)
	call := func(method string, params any) error {
		data, _ := json.Marshal(params)
		_, err := h.Handle(context.Background(), method, data)
		return err
	}
	id, err := fsutil.ComputeProjectID(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := call("initialize", InitializeParams{ProjectRoot: root, ProjectID: id, ProtocolVersion: protocol.ProtocolVersion,
		OpsVersion: protocol.OpsVersion, ToolsVersion: protocol.ToolsVersion}); err != nil {
		t.Fatal(err)
	}
	turn := func(words string) chan error {
		start, err := c.SessionStart(SessionStartParams{})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			done <- call("session.message", SessionMessageParams{SessionID: start.SessionID, Content: words, Mode: "build", Access: "full"})
		}()
		return done
	}
	end := func(done chan error) {
		t.Helper()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}

	a := turn("WORK-A")
	model.wait(t, "WORK-A1")
	edit(path)
	end(turn("WORK-C"))
	model.check(t, "WORK-C", false)
	close(model.open["WORK-A1"])
	end(a)
	model.check(t, "WORK-A", true)
}

// What a turn cannot do without a pause waits for the turns as it does after a
// change made here, and a file nobody can read changes nothing.
func TestOutsideConfig_WhatWaitsAndWhatIsNotRead(t *testing.T) {
	isolateHome(t)
	c, _ := setupInitializedCore(t, t.TempDir(), &fixedLLM{})
	path := c.configFilePath()
	release, err := c.shareRun(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	editOutside(t, path, func(cfg *config.ProjectConfig) {
		cfg.Exec.TimeoutS = 77
		cfg.LSP.InitializeTimeoutMS = 1234
	})
	c.RefreshConfigIfChanged()
	if got := c.tools.Settings(); got.ExecTimeout != 77*time.Second || got.LSP.InitializeTimeoutMS == 1234 || !c.runnerStale() {
		t.Errorf("beside a turn: %v, %d, waits %v", got.ExecTimeout, got.LSP.InitializeTimeoutMS, c.runnerStale())
	}
	was := c.pinned().cfg
	if err := os.WriteFile(path, []byte("llm: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, time.Now(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	c.RefreshConfigIfChanged()
	if c.pinned().cfg != was {
		t.Error("a file that does not parse is taken")
	}
	release()
	c.flushIndexRuntime()
	if got := c.tools.Settings().LSP.InitializeTimeoutMS; got != 1234 {
		t.Errorf("after the turn: %d", got)
	}
}
