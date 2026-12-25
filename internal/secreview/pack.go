package secreview

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/secretscan"
)

// Part is a piece of code as it is sent.
type Part struct {
	File string
	Line int    // of the file, where Text begins
	Name string // of the function or type; "handler" for one without a name
	Text string // without its secrets
}

// Packet is the code behind one entry: the handler, what it was registered
// with, and what these name, up to three steps away. A function that may be
// called, by its name alone, is a part like any other.
//
// Nothing in it holds a secret that secretscan knows, in any field, and a name
// or a path is one short line.
type Packet struct {
	Entry Entry
	// Parts are in the order they matter. None when not even the handler has
	// room: then the entry is too large to be reviewed, and nothing is sent.
	Parts []Part
	// Hints are in this code, or in what is left out of it. The last one may
	// have no place and say how many more there are.
	Hints []Hint
	// Each of these lists names, and its last one may say how many more there
	// are.
	Left    []string // belongs here and had no room
	Unsure  []string // named by this code, and not known what it is, or which of several
	Deeper  []string // the project's code behind the last step
	Outside []string // checks and wrappers around the entry that are of a library
	Hidden  int      // secrets in Parts
	// Hash is of the hidden code of all the way, of what is left out too, and of
	// the names in the lists. It says nothing of the lines it stands at or of the
	// budget.
	Hash   string
	Tokens int // of everything above, one for three characters; 0 without Parts
}

// Whole says that every name in the code is in it or is known not to be of the
// project, as far as three steps go. What is beyond these is in Deeper, and
// whoever says that an entry was reviewed says that beside it.
func (p Packet) Whole() bool { return len(p.Left)+len(p.Unsure) == 0 }

const (
	charsPerToken = 3
	maxListed     = 40 // names in one list
	lineTokens    = 8  // room for the line that says how many more there are
)

// reAccessName is a function that may be a check of who is allowed what.
var reAccessName = regexp.MustCompile(`(?i:auth|allow|permi[ts]|forbid|access|owner|admin|role|guard|protect|verif|valid|check|csrf|login|session|token|sign(ed)?in|trust|require|deny|denied|restrict|sanitiz|scope|origin)|^(may|can)[A-Z]`)

// Packer makes the packets of a project's entries. It may be asked by several
// at once.
type Packer struct {
	index *index
	how   map[string]origin
}

// NewPacker works out what all packets need. The facts are those the inventory
// was taken from. With others, or an inventory made by hand, they are read
// anew, and an entry they do not have is all that is known of it.
func NewPacker(ctx context.Context, f Facts, inv *Inventory) (*Packer, error) {
	if inv == nil || !inv.index.from(f) {
		var err error
		if inv, err = Take(ctx, f); err != nil {
			return nil, err
		}
	}
	inv.index.markSinks(inv.Sinks)
	return &Packer{index: inv.index, how: inv.how}, ctx.Err()
}

