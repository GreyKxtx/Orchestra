package commands

import (
	"path"
	"slices"
	"strings"
)

// What the document names for work, a demo or production is off the list.

// call is one script, target or file a step calls.
type call struct {
	name  string
	extra bool // with words of its own
	ids   []string
}

// step is one command of a row, but for a cd.
type step struct {
	words, bare string // bare: without the variables and wrappers in front
	calls       []call
	// These words are such a check.
	wordsStay, bareStay bool
}

// never takes down a row. All it names is off the list, but for one thing: of
// several commands one may test or build before the others ship, and a script
// named as a check stays one there. So does a check of the table in known.go
// that leaves nothing behind, also when it is all the row has: it ships and
// serves nothing, whoever runs it and whenever, so taking it off would only
// lose a check.
func (t *tree) never(row []string) {
	lines := make([][]step, len(row))
	count := 0
	for i, line := range row {
		in := t.inspection(&Command{})
		in.collect = true
		in.line(place{dir: "."}, line)
		lines[i] = in.steps
		for _, s := range in.steps {
			count += max(1, len(s.calls)) // make test ship
		}
	}
	several := count > 1
	for i, line := range row {
		stays := false
		for j, s := range lines[i] {
			check := several && len(s.calls) == 1 && isCheckName(s.calls[0].name)
			stays = (check || s.wordsStay) && len(lines[i]) == 1
			if s.bareStay {
				t.rests[s.bare] = append(t.rests[s.bare], others(lines[i], j)...)
			}
			if !check {
				// go vet ./... before the others: whoever has it alone in
				// another row has the command of this one. A script that
				// begins with it ships nothing by that.
				program := programName(strings.Fields(s.bare + " x")[0])
				deep := !several || forms[program] == nil && askedForms[program] == nil && !sayers[program] && program != "source" && program != "."
				if !s.wordsStay {
					t.takeDown(s.words, deep)
				}
				if !s.bareStay {
					t.takeDown(s.bare, deep)
				}
			}
			for _, c := range s.calls {
				if !isCheckName(c.name) || !several && !c.extra {
					for _, id := range c.ids {
						t.notCalled[id] = true
					}
				}
			}
		}
		if !stays {
			// One command alone is a step, and was judged as that.
			parts, _ := split(line)
			t.takeDown(plainWords(line), len(parts) > 1)
		}
	}
}

// others are the commands of a line but for one, in one text.
func others(line []step, but int) []string {
	var rest []string
	for i, s := range line {
		if i != but {
			rest = append(rest, s.words)
		}
	}
	if len(rest) == 0 {
		return nil
	}
	return []string{strings.Join(rest, " && ")}
}

func (t *tree) takeDown(words string, deep bool) {
	if words != "" {
		t.notRun[words] = t.notRun[words] || deep
	}
}

// namedOff reports a command that stands in such a row as it is.
func (t *tree) namedOff(c *Command) bool {
	_, is := t.notRun[c.asWords()]
	return is
}

// restsOf is what else stands in the rows' lines beside the checks of a
// command that stay.
func (t *tree) restsOf(c Command) []string {
	line := c.Line
	if line == "" {
		line = c.Text()
	}
	var rests []string
	parts, _ := split(line)
	for _, p := range parts {
		rests = append(rests, t.rests[joined(p.words)]...)
	}
	return rests
}

// asWords is the command as a line of the document is compared with it.
func (c *Command) asWords() string {
	if c.Line != "" {
		return plainWords(c.Line)
	}
	return plainWords(c.Text())
}

// off reports a script or a target of such a row. Where the row itself is read,
// it takes it down.
func (in *inspection) off(name string, extra bool, ids ...string) bool {
	if in.collect {
		in.calls = append(in.calls, call{name, extra, ids})
		return false
	}
	return slices.ContainsFunc(ids, func(id string) bool { return in.t.notCalled[id] })
}

// offFile is off for a file that is run: ./ship.sh, sh ship.sh. Its first word
// may be a command of its own: manage.py runserver is not manage.py test, but
// without such a word it is whatever the row has of it.
func (in *inspection) offFile(at place, program string, args []string) bool {
	name, words := program, withoutFlags(args)
	extra := len(args) > 0
	switch runner := programName(program); {
	case runner == "source" || runner == ".":
		return false // it reads variables
	case interpreters[runner]:
		if len(words) == 0 || slices.Contains(args, "-c") || !shells[runner] && slices.Contains(args, "-e") || slices.Contains(args, "-m") {
			return false
		}
		name, words, extra = words[0], words[1:], len(args) > 1
	case !strings.ContainsAny(program, `/\`):
		return false
	}
	rel, ok := in.t.rel(at.dir, strings.ReplaceAll(name, `\`, "/"))
	if ok && ofPackages(rel) {
		return false
	}
	id := "file\x00" + rel
	ids := []string{id}
	switch {
	case len(words) > 0 && in.collect:
		ids = []string{id + "\x00" + words[0], id + "\x00"}
	case len(words) > 0:
		ids = append(ids, id+"\x00"+words[0])
	case !in.collect:
		ids = append(ids, id+"\x00")
	}
	if in.off(path.Base(rel), extra, ids...) {
		in.refuse(NotACheck, name)
		return true
	}
	return false
}
