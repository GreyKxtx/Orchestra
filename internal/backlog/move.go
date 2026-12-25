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
	// ErrNotSaved: save gave no error, but the setting still names another
	// folder (another layer of the settings may hold it). Nothing was moved.
	ErrNotSaved = errors.New("the place of the tasks is not changed by the setting that was saved")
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
	// The one place of our own that is allowed is LocalDir itself, not what a
	// link of that name leads to.
	if why := protected(real); why != "" && !(local && fsutil.CanonicalPath(real) == LocalDir) {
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
		s := Open(Options{Root: root}) // reads the folder alone, and needs no memory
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
// copied. An error of save leaves everything as it was, unless the setting names
// the new place all the same: then the move is made, and moved is not 0 beside
// the error. After ErrLeftBehind the move is made too.
//
// save runs under the store's locks: it must not change tasks, and a List in it
// waits its time out first. After it Options.Dir has to answer with the new
// place, or the copies are taken back (ErrNotSaved). A Move that has waited for
// another one goes on from where that one has put the tasks: the last choice
// holds, and the tasks are with it. When Dir cannot answer after save, the tasks
// stay in both places, and that is ErrLeftBehind too.
func (s *Store) Move(to string, save func() error) (moved int, err error) {
	to, err = CheckDir(s.root, to)
	if err != nil {
		return 0, err
	}
	_, from, unlock, err := s.lock()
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
	saveErr := save()
	saved, err := s.folder()
	if saveErr != nil {
		// An error does not say that nothing was written, and the list is where
		// the setting says. The copies go only when it still says the old place.
		switch {
		case len(files) == 0 || err == nil && saved != target:
			undo()
			return 0, saveErr
		case err != nil:
			return 0, fmt.Errorf("%w; the tasks are in both folders, because the setting cannot be read: %w", saveErr, err)
		}
		saveErr = fmt.Errorf("the tasks have moved and the setting is saved, but saving it gave an error: %w", saveErr)
		return copied, errors.Join(s.removeOld(from, files), saveErr)
	}
	if err != nil {
		// Which folder is the one now cannot be told, so both keep the tasks.
		return copied, fmt.Errorf("%w, all of them: %w", ErrLeftBehind, err)
	}
	if saved != target {
		undo()
		return 0, ErrNotSaved
	}
	return copied, s.removeOld(from, files)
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
	s.sweep(target)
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

// isCopy reports a file a move that was cut short has left: a copy, or an empty
// file under the very name (see create).
func (s *Store) isCopy(dir string, e fs.DirEntry, of file) bool {
	if e.Name() != of.name || !e.Type().IsRegular() {
		return false
	}
	got, err := s.readFile(context.Background(), filepath.Join(dir, e.Name()))
	return err == nil && (len(got) == 0 || bytes.Equal(got, of.data))
}

// copyTo puts the files into dir, those already there left as they are. undo
// takes back what this call made, and nothing else.
func (s *Store) copyTo(dir string, files []file) (n int, undo func(), err error) {
	var folders []string
	var made []file
	undo = func() {
		for _, f := range made {
			_ = s.removeSame(filepath.Join(dir, f.name), f.data)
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
		err := s.create(p, f.data, f.mode)
		if errors.Is(err, fs.ErrExist) {
			// toMove has found it to be the same file; somebody else's would
			// have appeared since.
			there, readErr := s.readFile(context.Background(), p)
			if readErr == nil && bytes.Equal(there, f.data) {
				n++
				continue
			}
			if readErr == nil && len(there) == 0 {
				err = s.write(p, f.data)
			}
		}
		if err != nil {
			return 0, undo, err
		}
		made = append(made, f)
		n++
	}
	return n, undo, nil
}

// removeSame removes a file that still holds data; whatever was written into it
// since is somebody's work.
func (s *Store) removeSame(path string, data []byte) error {
	now, err := s.readFile(context.Background(), path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !bytes.Equal(now, data) {
		return errors.New("written to meanwhile")
	}
	return os.Remove(path)
}

func (s *Store) removeOld(dir string, files []file) error {
	var left []string
	for _, f := range files {
		if err := s.removeSame(filepath.Join(dir, f.name), f.data); err != nil {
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
