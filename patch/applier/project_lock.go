package applier

import (
	"fmt"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// acquireProjectLock takes the exclusive project lock, fsutil.LockProject's
// `<project>/.orchestra/apply.lock` (flock on POSIX, LockFileEx on Windows)
// and returns its release. It blocks until the lock is free. H9 in audit
// ledger.
//
// Cross-process safety: a second Orchestra apply against the same project
// waits here until the first finishes, so concurrent .orchestra.bak writes
// can't clobber each other. The project document's store (internal/projectdoc)
// waits here too: it holds its own lock already, so nothing that runs under
// this one may call the store.
func acquireProjectLock(projectRoot string) (release func(), err error) {
	release, err = fsutil.LockProject(projectRoot)
	if err != nil {
		return nil, fmt.Errorf("apply lock: %w", err)
	}
	return release, nil
}
