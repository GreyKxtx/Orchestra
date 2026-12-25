package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/internal/subproc"
)

// repositoryLook is how many entries of ignored directories are looked at for
// a repository inside, over all of one call.
var repositoryLook = 100_000

// IgnoredWhole reports which of the directories, slash paths below root, git
// ignores by its own rules and has nothing of in its index. A directory git
// cannot answer for is not among them: one of another repository, one that
// holds a repository, one in a directory that is ignored itself. An error
// means that nothing is known of any.
func IgnoredWhole(ctx context.Context, root string, dirs []string) (map[string]bool, error) {
	out := map[string]bool{}
	var ask bytes.Buffer
	for _, dir := range dirs {
		if !inOtherRepository(root, dir) {
			ask.WriteString(dir + "\x00" + path.Dir(dir) + "\x00")
		}
	}
	if ask.Len() == 0 {
		return out, nil
	}
	said, err := readFields(ctx, root, &ask, "check-ignore", "--verbose", "--non-matching", "-z", "--stdin")
	if err != nil {
		return nil, err
	}
	// Of each path its source, line, pattern and name. A pattern that takes a
	// path back is told like one that ignores it.
	ignored := map[string]bool{}
	for i := 0; i+3 < len(said); i += 4 {
		ignored[said[i+3]] = said[i+2] != "" && !strings.HasPrefix(said[i+2], "!")
	}
	left := repositoryLook
	for _, dir := range dirs {
		if !ignored[dir] || ignored[path.Dir(dir)] || out[dir] {
			continue
		}
		// In any letter case: where the disk tells none apart, the index may
		// have the directory under another name.
		tracked, err := readFields(ctx, root, nil, "ls-files", "-z", "--", ":(literal,icase)"+dir)
		if err != nil {
			return nil, err
		}
		if len(tracked) > 0 {
			continue
		}
		holds, err := holdsRepository(ctx, filepath.Join(root, filepath.FromSlash(dir)), &left)
		if err != nil {
			return nil, err
		}
		if !holds {
			out[dir] = true
		}
	}
	return out, nil
}

// readFields runs a command that only reads and returns the fields it wrote with -z.
func readFields(ctx context.Context, dir string, in *bytes.Buffer, args ...string) ([]string, error) {
	cmd, err := ReadCommand(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	if in != nil {
		cmd.Stdin = in
	}
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := subproc.NewTree(cmd).Run(); err != nil {
		var exit *exec.ExitError
		// check-ignore ends so when no path is ignored.
		if args[0] != "check-ignore" || !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if out.Len() == 0 {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(out.String(), "\x00"), "\x00"), nil
}

// inOtherRepository reports a directory that is, or is in, a repository or a
// submodule below root: the one of root lists nothing of it.
func inOtherRepository(root, dir string) bool {
	for d := dir; d != "." && d != "/"; d = path.Dir(d) {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(d), ".git")); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
}

// holdsRepository reports a repository anywhere in dir. What could not be
// looked through may have one.
func holdsRepository(ctx context.Context, dir string, left *int) (holds bool, err error) {
	err = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if *left--; err != nil || *left < 0 || e.Name() == ".git" {
			holds = true
			return fs.SkipAll
		}
		if e.IsDir() && e.Name() == "node_modules" {
			return fs.SkipDir
		}
		return nil
	})
	return holds, err
}
