package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/protocol"
)

// commitOnly commits the files in req.Add as they are on disk and nothing
// else: what somebody staged before stays staged, whether the commit is made,
// refused by a hook or stopped.
//
// git's own --only does it, on an index of its own that replaces the
// repository's once the commit is made. The chosen files are not staged first:
// that would lose the half of a file somebody had staged. Only a file git does
// not know yet has to be named to it, and that is taken back if there is no
// commit.
func (c *Client) commitOnly(ctx context.Context, msg string, req GitCommitRequest) (_ *GitCommitResponse, err error) {
	specs, err := c.chosenFiles(req.Add)
	if err != nil {
		return nil, err
	}
	locks, err := c.indexLocks(ctx)
	if err != nil {
		return nil, err
	}
	head, err := c.head(ctx)
	if err != nil {
		return nil, err
	}

	unknown, err := c.untracked(ctx, specs...)
	if err != nil {
		return nil, err
	}
	if len(unknown) > 0 {
		// Before the add: one that fails half way has named some of them.
		defer func() {
			if err == nil {
				return
			}
			if left := c.forget(ctx, unknown); left != nil {
				err = errors.Join(err, left)
			}
		}()
		if err := c.gitOnPaths(ctx, []string{"add", "--intent-to-add"}, unknown); err != nil {
			return nil, err
		}
	}

	args := []string{"commit", "-m", msg, "--only"}
	if req.AllowEmpty {
		args = append(args, "--allow-empty")
	}
	stdout, stderr, code, err := c.runCommit(ctx, append(append(args, "--"), specs...)...)
	if err != nil {
		locks.release()
		// Stopped in the hook that runs after the commit: it is made.
		if now, headErr := c.head(context.WithoutCancel(ctx)); headErr != nil || now == head {
			return nil, err
		}
	} else if code != 0 {
		return nil, protocol.NewError(protocol.ExecFailed, onlyFailureMessage(stdout, stderr),
			map[string]any{"stderr": stderr, "stdout": stdout, "exit": code})
	}

	hash, _, _, _ := c.readGit(context.WithoutCancel(ctx), 15*time.Second, "rev-parse", "--short", "HEAD")
	return &GitCommitResponse{Output: stdout + stderr, Hash: strings.TrimSpace(hash)}, nil
}

// chosenFiles is the paths as git takes them literally. A list that names
// nothing, or the workspace itself, is refused: neither may come to mean
// "everything".
func (c *Client) chosenFiles(paths []string) ([]string, error) {
	var specs []string
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		_, relSlash, err := toolpath.ResolveWorkspacePath(c.root, p)
		if err != nil {
			return nil, err
		}
		if relSlash == "." {
			return nil, protocol.NewError(protocol.InvalidParams,
				"git commit: only takes the files to commit by name, not the whole workspace", map[string]any{"path": p})
		}
		specs = append(specs, literal(relSlash))
	}
	if len(specs) == 0 {
		return nil, protocol.NewError(protocol.InvalidParams, "git commit: no files were chosen to commit", nil)
	}
	return specs, nil
}

// forget takes back what add --intent-to-add did. It runs for a commit that
// was stopped too.
func (c *Client) forget(ctx context.Context, paths []string) error {
	return c.gitOnPaths(context.WithoutCancel(ctx), []string{"reset", "-q"}, paths)
}

// head is the commit HEAD is at, or "" before the first one.
func (c *Client) head(ctx context.Context) (string, error) {
	stdout, _, _, err := c.readGit(ctx, 15*time.Second, "rev-parse", "--verify", "--quiet", "HEAD")
	return strings.TrimSpace(stdout), err
}

// indexLocks is the locks on the repository's index before a commit.
type indexLocks struct {
	index string   // the index's own lock
	held  bool     // it was there: somebody else's git
	next  []string // the locks of partial commits that were there
}

func (c *Client) indexLocks(ctx context.Context) (*indexLocks, error) {
	stdout, stderr, code, err := c.readGit(ctx, 15*time.Second, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, gitExitError("git commit", stderr, code)
	}
	l := &indexLocks{index: filepath.Join(filepath.FromSlash(strings.TrimRight(stdout, "\r\n")), "index.lock")}
	_, statErr := os.Lstat(l.index)
	l.held = statErr == nil
	l.next = l.partial()
	return l, nil
}

// partial is the locks of partial commits: next-index-<pid>.lock, which git
// makes once it holds the index's own.
func (l *indexLocks) partial() []string {
	entries, _ := os.ReadDir(filepath.Dir(l.index))
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "next-index-") && strings.HasSuffix(e.Name(), ".lock") {
			out = append(out, e.Name())
		}
	}
	return out
}

// release removes the locks a commit that was ended left behind. git holds
// the index while the hooks of a partial commit run, and on Windows it is
// ended without a chance to let go: no later command could write the index.
// A lock is ours only if it was not there before and a new partial commit's
// lock is beside it.
func (l *indexLocks) release() {
	if l.held {
		return
	}
	for _, name := range l.partial() {
		if !slices.Contains(l.next, name) {
			_ = os.Remove(filepath.Join(filepath.Dir(l.index), name))
			_ = os.Remove(l.index)
		}
	}
}

// onlyFailureMessage says why a commit of chosen files was not made. git puts
// "nothing to commit" on stdout, and its warnings about line endings come
// before what a hook said.
func onlyFailureMessage(stdout, stderr string) string {
	for _, none := range []string{"nothing to commit", "no changes added to commit", "nothing added to commit"} {
		if strings.Contains(stdout, none) {
			return "git commit: the chosen files have no changes to commit"
		}
	}
	var lines []string
	for _, line := range strings.Split(stderr, "\n") {
		if _, rest, ok := strings.Cut(line, "pathspec '"+literalMagic); ok && strings.Contains(rest, "did not match any file") {
			name, _, _ := strings.Cut(rest, "' did not match")
			return "git commit: " + name + " cannot be committed: there is no such file, or git ignores it"
		}
		if !strings.HasPrefix(line, "warning: ") {
			lines = append(lines, line)
		}
	}
	return gitFailureMessage("git commit", strings.Join(lines, "\n"))
}
