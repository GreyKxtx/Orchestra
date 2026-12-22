package ckg

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type Scanner struct {
	store   *Store
	root    string
	ignores []string
	// readFile is os.ReadFile; a test makes a file unreadable through it.
	readFile func(path string) ([]byte, error)
}

// NewScannerWithIgnores creates a scanner with project-configured exclusions
// in addition to the built-in and ignore-file rules.
func NewScannerWithIgnores(store *Store, root string, ignores []string) *Scanner {
	s := &Scanner{
		store:   store,
		root:    root,
		ignores: []string{".git", "vendor", "node_modules", "dist", "build", ".orchestra"},

		readFile: os.ReadFile,
	}
	for _, ignore := range ignores {
		s.addIgnore(ignore)
	}
	s.loadIgnoreFile(".gitignore")
	s.loadIgnoreFile(".orchestraignore")
	return s
}

func (s *Scanner) addIgnore(ignore string) {
	ignore = filepath.ToSlash(strings.TrimSpace(ignore))
	ignore = strings.Trim(ignore, "/")
	if ignore != "" && !strings.HasPrefix(ignore, "!") {
		s.ignores = append(s.ignores, ignore)
	}
}

func (s *Scanner) loadIgnoreFile(filename string) {
	path := filepath.Join(s.root, filename)
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		s.addIgnore(line)
	}
}

func (s *Scanner) isIgnored(path string) bool {
	rel, err := filepath.Rel(s.root, path)
	if err != nil {
		return false
	}
	if rel == "." || rel == "" {
		return false
	}

	relSlash := filepath.ToSlash(rel)
	parts := strings.Split(relSlash, "/")
	for _, ignore := range s.ignores {
		if strings.Contains(ignore, "/") {
			if relSlash == ignore || strings.HasPrefix(relSlash, ignore+"/") {
				return true
			}
			if matched, _ := pathpkg.Match(ignore, relSlash); matched {
				return true
			}
			continue
		}
		for _, part := range parts {
			if part == ignore {
				return true
			}
			matched, _ := filepath.Match(ignore, part)
			if matched {
				return true
			}
		}
	}
	return false
}

// ScanResult is what one pass over the workspace found.
type ScanResult struct {
	// ToParse are new or modified files; ToDelete files the graph has that
	// the tree no longer does.
	ToParse  []string
	ToDelete []string
	// Stamps is every indexable file the pass looked at, with the hash the
	// graph should hold for it: the whole tree after a walk, the changed
	// files after a pass the watcher named.
	Stamps map[string]FileStamp
	// Restamp are unchanged files whose stored stamp is stale (a touch, a row
	// from before stamps existed): the pass records the new stamp so the next
	// walk does not hash them again.
	Restamp map[string]FileStamp
	// Unread are the paths that are there and could not be read — locked, no
	// access; a directory stands for everything under it. The graph keeps
	// what it has of them, and the change feed is asked to name them again.
	Unread []string
	// Hashed is how many files had to be read: their stamp was unknown or had
	// changed. An unchanged tree hashes nothing.
	Hashed int
	// Walked says the pass walked the tree; false when the store's change
	// feed named the changes and nothing else was looked at.
	Walked bool
	// Ack tells the change feed the pass landed what the snapshot named. The
	// orchestrator calls it once the graph is written, never on a failed
	// pass. Nil without a feed.
	Ack func()
}

// ScanChanges finds what the graph has to take in. With a change feed on the
// store (a Watcher) it looks only at the paths the feed names, unless the
// feed owes a walk; without one it walks the workspace. A file whose mtime
// and size match its stored stamp is taken as unchanged without being read;
// every pass used to hash every file (DATA-3).
//
// It reads the store without locking it: the orchestrator holds the graph
// lock it needs around the call (the read lock for a refresh, the write
// lock for the warmup, which reserves it up front).
func (s *Scanner) ScanChanges(ctx context.Context) (*ScanResult, error) {
	feed := s.store.ChangeFeed()
	if feed == nil {
		return s.walkAll(ctx)
	}
	paths, full, gen := feed.Snapshot()
	var res *ScanResult
	var err error
	if full {
		res, err = s.walkAll(ctx)
	} else {
		res, err = s.scanPaths(ctx, paths)
	}
	if err != nil {
		return nil, err
	}
	res.Ack = func() {
		feed.Ack(gen)
		feed.Retry(res.Unread)
	}
	return res, nil
}

// walkAll is the pass over the whole tree.
func (s *Scanner) walkAll(ctx context.Context) (*ScanResult, error) {
	known, err := s.store.fileStampsUnlocked(ctx)
	if err != nil {
		return nil, err
	}
	res := &ScanResult{Stamps: make(map[string]FileStamp, len(known)), Restamp: map[string]FileStamp{}, Walked: true}
	if err := s.walk(ctx, s.root, "", known, res); err != nil {
		return nil, err
	}
	res.finish(known, []string{""})
	return res, nil
}