// Pack puts together the code of an entry for a model that has room for budget
// tokens. A function that does not fit is left out, never cut.
func (pk *Packer) Pack(ctx context.Context, e Entry, budget int) (Packet, error) {
	x, how := pk.index, pk.how[e.ID]
	if len(how.handler)+len(how.through)+len(how.missing) == 0 {
		how = x.originOf(e)
	}
	if len(how.handler)+len(how.through) == 0 {
		return Packet{}, fmt.Errorf("the code of %s is not among the files", shown(e.ID))
	}
	steps, left, err := x.reach(ctx, slices.Concat(how.handler, how.through), ofPacket)
	if err != nil {
		return Packet{}, err
	}

	p := Packet{Entry: e}
	p.Entry.Name, p.Entry.Func, p.Entry.At.File = shown(e.Name), x.fullName(e.Func), x.path(e.At.File)
	if _, own := pk.how[e.ID]; !own {
		p.Entry.ID = cleanPath(e.ID)
	}
	unsure := slices.Clone(how.missing)
	var deeper, guessed []string
	for _, s := range steps {
		unsure = append(unsure, s.known.unsure...)
		deeper = append(deeper, s.deeper...)
		guessed = append(guessed, s.known.guessed...)
	}
	if p.Hash, err = x.hash(ctx, steps, slices.Concat(left, unsure, deeper, guessed, how.outside)); err != nil {
		return Packet{}, err
	}
	hints := x.hintsIn(steps)

	reserve := lineTokens // for the names, one line for each list at least
	for _, names := range [][]string{unsure, deeper, how.outside} {
		if len(names) > 0 {
			reserve += lineTokens
		}
	}
	reserve = max(reserve, budget/16)
	tokens := tokensOf(p.Entry.ID, p.Entry.Name, p.Entry.Func, p.Entry.At.File)
	sent := lineSpans{}
	add := func(s piece) bool {
		c := x.clean(s)
		part := Part{File: x.path(s.file), Line: s.line, Name: shown(cmp.Or(s.name, "handler")), Text: c.text}
		cost := tokensOf(part.File, part.Name, part.Text)
		if tokens+cost > budget-reserve {
			return false
		}
		tokens += cost
		sent[s.file] = append(sent[s.file], [2]int{s.line, s.end})
		p.Parts = append(p.Parts, part)
		p.Hidden += c.hidden
		return true
	}
	lists := func(room int) {
		all := []struct {
			names []string
			to    *[]string
		}{{left, &p.Left}, {unsure, &p.Unsure}, {deeper, &p.Deeper}, {how.outside, &p.Outside}}
		for i, l := range all {
			later := 0
			for _, l := range all[i+1:] {
				if len(l.names) > 0 {
					later += lineTokens
				}
			}
			*l.to = listed(l.names, room-later)
			for _, name := range *l.to {
				tokens += tokensOf(name)
				room -= tokensOf(name)
			}
		}
	}
	var types []piece
	order, err := x.ordered(ctx, steps, len(how.handler))
	if err != nil {
		return Packet{}, err
	}
	for i, s := range order {
		if err := ctx.Err(); err != nil {
			return Packet{}, err
		}
		if !sent.covers(s) {
			if add(s) {
				c, err := x.callsOf(ctx, s)
				if err != nil {
					return Packet{}, err
				}
				types = append(types, c.types...)
			} else {
				left = append(left, cmp.Or(s.name, "handler"))
			}
		}
		if i > 0 {
			continue
		}
		if len(p.Parts) == 0 && len(how.handler) > 0 {
			break
		}
		// The code matters more than what a rule said of it: a quarter of what is
		// left is for the hints.
		cost, all := p.addHints(x, hints, (budget-reserve-tokens)/4)
		if tokens += cost; !all {
			left = append(left, "hints in this code")
		}
	}
	if len(p.Parts) == 0 {
		p.addHints(x, hints, maxListed*maxShown)
		lists(4 * maxListed * maxShown)
		return p, nil
	}
	for _, t := range types { // they help to read, and nobody misses them
		if !sent.covers(t) {
			add(t)
		}
	}
	lists(budget - tokens)
	p.Tokens = tokens
	return p, nil
}

// addHints puts the hints there is room for into the packet, and gives what
// they cost. all is false when there is no room to say that some are not here.
func (p *Packet) addHints(x *index, hints []Hint, room int) (cost int, all bool) {
	for i, h := range hints {
		h.Kind, h.At.File = shown(h.Kind), x.path(h.At.File)
		n := tokensOf(h.Kind, h.At.File)
		if i == maxListed || cost+n > room-2*lineTokens && (i < len(hints)-1 || cost+n > room) {
			more := Hint{Kind: fmt.Sprintf("… %d more hints in this code", len(hints)-i)}
			if n = tokensOf(more.Kind, ""); cost+n > room {
				return cost, false
			}
			p.Hints = append(p.Hints, more)
			return cost + n, true
		}
		cost += n
		p.Hints = append(p.Hints, h)
	}
	return cost, true
}

