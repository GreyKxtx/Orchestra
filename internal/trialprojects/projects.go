// Package trialprojects writes five small projects of different kinds, to try
// the checks of a project's state on: ordinary code with an ordinary history,
// not examples for a check. There is no list of what a check should find in
// them. Whoever writes checks does not write these, and they are not changed
// to suit a check.
//
// Only tests import this package.
package trialprojects

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Each folder of testdata is a project as it is now, and its file "history"
// tells how it came to be. The ending ".in" is taken off: a go.mod would keep
// a folder from being embedded, a .gitignore would hide files of this
// repository, and lists of libraries would be taken for its own.
//
//go:embed all:testdata
var stored embed.FS

// Write makes the projects in dir, each in a folder of its own with its git
// history, and gives the folders in the order of their names. The same is
// written every time, down to the names of the commits. A folder that is
// already there is an error, and nothing is written over.
func Write(dir string) ([]string, error) {
	folders, err := stored.ReadDir("testdata")
	if err != nil {
		return nil, err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	var roots []string
	for _, folder := range folders {
		root := filepath.Join(dir, folder.Name())
		if _, err := os.Lstat(root); !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%s is already there", root)
		}
		roots = append(roots, root)
	}
	for i, folder := range folders {
		stream, err := project(folder.Name())
		if err != nil {
			return nil, fmt.Errorf("project %s: %w", folder.Name(), err)
		}
		if err := writeOne(roots[i], stream); err != nil {
			return nil, fmt.Errorf("project %s: %w", folder.Name(), err)
		}
	}
	return roots, nil
}

// writeOne writes one project by its commits.
func writeOne(root string, stream []byte) error {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	for _, step := range []struct {
		args []string
		in   []byte
	}{
		{args: []string{"init", "--quiet", "--template=", "--initial-branch=main"}},
		// Waiting for the disk takes most of the time, and nothing would be lost.
		{args: []string{"-c", "core.fsync=none", "fast-import", "--quiet"}, in: stream},
		{args: []string{"reset", "--quiet", "--hard", "main"}},
	} {
		cmd := exec.CommandContext(ctx, "git", step.args...)
		cmd.Dir = root
		cmd.Stdin = bytes.NewReader(step.in)
		cmd.Env = cleanEnv()
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %q: %w: %s", step.args, err, out)
		}
	}
	return nil
}

// cleanEnv keeps the settings of the person's own git out, and with them the
// programs they name.
func cleanEnv() []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(strings.ToUpper(kv), "GIT_") })
	return append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "LC_ALL=C")
}

// commit is one entry of the file "history", the oldest first:
//
//	# 2025-02-03T10:12:00 backend | Keep parcels in a database
//	+ path            a new file
//	> from to         a file that got another name
//	~ path            a change in a file: the lines before and after it
//	<
//	old lines
//	=
//	new lines
//	>
//	@ v1.0.0          a tag
type commit struct {
	at      time.Time
	author  string
	subject string
	tag     string
	added   []string
	moved   [][2]string
	edits   []edit
}

type edit struct{ path, before, after string }

// grow gives the commits of a project and its files after each of them.
func grow(name string) ([]commit, []map[string]string, error) {
	files, history, err := load(name)
	if err != nil {
		return nil, nil, err
	}
	commits, err := parse(history)
	if err != nil {
		return nil, nil, err
	}
	// The files are kept as they are now, so the way goes back.
	states := make([]map[string]string, len(commits))
	for i := len(commits) - 1; i >= 0; i-- {
		states[i] = maps.Clone(files)
		if err := commits[i].undo(files); err != nil {
			return nil, nil, fmt.Errorf("commit %q: %w", commits[i].subject, err)
		}
	}
	if len(files) > 0 {
		return nil, nil, fmt.Errorf("in no commit: %q", slices.Sorted(maps.Keys(files)))
	}
	return commits, states, nil
}

