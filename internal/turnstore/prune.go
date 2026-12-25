package turnstore

import (
	"errors"
	"fmt"
	"os"
)

// DropSession forgets a chat's journal. Its bodies go with the next Prune:
// another chat may name them. A file of the project that waits in the store is
// settled first; while it cannot be, the journal stays and the error says so.
func (s *Store) DropSession(session string) error {
	defer s.enter(false)()
	return s.forget(dirName(session))
}

func (s *Store) forget(name string) error {
	sess := s.sessions[name]
	if sess == nil {
		sess = newChatLog(name)
	}
	if s.refresh(sess) == nil && len(s.settleAside(sess)) > 0 {
		return fmt.Errorf("the journal %s is still needed: a file of a rewind waits in the store", name)
	}
	delete(s.sessions, name)
	return s.dropDir(name)
}

// Prune drops the journals of the chats keep does not name, and then every
// body that no journal left names. A journal that cannot be read may name any
// of them, so then the bodies stay.
func (s *Store) Prune(keep map[string]bool) error {
	defer s.enter(false)()
	names := map[string]bool{}
	for id, ok := range keep {
		if ok {
			names[dirName(id)] = true
		}
	}
	dirs, err := s.sessionDirs()
	if err != nil {
		return err
	}
	var failed error
	for _, name := range dirs {
		if !names[name] {
			failed = errors.Join(failed, s.forget(name))
		}
	}
	used := map[string]bool{}
	for name, sess := range s.sessions {
		if !names[name] {
			delete(s.sessions, name) // it has no folder, or could not be dropped
			continue
		}
		sess.bodies(used, nil)
	}
	for _, name := range dirs {
		if !names[name] {
			continue
		}
		sess := newChatLog(name)
		err := s.refresh(sess)
		failed = errors.Join(failed, err)
		var waiting map[string]bool
		if err == nil {
			// Through the one this process writes with, if there is one: it may
			// have lines to write yet.
			own := s.sessions[name]
			if own == nil || s.refresh(own) != nil {
				own = sess
			}
			waiting = s.settleAside(own)
		}
		if sess.damagedAt > 0 {
			failed = errors.Join(failed, fmt.Errorf("the journal %s has a damaged line", name))
		}
		sess.bodies(used, waiting)
	}
	failed = errors.Join(failed, s.dropMarkers(names))
	if failed != nil {
		return failed
	}
	return s.dropBodies(used)
}

// dropMarkers deletes the markers of the chats names does not hold: one whose
// first line could not be written has no folder.
func (s *Store) dropMarkers(names map[string]bool) error {
	if s.locked != nil {
		if errors.Is(s.locked, errNoJournal) {
			return nil
		}
		return s.locked
	}
	entries, err := s.ownEntries(gapsDir, markerName)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !names[markerName.FindStringSubmatch(e.Name())[1]] {
			err = errors.Join(err, s.removeOwn(gapsDir, e.Name()))
		}
	}
	return err
}

// dropDir deletes the log of a chat, and its folder when nothing else is there.
func (s *Store) dropDir(name string) error {
	if s.locked != nil {
		if errors.Is(s.locked, errNoJournal) {
			return nil
		}
		return s.locked
	}
	// By name, and never what is inside a folder: only the log is the store's.
	if err := s.removeOwn(name, logName); err != nil {
		return err
	}
	markers, err := s.markersOf(name)
	for _, m := range markers {
		err = errors.Join(err, s.removeOwn(gapsDir, m))
	}
	if path, ownErr := s.own(ownDir, name); ownErr == nil {
		_ = os.Remove(path) // a folder that holds something else stays
	}
	return err
}

// dropBodies deletes the bodies used does not name, and what a write that was
// cut left beside them.
func (s *Store) dropBodies(used map[string]bool) error {
	if s.locked != nil {
		if errors.Is(s.locked, errNoJournal) {
			return nil
		}
		return s.locked
	}
	entries, err := s.ownEntries(blobsDir, bodyName)
	if err != nil {
		return err
	}
	var failed error
	s.total = 0
	for _, e := range entries {
		if !used["sha256:"+e.Name()] {
			err := s.removeOwn(blobsDir, e.Name())
			if err == nil {
				continue
			}
			failed = errors.Join(failed, err)
		}
		if fi, err := e.Info(); err == nil {
			s.total += fi.Size()
		}
	}
	return failed
}

// bodies adds the bodies this chat names to used. A rewind that is over needs
// its files' no more, unless a file of it is waiting to be judged by them.
func (sess *chatLog) bodies(used, waiting map[string]bool) {
	for _, r := range sess.records {
		if r.Before.Kept {
			used[r.Before.Hash] = true
		}
	}
	for _, st := range sess.starts {
		used[st.pending] = true
	}
	for _, rw := range sess.rewinds {
		if !rw.closed {
			used[rw.Conversation] = true
		}
		// Undone, only the conversation is asked for again.
		if rw.live() || waiting[rw.ID] {
			for _, it := range rw.Items {
				used[it.Now.Hash], used[it.Then.Hash] = true, true
			}
		}
	}
}
