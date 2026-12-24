// Package execpolicy decides whether a command line the model wants to run is
// covered by the user's exec allowlist, and which environment it runs with.
//
// A command whose text needs a shell runs as `sh -c <line>`, so the allowlist
// has to judge every command the line starts, not the line as one string. It
// used to take filepath.Base of the whole line — the text after its last "/"
// — which let any chain ending in ".../go" pass an allowlist of ["go"], and
// refused the ordinary "go test ./..." whose last segment is "...".
package execpolicy

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/internal/execshell"
)

// CommandAllowed reports whether every command that command (with args, when
// it runs without a shell) would start is on allow and none is on deny. An
// empty allow list allows nothing. reason says why a line was refused.
func CommandAllowed(command string, args []string, allow, deny []string) (ok bool, reason string) {
	return commandAllowedFor(command, args, allow, deny, lexesAsCmd(execshell.Default()))
}

// lexesAsCmd: the line is read the way cmd.exe reads it. Only cmd.exe —
// Git Bash on Windows runs bash, where '^' escapes nothing and ';' splits.
func lexesAsCmd(s execshell.Shell) bool {
	return s.Kind == execshell.KindCmd
}

// commandAllowedFor is CommandAllowed for the shell of the given platform.
func commandAllowedFor(command string, args []string, allow, deny []string, windows bool) (ok bool, reason string) {
	command = strings.TrimSpace(command)
	if command == "" {
		return false, "empty command"
	}
	if len(allow) == 0 {
		return false, "no exec.allow list"
	}
	var names []string
	if !NeedsShell(command) {
		names = []string{command}
	} else {
		if len(args) > 0 {
			return false, "a shell line cannot take args"
		}
		cmds, err := commandsFor(command, windows)
		if err != nil {
			return false, err.Error()
		}
		for _, c := range cmds {
			names = append(names, c[0])
		}
	}
	if len(names) == 0 {
		return false, "no command"
	}
	for _, n := range names {
		if strings.ContainsAny(n, `/\`) {
			// A path names a particular file, not the program the allowlist
			// means: "./go" or "tools/go" is whatever the repository put there.
			return false, fmt.Sprintf("%q is a path; the allowlist names programs found on PATH", n)
		}
		base := strings.TrimSuffix(strings.ToLower(n), ".exe")
		if listed(deny, base) {
			return false, fmt.Sprintf("%q is on exec.deny", n)
		}
		if !listed(allow, base) {
			return false, fmt.Sprintf("%q is not on exec.allow", n)
		}
	}
	return true, ""
}

func listed(list []string, base string) bool {
	for _, e := range list {
		e = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(e)), ".exe")
		if e != "" && filepath.Base(e) == base {
			return true
		}
	}
	return false
}

// NeedsShell mirrors the exec tool's dispatch (exec.MaybeShellExec): a
// command containing any of these characters runs through the shell
// (internal/execshell: sh, Git Bash, or cmd.exe).
func NeedsShell(command string) bool {
	return strings.ContainsAny(command, " \t|&;<>()*?`$\"'")
}

// dangerousAssignments may not prefix an allowlisted command: each changes
// which program runs or what the shell executes on its own.
var dangerousAssignments = map[string]bool{
	"PATH": true, "IFS": true, "ENV": true, "BASH_ENV": true, "SHELLOPTS": true,
	"BASHOPTS": true, "PS4": true, "PROMPT_COMMAND": true, "CDPATH": true,
	"GIT_SSH": true, "GIT_SSH_COMMAND": true, "GIT_EXEC_PATH": true, "GIT_PAGER": true,
	"PAGER": true, "EDITOR": true, "VISUAL": true,
}

func dangerousAssignment(name string) bool {
	u := strings.ToUpper(name)
	return dangerousAssignments[u] || strings.HasPrefix(u, "LD_") || strings.HasPrefix(u, "DYLD_") ||
		strings.HasPrefix(u, "GIT_CONFIG")
}

// commandsFor splits a shell line into the simple commands it runs, each as
// its words with leading VAR=value assignments removed. It refuses — with an
// error naming the construct — what it cannot see through: command and
// process substitution, subshells and groups, here-documents, a command word
// that is not literal, a dangerous assignment, output redirection to a file
// (only /dev/null and descriptor duplication are allowed), and what follows a
// '$' other than a plain name (see checkDollar).
func commandsFor(line string, windows bool) ([][]string, error) {
	return splitLine(line, windows, lineRules{
		redirect: checkRedirect,
		command:  func(words []string) ([]string, error) { return literalCommand(words, windows) },
	})
}

// lineRules is what a caller of splitLine makes of the parts whose meaning
// depends on the question asked. An error from either ends the split.
type lineRules struct {
	// redirect sees every redirection with its target word.
	redirect func(op, target string) error
	// command turns the words of one simple command into what is kept of it;
	// nothing kept drops the command.
	command func(words []string) ([]string, error)
}

// literalCommand drops leading assignments; the first remaining word runs.
// cmd.exe has none: to it "curl=x" is curl with an argument.
func literalCommand(words []string, windows bool) ([]string, error) {
	i := 0
	for ; i < len(words) && !windows; i++ {
		name, _, ok := strings.Cut(words[i], "=")
		if !ok || !isName(name) {
			break
		}
		if dangerousAssignment(name) {
			return nil, fmt.Errorf("assigning %s changes what runs", name)
		}
	}
	if i == len(words) {
		return nil, nil
	}
	cmd := words[i:]
	notLiteral := "$*?[]{}~"
	if windows {
		notLiteral += "%!"
	}
	if strings.ContainsAny(cmd[0], notLiteral) {
		return nil, fmt.Errorf("command %q is not a literal name", cmd[0])
	}
	return cmd, nil
}

// splitLine splits a shell line into simple commands and refuses the
// constructs it cannot follow.
//
// It lexes line the way the shell that will run it does: sh on Unix,
// cmd.exe on Windows, where '^' escapes, a backslash and a single quote are
// ordinary characters — a backslash inside double quotes too — '#' starts no
// comment, NAME=value is no assignment, and %VAR% / !VAR! expand.
func splitLine(line string, windows bool, rules lineRules) ([][]string, error) {
	var (
		cmds    [][]string
		words   []string
		cur     strings.Builder
		inWord  bool
		quoted  bool // the current word had quotes: never an fd number or "#"
		pending string
		ampTo   bool // the current command has a "&>"
	)
	endWord := func() error {
		if !inWord {
			return nil
		}
		w := cur.String()
		cur.Reset()
		inWord, quoted = false, false
		if pending != "" {
			op := pending
			pending = ""
			return rules.redirect(op, w)
		}
		if ampTo {
			// bash redirects and goes on with the command; dash, which is sh on
			// Debian, ended it at the '&' and starts another one here.
			return fmt.Errorf("words after &>, which sh and bash read differently")
		}
		words = append(words, w)
		return nil
	}
	endCommand := func() error {
		if err := endWord(); err != nil {
			return err
		}
		if pending != "" {
			return fmt.Errorf("redirection %q has no target", pending)
		}
		ampTo = false
		cmd, err := rules.command(words)
		if err != nil {
			return err
		}
		if len(cmd) > 0 {
			cmds = append(cmds, cmd)
		}
		words = nil
		return nil
	}

	rs := []rune(line)
	if windows && strings.Count(line, "%") > 1 {
		// cmd.exe expands %NAME% before it looks for '&', and a substring of
		// %CMDCMDLINE% can be any character of the line itself.
		return nil, fmt.Errorf("%%NAME%% is not literal: it can expand to another command")
	}
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		next := func() rune {
			if i+1 < len(rs) {
				return rs[i+1]
			}
			return 0
		}
		if windows {
			switch c {
			case '\\', '\'':
				cur.WriteRune(c) // ordinary characters to cmd.exe
				inWord = true
				continue
			case '^':
				if !inWord && len(words) == 0 && (next() == ' ' || next() == '\t') {
					return nil, fmt.Errorf("a caret where a command should start")
				}
				// A space after it still ends the word.
				if i+1 < len(rs) && rs[i+1] != ' ' && rs[i+1] != '\t' {
					cur.WriteRune(rs[i+1])
					inWord = true
					i++
				}
				continue
			}
		}
		switch {
		case c == '\\':
			if i+1 < len(rs) {
				if rs[i+1] != '\n' {
					cur.WriteRune(rs[i+1])
					inWord = true
				}
				i++
			}
		case c == '\'':
			end := indexRune(rs, i+1, '\'')
			if end < 0 {
				return nil, fmt.Errorf("unterminated single quote")
			}
			cur.WriteString(string(rs[i+1 : end]))
			inWord, quoted = true, true
			i = end
		case c == '"':
			j := i + 1
			for ; j < len(rs) && rs[j] != '"'; j++ {
				switch {
				case windows: // nothing is special inside cmd.exe's quotes
				case rs[j] == '\\':
					if j+1 < len(rs) {
						j++
						// Inside quotes bash drops the backslash only before
						// these; "C:\bin\git" keeps its own.
						if !strings.ContainsRune("$`\"\\\n", rs[j]) {
							cur.WriteRune('\\')
						}
						if rs[j] != '\n' {
							cur.WriteRune(rs[j])
						}
					}
					continue
				case rs[j] == '`':
					return nil, fmt.Errorf("command substitution")
				case rs[j] == '$':
					if err := checkDollar(rs[j+1:], true); err != nil {
						return nil, err
					}
				}
				cur.WriteRune(rs[j])
			}
			if j >= len(rs) && !windows { // cmd.exe closes a quote at the line's end
				return nil, fmt.Errorf("unterminated double quote")
			}
			inWord, quoted = true, true
			i = j
		case c == '`':
			return nil, fmt.Errorf("command substitution")
		case c == '$' && !windows:
			if err := checkDollar(rs[i+1:], false); err != nil {
				return nil, err
			}
			cur.WriteRune(c)
			inWord = true
		case c == '(' || c == ')':
			return nil, fmt.Errorf("subshell")
		case c == '#' && !inWord && !windows:
			for i < len(rs) && rs[i] != '\n' {
				i++
			}
			i--
		case c == ' ' || c == '\t':
			if err := endWord(); err != nil {
				return nil, err
			}
		case c == ';' || c == '\n' || c == '|' || c == '&':
			if c == '&' && next() == '>' && !windows {
				// &> / &>> redirect stdout and stderr together. To cmd.exe
				// the '&' ends the command.
				if err := endWord(); err != nil {
					return nil, err
				}
				i++
				op := "&>"
				if next() == '>' {
					op = "&>>"
					i++
				}
				pending, ampTo = op, true
				continue
			}
			if err := endCommand(); err != nil {
				return nil, err
			}
			if (c == '|' || c == '&') && next() == c {
				i++ // && and ||
			} else if c == '|' && next() == '&' {
				i++ // |&
			}
		case c == '<' || c == '>':
			// A word of digits right before the operator is its fd.
			if inWord && !quoted && isDigits(cur.String()) {
				cur.Reset()
				inWord = false
			} else if err := endWord(); err != nil {
				return nil, err
			}
			if pending != "" {
				return nil, fmt.Errorf("redirection %q has no target", pending)
			}
			op := string(c)
			for i+1 < len(rs) && (rs[i+1] == '>' || rs[i+1] == '<' || rs[i+1] == '&' || rs[i+1] == '|') {
				i++
				op += string(rs[i])
			}
			if next() == '(' {
				return nil, fmt.Errorf("process substitution")
			}
			if strings.HasPrefix(op, "<<") {
				if op == "<<<" {
					pending = op
					continue
				}
				return nil, fmt.Errorf("here-document")
			}
			pending = op
		default:
			cur.WriteRune(c)
			inWord = true
		}
	}
	if err := endCommand(); err != nil {
		return nil, err
	}
	return cmds, nil
}