func tokensOf(parts ...string) int {
	n := 2 * len(parts) // what divides them
	for _, s := range parts {
		n += utf8.RuneCountInString(s)
	}
	return (n + charsPerToken - 1) / charsPerToken
}

// listed are the names that fit, and how many more there are.
func listed(names []string, room int) []string {
	var all []string
	had := map[string]bool{}
	for _, n := range names {
		if n = shown(n); n == "" {
			n = "a function without a name"
		}
		if !had[n] {
			had[n] = true
			all = append(all, n)
		}
	}
	var out []string
	for i, n := range all {
		cost := tokensOf(n)
		if rest := len(all) - i; i == maxListed || cost > room || rest > 1 && cost+lineTokens > room {
			return append(out, fmt.Sprintf("… %d more", rest))
		}
		room -= cost
		out = append(out, n)
	}
	return out
}

// lineSpans are the lines already sent.
type lineSpans map[string][][2]int

func (s lineSpans) covers(p piece) bool {
	return slices.ContainsFunc(s[p.file], func(l [2]int) bool { return l[0] <= p.line && p.end <= l[1] })
}

// ordered are the steps as they are to be sent: the handler, what it stands
// behind, then what leads to something that can do harm or looks like a
// check, then the rest. In each of these the nearer ones are first.
func (x *index) ordered(ctx context.Context, steps []step, handlers int) ([]piece, error) {
	at := make(map[piece]int, len(steps))
	first := make([]bool, len(steps))
	for i, s := range steps {
		at[s.piece] = i
		first[i] = x.sinks.in(s.piece)
	}
	for range maxSteps {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for i := len(steps) - 1; i >= 0; i-- {
			if first[i] || steps[i].depth == maxSteps {
				continue
			}
			for _, to := range steps[i].known.to {
				x.work.Add(1)
				if j, in := at[to.piece]; in && first[j] {
					first[i] = true
					break
				}
			}
		}
	}
	rank := make([]int, len(steps))
	order := make([]int, len(steps))
	for i, s := range steps {
		order[i] = i
		switch {
		case i < handlers || s.depth == 0:
		case first[i] || reAccessName.MatchString(lastName(s.name)):
			rank[i] = 1
		default:
			rank[i] = 2
		}
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Or(rank[a]-rank[b], steps[a].depth-steps[b].depth)
	})
	out := make([]piece, len(order))
	for i, n := range order {
		out[i] = steps[n].piece
	}
	return out, nil
}

// originOf is what an entry says of itself.
func (x *index) originOf(e Entry) (o origin) {
	src := x.files[e.At.File]
	at := piece{name: "registration"}
	if src != nil && e.At.Line >= 1 && e.At.Line <= src.lines() {
		at.file, at.line = e.At.File, e.At.Line
		at.end = min(max(e.At.EndLine, e.At.Line), src.lines())
	}
	if e.Func == "" {
		if at.file != "" {
			at.name = ""
			o.handler = []piece{at}
		}
		return o
	}
	bodies := x.bodiesIn(e.Func, e.At.File)
	if len(bodies) == 0 {
		bodies = x.bodiesOf(e.Func)
	}
	if len(bodies) == 0 {
		o.missing = []string{lastName(e.Func)}
	}
	o.handler = bodies
	inside := at.file != "" && len(bodies) > 0 && bodies[0].covers(at)
	switch e.Kind {
	case "http", "rpc", "command", "message":
		if inside { // written into the function that registers it
			at.name, at.owner, at.part = "", bodies[0].owner, true
			o.handler = []piece{at}
		} else if at.file != "" {
			o.through = []piece{at}
		}
	}
	return o
}

