package commands

import (
	"context"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectdoc"
)

// Resolve is the whole list of a project: what Detect finds, with the rows of
// the project's document over it.
func Resolve(ctx context.Context, root string) (List, error) {
	t, err := readTree(ctx, root)
	if err != nil {
		return List{}, err
	}
	named, err := projectdoc.ResolveCommands(root)
	if err != nil {
		return List{}, err
	}
	lines := map[string]string{}
	for _, c := range named {
		// What it took from the build files is found already, with what reads
		// its output. What serves or ships is not run, whoever names it.
		if c.Source == projectdoc.SourceDocument || !isCheck(c.Kind) {
			lines[string(c.Kind)] = strings.Join(c.Lines, "\n")
		}
	}
	return t.withDoc(t.detect(), lines)
}

func isCheck(kind projectdoc.CommandKind) bool {
	return kind == projectdoc.CommandTest || kind == projectdoc.CommandCheck
}

// WithDoc puts the document's commands in the place of the found ones: its
// tests for the tests, its check for the build and vet. lines are by the
// row's name in either language or by its kind, one command a line. Only the
// exit code of such a command is read. The cover run keeps the options of the
// document's tests. The rows for work, a demo and production give nothing, and
// what they name is taken off the list wherever else it stands. A check of the
// table in known.go that leaves nothing behind stays, and LeftOut names the
// rest of its line.
//
// A row that is written takes the place of the found ones also when it names
// no command, or one that may not run as a check: that is said in LeftOut, and
// no command of a build file is run for it.
func WithDoc(ctx context.Context, root string, found List, lines map[string]string) (List, error) {
	t, err := readTree(ctx, root)
	if err != nil {
		return List{}, err
	}
	// found tells of the folders already.
	t.leftOut = nil
	return t.withDoc(found, lines)
}

func (t *tree) withDoc(found List, lines map[string]string) (List, error) {
	named := map[projectdoc.CommandKind][]string{}
	written := map[projectdoc.CommandKind]bool{}
	for name, text := range lines {
		kind := projectdoc.KindNamed(strings.TrimSpace(name))
		written[kind] = true
		for line := range strings.SplitSeq(text, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				named[kind] = append(named[kind], line)
			}
		}
	}
	for _, kind := range projectdoc.CommandKinds {
		if !isCheck(kind) {
			t.never(named[kind])
		}
	}

	replaced := func(kind Kind) bool {
		return kind == Test && written[projectdoc.CommandTest] || (kind == Build || kind == Vet) && written[projectdoc.CommandCheck]
	}
	var out List
	for _, l := range found.LeftOut {
		if !replaced(l.Kind) {
			out.LeftOut = append(out.LeftOut, l)
		}
	}
	var list []Command
	for kind, doc := range map[Kind]projectdoc.CommandKind{Build: projectdoc.CommandCheck, Test: projectdoc.CommandTest} {
		for _, line := range named[doc] {
			list = append(list, Command{Kind: kind, Line: line, Source: sourceDoc})
		}
		if written[doc] && len(named[doc]) == 0 {
			out.LeftOut = append(out.LeftOut, LeftOut{Kind: kind, Note: Note{Reason: NoCommand}})
		}
	}
	flags, why := coverFlags(named[projectdoc.CommandTest])
	if written[projectdoc.CommandTest] && len(named[projectdoc.CommandTest]) == 0 {
		// Whoever says "none" of the tests does not want them run for their
		// share either.
		why = Note{Reason: NoCommand}
	}
	for _, c := range found.Commands {
		if replaced(c.Kind) {
			continue
		}
		if c.Kind == Cover && c.Source == sourceDetected {
			if why.Reason != "" {
				out.LeftOut = append(out.LeftOut, c.leftOut(why))
				continue
			}
			if len(c.Args) > 0 { // go test <flags> ...
				c.Args = slices.Insert(slices.Clone(c.Args), 1, flags...)
			}
		}
		list = append(list, c)
	}
	for _, c := range list {
		if why, ok := t.inspect(&c); ok {
			out.Commands = append(out.Commands, c)
			for _, rest := range t.rests[c.asWords()] {
				l := LeftOut{Text: shown(rest), Note: Note{Reason: NotACheck}}
				if !slices.Contains(out.LeftOut, l) {
					out.LeftOut = append(out.LeftOut, l)
				}
			}
		} else {
			out.LeftOut = append(out.LeftOut, c.leftOut(why))
		}
	}
	slices.SortStableFunc(out.LeftOut, func(a, b LeftOut) int { return slices.Index(kinds, a.Kind) - slices.Index(kinds, b.Kind) })
	return out.inOrder(), t.ctx.Err()
}

// coverFlags are the options of the first go test among the document's tests.
// A row that runs it in a way not read here gives a reason: the cover run
// would leave out what a person asked for.
func coverFlags(tests []string) ([]string, Note) {
	for _, line := range tests {
		parts, odd := split(line)
		for _, p := range parts {
			words := make([]string, len(p.words))
			for i, w := range p.words {
				words[i] = w.text
			}
			at := slices.Index(words, "go")
			if at < 0 || at+1 >= len(words) || words[at+1] != "test" {
				continue
			}
			flags, ok := goTestFlags(words[at+2:])
			if at > 0 || odd != "" || !ok {
				return nil, Note{NotClear, shown(line)}
			}
			return flags, Note{}
		}
	}
	return nil, Note{}
}
