package turnstore

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// errLinked: a link stands somewhere on the journal's own path. The journal is
// then not used at all: what is behind the link is somebody else's.
var errLinked = errors.New("a link stands in the place of the journal of changes")

type ownKind int

const (
	ownDir ownKind = iota
	ownFile
)

// own is the path of a folder or a file of the store. Everything the store
// opens, writes or deletes for itself goes through here: no part of the path,
// from .orchestra down, may be a link or a junction, wherever it leads, and
// what is there already must be of its kind. A part that is not there is fine.
func (s *Store) own(kind ownKind, parts ...string) (string, error) {
	path := filepath.Join(append([]string{s.dir}, parts...)...)
	there := path
	var fi os.FileInfo
	for {
		var err error
		if fi, err = os.Lstat(there); err == nil {
			break
		}
		if !isAbsent(err) {
			return "", fmt.Errorf("the journal of changes: %w", err)
		}
		up := filepath.Dir(there)
		if up == there {
			return "", fmt.Errorf("the journal of changes: %w", err)
		}
		there = up
	}
	// The real name of what is there tells a link anywhere above it too.
	real, err := fsutil.RealPath(there)
	if err != nil || !sameName(real, there) {
		return "", errLinked
	}
	switch {
	case there != path && !fi.IsDir(), there == path && kind == ownDir && !fi.IsDir():
		return "", fmt.Errorf("the journal of changes: %s is not a folder", filepath.Base(there))
	case there == path && kind == ownFile && !fi.Mode().IsRegular():
		return "", fmt.Errorf("the journal of changes: %s is not a file", filepath.Base(there))
	}
	return path, nil
}

// ownFolder makes a folder of the store: it holds the text of the project's
// files, and is nobody else's to read.
func (s *Store) ownFolder(parts ...string) (string, error) {
	path, err := s.own(ownDir, parts...)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(path, 0o700); err != nil {
		return "", fmt.Errorf("the journal of changes: %w", err)
	}
	return s.own(ownDir, parts...)
}

func isAbsent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

func sameName(a, b string) bool {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// The names the store gives to its files: a body, one whose writing was cut,
// and the marker of a gap. Nothing else in its folders is the store's to
// delete.
var (
	bodyName   = regexp.MustCompile(`^[0-9a-f]{64}(\.tmp-[0-9]+)?$`)
	markerName = regexp.MustCompile(`^([^~]+)~[a-z2-7]{26}$`)
)

// ownEntries are the store's own files in one of its folders.
func (s *Store) ownEntries(folder string, name *regexp.Regexp) ([]fs.DirEntry, error) {
	path, err := s.own(ownDir, folder)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(path)
	if isAbsent(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the journal of changes: %w", err)
	}
	var out []fs.DirEntry
	for _, e := range entries {
		if e.Type().IsRegular() && name.MatchString(e.Name()) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (s *Store) removeOwn(parts ...string) error {
	path, err := s.own(ownFile, parts...)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !isAbsent(err) {
		return err
	}
	return nil
}

// --- gaps ---

// mark leaves a sign, beside the logs, that a line of this chat was not
// written: should this process end before it is, the next one knows that
// something is missing. An empty file often fits where a line did not. Where
// not even that can be made, as when the whole of .orchestra/turns refuses
// writing, the gap is known to this process only.
func (s *Store) mark(sess *chatLog) {
	if s.locked != nil || sess.marker != "" {
		return
	}
	if _, err := s.ownFolder(gapsDir); err != nil {
		return
	}
	name := sess.name + "~" + strings.ToLower(rand.Text())
	path, err := s.own(ownFile, gapsDir, name)
	if err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return
	}
	_ = f.Close()
	sess.marker = name
}

// markersOf are the markers of a chat.
func (s *Store) markersOf(name string) ([]string, error) {
	entries, err := s.ownEntries(gapsDir, markerName)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if markerName.FindStringSubmatch(e.Name())[1] == name {
			out = append(out, e.Name())
		}
	}
	return out, nil
}
