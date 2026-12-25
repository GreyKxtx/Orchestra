package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/execpolicy"
	"github.com/orchestra/orchestra/internal/gitignore"
	"github.com/orchestra/orchestra/internal/plan"
	toolsfs "github.com/orchestra/orchestra/internal/tools/fs"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/protocol"
)

// shadowWorkspace is where a preview turn runs its commands: a copy of the
// workspace with the turn's staged edits written over it. A command sees the
// edits the model made (a test runs against the code it just changed, not
// the code on disk), what the command writes comes back to the turn as
// staged edits, and the workspace itself is never touched — a preview
// changes nothing, which is what a remote client was promised when the core
// refused every command in one.
//
// The copy leaves out .git and .orchestra (shadow_repos.go). Of the project's exclude_dirs one
// that holds dependencies (node_modules) is linked in, so a command that
// writes into it writes into the workspace's own; any other (dist, build) is
// copied while it is small, since that is where a build writes, and left out
// when it is not. Nothing on this side is ever written through a link. Files
// are copied once, on the turn's first command; before each command the copy
// is brought up to date with the files that changed on disk and with the
// staged edits, and after it the files the command changed are staged — but
// for what the project's .gitignore files name or exclude_dirs hold: a build's
// output is no edit.
type shadowWorkspace struct {
	home     *shadowHome
	root     string
	src      string
	given    string // src as the runner names it, which may be a link to it
	excludes map[string]bool
	// records are the project's protected records where they are now
	// (Runner.PlacedRecords). Set by shadowFor.
	records func() (plan.Records, error)

	mu sync.Mutex
	// shadow is what the shadow holds for each path, as this side wrote it;
	// a file whose stamp moved was written by a command.
	shadow map[string]fileStamp
	// disk is the workspace file each unstaged copy came from; a file whose
	// stamp moved on disk is copied again.
	disk map[string]fileStamp
	// staged is the set of paths the last sync wrote from the overlay.
	staged map[string]bool
	// linked is the set of excluded directories linked in, copied of those
	// copied; unseen is what a command cannot see — an excluded directory that
	// is neither, a staged file under a linked one — true once the model was
	// told.
	linked map[string]bool
	copied map[string]bool
	unseen map[string]bool
	// opened is the set of excluded directories that would be linked but hold a
	// repository: real ones here, with what is in them linked or copied.
	opened map[string]bool
	// ignored is the ignored output commands left in the shadow, so that each
	// is reported when it is written and not after every command since.
	ignored map[string]fileStamp
	// synced is when the last sync ended: the command writes after it.
	synced time.Time
	// env is the environment of a command here, as of the last ready.
	env []string
}

type fileStamp struct {
	size    int64
	modTime time.Time
	hash    string
}

// Limits for the copy: a workspace past them keeps refusing commands in a
// preview, with the reason. Variables so a test can lower them.
var (
	shadowMaxFiles       = 20000
	shadowMaxBytes int64 = 512 << 20

	// The same for what is copied of the excluded directories, all together.
	shadowMaxExcludedFiles       = 5000
	shadowMaxExcludedBytes int64 = 128 << 20
)

// shadowLinkedDirs are the excluded directories a project only reads from
// between two installs, and too large to copy.
var shadowLinkedDirs = map[string]bool{
	"node_modules": true, "bower_components": true, "jspm_packages": true, "vendor": true, "Pods": true,
	".venv": true, "venv": true, "__pypackages__": true, ".tox": true, ".gradle": true, ".yarn": true, ".pnpm-store": true,
}

// shadowMaxStagedBytes is the largest file a command wrote that is staged
// back; a build output past it stays in the shadow.
const shadowMaxStagedBytes = 1 << 20

var errShadowTooLarge = errors.New("the workspace is too large to copy for a preview")

