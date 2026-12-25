// Package ownprocess runs a test in a process of its own with a bound on its
// memory: what would take all of the computer's then fails that test alone.
package ownprocess

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

const mark = "ORCHESTRA_TEST_OWN_PROCESS"

// Run runs the calling test again in a process that may take no more than
// maxBytes, and reports true once that has ended well; in that process it
// reports false, and the test goes on.
func Run(t *testing.T, maxBytes uint64) bool {
	t.Helper()
	if os.Getenv(mark) == t.Name() {
		if err := limitMemory(maxBytes); err != nil {
			t.Fatal(err)
		}
		return false
	}
	// A process out of memory may hang rather than end, so it is ended before
	// the test's own time is over: it would outlive the test.
	end := time.Now().Add(5 * time.Minute)
	if d, ok := t.Deadline(); ok && d.Add(-5*time.Second).Before(end) {
		end = d.Add(-5 * time.Second)
	}
	ctx, cancel := context.WithDeadline(context.Background(), end)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.timeout=5m")
	cmd.Env = append(os.Environ(), mark+"="+t.Name())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the process ended with %v:\n%.1500s", err, out)
	}
	return true
}
