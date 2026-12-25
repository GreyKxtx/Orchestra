// Package clones finds code that was copied: pieces of a project that are the
// same but for their names and values. A file is read once and let go; what is
// kept of it says how it is built, not what is written there.
//
// Do not run it over projects of others before the depth of a file is bounded
// where files are parsed: brackets nested deep enough end the whole program.
package clones

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math/bits"
	"slices"
	"strings"
)

// File is a file to look at. Language is the graph's name of it.
type File struct {
	Path, Language string
	Src            []byte
}

// Piece is a place in the project, whole lines, from 1 and inclusive.
type Piece struct {
	Path          string
	Line, EndLine int
}

// Clone is a text that stands in more than one place.
type Clone struct {
	// Print tells the text: it stays when a piece is moved or its names change.
	Print  string
	Pieces []Piece // two or more, by path and line; none overlaps another
	Lines  int     // with code on them, of the piece that has the fewest
	Words  int
}

// Facts is what Join needs of a file. It holds no text of it.
type Facts struct {
	Path string
	// Unread says why the file was not looked at, "" when it was.
	Unread string

	words  []uint32
	rows   []row
	items  []item
	prints []print
}

// print is the fingerprint of the window of words that starts at at.
type print struct {
	hash uint64
	at   int32
}

const (
	mostSource = 1 << 20 // bytes of a file
	leastLines = 12
	leastWords = 100

	window = 50 // words
	// Of so many windows in a row one is kept, the one with the least hash.
	// Two equal texts keep the same ones. A repeat of leastWords has more
	// windows than this, so one of them is always kept.
	among = 16
	// A window in more places than this is a habit of the project or its
	// frameworks; to compare all of them with each other would take forever.
	mostPlaces = 50
	// How many words Join compares before it stops.
	mostCompared = 2_000_000_000
	// A text of which more than this many of a hundred words are values is data.
	mostValues = 60
	// A text with fewer different lines than this, or with less than one in
	// so many, is a list: with the names left out any two lists are the same.
	leastRows, oneRowIn = 6, 5
)

// Collect takes from a file what Join compares.
func Collect(f File) Facts {
	facts := Facts{Path: f.Path}
	g := grammarOf(f.Language)
	switch {
	case g == nil:
		facts.Unread = "repeats are not looked for in this language"
	case len(f.Src) > mostSource:
		facts.Unread = "it is larger than 1 MiB"
	default:
		if facts.Unread = facts.read(g, f.Src); facts.Unread == "" {
			facts.prints = fingerprints(facts.words, g.family)
		}
	}
	return facts
}

// fingerprints hashes every window of words and keeps some of the hashes
// (winnowing: the least of each run of them).
func fingerprints(words []uint32, family uint64) []print {
	const base = 0x9e3779b97f4a7c15
	out := uint64(1) // base to the power of window-1
	for range window - 1 {
		out *= base
	}
	word := func(i int) uint64 { return mix(uint64(words[i]) + 1) }

	var kept []print
	var line []print // the hashes of the last among windows that can still be least
	rolling, length := uint64(0), 0
	for i := range words {
		if words[i] == wordBreak {
			rolling, length, line = 0, 0, line[:0]
			continue
		}
		if length == window {
			rolling -= word(i-window) * out
			length--
		}
		rolling = rolling*base + word(i)
		if length++; length < window {
			continue
		}
		p := print{hash: mix(rolling ^ mix(family)), at: int32(i - window + 1)}
		for len(line) > 0 && line[len(line)-1].hash >= p.hash {
			line = line[:len(line)-1]
		}
		line = append(line, p)
		if line[0].at <= p.at-among {
			line = line[1:]
		}
		if len(kept) == 0 || kept[len(kept)-1] != line[0] {
			kept = append(kept, line[0])
		}
	}
	return slices.Clip(kept)
}

func mix(x uint64) uint64 {
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	return x ^ x>>31
}

// place is a window in the project.
type place struct {
	hash     uint64
	file, at int32
}

func (p place) before(q place) int {
	return cmp.Or(cmp.Compare(p.file, q.file), cmp.Compare(p.at, q.at))
}

// Join compares the files with each other. All copies of a text are one
// Clone, in the order of the first of them. partial says that not all was
// compared: a file was not read, a text is in more than 50 places, or there
// was too much of it. It ends with an error only when ctx does.
func Join(ctx context.Context, all []Facts) (found []Clone, partial bool, err error) {
	files := make([]*Facts, 0, len(all))
	for i := range all {
		partial = partial || all[i].Unread != ""
		files = append(files, &all[i])
	}
	slices.SortStableFunc(files, func(a, b *Facts) int { return strings.Compare(a.Path, b.Path) })
	j := joining{files: files, seen: map[uint64]int32{}, clones: map[string]*Clone{}, partial: partial}
	groups := j.groups()
	for _, group := range groups {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		if j.compared > mostCompared {
			j.partial = true
			break
		}
		j.extend(group)
	}
	return j.choose(), j.partial, ctx.Err()
}

