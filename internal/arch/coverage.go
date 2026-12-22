package arch

// enoughLinked is the share of a language's own imports that must be linked
// for "no circles" to mean anything.
const enoughLinked = 0.9

// Links counts a language's imports by what became of them.
type Links struct {
	Linked     int `json:"linked"`     // points at a unit of the project
	External   int `json:"external"`   // somebody else's library
	Unresolved int `json:"unresolved"` // meant for the project, not found in it
}

// Share is the part of the project's own imports that is linked.
func (l Links) Share() float64 {
	if l.Linked+l.Unresolved == 0 {
		return 1
	}
	return float64(l.Linked) / float64(l.Linked+l.Unresolved)
}

// Coverage is how much of the project the graph sees, by language.
type Coverage map[string]Links

// Enough reports whether the language can be judged. When it cannot, the
// report says so and never "no problems".
func (c Coverage) Enough(language string) bool { return c[language].Share() >= enoughLinked }
