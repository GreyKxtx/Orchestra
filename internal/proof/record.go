package proof

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Result is how a run of a claim ended.
type Result string

const (
	Passed Result = "passed"
	Failed Result = "failed"
	NotRun Result = "not_run" // refused, nobody to ask: it says nothing of the code
)

// Person is Record.ConfirmedBy of what a person looked at.
const Person = "person"

// Record is one run of a claim on this computer, or for a shot or a place what
// it showed when it was attached. A person's confirmation is a record with the
// CodeDigest of the one they looked at: a picture is of the code it was taken
// of, not of the code there is when it is confirmed. The core alone writes it.
type Record struct {
	Task        string    `json:"task"`
	Item        string    `json:"item"`
	Claim       string    `json:"claim"` // Claim.Digest
	Result      Result    `json:"result"`
	Reason      string    `json:"reason,omitempty"`
	Output      string    `json:"output,omitempty"` // a file under .orchestra/proofs; the store names it
	ExitCode    int       `json:"exit_code"`
	CodeDigest  string    `json:"code_digest,omitempty"`
	Commit      string    `json:"commit,omitempty"`
	ConfirmedBy string    `json:"confirmed_by,omitempty"` // Person for a shot or a place
	At          time.Time `json:"at"`
}

// namedFiles is how many files a reason names.
const namedFiles = 5

// Measured settles which code the run speaks of, from the code before it and
// after. A run during which the code changed speaks of neither: it is recorded
// stale, stays so if the code is put back, and its reason names the files.
func (r *Record) Measured(before, after Code) {
	r.CodeDigest = ""
	var why string
	changed := Changed(before, after)
	switch {
	case len(before.missing) > 0:
		why = "not in the project, or not there once: " + strings.Join(before.missing, ", ")
	case len(changed) > namedFiles:
		why = fmt.Sprintf("the code changed during the run: %s and %d more", strings.Join(changed[:namedFiles], ", "), len(changed)-namedFiles)
	case len(changed) > 0:
		why = "the code changed during the run: " + strings.Join(changed, ", ")
	default:
		r.CodeDigest = after.Digest()
		return
	}
	if r.Reason != "" {
		why = r.Reason + "; " + why
	}
	r.Reason = why
}

// Status is what an item shows.
type Status string

const (
	StatusNone      Status = "none"      // nothing to check it by
	StatusUnchecked Status = "unchecked" // not checked here
	StatusWaiting   Status = "waiting"   // for a person to look
	StatusPassed    Status = "passed"
	StatusFailed    Status = "failed"
	StatusNotRun    Status = "not_run"
	StatusStale     Status = "stale" // the code is no longer the one that was checked
)

// StatusOf works out an item's status from its claim, the last record of this
// computer and the code as it is now (CodeDigest; empty when it is not known).
// Nothing else counts: a word in the task's file is not a record.
func StatusOf(c *Claim, r *Record, codeNow string) Status {
	if c == nil {
		return StatusNone
	}
	if r == nil || r.Claim != c.Digest() {
		return StatusUnchecked
	}
	var status Status
	switch r.Result {
	case Passed:
		status = StatusPassed
	case Failed:
		status = StatusFailed
	case NotRun:
		return StatusNotRun
	default:
		return StatusUnchecked
	}
	// Asked first: a picture of code that has changed is not worth a look.
	if codeNow == "" || r.CodeDigest != codeNow {
		return StatusStale
	}
	if c.byPerson() && r.ConfirmedBy != Person {
		return StatusWaiting
	}
	return status
}

const (
	proofsRel = ".orchestra/proofs"
	runsName  = "runs.json"
	outputExt = ".txt"

	// KeptRuns is how many runs of an item are kept, with their output.
	KeptRuns = 10
	// OutputLimit is how much of a run's output is kept, its beginning and end.
	OutputLimit = 256 << 10
)

// Store keeps the records of a project under .orchestra/proofs.
type Store struct {
	root, project string
}

// runsFile is an item's file. Project is the folder the runs were made in: with
// records that came along in a clone or a copy nothing was checked here.
type runsFile struct {
	Project string   `json:"project"`
	Task    string   `json:"task"`
	Item    string   `json:"item"`
	Runs    []Record `json:"runs"` // the newest last
}

// OpenStore is the store of the project at root. It writes nothing.
func OpenStore(root string) (*Store, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("proofs: the workspace root is empty")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("proofs: %w", err)
	}
	// However the root is reached, it is one folder.
	real, err := fsutil.RealPath(abs)
	if err != nil {
		return nil, fmt.Errorf("proofs: %w", err)
	}
	project, err := fsutil.ComputeProjectID(real)
	if err != nil {
		return nil, fmt.Errorf("proofs: %w", err)
	}
	return &Store{root: abs, project: project}, nil
}

