package projectcheck

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
)

// unseen is what a check cannot answer for. A boundary holds only where both of
// its sides have code and all of that was read.
type unseen struct {
	stale      string           // Options.Stale
	boundaries []unseenBoundary // not checked whole
	noted      []notedBoundary  // checked but for what builds wrote
	read       map[string]bool  // the files whose imports were read, without the tests
}

type unseenBoundary struct {
	arch.Boundary
	why []string
	// lost are the crossings that may be in a build's output, for a person;
	// brief is the same for the model.
	lost, brief string
}

// notedBoundary has folders under it that hold code nobody read, which git
// takes for no part of the project. One boundary may be in both lists.
type notedBoundary struct {
	arch.Boundary
	folders []string
	hiding  []string // those of them under From: only there can a crossing be
}

func (u unseen) any() bool { return u.stale != "" || len(u.boundaries) > 0 }

// mayHave reports a crossing that may be there still, out of sight.
func (u unseen) mayHave(k arch.Known) bool {
	if k.Kind != arch.KindBoundary {
		return false
	}
	var deny []arch.Boundary
	for _, b := range u.boundaries {
		deny = append(deny, b.Boundary)
	}
	return u.stale != "" || crosses(k, deny)
}

// partly reports a crossing of a boundary with code under its From that was not
// read.
func (u unseen) partly(k arch.Known) bool {
	return u.mayHave(k) || k.Kind == arch.KindBoundary && slices.ContainsFunc(u.noted, func(b notedBoundary) bool { return b.mayHide(k) })
}

func (b notedBoundary) mayHide(k arch.Known) bool {
	return len(b.hiding) > 0 && crosses(k, []arch.Boundary{b.Boundary})
}

// holds reports a crossing not found that cannot be called mended. Beside a
// build's output it is, if what it was in was read without it.
func (u unseen) holds(k arch.Known) bool {
	return u.mayHave(k) || u.partly(k) && len(u.outOfSight(k)) > 0
}

// lose makes the boundaries these crossings were lost at ones not checked whole.
func (u *unseen) lose(lost []arch.Known) {
	for _, b := range u.noted {
		var subjects, names, folders []string
		for _, k := range lost {
			if b.mayHide(k) {
				subjects = append(subjects, k.Subject)
				names = append(names, fmt.Sprintf("%s (%s)", k.Subject, k.ID))
			}
		}
		if len(names) == 0 {
			continue
		}
		for _, f := range b.hiding {
			folders = append(folders, fmt.Sprintf("%q", f))
		}
		const seen = "%s: seen before, and the file is gone; it may be in %s now. "
		u.boundaries = append(u.boundaries, unseenBoundary{
			Boundary: b.Boundary,
			lost: fmt.Sprintf(seen+"If it was deleted, say so with \"orchestra check --accept <id>\", or check once without all of these folders",
				firstOf(names, maxWhy), strings.Join(folders, ", ")),
			brief: fmt.Sprintf(seen+"If it was deleted, only the person can accept that", firstOf(subjects, maxWhy), firstOf(folders, briefFolders)),
		})
	}
}

// briefFolders is the most folders the model is told of; a person needs all.
const briefFolders = 5

// firstOf lists the first few and counts the others.
func firstOf(list []string, most int) string {
	if n := len(list) - most; n > 0 {
		return fmt.Sprintf("%s and %d more", strings.Join(list[:most], ", "), n)
	}
	return strings.Join(list, ", ")
}

// crosses reports whether a crossing that was is one of these boundaries'.
func crosses(k arch.Known, deny []arch.Boundary) bool {
	from, to := unitsOf(k)
	_, ok := arch.Crossed(from, to, deny)
	return ok
}

func unitsOf(k arch.Known) (from, to string) {
	from, to, _ = strings.Cut(k.Subject, " → ")
	return from, to
}

// text says it in a sentence for each boundary, or "", to a person or, brief,
// to the model.
func (u unseen) text(brief bool) string {
	const most = 3
	var parts []string
	for i, b := range u.boundaries {
		if i == most {
			parts = append(parts, fmt.Sprintf("and %d more boundaries", len(u.boundaries)-most))
			break
		}
		why := b.why
		if len(why) > maxWhy {
			why = append(slices.Clone(why[:maxWhy]), fmt.Sprintf("and %d more", len(why)-maxWhy))
		}
		switch {
		case b.lost != "" && brief:
			why = append(slices.Clone(why), b.brief)
		case b.lost != "":
			why = append(slices.Clone(why), b.lost)
		}
		parts = append(parts, fmt.Sprintf("the boundary %q → %q was not checked whole: %s", b.From, b.To, strings.Join(why, ", ")))
	}
	return strings.Join(parts, "; ")
}

// maxWhy is the most that is told of one boundary.
const maxWhy = 8

// note names what was passed over as a build's output, or is "".
func (u unseen) note() string {
	const most = 3
	var folders []string
	for _, b := range u.noted {
		folders = append(folders, b.folders...)
	}
	slices.Sort(folders)
	folders = slices.Compact(folders)
	if len(folders) == 0 {
		return ""
	}
	var said []string
	for _, f := range folders[:min(most, len(folders))] {
		said = append(said, fmt.Sprintf("%q", f))
	}
	if n := len(folders) - most; n > 0 {
		said = append(said, fmt.Sprintf("%d more", n))
	}
	return "code passed over as a build's output, which git ignores: " + strings.Join(said, ", ")
}

