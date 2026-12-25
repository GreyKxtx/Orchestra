package commands

import (
	"strings"

	"github.com/orchestra/orchestra/internal/projectdoc"
)

// Resolve is the whole list of a project: what Detect finds, with the rows of
// the project's document over it.
func Resolve(root string) ([]Command, error) {
	found, err := Detect(root)
	if err != nil {
		return nil, err
	}
	named, err := projectdoc.ResolveCommands(root)
	if err != nil {
		return nil, err
	}
	lines := map[string]string{}
	for _, c := range named {
		// What it took from the build files is found already, with what reads
		// its output. What serves or ships is not run, whoever names it.
		if c.Source == projectdoc.SourceDocument || !isCheck(c.Kind) {
			lines[string(c.Kind)] = strings.Join(c.Lines, "\n")
		}
	}
	return WithDoc(root, found, lines)
}

func isCheck(kind projectdoc.CommandKind) bool {
	return kind == projectdoc.CommandTest || kind == projectdoc.CommandCheck
}

// WithDoc puts the document's commands in the place of the found ones: its
// tests for the tests, its check for the build and vet. lines are by the
// row's name in either language or by its kind, one command a line. Only the
// exit code of such a command is read. The rows for work, a demo and
// production give nothing, and what they name is taken off the list wherever
// else it stands.
//
// A row whose commands may not run as a check still takes the place of the
// found ones: what it says is not what they do.
func WithDoc(root string, found []Command, lines map[string]string) ([]Command, error) {
	t, err := readTree(root)
	if err != nil {
		return nil, err
	}
	named := map[projectdoc.CommandKind][]string{}
	for name, text := range lines {
		kind := projectdoc.KindNamed(strings.TrimSpace(name))
		for line := range strings.SplitSeq(text, "\n") {
			if line = strings.TrimSpace(line); line == "" {
				continue
			}
			if isCheck(kind) {
				named[kind] = append(named[kind], line)
			} else if kind != "" {
				t.notRun = append(t.notRun, plainWords(line))
			}
		}
	}
	tests, checks := named[projectdoc.CommandTest], named[projectdoc.CommandCheck]

	list := []Command{}
	for _, line := range checks {
		list = append(list, Command{Kind: Build, Line: line, Source: sourceDoc})
	}
	for _, line := range tests {
		list = append(list, Command{Kind: Test, Line: line, Source: sourceDoc})
	}
	for _, c := range found {
		if len(tests) > 0 && c.Kind == Test || len(checks) > 0 && (c.Kind == Build || c.Kind == Vet) {
			continue
		}
		list = append(list, c)
	}
	runs := []Command{}
	for _, c := range list {
		if t.inspect(&c) {
			runs = append(runs, c)
		}
	}
	runs = inOrder(runs)
	return runs[:min(len(runs), maxCommands)], nil
}