// itemDir names an item's folder. A task and its items are named by whoever
// wrote the task, so their names are not made into paths.
func itemDir(task, item string) string {
	h := sha256.New()
	addPart(h, task)
	addPart(h, item)
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func (s *Store) abs(rel ...string) string {
	return filepath.Join(s.root, filepath.FromSlash(proofsRel), filepath.FromSlash(pathpkg.Join(rel...)))
}

// lock keeps the store's writers and readers apart, those of another process
// included: replacing a file is not seen as one step on every system.
func (s *Store) lock() (func(), error) {
	path := s.abs(".lock")
	if err := fsutil.CheckWriteInWorkspace(s.root, path); err != nil {
		return nil, err
	}
	return fsutil.LockFile(path)
}

// Put records a run, the newest of its item from now on, and keeps the
// beginning and the end of its output. It names Record.Output itself.
func (s *Store) Put(r Record, output []byte) error {
	if r.Task == "" || r.Item == "" || r.Claim == "" {
		return errors.New("proofs: a record needs its task, item and claim")
	}
	switch r.Result {
	case Passed, Failed, NotRun:
	default:
		return fmt.Errorf("proofs: unknown result %q", r.Result)
	}
	unlock, err := s.lock()
	if err != nil {
		return fmt.Errorf("proofs: %w", err)
	}
	defer unlock()
	if err := s.put(r, output); err != nil {
		return fmt.Errorf("proofs: %w", err)
	}
	return nil
}

func (s *Store) put(r Record, output []byte) error {
	// A project whose own .gitignore does not name .orchestra would commit them.
	if _, err := os.Lstat(s.abs(".gitignore")); errors.Is(err, fs.ErrNotExist) {
		if err := s.write([]byte("*\n"), ".gitignore"); err != nil {
			return err
		}
	}
	dir := itemDir(r.Task, r.Item)
	file, err := s.runs(r.Task, r.Item)
	if err != nil {
		return err
	}
	r.Output = ""
	if len(output) > 0 {
		// The output comes first: a record never names one that is not there.
		r.Output = pathpkg.Join(dir, strings.ToLower(rand.Text())+outputExt)
		if err := s.write(cut(output, OutputLimit), r.Output); err != nil {
			return err
		}
	}
	file.Runs = append(file.Runs, r)
	if extra := len(file.Runs) - KeptRuns; extra > 0 {
		file.Runs = file.Runs[extra:]
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	if err := s.write(append(data, '\n'), dir, runsName); err != nil {
		return err
	}
	s.dropOutputs(dir, file.Runs)
	return nil
}

func (s *Store) write(data []byte, rel ...string) error {
	path := s.abs(rel...)
	if err := fsutil.CheckWriteInWorkspace(s.root, path); err != nil {
		return err
	}
	return fsutil.AtomicWriteFile(path, data, 0o600)
}

// dropOutputs removes the outputs no kept run names. One that stays behind is
// removed with the next run.
func (s *Store) dropOutputs(dir string, runs []Record) {
	named := map[string]bool{}
	for _, r := range runs {
		named[pathpkg.Base(r.Output)] = true
	}
	entries, err := os.ReadDir(s.abs(dir))
	if err != nil {
		return
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), outputExt) && !named[e.Name()] {
			_ = os.Remove(s.abs(dir, e.Name()))
		}
	}
}

// runs reads an item's file. One that is missing, damaged or from another place
// has no runs. Caller holds the lock.
func (s *Store) runs(task, item string) (runsFile, error) {
	none := runsFile{Project: s.project, Task: task, Item: item}
	data, err := fsutil.ReadInWorkspace(s.root, s.abs(itemDir(task, item), runsName))
	if errors.Is(err, fs.ErrNotExist) {
		return none, nil
	}
	if err != nil {
		return none, err
	}
	var file runsFile
	if json.Unmarshal(data, &file) != nil || file.Project != s.project || file.Task != task || file.Item != item {
		return none, nil
	}
	return file, nil
}

// Latest is the last run of an item recorded here.
func (s *Store) Latest(task, item string) (*Record, bool) {
	// Asked before the lock, which would create the folder.
	if _, err := os.Lstat(s.abs(itemDir(task, item), runsName)); err != nil {
		return nil, false
	}
	unlock, err := s.lock()
	if err != nil {
		return nil, false
	}
	defer unlock()
	file, err := s.runs(task, item)
	if err != nil || len(file.Runs) == 0 {
		return nil, false
	}
	r := file.Runs[len(file.Runs)-1]
	if r.Task != task || r.Item != item {
		return nil, false
	}
	return &r, true
}

// Output is what is kept of a run's output; fs.ErrNotExist once newer runs
// have pushed it out.
func (s *Store) Output(r Record) ([]byte, error) {
	if r.Output == "" {
		return nil, nil
	}
	name := pathpkg.Base(r.Output)
	if r.Output != pathpkg.Join(itemDir(r.Task, r.Item), name) || !strings.HasSuffix(name, outputExt) {
		return nil, fmt.Errorf("proofs: %q is not an output of this item", r.Output)
	}
	data, err := fsutil.ReadInWorkspace(s.root, s.abs(r.Output))
	if err != nil {
		return nil, fmt.Errorf("proofs: %w", err)
	}
	return data, nil
}

// cut keeps the beginning and the end of an output within limit bytes, and says
// between them how much is not there. No letter is cut in two.
func cut(output []byte, limit int) []byte {
	if len(output) <= limit {
		return output
	}
	const line = "\n… %d bytes left out …\n"
	half := (limit - len(fmt.Sprintf(line, len(output)))) / 2
	head, tail := half, len(output)-half
	for i := 0; i < utf8.UTFMax-1 && head > 0 && !utf8.RuneStart(output[head]); i++ {
		head--
	}
	for i := 0; i < utf8.UTFMax-1 && tail < len(output) && !utf8.RuneStart(output[tail]); i++ {
		tail++
	}
	out := append([]byte(nil), output[:head]...)
	out = fmt.Appendf(out, line, tail-head)
	return append(out, output[tail:]...)
}