type joining struct {
	files    []*Facts
	seen     map[uint64]int32  // how far the text of these places was followed
	clones   map[string]*Clone // by their print
	compared int
	partial  bool
}

// groups are the places of the windows that are in more than one, by the
// first of their places.
func (j *joining) groups() [][]place {
	n := 0
	for _, f := range j.files {
		n += len(f.prints)
	}
	places := make([]place, 0, n)
	for i, f := range j.files {
		for _, p := range f.prints {
			places = append(places, place{hash: p.hash, file: int32(i), at: p.at})
		}
	}
	slices.SortFunc(places, func(p, q place) int { return cmp.Or(cmp.Compare(p.hash, q.hash), p.before(q)) })
	var groups [][]place
	for start := 0; start < len(places); {
		end := start + 1
		for end < len(places) && places[end].hash == places[start].hash {
			end++
		}
		if group := j.apart(places[start:end:end]); len(group) > 1 {
			groups = append(groups, group)
		}
		start = end
	}
	slices.SortFunc(groups, func(a, b []place) int { return a[0].before(b[0]) })
	return groups
}

// apart leaves of the places those that do not overlap and have the words of
// the first, none if there are too many of them.
func (j *joining) apart(group []place) []place {
	kept := group[:1]
	first := j.words(group[0])[:window]
	for _, p := range group[1:] {
		if last := kept[len(kept)-1]; last.file == p.file && p.at < last.at+window {
			continue
		}
		if slices.Equal(first, j.words(p)[:window]) {
			kept = append(kept, p)
		}
	}
	if len(kept) > mostPlaces {
		if f := j.files[kept[0].file]; !f.isUniform(kept[0].at) {
			j.partial = true
		}
		return nil
	}
	return kept
}

// words are those of the file from the place on.
func (j *joining) words(p place) []uint32 { return j.files[p.file].words[p.at:] }

// extend follows the same text in all places to both sides, and takes what is
// whole statements of it.
func (j *joining) extend(group []place) {
	// The windows of one long text lead to the same end: the first is enough.
	first := group[0]
	id := uint64(len(group))
	room := int32(1 << 30) // pieces in one file must not run into each other
	for i, p := range group {
		id = mix(id ^ mix(uint64(p.file)<<32|uint64(uint32(p.at-first.at))))
		if i > 0 && group[i-1].file == p.file {
			room = min(room, p.at-group[i-1].at)
		}
	}
	id = mix(id ^ uint64(first.file))
	if first.at < j.seen[id] {
		return
	}
	same := func(by int32) bool {
		j.compared += len(group)
		var word uint32
		for i, p := range group {
			f := j.files[p.file]
			at := p.at + by
			if at < 0 || int(at) >= len(f.words) || f.words[at] == wordBreak || i > 0 && f.words[at] != word {
				return false
			}
			word = f.words[at]
		}
		return true
	}
	from, to := int32(0), int32(window)
	for same(to) {
		to++
	}
	for same(from - 1) {
		from--
	}
	j.seen[id] = first.at + to - window + 1

	f := j.files[first.file]
	for _, run := range f.runs(first.at+from, first.at+to, room) {
		j.add(group, run[0]-first.at, run[1]-first.at)
	}
}

// runs are the longest rows of whole items between two words that are long
// enough, none of which overlaps another. The same text goes on into the next
// copy in the file, as far as what follows that one begins alike; only whole
// items count, and a row longer than room, the way from one copy to the next,
// ends before the item that goes over it. Of the ways to divide a text that
// repeats itself the one that starts first is taken.
func (f *Facts) runs(from, to, room int32) [][2]int32 {
	if to-from < leastWords {
		return nil
	}
	i, _ := slices.BinarySearchFunc(f.items, from, func(it item, from int32) int { return int(it.start) - int(from) })
	var runs [][2]int32
	current := map[int32]int{} // the run each parent has now
	for ; i < len(f.items) && f.items[i].start < to; i++ {
		it := f.items[i]
		if it.end > to || it.end-it.start > room {
			continue
		}
		if at, ok := current[it.parent]; ok {
			end := runs[at][1]
			if it.end-runs[at][0] <= room && (end == it.start || end+1 == it.start && f.words[end] == wordComma) {
				runs[at][1] = it.end
				continue
			}
		}
		current[it.parent] = len(runs)
		runs = append(runs, [2]int32{it.start, it.end})
	}
	runs = slices.DeleteFunc(runs, func(r [2]int32) bool { return r[1]-r[0] < leastWords })
	slices.SortStableFunc(runs, func(a, b [2]int32) int { return int((b[1] - b[0]) - (a[1] - a[0])) })
	var apart [][2]int32
	for _, r := range runs {
		if !slices.ContainsFunc(apart, func(a [2]int32) bool { return r[0] < a[1] && a[0] < r[1] }) {
			apart = append(apart, r)
		}
	}
	return apart
}

