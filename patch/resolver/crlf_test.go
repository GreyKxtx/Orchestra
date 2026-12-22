package resolver

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/patches"
)

const crlfSheet = "one\ntwo\n\n.card {\n  color: red;\n  margin: 0 auto;\n  padding: 12px;\n}\n.next {\n  color: blue;\n}\n"

// An edit lands on the same lines whatever the file's line endings are: the
// model writes "\n", and the CRLF copy of a file must come out as the CRLF
// copy of the LF result. The anchor and fuzzy passes took their offsets from
// an LF copy, one byte short for every line above the block, and a match that
// began with a line break began between its "\r" and "\n".
func TestApplySearchReplace_SameEditOnACRLFFile(t *testing.T) {
	cases := []struct {
		name, pass            string
		file, search, replace string
		want                  string
	}{
		{
			name: "a typo in the middle of the block", pass: "block-anchor",
			file:    crlfSheet,
			search:  ".card {\n  colour: red;\n  margin: 0 auto;\n  padding: 12px;\n}\n",
			replace: ".card {\n  color: green;\n}\n",
			want:    "one\ntwo\n\n.card {\n  color: green;\n}\n.next {\n  color: blue;\n}\n",
		},
		{
			name: "a typo in the last line of the block", pass: "fuzzy-block",
			file:    crlfSheet,
			search:  ".card {\n  color: red;\n  margin: 0 autos;\n",
			replace: ".card {\n  color: green;\n",
			want:    "one\ntwo\n\n.card {\n  color: green;\n  padding: 12px;\n}\n.next {\n  color: blue;\n}\n",
		},
		{
			name: "a typo in a block that begins with a blank line", pass: "double-anchor",
			file:    crlfSheet,
			search:  "\n.card {\n  color: red;\n  margin: 0 autos;\n  padding: 12px;\n}\n",
			replace: "\n.card {\n  color: green;\n}\n",
			want:    "one\ntwo\n\n.card {\n  color: green;\n}\n.next {\n  color: blue;\n}\n",
		},
		{
			name: "a typo in a block that ends a file with no final line break", pass: "block-anchor",
			file:    "one\n.card {\n  color: red;\n  margin: 0 auto;\n}",
			search:  ".card {\n  colour: red;\n  margin: 0 auto;\n}",
			replace: ".card {\n  color: green;\n}",
			want:    "one\n.card {\n  color: green;\n}",
		},
		{
			name: "a typo, and neither side ends with a line break", pass: "block-anchor",
			file:    crlfSheet,
			search:  ".card {\n  colour: red;\n  margin: 0 auto;\n  padding: 12px;\n}",
			replace: ".card {\n  color: green;\n}",
			want:    "one\ntwo\n\n.card {\n  color: green;\n}\n.next {\n  color: blue;\n}\n",
		},
		{
			name: "a typo in the last block, sent without its final line break", pass: "fuzzy-block",
			file:    "one\n.card {\n  color: red;\n  margin: 0 auto;\n",
			search:  ".card {\n  color: red;\n  margin: 0 autos;",
			replace: ".card {\n  color: green;",
			want:    "one\n.card {\n  color: green;\n",
		},
		{
			// What the exact pass makes of the same pair.
			name: "a typo, and only the search ends with a line break", pass: "block-anchor",
			file:    crlfSheet,
			search:  ".card {\n  colour: red;\n  margin: 0 auto;\n  padding: 12px;\n}\n",
			replace: "/* gone */ ",
			want:    "one\ntwo\n\n/* gone */ .next {\n  color: blue;\n}\n",
		},
		{
			name: "one line, the search begins with a line break", pass: "exact",
			file:    crlfSheet,
			search:  "\ntwo",
			replace: "\nTWO",
			want:    strings.Replace(crlfSheet, "two", "TWO", 1),
		},
		{
			name: "whole lines, the search begins with a line break", pass: "exact",
			file:    "one  \ntwo\nthree\n",
			search:  "\ntwo\nthree\n",
			replace: "\nTWO\nthree\n",
			want:    "one  \nTWO\nthree\n",
		},
		{
			name: "whole lines, the search begins with a line break, and has a space too many", pass: "line-trimmed",
			file:    "one  \ntwo\nthree\n",
			search:  "\ntwo\nthree \n",
			replace: "\nTWO\nthree\n",
			want:    "one  \nTWO\nthree\n",
		},
		{
			name: "the replacement drops the line break the search begins with", pass: "exact",
			file:    crlfSheet,
			search:  "\ntwo",
			replace: ", two",
			want:    strings.Replace(crlfSheet, "one\ntwo", "one, two", 1),
		},
		{
			name: "more blank lines around the search than in the file", pass: "trimmed-boundary",
			file:    "one\ntwo\nthree\n",
			search:  "\n\ntwo\n",
			replace: "\nTWO\n",
			want:    "one\nTWO\nthree\n",
		},
		{
			// Missed here, the block went to double-anchor, which took the
			// blank line after it as well.
			name: "a blank line too many before a block of several lines", pass: "trimmed-boundary",
			file:    "one\ntwo\nthree\nfour\n\nfive\n",
			search:  "\none\ntwo\nthree\nfour\n",
			replace: "ONE\n",
			want:    "ONE\n\nfive\n",
		},
		{
			name: "a blank line before the first line of the file", pass: "trimmed-boundary",
			file:    "one\ntwo\n",
			search:  "\none\n",
			replace: "ONE\n",
			want:    "ONE\ntwo\n",
		},
	}
	crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ApplySearchReplace([]byte(tc.file), tc.search, tc.replace)
			if err != nil || string(got) != tc.want {
				t.Fatalf("LF file: %v\n got %q\nwant %q", err, got, tc.want)
			}
			got, err = ApplySearchReplace([]byte(crlf(tc.file)), tc.search, tc.replace)
			if err != nil || string(got) != crlf(tc.want) {
				t.Errorf("CRLF file: %v\n got %q\nwant %q", err, got, crlf(tc.want))
			}
			// The case is about the pass it names; another pass taking it
			// would leave that one untested.
			if _, _, _, pass := forgivingFind(crlf(tc.file), tc.search); pass != tc.pass {
				t.Errorf("CRLF file matched by %q, want %q", pass, tc.pass)
			}
		})
	}
}

