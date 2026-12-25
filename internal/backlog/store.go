package backlog

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// LocalDir is where the tasks are until a person chooses another place, and
// where they stay when they are only for this computer.
const LocalDir = ".orchestra/tasks"

// Options are the project and its settings.
type Options struct {
	Root string
	// Dir answers with backlog.dir as it is saved now, on the disk and not in
	// the settings a window read when it opened; "" is LocalDir, and so is a nil
	// Dir. The store asks it under its lock, before every reading and every
	// change: another window may have moved the tasks a moment ago, and what
	// went by the old answer would work on a folder they have left. It must not
	// call the store.
	Dir func() (string, error)
	// Prefix of the settings; an empty one is worked out (Store.Prefix).
	Prefix string
	// Memory is the full path of the file with what this computer remembers of
	// the project's tasks (memory). It must be the user's own, one for a
	// project, and outside of the project: a file in there comes with a clone,
	// and would vouch for tasks nobody here has looked at. Without it every
	// method is ErrNoMemory.
	Memory string
}

// ErrNoMemory: Options.Memory is not a full path.
var ErrNoMemory = errors.New("the backlog store was not told where its memory is")

// Store keeps the tasks of one project. Several stores, in several processes,
// may work on one project: every change is made under a lock on what is in the
// file at that moment. Reading leaves nothing on the disk. The locks are told
// in memory.go.
type Store struct {
	root, prefix, memory string
	dir                  func() (string, error)
}

// Open does not touch the disk. A Dir that CheckDir refuses is the error of
// every method.
func Open(o Options) *Store {
	s := &Store{root: o.Root, dir: o.Dir, memory: o.Memory, prefix: asciiUpper(strings.TrimSpace(o.Prefix))}
	if s.dir == nil {
		s.dir = func() (string, error) { return LocalDir, nil }
	}
	return s
}

// Listing is every task of the project.
type Listing struct {
	Tasks    []Row // by prefix, then by number
	Foreign  int   // what else is in the folder, and not touched
	Problems []Problem
}

// Problem is a file with a task's name that cannot be shown as one.
type Problem struct{ File, Why string }

// Why a file is a Problem.
const (
	ProblemTooLarge   = "too_large"  // over MaxFile
	ProblemUnreadable = "unreadable" // the system did not give it
	ProblemDuplicate  = "duplicate"  // another file, in other letters, has the same id
)

func (s *Store) List(ctx context.Context) (Listing, error) {
	var out Listing
	err := s.reading(ctx, func(dir string) error {
		f, err := s.scan(ctx, dir)
		if err != nil {
			return err
		}
		out = Listing{Foreign: f.foreign, Problems: f.problems}
		mem, _ := s.loadMemory() // unreadable, it is as good as none: every task asks to be looked at
		for _, t := range f.ours {
			out.Tasks = append(out.Tasks, row(t.task, mem))
		}
		return nil
	})
	if err != nil {
		return Listing{}, err
	}
	return out, nil
}

// Get returns fs.ErrNotExist for an id that has no file of ours.
func (s *Store) Get(id string) (Row, error) {
	var out Row
	ctx := context.Background()
	err := s.reading(ctx, func(dir string) error {
		t, err := s.find(ctx, dir, id)
		if err != nil {
			return err
		}
		mem, _ := s.loadMemory()
		out = row(t.task, mem)
		return nil
	})
	return out, err
}