// add takes the text between two words, counted from the places, for a clone.
func (j *joining) add(group []place, from, to int32) {
	first := j.files[group[0].file]
	words := first.words[group[0].at+from : group[0].at+to]
	if isData(words) || first.isList(group[0].at+from, group[0].at+to) {
		return
	}
	hash := sha256.New()
	_ = binary.Write(hash, binary.LittleEndian, words)
	id := hex.EncodeToString(hash.Sum(nil)[:16])
	c := j.clones[id]
	if c == nil {
		c = &Clone{Print: id, Words: len(words)}
	}
	for _, p := range group {
		f := j.files[p.file]
		start, end := f.rowOf(p.at+from), f.rowOf(p.at+to-1)
		lines := end - start + 1
		if lines < leastLines {
			continue
		}
		piece := Piece{Path: f.Path, Line: int(f.rows[start].line), EndLine: int(f.rows[end].line)}
		if slices.ContainsFunc(c.Pieces, piece.overlaps) {
			continue
		}
		c.Pieces = append(c.Pieces, piece)
		if c.Lines == 0 || lines < c.Lines {
			c.Lines = lines
		}
	}
	if len(c.Pieces) > 1 {
		j.clones[id] = c
	}
}

func (p Piece) overlaps(q Piece) bool {
	return p.Path == q.Path && p.Line <= q.EndLine && q.Line <= p.EndLine
}

// isData reports a table or a dictionary. Its keys and its marks count for
// neither side.
func isData(words []uint32) bool {
	value, all := 0, 0
	for _, w := range words {
		switch {
		case w == wordValue:
			value++
			all++
		case w == wordName || w >= letters:
			all++
		}
	}
	return value*100 > all*mostValues || all == 0
}

// isList reports a text whose lines are nearly all built the same.
func (f *Facts) isList(from, to int32) bool {
	different, rows := f.shapes(from, to)
	return different < leastRows || different*oneRowIn < rows
}

// isUniform reports a window that lies in a table or in lines that are all
// built the same. A text of nothing else is no repeat, and one of more has
// other windows: to pass over this one loses nothing.
func (f *Facts) isUniform(at int32) bool {
	if isData(f.words[at : at+window]) {
		return true
	}
	from, to := at, at+window
	for !f.startsRow(from) && from < to {
		from++
	}
	for int(to) < len(f.words) && !f.startsRow(to) && from < to {
		to--
	}
	different, rows := f.shapes(from, to)
	return different == 1 && rows > 1
}

// shapes counts the lines between two words, and how many are not alike.
func (f *Facts) shapes(from, to int32) (different, rows int) {
	seen := map[uint64]bool{}
	hash := uint64(0)
	for at := from; at < to; at++ {
		hash = mix(bits.RotateLeft64(hash, 7) ^ uint64(f.words[at]))
		if at+1 == to || f.startsRow(at+1) {
			seen[hash] = true
			hash = 0
			rows++
		}
	}
	return len(seen), rows
}

// choose leaves out a repeat that lies within larger ones: only what names a
// new place says something new.
func (j *joining) choose() []Clone {
	all := make([]*Clone, 0, len(j.clones))
	for _, c := range j.clones {
		slices.SortFunc(c.Pieces, comparePieces)
		all = append(all, c)
	}
	slices.SortFunc(all, func(a, b *Clone) int {
		return cmp.Or(cmp.Compare((len(b.Pieces)-1)*b.Words, (len(a.Pieces)-1)*a.Words), strings.Compare(a.Print, b.Print))
	})
	told := map[string][]Piece{}
	var found []Clone
	for _, c := range all {
		if !slices.ContainsFunc(c.Pieces, func(p Piece) bool { return !mostlyIn(p, told[p.Path]) }) {
			continue
		}
		for _, p := range c.Pieces {
			told[p.Path] = append(told[p.Path], p)
		}
		found = append(found, *c)
	}
	slices.SortFunc(found, func(a, b Clone) int {
		return cmp.Or(comparePieces(a.Pieces[0], b.Pieces[0]), strings.Compare(a.Print, b.Print))
	})
	return found
}

func comparePieces(p, q Piece) int {
	return cmp.Or(strings.Compare(p.Path, q.Path), cmp.Compare(p.Line, q.Line))
}

// mostlyIn reports that four fifths of a piece lie in one of the others.
func mostlyIn(p Piece, others []Piece) bool {
	return slices.ContainsFunc(others, func(q Piece) bool {
		both := min(p.EndLine, q.EndLine) - max(p.Line, q.Line) + 1
		return both*5 >= (p.EndLine-p.Line+1)*4
	})
}
