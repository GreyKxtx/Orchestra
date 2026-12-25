// Persistence for core sessions — unified v2 snapshots via internal/sessionfile.
package session

import (
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"time"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
)

// ErrChangedOnDisk: another process saved the session since this one read it.
// The change has to be made again on what is there now; Manager.Update does.
var ErrChangedOnDisk = errors.New("the chat was changed by another process")

// Snapshot serialises the session to .orchestra/sessions/<id>.json atomically.
// Callers should hold Session.mu when building a consistent view. A session
// being deleted is not written.
//
// Two cores on one project each have a copy of the chats they opened. A copy
// that is behind the file is refused with ErrChangedOnDisk, and any copy with
// *TurnActiveError while another process runs a turn on the session. A busy
// session is written whatever the file says: this process has the turn, and
// its answer is not to be lost to a file somebody else touched.
func (s *Session) Snapshot(workspaceRoot string) error {
	if workspaceRoot == "" || s == nil {
		return nil
	}
	if s.closing {
		s.heldBack = s.heldBack || s.cancelFn != nil
		return nil
	}
	return s.save(workspaceRoot, s.cancelFn != nil)
}

// save writes the session: over any version, or only over the one it knows.
func (s *Session) save(workspaceRoot string, over bool) error {
	s.refused = false
	check := func(onDisk sessionfile.Stamp) error {
		err := s.mayReplace(workspaceRoot, onDisk)
		s.refused = err != nil
		return err
	}
	if over {
		check = nil
	}
	snap := s.toSnapshot()
	stamp, err := sessionfile.SaveIf(workspaceRoot, snap, check)
	if err != nil {
		return err
	}
	// The file may have had newer ones, from another process.
	s.marks = snap.Marks()
	s.synced = stamp
	s.pendingUnsaved = false
	return nil
}

// mayReplace says why the version onDisk is not this copy's to replace. It
// runs under the session's file lock, as AcquireTurnLock does: a turn that
// began before is seen here, one that begins later reads what is written now.
func (s *Session) mayReplace(workspaceRoot string, onDisk sessionfile.Stamp) error {
	if held := HeldElsewhere(workspaceRoot, s.ID); held != nil {
		return held
	}
	if onDisk != (sessionfile.Stamp{}) && onDisk != s.synced {
		return ErrChangedOnDisk
	}
	return nil
}

func (s *Session) toSnapshot() *sessionfile.Snapshot {
	s.takeTurnRows()
	snap := &sessionfile.Snapshot{
		Version:     sessionfile.Version,
		ID:          s.ID,
		Model:       s.model,
		CreatedAt:   s.CreatedAt,
		UpdatedAt:   s.LastActivity,
		Revision:    s.synced.Revision,
		History:     s.History,
		PendingOps:  s.pendingOps,
		Todos:       todosToFile(s.todos),
		PlanPath:    s.planPath,
		UIMessages:  s.uiMessages,
		Profile:     s.profile,
		ApplyOutput: s.applyOutput,
		CostUSD:     s.costUSD,
		// Turn boundaries and fork lineage are pure carry-through: dropping
		// either here would silently erase it on the session's next save,
		// which for turn boundaries means fork and rewind lose their only
		// mapping between the UI projection and the LLM history.
		TurnStarts:      s.turnStarts,
		ParentID:        s.parentID,
		ForkedFromIndex: s.forkedFromIndex,
	}
	if s.choice != (sessionfile.ModelChoice{}) {
		choice := s.choice
		snap.ModelChoice = &choice
	}
	snap.SetMarks(s.marks)
	if snap.UIMessages == nil {
		snap.UIMessages = []sessionfile.UIMessage{}
	}
	if snap.History == nil {
		snap.History = []llm.Message{}
	}
	return snap
}

