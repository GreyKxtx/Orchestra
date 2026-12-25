package apidiff

import (
	"regexp"
	"slices"
	"strings"
)

var (
	protoWord    = regexp.MustCompile(`^[\w.]+`)
	packageAt    = regexp.MustCompile(`^(?:(.*)\.)?v(\d\w*)$`)
	noProtoField = map[string]bool{"option": true, "reserved": true, "extensions": true, "extend": true, "syntax": true, "edition": true, "import": true}
)

// block is a pair of braces of a proto file; what is of no kind is not read.
type block struct{ kind, name string }

func (b block) under(name string) string {
	if b.name == "" {
		return name
	}
	return b.name + "." + name
}

func (b *builder) proto(src []byte) string {
	s := strings.TrimPrefix(string(src), "\ufeff")
	blocks := []block{{kind: "file"}}
	var words []string // of the statement so far
	at := 1            // the line
	begins := 0
	for s != "" {
		if !b.spend(1) {
			return ""
		}
		token := protoWord.FindString(s)
		if token == "" {
			token = s[:1]
			end := 0 // of a comment or a text
			switch {
			case strings.HasPrefix(s, "//"):
				if end = strings.IndexByte(s, '\n'); end < 0 {
					end = len(s)
				}
			case strings.HasPrefix(s, "/*"):
				if end = strings.Index(s[2:], "*/") + 4; end < 4 {
					return whyBroken
				}
			case token == `"` || token == "'":
				if end = textEnd(s); end < 0 {
					return whyBroken
				}
			}
			if end > 0 {
				at += strings.Count(s[:end], "\n")
				s = s[end:]
				continue
			}
		}
		s = s[len(token):]
		in := blocks[len(blocks)-1]
		switch token {
		case "\n":
			at++
		case " ", "\t", "\r":
		case ";":
			b.statement(in, words, begins)
			words = words[:0]
		case "{":
			if len(blocks) >= 10_000 {
				return whyDeep
			}
			blocks, words = append(blocks, b.opens(in, words, begins)), words[:0]
		case "}":
			if len(blocks) == 1 {
				return whyBroken
			}
			blocks, words = blocks[:len(blocks)-1], words[:0]
		default:
			if len(words) == 0 {
				begins = at
			}
			if len(words) < 64 {
				words = append(words, token)
			}
		}
	}
	if len(blocks) > 1 || len(words) > 0 {
		return whyBroken
	}
	return ""
}

// textEnd is where a text that begins s ends, -1 when it does not.
func textEnd(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '\n':
			return -1
		case s[0]:
			return i + 1
		}
	}
	return -1
}

// opens tells what a "{" after these words begins.
func (b *builder) opens(in block, words []string, line int) block {
	if len(words) < 2 || in.kind == "" {
		return block{}
	}
	group := slices.Index(words, "group")
	switch first := words[0]; {
	case (in.kind == "file" || in.kind == "message") && (first == "message" || first == "enum" || first == "service") && len(words) == 2:
		name := in.under(words[1])
		if !b.add(Proto, name, line) {
			return block{}
		}
		b.s.types[key(Proto, name)] = true
		return block{first, name}
	case in.kind == "message" && first == "oneof":
		return in
	case in.kind == "message" && group >= 0 && group+1 < len(words):
		if name := in.under(words[group+1]); b.add(Proto, name, line) {
			return block{"message", name}
		}
	default:
		b.statement(in, words, line) // a call, or a field with an option in braces
	}
	return block{}
}

func (b *builder) statement(in block, words []string, line int) {
	if len(words) < 2 {
		return
	}
	switch {
	case in.kind == "file" && words[0] == "package":
		if m := packageAt.FindStringSubmatch(words[1]); m != nil && b.fits(words[1]) {
			if m[1] == "" {
				m[1] = "package"
			}
			b.version(b.file, m[1], m[2])
		}
	case in.kind == "service" && words[0] == "rpc":
		b.add(Proto, in.under(words[1]), line)
	case in.kind == "message" || in.kind == "enum":
		if i := slices.Index(words, "="); i > 0 && protoWord.MatchString(words[i-1]) && (i > 1 || in.kind == "enum") && !noProtoField[words[0]] {
			b.add(Proto, in.under(words[i-1]), line)
		}
	}
}
