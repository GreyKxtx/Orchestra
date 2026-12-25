package dbschema

import (
	"iter"
	"slices"
	"strings"
)

// maxWork bounds what reading one schema may cost, in time and in memory. A
// step is a name compared, a place passed, or a letter copied into a name that
// is kept; a schema of a thousand tables takes a twentieth of it. Several lists
// here are gone through once per statement, and a file made to be slow could
// otherwise hold the reader, which nothing can cancel.
//
// So a loop over a list that grows with the file goes by steps, which ends it
// when the bound is reached. Only a search through one list ends by itself: it
// counts the list and gives a true answer, and the loop around it stops.
const maxWork = 50_000_000

// handCost is a place in hand, in letters: a view can name one field of a
// thousand tables a thousand times.
const handCost = 100

// spend counts steps and reports whether there are any left.
func (s *schemaState) spend(steps int) bool {
	s.work += steps
	return !s.tired()
}

// tired reports whether the bound is reached. What is left is not read, and
// the schema says so.
func (s *schemaState) tired() bool {
	if s.work < maxWork {
		return false
	}
	s.partial(WhyTooLarge)
	return true
}

// steps goes through the numbers below n, each a step, until none are left.
func (s *schemaState) steps(n int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := range n {
			if !s.spend(1) || !yield(i) {
				return
			}
		}
	}
}

// giveUp says of every table that it may be half read: the statement at which
// the bound was reached did not come to its end.
func (s *schemaState) giveUp() {
	if s.gaveUp {
		return
	}
	s.gaveUp = true
	for i := range s.tables {
		s.tables[i].partial(WhyTooLarge)
	}
}

// same is sameName, with what a long or a quoted name costs more.
func (s *schemaState) same(a, b string) bool {
	if s.dialect == Postgres && (strings.IndexByte(a, '"') >= 0 || strings.IndexByte(b, '"') >= 0) {
		s.work += 2 + (len(a)+len(b))/8
	} else {
		s.work += min(len(a), len(b)) / 32
	}
	return sameName(s.dialect, a, b)
}

// holds reports whether a list of fields has this one; both are written as the
// table writes it.
func (s *schemaState) holds(list []string, name string) bool {
	s.spend(1 + len(list))
	return slices.Contains(list, name)
}

// equal compares two lists of fields.
func (s *schemaState) equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	s.spend(1 + len(a))
	return slices.Equal(a, b)
}

// fold is the name in the form in which equal names are equal.
func (s *schemaState) fold(name string) string {
	s.spend(3 + len(name)/8) // it is copied, as a rule
	if s.dialect == Postgres {
		return foldPostgres(name)
	}
	return strings.ToLower(unquote(name))
}
