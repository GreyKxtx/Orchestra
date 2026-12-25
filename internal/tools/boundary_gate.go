package tools

import (
	"context"
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/excludes"
	"github.com/orchestra/orchestra/internal/projectcheck"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
	"github.com/orchestra/orchestra/internal/tools/fs"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
)

// The boundary gate: no tool of the model writes an import that crosses a
// boundary a person has set (architecture.deny), unless the project on the disk
// has the same one already. It judges the new text itself, not the graph's
// edges, since an ignore file can keep a file out of the graph.
//
// It refuses what it found, not what it does not know. What it cannot judge
// passes with a note. The one exception is code put where no check would ever
// read it: that would take the file out of the boundary for good.
//
// A person's own acts do not come here: accepting staged edits, bringing them
// back, committing a layer whose every file was judged when it was written.

// gateWait is how long a change may wait for the graph.
var gateWait = 2 * time.Second

// gateCallWait is how long all the files of one call may take together: a move
// or a command may have thousands. What is left passes with one note.
var gateCallWait = 15 * time.Second

// gateProbe is how long the graph has to show that it was not the one to be
// late.
const gateProbe = time.Second

// BoundaryError is a change refused for a boundary: for imports that cross one,
// or for a place where nobody could see whether they do.
type BoundaryError struct {
	Crossings []arch.Crossing
	Hidden    *HiddenCode
	// Guessed: the text does not parse, and what only looks like an import may
	// have been taken for one.
	Guessed bool
}

// HiddenCode is code under a boundary that no check would read.
type HiddenCode struct {
	Boundary arch.Boundary
	File     string
	// Folder is the one that is not read; "" when the file is too large.
	Folder string
}

const boundaryWayOut = "Go through a folder that may be used from there, or propose to the person to lift the boundary: only they can, so do not work around it."

func (e *BoundaryError) Error() string {
	return "refused: " + e.what() + ". The change was not made. " + e.wayOut()
}

func (e *BoundaryError) wayOut() string {
	switch {
	case e.Hidden != nil && e.Hidden.Folder == "":
		return "Split the file into smaller ones."
	case e.Hidden != nil:
		return "Put it into a folder the checks read."
	case e.Guessed:
		return "The text does not parse, so a line that only looks like an import may have been taken for one: then mend the syntax first. " + boundaryWayOut
	}
	return boundaryWayOut
}

// what is the refusal in a line.
func (e *BoundaryError) what() string {
	if h := e.Hidden; h != nil {
		why := fmt.Sprintf("files over %d KiB are not read", ckg.MaxFileKiB)
		if h.Folder != "" {
			why = fmt.Sprintf("nothing in %q is read", h.Folder)
		}
		return fmt.Sprintf("%s would be code out of sight of the project's checks (%s) under the boundary %s", h.File, why, boundaryText(h.Boundary))
	}
	const most = 5
	var said []string
	for i, c := range e.Crossings {
		if i == most {
			said = append(said, fmt.Sprintf("and %d more", len(e.Crossings)-most))
			break
		}
		said = append(said, fmt.Sprintf("%s:%d would import %s, across the boundary %s", c.Dep.At.File, c.Dep.At.Line, c.Dep.To, boundaryText(c.Boundary)))
	}
	return strings.Join(said, "; ")
}

func boundaryText(b arch.Boundary) string {
	s := fmt.Sprintf("%q must not use %q", b.From, b.To)
	if why := b.Reason(); why != "" {
		s += fmt.Sprintf(" (the person's reason: %q)", why)
	}
	return s
}

// gatesChange is the gate's first question, answered by names alone: it is asked
// for every file of a folder that moves.
func (r *Runner) gatesChange(was, rel string) bool {
	deny := r.Architecture().Deny
	if len(deny) == 0 {
		return false
	}
	if rel == "" || leadsImports(rel) || leadsImports(was) {
		return true
	}
	if code, _ := ckg.CodeFile(rel); !code || rules.IsTestFile(rel) {
		return false
	}
	// A folder may move with its installed packages in it: they were out of
	// sight under the same boundary, and nobody reads them.
	left := excludes.New(r.excludeDirs)
	return was == "" || !slices.ContainsFunc(sidesOf(deny), func(side string) bool {
		return hidesBelow(left, was, side) && hidesBelow(left, rel, side)
	})
}

