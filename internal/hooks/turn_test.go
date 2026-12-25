package hooks

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/orchestra/orchestra/internal/config"
	"github.com/orchestra/orchestra/internal/tools"
)

// A hook is a program in the workspace: the turn it ran in says that files may
// have changed past its tools. One that did not run changes nothing.
func TestHooks_TheTurnSaysThatOneRan(t *testing.T) {
	root := t.TempDir()
	tr, err := tools.NewRunner(root, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	hook := config.HookList{{Match: "^write$", Command: exitArgv(0)}}
	r := New(config.HooksConfig{Enabled: true, PreTool: hook, PostTool: hook, PreCompact: exitCmd(0), TimeoutMS: 20000}, root)
	for name, tc := range map[string]struct {
		run  func(ctx context.Context)
		want bool
	}{
		"before a tool":     {func(ctx context.Context) { r.RunPreTool(ctx, "write", json.RawMessage(`{}`)) }, true},
		"after a tool":      {func(ctx context.Context) { r.RunPostTool(ctx, "write", json.RawMessage(`{}`)) }, true},
		"for an event":      {func(ctx context.Context) { r.RunLifecycle(ctx, EventPreCompact, nil) }, true},
		"for another tool":  {func(ctx context.Context) { r.RunPreTool(ctx, "read", json.RawMessage(`{}`)) }, false},
		"for another event": {func(ctx context.Context) { r.RunLifecycle(ctx, EventTurnEnd, nil) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			turn := tr.NewTurn(tools.TurnOptions{DryRun: true})
			defer turn.Close()
			tc.run(tools.WithTurn(context.Background(), turn))
			if got := turn.Changes().CommandsOnDisk; got != tc.want {
				t.Errorf("CommandsOnDisk = %v, want %v", got, tc.want)
			}
		})
	}
}
