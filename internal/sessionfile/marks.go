package sessionfile

import (
	"fmt"
	"os"
	"strings"
)

// Marks are what a person says about a chat: its name, that it is pinned,
// that it is archived, which of the project's tasks it belongs to. They change
// at any time, under a running turn too, so they are written past the copies
// of the chat that cores hold in memory: UpdateMarks changes the file, and a
// copy that is saved later takes the file's marks when they are newer than its
// own (SaveIf).
type Marks struct {
	Title    string
	Pinned   bool
	Archived bool
	// BacklogID is the project's task the chat belongs to.
	BacklogID string
	Revision  int64
}

// Marks are the snapshot's.
func (s *Snapshot) Marks() Marks {
	return Marks{Title: s.Title, Pinned: s.Pinned, Archived: s.Archived, BacklogID: s.BacklogID, Revision: s.MarksRevision}
}

// SetMarks makes m the snapshot's marks.
func (s *Snapshot) SetMarks(m Marks) {
	s.Title, s.Pinned, s.Archived, s.BacklogID, s.MarksRevision = m.Title, m.Pinned, m.Archived, m.BacklogID, m.Revision
}

// newerMarks takes the marks the file has into snap when somebody changed them
// since snap's were read.
func (s *Snapshot) newerMarks(onDisk Marks) {
	if onDisk.Revision <= s.MarksRevision {
		return
	}
	if strings.TrimSpace(onDisk.Title) == "" {
		onDisk.Title = s.Title
	}
	s.SetMarks(onDisk)
}

// MarksUpdate is what UpdateMarks did: the marks and the row of the session as
// they are now, and the file's stamp before and after.
type MarksUpdate struct {
	Marks         Marks
	Meta          Meta
	Before, After Stamp
}

// UpdateMarks changes the marks in the session's file and nothing else: the
// conversation stays as whoever wrote it last left it, and so does the time of
// the last change to it. The error is fs.ErrNotExist for a session that was
// never saved.
func UpdateMarks(workspaceRoot, id string, change func(*Marks)) (MarksUpdate, error) {
	if err := CheckID(id); err != nil {
		return MarksUpdate{}, err
	}
	// Asked first: taking the lock would leave a file for a session that is not
	// there.
	if _, err := os.Stat(snapshotPath(workspaceRoot, id)); err != nil {
		return MarksUpdate{}, err
	}
	// Unlike a save, which has its own conversation to keep, this writes back
	// the one it reads: without the lock that can undo a turn's last save.
	release, err := Lock(workspaceRoot, id)
	if err != nil {
		// Not wrapped: callers take fs.ErrNotExist for a session that was never
		// saved and write one, which a lock that failed must not look like.
		return MarksUpdate{}, fmt.Errorf("sessionfile: %v", err)
	}
	defer release()
	snap, stamp, err := LoadStamped(workspaceRoot, id)
	if err != nil {
		return MarksUpdate{}, err
	}
	was := snap.Marks()
	now := was
	change(&now)
	out := MarksUpdate{Before: stamp, After: stamp}
	if now != was {
		now.Revision = was.Revision + 1
		snap.SetMarks(now)
		snap.Revision++
		if out.After, err = write(workspaceRoot, snap); err != nil {
			return MarksUpdate{}, err
		}
	}
	out.Marks, out.Meta = snap.Marks(), metaOf(snap)
	return out, nil
}