func hidesBelow(l excludes.List, file, side string) bool {
	return under(file, side) && !l.Hides(side) && l.Hides(path.Dir(file))
}

func sidesOf(deny []arch.Boundary) (out []string) {
	for _, b := range deny {
		out = append(out, strings.TrimSuffix(b.From, "/"), strings.TrimSuffix(b.To, "/"))
	}
	return out
}

func under(p, folder string) bool { return p == folder || strings.HasPrefix(p, folder+"/") }

// gateChange is fs.Hooks.GateChange.
func (r *Runner) gateChange(ctx context.Context, o *fs.Overlay, was, rel, content string) (string, error) {
	if !r.gatesChange(was, rel) {
		return "", nil
	}
	deny := r.Architecture().Deny
	rel = r.realName(rel)
	if was != "" {
		was = r.realName(was)
	}
	if note := r.gateRemoval([]string{rel, was}); note != "" {
		return note, nil
	}
	unchecked := func(why string) string { return "boundaries not checked in " + rel + ": " + why }
	if stale := r.CheckOptions(nil).Stale; stale != "" {
		return unchecked(stale), nil
	}
	if h := r.hiddenCode(deny, was, rel, len(content)); h != nil {
		return "", &BoundaryError{Hidden: h}
	}
	unit := unitOf(rel)
	if !bound(deny, unit) {
		return "", nil
	}
	if _, links := ckg.CodeFile(rel); !links {
		return unchecked("the imports of such files are not read"), nil
	}
	op := fs.OperationOf(ctx)
	if op.Unanswered != "" {
		return unchecked(op.Unanswered), nil
	}
	if op.Spent >= gateCallWait {
		op.Late = append(op.Late, rel)
		return "", nil
	}
	var found []arch.Crossing
	var why []string
	guessed := false
	unanswered := r.askGraph(ctx, op, rel, func(ctx context.Context, g *ckg.Orchestrator) (err error) {
		j := judge{r: r, g: g, deny: deny, rel: rel, origin: op.Origin, others: r.othersIn(o, op, was, rel)}
		found, guessed, why, err = j.crossings(ctx, content)
		return err
	})
	switch {
	case unanswered != "":
		return unchecked(unanswered), nil
	case len(found) > 0:
		return "", &BoundaryError{Crossings: found, Guessed: guessed}
	case len(why) == 0:
		return "", nil
	}
	return unchecked(strings.Join(why, ", ")), nil
}

// askGraph asks the graph about the file rel of a call, for as long as the gate
// waits, and says why there is no answer, if there is none.
func (r *Runner) askGraph(ctx context.Context, op *fs.Operation, rel string, ask func(context.Context, *ckg.Orchestrator) error) (unanswered string) {
	if r.onGateGraph != nil {
		r.onGateGraph(rel)
	}
	began := time.Now()
	defer func() { op.Spent += time.Since(began) }()
	// A call that was stopped leaves what its command wrote, and that is judged
	// all the same.
	ctx = context.WithoutCancel(ctx)
	timed, cancel := context.WithTimeout(ctx, gateWait)
	defer cancel()
	slow := false
	ok, err := r.WithGraph(func(g *ckg.Orchestrator) error {
		err := ask(timed, g)
		if err != nil && timed.Err() != nil {
			// One text that takes long says nothing about the next file's.
			probe, cancel := context.WithTimeout(ctx, gateProbe)
			defer cancel()
			_, late := g.FileImportsAmong(probe, nil, nil)
			slow = late == nil
		}
		return err
	})
	switch {
	case !ok && err == nil:
		op.Unanswered = "the project has no code graph"
		return op.Unanswered
	case slow:
		return fmt.Sprintf("its imports could not be told in %v", gateWait)
	case errors.Is(err, ckg.ErrImportsUnavailable):
		op.Unanswered = "the code graph is not ready"
		return op.Unanswered
	case err != nil:
		return "its imports cannot be told"
	}
	return ""
}

func bound(deny []arch.Boundary, unit string) bool {
	return slices.ContainsFunc(deny, func(b arch.Boundary) bool { return b.Binds(unit) })
}

