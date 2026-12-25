package projectcheck

import (
	"context"
	"slices"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/git"
)

// gitWait is how long git has to say which folders it ignores.
var gitWait = 10 * time.Second

// buildsOutputs are the folders not read that git takes for no part of the
// project. Without an answer from git there are none.
func buildsOutputs(ctx context.Context, root string, code map[string]ckg.FolderCode) (map[string]bool, error) {
	var ask []string
	for _, side := range sorted(code) {
		for _, x := range code[side].Unread {
			if x.Output && !slices.Contains(ask, x.Path) {
				ask = append(ask, x.Path)
			}
		}
	}
	if len(ask) == 0 {
		return nil, nil
	}
	asking, cancel := context.WithTimeout(ctx, gitWait)
	defer cancel()
	ignored, err := git.IgnoredWhole(asking, root, ask)
	if err != nil {
		return nil, ctx.Err() // of the check itself, not of the wait
	}
	return ignored, nil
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
	changed := false
	// follow has k rest on the files it is found in now and those it was in
	// that are out of sight.
	follow := func(k arch.Known) (arch.Known, bool) {
		files, waits := slices.Clone(now[k.ID]), false
		if len(k.Files) > 0 && r.unseen.partly(k) {
			for _, f := range r.unseen.outOfSight(k) {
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
	mended := slices.DeleteFunc(slices.Clone(gone), r.unseen.holds)

	lost := b.Lost
	if last != nil {
		for _, k := range arch.BaselineOf(last.Findings, arch.Baseline{}).Findings {
			if k.Kind == arch.KindBoundary && !slices.ContainsFunc(lost, func(l arch.Known) bool { return l.ID == k.ID }) {
				lost = append(slices.Clone(lost), k)
			}
		}
	}
	var held []arch.Known
	for _, k := range lost {
		if known[k.ID] {
			continue
		}
		if _, found := now[k.ID]; found {
			if k, waits := follow(k); waits {
				held = append(held, k)
			}
		} else if r.unseen.holds(k) {
			held = append(held, k)
		}
	}
	if !slices.EqualFunc(held, b.Lost, func(x, y arch.Known) bool { return x.ID == y.ID && slices.Equal(x.Files, y.Files) }) {
		b.Lost, changed = held, true
	}

	// What is held for a folder that by itself is only a note.
	for _, k := range slices.Concat(gone, held) {
		if _, found := now[k.ID]; !found && k.Accepted == "" && !r.unseen.mayHave(k) && r.unseen.holds(k) {
			r.unseen.lose(k)
		}
	}
	return b, mended, changed
}