// scanPaths is the pass a change feed makes possible: it looks at the named
// paths and at nothing else. Whatever the graph had at or under a path and
// the pass did not find there is gone, so a directory removed or renamed away
// needs no notification per file; a directory that appeared is walked.
func (s *Scanner) scanPaths(ctx context.Context, paths []string) (*ScanResult, error) {
	res := &ScanResult{Stamps: map[string]FileStamp{}, Restamp: map[string]FileStamp{}}
	if len(paths) == 0 {
		return res, nil
	}
	known, err := s.store.fileStampsUnlocked(ctx)
	if err != nil {
		return nil, err
	}
	for _, rel := range paths {
		abs := filepath.Join(s.root, filepath.FromSlash(rel))
		info, err := os.Lstat(abs)
		switch {
		case err != nil:
			res.unread(rel, err)
		case info.IsDir():
			if s.isIgnored(abs) {
				continue
			}
			if err := s.walk(ctx, abs, rel, known, res); err != nil {
				return nil, err
			}
		default:
			s.stamp(abs, rel, info, known, res)
		}
	}
	res.finish(known, paths)
	return res, nil
}

// walk stamps every indexable file under dir that is not ignored. rel is dir
// as the graph names it, "" for the root.
func (s *Scanner) walk(ctx context.Context, dir, rel string, known map[string]FileStamp, res *ScanResult) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if rel == "" {
			// A workspace that is not there right now (an unmounted drive) is
			// not a workspace whose every file was deleted.
			res.Unread = append(res.Unread, rel)
		} else {
			res.unread(rel, err)
		}
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		childRel := e.Name()
		if rel != "" {
			childRel = rel + "/" + childRel
		}
		if e.IsDir() {
			if s.isIgnored(path) {
				continue
			}
			if err := s.walk(ctx, path, childRel, known, res); err != nil {
				return err
			}
			continue
		}
		if !Indexable(filepath.Ext(e.Name())) {
			continue
		}
		info, err := os.Lstat(path)
		if err != nil {
			res.unread(childRel, err)
			continue
		}
		s.stamp(path, childRel, info, known, res)
	}
	return nil
}

// stamp records what the graph should hold for one file: the stored hash
// when the stamp matches, a fresh one otherwise. A file no parser handles,
// or one the scanner ignores, is not a file of the graph; one that could not
// be read stays in it as it is.
func (s *Scanner) stamp(path, rel string, info os.FileInfo, known map[string]FileStamp, res *ScanResult) {
	// Keep discovery aligned with the actual parser registry. The previous
	// hand-maintained allowlist omitted React sources (.jsx/.tsx) and most
	// languages already supported by tree-sitter.
	if !Indexable(filepath.Ext(rel)) || s.isIgnored(path) {
		return
	}
	// A link is not followed, as a linked directory is not: its target is
	// either indexed under its own name or outside the workspace.
	if info.Mode()&fs.ModeSymlink != 0 {
		return
	}
	stamp := FileStamp{MTimeNS: info.ModTime().UnixNano(), Size: info.Size()}
	old, seen := known[rel]
	if seen && old.MTimeNS != 0 && old.MTimeNS == stamp.MTimeNS && old.Size == stamp.Size {
		stamp.Hash = old.Hash
	} else {
		src, err := s.readFile(path)
		if err != nil {
			res.unread(rel, err)
			return
		}
		res.Hashed++
		stamp.Hash = hashBytes(src)
		if seen && old.Hash == stamp.Hash {
			res.Restamp[rel] = stamp
		}
	}
	res.Stamps[rel] = stamp
}

// readStamped reads a file with the stamp of exactly those bytes. The mtime
// and size are taken before the read: a save that lands after them leaves the
// file with a stamp that no longer matches, and the next pass reads it again.
// Hashed after it was parsed, such a file carried its new content's hash over
// its old symbols and looked up to date from then on.
func (s *Scanner) readStamped(path string) ([]byte, FileStamp, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, FileStamp{}, err
	}
	src, err := s.readFile(path)
	if err != nil {
		return nil, FileStamp{}, err
	}
	return src, FileStamp{Hash: hashBytes(src), MTimeNS: info.ModTime().UnixNano(), Size: info.Size()}, nil
}

// unread records why rel was not looked at, unless err says it is gone: that
// is an answer, not a failure to look.
func (res *ScanResult) unread(rel string, err error) {
	if !errors.Is(err, fs.ErrNotExist) {
		res.Unread = append(res.Unread, rel)
	}
}

// atOrUnder reports whether path is dir or something in it; "" is the root.
func atOrUnder(path, dir string) bool {
	return dir == "" || path == dir || (len(path) > len(dir) && path[len(dir)] == '/' && path[:len(dir)] == dir)
}

// ack tells the change feed, if any, that the pass landed.
func (res *ScanResult) ack() {
	if res != nil && res.Ack != nil {
		res.Ack()
	}
}

// finish derives ToParse from the stamps taken, and ToDelete from the known
// files at or under the paths looked at that the pass did not find: the file
// is no longer there, or no longer one of the graph's. One that could not be
// read is neither.
func (res *ScanResult) finish(known map[string]FileStamp, looked []string) {
	for path, stamp := range res.Stamps {
		old, exists := known[path]
		if !exists || old.Hash != stamp.Hash {
			res.ToParse = append(res.ToParse, path)
		}
	}
	in := func(path string, dirs []string) bool {
		return slices.ContainsFunc(dirs, func(dir string) bool { return atOrUnder(path, dir) })
	}
	for path := range known {
		if _, found := res.Stamps[path]; !found && in(path, looked) && !in(path, res.Unread) {
			res.ToDelete = append(res.ToDelete, path)
		}
	}
	sort.Strings(res.ToParse)
	sort.Strings(res.ToDelete)
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
