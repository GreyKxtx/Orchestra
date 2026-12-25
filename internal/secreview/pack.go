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
// with, and what these call, up to three calls away. A call further on is not
// looked at, and a hint there has an entry of its own. A function that may be
// called, by its name alone, is a part like any other: Left and Parts do not
// say that it is certain.
//
// Nothing in it holds a secret that secretscan knows, in any field.
type Packet struct {
	Entry Entry
	// Parts are in the order they matter. None when not even the handler has
	// room: then the entry is too large to be reviewed, and nothing is sent.
	Parts []Part
	Hints []Hint // in this code, or in what is left out of it
	// Left names what belongs here and is not in Parts: there was no room for
	// it, or it is not known which function of the project is called. The last
	// one may say how many more there are.
	Left   []string
	Hidden int // secrets in Parts
	// Hash is of the hidden code of all the way, of what is left out too. It
	// says nothing of the lines it stands at or of the budget.
	Hash   string
	Tokens int // of everything above, one for three characters; 0 without Parts
}

// Whole says that nothing was left out.
func (p Packet) Whole() bool { return len(p.Left) == 0 }

const (
	charsPerToken = 3
	maxHints      = 20
	maxLeft       = 40
	hiddenMark    = "‹скрыто:" // what secretscan puts in the place of a secret
)

// reAccessName is a function that may be a check of who is allowed what.
var reAccessName = regexp.MustCompile(`(?i:auth|allow|permi[ts]|forbid|access|owner|admin|role|guard|protect|verif|valid|check|csrf|login|session|token|sign(ed)?in|trust|require|deny|denied|restrict|sanitiz|scope|origin)|^(may|can)[A-Z]`)

