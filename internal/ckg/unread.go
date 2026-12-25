package ckg

import (
	"context"
	"maps"
)

// A file that is there and could not be read or parsed keeps what the graph
// had of it. Whoever answers from the graph says so (UnreadFiles) and does not
// quote the file by the graph's lines (Unread).

// noteUnread takes a pass's word for the paths it went by, and for the files
// it parsed; what it knew of others stays.
func (s *Store) noteUnread(res *ScanResult, parsed []parsedFile) {
	s.unreadMu.Lock()
	defer s.unreadMu.Unlock()
	next := map[string]error{}
	for path, err := range s.unread {
		if !anyAtOrUnder(path, res.looked) {
			next[path] = err
		}
	}
	for _, f := range parsed {
		delete(next, f.rel)
	}
	maps.Copy(next, res.why)
	s.unread = next
}

func anyAtOrUnder(path string, dirs []string) bool {
	for _, dir := range dirs {
		if atOrUnder(path, dir) {
			return true
		}
	}
	return false
}

// Unread is why the last pass could not read or parse the file, nil when it
// could: what the graph has of it, if anything, is of an earlier version.
func (s *Store) Unread(rel string) error {
	if s == nil {
		return nil
	}
	s.unreadMu.Lock()
	defer s.unreadMu.Unlock()
	for path, err := range s.unread {
		if atOrUnder(rel, path) {
			return err
		}
	}
	return nil
}

// UnreadFiles are the files, and the folders with all in them ("" is the whole
// tree), that the last pass could not read or parse, with the reason. A file
// that ctx's overlay has a staged version of is not among them: UnreadStaged
// speaks of those.
func (s *Store) UnreadFiles(ctx context.Context) map[string]error {
	if s == nil {
		return nil
	}
	s.unreadMu.Lock()
	out := maps.Clone(s.unread)
	s.unreadMu.Unlock()
	if sc, ok := ctx.Value(overlayKey{}).(*overlayScope); ok && sc != nil {
		maps.DeleteFunc(out, func(path string, _ error) bool { return sc.parsed[path] || sc.unread[path] != nil })
	}
	return out
}

// UnreadFiles are Store.UnreadFiles of the orchestrator's graph.
func (o *Orchestrator) UnreadFiles(ctx context.Context) map[string]error {
	if o == nil {
		return nil
	}
	return o.store.UnreadFiles(ctx)
}

// outdated reports a file whose lines are not the ones ctx's view of the graph
// has: the last pass could not read it, and no staged version stands for it.
func (s *Store) outdated(ctx context.Context, rel string) bool {
	if sc, ok := ctx.Value(overlayKey{}).(*overlayScope); ok && sc != nil && sc.parsed[rel] {
		return false
	}
	return s.Unread(rel) != nil
}
