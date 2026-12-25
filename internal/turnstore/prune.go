package turnstore

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// DropSession forgets a chat's journal. Its bodies go with the next Prune:
// another chat may name them.
func (s *Store) DropSession(session string) error {
	defer s.enter(false)()
	name := dirName(session)
	delete(s.sessions, name)
	return s.dropDir(name)
}

// Prune drops the journals of the chats keep does not name, and then every
// body that no journal left names.
func (s *Store) Prune(keep map[string]bool) error {
	defer s.enter(false)()
	names := map[string]bool{}
	for id, ok := range keep {
		if ok {
			names[dirName(id)] = true
		}
	}
	for name := range s.sessions {
		if !names[name] {
			delete(s.sessions, name)
		}
	}
	dirs, err := s.sessionDirs()
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, sess := range s.sessions {
		sess.bodies(used)
	}
	for _, name := range dirs {
		if !names[name] {
			if err := s.dropDir(name); err != nil {
				return err
			}
			continue
		}
		sess := newChatLog(name)
		if err := s.refresh(sess); err != nil {
			return err
		}
		if sess.damagedAt > 0 {
			return fmt.Errorf("the journal %s has a damaged line: no body is deleted, it may name one", name)
		}
		sess.bodies(used)
	}
	return s.dropBodies(used)
}

func (s *Store) dropDir(name string) error {
	if s.locked != nil {
		if errors.Is(s.locked, errNoJournal) {
			return nil
		}
		return s.locked
	}
	return os.RemoveAll(filepath.Join(s.dir, name))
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
	entries, err := s.blobEntries()
	if err != nil {
		return err
	}
	var failed error
	s.total = 0
	for _, e := range entries {
		if !used["sha256:"+e.Name()] {
			err := os.Remove(filepath.Join(s.dir, blobsDir, e.Name()))
			if err == nil || errors.Is(err, fs.ErrNotExist) {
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

func (s *Store) blobEntries() ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(filepath.Join(s.dir, blobsDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return entries, err
}

// bodies adds the bodies this chat names to used.
func (sess *chatLog) bodies(used map[string]bool) {
	for _, r := range sess.records {
		if r.Before.Kept {
			used[r.Before.Hash] = true
		}
	}
	for _, st := range sess.starts {
		used[st.pending] = true
	}
}
