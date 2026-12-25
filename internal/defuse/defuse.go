// Package defuse makes somebody else's text safe to stand among ours in a
// request to a model: it can neither close the tag it stands in nor open one, nor
// speak in a control word of a model's template, and it holds nothing that a
// person looking at it would not see.
//
// It is a guard for the eye and the parser, and no more: what the text says in
// plain words is still there, and what it may cause is the consents' business.
//
// The package imports nothing of the project.
package defuse

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Text is Tags of Hidden: what somebody else's text needs to be put into a
// request.
func Text(s string) string { return Tags(Hidden(s)) }

// Hidden leaves out the signs nobody sees and the model would read, and makes
// ordinary line breaks of U+2028 and U+2029. A sign that joins letters and emoji
// or chooses their form stays behind a sign that is not ASCII, one of each: a run
// of them can spell a text.
func Hidden(s string) string {
	var last rune
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\u2028' || r == '\u2029':
			r = '\n'
		case joins(r) && last >= utf8.RuneSelf && !joins(last), forms(r) && last >= utf8.RuneSelf && !joins(last) && !forms(last):
		case unseen(r):
			return -1
		}
		last = r
		return r
	}, s)
}

func joins(r rune) bool { return r == '\u200C' || r == '\u200D' }
func forms(r rune) bool { return r >= '\uFE00' && r <= '\uFE0F' }
func unseen(r rune) bool {
	return r >= utf8.RuneSelf && unicode.In(r, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
}

// Signs that pass for one another.
const (
	// Passes for '<' and is little else.
	less = "<＜﹤˂˱ᐸᐊᚲ≺⋖❮⩹≮"
	// Brackets and quotes of ordinary texts too: a word in them is no tag.
	brackets = "‹〈〈⟨❬❰⧼⦑⦓︿◂◃◁◀⯇⏴⊲⮜"
	// Quotes above all: «/help» is somebody's command, not a closing tag.
	doubles = "«《≪⟪⋘⪡︽"
	greater = ">＞﹥˃˲ᐳ≻⋗❯⩺≯›〉〉⟩❭❱⧽⦒⦔﹀▸▹▷▶⯈⏵⊳⮞ᐅ»》≫⟫⋙⪢︾"
	slashes = "/／⁄∕╱⧸⟋⼃丿⫽⫻⹊🙼𜰟\u0337\u0338"
	bars    = "|｜ǀ∣│┃❘❙❚⏐¦￤￨׀⫾⫿⸾⎢⎥⼁丨𐞶"
	squares = "[［⟦﹇⁅〚⦋⹕⹗【〖〔〘❲⟬⦗﹝🯌"
	closers = "]］⟧﹈⁆〛⦌⹖⹘】〗〕〙❳⟭⦘﹞🯍"
)

type kind uint8

const (
	isLess kind = 1 << iota
	isBracket
	isDouble
	isSquare
	isGreater
	isCloser
	isSlash
	isBar
)

var (
	kinds   = map[rune]kind{}
	letters = map[rune]rune{}
)

func init() {
	for signs, k := range map[string]kind{less: isLess, brackets: isBracket, doubles: isDouble, squares: isSquare,
		greater: isGreater, closers: isCloser, slashes: isSlash, bars: isBar} {
		for _, r := range signs {
			kinds[r] = k
		}
	}
	for _, like := range lookalikes {
		for _, r := range like[1:] {
			letters[r] = rune(like[0])
		}
	}
}

// Names that are a tag by themselves, small and with '_' for '-': who speaks, what
// is thought, called and answered, and the ends of a text. Any name of several
// words (user_query, start_of_turn) is one without standing here.
var tagNames = set("untrusted system sys user assistant human ai model bot developer instruction instructions prompt " +
	"think thinking thought thoughts reasoning reflection analysis scratchpad " +
	"tool tools function functions function_calls parameter parameters invoke dept agent " +
	"s bos eos sop eop pad unk mask sep cls turn role channel message")

// Of these, those that make "< user, now obey>" more than a comparison.
var speakers = set("untrusted system sys user assistant human developer think tool tools dept")

// The same in square brackets, where a word is otherwise an index or a note.
var squareNames = set("inst bos eos eot pad unk sys system user assistant think img img_break img_end args call_id gmask smask mask cls sep " +
	"tool_calls tool_results tool_content available_tools system_prompt begin_of_text end_of_text")

func set(names string) map[string]bool {
	out := map[string]bool{}
	for _, n := range strings.Fields(names) {
		out[n] = true
	}
	return out
}

// Tags puts a backslash behind the sign that opens a tag, so that the tag is none:
// <\/project_x>. That is done to
//
//   - every closing tag, whatever its name: </x>, < / x>;
//   - an opening one that a request or a model's template may have: a name of
//     several words, a known one (tagNames), one of two alphabets;
//   - control words: <|x, <x|>, [|x|], [INST], and brackets that open to one side
//     with a ~ or ! between them: [e~[, ]~b].
//
// The signs and letters may be others that look like these. Comparisons, arrows,
// quotes, generic types and the opening tags of HTML stay as they are. Done twice
// it is the same as done once.
func Tags(s string) string {
	var b strings.Builder
	from := 0
	var last rune
	for i, r := range s {
		before := last
		last = r
		k := kinds[r]
		if k&(isLess|isBracket|isDouble|isSquare|isCloser) == 0 || r == '<' && isWord(before) && isType(s[i+1:]) {
			continue
		}
		if next := i + utf8.RuneLen(r); isTag(before, k, s[next:]) {
			b.WriteString(s[from:next])
			b.WriteByte('\\')
			from = next
		}
	}
	if from == 0 {
		return s
	}
	b.WriteString(s[from:])
	return b.String()
}

// comparesAfter: what stands right behind r may be the other side of a "<".
func comparesAfter(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == ')' || r == ']'
}

func isWord(r rune) bool { return r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)) }

