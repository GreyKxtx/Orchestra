package arch

import "sort"

// circleSearch bounds the units visited while the shortest circle is looked
// for, and orderSearch the size of a knot whose order is improved move by move. Past
// them the answer is still right, only less short and less cheap.
const (
	circleSearch = 2_000_000
	orderSearch  = 400
)

// net is the graph by number: units in the order of their names, one edge for
// all imports between two of them.
type net struct {
	names []string
	out   [][]edge
}

type edge struct{ to, weight int }

func newNet(g Graph) net {
	set := map[string]bool{}
	for _, d := range g.Deps {
		if d.binds() {
			set[d.From], set[d.To] = true, true
		}
	}
	n := net{names: make([]string, 0, len(set))}
	for name := range set {
		n.names = append(n.names, name)
	}
	sort.Strings(n.names)
	number := make(map[string]int, len(n.names))
	for i, name := range n.names {
		number[name] = i
	}
	weights := map[[2]int]int{}
	for _, d := range g.Deps {
		if d.binds() {
			weights[[2]int{number[d.From], number[d.To]}]++
		}
	}
	n.out = make([][]edge, len(n.names))
	for k, w := range weights {
		n.out[k[0]] = append(n.out[k[0]], edge{k[1], w})
	}
	for _, es := range n.out {
		sort.Slice(es, func(a, b int) bool { return es[a].to < es[b].to })
	}
	return n
}

func cycles(g Graph) []Finding {
	n := newNet(g)
	var found []Finding
	for _, members := range n.knots() {
		sub := n.within(members)
		f := Finding{Criterion: CriterionArch, Kind: KindCycle, Level: LevelProblem, Units: sub.names}
		f.ID = FindingID(KindCycle, sub.names...)
		for _, i := range sub.shortestCircle() {
			f.Circle = append(f.Circle, sub.names[i])
		}
		f.Subject = f.Circle[0]
		cut := map[[2]string]bool{}
		for _, c := range sub.cut() {
			cut[[2]string{sub.names[c[0]], sub.names[c[1]]}] = true
		}
		for _, d := range g.Deps {
			if d.binds() && cut[[2]string{d.From, d.To}] {
				f.Cut = append(f.Cut, d)
			}
		}
		sortDeps(f.Cut)
		for _, d := range f.Cut {
			f.Places = append(f.Places, d.At)
		}
		found = append(found, f)
	}
	sort.Slice(found, func(a, b int) bool {
		if len(found[a].Units) != len(found[b].Units) {
			return len(found[a].Units) > len(found[b].Units)
		}
		return found[a].Subject < found[b].Subject
	})
	return found
}

// knots are the sets of units that all reach each other, two or more (Tarjan,
// without recursion: a chain of files may be longer than the stack is deep).
func (n net) knots() [][]int {
	const unseen = -1
	index, low := make([]int, len(n.names)), make([]int, len(n.names))
	onStack := make([]bool, len(n.names))
	for i := range index {
		index[i] = unseen
	}
	type frame struct{ node, next int }
	var stack []int
	var knots [][]int
	count := 0
	for start := range n.names {
		if index[start] != unseen {
			continue
		}
		work := []frame{{start, 0}}
		for len(work) > 0 {
			f := &work[len(work)-1]
			v := f.node
			if f.next == 0 {
				index[v], low[v] = count, count
				count++
				stack = append(stack, v)
				onStack[v] = true
			}
			if f.next < len(n.out[v]) {
				w := n.out[v][f.next].to
				f.next++
				if index[w] == unseen {
					work = append(work, frame{w, 0})
				} else if onStack[w] {
					low[v] = min(low[v], index[w])
				}
				continue
			}
			if low[v] == index[v] {
				var knot []int
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					onStack[w] = false
					knot = append(knot, w)
					if w == v {
						break
					}
				}
				if len(knot) > 1 {
					sort.Ints(knot)
					knots = append(knots, knot)
				}
			}
			work = work[:len(work)-1]
			if len(work) > 0 {
				up := work[len(work)-1].node
				low[up] = min(low[up], low[v])
			}
		}
	}
	return knots
}

// within is the net of the members alone. members are in ascending order.
func (n net) within(members []int) net {
	number := make(map[int]int, len(members))
	sub := net{out: make([][]edge, len(members))}
	for i, m := range members {
		number[m] = i
		sub.names = append(sub.names, n.names[m])
	}
	for i, m := range members {
		for _, e := range n.out[m] {
			if to, ok := number[e.to]; ok {
				sub.out[i] = append(sub.out[i], edge{to, e.weight})
			}
		}
	}
	return sub
}

// shortestCircle is the shortest way from a unit back to itself.
func (n net) shortestCircle() []int {
	var best []int
	from, dist := make([]int, len(n.names)), make([]int, len(n.names))
	visited := 0
	for start := 0; start < len(n.names) && len(best) != 3 && (best == nil || visited < circleSearch); start++ {
		for i := range from {
			from[i] = -1
		}
		dist[start] = 0
		queue := []int{start}
		for done := false; len(queue) > 0 && !done; queue = queue[1:] {
			v := queue[0]
			visited++
			if best != nil && dist[v]+2 >= len(best) {
				break // no shorter than the one there is
			}
			for _, e := range n.out[v] {
				if e.to == start {
					circle := []int{start}
					for at := v; at != start; at = from[at] {
						circle = append(circle, at)
					}
					circle = append(circle, start)
					for a, b := 0, len(circle)-1; a < b; a, b = a+1, b-1 {
						circle[a], circle[b] = circle[b], circle[a]
					}
					best, done = circle, true
					break
				}
				if from[e.to] < 0 {
					from[e.to], dist[e.to] = v, dist[v]+1
					queue = append(queue, e.to)
				}
			}
		}
	}
	return best
}

