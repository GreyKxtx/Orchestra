package core

import (
	"os"
	"path/filepath"
	"time"

	"github.com/orchestra/orchestra/internal/attachments"
	"github.com/orchestra/orchestra/internal/sessionfile"
)

// artifactTTL is how long staged runtime artifacts survive before startup GC
// removes them. Attachments were already sent to the LLM at message time and
// diff-preview pairs exist only to back an open VS Code diff editor, so a
// week is generous.
const artifactTTL = 7 * 24 * time.Hour

// cleanupWorkspaceArtifacts removes stale files from .orchestra staging
// directories. Best-effort, runs once per core start in a self-terminating
// goroutine; failures are silently ignored (GC must never break startup).
// apply.lock is deliberately left alone: it is flock-managed and deleting it
// under a live holder would be racy. A browser shot that a stored chat still
// names is left too: it goes with the chat.
func cleanupWorkspaceArtifacts(workspaceRoot string) {
	cutoff := time.Now().Add(-artifactTTL)
	for _, sub := range []string{"attachments", "diff-preview"} {
		dir := filepath.Join(workspaceRoot, ".orchestra", sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var oldShots []string
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			if !info.ModTime().Before(cutoff) {
				continue
			}
			if sub == "attachments" && attachments.IsShotName(e.Name()) {
				oldShots = append(oldShots, e.Name())
				continue
			}
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
		// The chats are read only when there is an old shot to ask about.
		if len(oldShots) > 0 {
			named := sessionfile.ShotsStillNamed(workspaceRoot, oldShots)
			for _, name := range oldShots {
				if !named[name] {
					_ = os.Remove(filepath.Join(dir, name))
				}
			}
		}
	}
}