// leadsImports reports a file that settles where imports lead. Those of
// installed packages settle it for the packages.
func leadsImports(rel string) bool {
	base := strings.ToLower(path.Base(rel))
	switch {
	case slices.Contains(strings.Split(rel, "/"), "node_modules"):
		return false
	case base == "go.mod" || base == "go.work" || base == "package.json":
		return true
	}
	return path.Ext(base) == ".json" && (strings.HasPrefix(base, "tsconfig") || strings.HasPrefix(base, "jsconfig"))
}

// gateRemoval is fs.Hooks.GateRemoval, and what is said of a change of the same
// files: an import written before may lead across a boundary now. Which ones
// would is not worked out here.
func (r *Runner) gateRemoval(files []string) string {
	var said []string
	for _, rel := range files {
		if leadsImports(rel) && !slices.Contains(said, rel) {
			said = append(said, rel)
		}
	}
	if len(said) == 0 {
		return ""
	}
	return "imports that depend on " + someOf(said) + " were not checked again against the boundaries: run project_check once the change is written"
}

// originsOf is fs.Hooks.OriginsOf: the crossings files have on the disk before
// they move. Within a boundary they are old ones at any place.
func (r *Runner) originsOf(ctx context.Context, o *fs.Overlay, files []string) []fs.Origin {
	deny := r.Architecture().Deny
	op := fs.OperationOf(ctx)
	out := make([]fs.Origin, len(files))
	units := map[string]fs.Origin{} // a Go package has many files and is asked once
	for i, rel := range files {
		if !r.gatesChange("", rel) || leadsImports(rel) {
			continue
		}
		rel = r.realName(rel)
		unit := unitOf(rel)
		if _, links := ckg.CodeFile(rel); !links || !bound(deny, unit) {
			continue
		}
		if had, asked := units[unit]; asked {
			out[i] = had
			continue
		}
		if op.Unanswered != "" || op.Spent >= gateCallWait || r.CheckOptions(nil).Stale != "" {
			out[i].Unknown = true
			continue
		}
		var had []arch.Dep
		out[i].Unknown = "" != r.askGraph(ctx, op, rel, func(ctx context.Context, g *ckg.Orchestrator) (err error) {
			j := judge{r: r, g: g, deny: deny, rel: rel, others: r.othersIn(o, &fs.Operation{}, "", rel)}
			had, err = j.onDisk(ctx, rel)
			return err
		})
		for _, c := range arch.NewCrossings(nil, had, deny) {
			out[i].Uses = append(out[i].Uses, [2]string{c.Dep.From, c.Dep.To})
		}
		units[unit] = out[i]
	}
	return out
}

// realName is how the project spells the file a path leads to: links are
// followed, and where the disk tells no letter case apart its spelling is
// taken. A boundary is compared letter by letter.
func (r *Runner) realName(rel string) string {
	if real, err := toolpath.RealRel(r.workspaceRoot, rel); err == nil {
		rel = real
	}
	return r.fsTools.Overlay.Spelling(rel)
}

func unitOf(file string) string {
	if path.Ext(file) == ".go" {
		return path.Dir(file)
	}
	return file
}

// hiddenCode is the refusal of new code that no check would read, on either
// side of a boundary: such code keeps the check from answering for all of it.
// What was there, out of sight, may be changed, and move with its folder.
func (r *Runner) hiddenCode(deny []arch.Boundary, was, rel string, size int) *HiddenCode {
	var sides []arch.Boundary // with From as the side
	for _, b := range deny {
		for _, side := range sidesOf([]arch.Boundary{b}) {
			if under(rel, side) {
				sides = append(sides, arch.Boundary{From: side, To: b.ID()})
			}
		}
	}
	if len(sides) == 0 {
		return nil
	}
	old := was
	if old == "" {
		old = rel
	}
	info, err := os.Lstat(filepath.Join(r.workspaceRoot, filepath.FromSlash(old)))
	existed := err == nil && info.Mode().IsRegular()
	folder := ckg.LeftOut(r.workspaceRoot, r.excludeDirs, rel)
	oldFolder := folder
	if was != "" {
		oldFolder = ckg.LeftOut(r.workspaceRoot, r.excludeDirs, was)
	}
	_, links := ckg.CodeFile(rel)
	const limit = ckg.MaxFileKiB << 10
	for _, s := range sides {
		// A side that is left out itself was never checked: there the imports
		// alone are judged.
		below := func(folder string) bool { return folder != s.From && under(folder, s.From) }
		stayed := existed && under(old, s.From)
		h := &HiddenCode{Boundary: boundaryWith(deny, s.To), File: rel}
		if folder != "" && below(folder) && !(stayed && oldFolder != "" && below(oldFolder)) {
			h.Folder = folder
			return h
		}
		if links && size > limit && !(stayed && info.Size() > limit) {
			return h
		}
	}
	return nil
}

