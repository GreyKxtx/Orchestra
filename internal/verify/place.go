// Package verify runs a project's checks — a build, the tests of a package, a
// typecheck, an acceptance command — in a folder it is given, and says how
// each ended. It knows nothing of helpers, turns or consent: whoever calls it
// has already settled that the command may run, and where.
package verify

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/orchestra/orchestra/internal/tools/exec"
)

// outputLimit is what is kept of the output of the checks here.
const outputLimit = 32 * 1024

// Place is where checks run: the folder with the files to check — the
// project, or a copy of it — and the environment the commands get. A check
// without a variable the worker had (exec.env_passthrough) fails work that is
// right. A nil Env is the core's own environment without secrets.
type Place struct {
	Root string
	Env  []string
	// Before is called before each command, nil for nothing: where the folder is
	// the project itself, somebody may have to know that its files can change.
	Before func()
}

// Run runs one command in the place, with the place's environment whatever
// the request says of one.
func (p Place) Run(ctx context.Context, timeout time.Duration, outputLimit int, req exec.RunRequest) (*exec.RunResponse, error) {
	req.Env = p.Env
	if p.Before != nil {
		p.Before()
	}
	return exec.Run(ctx, p.Root, timeout, outputLimit, req)
}

// Has reports whether the place has a file of that name in its root: a check
// says which file it needs before it runs anything.
func (p Place) Has(name string) bool {
	_, err := os.Stat(filepath.Join(p.Root, name))
	return err == nil
}
