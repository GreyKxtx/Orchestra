package ckg

import (
	"cmp"
	"slices"
	"sort"

	"github.com/orchestra/orchestra/internal/treeparse"
	"github.com/orchestra/orchestra/internal/treeparse/sitter"
)

// span is where a symbol is in its file, in bytes.
type span struct{ start, end uint32 }

// spans finds the innermost of a file's symbols around a place without asking
// each. Symbols are nodes of one tree: of two, one is in the other or they are
// apart.
type spans struct {
	all    []span
	parent []int // the next one around each, -1 for none
	// From at[i] on, up to the next, the innermost one is in[i].
	at []uint32
	in []int
}

func newSpans(all []span) *spans {
	s := &spans{all: all, parent: make([]int, len(all))}
	order := make([]int, 0, len(all))
	for i, x := range all {
		s.parent[i] = -1
		if x.start < x.end {
			order = append(order, i)
		}
	}
	// The outer one first; of two in the same place the later is the inner.
	slices.SortFunc(order, func(a, b int) int {
		return cmp.Or(cmp.Compare(all[a].start, all[b].start), cmp.Compare(all[b].end, all[a].end), a-b)
	})
	top := -1
	from := func(at uint32) { s.at, s.in = append(s.at, at), append(s.in, top) }
	for _, i := range order {
		for top >= 0 && all[top].end <= all[i].start {
			end := all[top].end
			top = s.parent[top]
			from(end)
		}
		s.parent[i], top = top, i
		from(all[i].start)
	}
	for top >= 0 {
		end := all[top].end
		top = s.parent[top]
		from(end)
	}
	return s
}

// around is the smallest one that pos is in, the last of several in one place;
// -1 for none.
func (s *spans) around(pos uint32) int {
	i := sort.Search(len(s.at), func(i int) bool { return s.at[i] > pos }) - 1
	if i < 0 {
		return -1
	}
	return s.in[i]
}

// holding is the one with all of x in it that starts last, the first of
// several that start there; -1 for none.
func (s *spans) holding(r *treeparse.Reader, x span) int {
	best := s.around(x.start)
	for best >= 0 && s.all[best].end < x.end {
		r.Step(1)
		best = s.parent[best]
	}
	if best < 0 {
		return -1
	}
	for p := s.parent[best]; p >= 0 && s.all[p].start == s.all[best].start; p = s.parent[p] {
		r.Step(1)
		best = min(best, p)
	}
	return best
}

func spanOf(n *sitter.Node) span { return span{n.StartByte(), n.EndByte()} }

// complexities counts the decision nodes, by their types, in each of the
// definitions, itself among them, in one walk.
func complexities(r *treeparse.Reader, root *sitter.Node, kinds map[string]bool, defs []*sitter.Node) map[*sitter.Node]int {
	if len(kinds) == 0 || len(defs) == 0 {
		return nil
	}
	out := make(map[*sitter.Node]int, len(defs))
	for _, d := range defs {
		out[d] = 0
	}
	count := 0
	r.Walk(root, func(n, _ *sitter.Node) bool {
		if _, ok := out[n]; ok {
			out[n] = -count
		}
		if kinds[n.Type()] {
			count++
		}
		return true
	}, func(n *sitter.Node) {
		if before, ok := out[n]; ok {
			out[n] = before + count
		}
	})
	return out
}