func sessionFromSnapshot(snap *sessionfile.Snapshot) *Session {
	if snap == nil {
		return nil
	}
	s := &Session{
		ID:              snap.ID,
		History:         snap.History,
		CreatedAt:       snap.CreatedAt,
		LastActivity:    snap.UpdatedAt,
		pendingOps:      snap.PendingOps,
		todos:           todosFromFile(snap.Todos),
		planPath:        snap.PlanPath,
		marks:           snap.Marks(),
		model:           snap.Model,
		uiMessages:      snap.UIMessages,
		profile:         snap.Profile,
		applyOutput:     snap.ApplyOutput,
		costUSD:         snap.CostUSD,
		turnStarts:      snap.TurnStarts,
		parentID:        snap.ParentID,
		forkedFromIndex: snap.ForkedFromIndex,
	}
	if snap.ModelChoice != nil {
		s.choice = *snap.ModelChoice
	}
	if s.LastActivity.IsZero() {
		s.LastActivity = s.CreatedAt
	}
	if s.History == nil {
		s.History = make([]llm.Message, 0, 16)
	}
	if s.uiMessages == nil {
		s.uiMessages = make([]sessionfile.UIMessage, 0, 8)
	}
	return s
}

// ChangeMarks changes what the person says about the chat — its name, pinned,
// archived, its task — in its file and in memory. Unlike any other change it
// goes in while a turn runs, here or in another process: the file keeps the
// conversation that turn last saved, and the turn's next save keeps the marks.
// The answer is the chat's row in a list. Must be called with lock held.
func (s *Session) ChangeMarks(workspaceRoot string, change func(*sessionfile.Marks)) (sessionfile.Meta, error) {
	if s.closing {
		return sessionfile.Meta{}, errors.New("the chat is being deleted")
	}
	did, err := sessionfile.UpdateMarks(workspaceRoot, s.ID, change)
	if errors.Is(err, fs.ErrNotExist) {
		if s.synced != (sessionfile.Stamp{}) {
			// It had a file: another process deleted the chat.
			return sessionfile.Meta{}, fmt.Errorf("session not found: %s", s.ID)
		}
		// Nobody has saved it yet: this is its first save.
		was := s.marks
		change(&s.marks)
		if s.marks != was {
			s.marks.Revision++
		}
		if err := s.Snapshot(workspaceRoot); err != nil {
			s.marks = was
			return sessionfile.Meta{}, err
		}
		did, err = sessionfile.UpdateMarks(workspaceRoot, s.ID, func(*sessionfile.Marks) {})
	}
	if err != nil {
		return sessionfile.Meta{}, err
	}
	s.marks = did.Marks
	// A copy that was one with the file still is. One that was behind stays so,
	// and is read again.
	if s.synced == did.Before {
		s.synced = did.After
	}
	return did.Meta, nil
}

// DeleteSnapshot removes the on-disk snapshot for id (and its turn lock).
func DeleteSnapshot(workspaceRoot, id string) error {
	_ = os.Remove(turnLockPath(workspaceRoot, id))
	return sessionfile.Delete(workspaceRoot, id)
}

// LoadFromDisk reads a snapshot file and constructs a fresh Session from it.
func LoadFromDisk(workspaceRoot, id string) (*Session, error) {
	if workspaceRoot == "" || id == "" {
		return nil, fmt.Errorf("session load: workspace_root and id required")
	}
	snap, stamp, err := sessionfile.LoadStamped(workspaceRoot, id)
	if err != nil {
		return nil, err
	}
	s := sessionFromSnapshot(snap)
	s.synced = stamp
	s.used = time.Now()
	return s, nil
}

// GetOrLoad returns an in-memory session if present, otherwise loads from disk.
// One that another process has saved since is read again first, unless it is
// busy here.
func (m *Manager) GetOrLoad(workspaceRoot, id string) (*Session, error) {
	if id == "" {
		return nil, fmt.Errorf("session not found: %s", id)
	}
	m.mu.Lock()
	if s, ok := m.sessions[id]; ok {
		m.mu.Unlock()
		s.refresh(workspaceRoot)
		return s, nil
	}
	m.mu.Unlock()

	if workspaceRoot == "" {
		return nil, fmt.Errorf("session not found: %s", id)
	}
	s, err := LoadFromDisk(workspaceRoot, id)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("session not found: %s", id)
		}
		return nil, err
	}
	m.mu.Lock()
	if existing, ok := m.sessions[id]; ok {
		m.mu.Unlock()
		return existing, nil
	}
	m.sessions[id] = s
	m.mu.Unlock()
	return s, nil
}

