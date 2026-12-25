package tools

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// The shadow holds no repository, but git looks for one from the folder it
// runs in upwards, and by the real path of that folder: from a folder linked
// into the shadow that is a path in the project. Two things keep it from the
// project's repositories. A command gets a ceiling (GIT_CEILING_DIRECTORIES)
// above the shadow and above every linked folder. And a folder that holds a
// repository is not linked: it is a real one in the shadow, with everything in
// it linked or copied but .git.
//
// Neither covers a repository deeper in a linked folder than the search goes,
// one a link inside such a folder leads to, or a command that names a path
// outside the shadow. And a linked folder is the real one, so for a program what
// lies above it is real too: one that steps out of it is in the project itself.
// The shadow is no sandbox.

// neverInShadow reports a name that has no place in the shadow, whatever
// exclude_dirs says: the repository's own store, in any spelling the file
// system takes for it, and Orchestra's records. In a linked worktree and a
// submodule .git is a file that names the repository.
func neverInShadow(name string) bool {
	return name == ".orchestra" || fsutil.IsGitPath(name)
}

const (
	// shadowRepoDepth is how many levels below a linked folder a repository is
	// looked for: vendor/host/user/project has it three down.
	shadowRepoDepth = 3
	// shadowRepoFolders is how many folders one search looks into at most.
	shadowRepoFolders = 50000
)

// repoSearches remembers what linked folders hold: a search reads thousands of
// folders of a large node_modules, and every command asks. running has the
// second to ask about a folder wait for the first one's answer.
var repoSearches = struct {
	running oneAtATime[string]
	mu      sync.Mutex
	done    map[string]repoSearch
}{done: map[string]repoSearch{}}

type repoSearch struct {
	repos   []string
	modTime time.Time
	at      time.Time
	took    time.Duration
}

// reposIn names the folders in dir, by their path from it, that hold a .git;
// "" is dir itself. What it found counts for as long as dir has the same
// entries, and for twenty times what the search took, so that a repository
// added further down is noticed too.
func reposIn(ctx context.Context, dir string) ([]string, error) {
	leave, err := repoSearches.running.enter(ctx, dir)
	if err != nil {
		return nil, err
	}
	defer leave()
	info, err := os.Stat(dir)
	if err != nil {
		return nil, nil
	}
	repoSearches.mu.Lock()
	last, ok := repoSearches.done[dir]
	repoSearches.mu.Unlock()
	if ok && last.modTime.Equal(info.ModTime()) && time.Since(last.at) < 20*last.took {
		return last.repos, nil
	}
	start := time.Now()
	repos, err := searchRepos(ctx, dir)
	if err != nil {
		return nil, err
	}
	repoSearches.mu.Lock()
	repoSearches.done[dir] = repoSearch{repos: repos, modTime: info.ModTime(), at: time.Now(), took: time.Since(start)}
	repoSearches.mu.Unlock()
	return repos, nil
}

func searchRepos(ctx context.Context, dir string) (repos []string, err error) {
	level, room := []string{""}, shadowRepoFolders
	for depth := 0; depth <= shadowRepoDepth && len(level) > 0; depth++ {
		level = level[:min(len(level), room)]
		room -= len(level)
		holds := make([]bool, len(level))
		inside := make([][]string, len(level))
		err := atOnce(ctx, len(level), func(i int) {
			path := filepath.Join(dir, filepath.FromSlash(level[i]))
			if depth == shadowRepoDepth {
				_, err := os.Lstat(filepath.Join(path, ".git"))
				holds[i] = err == nil
				return
			}
			entries, _ := os.ReadDir(path)
			for _, e := range entries {
				switch {
				case fsutil.IsGitPath(e.Name()):
					holds[i] = true
				case e.IsDir():
					inside[i] = append(inside[i], strings.TrimPrefix(level[i]+"/"+e.Name(), "/"))
				}
			}
		})
		if err != nil {
			return nil, err
		}
		for i, rel := range level {
			if holds[i] {
				repos = append(repos, rel)
			}
		}
		level = slices.Concat(inside...)
	}
	return repos, nil
}

// oneAtATime lets one caller in per key; the others wait as long as their
// contexts last.
type oneAtATime[K comparable] struct {
	mu   sync.Mutex
	busy map[K]chan struct{}
}

func (o *oneAtATime[K]) enter(ctx context.Context, key K) (leave func(), err error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		o.mu.Lock()
		left, busy := o.busy[key]
		if !busy {
			left = make(chan struct{})
			if o.busy == nil {
				o.busy = map[K]chan struct{}{}
			}
			o.busy[key] = left
			o.mu.Unlock()
			return func() {
				o.mu.Lock()
				delete(o.busy, key)
				o.mu.Unlock()
				close(left)
			}, nil
		}
		o.mu.Unlock()
		select {
		case <-left:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// atOnce calls do for 0 to n-1, several at a time: the file system answers many
// questions at once much faster than one after another. It stops with ctx, and
// says so.
func atOnce(ctx context.Context, n int, do func(i int)) error {
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(n, 16) {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n && ctx.Err() == nil; i = int(next.Add(1)) - 1 {
				do(i)
			}
		})
	}
	wg.Wait()
	return ctx.Err()
}

