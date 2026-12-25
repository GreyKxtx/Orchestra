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

	mu    sync.Mutex
	known map[string]stamp
}

type stamp struct {
	size  int64
	mtime time.Time
	hash  string
}

// OpenTree is the project at root without excludeDirs, the project's
// exclude_dirs: a name leaves out what is called so anywhere, a path that place.
func OpenTree(root string, excludeDirs []string) *Tree {
	t := &Tree{root: root, open: os.Open, known: map[string]stamp{}}
	for _, e := range excludeDirs {
		e = strings.Trim(filepath.ToSlash(strings.TrimSpace(e)), "/")
		if e != "" && !strings.HasPrefix(e, "!") {
			t.excluded = append(t.excluded, e)
		}
	}
	return t
}

// With is the project with edits over the disk. An edit of what is left out of
// the project is left out as well, before it is accepted as after.
func (t *Tree) With(edits []Edit) View {
	v := &editedTree{tree: t, edits: make(map[string]Edit, len(edits))}
	for _, e := range edits {
		p := filepath.ToSlash(e.Path)
		if !fs.ValidPath(p) || p == "." {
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
		if d.IsDir() || d.Type()&(fs.ModeNamedPipe|fs.ModeSocket|fs.ModeDevice) != 0 {
			return nil
		}
		if _, edited := v.edits[rel]; !edited {
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for rel, e := range v.edits {
		if !e.Deleted && !t.leftOutWithParents(rules, rel) {
			out = append(out, rel)
		}
	}
	slices.Sort(out)
	return out, nil
}

// leftOut reports a file or folder that is not the project's code, its folder
// being so.
func (t *Tree) leftOut(rules *gitignore.Tree, rel string, isDir bool) bool {
	return isRecord(rel) || t.isExcluded(rel) || rules.Ignored(rel, isDir)
}

func (t *Tree) leftOutWithParents(rules *gitignore.Tree, rel string) bool {
	for i, r := range rel {
		if r == '/' && t.isExcluded(rel[:i]) {
			return true
		}
	}
	return t.leftOut(rules, rel, false)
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
	return fsutil.ReadInWorkspace(t.root, filepath.Join(t.root, filepath.FromSlash(path)))
}
