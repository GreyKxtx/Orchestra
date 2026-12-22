package resolver

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// Edits of random files, the same ones every run. Whatever the file: a block
// that is in it once is replaced and nothing else changes, one that is there
// twice is refused, and a CRLF file comes out as the CRLF copy of the LF
// result, also when the search has a slip in it.
func TestApplySearchReplace_RandomFiles(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	words := []string{"a", "b", "}", "{", "", "", "return x", "if a {", "foo(b)", "foo(c)", "\tbar", "    baz", "// note", "x := 1", "é ü", `"\n"`, `a\tb`}
	lines := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = strings.Repeat([]string{" ", "\t"}[r.Intn(2)], r.Intn(3)*2) + words[r.Intn(len(words))]
			if r.Intn(3) > 0 {
				out[i] += fmt.Sprintf(" w%d", r.Intn(40))
			}
		}
		return out
	}
	slip := func(block []string) []string {
		out := append([]string{}, block...)
		k := r.Intn(len(out))
		switch r.Intn(4) {
		case 0:
			out[k] += "  "
		case 1:
			out[k] = strings.TrimLeft(out[k], " \t")
		case 2:
			for i := range out {
				out[i] = "  " + out[i]
			}
		case 3:
			out[k] += "q"
		}
		return out
	}
	for n := 0; n < 20_000 && !t.Failed(); n++ {
		body := append(lines(1+r.Intn(12)), "last")
		file := strings.Join(body, "\n") + "\n"
		i := r.Intn(len(body))
		j := i + 1 + r.Intn(len(body)-i)
		search := strings.Join(body[i:j], "\n") + "\n"
		replace := ""
		if k := r.Intn(4); k > 0 {
			replace = strings.Join(lines(k), "\n") + "\n"
		}
		if strings.TrimSpace(search) == "" {
			continue
		}
		start := len(strings.Join(body[:i], "\n"))
		if i > 0 {
			start++
		}

		got, err := ApplySearchReplace([]byte(file), search, replace)
		if len(findAllMatchLines(file, search, 2)) > 1 {
			if err == nil {
				t.Errorf("two places, and no refusal\nfile %q\nsearch %q", file, search)
			}
		} else if want := file[:start] + replace + file[start+len(search):]; err != nil || string(got) != want {
			t.Errorf("file %q\nsearch %q\nreplace %q\n got %q, %v\nwant %q", file, search, replace, got, err, want)
		}

		for _, search := range []string{search, strings.Join(slip(body[i:j]), "\n") + "\n"} {
			lf, err := ApplySearchReplace([]byte(file), search, replace)
			crlf, errCRLF := ApplySearchReplace([]byte(toCRLF(file)), search, replace)
			if (err == nil) != (errCRLF == nil) || err == nil && string(crlf) != toCRLF(string(lf)) {
				t.Errorf("file %q\nsearch %q\nreplace %q\n  LF %q, %v\nCRLF %q, %v", file, search, replace, lf, err, crlf, errCRLF)
			}
		}
	}
}
