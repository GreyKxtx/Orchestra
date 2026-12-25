package treeparse

import (
	"bytes"
	"fmt"
	"regexp"

	sitter "github.com/smacker/go-tree-sitter"
	"github.com/smacker/go-tree-sitter/kotlin"
)

const (
	// maxChain is how many arrows, or how many open angle brackets, may
	// follow each other within one unfinished statement. Where an arrow is no
	// operator the parser keeps two readings of each, and at the end of the
	// text it copies out the ways through them: time and memory grow with the
	// square of the chain, in a step that no clock and no context interrupts.
	maxChain = 1000
	// maxKotlinStrings is how many strings may be open inside each other. The
	// Kotlin scanner has room for 1024 and ends the process at the next,
	// whatever the stack.
	maxKotlinStrings = 1000
)

// level is what the look keeps of one open bracket.
type level struct {
	closer byte
	arrows int
	angles int
}

// look is the cheap part of the guard: one pass over the text, which knows no
// language. Brackets in strings count, since interpolated code is in strings
// too; a closing bracket ends whatever was opened after its own opening one,
// so a stray bracket in a comment does not add up over a file.
func look(lang *sitter.Language, src []byte) error {
	if *lang == *kotlin.GetLanguage() && kotlinStrings(src) > maxKotlinStrings {
		return fmt.Errorf("%w: more than %d strings within strings", ErrTooDeep, maxKotlinStrings)
	}
	levels := make([]level, 1, 64)
	for i, c := range src {
		top := &levels[len(levels)-1]
		switch c {
		case '(':
			levels = append(levels, level{closer: ')'})
		case '[':
			levels = append(levels, level{closer: ']'})
		case '{':
			levels = append(levels, level{closer: '}'})
		case ')', ']', '}':
			for k := len(levels) - 1; k > 0; k-- {
				if levels[k].closer == c {
					levels = levels[:k]
					break
				}
			}
			if c == '}' { // the end of a block or of a table's row
				top = &levels[len(levels)-1]
				top.arrows, top.angles = 0, 0
			}
		case ';':
			top.arrows, top.angles = 0, 0
		case ',':
			top.arrows = 0
		case '<':
			if i > 0 && isWord(src[i-1]) {
				top.angles++
			}
		case '>':
			if i > 0 && (src[i-1] == '=' || src[i-1] == '-') {
				top.arrows++
			} else if top.angles > 0 {
				top.angles--
			}
		}
		top = &levels[len(levels)-1]
		if len(levels)-1 > MaxNesting {
			return fmt.Errorf("%w: more than %d brackets inside each other", ErrTooDeep, MaxNesting)
		}
		if top.arrows > maxChain || top.angles > maxChain {
			return fmt.Errorf("%w: a statement goes on for more than %d steps", ErrTooDeep, maxChain)
		}
	}
	return nil
}

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// kotlinName is a template that is no more than a name: ${user.name}.
var kotlinName = regexp.MustCompile(`\$\{([A-Za-z_]\w*)(\.[A-Za-z_]\w*)*\}`)

// kotlinKeywords are the words that are no expression by themselves.
var kotlinKeywords = map[string]bool{
	"as": true, "break": true, "class": true, "continue": true, "do": true, "else": true, "for": true, "fun": true,
	"if": true, "in": true, "interface": true, "is": true, "object": true, "package": true, "return": true,
	"super": true, "throw": true, "try": true, "typealias": true, "typeof": true, "val": true, "var": true,
	"when": true, "while": true,
}

// kotlinStrings is how many strings of a Kotlin text may be open inside each
// other at most. One opens inside another only at a ${…}, so it counts those,
// wherever they are: what the parser takes for a string after an error is not
// to be foretold, and any mistake in a template may leave its string open. A
// template that is a name has no room for one.
func kotlinStrings(src []byte) int {
	n := bytes.Count(src, []byte("${"))
	if n <= maxKotlinStrings {
		return n
	}
	for _, m := range kotlinName.FindAllSubmatchIndex(src, -1) {
		if !kotlinKeywords[string(src[m[2]:m[3]])] {
			n--
		}
	}
	return n
}
