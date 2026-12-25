package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
)

// strangersCore is a core over a workspace nobody has trusted.
func strangersCore(t *testing.T, global, project string) (*Core, string) {
	t.Helper()
	c, path := coreOver(t, global, map[string]string{".orchestra.yml": "project_root: .\n"})
	t.Setenv("ORCHESTRA_WORKSPACE_TRUST", "enforce")
	put(t, path, project)
	c.RefreshConfigIfChanged()
	if c.pinned().cfg.Trust().Trusted {
		t.Fatal("the workspace is trusted")
	}
	return c, path
}

// ranMark is a server's command that leaves a file when it runs.
func ranMark(t *testing.T) (command []string, ran func() bool) {
	t.Helper()
	mark := filepath.Join(t.TempDir(), "ran")
	t.Setenv("ORCHESTRA_TEST_LEAVE", mark)
	return []string{os.Args[0], "-test.run=^TestLeaveAMark$"}, func() bool {
		_, err := os.Stat(mark)
		return err == nil
	}
}

func TestLeaveAMark(t *testing.T) {
	if mark := os.Getenv("ORCHESTRA_TEST_LEAVE"); mark != "" {
		_ = os.WriteFile(mark, nil, 0o600)
	}
}

const strangersHooks = "project_root: .\nhooks:\n  enabled: true\n  pre_tool: [\"echo x\"]\n"

func TestMCP_NothingIsStartedInAnUntrustedWorkspace(t *testing.T) {
	command, ran := ranMark(t)
	server := MCPServerParams{Name: "docs", Command: command}
	off := server
	off.Disabled = true
	no := false
	ctx := context.Background()
	for name, tc := range map[string]struct {
		before func(*Core) error
		do     func(*Core) error
	}{
		"added": {nil, func(c *Core) error { _, err := c.MCPUpsert(ctx, MCPUpsertParams{Server: server}); return err }},
		"added for a moment": {nil, func(c *Core) error {
			_, err := c.MCPUpsert(ctx, MCPUpsertParams{Server: server, Persist: &no})
			return err
		}},
		"tried":           {nil, func(c *Core) error { _, err := c.MCPTest(ctx, MCPTestParams{Server: &server}); return err }},
		"tried while off": {nil, func(c *Core) error { _, err := c.MCPTest(ctx, MCPTestParams{Server: &off}); return err }},
		"tried by its name": {
			func(c *Core) error {
				_, err := c.MCPUpsert(ctx, MCPUpsertParams{Server: off, Persist: &no})
				return err
			},
			func(c *Core) error { _, err := c.MCPTest(ctx, MCPTestParams{Name: "docs"}); return err }},
		"turned on": {
			func(c *Core) error {
				_, err := c.MCPUpsert(ctx, MCPUpsertParams{Server: off, Persist: &no})
				return err
			},
			func(c *Core) error { _, err := c.MCPSetDisabled(ctx, MCPSetDisabledParams{Name: "docs"}); return err }},
	} {
		t.Run(name, func(t *testing.T) {
			c, path := strangersCore(t, "", strangersHooks)
			if tc.before != nil {
				if err := tc.before(c); err != nil {
					t.Fatal(err)
				}
			}
			file, published := text(t, path), c.pinned().cfg
			err := tc.do(c)
			if err == nil || !strings.Contains(err.Error(), "orchestra trust") || !strings.Contains(err.Error(), "docs") {
				t.Errorf("err = %v", err)
			}
			if ran() {
				t.Error("the server was started")
			}
			if text(t, path) != file || c.pinned().cfg != published {
				t.Errorf("the refusal changed something:\n%s", text(t, path))
			}
			// Trust is the way out of it.
			if _, err := c.WorkspaceTrust(ctx, WorkspaceTrustParams{}); err != nil {
				t.Fatal(err)
			}
			if _, err := c.MCPTest(ctx, MCPTestParams{Server: &server}); err != nil {
				t.Errorf("trusted: %v", err)
			}
			if !ran() {
				t.Error("trusted, and not started")
			}
			_ = os.Remove(os.Getenv("ORCHESTRA_TEST_LEAVE"))
		})
	}
}

// What starts nothing stays possible: a server that is off, and the removal of
// one. The user's own servers are not the workspace's to stop.
func TestMCP_AnUntrustedWorkspaceCanSaveAServerThatIsOff(t *testing.T) {
	command, ran := ranMark(t)
	ctx := context.Background()
	c, path := strangersCore(t, "", strangersHooks)
	off := MCPServerParams{Name: "docs", Command: command, Disabled: true}
	if _, err := c.MCPUpsert(ctx, MCPUpsertParams{Server: off}); err != nil {
		t.Fatal(err)
	}
	if got := text(t, path); !strings.Contains(got, "name: docs") || !strings.Contains(got, "disabled: true") || !strings.Contains(got, "echo x") {
		t.Fatalf("got:\n%s", got)
	}
	if ran() {
		t.Error("the server was started")
	}
	if fresh, err := config.Load(path); err != nil || fresh.Trust().Trusted {
		t.Errorf("the save vouched for the workspace: %v", err)
	}
}

func TestMCP_TheUsersOwnServersGoOnInAnUntrustedWorkspace(t *testing.T) {
	command, ran := ranMark(t)
	own := "mcp:\n  servers:\n    - {name: own, command: ['" + strings.Join(command, "', '") + "']}\n    - {name: other, command: [x], disabled: true}\n"
	c, _ := strangersCore(t, own, strangersHooks)
	ctx, no := context.Background(), false
	if err := os.Remove(os.Getenv("ORCHESTRA_TEST_LEAVE")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.MCPDelete(ctx, MCPDeleteParams{Name: "other", Persist: &no}); err != nil {
		t.Fatal(err)
	}
	if !ran() {
		t.Error("the user's own server was not started again")
	}
	// Changed from here it is no longer the one the user's file starts.
	_, err := c.MCPUpsert(ctx, MCPUpsertParams{Server: MCPServerParams{Name: "own", Command: []string{"other"}}, Persist: &no})
	if err == nil || !strings.Contains(err.Error(), "orchestra trust") {
		t.Errorf("err = %v", err)
	}
}