// markSinks notes the lines that can do harm, the hints among them.
func (x *index) markSinks(sinks []Sink) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.sinks != nil {
		return
	}
	x.sinks, x.modelsAt = lineNumbers{}, lineNumbers{}
	for _, s := range sinks {
		x.sinks[s.At.File] = append(x.sinks[s.At.File], s.At.Line)
		if s.Kind == "model" {
			x.modelsAt[s.At.File] = append(x.modelsAt[s.At.File], s.At.Line)
		}
	}
	for _, h := range x.facts.Hints {
		x.sinks[h.At.File] = append(x.sinks[h.At.File], h.At.Line)
	}
	x.sinks.sort()
	x.modelsAt.sort()
}

// hintsIn are the hints in the code of these steps.
func (x *index) hintsIn(steps []step) (out []Hint) {
	x.mu.Lock()
	if x.hints == nil {
		x.hints = map[string][]Hint{}
		for _, h := range x.facts.Hints {
			x.hints[h.At.File] = append(x.hints[h.At.File], h)
		}
		for _, hints := range x.hints {
			slices.SortStableFunc(hints, func(a, b Hint) int {
				return cmp.Or(comparePlaces(a.At, b.At), strings.Compare(a.Kind, b.Kind))
			})
		}
	}
	x.mu.Unlock()
	had := map[Hint]bool{}
	for _, s := range steps {
		hints := x.hints[s.file]
		i, _ := slices.BinarySearchFunc(hints, s.line, func(h Hint, line int) int {
			if h.At.Line < line {
				return -1
			}
			return 1
		})
		for ; i < len(hints) && hints[i].At.Line <= s.end; i++ {
			if !had[hints[i]] {
				had[hints[i]] = true
				out = append(out, hints[i])
			}
		}
	}
	return out
}

// cleaned is a piece without its secrets.
type cleaned struct {
	text   string
	hidden int
	sum    [sha256.Size]byte
}

// clean hides the secrets of a piece. They are looked for in the whole file: a
// part of a key, or of a value whose name is above it, is not known for one.
// Then once more in the piece, as whoever gets it sees it.
func (x *index) clean(p piece) cleaned {
	x.mu.Lock()
	defer x.mu.Unlock()
	key := piece{file: p.file, line: p.line, end: p.end}
	if c, ok := x.cleaned[key]; ok {
		return c
	}
	src := x.files[p.file]
	if src.masked == nil {
		masked, _ := secretscan.Mask(p.file, src.Text)
		src.masked = strings.Split(masked, "\n")
	}
	var c cleaned
	if len(src.masked) == len(src.starts) { // the scan keeps the lines; if not, nothing can be cut out of it
		text := strings.Join(src.masked[p.line-1:p.end], "\n")
		text, _ = secretscan.Mask(p.file, text)
		c.text = strings.TrimRight(strings.ToValidUTF8(strings.ReplaceAll(text, "\r\n", "\n"), "?"), "\r\n")
		c.hidden = max(0, strings.Count(text, hiddenMark)-strings.Count(src.text(p.line, p.end), hiddenMark))
	}
	c.sum = sha256.Sum256([]byte(c.text))
	if x.cleaned == nil {
		x.cleaned = map[piece]cleaned{}
	}
	x.cleaned[key] = c
	return c
}

// hash is of all the code of an entry and of what is said beside it. It does
// not go by the order: that follows what can do harm, not the code.
func (x *index) hash(ctx context.Context, steps []step, names []string) (string, error) {
	var sums []string
	for _, s := range steps {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		for _, p := range append([]piece{s.piece}, s.known.types...) {
			c := x.clean(p)
			sums = append(sums, fmt.Sprintf("%x %q %q", c.sum, x.path(p.file), shown(p.name)))
		}
	}
	for _, n := range names {
		sums = append(sums, "? "+shown(n))
	}
	slices.Sort(sums)
	h := sha256.New()
	for _, s := range slices.Compact(sums) {
		fmt.Fprintln(h, s)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
