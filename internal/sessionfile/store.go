package sessionfile

import (
	"bytes"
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
// too.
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
	onDisk, err := ReadStamp(workspaceRoot, snap.ID)
	if check != nil {
		if err != nil {
			return Stamp{}, fmt.Errorf("sessionfile: %w", err)
		}
		if err := check(onDisk); err != nil {
			return Stamp{}, err
		}
	}

	normalizeSnapshot(snap, snap.ID)
	if snap.CreatedAt.IsZero() {
		snap.CreatedAt = time.Now().UTC()
	}
	snap.UpdatedAt = time.Now().UTC()
	snap.MsgCount = len(snap.UIMessages)
	snap.Version = Version
	snap.Revision = max(snap.Revision, onDisk.Revision) + 1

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

// Delete removes a session's trajectory sidecar and then its snapshot.
// Missing files are not an error.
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
	return nil
}

// ListMeta returns metadata for every session file, newest first.
func ListMeta(workspaceRoot string) ([]Meta, error) {
	dir := sessionsDir(workspaceRoot)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]Meta, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		data, err := readSnapshot(workspaceRoot, id)
		if err != nil {
			continue
		}
		snap, err := ParseSnapshot(data, id)
		if err != nil {
			continue
		}
		out = append(out, Meta{
			ID:        snap.ID,
			Title:     snap.Title,
			Model:     snap.Model,
			CreatedAt: snap.CreatedAt,
			UpdatedAt: snap.UpdatedAt,
			MsgCount:  snap.MsgCount,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out, nil
}

// Prune removes the sessions past keep (newest first by UpdatedAt) and those
// untouched for longer than maxAge, each with its trajectory sidecar. keep < 0
// and maxAge <= 0 disable the respective bound; the ids in protect are never
// removed — the sessions a core holds in memory. It returns the ids removed
// (DATA-11: the store only grew).
func Prune(workspaceRoot string, keep int, maxAge time.Duration, protect map[string]bool) ([]string, error) {
	metas, err := ListMeta(workspaceRoot)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var removed []string
	for i, m := range metas {
		if protect[m.ID] {
			continue
		}
		tooOld := maxAge > 0 && !m.UpdatedAt.IsZero() && now.Sub(m.UpdatedAt) > maxAge
		past := keep >= 0 && i >= keep
		if !tooOld && !past {
			continue
		}
		if err := Delete(workspaceRoot, m.ID); err != nil {
			return removed, err
		}
		removed = append(removed, m.ID)
	}
	return removed, nil
}
