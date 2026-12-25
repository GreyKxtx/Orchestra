// Package modelstats counts how often a person kept what a model wrote, in
// this project and on this computer only. A decision about one file is a line
// of a log; the log holds names and hashes, never a word of the conversation
// or of the code, and nothing here sends it anywhere.
package modelstats

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// MinTasks is how many tasks a model needs before its numbers say anything.
const MinTasks = 5

const (
	logRel  = ".orchestra/model_outcomes.jsonl"
	lockRel = logRel + ".lock"

	// foldedTasksPerLine keeps a damaged line from taking the whole past.
	foldedTasksPerLine = 200
)

// maxLogBytes is when the log is folded: its lines are replaced by what they
// come to.
var maxLogBytes int64 = 4 << 20

// Outcome is what became of an edit.
type Outcome string

const (
	Accepted Outcome = "accepted"
	Rejected Outcome = "rejected"
	Undone   Outcome = "undone" // a rewind took the edit back
	Redone   Outcome = "redone" // that rewind was itself undone
	Auto     Outcome = "auto"   // accepted with nobody asked
)

// Event is one decision about one version of one file. Session and Turn are
// those of the turn that made the version, whenever it was decided, and Path
// and Hash name it: the undoing of an accept has to carry the same ones.
type Event struct {
	At       time.Time `json:"at"`
	Session  string    `json:"session"`
	Turn     string    `json:"turn"`
	Provider string    `json:"provider"`
	Model    string    `json:"model"`
	Mode     string    `json:"mode"`
	Path     string    `json:"path"`
	Hash     string    `json:"hash"`
	Outcome  Outcome   `json:"outcome"`
}

func (e Event) check() error {
	switch e.Outcome {
	case Accepted, Rejected, Undone, Redone, Auto:
	default:
		return fmt.Errorf("unknown outcome %q", e.Outcome)
	}
	if e.Session == "" || e.Turn == "" || e.Path == "" || e.Hash == "" {
		return errors.New("an outcome needs its session, turn, path and hash")
	}
	return nil
}

// Append records decisions, all of them or, when one cannot be counted, none.
// One whose model has no name is left out: it would be counted for nobody.
func Append(root string, ev ...Event) error {
	var lines []byte
	for _, e := range ev {
		if strings.TrimSpace(e.Model) == "" {
			continue
		}
		if err := e.check(); err != nil {
			return fmt.Errorf("model outcomes: %w", err)
		}
		if e.At.IsZero() {
			e.At = time.Now()
		}
		e.At = e.At.UTC()
		line, err := json.Marshal(e)
		if err != nil {
			return fmt.Errorf("model outcomes: %w", err)
		}
		lines = append(append(lines, line...), '\n')
	}
	if len(lines) == 0 {
		return nil
	}
	path, unlock, err := lockLog(root)
	if err != nil {
		return fmt.Errorf("model outcomes: %w", err)
	}
	defer unlock()
	size, err := appendLines(path, lines)
	if err != nil {
		return fmt.Errorf("model outcomes: %w", err)
	}
	if size >= maxLogBytes {
		if err := fold(path); err != nil {
			return fmt.Errorf("model outcomes: %w", err)
		}
	}
	return nil
}

// lockLog takes the log's lock. Both files have to be the project's own: a
// lock is created where its name leads.
func lockLog(root string) (path string, unlock func(), err error) {
	path = filepath.Join(root, filepath.FromSlash(logRel))
	lock := filepath.Join(root, filepath.FromSlash(lockRel))
	for _, p := range []string{path, lock} {
		if err := fsutil.CheckWriteInWorkspace(root, p); err != nil {
			return "", nil, err
		}
	}
	unlock, err = fsutil.LockFile(lock)
	return path, unlock, err
}

// appendLines adds lines to the log and returns its size. A last line that a
// crash cut off is ended first, so it does not take the next one with it.
func appendLines(path string, lines []byte) (size int64, err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o600)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if st.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, st.Size()-1); err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
		if last[0] != '\n' {
			lines = append([]byte{'\n'}, lines...)
		}
	}
	_, err = f.Write(lines)
	return st.Size() + int64(len(lines)), err
}

// Summary is what is known of one model in this project.
type Summary struct {
	Provider, Model string
	// Tasks are the turns with an edit of this model that a person decided.
	Tasks              int
	Accepted, Rejected int // of the edits a person decided
	Auto               int
}

// Enough reports whether the numbers are worth showing.
func (s Summary) Enough() bool { return s.Tasks >= MinTasks }