// checkDollar refuses what follows a '$' that this lexer reads differently
// from the shell. $'…' escapes a quote with a backslash, which '…' does not;
// inside ${…} and $[…] a '#' starts no comment and quotes pair on their own.
// In each, a separator the lexer took for text would start a second command.
// $NAME, ${NAME} and a lone '$' are all an ordinary command needs.
func checkDollar(rest []rune, inQuotes bool) error {
	if len(rest) == 0 {
		return nil
	}
	switch rest[0] {
	case '(':
		return fmt.Errorf("command substitution")
	case '[':
		return fmt.Errorf("arithmetic expansion")
	case '\\':
		if len(rest) > 1 && rest[1] == '\n' {
			// The shell joins the lines first: "$\<newline>(" is "$(".
			return fmt.Errorf("a line break after $")
		}
	case '\'', '"':
		if !inQuotes {
			return fmt.Errorf("$%c…%c quoting", rest[0], rest[0])
		}
	case '{':
		end := indexRune(rest, 1, '}')
		if end < 0 || !isName(string(rest[1:end])) {
			return fmt.Errorf("a ${…} expansion other than ${NAME}")
		}
	}
	return nil
}

// checkRedirect admits input redirection and here-strings, output only to
// /dev/null or another descriptor. Writing a file is what edit and write are
// for; through an allowlisted command it would skip every check they make.
func checkRedirect(op, target string) error {
	switch {
	case op == "<" || op == "<<<":
		return nil
	case strings.HasSuffix(op, "&") && (isDigits(target) || target == "-"):
		return nil // 2>&1, >&2, <&0, >&-
	case target == "/dev/null":
		return nil
	}
	return fmt.Errorf("redirection %s %s writes a file", op, target)
}

func isName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func indexRune(rs []rune, from int, r rune) int {
	for i := from; i < len(rs); i++ {
		if rs[i] == r {
			return i
		}
	}
	return -1
}
