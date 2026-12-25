package commands

import "strings"

// word is one word of a command line without its quotes.
type word struct {
	text   string
	quoted bool // some of it stood in quotes
}

// split takes a line apart into commands and those into words, as a shell
// would, near enough: what stands in brackets or after a "$(" is a command
// too. A backslash is taken for itself before a letter: on Windows it is a
// path.
func split(line string) [][]word {
	var (
		out   [][]word
		words []word
		b     strings.Builder
		begun bool
		quote bool
	)
	endWord := func() {
		if begun {
			words = append(words, word{b.String(), quote})
		}
		b.Reset()
		begun, quote = false, false
	}
	endCommand := func() {
		endWord()
		if len(words) > 0 {
			out = append(out, words)
		}
		words = nil
	}
	for i := 0; i < len(line); i++ {
		switch c := line[i]; c {
		case ' ', '\t', '<', '>':
			endWord()
		case '\n', ';', '|', '&', '(', ')', '`':
			endCommand()
		case '"', '\'':
			begun, quote = true, true
			for i++; i < len(line) && line[i] != c; i++ {
				if line[i] == '\\' && c == '"' && i+1 < len(line) && strings.IndexByte("\"\\$`", line[i+1]) >= 0 {
					i++
				}
				b.WriteByte(line[i])
			}
		case '\\':
			if i+1 < len(line) && strings.IndexByte(" \t\n\"'\\;&|()<>$`", line[i+1]) >= 0 {
				i++
				if line[i] == '\n' {
					continue
				}
			}
			begun = true
			b.WriteByte(line[i])
		default:
			begun = true
			b.WriteByte(c)
		}
	}
	endCommand()
	return out
}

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
	var parts []string
	for _, words := range split(line) {
		parts = append(parts, joined(words))
	}
	return strings.Join(parts, " ; ")
}
