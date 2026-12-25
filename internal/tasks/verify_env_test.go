package tasks

import (
	"context"
	"runtime"
	"testing"

	"github.com/orchestra/orchestra/internal/tools"
)

// A worker's own commands got what exec.env_passthrough names and the checks
// on its work did not, so work that needs the variable was sent back.
func TestAcceptanceChecks_SeeThePassedThroughVariables(t *testing.T) {
	t.Setenv("ACME_API_KEY", "let-through")
	t.Setenv("OTHER_API_KEY", "kept-back")
	tr, err := tools.NewRunner(t.TempDir(), tools.RunnerOptions{ExecEnvPassthrough: []string{"ACME_API_KEY"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	r := &TaskRunner{toolRunner: tr, child: ChildAgentConfig{}}
	r.child.Caps.Exec = true

	show := func(name string) string {
		if runtime.GOOS == "windows" {
			return "cmd /c echo [%" + name + "%]"
		}
		return "echo [$" + name + "]"
	}
	checks := []AcceptanceCheck{
		{Cmd: show("ACME_API_KEY"), ExpectStdout: "[let-through]"},
		{Cmd: show("OTHER_API_KEY"), ExpectStdout: "kept-back"},
	}
	// The setting may have been changed since the worker's turn began.
	turn := tr.NewTurn(tools.TurnOptions{Settings: &tools.RunnerSettings{ExecEnvPassthrough: []string{"OTHER_API_KEY"}}})
	t.Cleanup(turn.Close)
	if own := r.runAcceptanceChecksAt(tools.WithTurn(context.Background(), turn), checks); own[0].OK || !own[1].OK {
		t.Errorf("the checks do not go by the turn's settings: %+v", own)
	}

	got := r.runAcceptanceChecksAt(context.Background(), checks)
	if got[0].Skip || !got[0].OK {
		t.Errorf("the check does not see the variable the worker sees: %+v", got[0])
	}
	if got[1].Skip || got[1].OK {
		t.Errorf("the check sees a secret nobody let through: %+v", got[1])
	}
}
