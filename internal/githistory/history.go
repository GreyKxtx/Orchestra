// Package githistory reads what a project's Git history says of its files:
// which commits changed which, and what the last release held. It reads no
// names or addresses of people, starts no program the repository names and
// writes nothing.
package githistory

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/orchestra/orchestra/internal/git"
	"github.com/orchestra/orchestra/internal/subproc"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// Commit is one change that is not a merge.
type Commit struct {
	Hash string
	At   time.Time // when it came into this history, not when it was first written
	Fix  bool      // its first line says it repairs something
	// Files are what it changed, added and deleted, sorted, each by the name
	// it has now: a rename that came later is followed.
	Files []string
}

// History is the changes of a project, the newest first.
type History struct {
	Commits []Commit
	Head    string // the commit the project stands at
	// Cut says that there is more than Commits, or may be: a file not in it
	// may have a history all the same. Why says what is missing.
	Cut bool
	Why string
}

// ErrNoGit is a project with a repository on a machine without git.
var ErrNoGit = errors.New("git is not installed: the history of the project is not known")

const (
	mostCommits = 5000
	// exact is a similarity that is told by the hashes alone.
	similar, exact = "-M", "-M100%"
)

// readFor is how long a history or a release may take to read.
var readFor = time.Minute

// Read is the history of the project at root, which may be a folder of a
// larger repository: paths are relative to root, and what lies outside of it
// is left out. max is the most commits to read, 5000 at most and by default.
// Without a repository, or without a commit in it for this project, there is
// none: nil, nil. A repository that cannot be read is an error, which holds
// no words of git: those name folders and people.
func Read(ctx context.Context, root string, max int) (*History, error) {
	if max <= 0 || max > mostCommits {
		max = mostCommits
	}
	within, cancel := context.WithTimeout(ctx, readFor)
	defer cancel()
	repo, err := open(within, root)
	if err != nil || repo == nil {
		return nil, inTime(ctx, within, err)
	}
	h, err := readLog(within, repo, max, similar)
	if err != nil && within.Err() == nil {
		// To tell that an edited file was renamed git compares contents, and a
		// partial clone has only some of them.
		if h, err = readLog(within, repo, max, exact); err == nil {
			h.cut("some file contents are missing here: a file that was renamed and edited at once is not followed")
		}
	}
	if err != nil {
		return nil, inTime(ctx, within, err)
	}
	if repo.shallow {
		h.cut("the clone is shallow: its older commits are missing")
	}
	if len(h.Commits) == 0 && !h.Cut {
		return nil, nil
	}
	return h, nil
}

func (h *History) cut(why string) {
	h.Cut = true
	if h.Why != "" {
		why = h.Why + "; " + why
	}
	h.Why = why
}

// inTime is err, or what ended the reading: the caller, or our own limit.
func inTime(ctx, within context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil && within.Err() != nil:
		return errors.New("git took too long")
	}
	return err
}

func readLog(ctx context.Context, repo *repository, max int, renames string) (*History, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	r, w := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := repo.run(ctx, nil, w,
			"log", "--no-merges", "-z", "--name-status", renames, "-l400", // -l: a config may lift the bound
			"--format="+logFormat, fmt.Sprintf("--max-count=%d", max+1),
			"--relative", "--full-history",
			// What the repository's config could change of the answer.
			"--root", "--no-follow", "--no-color", "--no-mailmap", "--no-notes", "--encoding=UTF-8", "-O/dev/null",
			repo.head, "--", ".")
		_ = w.CloseWithError(err)
		done <- err
	}()
	p := newParser(r)
	p.shallow = repo.shallow
	h, err := p.parse()
	_ = r.CloseWithError(io.ErrClosedPipe)
	timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
	stop()
	<-done
	switch {
	case err == nil:
	case timedOut && len(h.Commits) > 0: // the one it was stopped in is not among them
		h.cut("reading the whole history takes too long")
	default:
		return nil, err
	}
	h.Head = repo.head
	if len(h.Commits) > max {
		h.Commits = slices.Clip(h.Commits[:max])
		h.cut(fmt.Sprintf("only the newest %d commits were read", max))
	}
	return h, nil
}

// repository is one with a commit in it, seen from the project's folder.
type repository struct {
	root, head string
	shallow    bool
	broken     bool // git passed over a branch or a tag it could not read
}

// open is nil, nil where there is no history to read: no repository, or one
// without a commit in it. Anything else that keeps git from the history is an
// error.
func open(ctx context.Context, root string) (*repository, error) {
	r := &repository{root: root}
	shallow, err := r.line(ctx, "rev-parse", "--is-shallow-repository")
	if errors.Is(err, errNotRepository) || errors.Is(err, exec.ErrNotFound) {
		if !hasStore(root) {
			return nil, nil
		}
		if errors.Is(err, exec.ErrNotFound) {
			return nil, ErrNoGit
		}
		return nil, errors.New("there is a .git here or above, and git does not take it for a repository: it may be damaged")
	}
	if err != nil {
		return nil, err
	}
	r.shallow = shallow == "true"
	// A branch that names a commit which is not there has a name to give; one
	// that git cannot read has none, as one without commits.
	r.head, err = r.line(ctx, "rev-parse", "--quiet", "--verify", "HEAD")
	var failed *gitError
	if errors.As(err, &failed) && failed.code == 1 {
		return nil, r.unborn(ctx)
	}
	if err == nil && !isHash(r.head) {
		err = errors.New("git gave no commit for HEAD")
	}
	return r, err
}