// Pack puts together the code of an entry for a model that has room for budget
// tokens. A function that does not fit is left out, never cut. The facts are
// those the inventory was taken from; with others, or an inventory made by
// hand, the entry is all that is known of it.
func Pack(f Facts, inv *Inventory, e Entry, budget int) (Packet, error) {
	x, how := (*index)(nil), origin{}
	if inv != nil && inv.index.of(f) {
		x, how = inv.index, inv.how[e.ID]
	} else {
		x = newIndex(f)
	}
	if inv != nil {
		x.markSinks(inv.Sinks)
	}
	if len(how.handler)+len(how.through)+len(how.missing) == 0 {
		how = x.originOf(e)
	}
	if len(how.handler)+len(how.through) == 0 {
		return Packet{}, fmt.Errorf("the code of %s is not among the files", shown(e.ID))
	}
	steps, err := x.reach(context.Background(), slices.Concat(how.handler, how.through), false)
	if err != nil {
		return Packet{}, err
	}

	p := Packet{Entry: e}
	p.Entry.ID, p.Entry.Name, p.Entry.Func = maskName(e.ID), shown(e.Name), maskName(e.Func)
	p.Entry.At.File = maskName(e.At.File)
	unknown := slices.Clone(how.missing)
	for _, s := range steps {
		unknown = append(unknown, s.unknown...)
	}
	unknown = append(unknown, x.hintsIn(steps, &p)...)
	p.Hash = x.hash(steps, unknown)

	reserve := max(budget/16, 8) // for the names of what is left
	tokens := tokensOf(p.Entry.ID, p.Entry.Name, p.Entry.Func, p.Entry.At.File)
	for _, h := range p.Hints {
		tokens += tokensOf(h.Kind, h.At.File)
	}
	sent := lineSpans{}
	add := func(s piece) bool {
		c := x.clean(s)
		part := Part{File: maskName(s.file), Line: s.line, Name: shown(cmp.Or(s.name, "handler")), Text: c.text}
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
	var left []string
	var types []piece
	for i, s := range x.ordered(steps, len(how.handler)) {
		if sent.covers(s) {
			continue
		}
		if !add(s) {
			left = append(left, cmp.Or(s.name, "handler"))
			if i == 0 && len(how.handler) > 0 {
				p.Left = leftNames(slices.Concat(left, unknown), maxLeft*maxShown)
				return p, nil
			}
			continue
		}
		types = append(types, x.callsOf(s).types...)
	}
	for _, t := range types { // they help to read, and nobody misses them
		if !sent.covers(t) {
			add(t)
		}
	}
	if len(p.Parts) == 0 {
		p.Left = leftNames(slices.Concat(left, unknown), maxLeft*maxShown)
		return p, nil
	}
	p.Left = leftNames(slices.Concat(left, unknown), budget-tokens)
	for _, l := range p.Left {
		tokens += tokensOf(l)
	}
	p.Tokens = tokens
	return p, nil
}

func tokensOf(parts ...string) int {
	n := 2 * len(parts) // what divides them
	for _, s := range parts {
		n += utf8.RuneCountInString(s)
	}
	return (n + charsPerToken - 1) / charsPerToken
}

// maskName is a full name or a path as it goes on.
func maskName(s string) string {
	if len(s) > 2*maxNameBytes {
		return shown(s)
	}
	return maskPath(strings.ToValidUTF8(s, "?"))
}

// leftNames are the names that fit, and how many more there are.
func leftNames(names []string, room int) []string {
	var all []string
	had := map[string]bool{}
	for _, n := range names {
		if n = shown(n); n != "" && !had[n] {
			had[n] = true
			all = append(all, n)
		}
	}
	if len(all) == 0 && len(names) > 0 {
		all = []string{"a function without a name"}
	}
	more := func(n int) string { return fmt.Sprintf("… %d more", n) }
	const last = 6 // tokens for the line that says so
	var out []string
	for i, n := range all {
		cost := tokensOf(n)
		if rest := len(all) - i; i == maxLeft || cost > room || rest > 1 && cost+last > room {
			return append(out, more(rest))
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
func (x *index) ordered(steps []step, handlers int) []piece {
	at := make(map[piece]int, len(steps))
	first := make([]bool, len(steps))
	for i, s := range steps {
		at[s.piece] = i
		first[i] = x.hasSink(s.piece)
	}
	for range maxSteps {
		for i := len(steps) - 1; i >= 0; i-- {
			if first[i] || steps[i].depth == maxSteps {
				continue
			}
			for _, to := range x.callsOf(steps[i].piece).to {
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
	return out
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
	x.sinks = map[string][]int{}
	for _, s := range sinks {
		x.sinks[s.At.File] = append(x.sinks[s.At.File], s.At.Line)
	}
	for _, h := range x.facts.Hints {
		x.sinks[h.At.File] = append(x.sinks[h.At.File], h.At.Line)
	}
	for _, lines := range x.sinks {
		slices.Sort(lines)
	}
}

func (x *index) hasSink(p piece) bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	lines := x.sinks[p.file]
	i, _ := slices.BinarySearch(lines, p.line)
	return i < len(lines) && lines[i] <= p.end
}

// hintsIn puts the hints of the code into the packet, and gives a word for
// those there are too many of.
func (x *index) hintsIn(steps []step, p *Packet) (more []string) {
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
			h := hints[i]
			if had[h] {
				continue
			}
			if len(had) == maxHints {
				return []string{"more hints than are listed"}
			}
			had[h] = true
			h.Kind, h.At.File = shown(h.Kind), maskName(h.At.File)
			p.Hints = append(p.Hints, h)
		}
	}
	return nil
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

// hash is of all the code of an entry and of the names that lead nowhere. It
// does not go by the order: that follows what can do harm, not the code.
func (x *index) hash(steps []step, unknown []string) string {
	var sums []string
	for _, s := range steps {
		for _, p := range append([]piece{s.piece}, x.callsOf(s.piece).types...) {
			c := x.clean(p)
			sums = append(sums, fmt.Sprintf("%x %q %q", c.sum, maskName(p.file), shown(p.name)))
		}
	}
	for _, u := range unknown {
		sums = append(sums, "? "+shown(u))
	}
	slices.Sort(sums)
	h := sha256.New()
	for _, s := range slices.Compact(sums) {
		fmt.Fprintln(h, s)
	}
	return hex.EncodeToString(h.Sum(nil))
}