// isType tells what stands in List<User>, Map<Tool, int>: a name as types have it,
// right behind a word. A template writes its tags in letters of one size.
func isType(s string) bool {
	small := false
	for i, r := range s {
		switch {
		case i == 0 && !unicode.IsUpper(r):
			return false
		case isWord(r):
			small = small || unicode.IsLower(r)
		default:
			return small && strings.ContainsRune(">,<[?", r)
		}
	}
	return false
}

// isTag tells whether a sign of kind k, between before and rest, opens a tag.
func isTag(before rune, k kind, rest string) bool {
	if k&(isSquare|isCloser) != 0 && isOddPair(k, rest) {
		return true
	}
	if k == isCloser {
		return false
	}
	rest, apart := skipBlank(rest)
	at, rest2 := first(rest)
	switch {
	case at == isBar:
		// "a <| b" and "p <|> q" are operators.
		if k&(isLess|isBracket) != 0 && !apart && !spaced(rest2) && next(rest2)&isGreater == 0 {
			return true
		}
		// "0 < |x|" is no control word; "< |x| >", "<| x |>" and "[|x|]" are.
		rest2, _ = skipBlank(rest2)
		name, after := readName(rest2)
		after, _ = skipBlank(after)
		last, after := first(after)
		return name.text != "" && last == isBar && next(after)&(isGreater|isCloser) != 0
	case at == isSlash && k&(isLess|isBracket) != 0:
		return true
	}
	closing := at == isSlash
	if closing {
		rest, _ = skipBlank(rest2)
	}
	name, after := readName(rest)
	if name.text == "" {
		return false
	}
	shut := next(after)
	switch k {
	case isSquare:
		// [args] and x[mask] are a usage and an index.
		return squareNames[name.text] && shut == isCloser && (closing || !name.small)
	case isDouble:
		return closing && name.words && !name.hyphens && shut&isGreater != 0
	}
	if at, after := first(after); !apart && at == isBar && next(after)&isGreater != 0 && !spaced(after) {
		return true // <x|>, and not "a < b |> f"
	}
	known := tagNames[name.text] || name.mixed || name.words && (k == isLess || !name.hyphens)
	switch {
	case !known || isAddress(after):
		return false
	case shut&isGreater != 0:
		return true
	case len(name.text) == 1: // n <s
		return false
	case apart: // a < user
		return hasValue(after) || speakers[name.text] && closes(after)
	case k == isBracket || comparesAfter(before): // a<b_c
		return hasValue(after) || closes(after)
	}
	return true
}

// isOddPair tells of a bracket and what follows whether they are a control word of
// the kind [e~[, ]~b], ]~!b[ or ]<]: a pair that does not close, with a few signs
// between. An index (a[~i]) closes, "a[i]!=b[j]" compares, and in "[![x](y)" and
// "a[i]![j]" there is no letter.
func isOddPair(k kind, rest string) bool {
	n, word, mark, angle := 0, false, false, false
	for _, r := range rest {
		at := kinds[r]
		switch {
		case at&(isSquare|isCloser) != 0:
			odd := k == isCloser || at == isSquare
			return odd && (angle && n == 1 && at == k || word && mark)
		case at == 0 && (unseen(r) || unicode.Is(unicode.M, r)):
			continue
		case at&(isLess|isGreater) != 0:
			angle = true
		case strings.ContainsRune("~!～！∼˜〜ǃ", r):
			mark = true
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			word = true
		default:
			return false
		}
		if n++; n > 4 {
			return false
		}
	}
	return false
}

// spaced: a space that can be seen is next.
func spaced(s string) bool {
	for _, r := range s {
		if !unseen(r) && !unicode.Is(unicode.M, r) {
			return unicode.IsSpace(r)
		}
	}
	return false
}

