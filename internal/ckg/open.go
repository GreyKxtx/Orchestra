package ckg

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// errNewerSchema is a database made by a later version of Orchestra.
var errNewerSchema = errors.New("the database is of a newer version")

// uriPath escapes what a path may have and an SQLite URI may not: in "C#" the
// rest of the path would be a fragment.
var uriPath = strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23")

// OpenOrRebuild opens the graph's database at path, a file. The graph is a
// cache of what is in the tree, so a database that cannot be used is no reason
// to stop, and note says what is used instead:
//
//   - a damaged one, or a file that is no database, is set aside as
//     path+".bad", over the one set aside before, and an empty one takes its
//     place for the next pass to fill;
//   - one made by a newer version stays where it is, damaged or not: that
//     version may have it open, and it holds embeddings that were paid for.
//     This version keeps a graph of its own beside it (ownPath).
//
// An error is what another database would not help with: no permission, a full
// disk, another process that holds the file.
func OpenOrRebuild(path string) (store *Store, note string, err error) {
	if !newerHeader(path) {
		store, note, err = openOrRebuild(path)
		if !errors.Is(err, errNewerSchema) {
			return store, note, err
		}
	}
	own := ownPath(path)
	store, note, err = openOrRebuild(own)
	if err != nil {
		return nil, "", fmt.Errorf("%s is of a newer version of Orchestra, and %s: %w", filepath.Base(path), filepath.Base(own), err)
	}
	kept := fmt.Sprintf("the code graph in %s was made by a newer version of Orchestra and is left to it; this version keeps its own in %s", filepath.Base(path), filepath.Base(own))
	if note != "" {
		kept += "; " + note
	}
	return store, kept, nil
}

// ownPath is where this version keeps its graph while the one at path is a
// newer version's: ckg.db → ckg.v5.db.
func ownPath(path string) string {
	ext := filepath.Ext(path)
	return fmt.Sprintf("%s.v%d%s", strings.TrimSuffix(path, ext), schemaVersion, ext)
}

// newerHeader reports a database whose own header names a newer schema. It is
// read as a file: opening the database may write to it, or fail on its damage
// before the version is known.
func newerHeader(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var h [64]byte
	if _, err := io.ReadFull(f, h[:]); err != nil {
		return false
	}
	// https://www.sqlite.org/fileformat.html#user_version_number
	return string(h[:16]) == "SQLite format 3\x00" && int32(binary.BigEndian.Uint32(h[60:])) > schemaVersion
}

// openOrRebuild is OpenOrRebuild for a database that is this version's to
// replace. For one that turns out newer it moves nothing: errNewerSchema.
func openOrRebuild(path string) (store *Store, note string, err error) {
	dsn := "file:" + uriPath.Replace(path)
	open := func() (*Store, error) {
		s, err := NewStore(dsn)
		if err == nil {
			s.path = path
		}
		return s, err
	}

	var why error
	_, markErr := os.Stat(damageMark(path))
	store, err = open()
	switch {
	case errors.Is(err, errNewerSchema):
		return nil, "", err // its version is in the log yet, not in the header
	case markErr == nil:
		if err == nil {
			_ = store.Close()
		}
		why = errors.New("it was found damaged when last in use")
	case err == nil:
		return store, "", nil
	case !unusable(err):
		return nil, "", err
	default:
		why = err
	}
	if err := setAside(path); err != nil {
		// Another process may have done it, and be using the new one.
		if store, openErr := open(); openErr == nil {
			return store, "", nil
		}
		return nil, "", fmt.Errorf("%w; it could not be set aside: %w", why, err)
	}
	store, err = open()
	if err != nil {
		return nil, "", err
	}
	return store, fmt.Sprintf("the code graph is made anew; the old one is set aside as %s (%v)", filepath.Base(path)+".bad", why), nil
}

// setAside moves a database out of the way, with the log and the index of the
// log beside it: a new database would take the old one's log for its own.
func setAside(path string) error {
	var moved []string
	for _, suffix := range []string{"-wal", "-shm", ""} {
		err := os.Rename(path+suffix, path+".bad"+suffix)
		if errors.Is(err, fs.ErrNotExist) {
			// What is left there is of the database set aside before.
			_ = os.Remove(path + ".bad" + suffix)
			continue
		}
		if err != nil {
			for _, m := range moved {
				_ = os.Rename(path+".bad"+m, path+m)
			}
			return err
		}
		moved = append(moved, suffix)
	}
	_ = os.Remove(damageMark(path))
	return nil
}

// damageMark is the file that says the database at path is to be made anew
// when it is next opened: the pass that finds it damaged has it open.
func damageMark(path string) string { return path + ".damaged" }

// Path is the file the graph is in, "" when OpenOrRebuild did not open it.
func (s *Store) Path() string { return s.path }

// noteDamage marks the database when err says it is damaged.
func (s *Store) noteDamage(err error) {
	if s == nil || s.path == "" {
		return
	}
	if code := resultCode(err); code == sqlite3.SQLITE_CORRUPT || code == sqlite3.SQLITE_NOTADB {
		_ = os.WriteFile(damageMark(s.path), []byte(err.Error()+"\n"), 0o644)
	}
}

// unusable reports an error of opening that is the database's own: its bytes
// or its tables are not what they should be.
func unusable(err error) bool {
	switch resultCode(err) {
	case sqlite3.SQLITE_CORRUPT, sqlite3.SQLITE_NOTADB, sqlite3.SQLITE_ERROR, sqlite3.SQLITE_CONSTRAINT:
		return true
	}
	return false
}

// resultCode is the SQLite result code in err, 0 when it has none.
func resultCode(err error) int {
	var e *sqlite.Error
	if errors.As(err, &e) {
		return e.Code() & 0xff
	}
	return 0
}