// Read counts the log, one summary per model by name. A damaged line is
// passed over; no log is no summaries.
func Read(ctx context.Context, root string) ([]Summary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Asked before the lock, which would create the folder.
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(logRel))); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	path, unlock, err := lockLog(root)
	if err != nil {
		return nil, fmt.Errorf("model outcomes: %w", err)
	}
	data, err := os.ReadFile(path)
	unlock()
	if err != nil {
		return nil, fmt.Errorf("model outcomes: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	t, _ := parse(data)
	return t.summaries(), nil
}

type model struct{ provider, name string }

// state is where a version stands. A rewind does not replace the decision, it
// is laid over it: taken back, the edit is again what it was, accepted by a
// person or by nobody.
type state struct {
	decision Outcome // Accepted, Rejected or Auto
	undone   bool
}

// tally is the log worked out: per model and task, by their short names, the
// state of each version.
type tally map[model]map[string]map[string]state

func (t tally) version(m model, task, version string) (state, bool) {
	st, ok := t[m][task][version]
	return st, ok
}

func (t tally) set(m model, task, version string, st state) {
	if t[m] == nil {
		t[m] = map[string]map[string]state{}
	}
	if t[m][task] == nil {
		t[m][task] = map[string]state{}
	}
	t[m][task][version] = st
}

func (t tally) add(e Event) {
	m := model{e.Provider, e.Model}
	task, version := short(e.Session, e.Turn), short(e.Path, e.Hash)
	st, known := t.version(m, task, version)
	switch e.Outcome {
	case Undone, Redone:
		// With no decision on record there is nothing a rewind could change.
		if !known {
			return
		}
		st.undone = e.Outcome == Undone
	default:
		st = state{decision: e.Outcome}
	}
	t.set(m, task, version, st)
}

func (t tally) summaries() []Summary {
	var out []Summary
	for m, tasks := range t {
		s := Summary{Provider: m.provider, Model: m.name}
		for _, versions := range tasks {
			decided := false
			for _, st := range versions {
				switch {
				case st.decision == Auto:
					s.Auto++
					continue
				case st.decision == Accepted && !st.undone:
					s.Accepted++
				default:
					s.Rejected++
				}
				decided = true
			}
			if decided {
				s.Tasks++
			}
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Summary) int {
		return cmp.Or(cmp.Compare(a.Provider, b.Provider), cmp.Compare(a.Model, b.Model))
	})
	return out
}

// short names a pair in eleven characters: enough to know it again.
func short(a, b string) string {
	sum := sha256.Sum256([]byte(a + "\x00" + b))
	return base64.RawURLEncoding.EncodeToString(sum[:8])
}

// foldedLine is many decisions of one model. Bare totals would not do: a
// rewind of an old edit, a repeat, another file decided in an old turn would
// each be counted wrong from then on. So a fold keeps, per task, which
// versions were decided and how, by their short names.
type foldedLine struct {
	Provider string              `json:"provider"`
	Model    string              `json:"model"`
	Folded   map[string][]string `json:"folded"` // task → a letter and a version
}

// foldedLetters are the states as a folded line writes them, a capital for one
// that is undone.
var foldedLetters = map[Outcome]string{Accepted: "a", Rejected: "r", Auto: "o"}

func (st state) letter() string {
	l := foldedLetters[st.decision]
	if st.undone {
		return strings.ToUpper(l)
	}
	return l
}

func stateOf(letter string) (state, bool) {
	for o, l := range foldedLetters {
		if strings.EqualFold(l, letter) {
			return state{decision: o, undone: l != letter}, true
		}
	}
	return state{}, false
}

// parse works out a log, and says how much of it is not folded yet. The order
// of the lines decides, not their time: a clock can go back.
func parse(data []byte) (t tally, loose int64) {
	t = tally{}
	for line := range bytes.Lines(data) {
		var l struct {
			Event
			Folded map[string][]string `json:"folded"`
		}
		err := json.Unmarshal(line, &l)
		if err != nil || l.Folded == nil {
			loose += int64(len(line))
		}
		if err != nil || l.Model == "" {
			continue
		}
		if l.Folded == nil {
			if l.check() == nil {
				t.add(l.Event)
			}
			continue
		}
		for task, versions := range l.Folded {
			for _, v := range versions {
				if v == "" {
					continue
				}
				if st, ok := stateOf(v[:1]); ok {
					t.set(model{l.Provider, l.Model}, task, v[1:], st)
				}
			}
		}
	}
	return t, loose
}

// fold replaces the log by what its lines come to, unless most of it is folded
// already: then there is little to win, and it would be written anew at every
// decision. Caller holds the log's lock.
func fold(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	t, loose := parse(data)
	if loose < maxLogBytes/2 {
		return nil
	}
	folded, err := t.lines()
	if err != nil {
		return err
	}
	return fsutil.AtomicWriteFile(path, folded, 0o600)
}

func (t tally) lines() ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	for m, tasks := range t {
		line := foldedLine{Provider: m.provider, Model: m.name, Folded: map[string][]string{}}
		for task, versions := range tasks {
			for version, st := range versions {
				line.Folded[task] = append(line.Folded[task], st.letter()+version)
			}
			if len(line.Folded) == foldedTasksPerLine {
				if err := enc.Encode(line); err != nil {
					return nil, err
				}
				line.Folded = map[string][]string{}
			}
		}
		if len(line.Folded) > 0 {
			if err := enc.Encode(line); err != nil {
				return nil, err
			}
		}
	}
	return out.Bytes(), nil
}
