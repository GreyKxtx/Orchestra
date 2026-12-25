package projectcheck

import (
	"cmp"
	"context"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/git"
)

// gitWait is how long git has to say which folders it ignores.
var gitWait = 10 * time.Second

// buildsOutputs are the folders not read that git takes for no part of the
// project. Without an answer from git there are none; late says that it had no
// time for one.
func buildsOutputs(ctx context.Context, root string, code map[string]ckg.FolderCode) (outputs map[string]bool, late bool, err error) {
	var ask []string
	for _, side := range sorted(code) {
		for _, x := range code[side].Unread {
			if x.Output && !slices.Contains(ask, x.Path) {
				ask = append(ask, x.Path)
			}
		}
	}
	if len(ask) == 0 {
		return nil, false, nil
	}
	asking, cancel := context.WithTimeout(ctx, gitWait)
	defer cancel()
	outputs, err = git.IgnoredWhole(asking, root, ask)
	if err != nil {
		return nil, asking.Err() != nil, ctx.Err() // of the check itself, not of the wait
	}
	return outputs, false, nil
}

// outOfSight are the files a crossing rested on that were not read this time:
// it may have moved with them to where nobody looked. "" is a file nobody
// knows the name of.
func (u unseen) outOfSight(k arch.Known) []string {
	files := k.Files
	if len(files) == 0 {
		// Of a baseline of before all the files were kept.
		files = []string{""}
		if from, _ := unitsOf(k); u.read[from] {
			files = []string{from}
		}
	}
	return slices.DeleteFunc(slices.Clone(files), func(f string) bool { return u.read[f] })
}

// keep sorts out what of the crossings seen before is not to be seen now, and
// brings the baseline's word on where each comes from up to date. gone is what
// the project no longer has. last is the report before this one, if any: what
// was new in it is in no baseline, and does not go by a move either.
func (r *Report) keep(b arch.Baseline, gone []arch.Known, last *Report) (arch.Baseline, []arch.Known, bool) {
	now := map[string][]string{}
	for _, k := range arch.BaselineOf(r.Findings, arch.Baseline{}).Findings {
		if k.Kind == arch.KindBoundary {
			now[k.ID] = k.Files
		}
	}
	before := map[string]bool{}
	for _, k := range slices.Concat(b.Findings, b.Lost) {
		before[k.ID] = true
	}
	if last != nil {
		for _, f := range last.Findings {
			before[f.ID] = true
		}
	}
	// A file that got another name is in sight under that one: a crossing into
	// the same place, seen for the first time, stands for one that went.
	var fresh []arch.Known
	for _, f := range r.Findings {
		if f.Kind == arch.KindBoundary && !before[f.ID] {
			fresh = append(fresh, arch.Known{Subject: f.Subject, Files: now[f.ID]})
		}
	}
	changed := false
	// follow has k rest on the files it is found in now and those it was in
	// that are out of sight.
	follow := func(k arch.Known) (arch.Known, bool) {
		files, waits := slices.Clone(now[k.ID]), false
		if len(k.Files) > 0 && r.unseen.partly(k) {
			away := r.unseen.outOfSight(k)
			if !r.unseen.mayHave(k) {
				// The same within a Go package. A file it had before that has the
				// import only now counts as well: nobody knows the older files.
				names := slices.DeleteFunc(slices.Clone(files), func(f string) bool { return slices.Contains(k.Files, f) })
				is := matched(away, names, nil)
				away = slices.DeleteFunc(away, func(f string) bool { return is[f] })
			}
			for _, f := range away {
				if waits = true; !slices.Contains(files, f) {
					files = append(files, f)
				}
			}
		}
		if !slices.Equal(k.Files, files) {
			k.Files, k.File, changed = files, "", true
		}
		return k, waits
	}

	b.Findings = slices.Clone(b.Findings)
	known := map[string]bool{}
	for i, k := range b.Findings {
		known[k.ID] = true
		if _, found := now[k.ID]; found {
			b.Findings[i], _ = follow(k)
		}
	}
	lost := b.Lost
	if last != nil {
		for _, k := range arch.BaselineOf(last.Findings, arch.Baseline{}).Findings {
			if k.Kind == arch.KindBoundary && !slices.ContainsFunc(lost, func(l arch.Known) bool { return l.ID == k.ID }) {
				lost = append(slices.Clone(lost), k)
			}
		}
	}
	renamed := r.unseen.renamed(slices.Concat(gone, slices.DeleteFunc(slices.Clone(lost), func(k arch.Known) bool {
		_, found := now[k.ID]
		return found || known[k.ID]
	})), fresh)
	holds := func(k arch.Known) bool { return r.unseen.holds(k) && !renamed[k.Subject] }
	var mended, held, waiting []arch.Known
	for _, k := range gone {
		if !holds(k) {
			mended = append(mended, k)
		} else if k.Accepted == "" {
			waiting = append(waiting, k)
		}
	}
	for _, k := range lost {
		if known[k.ID] {
			continue
		}
		if _, found := now[k.ID]; found {
			if k, waits := follow(k); waits {
				held = append(held, k)
			}
		} else if holds(k) {
			held, waiting = append(held, k), append(waiting, k)
		}
	}
	if !slices.EqualFunc(held, b.Lost, func(x, y arch.Known) bool { return x.ID == y.ID && slices.Equal(x.Files, y.Files) }) {
		b.Lost, changed = held, true
	}

	// What is held for a folder that by itself is only a note.
	r.unseen.lose(slices.DeleteFunc(waiting, r.unseen.mayHave))
	return b, mended, changed
}