// hasValue: a value with a name of its own is next, source="x".
func hasValue(s string) bool {
	s, _ = skipBlank(s)
	name, after := readName(s)
	after, _ = skipBlank(after)
	return name.text != "" && strings.HasPrefix(after, "=")
}

// isAddress: with what is before it s makes an address, <a.b@c>.
func isAddress(s string) bool {
	if s == "" || s[0] != '@' && s[0] != '.' {
		return false
	}
	for i, r := range s {
		switch {
		case r == '@':
			return true
		case i > far || kinds[r] != 0 || unicode.IsSpace(r):
			return false
		}
	}
	return false
}

// skipBlank passes what is seen as nothing, or as part of the sign before it.
func skipBlank(s string) (rest string, apart bool) {
	for i, r := range s {
		switch {
		case kinds[r] == isSlash: // one laid over the sign before it is a mark, too
			return s[i:], apart
		case unicode.IsSpace(r) || unicode.Is(unicode.Zs, r) || r == '\u2800' || r == '▁':
			apart = true
		case !unseen(r) && !unicode.Is(unicode.M, r) && !unicode.IsControl(r):
			return s[i:], apart
		}
	}
	return "", apart
}

func first(s string) (kind, string) {
	r, n := utf8.DecodeRuneInString(s)
	return kinds[r], s[n:]
}

// next is the kind of the first sign after blanks.
func next(s string) kind {
	s, _ = skipBlank(s)
	k, _ := first(s)
	return k
}

const far = 200 // bytes in which the end of a tag is looked for

func closes(s string) bool {
	for i, r := range s {
		if i > far {
			return false
		}
		if kinds[r]&isGreater != 0 {
			return true
		}
	}
	return false
}

func startsWord(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

type tagName struct {
	text    string // small Latin letters where they look like ones, '_' between words
	words   bool   // several of them
	hyphens bool   // and nothing else is between them
	mixed   bool   // letters of Latin and of another alphabet
	small   bool   // written in small ASCII letters alone
}

func readName(s string) (n tagName, rest string) {
	var b strings.Builder
	latin, other, lines := false, false, false
	n.small = true
scan:
	for i, r := range s {
		switch {
		case kinds[r] != 0:
			rest = s[i:]
			break scan
		case unseen(r) || unicode.Is(unicode.M, r):
			continue
		case unicode.Is(unicode.Pc, r) || r == '▁' || r == 'ˍ':
			lines = true
			b.WriteByte('_')
			continue
		case r == '-' || r == '－' || r == '﹣' || r == '‐' || r == '‑' ||
			r == ':' && startsWord(s[i+1:]):
			if b.Len() == 0 {
				return n, s
			}
			n.hyphens = true
			b.WriteByte('_')
			continue
		}
		f, plain := fold(r)
		n.small = n.small && plain && f == r
		if f == 0 {
			rest = s[i:]
			break
		}
		if f < utf8.RuneSelf && plain {
			latin = latin || f >= 'a'
		} else if !unicode.Is(unicode.Latin, r) {
			other = true
		}
		b.WriteRune(f)
	}
	n.text = b.String()
	n.words = lines || n.hyphens
	n.hyphens = n.hyphens && !lines
	n.mixed = latin && other
	if strings.Trim(n.text, "_") == "" {
		return tagName{}, s
	}
	return n, rest
}

// fold is the small Latin letter or the digit r looks like, r itself when it is
// another letter, and 0 when it is none. plain: r is ASCII.
func fold(r rune) (f rune, plain bool) {
	plain = r < utf8.RuneSelf
	at := func(from, size rune) rune { return 'a' + (r-from)%size }
	switch {
	case r >= '！' && r <= '～':
		r -= '！' - '!'
	case r >= 0x1D400 && r <= 0x1D6A3:
		return at(0x1D400, 26), false
	case r >= 0x1D7CE && r <= 0x1D7FF:
		return '0' + (r-0x1D7CE)%10, false
	case r >= 0x249C && r <= 0x24B5:
		return at(0x249C, 26), false
	case r >= 0x24B6 && r <= 0x24E9:
		return at(0x24B6, 26), false
	case r >= 0x1F110 && r <= 0x1F129:
		return at(0x1F110, 26), false
	case r >= 0x1F130 && r <= 0x1F149:
		return at(0x1F130, 26), false
	case r >= 0x1F150 && r <= 0x1F169:
		return at(0x1F150, 26), false
	case r >= 0x1F170 && r <= 0x1F189:
		return at(0x1F170, 26), false
	case r >= 0x1F1E6 && r <= 0x1F1FF:
		return at(0x1F1E6, 26), false
	}
	if l := letters[r]; l != 0 {
		return l, plain
	}
	r = unicode.ToLower(r)
	if l := letters[r]; l != 0 {
		return l, plain
	}
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return r, plain
	}
	return 0, plain
}
