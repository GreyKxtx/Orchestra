package proof

import (
	"crypto/hmac"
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
	"regexp"
	"slices"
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
	Task   string `json:"task"`
	Item   string `json:"item"`
	Claim  string `json:"claim"` // Claim.Digest
	Result Result `json:"result"`
	Reason string `json:"reason,omitempty"`
	Output string `json:"output,omitempty"` // a file under .orchestra/proofs; the store names it
	// OutputDigest is of the text kept in that file, named by the store as well.
	// The record is signed and the file is not.
	OutputDigest string    `json:"output_digest,omitempty"`
	ExitCode     int       `json:"exit_code"`
	CodeDigest   string    `json:"code_digest,omitempty"`
	Commit       string    `json:"commit,omitempty"`
	ConfirmedBy  string    `json:"confirmed_by,omitempty"` // Person for a shot or a place
	At           time.Time `json:"at"`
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
	case len(before.files) == 0:
		why = "the project has no code to check"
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

// minKey is the shortest key that is worth signing with.
const minKey = 16

// outputName is the only form of name the store gives an output, and so the
// only one it deletes.
var outputName = regexp.MustCompile(`^[a-z2-7]{26}\.txt$`)

// Store keeps the records of a project under .orchestra/proofs. That folder can
// come with a project, or be written by a command, so each record is signed:
// one that this computer's core did not make for this item of this project, or
// that was changed since, is no record.
type Store struct {
	root, project string
	key           []byte
}

// runsFile is an item's file.
type runsFile struct {
	Runs []signedRecord `json:"runs"` // the newest last
}

type signedRecord struct {
	Record
	Signature string `json:"signature"`
}

// OpenStore is the store of the project at root. It writes nothing. key signs
// the records: random bytes, one key for this computer, kept outside of any
// project. With another key the records made so far are none.
func OpenStore(root string, key []byte) (*Store, error) {
	if len(key) < minKey {
		return nil, fmt.Errorf("proofs: a key of at least %d bytes is needed to sign the records", minKey)
	}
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
	return &Store{root: real, project: project, key: slices.Clone(key)}, nil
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

// own is abs for a file the store reads, writes or removes: each folder on the
// way from the root is the project's own and no link, and neither is the file.
// A link inside the project would do as much harm as one that leads out: the
// store replaces and deletes files.
func (s *Store) own(rel ...string) (string, error) {
	path := s.abs(rel...)
	there, err := ownFolder(s.root, pathpkg.Dir(pathpkg.Join(proofsRel, pathpkg.Join(rel...))))
	if err != nil || !there {
		return path, err
	}
	st, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return path, nil
	}
	if err != nil {
		return path, err
	}
	if isLink(path, st) || st.IsDir() {
		return path, fmt.Errorf("%s is a link or a folder", pathpkg.Base(path))
	}
	return path, nil
}

// sign names a record's whole content with the project and the item it is of.
// What is signed is the record as JSON gives it back, so nothing the writing
// changes, a stray byte in a file's name, breaks the signature.
func (s *Store) sign(task, item string, r Record) ([]byte, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	var back Record
	if err := json.Unmarshal(data, &back); err != nil {
		return nil, err
	}
	if data, err = json.Marshal(back); err != nil {
		return nil, err
	}
	h := hmac.New(sha256.New, s.key)
	for _, part := range []string{"proof record", s.project, task, item, string(data)} {
		addPart(h, part)
	}
	return h.Sum(nil), nil
}

func (s *Store) signed(task, item string, r signedRecord) bool {
	got, err := hex.DecodeString(r.Signature)
	if err != nil || r.Task != task || r.Item != item {
		return false
	}
	want, err := s.sign(task, item, r.Record)
	return err == nil && hmac.Equal(got, want)
}

// lock keeps the store's writers and readers apart, those of another process
// included: replacing a file is not seen as one step on every system.
func (s *Store) lock() (func(), error) {
	path, err := s.own(".lock")
	if err != nil {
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
	file.Runs = slices.DeleteFunc(file.Runs, func(old signedRecord) bool { return !s.signed(r.Task, r.Item, old) })
	r.Output, r.OutputDigest = "", ""
	if len(output) > 0 {
		output = cut(output, OutputLimit)
		r.OutputDigest = fsutil.ComputeSHA256(output)
		// The output comes first: a record never names one that is not there.
		r.Output = pathpkg.Join(dir, strings.ToLower(rand.Text())+outputExt)
		if err := s.write(output, r.Output); err != nil {
			return err
		}
	}
	signature, err := s.sign(r.Task, r.Item, r)
	if err != nil {
		return err
	}
	file.Runs = append(file.Runs, signedRecord{r, hex.EncodeToString(signature)})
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
	path, err := s.own(rel...)
	if err != nil {
		return err
	}
	return fsutil.AtomicWriteFile(path, data, 0o600)
}

// dropOutputs removes the outputs no kept run names, and no file the store did
// not name. One that stays behind is removed with the next run.
func (s *Store) dropOutputs(dir string, runs []signedRecord) {
	named := map[string]bool{}
	for _, r := range runs {
		named[pathpkg.Base(r.Output)] = true
	}
	entries, err := os.ReadDir(s.abs(dir))
	if err != nil {
		return
	}
	for _, e := range entries {
		if !outputName.MatchString(e.Name()) || named[e.Name()] {
			continue
		}
		if path, err := s.own(dir, e.Name()); err == nil {
			_ = os.Remove(path)
		}
	}
}

// runs reads an item's file, signed or not. One that is missing or damaged has
// no runs. Caller holds the lock.
func (s *Store) runs(task, item string) (runsFile, error) {
	path, err := s.own(itemDir(task, item), runsName)
	if err != nil {
		return runsFile{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return runsFile{}, nil
	}
	if err != nil {
		return runsFile{}, err
	}
	var file runsFile
	if json.Unmarshal(data, &file) != nil {
		return runsFile{}, nil
	}
	return file, nil
}

// Latest is the last run of an item recorded here. If the last one is not
// signed there is none, not the one before it: something was done to the file,
// and an older result would pass for the present one.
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
	last := file.Runs[len(file.Runs)-1]
	if !s.signed(task, item, last) {
		return nil, false
	}
	return &last.Record, true
}

// Output is what is kept of a run's output; fs.ErrNotExist once newer runs
// have pushed it out. A file that no longer holds what the run said is an
// error, and its text is not given.
func (s *Store) Output(r Record) ([]byte, error) {
	if r.Output == "" {
		return nil, nil
	}
	name := pathpkg.Base(r.Output)
	if r.Output != pathpkg.Join(itemDir(r.Task, r.Item), name) || !outputName.MatchString(name) {
		return nil, fmt.Errorf("proofs: %q is not an output of this item", r.Output)
	}
	path, err := s.own(r.Output)
	if err != nil {
		return nil, fmt.Errorf("proofs: %w", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("proofs: %w", err)
	}
	if fsutil.ComputeSHA256(data) != r.OutputDigest {
		return nil, fmt.Errorf("proofs: the output %s was changed after the run", r.Output)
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
