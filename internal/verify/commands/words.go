package commands

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// word is one word of a command line without its quotes.
type word struct {
	text  string
	quote byte // some of it stood in these quotes, 0 for none
}

// part is one command of a line, or a bracket around some.
type part struct {
	bracket byte // '(' or ')', of a subshell of any kind; 0 for a command
	words   []word
	targets []string // the files it writes to and reads from
	// before and after are what stands between it and its neighbours: "&&",
	// "||", "|", "&", ";", or "" at an end and at a bracket.
	before, after string
}

// split takes a line apart into commands and those into words, as a shell
// would, near enough: what stands in brackets or after a "$(" is a command
// too. A backslash is taken for itself before a letter: on Windows it is a
// path.
//
// odd is the first thing in it that the shells read each in its own way, or
// that is not followed here: cmd.exe, which npm gives its scripts to on
// Windows, knows no single quotes and no ";". Without it the parts are what
// any of them runs.
func split(line string) (parts []part, odd string) {
	var (
		cur       part
		b         strings.Builder
		begun     bool
		quote     byte
		redirects bool // the next word is the file of a ">" or a "<"
		ticks     bool // a "`" is open
	)
	strange := func(what string) {
		if odd == "" {
			odd = what
		}
	}
	endWord := func() {
		if begun {
			if redirects {
				if !isNull(b.String()) {
					cur.targets = append(cur.targets, b.String())
					strange(">")
				}
			} else {
				cur.words = append(cur.words, word{b.String(), quote})
			}
			redirects = false
		}
		b.Reset()
		begun, quote = false, 0
	}
	endCommand := func(op string) {
		endWord()
		redirects = false
		if len(cur.words)+len(cur.targets) > 0 {
			cur.after = op
			parts = append(parts, cur)
		}
		cur = part{before: op}
	}
	bracket := func(c byte) {
		endWord()
		op := cur.before
		if len(cur.words)+len(cur.targets) > 0 {
			op = ""
		}
		endCommand("")
		parts = append(parts, part{bracket: c, before: op})
	}
	for i := 0; i < len(line); i++ {
		next := byte(0)
		if i+1 < len(line) {
			next = line[i+1]
		}
		switch c := line[i]; c {
		case ' ', '\t':
			endWord()
		case '<', '>':
			if n := b.String(); begun && quote == 0 && strings.Trim(n, "0123456789") == "" {
				b.Reset() // 2>
				begun = false
			}
			endWord()
			if next == c {
				i++
			}
			if i+2 < len(line) && line[i+1] == '&' && (line[i+2] == '1' || line[i+2] == '2') {
				i += 2 // 2>&1
				continue
			}
			redirects = true
		case '&', '|':
			switch {
			case next == c:
				i++
				endCommand(string(c) + string(c))
			case c == '&':
				strange("&")
				endCommand("&")
			default:
				endCommand("|")
			}
		case '\n', ';':
			strange(";")
			endCommand(";")
		case '(', ')':
			strange("(")
			bracket(c)
		case '`':
			strange("`")
			if ticks = !ticks; ticks {
				bracket('(')
			} else {
				bracket(')')
			}
		case '"', '\'':
			if c == '\'' {
				strange("'")
			}
			begun, quote = true, c
			for i++; i < len(line) && line[i] != c; i++ {
				if line[i] == '\\' && c == '"' && i+1 < len(line) && strings.IndexByte("\"\\$`", line[i+1]) >= 0 {
					i++
				}
				if strings.IndexByte("$`%!^\\\n", line[i]) >= 0 {
					strange(string(line[i]))
				}
				b.WriteByte(line[i])
			}
			if i >= len(line) {
				strange("\"")
			}
		case '\\':
			strange(`\`)
			if strings.IndexByte(" \t\n\"'\\;&|()<>$`", next) >= 0 && i+1 < len(line) {
				i++
				if line[i] == '\n' {
					continue
				}
			}
			begun = true
			b.WriteByte(line[i])
		default:
			if strings.IndexByte("$%!^*?[]{}~#\r", c) >= 0 {
				strange(string(c))
			}
			begun = true
			b.WriteByte(c)
		}
	}
	endCommand("")
	return parts, odd
}

// isNull is the file that is none.
func isNull(name string) bool { return name == "/dev/null" || strings.EqualFold(name, "nul") }

func joined(words []word) string {
	parts := make([]string, len(words))
	for i, w := range words {
		parts[i] = w.text
	}
	return strings.Join(parts, " ")
}

// plainWords is a line as it is compared with another: its words, whatever the
// spaces and quotes.
func plainWords(line string) string {
	var out []string
	parts, _ := split(line)
	for _, p := range parts {
		if len(p.words) > 0 {
			out = append(out, joined(p.words))
		}
	}
	return strings.Join(out, " ; ")
}

// plainWord is a word that means itself to every shell.
const plainWord = `[\p{L}\p{N}_./:@+=,-]+`

var (
	plainRe = regexp.MustCompile(`^` + plainWord + `$`)
	// blankRe is a run of blanks that may move what follows out of sight.
	blankRe = regexp.MustCompile(`[ \t\n]{3,}`)
)

// rightToLeft reports a letter of the scripts that turn the order of what
// stands around them: by the blocks Unicode keeps for them.
func rightToLeft(r rune) bool {
	return r >= 0x0590 && r <= 0x08ff || r >= 0xfb1d && r <= 0xfdff || r >= 0xfe70 && r <= 0xfeff || r >= 0x10800 && r <= 0x10fff || r >= 0x1e800 && r <= 0x1efff
}

// unseen reports a letter that a person does not see, or takes for a space.
func unseen(r rune) bool {
	return r == utf8.RuneError || r == 0x2800 || !unicode.IsPrint(r) ||
		unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector)
}

// looksAsItIs reports a name that is what a person reads: no unseen letters
// and no line ends, which would make two names of it.
func looksAsItIs(s string) bool { return utf8.ValidString(s) && !strings.ContainsFunc(s, unseen) }

// shown is a text with what is not seen in it, or moves the rest about,
// written out: letters, and long runs of blanks with their count. Other line
// ends and tabs stay.
func shown(s string) string {
	s = blankRe.ReplaceAllStringFunc(s, func(run string) string {
		var b strings.Builder
		for run != "" {
			rest := strings.TrimLeft(run, run[:1])
			fmt.Fprintf(&b, `\u%04x{%d}`, run[0], len(run)-len(rest))
			run = rest
		}
		return b.String()
	})
	if looksAsItIs(s) && !strings.ContainsFunc(s, rightToLeft) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t' || !unseen(r) && !rightToLeft(r):
			b.WriteRune(r)
		case r > 0xffff:
			fmt.Fprintf(&b, `\U%08x`, r)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.String()
}