// Add writes a new task. The number is the store's to give, whatever ID says;
// an empty State is StateInbox and an empty Created today.
func (s *Store) Add(t Task) (Row, error) {
	if t.State == "" {
		t.State = StateInbox
	}
	if t.Created == "" {
		t.Created = today()
	}
	if t.Closed = ""; t.State == StateDone {
		t.Closed = today()
	}
	t.From = oneLine(t.From)
	t, err := checkTask(t)
	if err != nil {
		return Row{}, err
	}
	mem, dir, unlock, err := s.lock()
	if err != nil {
		return Row{}, err
	}
	defer unlock()

	f, err := s.scan(context.Background(), dir)
	if err != nil {
		return Row{}, err
	}
	prefix, err := s.prefixAmong(f)
	if err != nil {
		return Row{}, err
	}
	n := mem.highest(prefix)
	for _, name := range f.names {
		if p, taken := splitID(idOfFile(name)); p == prefix {
			n = max(n, taken)
		}
	}
	for {
		if n++; n > maxNumber {
			return Row{}, fmt.Errorf("%w: there are no numbers left after %s-%d; another prefix in the settings begins anew", ErrInvalid, prefix, maxNumber)
		}
		t.ID = prefix + "-" + strconv.Itoa(n)
		data := New(t, langOf(t.Title))
		made, err := Parse(t.ID+".md", data)
		if err != nil {
			return Row{}, err
		}
		if made.Broken != "" {
			return Row{}, errLayout
		}
		// The memory first: stopped in between, a number is skipped and no task
		// looks accepted that was not.
		mem.used(t.ID)
		mem.Seen[t.ID] = made.Hash
		if err := s.saveMemory(mem); err != nil {
			return Row{}, err
		}
		err = s.create(filepath.Join(dir, t.ID+".md"), data, newMode)
		if errors.Is(err, fs.ErrExist) {
			continue // made by somebody who does not know of the lock
		}
		if err != nil {
			// The number stays used; that the save fails too changes nothing.
			delete(mem.Seen, t.ID)
			_ = s.saveMemory(mem)
			return Row{}, err
		}
		// Only now: a task that was not made has taken nothing from a document.
		// Not saved, the key is still in the task, and Delete records it.
		if mem.imported(t.From) {
			_ = s.saveMemory(mem)
		}
		return Row{Task: made}, nil
	}
}

// Update makes the edit in the task's file. With a hash, a file that is
// another by now is ErrStale; without one the edit is made in what is there.
func (s *Store) Update(id, hash string, e Edit) (Row, error) {
	return s.change(id, hash, func(data []byte) ([]byte, error) { return Apply(data, e) }, false)
}

// Seen records that a person has looked at the task as it is under hash, and
// takes off the marks of somebody else's text. Only a person's own action may
// lead here.
func (s *Store) Seen(id, hash string) error {
	if hash == "" {
		return fmt.Errorf("%w: no hash says what was looked at", ErrStale)
	}
	_, err := s.change(id, hash, clearOutside, true)
	return err
}

func (s *Store) change(id, hash string, edit func([]byte) ([]byte, error), accepted bool) (Row, error) {
	mem, dir, unlock, err := s.lock()
	if err != nil {
		return Row{}, err
	}
	defer unlock()
	f, err := s.findForChange(dir, id, hash)
	if err != nil {
		return Row{}, err
	}
	data, err := edit(f.data)
	if err != nil {
		return Row{}, err
	}
	after, err := Parse(f.name, data)
	if err != nil {
		return Row{}, err
	}
	before := mem.clone()
	if accepted || mem.Seen[id] == f.task.Hash {
		mem.Seen[id] = after.Hash
	}
	if mem.Seen[id] != before.Seen[id] {
		// The memory first, as in Add: stopped in between, the task asks to be
		// looked at once more.
		if err := s.saveMemory(mem); err != nil {
			return Row{}, err
		}
	}
	if !bytes.Equal(data, f.data) {
		if err := s.write(filepath.Join(dir, f.name), data); err != nil {
			_ = s.saveMemory(before)
			return Row{}, err
		}
	}
	return row(after, mem), nil
}

// Delete removes the task's file. Its number is not given out again.
func (s *Store) Delete(id, hash string) error {
	mem, dir, unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	f, err := s.findForChange(dir, id, hash)
	if err != nil {
		return err
	}
	// The file may have come with a pull, and then the number is news here.
	mem.used(id)
	before := mem.clone()
	mem.imported(f.task.From)
	delete(mem.Seen, id)
	path := filepath.Join(dir, f.name)
	if err := fsutil.CheckWriteInWorkspace(s.root, path); err != nil {
		return err
	}
	if err := s.saveMemory(mem); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		_ = s.saveMemory(before)
		return err
	}
	return nil
}