// cut is a set of edges without which there is no circle, light in imports:
// the edges that go back in a good order of the units, less those that turn
// out not to be needed. The lightest set of all is not to be had in
// reasonable time.
func (n net) cut() [][2]int {
	order := n.greedyOrder()
	if len(order) <= orderSearch {
		n.improve(order)
	}
	place := make([]int, len(order))
	for i, v := range order {
		place[v] = i
	}
	type back struct{ from, to, weight int }
	var backs []back
	kept := make([][]int, len(order))
	for v, es := range n.out {
		for _, e := range es {
			if place[e.to] < place[v] {
				backs = append(backs, back{v, e.to, e.weight})
			} else {
				kept[v] = append(kept[v], e.to)
			}
		}
	}
	if len(order) <= orderSearch {
		// The dearest is given back first.
		sort.SliceStable(backs, func(a, b int) bool { return backs[a].weight > backs[b].weight })
		need := backs[:0]
		for _, b := range backs {
			if reaches(kept, b.to, b.from) {
				need = append(need, b)
			} else {
				kept[b.from] = append(kept[b.from], b.to)
			}
		}
		backs = need
	}
	out := make([][2]int, 0, len(backs))
	for _, b := range backs {
		out = append(out, [2]int{b.from, b.to})
	}
	return out
}

func reaches(out [][]int, from, to int) bool {
	seen := make([]bool, len(out))
	seen[from] = true
	for queue := []int{from}; len(queue) > 0; queue = queue[1:] {
		if queue[0] == to {
			return true
		}
		for _, w := range out[queue[0]] {
			if !seen[w] {
				seen[w] = true
				queue = append(queue, w)
			}
		}
	}
	return false
}

// greedyOrder puts what nothing left needs first and what needs nothing left
// last, and of the rest the unit that gives most and takes least first (Eades,
// Lin and Smyth).
func (n net) greedyOrder() []int {
	size := len(n.names)
	in := make([][]edge, size)
	gives, takes := make([]int, size), make([]int, size) // weights
	outs, ins := make([]int, size), make([]int, size)    // edges
	for v, es := range n.out {
		for _, e := range es {
			in[e.to] = append(in[e.to], edge{v, e.weight})
			gives[v] += e.weight
			takes[e.to] += e.weight
			outs[v]++
			ins[e.to]++
		}
	}
	gone := make([]bool, size)
	var head, tail, sources, sinks []int
	remove := func(v int) {
		gone[v] = true
		for _, e := range n.out[v] {
			if takes[e.to] -= e.weight; !gone[e.to] {
				if ins[e.to]--; ins[e.to] == 0 {
					sources = append(sources, e.to)
				}
			}
		}
		for _, e := range in[v] {
			if gives[e.to] -= e.weight; !gone[e.to] {
				if outs[e.to]--; outs[e.to] == 0 {
					sinks = append(sinks, e.to)
				}
			}
		}
	}
	for left := size; left > 0; {
		switch {
		case len(sinks) > 0:
			v := sinks[0]
			sinks = sinks[1:]
			if !gone[v] {
				tail = append(tail, v)
				remove(v)
				left--
			}
		case len(sources) > 0:
			v := sources[0]
			sources = sources[1:]
			if !gone[v] {
				head = append(head, v)
				remove(v)
				left--
			}
		default:
			best := -1
			for v := range size {
				if !gone[v] && (best < 0 || gives[v]-takes[v] > gives[best]-takes[best]) {
					best = v
				}
			}
			head = append(head, best)
			remove(best)
			left--
		}
	}
	for i := len(tail) - 1; i >= 0; i-- {
		head = append(head, tail[i])
	}
	return head
}

// improve moves one unit at a time to where the fewest imports go back, until
// no move helps.
func (n net) improve(order []int) {
	size := len(order)
	weight := make([][]int, size)
	for v := range weight {
		weight[v] = make([]int, size)
		for _, e := range n.out[v] {
			weight[v][e.to] = e.weight
		}
	}
	for range 20 {
		moved := false
		for i := 0; i < size; i++ {
			v := order[i]
			best, at := 0, i
			// Past a unit w to the right, v → w turns back and w → v turns
			// forward; to the left it is the other way round.
			for change, j := 0, i+1; j < size; j++ {
				w := order[j]
				if change += weight[v][w] - weight[w][v]; change < best {
					best, at = change, j
				}
			}
			for change, j := 0, i-1; j >= 0; j-- {
				w := order[j]
				if change += weight[w][v] - weight[v][w]; change < best {
					best, at = change, j
				}
			}
			if at == i {
				continue
			}
			moved = true
			if at > i {
				copy(order[i:at], order[i+1:at+1])
			} else {
				copy(order[at+1:i+1], order[at:i])
			}
			order[at] = v
		}
		if !moved {
			return
		}
	}
}