func newShadowWorkspace(ctx context.Context, src string, excludeDirs []string, records func() (plan.Records, error)) (*shadowWorkspace, error) {
	given := src
	if info, err := os.Lstat(src); err == nil && !info.IsDir() {
		// A walk does not enter a link, not even as its root.
		if src, err = fsutil.RealPath(src); err != nil {
			return nil, err
		}
	}
	s := &shadowWorkspace{
		src:      src,
		given:    given,
		records:  records,
		excludes: make(map[string]bool, len(excludeDirs)),
		shadow:   make(map[string]fileStamp),
		disk:     make(map[string]fileStamp),
		staged:   make(map[string]bool),
		linked:   make(map[string]bool),
		copied:   make(map[string]bool),
		opened:   make(map[string]bool),
		unseen:   make(map[string]bool),
		ignored:  make(map[string]fileStamp),
	}
	for _, d := range excludeDirs {
		if d = strings.Trim(filepath.ToSlash(strings.TrimSpace(d)), "/"); d != "" {
			s.excludes[d] = true
		}
	}
	if err := s.measure(ctx); err != nil {
		return nil, err
	}
	home, err := newShadowHome()
	if err != nil {
		return nil, err
	}
	s.home, s.root = home, home.root()
	if err := s.refreshFromDisk(ctx); err != nil {
		home.remove()
		return nil, err
	}
	return s, nil
}

// Root is the directory commands run in.
func (s *shadowWorkspace) Root() string { return s.root }

// Close removes the copy.
func (s *shadowWorkspace) Close() {
	if s == nil {
		return
	}
	s.home.remove()
}

// skipDir reports whether a directory of the workspace stays out of the
// copy: the always-skipped ones and exclude_dirs, matched by name at any
// depth and by workspace-relative path.
func (s *shadowWorkspace) skipDir(rel, name string) bool {
	return neverInShadow(name) || s.excludes[name] || s.excludes[rel]
}