// Prefix is the one the next task gets: that of the settings, or the one most
// tasks here have, or one made of the project's name.
func (s *Store) Prefix() (string, error) {
	var out string
	ctx := context.Background()
	err := s.reading(ctx, func(dir string) error {
		f, err := s.scan(ctx, dir)
		if err != nil {
			return err
		}
		out, err = s.prefixAmong(f)
		return err
	})
	return out, err
}

func (s *Store) prefixAmong(f folder) (string, error) {
	if s.prefix != "" {
		if !ValidID(s.prefix + "-1") {
			return "", fmt.Errorf("%w: %q is not a prefix; it takes 2 to 10 Latin letters and digits and begins with a letter", ErrInvalid, s.prefix)
		}
		return s.prefix, nil
	}
	count := map[string]int{}
	best := ""
	for _, t := range f.ours { // sorted, so that of two the first in the alphabet stays
		p, _ := splitID(t.task.ID)
		if count[p]++; best == "" || count[p] > count[best] {
			best = p
		}
	}
	if best != "" {
		return best, nil
	}
	abs, err := filepath.Abs(s.root)
	if err != nil {
		return "", err
	}
	return PrefixFor(filepath.Base(abs)), nil
}

// PrefixFor makes a prefix of a project's name: the first three letters of its
// first word that has two Latin letters in a row, or TASK.
func PrefixFor(projectName string) string {
	for _, word := range strings.FieldsFunc(asciiUpper(projectName), func(r rune) bool { return r < 'A' || r > 'Z' }) {
		if len(word) >= 2 {
			return word[:min(3, len(word))]
		}
	}
	return "TASK"
}

// Imported are the keys of everything taken from documents: by a task that is
// there, whoever added it, or by one added here and deleted since.
func (s *Store) Imported(ctx context.Context) (map[string]bool, error) {
	l, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	mem, _ := s.loadMemory()
	for _, key := range mem.Imported {
		out[key] = true
	}
	for _, t := range l.Tasks {
		if key := importKey(t.From); key != "" {
			out[key] = true
		}
	}
	return out, nil
}

const maxNumber = 999999

func splitID(id string) (prefix string, n int) {
	if !ValidID(id) {
		return "", 0
	}
	prefix, digits, _ := strings.Cut(id, "-")
	n, _ = strconv.Atoi(digits) // at most six digits
	return prefix, n
}

func row(t Task, mem memory) Row {
	return Row{Task: t, ChangedOutside: mem.Seen[t.ID] != t.Hash}
}

// file is a task with the bytes it was read from.
type file struct {
	name string
	data []byte
	task Task
	mode fs.FileMode
}

// folder is what is in the folder of tasks.
type folder struct {
	names    []string // everything, foreign files and folders too
	ours     []file   // by prefix, then by number
	foreign  int
	problems []Problem
}

// folder is the absolute path of the tasks, asked and checked anew each time:
// another window may have moved them, and a link may have taken the place of
// what was there. An answer from before the lock is worth nothing under it.
func (s *Store) folder() (string, error) {
	dir, err := s.dir()
	if err != nil {
		return "", err
	}
	if dir == "" {
		dir = LocalDir
	}
	dir, err = CheckDir(s.root, dir)
	if err != nil {
		return "", err
	}
	return s.path(dir), nil
}