// renamed are the crossings gone, by subject, that a fresh one stands for: it
// leads into the same place and crosses the same boundaries.
func (u unseen) renamed(gone, fresh []arch.Known) map[string]bool {
	subjects := func(list []arch.Known) (out []string) {
		for _, k := range list {
			out = append(out, k.Subject)
		}
		return out
	}
	gone = slices.DeleteFunc(slices.Clone(gone), func(k arch.Known) bool { return u.mayHave(k) || !u.holds(k) })
	return matched(subjects(gone), subjects(fresh), func(i, j int) bool {
		_, to := unitsOf(gone[i])
		_, into := unitsOf(fresh[j])
		return into == to && len(fresh[j].Files) >= len(u.outOfSight(gone[i])) &&
			!slices.ContainsFunc(u.noted, func(b notedBoundary) bool {
				return b.mayHide(gone[i]) && !crosses(fresh[j], []arch.Boundary{b.Boundary})
			})
	})
}

// matched are those of old that one of fresh stands for, one for one, the most
// alike first. may, if given, says which pairs there can be.
func matched(old, fresh []string, may func(i, j int) bool) map[string]bool {
	type pair struct{ i, j, alike int }
	var pairs []pair
	for i := range old {
		for j := range fresh {
			if may == nil || may(i, j) {
				pairs = append(pairs, pair{i, j, alike(old[i], fresh[j])})
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int { return cmp.Compare(b.alike, a.alike) })
	out, taken := map[string]bool{}, make([]bool, len(fresh))
	for _, p := range pairs {
		if !out[old[p.i]] && !taken[p.j] {
			out[old[p.i]], taken[p.j] = true, true
		}
	}
	return out
}

// alike says how much a path, or a subject that begins with one, looks like
// another one's new name: the same file name, then the same folder, then how
// much of the name they begin with alike.
func alike(a, b string) int {
	a, _, _ = strings.Cut(a, " → ")
	b, _, _ = strings.Cut(b, " → ")
	x, y := path.Base(a), path.Base(b)
	if x == y {
		return 1 << 20
	}
	n := 0
	for n < min(len(x), len(y)) && x[n] == y[n] {
		n++
	}
	if path.Dir(a) == path.Dir(b) {
		n += 1 << 10
	}
	return n
}
