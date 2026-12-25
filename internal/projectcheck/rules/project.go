package rules

import (
	"cmp"
	"context"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/ckg"
)

// Project is what the checks know of a project. Whoever makes it reads the
// graph first and lets go of it: nothing here goes back to the graph.
type Project struct {
	Root    string
	Files   []FileInfo // with those that are no code: documents, settings
	Lines   int        // of the project's own code
	Imports []ckg.ImportLink
	Funcs   []ckg.Function
	Layers  []string
	// Gone are the files the change that is looked at deleted, or gave another
	// name, whether they are on the disk still or not. Nil when the project is
	// looked at as it stands and not for a change.
	Gone []string
	// Read reads a file by its path in the project, with the edits that are
	// not on disk yet, and never leads out of the project. Whoever makes the
	// Project gives of a file larger than MaxFileBytes more than that many
	// bytes, or it would pass for a whole one.
	//
	// A check gets false for a file that is not there, and for one nobody can
	// look at: unreadable, too large, not plain text. It need not tell them
	// apart. The run does, and takes the second kind for unseen.
	Read func(path string) ([]byte, bool)
	// Unseen are the files the check was not shown, or not whole: of a Join
	// those it would have been shown, of a Project check all, in whatever
	// language. The run sets it for Done, Holds and a Project check.
	Unseen []Unseen

	// The time the check asking now has: see Checkpoint. None for a project
	// made by hand.
	ctx   context.Context
	until time.Time
}

// without is the project for a check that did not see some files, and what
// comes to be missed when the check reads for itself.
// It has the time that is left.
func (p *Project) without(ctx context.Context, unseen []Unseen, left time.Duration) (*Project, *misses) {
	q, m := *p, &misses{files: p.Files, met: map[string]Unseen{}}
	q.Unseen, q.ctx, q.until = unseen, ctx, time.Now().Add(left)
	q.Read = func(name string) ([]byte, bool) {
		src, ok := p.Read(name)
		if why := unfit(name, src, ok); why != "" {
			m.add(path.Clean(name), why, ok)
			return nil, false
		}
		return src, ok
	}
	return &q, m
}

// unfit says why nobody can look at a file that was read, or was not.
func unfit(name string, src []byte, ok bool) string {
	switch {
	case !ok:
		return whyUnread
	case len(src) > MaxFileBytes:
		return whyLarge
	case isBinary(src) && (FileInfo{Path: name}.language() != "" || isWideText(src)):
		return whyWide
	}
	return ""
}

// misses are the files a check asked for and did not get though they are
// there. It may ask from several goroutines.
type misses struct {
	mu     sync.Mutex
	files  []FileInfo
	listed map[string]FileInfo // of files; made when first needed
	met    map[string]Unseen
}

// add notes a file. One that is not among the project's is not there, unless
// it was read.
func (m *misses) add(name, why string, read bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.listed == nil {
		m.listed = make(map[string]FileInfo, len(m.files))
		for _, f := range m.files {
			m.listed[f.Path] = f
		}
	}
	info, ok := m.listed[name]
	if !ok && !read {
		return
	}
	info.Path = name
	m.met[name] = Unseen{name, info.language(), why}
}

// all is in the order of the paths.
func (m *misses) all() []Unseen {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.SortedFunc(maps.Values(m.met), byPath)
}

func byPath(a, b Unseen) int { return cmp.Compare(a.Path, b.Path) }

func pathsOf(unseen []Unseen) []string {
	var out []string
	for _, u := range unseen {
		out = append(out, u.Path)
	}
	return out
}

// union is the unseen files of both, each once and as the first has it.
func union(unseen, more []Unseen) []Unseen {
	had := map[string]bool{}
	var out []Unseen
	for _, u := range slices.Concat(unseen, more) {
		if !had[u.Path] {
			had[u.Path] = true
			out = append(out, u)
		}
	}
	slices.SortFunc(out, byPath)
	return out
}

// Unseen is a file a check did not look at, or not at all of it.
type Unseen struct {
	Path     string
	Language string // by the file's name when the graph has none, "" for no code
	Why      string
}

// FileInfo is a file of the project before it is read. Language is "" for what
// is no code.
type FileInfo struct {
	Path, Language, Module      string
	Lines                       int
	Test, Generated, Unreadable bool
}

// own reports a file of the project's own code: what tests it, what is
// generated and markup are not.
func (f FileInfo) own() bool {
	return f.Language != "" && f.Language != "html" && f.Language != "css" && !f.Test && !f.Generated
}

// language is what the file is written in by its name, for code the graph did
// not take in: it leaves out what is too large.
func (f FileInfo) language() string {
	if f.Language != "" {
		return f.Language
	}
	if l := ckg.LanguageFromExt(path.Ext(f.Path)); l != "unknown" {
		return l
	}
	return ""
}

// IsCode reports a file in a language the graph reads, by its name. It is
// arch.Ran's Code.
func IsCode(file string) bool { return FileInfo{Path: file}.language() != "" }

// covers says why a check of these languages cannot look at the project, or
// else which part of it such a check does not see. Both are "" for a check of
// any file. hidden: there is code in them, but none of it can be looked at.
func (p *Project) covers(langs []string) (unsupported, partial string, hidden bool) {
	if len(langs) == 0 {
		return "", "", false
	}
	own, beside := map[string]int{}, false
	total, seen := 0, 0
	for _, f := range p.Files {
		known := slices.Contains(langs, f.Language)
		if !f.Test && !f.Generated && slices.Contains(langs, f.language()) && (f.Unreadable || f.Language == "") {
			hidden = true
			continue
		}
		if !f.own() {
			beside = beside || known
			continue
		}
		own[f.Language] += f.Lines
		total += f.Lines
		if known {
			seen += f.Lines
		}
	}
	// A fixture in a language is no part of the project, unless the project
	// is nothing but such files.
	if seen > 0 || total == 0 && beside {
		hidden = false
	} else if !hidden {
		return "the project has no code in " + strings.Join(langs, ", "), "", false
	}
	if 10*(total-seen) <= total {
		return "", "", hidden
	}
	var others []string
	for l := range own {
		if !slices.Contains(langs, l) {
			others = append(others, l)
		}
	}
	slices.Sort(others)
	return "", "not looked at: " + strings.Join(others, ", "), hidden
}

// Checkpoint is File.Checkpoint for what goes over the whole project.
// It is for the loops of a Join's Done, of a condition's Holds and of a Project
// check that grow with the project, above all those that compare one side with
// the other: over its time the check is left, and has not run. Not for a
// goroutine of the check's own: nobody catches it there.
func (p *Project) Checkpoint() {
	if p.ctx != nil && p.ctx.Err() != nil || !p.until.IsZero() && time.Now().After(p.until) {
		panic(stopped{})
	}
}
