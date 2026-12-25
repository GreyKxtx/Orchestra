package ledger

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"time"
)

// Mistake is something wrong in the file.
type Mistake struct {
	Line int
	Text string
}

func (m Mistake) Error() string { return fmt.Sprintf("line %d: %s", m.Line, m.Text) }

type parser struct {
	entries  []Entry
	mistakes []Mistake
	entry    *Entry
	begins   int  // the line the entry begins at
	open     int  // index of the line without an amount, or -1
	broken   bool // the entry has a mistake already
}

// Parse reads a ledger. An entry with a mistake is left out, and reading goes
// on with the next one.
func Parse(r io.Reader) ([]Entry, []Mistake) {
	p := parser{open: -1}
	scan := bufio.NewScanner(r)
	n := 0
	for scan.Scan() {
		n++
		line := strings.TrimRight(scan.Text(), " \t\r")
		switch {
		case line == "":
			p.finish()
		case strings.HasPrefix(line, "#"):
		case line[0] == ' ' || line[0] == '\t':
			p.line(n, strings.TrimSpace(line))
		default:
			p.finish()
			p.head(n, line)
		}
	}
	p.finish()
	if err := scan.Err(); err != nil {
		p.wrong(n+1, err.Error())
	}
	return p.entries, p.mistakes
}

func (p *parser) wrong(line int, text string) {
	p.mistakes = append(p.mistakes, Mistake{line, text})
	p.broken = true
}

func (p *parser) head(n int, line string) {
	day, title, _ := strings.Cut(line, " ")
	p.entry, p.begins, p.open, p.broken = &Entry{Title: strings.TrimSpace(title)}, n, -1, false
	date, err := time.Parse(DateFormat, day)
	if err != nil {
		p.wrong(n, fmt.Sprintf("%q is not a date", day))
		return
	}
	p.entry.Date = date
}

func (p *parser) line(n int, line string) {
	if p.entry == nil {
		p.wrong(n, "this line belongs to no entry")
		return
	}
	account, rest, _ := strings.Cut(line, " ")
	if account, rest = strings.TrimSpace(account), strings.TrimSpace(rest); rest == "" {
		if p.open >= 0 {
			p.wrong(n, "only one line may have no amount")
			return
		}
		p.open = len(p.entry.Lines)
		p.entry.Lines = append(p.entry.Lines, Line{Account: account})
		return
	}
	amount, err := ParseAmount(rest)
	if err != nil {
		p.wrong(n, err.Error())
		return
	}
	p.entry.Lines = append(p.entry.Lines, Line{account, amount})
}

func (p *parser) finish() {
	if p.entry == nil {
		return
	}
	e := *p.entry
	p.entry = nil
	if p.broken {
		return
	}
	if p.open >= 0 {
		e.Lines[p.open].Amount = -e.Sum()
	}
	if err := e.Check(); err != nil {
		p.wrong(p.begins, err.Error())
		return
	}
	p.entries = append(p.entries, e)
}
