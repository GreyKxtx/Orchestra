package applier_test

import (
	"strings"
	"testing"

	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/resolver"
)

// A diff also says whether the file ends with a line break. That was dropped,
// and the file kept the ending it had.
func TestUnifiedPatch_ComesBackWhole(t *testing.T) {
	for _, tc := range []struct{ name, before, after string }{
		{"the last break added", "a\nb", "a\nb\n"},
		{"the last break removed", "a\nb\n", "a\nb"},
		{"added with a line", "a\nb", "a\nb\nc\n"},
		{"neither has it", "a\nb", "a\nc"},
		{"both have it", "a\nb\n", "a\nc\n"},
		{"changed far above the end", "a\n1\n2\n3\n4\n5\n6\nb", "c\n1\n2\n3\n4\n5\n6\nb"},
		{"one blank line", "\n", "x\ny\n"},
		{"one blank line, removed", "\n", ""},
		{"all removed", "a\nb\n", ""},
		{"an SQL comment removed", "-- old\nselect 1;\n-- note\n", "select 1;\n-- note\n"},
		{"a line of pluses added", "a\nb\n", "a\n++ c\nb\n"},
		{"a blank line at the end", "a\nb\n", "a\nb\n\n"},
	} {
		diff := applier.UnifiedPatch([]applier.FileDiff{{Path: "f.txt", Before: tc.before, After: tc.after}})
		got, err := resolver.ApplyUnifiedDiff([]byte(tc.before), diff)
		if err != nil || string(got) != tc.after {
			t.Errorf("%s: got %q, %v; want %q\n%s", tc.name, got, err, tc.after, diff)
		}
		if strings.Count(tc.before, "\n") < 2 {
			continue // too short to tell the line endings by
		}
		crlf := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
		if got, err := resolver.ApplyUnifiedDiff([]byte(crlf(tc.before)), diff); err != nil || string(got) != crlf(tc.after) {
			t.Errorf("%s, CRLF: got %q, %v; want %q", tc.name, got, err, crlf(tc.after))
		}
	}
}

// An editor or a model that strips trailing spaces leaves a blank context line
// with no space in front. git reads it as blank, and so does this.
func TestApplyUnifiedDiff_ABlankContextLineWithoutItsSpace(t *testing.T) {
	got, err := resolver.ApplyUnifiedDiff([]byte("a\n\nb\n"), "@@ -1,3 +1,3 @@\n a\n\n-b\n+c\n")
	if err != nil || string(got) != "a\n\nc\n" {
		t.Errorf("got %q, %v", got, err)
	}
}
