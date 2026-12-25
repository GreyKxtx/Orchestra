package backlog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/orchestra/orchestra/patch/fsutil"
)

var (
	// ErrBadDir: tasks cannot be kept there; the error says why.
	ErrBadDir = errors.New("tasks cannot be kept there")
	// ErrLeftBehind: the tasks have moved and the setting is saved, but old
	// files, named in the error, are still in the old place.
	ErrLeftBehind = errors.New("moved, but old files are left")
)

// CheckDir tells whether a project's tasks may be kept in dir and gives the
// path as it is saved: relative to root, with '/'.
func CheckDir(root, dir string) (string, error) {
	refuse := func(why string) (string, error) { return "", fmt.Errorf("%w: %q %s", ErrBadDir, dir, why) }
	if strings.TrimSpace(root) == "" {
		return refuse("has no project")
	}
	clean := strings.ReplaceAll(strings.TrimSpace(dir), `\`, "/")
	if clean == "" {
		return refuse("is empty")
	}
	if path.IsAbs(clean) || filepath.IsAbs(dir) || strings.Contains(clean, ":") {
		return refuse("is not a path inside the project")
	}
	if strings.ContainsFunc(clean, unicode.IsControl) {
		return refuse("has control characters in it")
	}
	clean = path.Clean(clean)
	if clean == "." {
		return refuse("is the project itself")
	}
	if !filepath.IsLocal(filepath.FromSlash(clean)) {
		return refuse("is not a path inside the project")
	}
	local := fsutil.CanonicalPath(clean) == LocalDir
	if local {
		clean = LocalDir
	}
	for _, name := range strings.Split(clean, "/") {
		if fsutil.CanonicalName(name) != strings.ToLower(name) {
			return refuse("has a name some systems take for another")
		}
	}
	if why := protected(clean); why != "" && !local {
		return refuse(why)
	}

	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	abs := filepath.Join(rootAbs, filepath.FromSlash(clean))
	if err := fsutil.CheckWriteInWorkspace(rootAbs, abs); err != nil {
		return refuse("leads outside the project")
	}
	// What is there already must be folders, and a link among them must not
	// lead to what the project keeps for itself.
	there, rest := abs, ""
	for {
		st, err := os.Stat(there)
		if err == nil {
			if !st.IsDir() {
				return refuse("is, or is under, a file")
			}
			break
		}
		if there == rootAbs || filepath.Dir(there) == there {
			return refuse("is in a project that cannot be read")
		}
		rest = filepath.Join(filepath.Base(there), rest)
		there = filepath.Dir(there)
	}
	real, err := realRel(rootAbs, there)
	if err != nil {
		return refuse("leads outside the project")
	}
	real = path.Join(real, filepath.ToSlash(rest))
	if real == "." {
		return refuse("is the project itself")
	}
	if why := protected(real); why != "" && !local {
		return refuse(why)
	}
	return clean, nil
}

func realRel(root, abs string) (string, error) {
	realRoot, err := fsutil.RealPath(root)
	if err != nil {
		return "", err
	}
	real, err := fsutil.RealPath(abs)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(realRoot, real)
	return filepath.ToSlash(rel), err
}

// protected says why tasks are not kept in rel. The list of the project's
// records is internal/plan's; all of them are under .orchestra, but for the
// settings and the document beside it.
func protected(rel string) string {
	if fsutil.IsGitPath(rel) {
		return "belongs to Git"
	}
	first, _, _ := strings.Cut(fsutil.CanonicalPath(rel), "/")
	if strings.HasPrefix(first, ".orchestra") || first == "orchestra.md" || first == "orchestra.local.md" {
		return "is kept for Orchestra's own records"
	}
	return ""
}

// SuggestDir is a folder for tasks kept with the code: one that is not there
// yet, or that has nothing in it but tasks.
func SuggestDir(root string) string {
	for _, dir := range []string{"tasks", "docs/tasks"} {
		if _, err := CheckDir(root, dir); err != nil {
			continue
		}
		s := Open(Options{Root: root, Dir: dir})
		f, err := s.scan(context.Background(), s.path(dir))
		if err == nil && f.foreign == 0 && len(f.problems) == 0 {
			return dir
		}
	}
	return "backlog"
}

// Move takes the tasks to another folder and saves the choice in between: at
// any moment they are all where the saved setting says. Foreign files stay.
// A name that is taken in the new place is fs.ErrExist, before anything is
// copied; an error of save leaves everything as it was. After ErrLeftBehind
// the move is made. save runs under the store's lock: it must not
// change tasks, and a List in it waits its time out first.
func (s *Store) Move(to string, save func() error) (moved int, err error) {
	to, err = CheckDir(s.root, to)
	if err != nil {
		return 0, err
	}
	from, err := s.folder()
	if err != nil {
		return 0, err
	}
	_, unlock, err := s.lock()
	if err != nil {
		return 0, err
	}
	defer unlock()

	target := s.path(to)
	files, err := s.toMove(from, target)
	if err != nil {
		return 0, err
	}
	copied, undo, err := s.copyTo(target, files)
	if err != nil {
		undo()
		return 0, err
	}
	if err := save(); err != nil {
		undo()
		return 0, err
	}
	s.mu.Lock()
	s.dir = to
	s.mu.Unlock()
	return copied, removeOld(s.root, from, files)
}

// toMove is what goes from one folder to the other; nothing, when they are one
// folder by two names.
func (s *Store) toMove(from, target string) ([]file, error) {
	a, errA := os.Stat(from)
	b, errB := os.Stat(target)
	if errA == nil && errB == nil && os.SameFile(a, b) || from == target {
		return nil, nil
	}
	f, err := s.scan(context.Background(), from)
	if err != nil {
		return nil, err
	}
	if len(f.problems) > 0 {
		// Left where it is, the file would be in no list any more.
		p := f.problems[0]
		return nil, fmt.Errorf("%w: %s cannot be moved (%s)", ErrInvalid, p.File, p.Why)
	}
	entries, err := os.ReadDir(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		i := slices.IndexFunc(f.ours, func(t file) bool { return strings.EqualFold(t.name, e.Name()) })
		if i >= 0 && !s.isCopy(target, e, f.ours[i]) {
			return nil, fmt.Errorf("%s: %w", e.Name(), fs.ErrExist)
		}
	}
	return f.ours, nil
}

// isCopy reports a file a move that was cut short has left.
func (s *Store) isCopy(dir string, e fs.DirEntry, of file) bool {
	if e.Name() != of.name {
		return false
	}
	got, err := s.read(dir, e)
	return err == nil && bytes.Equal(got.data, of.data)
}

// copyTo puts the files into dir, those already there left as they are. undo
// takes back what this call made, and nothing else.
func (s *Store) copyTo(dir string, files []file) (n int, undo func(), err error) {
	var made, folders []string
	undo = func() {
		for _, p := range made {
			_ = os.Remove(p)
		}
		for _, p := range folders { // the deepest first; one with something in it stays
			_ = os.Remove(p)
		}
	}
	if len(files) == 0 {
		return 0, undo, nil
	}
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(d); err == nil || filepath.Dir(d) == d {
			break
		}
		folders = append(folders, d)
	}
	for _, f := range files {
		p := filepath.Join(dir, f.name)
		err := s.create(p, f.data)
		if errors.Is(err, fs.ErrExist) {
			// toMove has found it to be the same file; somebody else's would
			// have appeared since.
			if there, readErr := fsutil.ReadInWorkspace(s.root, p); readErr == nil && bytes.Equal(there, f.data) {
				n++
				continue
			}
		}
		if err != nil {
			return 0, undo, err
		}
		made = append(made, p)
		n++
	}
	return n, undo, nil
}

func removeOld(root, dir string, files []file) error {
	var left []string
	for _, f := range files {
		p := filepath.Join(dir, f.name)
		data, err := fsutil.ReadInWorkspace(root, p)
		if err == nil && bytes.Equal(data, f.data) {
			err = os.Remove(p)
		} else if err == nil {
			err = errors.New("written to meanwhile")
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			left = append(left, f.name)
		}
	}
	if len(left) > 0 {
		return fmt.Errorf("%w: %s", ErrLeftBehind, strings.Join(left, ", "))
	}
	if len(files) > 0 {
		_ = os.Remove(dir) // only an empty folder goes
	}
	return nil
}
