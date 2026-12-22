package resolver

import (
	"errors"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/protocol"
)

// A blank line that holds spaces, at the edge of a block. When it is the
// block's first line the match began at its "\n", and the spaces before it
// were left as an indent of the replacement; when it is the line after the
// block, its spaces went with the edit.
func TestApplySearchReplace_BlankLinesWithSpacesAtTheEdge(t *testing.T) {
	const file = "head\n\t\t\nfoo()\nbar()\n  \ntail\n"
	for _, tc := range []struct{ name, search, replace, want string }{
		{"first line, as the file has it", "\t\t\nfoo()\nbar()\n", "baz()\n", "head\nbaz()\n  \ntail\n"},
		{"first line, other spaces", "    \nfoo()\nbar()\n", "baz()\n", "head\nbaz()\n  \ntail\n"},
		{"the line after", "foo()  \nbar()\n", "baz()\n", "head\n\t\t\nbaz()\n  \ntail\n"},
		{"the line after, removing", "foo()  \nbar()\n", "", "head\n\t\t\n  \ntail\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ApplySearchReplace([]byte(file), tc.search, tc.replace)
			if err != nil || string(got) != tc.want {
				t.Errorf("LF:   got %q, %v\nwant %q", got, err, tc.want)
			}
			got, err = ApplySearchReplace([]byte(toCRLF(file)), tc.search, tc.replace)
			if err != nil || string(got) != toCRLF(tc.want) {
				t.Errorf("CRLF: got %q, %v\nwant %q", got, err, toCRLF(tc.want))
			}
		})
	}
}

// Two places a block fits that share lines are two places. The second was
// not seen, and the edit went to the first without a word.
func TestApplySearchReplace_OverlappingMatchesAreAmbiguous(t *testing.T) {
	const file = "\ta()\nb()\n\ta()\nb()\n\ta()\n"
	for name, search := range map[string]string{
		"exact":        "\ta()\nb()\n\ta()\n",
		"line-trimmed": "\ta() \nb()\n\ta()\n",
		"indented":     "    a()\nb()\n    a()\n",
	} {
		got, err := ApplySearchReplace([]byte(file), search, "c()\n")
		var pe *protocol.Error
		if !errors.As(err, &pe) || pe.Code != protocol.AmbiguousMatch {
			t.Errorf("%s: got %q, %v; want AmbiguousMatch", name, got, err)
		}
	}
	if lines := findAllMatchLines(file, "\ta()\nb()\n\ta()\n", 5); len(lines) != 2 || lines[0] != 1 || lines[1] != 3 {
		t.Errorf("lines = %v, want [1 3]", lines)
	}
}

func toCRLF(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }

// An indent the file does not have is not a line break it has: the pass that
// trims the block took the break before the line for one of the spaces, and
// the replacement was glued to the line above.
func TestApplySearchReplace_SpacesOfTheBlockAreNotLineBreaksOfTheFile(t *testing.T) {
	const file = "one\nend\n\ntwo\n"
	for _, tc := range []struct{ name, search, want string }{
		{"before", "  end", "one\nEND\n\ntwo\n"},
		{"after", "end   ", "one\nEND\n\ntwo\n"},
		{"a break and spaces", "\n  end", "oneEND\n\ntwo\n"}, // the block has the break, so it is the edit's
	} {
		got, err := ApplySearchReplace([]byte(file), tc.search, "END")
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: LF: got %q, %v; want %q", tc.name, got, err, tc.want)
		}
		got, err = ApplySearchReplace([]byte(toCRLF(file)), tc.search, "END")
		if err != nil || string(got) != toCRLF(tc.want) {
			t.Errorf("%s: CRLF: got %q, %v; want %q", tc.name, got, err, toCRLF(tc.want))
		}
	}
}

// A search that does not fit exactly never ends inside a word: "x = 1 " is
// not in "x = 10", where the edit left the "0" behind.
func TestApplySearchReplace_AnInexactMatchDoesNotCutAWord(t *testing.T) {
	for _, tc := range []struct{ file, search string }{
		{"x = 10\ny\n", "x = 1 "},
		{"x = 10\ny\n", "x  = 1"},
		{"\tbar\ny\n", "    b"},
		{"\tendpoint\ny\n", "  end"},
		{"\tприветы\ny\n", "    привет"},
		{"my_name = 1\ny\n", "name  = 1"},
	} {
		if got, err := ApplySearchReplace([]byte(tc.file), tc.search, "Z"); err == nil {
			t.Errorf("%q in %q: got %q, want a refusal", tc.search, tc.file, got)
		}
	}
	for _, tc := range []struct{ file, search, want string }{
		{"x = 10\ny\n", "x  = 10", "Z\ny\n"},
		{"\tfoo(a)\ny\n", "    foo(", "Za)\ny\n"},
	} {
		if got, err := ApplySearchReplace([]byte(tc.file), tc.search, "Z"); err != nil || string(got) != tc.want {
			t.Errorf("%q in %q: got %q, %v; want %q", tc.search, tc.file, got, err, tc.want)
		}
	}
}

// A blank line at the edge of a block is a blank line, not the end of
// whatever line stands there; and an indent is replaced whole or not at all.
func TestApplySearchReplace_ABlankLineOfTheBlockIsABlankLine(t *testing.T) {
	for _, tc := range []struct{ name, file, search, replace, want string }{
		{"the file has none", "a {\n  b\n}\n", "    \n  b\n", "  c\n", "a {\n  c\n}\n"},
		{"the file has none, other indent", "a {\n  b\n}\n", "    \nb\n", "  c\n", "a {\n  c\n}\n"},
		{"the file has one", "a\n\n\t\tb\nc\n", "\nb\n", "\nd\n", "a\n\nd\nc\n"},
		{"deeper in the file", "a\n\t\t\t\tb\nc\n", "  b\n", "  d\n", "a\n  d\nc\n"},
		{"the next line's indent stays", "\tb\n\t\t\n\t\tc\n", "  b\n    \n", "", "\t\tc\n"},
	} {
		got, err := ApplySearchReplace([]byte(tc.file), tc.search, tc.replace)
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: LF: got %q, %v; want %q", tc.name, got, err, tc.want)
		}
		got, err = ApplySearchReplace([]byte(toCRLF(tc.file)), tc.search, tc.replace)
		if err != nil || string(got) != toCRLF(tc.want) {
			t.Errorf("%s: CRLF: got %q, %v; want %q", tc.name, got, err, toCRLF(tc.want))
		}
	}
}
