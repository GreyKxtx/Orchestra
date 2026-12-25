package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/llm"
)

type refreshStubLLM struct{}

func (refreshStubLLM) Complete(context.Context, llm.CompleteRequest) (*llm.CompleteResponse, error) {
	return &llm.CompleteResponse{}, nil
}

func (refreshStubLLM) Plan(context.Context, string) (string, error) {
	return "{}", nil
}

// TestRefreshConfigIfChanged verifies the shared-config invariant: an external
// edit to .orchestra.yml (e.g. the TUI in a terminal) is picked up by a
// long-running core process before the next RPC is dispatched.
func TestRefreshConfigIfChanged(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, ".orchestra.yml")

	cfg := config.DefaultConfig(root)
	cfg.LLM.APIBase = "http://127.0.0.1:9/v1"
	cfg.LLM.APIKey = "k"
	cfg.LLM.Model = "old-model"
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}

	c, err := New(root, Options{LLMClient: refreshStubLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if c.cfg.LLM.Model != "old-model" {
		t.Fatalf("initial model = %q", c.cfg.LLM.Model)
	}

	// External edit (simulates TUI writing the same file).
	ext, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	ext.LLM.Model = "new-model"
	if err := config.Save(cfgPath, ext); err != nil {
		t.Fatal(err)
	}
	// Force a distinct mtime even on coarse-granularity filesystems.
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(cfgPath, future, future); err != nil {
		t.Fatal(err)
	}

	c.RefreshConfigIfChanged()

	if c.cfg.LLM.Model != "new-model" {
		t.Fatalf("model after refresh = %q, want new-model", c.cfg.LLM.Model)
	}
}

// TestRefreshConfigNoChange ensures an untouched file does not trigger a reload
// (the in-memory pointer must stay identical).
func TestRefreshConfigNoChange(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, ".orchestra.yml")
	cfg := config.DefaultConfig(root)
	cfg.LLM.APIBase = "http://127.0.0.1:9/v1"
	cfg.LLM.Model = "m"
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	c, err := New(root, Options{LLMClient: refreshStubLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	before := c.cfg
	c.RefreshConfigIfChanged()
	if c.cfg != before {
		t.Fatal("config reloaded without an external change")
	}
}

// TestRefreshSkippedDuringTurn: a running agent turn (runMu held) must not be
// raced by a config hot-swap; refresh is silently skipped.
func TestRefreshSkippedDuringTurn(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, ".orchestra.yml")
	cfg := config.DefaultConfig(root)
	cfg.LLM.APIBase = "http://127.0.0.1:9/v1"
	cfg.LLM.Model = "old-model"
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	c, err := New(root, Options{LLMClient: refreshStubLLM{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })

	ext, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	ext.LLM.Model = "new-model"
	if err := config.Save(cfgPath, ext); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(cfgPath, future, future); err != nil {
		t.Fatal(err)
	}

	c.runMu.Lock()
	c.RefreshConfigIfChanged()
	c.runMu.Unlock()
	if c.cfg.LLM.Model != "old-model" {
		t.Fatal("config must not be swapped while a turn holds runMu")
	}

	// After the turn releases runMu the next RPC picks the change up.
	c.RefreshConfigIfChanged()
	if c.cfg.LLM.Model != "new-model" {
		t.Fatalf("model after unlock = %q, want new-model", c.cfg.LLM.Model)
	}
}

// A project's settings are three files; a change in any of them is met by the
// next request, one made while this core saves its own among them.
func TestRefreshConfig_EveryFileOfTheSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for name, file := range map[string]func(root string) string{
		"the project's overlay": func(root string) string { return filepath.Join(root, ".orchestra.local.yml") },
		"the user's settings":   func(string) string { return config.GlobalConfigPath() },
	} {
		for _, saves := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, own save %v", name, saves), func(t *testing.T) {
				r := newPendingRig(t, nil)
				path := file(r.root)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Remove(path) })
				var e *configEdit
				if saves {
					var err error
					if e, err = r.c.editConfig(context.Background()); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(path, []byte("backlog:\n  dir: work\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if saves {
					e.cfg.Backlog.Prefix = "ABC"
					if _, err := e.commit(true); err != nil {
						t.Fatal(err)
					}
					e.done()
				}
				r.c.RefreshConfigIfChanged()
				if got := r.c.pinned().cfg; got.Backlog.Dir != "work" || saves && got.Backlog.Prefix != "ABC" {
					t.Errorf("%+v", got.Backlog)
				}
				before := r.c.pinned().cfg
				r.c.RefreshConfigIfChanged()
				if r.c.pinned().cfg != before {
					t.Error("loaded again though nothing changed")
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				r.c.RefreshConfigIfChanged()
				if got := r.c.pinned().cfg.Backlog.Dir; got != "" {
					t.Error("the file is gone and its setting is not")
				}
			})
		}
	}
}