// project gives a project as a stream for "git fast-import".
func project(name string) ([]byte, error) {
	commits, states, err := grow(name)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	data := func(s string) { fmt.Fprintf(&out, "data %d\n%s\n", len(s), s) }
	for i, c := range commits {
		fmt.Fprintf(&out, "commit refs/heads/main\ncommitter %s <%s@example.test> %d +0000\n", c.author, c.author, c.at.Unix())
		data(c.subject + "\n")
		out.WriteString("deleteall\n")
		for _, p := range slices.Sorted(maps.Keys(states[i])) {
			fmt.Fprintf(&out, "M 100644 inline %s\n", p)
			data(states[i][p])
		}
		if c.tag != "" {
			fmt.Fprintf(&out, "reset refs/tags/%s\nfrom refs/heads/main\n\n", c.tag)
		}
	}
	out.WriteString("done\n")
	return out.Bytes(), nil
}

func load(name string) (files map[string]string, history string, err error) {
	root := path.Join("testdata", name)
	files = map[string]string{}
	err = fs.WalkDir(stored, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := stored.ReadFile(p)
		// Git for Windows may have given the files its line ends.
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		if p = strings.TrimPrefix(p, root+"/"); p == "history" {
			history = text
		} else {
			files[strings.TrimSuffix(p, ".in")] = text
		}
		return err
	})
	return files, history, err
}

// undo takes the files back to what they were before the commit.
func (c commit) undo(files map[string]string) error {
	for _, e := range slices.Backward(c.edits) {
		text := files[e.path]
		if strings.Count(text, e.after) != 1 {
			return fmt.Errorf("%s: the new lines are there %d times: %.60q", e.path, strings.Count(text, e.after), e.after)
		}
		files[e.path] = strings.Replace(text, e.after, e.before, 1)
	}
	for _, m := range c.moved {
		text, ok := files[m[1]]
		if !ok {
			return fmt.Errorf("%s is not there", m[1])
		}
		delete(files, m[1])
		files[m[0]] = text
	}
	for _, p := range c.added {
		if _, ok := files[p]; !ok {
			return fmt.Errorf("%s is not there", p)
		}
		delete(files, p)
	}
	return nil
}

func parse(history string) ([]commit, error) {
	var commits []commit
	lines := strings.Split(history, "\n")
	for n := 0; n < len(lines); n++ {
		sign, rest, _ := strings.Cut(lines[n], " ")
		if sign == "" {
			continue
		}
		wrong := fmt.Errorf("history, line %d: %q", n+1, lines[n])
		if sign == "#" {
			head, subject, ok := strings.Cut(rest, " | ")
			when, author, named := strings.Cut(head, " ")
			at, err := time.Parse("2006-01-02T15:04:05", when)
			if !ok || !named || err != nil {
				return nil, wrong
			}
			commits = append(commits, commit{at: at, author: author, subject: subject})
			continue
		}
		if len(commits) == 0 {
			return nil, wrong
		}
		c := &commits[len(commits)-1]
		switch sign {
		case "+":
			c.added = append(c.added, rest)
		case "@":
			c.tag = rest
		case ">":
			from, to, _ := strings.Cut(rest, " ")
			c.moved = append(c.moved, [2]string{from, to})
		case "~":
			e := edit{path: rest}
			var part *string
			for n++; n < len(lines) && lines[n] != ">"; n++ {
				switch {
				case lines[n] == "<":
					part = &e.before
				case lines[n] == "=":
					part = &e.after
				case part == nil:
					return nil, wrong
				default:
					*part += lines[n] + "\n"
				}
			}
			// The last line may be only the beginning of one.
			e.before, e.after = strings.TrimSuffix(e.before, "\n"), strings.TrimSuffix(e.after, "\n")
			if e.after == "" {
				return nil, wrong
			}
			c.edits = append(c.edits, e)
		default:
			return nil, wrong
		}
	}
	return commits, nil
}
