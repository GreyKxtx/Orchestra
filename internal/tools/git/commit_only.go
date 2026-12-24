package git

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/subproc"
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
// commit. The paths go in on stdin, which no command line limits; git takes
// them there since 2.25, and one before 2.26 is refused earlier, by the first
// command that reads (coregit.ReadCommand).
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

	known, err := c.inHead(ctx, head, specs)
	if err != nil {
		return nil, err
	}
	if err := c.refuseCredentials(ctx, known, specs); err != nil {
		return nil, err
	}
	unknown, err := c.untracked(ctx, specs...)
	if err != nil {
		return nil, err
	}
	// A file HEAD has and the index has not is one whose deletion somebody
	// staged. git takes it without help, and undoing ours would undo the deletion.
	unknown = slices.DeleteFunc(unknown, func(p string) bool { return known[p] })
	if len(unknown) > 0 {
		// Before the add: one that fails half way has named some of them.
		defer func() {
			if err == nil {
				return
			}
			// It runs for a commit that was stopped too.
			if left := c.gitOnPaths(context.WithoutCancel(ctx), locks, []string{"reset", "-q"}, unknown); left != nil {
				err = withUndoError(err, left)
			}
		}()
		if err := c.gitOnPaths(ctx, locks, []string{"add", "--intent-to-add"}, unknown); err != nil {
			return nil, err
		}
	}

	args := []string{"commit", "-m", msg, "--only", "--pathspec-from-file=-", "--pathspec-file-nul"}
	if req.AllowEmpty {
		args = append(args, "--allow-empty")
	}
	var stdout, stderr string
	var code int
	made := false
	if err := locks.during(ctx, func(ctx context.Context) (err error) {
		stdout, stderr, code, err = c.runCommit(ctx, commitOnTerminal(true), strings.Join(specs, "\x00"), args...)
		if err != nil {
			// Stopped in the hook that runs after the commit: it is made, and
			// a lock there is now is not this commit's.
			if now, headErr := c.head(context.WithoutCancel(ctx)); headErr == nil && now != head {
				made = true
				return nil
			}
		}
		return err
	}); err != nil {
		return nil, err
	}
	if code != 0 && !made {
		return nil, protocol.NewError(protocol.ExecFailed, onlyFailureMessage(stdout, stderr),
			map[string]any{"stderr": stderr, "stdout": stdout, "exit": code})
	}

	hash, _, _, _ := c.readGit(context.WithoutCancel(ctx), 15*time.Second, "rev-parse", "--short", "HEAD")
	return &GitCommitResponse{Output: stdout + stderr, Hash: strings.TrimSpace(hash)}, nil
}