// unborn is nil when nothing was ever committed here, else what is wrong with
// the current branch.
func (r *repository) unborn(ctx context.Context) error {
	branch, err := r.line(ctx, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return errors.New("git cannot tell which commit is the current one")
	}
	// The branch's own file, or what was written down of its past.
	files, err := r.line(ctx, "rev-parse", "--git-path", branch, "--git-path", "logs/"+branch)
	if err != nil {
		return err
	}
	for file := range strings.Lines(files) {
		file = strings.TrimSpace(file)
		if !filepath.IsAbs(file) {
			file = filepath.Join(r.root, file)
		}
		if info, err := os.Lstat(file); err == nil && !info.IsDir() || err != nil && !absent(err) {
			return errors.New("the current branch cannot be read: its history is not known")
		}
	}
	any, err := r.line(ctx, "for-each-ref", "--count=1", "--format=%(objectname)")
	if err != nil {
		return err
	}
	if any != "" || r.broken {
		return errors.New("the current branch has no commit, though the repository has others")
	}
	return nil
}

// absent: nothing lies there, also because what should be the folder is a file,
// as refs/heads is where the branches are kept in one table.
func absent(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// hasStore reports a .git in the folder or in one above it, by the path the
// project was named with and by the one its links lead to.
func hasStore(root string) bool {
	paths := []string{root}
	if abs, err := filepath.Abs(root); err == nil {
		paths[0] = abs
	}
	if real, err := fsutil.RealPath(root); err == nil {
		paths = append(paths, real)
	}
	for _, dir := range paths {
		for {
			if _, err := os.Lstat(filepath.Join(dir, ".git")); !errors.Is(err, os.ErrNotExist) {
				return true
			}
			above := filepath.Dir(dir)
			if above == dir {
				break
			}
			dir = above
		}
	}
	return false
}

func (r *repository) line(ctx context.Context, args ...string) (string, error) {
	out := limited{most: 64 << 10}
	err := r.run(ctx, nil, &out, args...)
	return strings.TrimSpace(out.String()), err
}

var (
	errNotRepository = errors.New("not a git repository")
	errNotOwned      = errors.New("git refuses the repository: it belongs to another user of the computer")
	errTooMuch       = errors.New("git gave more than is read")
)

// gitError is a git command that failed. What git said is left out: it names
// folders, and with them people.
type gitError struct {
	command string
	code    int
}

func (e *gitError) Error() string { return fmt.Sprintf("git %s failed (%d)", e.command, e.code) }

// elsewhere are the settings that would send git to another repository than
// the one the project is in; a hook that started us has them set.
var elsewhere = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_NAMESPACE",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_SHALLOW_FILE",
}

func (r *repository) run(ctx context.Context, in io.Reader, out io.Writer, args ...string) error {
	cmd, err := git.ReadCommand(ctx, r.root, args...)
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return exec.ErrNotFound
		}
		return errors.New("git cannot read its settings for this project")
	}
	cmd.Env = append(slices.DeleteFunc(cmd.Env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(elsewhere, strings.ToUpper(name))
	}), "LC_ALL=C") // its words are told apart below
	said := limited{most: 4 << 10, drop: true}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &said
	// git for Windows is started by a small program of the same name: both end.
	err = subproc.NewTree(cmd).Run()
	r.broken = r.broken || bytes.Contains(said.Bytes(), []byte("warning: ignoring "))
	if kept, ok := out.(*limited); ok && kept.over {
		return errTooMuch
	}
	var exit *exec.ExitError
	switch {
	case err == nil, errors.Is(err, exec.ErrNotFound):
		return err
	case ctx.Err() != nil:
		return ctx.Err()
	case bytes.Contains(said.Bytes(), []byte("not a git repository")):
		return errNotRepository
	case bytes.Contains(said.Bytes(), []byte("dubious ownership")):
		return errNotOwned
	case errors.As(err, &exit):
		return &gitError{command: args[0], code: exit.ExitCode()}
	}
	return fmt.Errorf("git %s could not be run", args[0])
}

// limited keeps the first most bytes, and refuses or drops the rest.
type limited struct {
	bytes.Buffer
	most int
	drop bool
	over bool // more came
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.most - l.Len(); len(p) > room {
		l.Buffer.Write(p[:room])
		l.over = true
		if !l.drop {
			return room, errTooMuch
		}
		return len(p), nil
	}
	return l.Buffer.Write(p)
}

func isHash(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	return strings.Trim(s, "0123456789abcdef") == ""
}