// measure refuses a workspace past the limits, before anything is copied: the
// refusal costs a look at the tree, so it need not be remembered, and a
// workspace that shrank is taken at the next command.
func (s *shadowWorkspace) measure(ctx context.Context) error {
	files, bytes := 0, int64(0)
	return filepath.WalkDir(s.src, func(path string, d fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if path == s.src {
				return walkErr
			}
			return nil
		}
		if d.IsDir() {
			rel, err := filepath.Rel(s.src, path)
			if err == nil && rel != "." && s.skipDir(filepath.ToSlash(rel), d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		files++
		bytes += info.Size()
		if files > shadowMaxFiles || bytes > shadowMaxBytes {
			return errShadowTooLarge
		}
		return nil
	})
}

// refreshFromDisk copies into the shadow the workspace files that are not
// there yet or changed since they were copied, and drops the ones that are
// gone. Staged paths are left to sync. It stops with ctx, and the next one goes
// on from there.
func (s *shadowWorkspace) refreshFromDisk(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := make(map[string]bool, len(s.disk))
	var links []string // what is in the opened directories
	room := excludedRoom{files: shadowMaxExcludedFiles, bytes: shadowMaxExcludedBytes}
	records, placeErr := s.records()
	holdsRecord := func(rel string) bool {
		_, ok := records.HoldsOwned(rel)
		return ok || placeErr != nil
	}
	err := filepath.WalkDir(s.src, func(path string, d fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if path == s.src {
				return walkErr
			}
			return nil
		}
		rel, err := filepath.Rel(s.src, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			var enter bool
			var err error
			switch {
			case s.opened[parentOf(rel)]:
				if s.opened[rel] {
					return nil
				}
				if neverInShadow(d.Name()) {
					return filepath.SkipDir
				}
				if !holdsRecord(rel) {
					links = append(links, rel)
					return filepath.SkipDir
				}
				enter, err = s.copyWhole(ctx, rel, path, &room)
			case !s.skipDir(rel, d.Name()) || s.inCopied(rel):
				return nil
			default:
				enter, err = s.copyExcluded(ctx, rel, path, &room, holdsRecord)
			}
			if err != nil {
				return err
			}
			if !enter {
				return filepath.SkipDir
			}
			return nil
		}
		if neverInShadow(d.Name()) {
			return nil
		}
		if !d.Type().IsRegular() {
			if s.opened[parentOf(rel)] {
				// A link, as package managers make them.
				if info, err := os.Stat(path); err != nil || !info.IsDir() {
					s.cannotSee(rel)
				} else if leadsTo(s.src, rel, holdsRecord) {
					if err := s.unlink(rel); err != nil {
						return err
					}
					s.cannotSee(rel)
				} else {
					links = append(links, rel)
				}
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if s.opened[parentOf(rel)] && !room.takeFile(info) {
			s.cannotSee(rel)
			return nil
		}
		seen[rel] = true
		if s.staged[rel] {
			return nil
		}
		if prev, ok := s.disk[rel]; ok && prev.size == info.Size() && prev.modTime.Equal(info.ModTime()) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		stamp, err := s.write(rel, data, info.Mode().Perm())
		if err != nil {
			return err
		}
		s.disk[rel] = fileStamp{size: info.Size(), modTime: info.ModTime(), hash: stamp.hash}
		return nil
	})
	if err != nil {
		return err
	}
	if err := s.linkExcluded(ctx, links...); err != nil {
		return err
	}
	for rel := range s.disk {
		if !seen[rel] && !s.staged[rel] {
			s.remove(rel)
		}
	}
	return nil
}

// excludedRoom is how much more of the excluded directories can be copied.
type excludedRoom struct {
	files int
	bytes int64
}

// take reports whether the directory at path fits, without what is linked in
// it, and counts it if it does.
func (r *excludedRoom) take(ctx context.Context, path string, excludes map[string]bool) bool {
	left := *r
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err != nil {
			if p == path {
				return err
			}
			return nil
		}
		if d.IsDir() {
			if name := d.Name(); p != path && (neverInShadow(name) || shadowLinkedDirs[name] && excludes[name]) {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		left.files--
		left.bytes -= info.Size()
		if left.files < 0 || left.bytes < 0 {
			return errShadowTooLarge
		}
		return nil
	})
	if err != nil {
		return false
	}
	*r = left
	return true
}

// copyExcluded reports whether an excluded directory is copied like the rest
// of the workspace. One of dependencies is linked instead, unless a record lies
// in it: through the link a command would change the record itself. One that is
// neither is left out, and collect says so: a command that fails for the lack of
// it would otherwise read as the edit's fault. An error is a link that has to go
// and does not: no command may run beside it.
func (s *shadowWorkspace) copyExcluded(ctx context.Context, rel, path string, room *excludedRoom, holdsRecord func(rel string) bool) (bool, error) {
	name := filepath.Base(path)
	if neverInShadow(name) {
		return false, nil
	}
	// One that is open is no link: what is in it is judged piece by piece.
	if shadowLinkedDirs[name] && (s.opened[rel] || !holdsRecord(rel)) {
		return s.linkOrOpen(ctx, rel, path)
	}
	return s.copyWhole(ctx, rel, path, room)
}

// copyWhole reports whether the directory is copied, for which there may be no
// room. A link to it from before goes.
func (s *shadowWorkspace) copyWhole(ctx context.Context, rel, path string, room *excludedRoom) (bool, error) {
	if err := s.unlink(rel); err != nil {
		return false, err
	}
	if room.take(ctx, path, s.excludes) {
		s.copied[rel] = true
		delete(s.unseen, rel)
		return true, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	delete(s.copied, rel)
	s.cannotSee(rel)
	return false, nil
}

// unlink takes away the links at and in the excluded directory rel, which is
// going to be a copy.
func (s *shadowWorkspace) unlink(rel string) error {
	delete(s.opened, rel)
	for at := range s.linked {
		if at != rel && !strings.HasPrefix(at, rel+"/") {
			continue
		}
		link := filepath.Join(s.root, filepath.FromSlash(at))
		// A command may have put a directory of its own in the link's place.
		if info, err := os.Lstat(link); err != nil || !info.IsDir() {
			if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("the link to %s, which holds records, cannot be removed: %w", at, err)
			}
		}
		delete(s.linked, at)
	}
	return nil
}

// inCopied reports a directory inside an excluded one that is copied: the
// decision was made for the whole of it. Dependencies are linked wherever they
// lie.
func (s *shadowWorkspace) inCopied(rel string) bool {
	name := rel[strings.LastIndexByte(rel, '/')+1:]
	if neverInShadow(name) || shadowLinkedDirs[name] && s.excludes[name] {
		return false
	}
	for dir := parentOf(rel); dir != ""; dir = parentOf(dir) {
		if s.copied[dir] {
			return true
		}
	}
	return false
}

func parentOf(rel string) string {
	return rel[:max(strings.LastIndexByte(rel, '/'), 0)]
}

// excluded reports a file under a directory that skipDir names.
func (s *shadowWorkspace) excluded(rel string) bool {
	for dir := parentOf(rel); dir != ""; dir = parentOf(dir) {
		if s.skipDir(dir, dir[strings.LastIndexByte(dir, '/')+1:]) {
			return true
		}
	}
	return false
}

// holdsOurs reports whether the shadow's directory rel holds something this
// side put there: a copy of an excluded directory, or a staged file.
func (s *shadowWorkspace) holdsOurs(rel string) bool {
	if s.copied[rel] || s.opened[rel] || s.inCopied(rel) {
		return true
	}
	for path := range s.staged {
		if strings.HasPrefix(path, rel+"/") {
			return true
		}
	}
	return false
}

func (s *shadowWorkspace) cannotSee(rel string) {
	if !s.unseen[rel] {
		s.unseen[rel] = false
	}
}

// linkExcluded links excluded directories into the shadow.
func (s *shadowWorkspace) linkExcluded(ctx context.Context, rels ...string) error {
	rels = slices.DeleteFunc(rels, func(rel string) bool { return s.linked[rel] })
	made := make([]bool, len(rels))
	stopped := atOnce(ctx, len(rels), func(i int) {
		dst := filepath.Join(s.root, filepath.FromSlash(rels[i]))
		made[i] = os.MkdirAll(filepath.Dir(dst), 0o755) == nil &&
			linkDir(filepath.Join(s.src, filepath.FromSlash(rels[i])), dst) == nil
	})
	for i, rel := range rels {
		if made[i] {
			s.linked[rel] = true
			delete(s.unseen, rel)
			continue
		}
		if stopped != nil {
			continue
		}
		// A directory of that name a command made is there to be used.
		if _, err := os.Lstat(filepath.Join(s.root, filepath.FromSlash(rel))); err != nil {
			s.cannotSee(rel)
		}
	}
	return stopped
}

var errThroughLink = errors.New("the path leads through a link out of the preview's copy")

// throughLink reports whether rel lies under a link in the shadow. What is
// there belongs to somebody else — the workspace's own node_modules, or where
// a command's link leads — and is not this side's to write or remove. A
// junction is no symlink to the standard library, but no directory either.
func (s *shadowWorkspace) throughLink(rel string) bool {
	dir := s.root
	for _, name := range strings.Split(parentOf(rel), "/") {
		if name == "" {
			return false
		}
		dir = filepath.Join(dir, name)
		info, err := os.Lstat(dir)
		if err != nil {
			return false
		}
		if !info.IsDir() {
			return true
		}
	}
	return false
}

// write puts content at rel in the shadow and records what it holds.
func (s *shadowWorkspace) write(rel string, data []byte, perm os.FileMode) (fileStamp, error) {
	dst := filepath.Join(s.root, filepath.FromSlash(rel))
	// Before the first command there is nothing in the way but the links made
	// here, over directories nothing is copied into.
	if !s.synced.IsZero() || s.linkedAbove(rel) {
		if s.throughLink(rel) {
			return fileStamp{}, fmt.Errorf("shadow %s: %w", rel, errThroughLink)
		}
		if info, err := os.Lstat(dst); err == nil && !info.Mode().IsRegular() && !info.IsDir() {
			// A link a command put in the file's place is replaced, not
			// followed.
			_ = os.Remove(dst)
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fileStamp{}, fmt.Errorf("shadow %s: %w", rel, err)
	}
	if perm == 0 {
		perm = 0o644
	}
	if err := os.WriteFile(dst, data, perm|0o200); err != nil {
		return fileStamp{}, fmt.Errorf("shadow %s: %w", rel, err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		return fileStamp{}, fmt.Errorf("shadow %s: %w", rel, err)
	}
	stamp := fileStamp{size: info.Size(), modTime: info.ModTime(), hash: fsutil.ComputeSHA256(data)}
	s.shadow[rel] = stamp
	return stamp, nil
}

func (s *shadowWorkspace) linkedAbove(rel string) bool {
	for dir := parentOf(rel); dir != ""; dir = parentOf(dir) {
		if s.linked[dir] {
			return true
		}
	}
	return false
}

func (s *shadowWorkspace) remove(rel string) {
	if !s.throughLink(rel) {
		_ = os.Remove(filepath.Join(s.root, filepath.FromSlash(rel)))
	}
	delete(s.shadow, rel)
	delete(s.disk, rel)
}

// sync writes the overlay's staged edits into the shadow and puts back the
// workspace file under a path that is no longer staged.
func (s *shadowWorkspace) sync(ctx context.Context, overlay *toolsfs.Overlay) error {
	if err := s.refreshFromDisk(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current := overlay.StagedFileContent()
	for rel := range current {
		if s.throughLink(rel) {
			s.cannotSee(rel)
			delete(current, rel)
		}
	}
	for rel := range s.staged {
		if _, still := current[rel]; still {
			continue
		}
		delete(s.staged, rel)
		src := filepath.Join(s.src, filepath.FromSlash(rel))
		// Stamped before it is read, so that a change in between is copied
		// next time; and gone at either moment is gone.
		info, err := os.Stat(src)
		if err != nil {
			s.remove(rel)
			continue
		}
		data, err := os.ReadFile(src)
		if err != nil {
			s.remove(rel)
			continue
		}
		stamp, err := s.write(rel, data, info.Mode().Perm())
		if err != nil {
			return err
		}
		s.disk[rel] = fileStamp{size: info.Size(), modTime: info.ModTime(), hash: stamp.hash}
	}
	for _, rel := range overlay.RemovedPaths() {
		s.remove(rel)
	}
	for rel, content := range current {
		s.staged[rel] = true
		if prev, ok := s.shadow[rel]; ok && prev.hash == fsutil.ComputeSHA256([]byte(content)) {
			continue
		}
		if _, err := s.write(rel, []byte(content), 0); err != nil {
			return err
		}
	}
	s.synced = time.Now()
	return nil
}

// shadowClockStep is more than the step a file system's clock moves in (up to
// 10 ms on Linux, 16 ms on Windows).
const shadowClockStep = 20 * time.Millisecond

// untouched reports whether a file of the size and time in prev is the one
// this side wrote. A file written so shortly before the command started that
// the command's own write could carry the same time is judged by its content.
func (s *shadowWorkspace) untouched(path string, prev fileStamp) bool {
	if prev.modTime.Before(s.synced.Add(-shadowClockStep)) {
		return true
	}
	data, err := os.ReadFile(path)
	return err != nil || fsutil.ComputeSHA256(data) == prev.hash
}

// collect stages into the overlay the files a command changed or created in
// the shadow, and reports what it staged and what it left: a file that is
// ignored by the project's .gitignore or in an excluded directory, binary or
// larger than shadowMaxStagedBytes (a build output) stays in the shadow, and a file the
// command deleted stays in the workspace. A file the turn itself staged is the
// turn's, ignored or not.
//
// A record only its own tool changes, and a file whose new text a check
// refuses, is not staged and does not stay: the next command finds the real one.
func (s *shadowWorkspace) collect(ctx context.Context, overlay *toolsfs.Overlay, client *toolsfs.Client) (staged []string, note string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	client = client.At(ctx)
	var skipped, deleted, output, crossing, ways, protected, refused, reasons []string
	type change struct {
		rel, content, read string
		stamp              fileStamp
	}
	var changes []change
	records, placeErr := s.records()
	owned := func(rel string) bool { _, ok := records.Owns(rel); return ok }
	// Directories that are entered for the records in them and nothing else.
	forRecords := map[string]bool{}
	seen := make(map[string]bool, len(s.shadow))
	// Read from the shadow: the turn may have staged a .gitignore, and the
	// command may have written one.
	ignores := gitignore.Open(s.root)
	_ = filepath.WalkDir(s.root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == s.root {
				return walkErr
			}
			return nil
		}
		rel, err := filepath.Rel(s.root, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if forRecords[parentOf(rel)] || s.skipDir(rel, d.Name()) && !s.holdsOurs(rel) {
				if _, ok := records.HoldsOwned(rel); !ok {
					return filepath.SkipDir
				}
				forRecords[rel] = true
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		seen[rel] = true
		if prev, ok := s.shadow[rel]; ok && prev.size == info.Size() && prev.modTime.Equal(info.ModTime()) && s.untouched(path, prev) {
			return nil
		}
		if placeErr != nil {
			refused = append(refused, rel)
			return nil
		}
		if leadsTo(s.src, rel, owned) {
			if prev, ok := s.shadow[rel]; ok {
				if data, err := os.ReadFile(path); err == nil && fsutil.ComputeSHA256(data) == prev.hash {
					s.shadow[rel] = fileStamp{size: info.Size(), modTime: info.ModTime(), hash: prev.hash}
					return nil
				}
			}
			protected = append(protected, rel)
			return nil
		}
		if forRecords[parentOf(rel)] {
			return nil
		}
		if !s.staged[rel] && (s.excluded(rel) || ignores.Ignored(rel, false)) {
			// The walk still enters ignored directories: files copied from
			// the workspace's own are in s.shadow, and one that is not seen
			// counts as deleted.
			if prev, ok := s.ignored[rel]; !ok || prev.size != info.Size() || !prev.modTime.Equal(info.ModTime()) {
				s.ignored[rel] = fileStamp{size: info.Size(), modTime: info.ModTime()}
				output = append(output, rel)
			}
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		hash := fsutil.ComputeSHA256(data)
		if prev, ok := s.shadow[rel]; ok && prev.hash == hash {
			s.shadow[rel] = fileStamp{size: info.Size(), modTime: info.ModTime(), hash: hash}
			return nil
		}
		large := info.Size() > shadowMaxStagedBytes || looksBinary(data)
		if large && leadsTo(s.src, rel, records.HoldsValue) {
			// The settings are judged before their size: a refused text does not
			// stay for the next command.
			if err := overlay.CheckFromCommand(ctx, client, rel, string(data)); err != nil {
				refused = append(refused, rel)
				reasons = append(reasons, refusalText(rel, err.Err))
				return nil
			}
		}
		if large {
			skipped = append(skipped, rel)
			s.shadow[rel] = fileStamp{size: info.Size(), modTime: info.ModTime(), hash: hash}
			return nil
		}
		// The version the command read: the turn's own as it was synced, else
		// the copy of the disk's. The disk may have moved on meanwhile.
		read := s.disk[rel].hash
		if s.staged[rel] {
			read = s.shadow[rel].hash
		}
		changes = append(changes, change{rel, string(data), read, fileStamp{size: info.Size(), modTime: info.ModTime(), hash: hash}})
		return nil
	})
	// All of them are one change: where an import leads may be told by another
	// file of the same command, and by the settings before anything else.
	slices.SortStableFunc(changes, func(a, b change) int {
		switch x, y := isSettings(a.rel), isSettings(b.rel); {
		case x == y:
			return 0
		case x:
			return -1
		}
		return 1
	})
	for _, c := range changes {
		client.AlsoWrites(c.rel)
	}
	for _, c := range changes {
		err := overlay.StageFromCommand(ctx, client, c.rel, c.content, c.read)
		var boundary *BoundaryError
		if errors.As(err, &boundary) {
			_, there := s.disk[c.rel]
			s.putBack(overlay, c.rel)
			crossing = append(crossing, boundary.what())
			for _, way := range []string{boundary.wayOut(), movedByCommand} {
				if (way != movedByCommand || !there && boundary.Hidden == nil) && !slices.Contains(ways, way) {
					ways = append(ways, way)
				}
			}
			continue
		}
		var no *toolsfs.RefusedResult
		if errors.As(err, &no) {
			refused = append(refused, c.rel)
			reasons = append(reasons, refusalText(c.rel, no.Err))
			continue
		}
		if err != nil {
			skipped = append(skipped, c.rel)
			continue
		}
		s.shadow[c.rel] = c.stamp
		s.staged[c.rel] = true
		staged = append(staged, c.rel)
	}
	if placeErr != nil && len(refused) > 0 {
		reasons = append(reasons, someOf(refused)+": "+placeErr.Error())
	}
	for _, rel := range append(append([]string(nil), protected...), refused...) {
		s.remove(rel)
	}
	for rel := range s.shadow {
		if !seen[rel] {
			if s.staged[rel] || !s.excluded(rel) && !ignores.Ignored(rel, false) {
				deleted = append(deleted, rel)
			}
			delete(s.shadow, rel)
			delete(s.disk, rel)
			delete(s.staged, rel)
		}
	}
	for rel := range s.ignored {
		if !seen[rel] {
			delete(s.ignored, rel)
		}
	}
	var missing []string
	for rel, told := range s.unseen {
		if !told {
			missing = append(missing, rel)
			s.unseen[rel] = true
		}
	}
	sort.Strings(staged)
	sort.Strings(missing)
	var parts []string
	if len(staged) > 0 {
		parts = append(parts, "the command's changes to "+strings.Join(staged, ", ")+" are staged with this turn's edits")
	}
	if len(crossing) > 0 {
		parts = append(parts, "not staged, and put back here as it was, because it crosses a boundary: "+someOf(crossing)+". "+strings.Join(ways, " "))
	}
	if said := client.Boundaries(); said != "" {
		parts = append(parts, said)
	}
	if len(skipped) > 0 {
		parts = append(parts, "not staged (binary or over 1 MiB): "+someOf(skipped))
	}
	if len(protected) > 0 {
		parts = append(parts, "not staged, changed only by its own tool: "+someOf(protected))
	}
	if len(reasons) > 0 {
		parts = append(parts, "not staged: "+strings.Join(reasons, "; "))
	}
	if len(output) > 0 {
		parts = append(parts, "left in the preview, as build output (.gitignore or exclude_dirs names them): "+someOf(output)+" (write one with the write tool if the turn is meant to change it)")
	}
	if len(deleted) > 0 {
		parts = append(parts, "deleted by the command in the preview only: "+someOf(deleted))
	}
	if len(missing) > 0 {
		parts = append(parts, "commands here cannot see "+someOf(missing)+": an excluded directory too large to copy or that could not be linked, or a staged file in a linked one")
	}
	return staged, strings.Join(parts, "; ")
}

// putBack undoes what a command did to a file whose change was refused: it is
// again what the turn sees, or not there.
func (s *shadowWorkspace) putBack(overlay *toolsfs.Overlay, rel string) {
	content, ok := overlay.CurrentContent(rel)
	if !ok {
		s.remove(rel)
		return
	}
	src, err := os.Stat(filepath.Join(s.src, filepath.FromSlash(rel)))
	perm := os.FileMode(0)
	if err == nil {
		perm = src.Mode().Perm()
	}
	stamp, werr := s.write(rel, []byte(content), perm)
	if werr == nil && err == nil && !s.staged[rel] {
		s.disk[rel] = fileStamp{size: src.Size(), modTime: src.ModTime(), hash: stamp.hash}
	}
}

// movedByCommand is said of a refused file that is new here.
const movedByCommand = "A file that a command moved is a new one here: move it with fs.rename, which keeps what it imported before."

// refusalText is why a check refused rel, for a note: named once, and without
// the code of the error.
func refusalText(rel string, err error) string {
	msg := err.Error()
	if pe, ok := protocol.AsError(err); ok {
		msg = pe.Message
	}
	if strings.HasPrefix(msg, rel) {
		return msg
	}
	return rel + ": " + msg
}

// someOf lists paths for a note, a few by name and the rest by their number:
// a build writes thousands.
func someOf(paths []string) string {
	const most = 8
	sort.Strings(paths)
	if len(paths) <= most {
		return strings.Join(paths, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(paths[:most], ", "), len(paths)-most)
}

// looksBinary reports a NUL byte in the first 8 KiB.
func looksBinary(data []byte) bool {
	if len(data) > 8192 {
		data = data[:8192]
	}
	return bytes.IndexByte(data, 0) >= 0
}

// shadowFor is the shadow workspace of overlay, made on first use. An error is
// this command's: the next one tries again, since a full disk is emptied and a
// workspace too large to copy is cleaned. It takes a while, so it holds up
// nobody but who asks for the same one, and stops with ctx.
func (r *Runner) shadowFor(ctx context.Context, overlay *toolsfs.Overlay) (*shadowWorkspace, error) {
	if r == nil {
		return nil, errors.New("runner is nil")
	}
	leave, err := r.shadowUse.enter(ctx, overlay)
	if err != nil {
		return nil, err
	}
	defer leave()
	return r.makeShadow(ctx, overlay)
}

func (r *Runner) shadowRecords() (plan.Records, error) {
	// The place of the tasks may have changed since the last command.
	r.RefreshRecords()
	return r.PlacedRecords()
}

var errRunnerClosed = errors.New("the runner is closed")

// makeShadow is shadowFor for who has entered shadowUse.
func (r *Runner) makeShadow(ctx context.Context, overlay *toolsfs.Overlay) (*shadowWorkspace, error) {
	r.shadowMu.Lock()
	sh, closed := r.shadows[overlay], r.shadowsClosed
	r.shadowMu.Unlock()
	switch {
	case closed: // the one that is there goes, too
		return nil, errRunnerClosed
	case sh != nil:
		return sh, nil
	case overlay.Ended():
		return nil, errors.New("the agent it was for is done")
	}
	sh, err := newShadowWorkspace(ctx, r.workspaceRoot, r.excludeDirs, r.shadowRecords)
	if err != nil {
		return nil, err
	}
	r.shadowMu.Lock()
	closed = r.shadowsClosed
	if !closed {
		if r.shadows == nil {
			r.shadows = make(map[*toolsfs.Overlay]*shadowWorkspace)
		}
		r.shadows[overlay] = sh
	}
	r.shadowMu.Unlock()
	if closed {
		sh.Close()
		return nil, errRunnerClosed
	}
	return sh, nil
}

// shadowOf is the shadow overlay has, or nil.
func (r *Runner) shadowOf(overlay *toolsfs.Overlay) *shadowWorkspace {
	r.shadowMu.Lock()
	defer r.shadowMu.Unlock()
	return r.shadows[overlay]
}

// readyShadow is the shadow of the agent behind ctx, up to date and with the
// environment its commands get.
func (r *Runner) readyShadow(ctx context.Context) (*shadowWorkspace, error) {
	overlay := r.overlayAt(ctx)
	leave, err := r.shadowUse.enter(ctx, overlay)
	if err != nil {
		return nil, err
	}
	defer leave()
	sh, err := r.makeShadow(ctx, overlay)
	if err != nil {
		return nil, err
	}
	if err := sh.sync(ctx, overlay); err != nil {
		return nil, err
	}
	env, err := withCeilings(execpolicy.WithoutGitRepository(r.CommandEnv()), sh.ceilings())
	if err != nil {
		return nil, err
	}
	sh.mu.Lock()
	sh.env = env
	sh.mu.Unlock()
	return sh, nil
}

// closeShadowOf removes the shadow of overlay: a turn that closed, a task
// layer that was dropped or committed. One that is being made or brought up to
// date is waited for, and none is made afterwards.
func (r *Runner) closeShadowOf(overlay *toolsfs.Overlay) {
	if r == nil {
		return
	}
	leave, err := r.shadowUse.enter(context.Background(), overlay)
	if err != nil {
		return // never: this context does not end
	}
	defer leave()
	overlay.End()
	r.shadowMu.Lock()
	sh := r.shadows[overlay]
	delete(r.shadows, overlay)
	r.shadowMu.Unlock()
	sh.Close()
}

func (r *Runner) closeShadows() {
	if r == nil {
		return
	}
	r.shadowMu.Lock()
	r.shadowsClosed = true
	all := slices.Collect(maps.Keys(r.shadows))
	r.shadowMu.Unlock()
	for _, overlay := range all {
		r.closeShadowOf(overlay)
	}
}

// commandsInShadow reports whether the command behind ctx runs in a shadow:
// a preview the runner would otherwise refuse commands in, or a task layer
// of any staging turn. A layer's edits are on no disk until it commits, even
// when the turn applies as it goes, so a command on the real tree would miss
// them and write past the layer (ORC-8).
func (r *Runner) commandsInShadow(ctx context.Context, t *Turn) bool {
	if t.CommandsInShadow() {
		return true
	}
	return r != nil && r.shadowExec && t.DryRun() && InLayer(ctx)
}

// VerificationRoot is where the runtime verifies the edits of the agent
// behind ctx — builds, tests, acceptance checks, a typecheck. In a preview
// with exec.shadow on it is the agent's shadow workspace, brought up to date
// with its staged edits, and inShadow is true; otherwise the workspace root.
// A preview whose workspace cannot be shadowed gets the error the commands
// get, so the caller can say why it skipped.
func (r *Runner) VerificationRoot(ctx context.Context) (root string, inShadow bool, err error) {
	if r == nil {
		return "", false, errors.New("runner is nil")
	}
	t := r.TurnAt(ctx)
	if !t.DryRun() || !r.shadowExec {
		return r.workspaceRoot, false, nil
	}
	sh, err := r.readyShadow(ctx)
	if err != nil {
		return "", false, err
	}
	return sh.Root(), true, nil
}
