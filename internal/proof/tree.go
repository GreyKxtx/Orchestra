package proof

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/gitignore"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// settled is how long a file has to be left alone before its size and time are
// trusted to tell its next change: a file system may give two writes in a row
// one time.
const settled = 2 * time.Second

// Edit is a change of a file that waits for a decision. Path is spelled as the
// project spells it.
type Edit struct {
	Path    string
	Content []byte
	Deleted bool
}

// Tree is a project's folder as a View. It remembers the hash of a file by its
// size and time, so an unchanged project is walked and not read; keep one per
// project. It is safe for several goroutines.
type Tree struct {
	root     string
	excluded []string
	open     func(path string) (*os.File, error) // os.Open, but for tests

	mu      sync.Mutex
	known   map[string]stamp
	tracked []string
}

type stamp struct {
	size  int64
	mtime time.Time
	hash  string
}

// OpenTree is the project at root without excludeDirs, the project's
// exclude_dirs: a name leaves out what is called so anywhere, a path that place.
//
// tracked are the files git keeps, from the root and with /, as `git ls-files
// -z` run there names them. Such a file is code also where an ignore file names
// it. Without the list (nil) a file added to git by force is taken for ignored,
// and its change does not make a proof stale.
//
// Ignore files above root are not read: they are outside the project. In a
// subfolder of a repository, build output that only the repository's own
// .gitignore names counts as code, and a run that writes it is stale at once
// unless excludeDirs covers it.
func OpenTree(root string, excludeDirs, tracked []string) (*Tree, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("the project's code: the workspace root is empty")
	}
	// A walk does not enter a root that is a link: it would find no file, and
	// no change of any.
	real, err := fsutil.RealPath(root)
	if err != nil {
		return nil, fmt.Errorf("the project's code: %w", err)
	}
	if st, err := os.Stat(real); err != nil {
		return nil, fmt.Errorf("the project's code: %w", err)
	} else if !st.IsDir() {
		return nil, fmt.Errorf("the project's code: %w", notAFolder(root))
	}
	t := &Tree{root: real, open: os.Open, known: map[string]stamp{}}
	t.SetTracked(tracked)
	for _, e := range excludeDirs {
		e = strings.Trim(filepath.ToSlash(strings.TrimSpace(e)), "/")
		if e != "" && !strings.HasPrefix(e, "!") {
			t.excluded = append(t.excluded, e)
		}
	}
	return t, nil
}

func notAFolder(path string) error { return fmt.Errorf("%s is not a folder", path) }

