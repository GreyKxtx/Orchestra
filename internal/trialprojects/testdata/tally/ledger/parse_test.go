package ledger

import (
	"os"
	"strings"
	"testing"
)

func TestParseSample(t *testing.T) {
	f, err := os.Open("testdata/sample.ledger")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	entries, mistakes := Parse(f)
	if len(mistakes) > 0 || len(entries) != 5 {
		t.Fatalf("%d entries, %v", len(entries), mistakes)
	}
	market := entries[2]
	if market.Title != "Market" || market.Lines[1].Amount != -3415 {
		t.Errorf("%+v", market)
	}
}

func TestParseGivesBackWhatWasWritten(t *testing.T) {
	text := "2024-03-02 Market\n    expenses:food                     34.15\n    assets:cash                      -34.15\n"
	entries, mistakes := Parse(strings.NewReader(text))
	if len(mistakes) > 0 || len(entries) != 1 || entries[0].String() != text {
		t.Errorf("%v\n%v", mistakes, entries)
	}
}

func TestParseWindowsLineEnds(t *testing.T) {
	entries, mistakes := Parse(strings.NewReader("2024-03-02 Market\r\n  a  1\r\n  b\r\n\r\n2024-03-03 Bus\r\n  a  2\r\n  b\r\n"))
	if len(mistakes) > 0 || len(entries) != 2 {
		t.Errorf("%v, %v", entries, mistakes)
	}
}

func TestParseMistakes(t *testing.T) {
	for text, want := range map[string]string{
		"yesterday Market\n  a 1\n  b\n":           `line 1: "yesterday" is not a date`,
		"  a 1\n":                                  "line 1: this line belongs to no entry",
		"2024-03-02 X\n  a 1\n  b\n  c\n":          "line 4: only one line may have no amount",
		"2024-03-02 X\n  a 1\n  b 2\n":             "line 1: the lines add up to 3.00, not to zero",
		"2024-03-02 X\n  a 1\n":                    "line 1: an entry needs two lines or more",
		"2024-03-02 X\n  a one\n  b\n":             `line 2: "one" is not an amount`,
		"2024-03-02\n  a 1\n  b\n":                 "line 1: the entry has no title",
		"# a note\n2024-03-02 X\n  a 1\n  b 1.-\n": `line 4: "1.-" is not an amount`,
	} {
		entries, mistakes := Parse(strings.NewReader(text))
		if len(entries) != 0 || len(mistakes) != 1 || mistakes[0].Error() != want {
			t.Errorf("%q: %v, %v; want %s", text, entries, mistakes, want)
		}
	}
}
