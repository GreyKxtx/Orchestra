package checks

import (
	"slices"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// fault is a hit whose place another check may have.
type fault struct {
	rules.Hit
	// at is where in the file the call or the literal at fault begins, and
	// whatever else the fault is one of: a setting is one of the literals it
	// stands in.
	at []int
}

type placeOwner struct {
	sub    string
	faults func(*codeFile) []fault
}

// placeOwners are the checks that may find the same fault in a place, the one
// that gets it first: two checks never tell of the same fault, one that one
// repair ends. Two faults of one call with a repair each are two findings, so
// security.tainted_path is not here: a body stays open whoever writes the
// address. Where the first does not look — it is off, needs all files and has
// one, or does not read the language — the place is the next one's. Whoever
// adds a check that finds the same fault as one of these adds it here, one of
// security.* before all of errors.*.
var placeOwners = []placeOwner{
	{"security.weak_protection", weakFaults},
	{"errors.swallowed", swallowedFaults},
	{"errors.unclosed", unclosedFaults},
	{"errors.no_timeout", timeoutFaults},
}

// codeFile is a file while checks go through it. What one of them found out
// another need not again.
type codeFile struct {
	f  *rules.File
	g  *goCode // nil for a script, and for a Go file that cannot be parsed
	ok bool
	// taken are the places the checks before one have and which of them, by its
	// name.
	taken map[string]map[place]string
}

type place struct{ line, at int }

func codeFileOf(f *rules.File) *codeFile {
	c := &codeFile{f: f, ok: !f.Test, taken: map[string]map[place]string{}}
	if c.ok && f.Language == "go" {
		c.g, c.ok = goCodeOf(f)
	}
	return c
}

// free are the faults of a check whose places no check before it has. Two
// faults have one place when they begin at the same thing on the same line:
// two calls on a line are two places.
func (c *codeFile) free(sub string, faults []fault) []fault {
	if len(faults) == 0 {
		return nil
	}
	taken := c.taken[sub]
	if taken == nil {
		taken = map[place]string{}
		c.taken[sub] = taken
		for _, o := range placeOwners {
			if o.sub == sub {
				break
			}
			if !c.f.Runs(o.sub) {
				continue // nobody would find it
			}
			for _, t := range o.faults(c) {
				for _, at := range t.at {
					if at := (place{t.Line, at}); taken[at] == "" {
						taken[at] = o.sub
					}
				}
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(faults), func(t fault) bool {
		for _, at := range t.at {
			if owner := taken[place{t.Line, at}]; owner != "" {
				c.f.LeavesTo(owner)
				return true
			}
		}
		return false
	})
}

// placeHits is the File of a check among placeOwners.
func placeHits(sub string) func(*rules.File) []rules.Hit {
	return func(f *rules.File) []rules.Hit {
		c := codeFileOf(f)
		if !c.ok {
			return nil
		}
		for _, o := range placeOwners {
			if o.sub == sub {
				return hitsOf(c.free(sub, o.faults(c)))
			}
		}
		return nil
	}
}

func hitsOf(faults []fault) []rules.Hit {
	var hits []rules.Hit
	for _, t := range faults {
		hits = append(hits, t.Hit)
	}
	return hits
}
