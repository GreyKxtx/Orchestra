// Package uistate keeps the settings of the web window (theme, scale,
// language, panel widths) in one file of the user's. The browser's own storage
// belongs to one origin, and a server on another port is another origin.
package uistate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

const (
	// ScopeApp holds the settings that are not about one project. Every other
	// scope is a project id.
	ScopeApp = "app"
	// MaxSize bounds a patch and the file as a whole: this is a handful of
	// preferences, and a page that writes more than that has a bug.
	MaxSize = 256 << 10
	// DamagedSuffix names the copy kept of a file that could not be parsed,
	// made before the first write over it.
	DamagedSuffix = ".damaged"

	// A read waits for a writer this long: it is in the way of the page's
	// first paint, so a holder that hangs must not hang the page.
	defaultReadWait = 2 * time.Second
	readRetry       = 2 * time.Millisecond
)

var (
	ErrBadScope = errors.New(`scope must be "app" or a project id`)
	ErrBadPatch = errors.New("patch must be a JSON object")
	ErrTooLarge = fmt.Errorf("ui state is limited to %d bytes", MaxSize)
)

// projectID is the form fsutil.ComputeProjectID gives.
var projectID = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// ValidScope reports whether scope has the form of one; whether such a project
// exists is the caller's question.
func ValidScope(scope string) bool {
	return scope == ScopeApp || projectID.MatchString(scope)
}

// state is the file: one object per scope.
type state map[string]map[string]json.RawMessage

// Store reads and writes the file at one path. It caches nothing: several
// `orchestra web` processes share the file.
type Store struct {
	path     string
	readWait time.Duration
}

// Open names the file; nothing is read or created until it is used.
func Open(path string) *Store { return &Store{path: path, readWait: defaultReadWait} }

// Get returns the object of one scope, {} when there is none.
func (s *Store) Get(scope string) (json.RawMessage, error) {
	if !ValidScope(scope) {
		return nil, ErrBadScope
	}
	// No file, no writer to wait for, and a read creates nothing.
	if _, err := os.Stat(s.path); errors.Is(err, os.ErrNotExist) {
		return json.RawMessage(`{}`), nil
	}
	// Under the writers' lock: on Windows a file that is open cannot be renamed
	// over, and the writer then rewrites it in place.
	release, err := s.lockForRead()
	if err != nil {
		return nil, err
	}
	defer release()
	doc, _, _, err := s.read()
	if err != nil {
		return nil, err
	}
	return scopeState(doc, scope)
}

// lockForRead is the writers' lock with a bounded wait: TryLockFile until
// readWait has passed.
func (s *Store) lockForRead() (release func(), err error) {
	path := s.path + ".lock"
	for end := time.Now().Add(s.readWait); ; time.Sleep(readRetry) {
		release, err = fsutil.TryLockFile(path)
		switch {
		case err == nil:
			return release, nil
		case errors.Is(err, os.ErrNotExist):
			// TryLockFile does not create it, and the file may have been put
			// there by hand.
			f, cerr := os.OpenFile(path, os.O_CREATE, 0o600)
			if cerr != nil {
				return nil, fmt.Errorf("lock ui state: %w", cerr)
			}
			_ = f.Close()
		case !errors.Is(err, fsutil.ErrLocked):
			return nil, err
		}
		if time.Now().After(end) {
			return nil, fmt.Errorf("lock ui state: %w", err)
		}
	}
}

// scopeState is the object of a scope as it is answered.
func scopeState(doc state, scope string) (json.RawMessage, error) {
	if len(doc[scope]) == 0 {
		return json.RawMessage(`{}`), nil
	}
	return encode(doc[scope])
}

// Merge writes the top-level keys of patch over those of the scope; a key whose
// value is null is removed.
func (s *Store) Merge(scope string, patch json.RawMessage) error {
	_, err := s.Update(scope, patch)
	return err
}

// Update is Merge that also answers with the state of the scope it wrote. A
// second read could see another process's write, or fail after this one had
// succeeded.
func (s *Store) Update(scope string, patch json.RawMessage) (json.RawMessage, error) {
	if !ValidScope(scope) {
		return nil, ErrBadScope
	}
	if len(patch) > MaxSize {
		return nil, ErrTooLarge
	}
	var changes map[string]json.RawMessage
	if err := json.Unmarshal(patch, &changes); err != nil || changes == nil {
		return nil, ErrBadPatch
	}

	// The read, the merge and the write are one step for every process that
	// shares the file, or one of two writers loses its keys.
	release, err := fsutil.LockFile(s.path + ".lock")
	if err != nil {
		return nil, err
	}
	defer release()

	doc, raw, damaged, err := s.read()
	if err != nil {
		return nil, err
	}
	values := doc[scope]
	if values == nil {
		values = map[string]json.RawMessage{}
	}
	for key, value := range changes {
		if string(value) == "null" {
			delete(values, key)
		} else {
			values[key] = value
		}
	}
	if len(values) == 0 {
		delete(doc, scope)
	} else {
		doc[scope] = values
	}

	data, err := encode(doc)
	if err != nil {
		return nil, err
	}
	// A file already over the limit (edited by hand) may still be shrunk, or
	// it could never be brought back under.
	if len(data) > MaxSize && len(data) >= len(raw) {
		return nil, ErrTooLarge
	}
	// The file is one level deeper than the patch, and the decoder stops at a
	// depth: what it could not read back would take every scope with it.
	if !json.Valid(data) {
		return nil, ErrBadPatch
	}
	written, err := scopeState(doc, scope)
	if err != nil {
		return nil, err
	}
	if damaged {
		if err := fsutil.AtomicWriteFile(s.path+DamagedSuffix, raw, 0o600); err != nil {
			return nil, fmt.Errorf("keep a copy of the damaged ui state: %w", err)
		}
	}
	if err := fsutil.AtomicWriteFile(s.path, data, 0o600); err != nil {
		return nil, fmt.Errorf("write ui state: %w", err)
	}
	return written, nil
}

// read parses the file. A missing file is empty. One that does not parse is
// empty too, and damaged: a settings file must not stop the window, and raw is
// what the caller keeps before writing over it. A file that could not be read
// at all is an error, because what was never seen must not be overwritten.
func (s *Store) read() (doc state, raw []byte, damaged bool, err error) {
	raw, err = os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return state{}, nil, false, nil
	}
	if err != nil {
		return nil, nil, false, fmt.Errorf("read ui state: %w", err)
	}
	var scopes map[string]json.RawMessage
	if err := json.Unmarshal(raw, &scopes); err != nil || scopes == nil {
		return state{}, raw, true, nil
	}
	doc = state{}
	for scope, value := range scopes {
		var values map[string]json.RawMessage
		if err := json.Unmarshal(value, &values); err != nil || values == nil {
			damaged = true
			continue
		}
		doc[scope] = values
	}
	return doc, raw, damaged, nil
}

// encode leaves <, > and & as they are: the escaping belongs to whoever puts
// the value in a script, and here it would only count against MaxSize.
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("encode ui state: %w", err)
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}
