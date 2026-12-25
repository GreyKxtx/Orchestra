// Package ledger reads and writes the text file.
package ledger

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// DateFormat is how dates are written.
const DateFormat = "2006-01-02"

// Line moves money into an account, or out of it when it is negative.
type Line struct {
	Account string
	Amount  Amount
}

// Entry is one purchase, payment or transfer.
type Entry struct {
	Date  time.Time
	Title string
	Lines []Line
}

// Sum adds up all lines; it is zero in a good entry.
func (e Entry) Sum() Amount {
	var sum Amount
	for _, l := range e.Lines {
		sum += l.Amount
	}
	return sum
}

// Check looks whether the entry can stand in a file.
func (e Entry) Check() error {
	if strings.TrimSpace(e.Title) == "" {
		return errors.New("the entry has no title")
	}
	if len(e.Lines) < 2 {
		return errors.New("an entry needs two lines or more")
	}
	for _, l := range e.Lines {
		if l.Account == "" || strings.ContainsAny(l.Account, " \t") {
			return fmt.Errorf("%q is not a name of an account", l.Account)
		}
	}
	if sum := e.Sum(); sum != 0 {
		return fmt.Errorf("the lines add up to %s, not to zero", sum)
	}
	return nil
}

// String writes the entry the way Parse reads it.
func (e Entry) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", e.Date.Format(DateFormat), e.Title)
	for _, l := range e.Lines {
		fmt.Fprintf(&b, "    %-28s %10s\n", l.Account, l.Amount)
	}
	return b.String()
}