func boundaryWith(deny []arch.Boundary, id string) arch.Boundary {
	return deny[slices.IndexFunc(deny, func(b arch.Boundary) bool { return b.ID() == id })]
}

// othersIn is the tree the change is made in, as it differs from the disk: what
// is staged, and the rest of the same operation. The file itself is there, and
// its old place is empty.
func (r *Runner) othersIn(o *fs.Overlay, op *fs.Operation, was, rel string) []ckg.StagedFile {
	files := map[string]ckg.StagedFile{}
	put := func(p string, content []byte, gone bool) {
		files[p] = ckg.StagedFile{Path: p, Content: content, Gone: gone}
	}
	if o != nil {
		for p, content := range o.StagedFileContent() {
			put(p, []byte(content), false)
		}
		for _, p := range o.RemovedPaths() {
			put(p, nil, true)
		}
	}
	for i, p := range op.Present {
		_, staged := files[p]
		text, now := op.Texts[p]
		switch _, links := ckg.CodeFile(p); {
		case now && isSettings(p):
			put(p, []byte(text), false)
		case staged:
		case links:
			put(p, nil, false)
		case isSettings(p) && len(op.Gone) == len(op.Present):
			// It moves, and is what it was.
			from := op.Gone[i]
			if f, ok := files[from]; ok {
				put(p, f.Content, false)
			} else if data, err := os.ReadFile(filepath.Join(r.workspaceRoot, filepath.FromSlash(from))); err == nil {
				put(p, data, false)
			}
		}
	}
	for _, p := range op.Gone {
		put(p, nil, true)
	}
	if was != "" {
		put(was, nil, true)
	}
	put(rel, nil, false)
	out := make([]ckg.StagedFile, 0, len(files))
	for _, f := range files {
		out = append(out, f)
	}
	return out
}

func isSettings(p string) bool {
	base := path.Base(p)
	return base == "go.mod" || base == "go.work" || strings.EqualFold(path.Ext(base), ".json")
}

// judge compares one file's imports before and after a change.
type judge struct {
	r      *Runner
	g      *ckg.Orchestrator
	deny   []arch.Boundary
	rel    string
	origin fs.Origin
	others []ckg.StagedFile
}

// crossings are the new ones, whether one of them may be a guess, and why there
// may be more.
func (j judge) crossings(ctx context.Context, content string) (found []arch.Crossing, guessed bool, why []string, err error) {
	links, err := j.imports(ctx, j.rel, content)
	if err != nil {
		return nil, false, nil, err
	}
	after := projectcheck.DepsOf(links)
	if found = arch.NewCrossings(nil, after, j.deny); len(found) == 0 {
		return nil, false, j.unsure(links), nil
	}
	// Few changes come this far.
	before, err := j.onDisk(ctx, j.rel)
	if err != nil {
		return nil, false, nil, err
	}
	// A file that moved took along what it did at its old place, if the same
	// boundary forbade it there.
	found = slices.DeleteFunc(arch.NewCrossings(before, after, j.deny), func(c arch.Crossing) bool {
		return slices.ContainsFunc(j.origin.Uses, func(had [2]string) bool {
			return had[1] == c.Dep.To && c.Boundary.Binds(had[0])
		})
	})
	why = j.unsure(links)
	if len(found) > 0 && j.origin.Unknown {
		return nil, false, append([]string{fmt.Sprintf("nobody can say whether it used %s before it was moved", found[0].Dep.To)}, why...), nil
	}
	return found, slices.ContainsFunc(links, func(l ckg.ImportLink) bool { return l.State == ckg.ImportUnknown }), why, nil
}

