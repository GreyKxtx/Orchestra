package sessionfile

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

func sessionsDir(workspaceRoot string) string {
	return filepath.Join(workspaceRoot, ".orchestra", "sessions")
}

func snapshotPath(workspaceRoot, id string) string {
	return filepath.Join(sessionsDir(workspaceRoot), id+".json")
}

// Save writes snap atomically to .orchestra/sessions/<id>.json, whatever is
// there. Who changes a session that others may have open uses SaveIf.
func Save(workspaceRoot string, snap *Snapshot) error {
	_, err := SaveIf(workspaceRoot, snap, nil)
	return err
}

// SaveIf is Save after check has agreed to replace the version onDisk (zero
// when there is none), and nobody writes the session between the two. A nil
// check agrees to all. It returns the stamp of what it wrote, which snap has
// too. Marks the file has and snap is behind on are kept, and snap takes them.
func SaveIf(workspaceRoot string, snap *Snapshot, check func(onDisk Stamp) error) (Stamp, error) {
	if snap == nil {
		return Stamp{}, fmt.Errorf("sessionfile: nil snapshot")
	}
	if strings.TrimSpace(snap.ID) == "" {
		return Stamp{}, fmt.Errorf("sessionfile: empty id")
	}
	if err := CheckID(snap.ID); err != nil {
		return Stamp{}, err
	}
	if err := os.MkdirAll(sessionsDir(workspaceRoot), 0o700); err != nil {
		return Stamp{}, fmt.Errorf("sessionfile: mkdir: %w", err)
	}
	// A file system without locks is no reason not to save.
	if release, err := Lock(workspaceRoot, snap.ID); err == nil {
		defer release()
	}
	onDisk, marks, err := diskHead(workspaceRoot, snap.ID)
	if check != nil {
		if err != nil {
			return Stamp{}, fmt.Errorf("sessionfile: %w", err)
		}
		if err := check(onDisk); err != nil {
			return Stamp{}, err
		}
	}

	snap.newerMarks(marks)
	normalizeSnapshot(snap, snap.ID)
	if snap.CreatedAt.IsZero() {
		snap.CreatedAt = time.Now().UTC()
	}
	snap.UpdatedAt = time.Now().UTC()
	snap.MsgCount = len(snap.UIMessages)
	snap.Version = Version
	snap.Revision = max(snap.Revision, onDisk.Revision) + 1
	return write(workspaceRoot, snap)
}

// write puts snap on disk as it is. The caller holds the session's file lock.
func write(workspaceRoot string, snap *Snapshot) (Stamp, error) {
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return Stamp{}, fmt.Errorf("sessionfile: marshal: %w", err)
	}
	if err := fsutil.AtomicWriteFile(snapshotPath(workspaceRoot, snap.ID), data, 0o600); err != nil {
		return Stamp{}, err
	}
	return stampOf(bytes.NewReader(data)), nil
}

// Load reads and migrates a session snapshot by id.
func Load(workspaceRoot, id string) (*Snapshot, error) {
	snap, _, err := LoadStamped(workspaceRoot, id)
	return snap, err
}