// linkOrOpen brings an excluded folder of dependencies into the shadow. It is
// linked, unless it holds a repository: then it and the folders on the way to
// the repository are opened, and the walk goes on inside.
func (s *shadowWorkspace) linkOrOpen(ctx context.Context, rel, path string) (opened bool, err error) {
	repos, err := reposIn(ctx, path)
	if err != nil {
		return false, err
	}
	for _, repo := range repos {
		if err := s.open(rel); err != nil {
			return false, err
		}
		at := rel
		if repo == "" {
			continue
		}
		for _, name := range strings.Split(repo, "/") {
			at += "/" + name
			if err := s.open(at); err != nil {
				return false, err
			}
		}
	}
	if !s.opened[rel] {
		err = s.linkExcluded(ctx, rel)
	}
	return s.opened[rel], err
}

// open makes rel a real folder of the shadow, in place of the link that may be
// there from before the repository was.
func (s *shadowWorkspace) open(rel string) error {
	if s.opened[rel] {
		return nil
	}
	dst := filepath.Join(s.root, filepath.FromSlash(rel))
	if info, err := os.Lstat(dst); err == nil && !info.IsDir() {
		if err := os.Remove(dst); err != nil { // the link, never what is behind it
			return fmt.Errorf("shadow %s: %w", rel, err)
		}
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("shadow %s: %w", rel, err)
	}
	delete(s.linked, rel)
	s.opened[rel] = true
	return nil
}

// takeFile counts one file of an opened folder.
func (r *excludedRoom) takeFile(info fs.FileInfo) bool {
	if r.files < 1 || r.bytes < info.Size() {
		return false
	}
	r.files--
	r.bytes -= info.Size()
	return true
}

const (
	// ceilingsLength is how long the list of ceilings may be before those that
	// change nothing are looked for and left out.
	ceilingsLength = 4000
	// ceilingsMost is how long the variable may be at all. Windows takes one of
	// up to 32,767 characters, and past that git would run without its ceilings.
	ceilingsMost = 30000
)

// ceilings are the folders git must not climb into from a command in the
// shadow: the one the shadow lies in, the workspace, and the parent of every
// linked folder; as they were given and as they are without links, since git
// compares the names.
func (s *shadowWorkspace) ceilings() []string {
	s.mu.Lock()
	parents := []string{""}
	for rel := range s.linked {
		parents = append(parents, parentOf(rel))
	}
	s.mu.Unlock()
	slices.Sort(parents)
	parents = slices.Compact(parents)
	all := s.spelled(parents)
	if len(strings.Join(all, " ")) > ceilingsLength {
		// The workspace's own ceiling does for a folder with no repository
		// between the two.
		all = s.spelled(slices.DeleteFunc(parents, func(rel string) bool { return rel != "" && !s.repoAround(rel) }))
	}
	return append(all, spellings(filepath.Dir(s.root))...)
}

func (s *shadowWorkspace) spelled(rels []string) (out []string) {
	for _, base := range spellings(s.given, s.src) {
		for _, rel := range rels {
			out = append(out, filepath.Join(base, filepath.FromSlash(rel)))
		}
	}
	return out
}

// repoAround reports a .git in rel or above it, below the workspace's root.
func (s *shadowWorkspace) repoAround(rel string) bool {
	for ; rel != ""; rel = parentOf(rel) {
		if _, err := os.Lstat(filepath.Join(s.src, filepath.FromSlash(rel), ".git")); err == nil {
			return true
		}
	}
	return false
}

// spellings are the names of dirs as given and without links; on Windows
// EvalSymlinks leaves a junction in the name, and RealPath does not.
func spellings(dirs ...string) (out []string) {
	add := func(name string, err error) {
		if err == nil && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for _, dir := range dirs {
		add(dir, nil)
		add(filepath.EvalSymlinks(dir))
		add(fsutil.RealPath(dir))
	}
	return out
}

const gitCeilings = "GIT_CEILING_DIRECTORIES"

// withCeilings adds dirs to the ceilings env has. The user's come last: git
// takes the names after an empty entry as they are, and ours need resolving. A
// list git might not get is an error: the command must not run without it.
func withCeilings(env, dirs []string) ([]string, error) {
	for _, kv := range slices.Backward(env) {
		name, users, _ := strings.Cut(kv, "=")
		if strings.EqualFold(name, gitCeilings) {
			if users != "" {
				dirs = append(dirs, users)
			}
			break
		}
	}
	list := strings.Join(dirs, string(os.PathListSeparator))
	if len(list) > ceilingsMost {
		return nil, fmt.Errorf("the list of folders that keeps git out of the project's repositories (%s) would be %d characters long, and %d is the most: there are too many repositories in folders of dependencies, or the variable is long already", gitCeilings, len(list), ceilingsMost)
	}
	return append(env, gitCeilings+"="+list), nil
}