func (s *Store) scan(ctx context.Context, dir string) (folder, error) {
	var f folder
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	// Opening a file costs far more than reading it here, a scanner of viruses
	// looks at each: several at once keep a long list quick.
	files, errs := make([]file, len(entries)), make([]error, len(entries))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(readers, len(entries)) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(entries) && ctx.Err() == nil; i = int(next.Add(1)) - 1 {
				files[i], errs[i] = s.read(ctx, dir, entries[i])
			}
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return folder{}, err
	}
	for i, e := range entries {
		if isLeftover(e) {
			continue
		}
		f.names = append(f.names, e.Name())
		t, err := files[i], errs[i]
		switch {
		case err == nil:
			f.ours = append(f.ours, t)
		case errors.Is(err, ErrForeign):
			f.foreign++
		case errors.Is(err, ErrTooLarge):
			f.problems = append(f.problems, Problem{e.Name(), ProblemTooLarge})
		case errors.Is(err, fs.ErrNotExist): // deleted since the folder was read
		default:
			f.problems = append(f.problems, Problem{e.Name(), ProblemUnreadable})
		}
	}
	slices.SortStableFunc(f.ours, func(a, b file) int {
		ap, an := splitID(a.task.ID)
		bp, bn := splitID(b.task.ID)
		// ORC-1.md before orc-1.md, where a system can hold both.
		return cmp.Or(cmp.Compare(ap, bp), cmp.Compare(an, bn), cmp.Compare(a.name, b.name))
	})
	f.ours = slices.CompactFunc(f.ours, func(a, b file) bool {
		same := a.task.ID == b.task.ID
		if same {
			f.problems = append(f.problems, Problem{b.name, ProblemDuplicate})
		}
		return same
	})
	return f, nil
}

// read reads one entry of the folder. Only a plain file is ours: a link would
// be replaced by the first edit, and what it leads to is somebody else's.
func (s *Store) read(ctx context.Context, dir string, e fs.DirEntry) (file, error) {
	if !IsTaskFileName(e.Name()) || !e.Type().IsRegular() {
		return file{}, ErrForeign
	}
	data, err := s.readFile(ctx, filepath.Join(dir, e.Name()))
	if err != nil {
		return file{}, err
	}
	if err := ctx.Err(); err != nil {
		return file{}, err
	}
	t, err := Parse(e.Name(), data)
	mode := newMode
	if st, err := e.Info(); err == nil {
		mode = st.Mode().Perm()
	}
	return file{e.Name(), data, t, mode}, err
}

// readFile gives fs.ErrNotExist only for a file that is not there; on Windows
// one that is being replaced cannot be opened for a moment. Of a file over
// MaxFile it gives the beginning and one byte more than the limit: enough for
// Parse to tell whose it is and to refuse it, whatever its size.
func (s *Store) readFile(ctx context.Context, path string) ([]byte, error) {
	return readPatiently(ctx, path, func() ([]byte, error) { return s.readHead(path) })
}

func readPatiently(ctx context.Context, path string, read func() ([]byte, error)) ([]byte, error) {
	var err error
	for attempt := range readAttempts {
		if attempt > 0 {
			time.Sleep(readPause)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var data []byte
		if data, err = read(); err == nil {
			return data, nil
		}
		if _, gone := os.Lstat(path); errors.Is(gone, fs.ErrNotExist) {
			return nil, gone
		}
	}
	if errors.Is(err, fs.ErrNotExist) { // though it is there; nobody is to take it for missing
		return nil, fmt.Errorf("%s cannot be read: %v", filepath.Base(path), err)
	}
	return nil, fmt.Errorf("%s cannot be read: %w", filepath.Base(path), err)
}

func (s *Store) readHead(path string) ([]byte, error) {
	root, err := filepath.Abs(s.root)
	if err != nil {
		return nil, err
	}
	if path, err = filepath.Abs(path); err != nil {
		return nil, err
	}
	return readInside(root, path, MaxFile)
}

// readInside is fsutil.ReadInWorkspace with an end, limit and one byte more:
// the path, its links resolved, must lead inside root. Both are full paths.
func readInside(root, path string, limit int64) ([]byte, error) {
	abs, _, err := fsutil.ResolveInWorkspace(root, path)
	if errors.Is(err, fsutil.ErrOutsideWorkspace) {
		return nil, fsutil.ErrOutsideWorkspace // without the full path, which a client would show
	}
	if err != nil {
		return nil, err
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, limit+1))
}