// SetTracked replaces the list of files git keeps (OpenTree): it changes while
// a project is open, and what is remembered of the files need not go with it. A
// path that cannot be of a file in the project is left out: one odd name is no
// reason to know nothing of the others.
func (t *Tree) SetTracked(paths []string) {
	var tracked []string
	for _, p := range paths {
		if own, ok := ownPath(p); ok {
			tracked = append(tracked, own)
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.tracked = tracked
}

// ownPath is p as a View names it, if it can name a file under the root on this
// system: where \ parts folders too, a path written with it is held to the same.
func ownPath(p string) (string, bool) {
	native := filepath.FromSlash(p)
	if strings.ContainsRune(p, 0) || !filepath.IsLocal(native) {
		return "", false
	}
	// Names no file can have there: asked of one, Windows does not say that it
	// is not there but that the question is wrong.
	if runtime.GOOS == "windows" && strings.ContainsFunc(p, func(r rune) bool { return r < ' ' || strings.ContainsRune(`<>:"|?*`, r) }) {
		return "", false
	}
	own := pathpkg.Clean(filepath.ToSlash(native))
	return own, own != "."
}

func (t *Tree) trackedNow() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.tracked // replaced whole, never changed
}

// With is the project with edits over the disk. An edit of what is left out of
// the project is left out as well, before it is accepted as after.
func (t *Tree) With(edits []Edit) View {
	v := &editedTree{tree: t, edits: make(map[string]Edit, len(edits))}
	for _, e := range edits {
		p, ok := ownPath(e.Path)
		if !ok {
			v.err = fmt.Errorf("an edit of %q is not of the project", e.Path)
			continue
		}
		v.edits[p] = e
	}
	return v
}

func (t *Tree) Files(ctx context.Context) ([]string, error) { return t.With(nil).Files(ctx) }

type editedTree struct {
	tree  *Tree
	edits map[string]Edit
	err   error // an edit that cannot be placed: the view would lie without it
}

// ignoreFile hands the rules an ignore file that waits.
func (v *editedTree) ignoreFile(rel string) ([]byte, bool) {
	e, ok := v.edits[rel]
	if e.Deleted {
		return nil, ok
	}
	return e.Content, ok
}

func (v *editedTree) Files(ctx context.Context) ([]string, error) {
	if v.err != nil {
		return nil, v.err
	}
	t := v.tree
	// Read anew each time: the ignore files change like the others.
	rules := gitignore.OpenOver(t.root, v.ignoreFile)
	var out []string
	onDisk := map[string]bool{}
	err := filepath.WalkDir(t.root, func(abs string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			if abs != t.root && errors.Is(err, fs.ErrNotExist) {
				return nil // gone during the walk
			}
			return err
		}
		if abs == t.root {
			if !d.IsDir() {
				return notAFolder("the project's root")
			}
			return nil
		}
		relOS, err := filepath.Rel(t.root, abs)
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(relOS)
		if t.leftOut(rules, rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !isFile(d.Type()) {
			return nil
		}
		onDisk[rel] = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	kept := map[string]bool{}
	for _, rel := range t.trackedNow() {
		kept[rel] = true
		// The walk has what no rule names, by the name the disk gives it.
		if t.neverCode(rel) || !rules.Ignored(rel, false) {
			continue
		}
		there, err := t.isFileOfItsOwn(rel)
		if err != nil {
			return nil, err
		}
		if there {
			onDisk[rel] = true
		}
	}
	t.forgetGone(onDisk)
	for rel := range onDisk {
		if _, edited := v.edits[rel]; !edited {
			out = append(out, rel)
		}
	}
	for rel, e := range v.edits {
		if !e.Deleted && !t.neverCode(rel) && (kept[rel] || !rules.Ignored(rel, false)) {
			out = append(out, rel)
		}
	}
	slices.Sort(out)
	return out, nil
}

// leftOut reports a file or folder that is not the project's code, its folder
// being so.
func (t *Tree) leftOut(rules *gitignore.Tree, rel string, isDir bool) bool {
	return isRecord(rel) || !isDir && isBackup(rel) || t.isExcluded(rel) || rules.Ignored(rel, isDir)
}

// neverCode reports a file that is left out whatever git makes of it, by its
// own name or by a folder it is in.
func (t *Tree) neverCode(rel string) bool {
	for i, r := range rel {
		if r == '/' && t.isExcluded(rel[:i]) {
			return true
		}
	}
	return isRecord(rel) || isBackup(rel) || t.isExcluded(rel)
}

// isFileOfItsOwn reports whether there is a file at rel that no walk of the
// tree would miss: none of the folders it is in is a link.
func (t *Tree) isFileOfItsOwn(rel string) (bool, error) {
	folder, err := ownFolder(t.root, pathpkg.Dir(rel))
	if errors.Is(err, errNotOwn) || err == nil && !folder {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	st, err := os.Lstat(filepath.Join(t.root, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// A folder git tracks is another repository.
	return isFile(st.Mode()), nil
}

// isFile reports what a walk lists as a file: neither a folder nor something
// that is read by waiting for it, a pipe, a socket, a device.
func isFile(m fs.FileMode) bool {
	return m&(fs.ModeDir|fs.ModeNamedPipe|fs.ModeSocket|fs.ModeDevice) == 0
}

var errNotOwn = errors.New("is a link or not a folder")

// ownFolder reports whether the folder rel is there, and fails with errNotOwn
// when a link or a file stands for it or for one above it, up to root.
func ownFolder(root, rel string) (there bool, err error) {
	abs := root
	for _, name := range strings.Split(rel, "/") {
		if name == "." {
			continue
		}
		abs = filepath.Join(abs, name)
		st, err := os.Lstat(abs)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if isLink(abs, st) || !st.IsDir() {
			return false, fmt.Errorf("%s %w", name, errNotOwn)
		}
	}
	return true, nil
}

// isLink reports a symlink or a Windows junction. Not everything irregular is
// one: Windows calls a file kept in a cloud so too.
func isLink(abs string, st fs.FileInfo) bool {
	if st.Mode()&fs.ModeSymlink != 0 {
		return true
	}
	if st.Mode()&fs.ModeIrregular == 0 {
		return false
	}
	_, err := os.Readlink(abs)
	return err == nil
}

// forgetGone drops what is remembered of files that are no more. One that the
// rules of this view leave out is there still, and another view may ask of it.
func (t *Tree) forgetGone(onDisk map[string]bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for rel := range t.known {
		if onDisk[rel] {
			continue
		}
		if _, err := os.Lstat(filepath.Join(t.root, filepath.FromSlash(rel))); errors.Is(err, fs.ErrNotExist) {
			delete(t.known, rel)
		}
	}
}

func (t *Tree) isExcluded(rel string) bool {
	for _, e := range t.excluded {
		subject := rel
		if !strings.Contains(e, "/") {
			subject = pathpkg.Base(rel)
		}
		if ok, _ := pathpkg.Match(e, subject); ok || subject == e {
			return true
		}
	}
	return false
}

func (v *editedTree) Hash(ctx context.Context, path string) (string, error) {
	if e, ok := v.edits[path]; ok {
		if e.Deleted {
			return "", notThere(path)
		}
		return fsutil.ComputeSHA256(e.Content), nil
	}
	return v.tree.Hash(ctx, path)
}

func (v *editedTree) Read(ctx context.Context, path string) ([]byte, error) {
	if v.err != nil {
		return nil, v.err
	}
	if e, ok := v.edits[path]; ok {
		if e.Deleted {
			return nil, notThere(path)
		}
		return e.Content, nil
	}
	return v.tree.Read(ctx, path)
}

func notThere(path string) error {
	return &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
}

// Hash is of a path that Files gave. A link counts by where it leads: what is
// behind it is not this project's, or is counted in its own place.
func (t *Tree) Hash(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	abs := filepath.Join(t.root, filepath.FromSlash(path))
	st, err := os.Lstat(abs)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		if target, err := os.Readlink(abs); err == nil {
			return "link:" + target, nil
		}
		// Not a link after all: Windows calls a file kept in a cloud irregular.
		if !isFile(st.Mode()) {
			return "", notThere(path) // something else took its place since it was listed
		}
	}
	t.mu.Lock()
	k, ok := t.known[path]
	t.mu.Unlock()
	if ok && k.size == st.Size() && k.mtime.Equal(st.ModTime()) {
		return k.hash, nil
	}
	began := time.Now()
	hash, err := t.hashFile(abs)
	if err != nil {
		return "", err
	}
	if began.Sub(st.ModTime()) >= settled {
		t.mu.Lock()
		t.known[path] = stamp{size: st.Size(), mtime: st.ModTime(), hash: hash}
		t.mu.Unlock()
	}
	return hash, nil
}

// hashFile gives what fsutil.ComputeSHA256 gives for the content, without
// holding it.
func (t *Tree) hashFile(abs string) (string, error) {
	f, err := t.open(abs)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// Read is of a path a claim names, so it may not lead out of the project.
func (t *Tree) Read(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	abs := filepath.Join(t.root, filepath.FromSlash(path))
	if st, err := os.Stat(abs); err == nil && !isFile(st.Mode()) {
		return nil, notThere(path)
	}
	return fsutil.ReadInWorkspace(t.root, abs)
}
