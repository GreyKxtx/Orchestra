package permission

import (
	"fmt"

	"github.com/orchestra/orchestra/internal/execpolicy"
)

// Access is how much a turn does by itself (session.message access). Empty is
// a turn started on the older flags, apply and allow_exec, which asks none of
// the questions below.
type Access string

const (
	// AccessAsk: edits wait for the person, every command is asked about and
	// runs in a copy of the project.
	AccessAsk Access = "ask"
	// AccessAuto: edits and commands happen at once; what deletes, installs,
	// uses the network or sends something outside is asked about.
	AccessAuto Access = "auto"
	// AccessFull: only sending something outside is asked about.
	AccessFull Access = "full"
)

// ParseAccess reads the level a client sent. A word it does not know is an
// error: guessing a level would be guessing a consent.
func ParseAccess(s string) (Access, error) {
	switch a := Access(s); a {
	case "", AccessAsk, AccessAuto, AccessFull:
		return a, nil
	}
	return "", fmt.Errorf("unknown access %q (want %s, %s or %s)", s, AccessAsk, AccessAuto, AccessFull)
}

// Stricter is the level of the two that does less by itself. An empty one is no
// level and gives way to the other.
func Stricter(a, b Access) Access {
	strictness := map[Access]int{AccessFull: 1, AccessAuto: 2, AccessAsk: 3}
	if strictness[b] > strictness[a] {
		return b
	}
	return a
}

// Acts reports whether edits and commands happen without waiting for the
// person.
func (a Access) Acts() bool { return a == AccessAuto || a == AccessFull }

// AsksAbout reports whether what carries risk r is put to the person, whom no
// permission rule, client mode or earlier yes answers for.
func (a Access) AsksAbout(r execpolicy.Risk) bool {
	switch a {
	case "":
		return false
	case AccessFull:
		return r >= execpolicy.RiskSend
	}
	return r >= execpolicy.RiskChange
}

// AsksWeb reports whether each web call is put to the person.
func (a Access) AsksWeb() bool { return a.AsksAbout(execpolicy.RiskChange) }