// imports are the text's own as the file rel, in the tree of the change.
func (j judge) imports(ctx context.Context, rel, text string) ([]ckg.ImportLink, error) {
	others := slices.DeleteFunc(slices.Clone(j.others), func(f ckg.StagedFile) bool { return f.Path == rel })
	links, err := j.g.FileImportsAmong(ctx, []ckg.StagedFile{{Path: rel, Content: []byte(text)}}, others)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(links, func(l ckg.ImportLink) bool { return l.State == ckg.ImportUnknown }) {
		// The parser may lose an import beside what it cannot read.
		if plain := importLines(rel, text); plain != "" {
			more, err := j.g.FileImportsAmong(ctx, []ckg.StagedFile{{Path: rel, Content: []byte(plain)}}, others)
			if err != nil {
				return nil, err
			}
			for _, l := range more {
				if l.State != ckg.ImportUnknown && !slices.ContainsFunc(links, func(had ckg.ImportLink) bool { return had.Line == l.Line && had.Raw == l.Raw }) {
					links = append(links, l)
				}
			}
		}
	}
	for i, l := range links {
		if l.State == ckg.ImportUnresolved && l.Target != "" {
			links[i].Target = j.r.realName(l.Target)
		}
	}
	return links, nil
}

// onDisk are the imports the project has for the file's unit now.
func (j judge) onDisk(ctx context.Context, rel string) ([]arch.Dep, error) {
	var out []ckg.ImportLink
	read := func(file string) error {
		text, err := os.ReadFile(filepath.Join(j.r.workspaceRoot, filepath.FromSlash(file)))
		if errors.Is(err, iofs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ckg.ErrImportsUnavailable, err)
		}
		links, err := j.imports(ctx, file, string(text))
		out = append(out, links...)
		return err
	}
	if err := read(rel); err != nil {
		return nil, err
	}
	if path.Ext(rel) != ".go" {
		return projectcheck.DepsOf(out), nil
	}
	links, err := j.g.UnitImports(ctx, path.Dir(rel))
	if err != nil {
		return nil, err
	}
	// By another go.mod than the disk's the graph's answers do not compare.
	moved := slices.ContainsFunc(j.others, func(f ckg.StagedFile) bool {
		base := path.Base(f.Path)
		return base == "go.mod" || base == "go.work"
	})
	again := map[string]bool{rel: true}
	for _, l := range links {
		if l.Language == "go" && (moved || l.State == ckg.ImportUnknown) && !again[l.File] {
			again[l.File] = true
			if err := read(l.File); err != nil {
				return nil, err
			}
		}
	}
	for _, l := range links {
		if l.Language == "go" && !again[l.File] {
			out = append(out, l)
		}
	}
	return projectcheck.DepsOf(out), nil
}

// unsure says why the text may cross a boundary that nobody can see it cross.
func (j judge) unsure(links []ckg.ImportLink) []string {
	const most = 3
	var why []string
	for _, l := range links {
		say := ""
		switch l.State {
		case ckg.ImportUnknown:
			say = "not all of its imports could be read, since the text does not parse cleanly"
			if l.Line > 0 {
				say = fmt.Sprintf("the import statement in line %d could not be read", l.Line)
			}
		case ckg.ImportSettingsPending:
			say = fmt.Sprintf("where %q in line %d leads depends on %s, which this turn changed or which cannot be read", l.Raw, l.Line, l.Settings)
		case ckg.ImportUnresolved, ckg.ImportUndecided:
			if l.Target != "" {
				if _, crosses := arch.Crossed(unitOf(l.File), j.r.realName(l.Target), j.deny); !crosses {
					continue // wherever it leads, it is not across
				}
			}
			say = fmt.Sprintf("nobody can say where %q in line %d leads", l.Raw, l.Line)
			if l.Untold() {
				say = fmt.Sprintf("only running the code tells where %q in line %d leads", l.Raw, l.Line)
			}
		}
		if say != "" && !slices.Contains(why, say) {
			why = append(why, say)
		}
	}
	if n := len(why) - most; n > 0 {
		why = append(why[:most], fmt.Sprintf("and %d more such imports", n))
	}
	return why
}
