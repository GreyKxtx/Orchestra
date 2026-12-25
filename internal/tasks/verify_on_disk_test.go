package tasks

import (
	"context"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
)

// A check runs the project's own code. Where that is the workspace itself, the
// turn says that files may have changed past its tools; in the shadow it is not.
func TestVerification_TheTurnSaysWhenItRanOnTheDisk(t *testing.T) {
	root := stagedModule(t).WorkspaceRoot()
	preview, applies := tools.TurnOptions{DryRun: true}, tools.TurnOptions{Apply: true}
	build := func(ctx context.Context, tr *tools.Runner) {
		if _, ok := findCheck(VerifyWorkerOutcome(ctx, tr, []string{"lib/lib.go"}, WorkerVerifyOptions{}), "go_build"); !ok {
			t.Error("nothing was built")
		}
	}
	accept := func(ctx context.Context, tr *tools.Runner) {
		r := &TaskRunner{toolRunner: tr}
		r.child.Caps.Exec = true
		if out := r.runAcceptanceChecksAt(ctx, []AcceptanceCheck{{Cmd: "go version"}}); len(out) != 1 || !out[0].OK {
			t.Errorf("%+v", out)
		}
	}
	for name, tc := range map[string]struct {
		opts   tools.TurnOptions
		shadow bool
		run    func(context.Context, *tools.Runner)
		want   bool
	}{
		"a build on the disk":                  {applies, true, build, true},
		"a build in the shadow":                {preview, true, build, false},
		"a preview's build without a shadow":   {preview, false, build, true},
		"an acceptance check on the disk":      {applies, true, accept, true},
		"an acceptance check in the shadow":    {preview, true, accept, false},
		"an acceptance check that was skipped": {preview, false, accept, false},
	} {
		t.Run(name, func(t *testing.T) {
			tr, err := tools.NewRunner(root, tools.RunnerOptions{ShadowExec: tc.shadow, BlockExecInDryRun: true})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tr.Close() }()
			turn := tr.NewTurn(tc.opts)
			defer turn.Close()
			tc.run(tools.WithTurn(context.Background(), turn), tr)
			if got := turn.Changes().CommandsOnDisk; got != tc.want {
				t.Errorf("CommandsOnDisk = %v, want %v", got, tc.want)
			}
		})
	}
}
