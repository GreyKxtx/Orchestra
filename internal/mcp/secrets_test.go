package mcp

import (
	"strings"
	"testing"
)

// A value that is no text leaves nothing to look for, or less than a word: it
// must not be found in everything a server says.
func TestSecrets_AValueThatIsNoTextHidesNothingElse(t *testing.T) {
	const said = "cannot open the file"
	for name, value := range map[string]string{
		"no text at all":     "\xff\xfe\xfd\xfc\xfb\xfa\xf9",
		"percent-encoded":    "%ff%fe%fd%fc%fb%fa%f9",
		"a letter among it":  "\xff\xfe\xfdc\xfc\xfb\xfa",
		"a password":         "db://u:\xff\xfe@host",
		"replacement marks":  strings.Repeat("\ufffd", 7),
		"a line of a key":    "\xff\xfe\xfd\xfc\xfb\xfa\n\xff\xfe\xfd\xfc\xfb\xfa",
		"a field in a query": "x?token=\xff\xfe\xfd\xfc\xfb\xfa\xf9",
	} {
		s := &secrets{}
		s.add(value)
		if got := s.hide(said); got != said {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// What is left of such a value is hidden, whatever the server made of the
// bytes: it may print them as they are or as replacement marks.
func TestSecrets_AValueWithBytesThatAreNoTextIsStillHidden(t *testing.T) {
	s := &secrets{}
	s.add("made\xffup\xfe\xfdkey")
	for _, said := range []string{"made\xffup\xfe\xfdkey", "made\ufffdup\ufffd\ufffdkey", "made\ufffdup\ufffdkey", "madeupkey"} {
		if got := s.hide("bad key " + said + "!"); got != "bad key ***!" {
			t.Errorf("%q: %q", said, got)
		}
	}
}