func todosToFile(items []tools.TodoItem) []sessionfile.TodoItem {
	if len(items) == 0 {
		return nil
	}
	out := make([]sessionfile.TodoItem, len(items))
	for i, it := range items {
		out[i] = sessionfile.TodoItem{
			ID:      it.ID,
			Content: it.Content,
			Status:  string(it.Status),
		}
	}
	return out
}

func todosFromFile(items []sessionfile.TodoItem) []tools.TodoItem {
	if len(items) == 0 {
		return nil
	}
	out := make([]tools.TodoItem, len(items))
	for i, it := range items {
		out[i] = tools.TodoItem{
			ID:      it.ID,
			Content: it.Content,
			Status:  tools.TodoStatus(it.Status),
		}
	}
	return out
}

// updateTries bounds how often Update makes its change again.
const updateTries = 20

// Update changes a session that other processes may have open too. change gets
// it as it is on disk, unlocked, makes its change and returns Snapshot's
// error; when another process saved the session in between, that is done again
// on the newer version. So change must bear repeating.
func (m *Manager) Update(workspaceRoot, id string, change func(*Session) error) error {
	for try := 1; ; try++ {
		s, err := m.GetOrLoad(workspaceRoot, id)
		if err != nil {
			return err
		}
		err = change(s)
		if !errors.Is(err, ErrChangedOnDisk) || try == updateTries {
			return err
		}
		// Whoever saved may be about to save again.
		time.Sleep(rand.N(time.Duration(try) * time.Millisecond))
	}
}

// refresh replaces the in-memory state with the snapshot on disk when it is
// not the version this copy was last one with — the typical case is another
// core that finished a turn after this one loaded the session. A busy session
// stays as it is: what runs here goes on from it. Reports whether the state was
// replaced. Not to be called with the session locked.
func (s *Session) refresh(workspaceRoot string) bool {
	s.Lock()
	defer s.Unlock()
	s.used = time.Now()
	if workspaceRoot == "" || s.IsBusy() {
		return false
	}
	if !s.refused {
		stamp, err := sessionfile.ReadStamp(workspaceRoot, s.ID)
		if err != nil || stamp == (sessionfile.Stamp{}) || stamp == s.synced {
			return false
		}
	}
	snap, stamp, err := sessionfile.LoadStamped(workspaceRoot, s.ID)
	if err != nil {
		return false
	}
	fresh := sessionFromSnapshot(snap)
	s.History = fresh.History
	s.CreatedAt = fresh.CreatedAt
	s.LastActivity = fresh.LastActivity
	s.SetPending(fresh.pendingOps)
	s.todos = fresh.todos
	s.planPath = fresh.planPath
	s.marks = fresh.marks
	s.model = fresh.model
	s.choice = fresh.choice
	s.uiMessages = fresh.uiMessages
	s.profile = fresh.profile
	s.applyOutput = fresh.applyOutput
	s.costUSD = fresh.costUSD
	// Turn boundaries index into the history replaced just above, so they
	// must travel with it or the next fork/rewind cuts in the wrong place.
	s.turnStarts = fresh.turnStarts
	s.parentID = fresh.parentID
	s.forkedFromIndex = fresh.forkedFromIndex
	s.synced = stamp
	s.refused = false
	s.pendingUnsaved = false
	return true
}

// LoadOrCreate returns an existing session if a snapshot is present,
// otherwise creates a fresh one with the given id.
func (m *Manager) LoadOrCreate(workspaceRoot, id string) (*Session, error) {
	if id == "" {
		return m.Create(), nil
	}
	m.mu.Lock()
	if s, ok := m.sessions[id]; ok {
		m.mu.Unlock()
		s.refresh(workspaceRoot)
		return s, nil
	}
	m.mu.Unlock()

	s, err := LoadFromDisk(workspaceRoot, id)
	if err != nil {
		if os.IsNotExist(err) {
			fresh := NewWithID(id)
			m.mu.Lock()
			if existing, ok := m.sessions[id]; ok {
				m.mu.Unlock()
				return existing, nil
			}
			m.sessions[id] = fresh
			m.mu.Unlock()
			return fresh, nil
		}
		return nil, err
	}
	m.mu.Lock()
	if existing, ok := m.sessions[id]; ok {
		m.mu.Unlock()
		return existing, nil
	}
	m.sessions[id] = s
	m.mu.Unlock()
	return s, nil
}
