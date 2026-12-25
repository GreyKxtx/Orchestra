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
	stale      string // Options.Stale
	boundaries []unseenBoundary
}

type unseenBoundary struct {
	arch.Boundary
	why []string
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

// crosses reports whether a crossing that was is one of these boundaries'.
func crosses(k arch.Known, deny []arch.Boundary) bool {
	from, to, _ := strings.Cut(k.Subject, " → ")
	_, ok := arch.Crossed(from, to, deny)
	return ok
}

// text says it in a sentence for each boundary, or "".
func (u unseen) text() string {
	const most = 3
	var parts []string
	for i, b := range u.boundaries {
		if i == most {
			parts = append(parts, fmt.Sprintf("and %d more boundaries", len(u.boundaries)-most))
			break
		}
		parts = append(parts, fmt.Sprintf("the boundary %q → %q was not checked whole: %s", b.From, b.To, strings.Join(b.why, ", ")))
	}
	return strings.Join(parts, "; ")
}

// unseenOf looks for what the graph does not have of the code under the
// boundaries. Tests are held to none and are not missed.
func unseenOf(ctx context.Context, o Options, sources []source) (unseen, error) {
	u := unseen{stale: o.Stale}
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
	for _, b := range o.Rules.Deny {
		var why []string
		var unread []ckg.Unread
		sides := []string{b.From, b.To}
		matched := unitsOn(sides, sources)
		for i, side := range sides {
			c := code[side]
			if len(c.Unread) == 0 && !matched[i] {
				why = append(why, whyNoCode(side, c))
			}
			unread = append(unread, c.Unread...)
		}
		for _, s := range sources {
			// The graph keeps what it had of a file it cannot read any more.
			if s.unreadable && !s.test && ckg.LinksImports(s.Language) && slices.ContainsFunc(sides, func(side string) bool { return under(s.Path, side) }) {
				unread = append(unread, ckg.Unread{Path: s.Path, Why: ckg.UnreadFailed})
			}
		}
		if why = append(why, whyUnread(unread)...); len(why) > 0 {
			u.boundaries = append(u.boundaries, unseenBoundary{b, why})
		}
	}
	return u, nil
}

// unitsOn reports for each side whether a unit belongs to it: of one side
// inside the other, the inner one's units are its alone.
func unitsOn(sides []string, sources []source) (on [2]bool) {
	for _, s := range sources {
		if !ckg.LinksImports(s.Language) {
			continue
		}
		unit := s.Path
		if s.Language == "go" {
			unit = path.Dir(s.Path)
		}
		from, to := under(unit, sides[0]), under(unit, sides[1])
		if from && to {
			from = len(sides[0]) > len(sides[1])
			to = !from
		}
		on[0], on[1] = on[0] || from, on[1] || to
	}
	return on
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
func whyUnread(list []ckg.Unread) (out []string) {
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
			out = append(out, fmt.Sprintf("%q was not read (%s)", x.Path, unreadText[x.Why]))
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