func readSnapshot(workspaceRoot, id string) ([]byte, error) {
	if strings.TrimSpace(id) == "" {
		return nil, fmt.Errorf("sessionfile: empty id")
	}
	if err := CheckID(id); err != nil {
		return nil, err
	}
	f, err := openSnapshot(workspaceRoot, id)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// Delete removes a session's trajectory sidecar and then its snapshot, and the
// browser shots no other chat names (shots.go). Missing files are not an error.
//
// The sidecar goes first, deliberately. The snapshot is the session's primary
// record: if removing the sidecar fails — an open handle on Windows, a
// permission problem, a lock held by a backup tool — nothing has been lost,
// the session stays complete and listed, and the caller can retry. The
// reverse order destroys the snapshot and then discovers it cannot finish,
// leaving an orphaned log behind a session that has already vanished from
// ListMeta.
//
// The sidecar's name is spelled out here rather than imported from
// internal/trajectory: that package is a consumer of session storage, and
// importing it back would invert the dependency. trajectory.Path is the same
// string, and internal/trajectory has a test that fails if the two drift.
func Delete(workspaceRoot, id string) error {
	if workspaceRoot == "" || id == "" {
		return nil
	}
	if err := CheckID(id); err != nil {
		return err
	}
	// Read before the files that name them are gone, removed after: a stop in
	// between leaves a file for the sweep, never a chat short of a picture.
	shots := chatShots(workspaceRoot, id)
	sidecar := filepath.Join(sessionsDir(workspaceRoot), id+".events.jsonl")
	for _, p := range []string{sidecar + ".1", sidecar} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("sessionfile: remove trajectory sidecar: %w", err)
		}
	}
	if err := os.Remove(snapshotPath(workspaceRoot, id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	// Best effort: another process may have it open. It is empty.
	_ = os.Remove(lockPath(workspaceRoot, id))
	removeUnnamedShots(workspaceRoot, shots)
	return nil
}

// EachMeta calls fn with the metadata of every session file, the one written
// last first, until ctx is done: whoever has little time gets the chats that
// matter most. A file that cannot be read is left out.
func EachMeta(ctx context.Context, workspaceRoot string, fn func(Meta)) error {
	entries, err := os.ReadDir(sessionsDir(workspaceRoot))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	type file struct {
		id      string
		written time.Time
	}
	files := make([]file, 0, len(entries))
	for _, e := range entries {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if e.IsDir() || !ok {
			continue
		}
		f := file{id: id}
		if info, err := e.Info(); err == nil {
			f.written = info.ModTime()
		}
		files = append(files, f)
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].written.After(files[j].written) })
	for _, f := range files {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if snap, err := Load(workspaceRoot, f.id); err == nil {
			fn(metaOf(snap))
		}
	}
	return nil
}

// ListMeta returns metadata for every session file, newest first.
func ListMeta(workspaceRoot string) ([]Meta, error) {
	var out []Meta
	if err := EachMeta(context.Background(), workspaceRoot, func(m Meta) { out = append(out, m) }); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out, nil
}

// Prune removes the sessions past keep (newest first by UpdatedAt) and those
// untouched for longer than maxAge, each with its trajectory sidecar. keep < 0
// and maxAge <= 0 disable the respective bound; the ids in protect are never
// removed — the sessions a core holds in memory. Neither is a pinned or an
// archived one, and it does not count towards keep: the person keeps it, and
// it is not to push out the others. It returns the ids removed (DATA-11: the
// store only grew).
func Prune(workspaceRoot string, keep int, maxAge time.Duration, protect map[string]bool) ([]string, error) {
	metas, err := ListMeta(workspaceRoot)
	if err != nil {
		return nil, err
	}
	return pruneListed(workspaceRoot, metas, keep, maxAge, protect)
}

// pruneListed is Prune over metas, which were read a while ago.
func pruneListed(workspaceRoot string, metas []Meta, keep int, maxAge time.Duration, protect map[string]bool) (removed []string, err error) {
	now := time.Now()
	place := -1
	for _, m := range metas {
		if m.Pinned || m.Archived {
			continue
		}
		place++
		if protect[m.ID] {
			continue
		}
		tooOld := maxAge > 0 && !m.UpdatedAt.IsZero() && now.Sub(m.UpdatedAt) > maxAge
		past := keep >= 0 && place >= keep
		if !tooOld && !past {
			continue
		}
		gone, derr := deleteUnmarked(workspaceRoot, m.ID)
		if gone {
			removed = append(removed, m.ID)
		}
		if derr != nil && err == nil {
			err = derr
		}
	}
	return removed, err
}

// deleteUnmarked deletes the session unless it is pinned or archived by now:
// the person may have done that since the list was read. It looks under the
// session's lock, which UpdateMarks takes too, and deletes nothing without it.
func deleteUnmarked(workspaceRoot, id string) (deleted bool, err error) {
	release, err := Lock(workspaceRoot, id)
	if err != nil {
		return false, fmt.Errorf("sessionfile: %w", err)
	}
	defer func() {
		release()
		if deleted {
			// Windows does not remove a file that is open, as ours was.
			_ = os.Remove(lockPath(workspaceRoot, id))
		}
	}()
	_, marks, err := diskHead(workspaceRoot, id)
	if err != nil {
		return false, fmt.Errorf("sessionfile: %w", err)
	}
	if marks.Pinned || marks.Archived {
		return false, nil
	}
	if err := Delete(workspaceRoot, id); err != nil {
		return false, err
	}
	return true, nil
}