// The applier's re-check cannot catch a shifted range — Expected is cut from
// the same shifted place — so the resolver is the only guard before the disk.
func TestResolveSearchReplace_FuzzyMatchOnACRLFFileReachesTheDiskWhole(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "s.css")
	if err := os.WriteFile(file, []byte("one\r\ntwo\r\n.card {\r\n  color: red;\r\n  margin: 0;\r\n}\r\n.next {}\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveExternalPatches(root, []patches.Patch{{
		Type: patches.TypeFileSearchReplace, Path: "s.css",
		Search:  ".card {\n  colour: red;\n  margin: 0;\n}\n",
		Replace: ".card {\n  color: green;\n}\n",
	}})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if _, err := applier.ApplyAnyOps(root, resolved, applier.ApplyOptions{}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if want := "one\r\ntwo\r\n.card {\r\n  color: green;\r\n}\r\n.next {}\r\n"; string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// Offsets are into the text as given, also when its line endings are mixed.
func TestBlockLinesAndOffsets_MixedLineEndings(t *testing.T) {
	lines, starts := blockLinesAndOffsets("a\r\nbb\nccc\r\n")
	if want := []string{"a", "bb", "ccc", ""}; !slices.Equal(lines, want) {
		t.Errorf("lines = %q, want %q", lines, want)
	}
	if want := []int{0, 3, 6, 11}; !slices.Equal(starts, want) {
		t.Errorf("starts = %v, want %v", starts, want)
	}
}

// A mostly-LF file takes the replacement in LF; the line break the search
// begins with belongs to the line before the edit and keeps its own ending.
func TestApplySearchReplace_KeepsTheLineBreakBeforeTheEditInAMixedFile(t *testing.T) {
	got, err := ApplySearchReplace([]byte("a\nb\nc\none\r\ntwo\nthree\n"), "\ntwo", "\nTWO")
	if err != nil {
		t.Fatalf("ApplySearchReplace: %v", err)
	}
	if want := "a\nb\nc\none\r\nTWO\nthree\n"; string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// A diff changes the lines it names. One "\r\n" in a file used to turn every
// line of it to CRLF, and the change of one line into a change of them all.
func TestApplyUnifiedDiff_UntouchedLinesKeepTheirEndings(t *testing.T) {
	for _, tc := range []struct{ name, file, diff, want string }{
		{"mostly LF",
			"a\nb\r\nc\nd\ne\n",
			"@@ -3,2 +3,3 @@\n c\n-d\n+D\n+D2\n",
			"a\nb\r\nc\nD\nD2\ne\n"},
		{"mostly CRLF",
			"a\r\nb\nc\r\nd\r\n",
			"@@ -2,2 +2,3 @@\n b\n+new\n c\n",
			"a\r\nb\nnew\r\nc\r\nd\r\n"},
		{"as many of each, as in search_replace",
			"a\r\nb\n",
			"@@ -1,2 +1,3 @@\n a\n+new\n b\n",
			"a\r\nnew\r\nb\n"},
		{"a diff written with CRLF",
			"a\nb\r\nc\n",
			"@@ -3 +3,2 @@\r\n c\r\n+d\r\n",
			"a\nb\r\nc\nd\n"},
		{"an insertion after a last line without a break",
			"a\r\nb\nc\r\nd",
			"@@ -4 +4,2 @@\n-d\n\\ No newline at end of file\n+d\n+e\n",
			"a\r\nb\nc\r\nd\r\ne\r\n"},
		{"no line break left at the end",
			"a\nb\r\nc\n",
			"@@ -2,2 +2 @@\n b\n-c\n\\ No newline at end of file\n",
			"a\nb\r\n"},
		{"the last line break taken away",
			"a\r\nb\nc\r\n",
			"@@ -3 +3 @@\n-c\n+c\n\\ No newline at end of file\n",
			"a\r\nb\nc"},
		{"nothing but CRLF",
			"a\r\nb\r\n",
			"@@ -1,2 +1,3 @@\n a\n+x\n b\n",
			"a\r\nx\r\nb\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ApplyUnifiedDiff([]byte(tc.file), tc.diff)
			if err != nil || string(got) != tc.want {
				t.Fatalf("%v\n got %q\nwant %q", err, got, tc.want)
			}
		})
	}
}
