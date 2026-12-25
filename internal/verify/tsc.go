package verify

import (
	"context"
	"time"

	"github.com/orchestra/orchestra/internal/tools/exec"
)

// Typecheck runs `tsc --noEmit` when the project has a tsconfig.json. A
// missing toolchain downgrades to skip — the gate must not fail on
// environments without node. tsc is a program from the project's
// node_modules: it needs the caller's consent.
func Typecheck(ctx context.Context, at Place) Check {
	check := Check{Name: NameTypecheck, OK: true}
	if !at.Has("tsconfig.json") {
		check.Skip = true
		check.Detail = "no tsconfig.json"
		return check
	}
	resp, err := at.Run(ctx, buildTimeout, outputLimit, exec.RunRequest{
		Command:   "npx",
		Args:      []string{"--no-install", "tsc", "--noEmit"},
		TimeoutMS: int(buildTimeout / time.Millisecond),
	})
	if err != nil {
		check.Skip = true
		check.Detail = "typecheck toolchain unavailable: " + err.Error()
		return check
	}
	if resp != nil && resp.ExitCode != 0 {
		check.OK = false
		check.Detail = compactOutput(resp.Stdout, resp.Stderr)
	}
	return check
}
