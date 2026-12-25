package turnstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Why a body is not in the store.
const (
	whySize       = "size"        // the file is over Limits.File
	whyTotal      = "total"       // the store is over Limits.Total
	whyNotRegular = "not_regular" // a link, a folder, a device
	whyUnreadable = "unreadable"
	whyJournal    = "journal" // the journal itself could not be written
)

var (
	errNotKept = errors.New("the bytes are not in the store")
	errTotal   = errors.New("the store is full")
)

// State is one version of a file as the journal knows it.
type State struct {
	Absent bool   `json:"absent,omitempty"`
	Hash   string `json:"hash,omitempty"`
	Size   int64  `json:"size,omitempty"`
	Mode   uint32 `json:"mode,omitempty"`
	Kept   bool   `json:"kept,omitempty"` // the bytes are in the store
	Why    string `json:"why,omitempty"`  // why they are not
}

// same reports two versions known to be one. A version without a hash is not
// known, so it is the same as nothing, itself included.
func same(a, b State) bool {
	if a.Absent || b.Absent {
		return a.Absent && b.Absent
	}
	return a.Hash != "" && a.Hash == b.Hash
}

// readState is the file at abs as it is now, with its raw bytes when they are
// within the limit: a larger file is only hashed.
func (s *Store) readState(abs string) (State, []byte) {
	fi, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return State{Absent: true}, nil
	}
	if err != nil {
		return State{Why: whyUnreadable}, nil
	}
	if !fi.Mode().IsRegular() {
		return State{Why: whyNotRegular}, nil
	}
	f, err := os.Open(abs)
	if err != nil {
		return State{Why: whyUnreadable}, nil
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, s.lim.File+1))
	if err != nil {
		return State{Why: whyUnreadable}, nil
	}
	st := State{Mode: uint32(fi.Mode().Perm()), Size: int64(len(data))}
	h := sha256.New()
	_, _ = h.Write(data)
	if st.Size > s.lim.File {
		rest, err := io.Copy(h, f)
		if err != nil {
			return State{Why: whyUnreadable}, nil
		}
		st.Size += rest
		st.Why = whySize
		data = nil
	}
	st.Hash = hashName(h)
	return st, data
}

// hashName is the sum in the form of fsutil.ComputeSHA256.
func hashName(h hash.Hash) string { return "sha256:" + hex.EncodeToString(h.Sum(nil)) }

// keep puts the bytes of a version readState gave into the store, and says in
// the state whether they are there.
func (s *Store) keep(st State, data []byte) State {
	if st.Absent || st.Why != "" {
		return st
	}
	switch err := s.putBlob(data, true); {
	case err == nil:
		st.Kept = true
	case errors.Is(err, errTotal):
		st.Why = whyTotal
	default:
		st.Why = whyJournal
	}
	return st
}

// putBlob stores data under its hash. The caller holds the store. limited is
// false for what the journal cannot do without: the drafts and the
// conversation, which count but are not refused.
func (s *Store) putBlob(data []byte, limited bool) error {
	if s.locked != nil {
		return s.locked
	}
	if _, err := s.ownFolder(blobsDir); err != nil {
		return err
	}
	name := fsutil.ComputeSHA256(data)
	path, err := s.own(ownFile, blobsDir, strings.TrimPrefix(name, "sha256:"))
	if err != nil {
		return err
	}
	// A body that is there but damaged is written anew.
	if _, err := s.readBlob(name); err == nil {
		return nil
	}
	damaged := int64(0)
	if fi, err := os.Lstat(path); err == nil {
		damaged = fi.Size()
	}
	if limited && s.total-damaged+int64(len(data)) > s.lim.Total {
		return errTotal
	}
	if err := fsutil.AtomicWriteFile(path, data, 0o600); err != nil {
		return err
	}
	s.total -= damaged
	s.total += int64(len(data))
	return nil
}

// readBlob reads a body and holds it to its name.
func (s *Store) readBlob(name string) ([]byte, error) {
	sum, ok := strings.CutPrefix(name, "sha256:")
	if raw, err := hex.DecodeString(sum); !ok || err != nil || len(raw) != sha256.Size {
		return nil, fmt.Errorf("not a body's name: %q", name)
	}
	path, err := s.own(ownFile, blobsDir, sum)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read a kept body: %w", err)
	}
	if fsutil.ComputeSHA256(data) != name {
		return nil, fmt.Errorf("the kept body %s is damaged", name)
	}
	return data, nil
}

func (s *Store) blobPath(name string) string {
	return filepath.Join(s.dir, blobsDir, strings.TrimPrefix(name, "sha256:"))
}

// Body gives the bytes of a version the store kept, checked against its hash.
// The version a record left on the disk (Change.After, Item.Now) is not kept:
// it is the file itself.
func (s *Store) Body(ctx context.Context, st State) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !st.Kept {
		return nil, errNotKept
	}
	return s.readBlob(st.Hash)
}
