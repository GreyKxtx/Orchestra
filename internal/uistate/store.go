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
	"path/filepath"
	"regexp"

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

// DefaultPath is ~/.orchestra/ui.json, beside the remembered project list.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".orchestra", "ui.json"), nil
}

// state is the file: one object per scope.
type state map[string]map[string]json.RawMessage

// Store reads and writes the file at one path. It caches nothing: several
// `orchestra web` processes share the file.
type Store struct{ path string }

// Open names the file; nothing is read or created until it is used.
func Open(path string) *Store { return &Store{path: path} }

// Get returns the object of one scope, {} when there is none.
func (s *Store) Get(scope string) (json.RawMessage, error) {
	if !ValidScope(scope) {
		return nil, ErrBadScope
	}
	// No lock: writes replace the file by rename.
	doc, _, _, err := s.read()
	if err != nil {
		return nil, err
	}
	if len(doc[scope]) == 0 {
		return json.RawMessage(`{}`), nil
	}
	return encode(doc[scope])
}

// Merge writes the top-level keys of patch over those of the scope; a key whose
// value is null is removed.
func (s *Store) Merge(scope string, patch json.RawMessage) error {
	if !ValidScope(scope) {
		return ErrBadScope
	}
	if len(patch) > MaxSize {
		return ErrTooLarge
	}
	var changes map[string]json.RawMessage
	if err := json.Unmarshal(patch, &changes); err != nil || changes == nil {
		return ErrBadPatch
	}

	// The read, the merge and the write are one step for every process that
	// shares the file, or one of two writers loses its keys.
	release, err := fsutil.LockFile(s.path + ".lock")
	if err != nil {
		return err
	}
	defer release()

	doc, raw, damaged, err := s.read()
	if err != nil {
		return err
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
		return err
	}
	if len(data) > MaxSize {
		return ErrTooLarge
	}
	if damaged {
		if err := fsutil.AtomicWriteFile(s.path+DamagedSuffix, raw, 0o600); err != nil {
			return fmt.Errorf("keep a copy of the damaged ui state: %w", err)
		}
	}
	if err := fsutil.AtomicWriteFile(s.path, data, 0o600); err != nil {
		return fmt.Errorf("write ui state: %w", err)
	}
	return nil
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