// withUndoError is err, which a client tells by its code, with the text of the
// undo that failed after it.
func withUndoError(err, undo error) error {
	if pe, ok := protocol.AsError(err); ok {
		return protocol.NewError(pe.Code, pe.Message+"\n"+undo.Error(), pe.Data)
	}
	return fmt.Errorf("%w\n%w", err, undo)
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

// inHead is the files under the pathspecs that the last commit has.
func (c *Client) inHead(ctx context.Context, head string, specs []string) (map[string]bool, error) {
	files := map[string]bool{}
	if head == "" {
		return files, nil
	}
	return files, inChunks(specs, func(specs []string) error {
		listed, err := c.listGit(ctx, append([]string{"ls-tree", "-r", "-z", "--name-only", "HEAD", "--"}, specs...)...)
		for _, p := range listed {
			files[p] = true
		}
		return err
	})
}

// refuseCredentials keeps a chosen folder from taking a credential file along
// that somebody forced into the index or the last commit. One that is deleted
// may go, and one that is as it was committed is no part of this commit.
func (c *Client) refuseCredentials(ctx context.Context, inHead map[string]bool, specs []string) error {
	inIndex := map[string]bool{}
	if err := inChunks(specs, func(specs []string) error {
		listed, err := c.listGit(ctx, append([]string{"ls-files", "-z", "--"}, specs...)...)
		for _, p := range listed {
			if toolpath.IsCredentialFile(p) {
				inIndex[p] = true
			}
		}
		return err
	}); err != nil {
		return err
	}
	found := maps.Clone(inIndex)
	for p := range inHead {
		if toolpath.IsCredentialFile(p) {
			found[p] = true
		}
	}
	for _, p := range slices.Sorted(maps.Keys(found)) {
		if _, err := os.Lstat(filepath.Join(c.root, filepath.FromSlash(p))); os.IsNotExist(err) {
			continue
		}
		if inIndex[p] && inHead[p] {
			_, _, code, err := c.readGit(ctx, 15*time.Second, "diff", "--quiet", "HEAD", "--", literal(p))
			if err != nil {
				return err
			}
			if code == 0 {
				continue
			}
		}
		return protocol.NewError(protocol.InvalidParams,
			"git commit: refusing "+p+": it holds this project's credentials. Choose the other files by name, or take it out of the repository",
			map[string]any{"path": p, "reason": "credential file"})
	}
	return nil
}

// head is the commit HEAD is at, or "" before the first one.
func (c *Client) head(ctx context.Context) (string, error) {
	stdout, _, _, err := c.readGit(ctx, 15*time.Second, "rev-parse", "--verify", "--quiet", "HEAD")
	return strings.TrimSpace(stdout), err
}

// indexLocks removes the lock on the index that a git of ours leaves when it
// is ended. git holds it while it reads the files, and through the hooks of a
// partial commit; on Windows it is ended without a chance to let go, and no
// later command could write the index.
type indexLocks struct {
	index string // the lock's path
}

func (c *Client) indexLocks(ctx context.Context) (*indexLocks, error) {
	stdout, stderr, code, err := c.readGit(ctx, 15*time.Second, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, gitExitError("git commit", stderr, code)
	}
	return &indexLocks{index: filepath.Join(filepath.FromSlash(strings.TrimRight(stdout, "\r\n")), "index.lock")}, nil
}

// during runs one git command that writes the index. If it was ended, the lock
// it left goes, with those of a partial commit. Without an l it only runs it.
//
// git does not hold the lock to its own end: it gives it up when it has
// written the index, and a hook that runs after that (post-commit,
// post-index-change) may take minutes, in which anybody's git may take the
// lock. So a lock is ours only if it was not there before, the index is still
// the one ours found, and the lock is older than the stop. In doubt it stays:
// a lock left behind is a message to the user, one taken from a git at work is
// their commit.
func (l *indexLocks) during(ctx context.Context, run func(context.Context) error) error {
	if l == nil {
		return run(ctx)
	}
	_, held := lstat(l.index)
	found, _ := lstat(strings.TrimSuffix(l.index, lockSuffix))
	partial := l.partial()
	var ended time.Time
	err := run(context.WithValue(ctx, endedKey{}, &ended))
	if err != nil && !held && !ended.IsZero() {
		if now, _ := lstat(strings.TrimSuffix(l.index, lockSuffix)); sameFile(found, now) {
			l.release(partial, ended)
		}
	}
	return err
}

// release removes the index's lock and those of partial commits that are not
// among before, unless they were made about when our git was ended or later.
func (l *indexLocks) release(before []string, ended time.Time) {
	lock, there := lstat(l.index)
	if !there || !olderThan(lock, ended) {
		return
	}
	next := slices.DeleteFunc(l.partial(), func(name string) bool { return slices.Contains(before, name) })
	// Another git's lock is gone in a moment, or the process named in its
	// partial commit's lock goes on. Ours may take that long to be gone.
	for range 10 {
		time.Sleep(50 * time.Millisecond)
		if now, _ := lstat(l.index); !sameFile(lock, now) {
			return
		}
	}
	for _, name := range next {
		pid, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, partialPrefix), lockSuffix))
		if subproc.Alive(pid) {
			return
		}
	}
	for _, name := range next {
		_ = os.Remove(filepath.Join(filepath.Dir(l.index), name))
	}
	_ = os.Remove(l.index)
}

// olderThan says that a file was surely written before t. A file's time lags
// by a tick of the system's clock, and one with no fraction of a second may
// come from a file system that keeps it to two seconds.
func olderThan(st os.FileInfo, t time.Time) bool {
	off := 20 * time.Millisecond
	if st.ModTime().Nanosecond() == 0 {
		off = 2 * time.Second
	}
	return st.ModTime().Add(off).Before(t)
}

// lstat is os.Lstat with the file's identity read now. On Windows os.SameFile
// reads it when it is asked, from whatever has the name by then.
func lstat(path string) (os.FileInfo, bool) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, false
	}
	os.SameFile(st, st)
	return st, true
}

// sameFile says that both are one file, not written in between, or that there
// was none and is none.
func sameFile(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.ModTime().Equal(b.ModTime())
}

const (
	partialPrefix = "next-index-"
	lockSuffix    = ".lock"
)

// partial is the locks of partial commits: next-index-<pid>.lock, which git
// makes once it holds the index's own.
func (l *indexLocks) partial() []string {
	entries, _ := os.ReadDir(filepath.Dir(l.index))
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), partialPrefix) && strings.HasSuffix(e.Name(), lockSuffix) {
			out = append(out, e.Name())
		}
	}
	return out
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
