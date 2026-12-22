package sessionfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Stamp tells one saved version of a session from another: two that differ
// have a write between them. The revision alone would do, but a version of
// Orchestra that does not know it writes the file without one; the time alone
// would not, two writes can share it. The zero Stamp is a file that is not
// there, or says neither.
type Stamp struct {
	Revision  int64
	UpdatedAt string // as the file spells it
}

// ReadStamp is the stamp of the session's file as it is on disk. It reads the
// head of the file, not the conversation.
func ReadStamp(workspaceRoot, id string) (Stamp, error) {
	if err := CheckID(id); err != nil {
		return Stamp{}, err
	}
	f, err := openSnapshot(workspaceRoot, id)
	if errors.Is(err, fs.ErrNotExist) {
		return Stamp{}, nil
	}
	if err != nil {
		return Stamp{}, err
	}
	defer f.Close()
	return stampOf(f), nil
}

// openSnapshot opens the session's file. On Windows one that is being replaced
// or scanned cannot be opened for a moment, and a running turn replaces its
// chat's every few seconds.
func openSnapshot(workspaceRoot, id string) (f *os.File, err error) {
	for try := range 5 {
		if try > 0 {
			time.Sleep(20 * time.Millisecond)
		}
		if f, err = os.Open(snapshotPath(workspaceRoot, id)); err == nil || errors.Is(err, fs.ErrNotExist) {
			return f, err
		}
	}
	return nil, err
}

// LoadStamped is Load with the stamp of the version it read.
func LoadStamped(workspaceRoot, id string) (*Snapshot, Stamp, error) {
	data, err := readSnapshot(workspaceRoot, id)
	if err != nil {
		return nil, Stamp{}, err
	}
	snap, err := ParseSnapshot(data, id)
	if err != nil {
		return nil, Stamp{}, err
	}
	return snap, stampOf(bytes.NewReader(data)), nil
}

// stampOf reads the stamp from a session's JSON. Snapshot has its fields
// before the conversation, so as a rule it stops there.
func stampOf(r io.Reader) Stamp {
	var st Stamp
	dec := json.NewDecoder(r)
	if open, err := dec.Token(); err != nil || open != json.Delim('{') {
		return st
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return st
		}
		var into any = new(json.RawMessage)
		switch key {
		case "updated_at":
			into = &st.UpdatedAt
		case "revision":
			into = &st.Revision
		case "history", "ui_messages":
			if st.UpdatedAt != "" {
				return st
			}
		}
		if err := dec.Decode(into); err != nil {
			return st
		}
	}
	return st
}

// Lock serialises what is done to a session's files, across processes: from
// looking at the file to having written it nobody else writes. Held for
// moments; a process that dies lets go of it. It is not reentrant, and SaveIf
// takes it.
func Lock(workspaceRoot, id string) (release func(), err error) {
	if err := CheckID(id); err != nil {
		return nil, err
	}
	return fsutil.LockFile(lockPath(workspaceRoot, id))
}

func lockPath(workspaceRoot, id string) string {
	return filepath.Join(sessionsDir(workspaceRoot), id+".save.lock")
}