// unseenOf looks for what the graph does not have of the code under the
// boundaries. Tests are held to none and are not missed.
func unseenOf(ctx context.Context, o Options, sources []source, links []ckg.ImportLink) (unseen, error) {
	u := unseen{stale: o.Stale, read: map[string]bool{}}
	for _, s := range sources {
		u.read[s.Path] = !s.test && !s.unreadable && ckg.LinksImports(s.Language)
	}
	if len(o.Rules.Deny) == 0 {
		return u, nil
	}
	var folders []string
	for _, b := range o.Rules.Deny {
		folders = append(folders, b.From, b.To)
	}
	code, err := o.Graph.CodeUnder(ctx, folders, isTestFile)
	if err != nil {
		return u, fmt.Errorf("look for code that is not read: %w", err)
	}
	outputs, late, err := buildsOutputs(ctx, o.Root, code)
	if err != nil {
		return u, err
	}
	for _, b := range o.Rules.Deny {
		var why, folders, hiding []string
		var unread []ckg.Unread
		sides := []string{b.From, b.To}
		matched := unitsOn(sides, sources)
		for i, side := range sides {
			c := code[side]
			if len(c.Unread) == 0 && !matched[i] {
				why = append(why, whyNoCode(side, c))
			}
			for _, x := range c.Unread {
				// A side needs code that was read.
				if x.Output && outputs[x.Path] && matched[i] {
					folders = append(folders, x.Path)
					if i == 0 && sideOf(x.Path, sides) == 0 {
						hiding = append(hiding, x.Path)
					}
				} else {
					unread = append(unread, x)
				}
			}
		}
		if len(folders) > 0 {
			u.noted = append(u.noted, notedBoundary{Boundary: b, folders: folders, hiding: hiding})
		}
		for _, s := range sources {
			// The graph keeps what it had of a file it cannot read any more.
			if s.unreadable && !s.test && ckg.LinksImports(s.Language) && slices.ContainsFunc(sides, func(side string) bool { return under(s.Path, side) }) {
				unread = append(unread, ckg.Unread{Path: s.Path, Why: ckg.UnreadFailed})
			}
		}
		why = append(why, whyUnread(unread, late)...)
		if why = append(why, whyUnplaced(o.Root, b, links, folders)...); len(why) > 0 {
			u.boundaries = append(u.boundaries, unseenBoundary{Boundary: b, why: why})
		}
	}
	return u, nil
}

// unitsOn reports for each side whether a unit belongs to it: of one side
// inside the other, the inner one's units are its alone.
func unitsOn(sides []string, sources []source) (on [2]bool) {
	for _, s := range sources {
		if s.test || !ckg.LinksImports(s.Language) {
			continue
		}
		if i := sideOf(unitOf(s.Path, s.Language), sides); i >= 0 {
			on[i] = true
		}
	}
	return on
}

// sideOf is the side a path belongs to, or -1.
func sideOf(p string, sides []string) int {
	from, to := under(p, sides[0]), under(p, sides[1])
	switch {
	case from && (!to || len(sides[0]) > len(sides[1])):
		return 0
	case to:
		return 1
	}
	return -1
}

func unitOf(file, language string) string {
	if language == "go" {
		return path.Dir(file)
	}
	return file
}

func under(p, folder string) bool { return p == folder || strings.HasPrefix(p, folder+"/") }

func whyNoCode(side string, c ckg.FolderCode) string {
	switch {
	case c.Like != "":
		return fmt.Sprintf("there is no %q, only %q, and letter case counts", side, c.Like)
	case !c.Found:
		return fmt.Sprintf("there is no %q", side)
	case strings.HasSuffix(side, ".go"):
		return fmt.Sprintf("%q is one file of a Go package, and a package is judged whole: name its folder", side)
	}
	return fmt.Sprintf("there is no code in %q", side)
}

var unreadText = map[ckg.UnreadWhy]string{
	ckg.UnreadLeftOut:      "an ignore file or exclude_dirs leaves it out",
	ckg.UnreadNeverEntered: "a folder of that name is taken for a tool's output",
	ckg.UnreadTooLarge:     fmt.Sprintf("larger than %d KiB", ckg.MaxFileKiB),
	ckg.UnreadFailed:       "it cannot be read",
	ckg.UnreadLink:         "a link is not followed",
	ckg.UnreadUnlooked:     "too much is left out to look for code in all of it",
	ckg.UnreadMissing:      "the code graph does not have it",
}

// whyUnread names the first few places, and the languages by their files.
// late says that git had no time to tell a build's output.
func whyUnread(list []ckg.Unread, late bool) (out []string) {
	const most = 3
	slices.SortStableFunc(list, func(a, b ckg.Unread) int { return strings.Compare(a.Path, b.Path) })
	list = slices.CompactFunc(list, func(a, b ckg.Unread) bool { return a.Path == b.Path })
	files, first, places := map[string]int{}, map[string]string{}, 0
	for _, x := range list {
		if x.Why == ckg.UnreadLanguage {
			if files[x.Language]++; files[x.Language] == 1 {
				first[x.Language] = x.Path
			}
			continue
		}
		if places++; places <= most {
			text := unreadText[x.Why]
			switch {
			case x.Output && late:
				text += fmt.Sprintf(", and git did not say in time (%s) whether it is one: check again", gitWait)
			case x.Output:
				text += ", and git does not say that it is one"
			}
			out = append(out, fmt.Sprintf("%q was not read (%s)", x.Path, text))
		}
	}
	if places > most {
		out = append(out, fmt.Sprintf("%d more places were not read", places-most))
	}
	for i, lang := range sorted(files) {
		if i == most {
			return append(out, fmt.Sprintf("files in %d more languages", len(files)-most))
		}
		noun := "files"
		if files[lang] == 1 {
			noun = "file"
		}
		out = append(out, fmt.Sprintf("the imports of %d %s %s are not read, as in %q", files[lang], lang, noun, first[lang]))
	}
	return out
}