const (
	readers      = 16
	readAttempts = 4
	readPause    = 10 * time.Millisecond
)

// find goes by the names that are in the folder: where letters differ in case,
// asking for ORC-12.md would find orc-12.md on one system and not on another.
func (s *Store) find(ctx context.Context, dir, id string) (file, error) {
	none := fmt.Errorf("backlog task %q: %w", id, fs.ErrNotExist)
	if !ValidID(id) {
		return file{}, none
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return file{}, none
	}
	if err != nil {
		return file{}, err
	}
	for _, e := range entries { // sorted: ORC-12.md comes before orc-12.md
		if idOfFile(e.Name()) != id {
			continue
		}
		t, err := s.read(ctx, dir, e)
		if errors.Is(err, ErrForeign) || errors.Is(err, fs.ErrNotExist) {
			continue
		}
		return t, err
	}
	return file{}, none
}

func (s *Store) findForChange(dir, id, hash string) (file, error) {
	f, err := s.find(context.Background(), dir, id)
	if err != nil {
		return f, err
	}
	if hash != "" && hash != f.task.Hash {
		return f, fmt.Errorf("%w: %s is not the file it was", ErrStale, id)
	}
	if f.task.Broken != "" {
		return f, fmt.Errorf("%w: %s (%s)", ErrReadOnly, id, f.task.Broken)
	}
	return f, nil
}

const newMode fs.FileMode = 0o644

// write replaces a file that is there and leaves it the mode its owner gave it.
func (s *Store) write(path string, data []byte) error {
	if err := fsutil.CheckWriteInWorkspace(s.root, path); err != nil {
		return err
	}
	return fsutil.AtomicWriteFile(path, data, modeOf(path))
}

func modeOf(path string) fs.FileMode {
	if st, err := os.Stat(path); err == nil {
		return st.Mode().Perm()
	}
	return newMode
}

// leftoverRe is what a file is written into before it gets its name: by create
// and by fsutil.AtomicWriteFile, or by the second for the first.
var leftoverRe = regexp.MustCompile(`^(.+\.md)(?:\.tmp-[0-9]+){1,2}$`)

func isLeftover(e fs.DirEntry) bool {
	m := leftoverRe.FindStringSubmatch(e.Name())
	return m != nil && e.Type().IsRegular() && idOfFile(m[1])+".md" == m[1]
}

// sweep removes what a write that was cut short has left in the folder. The
// caller holds the lock, so nobody is writing now.
func (s *Store) sweep(dir string) {
	entries, _ := os.ReadDir(dir) // a folder that cannot be read is the caller's to report
	for _, e := range entries {
		if isLeftover(e) {
			_ = os.Remove(filepath.Join(dir, e.Name())) // in use for a moment, it goes next time
		}
	}
}

// linkFile is a variable so that a test can be a disk without hard links.
var linkFile = os.Link

// create makes a file that is not there yet, or gives fs.ErrExist. The name
// appears with the whole file under it: a link, unlike a renaming, does not
// replace what has the name. Where a disk has no links the name is taken first,
// and a stop right then leaves an empty file (see Move).
func (s *Store) create(path string, data []byte, mode fs.FileMode) error {
	if err := fsutil.CheckWriteInWorkspace(s.root, path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if _, err := os.Lstat(path); err == nil {
		return &fs.PathError{Op: "create", Path: filepath.Base(path), Err: fs.ErrExist}
	}
	whole := path + ".tmp-" + strconv.Itoa(os.Getpid())
	if err := fsutil.AtomicWriteFile(whole, data, mode); err != nil {
		return err
	}
	defer func() { _ = os.Remove(whole) }()
	err := linkFile(whole, path)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return err
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := fsutil.AtomicWriteFile(path, data, mode); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}
