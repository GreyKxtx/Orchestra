package githistory

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// logFormat is how git writes a commit for Parse: the word "commit", its hash,
// its parents, the second it was committed and its first line, each ended by a
// NUL. With -z the changed files follow, ended by NULs too, and a line end
// before the first of them.
const logFormat = "commit%x00%H%x00%P%x00%ct%x00%s"

// What is kept of a history, however long it is.
const (
	mostBytes = 64 << 20
	mostNames = 1_000_000
	mostToken = 64 << 10
)

// Parse reads what this writes:
//
//	git log --no-merges -z --name-status -M \
//	  --format='commit%x00%H%x00%P%x00%ct%x00%s'
//
// Head is then the first commit. A history past a bound of size ends before
// the commit that went over it, and Cut says so.
func Parse(r io.Reader) (*History, error) {
	h, err := newParser(r).parse()
	if err != nil {
		return nil, err
	}
	return h, nil
}

type parser struct {
	r       *bufio.Reader
	shallow bool // a commit without parents may be one whose parents are missing
	bytes   int  // still allowed
	names   int
	// now is the name a file has today by the one it had where the reading
	// is: git gives the newest commit first.
	now  map[string]string
	same map[string]string // one string for each name, however often it comes
}

func newParser(r io.Reader) *parser {
	return &parser{
		r: bufio.NewReaderSize(r, 64<<10), bytes: mostBytes, names: mostNames,
		now: map[string]string{}, same: map[string]string{},
	}
}

var errMalformed = errors.New("this is not the output of git log that is asked for")

// parse gives what it read before an error as well.
func (p *parser) parse() (*History, error) {
	h := &History{}
	word, err := p.token()
	for err == nil {
		if word != "commit" {
			err = errMalformed
			break
		}
		var c Commit
		var orphan bool
		c, orphan, word, err = p.commit()
		if err != nil && err != io.EOF {
			break
		}
		if h.Head == "" {
			h.Head = c.Hash
		}
		// With its parents missing git shows every file of it as added.
		if !orphan || !p.shallow {
			h.Commits = append(h.Commits, c)
		}
	}
	switch err {
	case io.EOF:
		return h, nil
	case errTooMuch:
		h.cut("the history is too large to read whole")
		return h, nil
	}
	return h, fmt.Errorf("history after %d commits: %w", len(h.Commits), err)
}

// commit reads one after its first word, and the word after it.
func (p *parser) commit() (c Commit, orphan bool, next string, err error) {
	var head [4]string // hash, parents, second, first line
	for i := range head {
		if head[i], err = p.token(); err != nil {
			return c, false, "", whole(err)
		}
	}
	second, err := strconv.ParseInt(head[2], 10, 64)
	if err != nil || !isHash(head[0]) {
		return c, false, "", errMalformed
	}
	c = Commit{Hash: head[0], At: time.Unix(second, 0).UTC(), Fix: isFix(head[3])}
	orphan = head[1] == ""

	renamed := map[string]string{}
	var began []string // names whose file is not there before this commit
	for first := true; ; first = false {
		next, err = p.token()
		if first {
			next = strings.TrimPrefix(next, "\n")
		}
		if err != nil || next == "commit" {
			break
		}
		if !isStatus(next) {
			return c, false, "", errMalformed
		}
		var name string
		if name, err = p.name(); err != nil {
			return c, false, "", whole(err)
		}
		if next[0] == 'R' || next[0] == 'C' {
			before := name
			if name, err = p.name(); err != nil {
				return c, false, "", whole(err)
			}
			if next[0] == 'R' {
				renamed[before] = p.today(name)
			}
		}
		if p.names--; p.names < 0 {
			return c, false, "", errTooMuch
		}
		if next[0] != 'M' && next[0] != 'D' && next[0] != 'T' {
			began = append(began, name)
		}
		c.Files = append(c.Files, p.today(name))
	}
	if err != nil && err != io.EOF {
		return c, false, "", err
	}
	// All at once: two files may have changed places. A name that begins here
	// was another file's before, if anybody's.
	for _, name := range began {
		delete(p.now, name)
	}
	for before, today := range renamed {
		p.now[before] = today
	}
	slices.Sort(c.Files)
	c.Files = slices.Clip(slices.Compact(c.Files))
	return c, orphan, next, err
}

func (p *parser) today(name string) string {
	if now, ok := p.now[name]; ok {
		return now
	}
	return name
}

func (p *parser) name() (string, error) {
	name, err := p.token()
	if err == nil && (name == "" || len(name) == mostToken) {
		return "", errMalformed
	}
	if one, ok := p.same[name]; ok {
		return one, err
	}
	if err == nil {
		p.same[name] = name
	}
	return name, err
}

// token is the text up to the next NUL, cut at mostToken; io.EOF only when
// there is none.
func (p *parser) token() (string, error) {
	var kept []byte
	for {
		part, err := p.r.ReadSlice(0)
		if p.bytes -= len(part); p.bytes < 0 {
			return "", errTooMuch
		}
		if err == nil {
			part = part[:len(part)-1]
		}
		if room := mostToken - len(kept); len(part) > room {
			part = part[:room]
		}
		kept = append(kept, part...)
		switch {
		case err == nil:
			return string(kept), nil
		case err == bufio.ErrBufferFull:
		case err == io.EOF && len(kept) > 0:
			return "", io.ErrUnexpectedEOF
		default:
			return "", err
		}
	}
}

// whole is the error of a token that had to be there.
func whole(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

func isStatus(s string) bool {
	return s != "" && strings.ContainsRune("ACDMRTUXB", rune(s[0])) && strings.Trim(s[1:], "0123456789") == ""
}

var fixesNumber = regexp.MustCompile(`(?i)\bfixes #[0-9]`)

// isFix reports a first line that begins with a word for repairing, or names
// the issue it fixes. "Fixtures" and "fixup" are other words.
func isFix(line string) bool {
	word := line
	if end := strings.IndexFunc(line, func(r rune) bool { return !unicode.IsLetter(r) }); end >= 0 {
		word = line[:end]
	}
	if len(word) < 64 {
		word = strings.ToLower(word)
		if strings.HasPrefix(word, "исправ") || strings.HasPrefix(word, "почин") {
			return true
		}
		word = strings.TrimPrefix(strings.TrimPrefix(word, "bug"), "hot")
		if slices.Contains([]string{"fix", "fixes", "fixed", "fixing"}, word) {
			return true
		}
	}
	return fixesNumber.MatchString(line)
}
