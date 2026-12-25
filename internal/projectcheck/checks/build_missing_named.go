package checks

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// What a project makes is not missing before it is made, and its settings and
// scripts say what they make, each in its own way. They are not understood
// here: every path in them is noted, and what one of them names is no fact.
// There is no list of tools.

// missingNames is what the settings of a project name. Each file is gone
// through once.
type missingNames struct {
	words   map[string]bool // for the names of packages
	whole   map[string]bool // paths, without the ending
	tails   map[string]bool // what such a path ends with
	outs    map[string]bool // folders and files that follow a word for output
	makes   []string        // folders with a command in them that generates
	modules []string        // folders of Git's submodules
	lays    string          // the settings that lay folders over each other
	step    func(int)
}

var (
	missingScriptedRe = regexp.MustCompile(`^(package\.json|[Mm]akefile.*|GNUmakefile|.*\.mk|[Jj]ustfile|[Tt]askfile\.ya?ml|.*\.(sh|ps1|bat))$`)
	missingMakesRe    = regexp.MustCompile(`(?i)\b(\w*gen|generate[sd]?|generators?|codegen)\b`)
	missingOutRe      = regexp.MustCompile(`(?i)(out|outputs?|out[_-]?(put)?[_-]?(dir|file|path|folder)s?|dest|destination|dist|dist[_-]?dir|emit)$`)
	missingGivesRe    = regexp.MustCompile("^[\"'`]?\\s*(:|=|\\()")
)

// missingIsSetting reports a file that may name what is made: settings of any
// tool, and the scripts that lie beside them. Data is none, however it is
// written.
func missingIsSetting(file string) bool {
	base := path.Base(file)
	if missingIsExample(file) || strings.HasPrefix(base, "package-lock") || strings.HasPrefix(base, "pnpm-lock") {
		return false
	}
	if missingConfigRe.MatchString(base) || missingScriptedRe.MatchString(base) || missingIsGoSetting(file) {
		return true
	}
	dir := path.Dir(file)
	switch ext := path.Ext(base); ext {
	case ".yaml", ".yml", ".toml", ".html", ".proto", ".bazel", ".bzl", ".gradle", ".cmake":
		return true
	case ".json", ".jsonc", ".json5":
		return dir == "." || strings.HasPrefix(base, ".") || strings.Contains(strings.ToLower(base), "config") || missingIsTool(dir)
	case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts", ".py", ".rb":
		return dir == "." || missingIsTool(dir)
	case "", base:
		return base == "Dockerfile" || base == "BUILD" || base == ".gitmodules" || strings.HasPrefix(base, ".") && base != ".gitignore"
	}
	return false
}

func missingIsTool(dir string) bool {
	return slices.ContainsFunc(strings.Split(dir, "/"), func(of string) bool {
		switch of {
		case "scripts", "script", "tools", "tool", "build", "config", "configs", "tasks", "hack", "ci":
			return true
		}
		return len(of) > 1 && of[0] == '.'
	})
}

func missingNamesOf(p *rules.Project, step func(int)) *missingNames {
	n := &missingNames{words: map[string]bool{}, whole: map[string]bool{}, tails: map[string]bool{}, outs: map[string]bool{}, step: step}
	for _, f := range p.Files {
		if !missingIsSetting(f.Path) {
			continue
		}
		p.Checkpoint()
		src, ok := p.Read(f.Path)
		if !ok {
			continue // the run knows, and keeps the facts back
		}
		text := string(src)
		n.take(text, f.Language != "")
		base := path.Base(f.Path)
		switch {
		case base == ".gitmodules":
			for line := range strings.Lines(text) {
				if key, of, _ := strings.Cut(line, "="); strings.TrimSpace(key) == "path" {
					n.modules = append(n.modules, path.Clean(strings.TrimSpace(of)))
				}
			}
		case missingScriptedRe.MatchString(base) && missingMakesRe.MatchString(text):
			n.makes = append(n.makes, path.Dir(f.Path))
		case missingMakesRe.MatchString(base): // buf.gen.yaml, scripts/generate.mjs
			n.makes = append(n.makes, ".")
		}
		if n.lays == "" && strings.Contains(text, `"rootDirs"`) {
			n.lays = f.Path
		}
	}
	return n
}

// missingInWord reports what the words and paths of settings are made of.
func missingInWord(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(`_-./\@~*$^`, r) || r >= utf8.RuneSelf
}

const (
	missingMostWord  = 300
	missingMostParts = 8 // of a path, from its end
)

// take notes what a file names. What a script imports it does not make.
func (n *missingNames) take(text string, code bool) {
	for line := range strings.Lines(text) {
		imports := code && (strings.Contains(line, "import") || strings.Contains(line, "require") || strings.Contains(line, "from "))
		out := 0 // how many of the next words may be an output
		for at := 0; at < len(line); {
			from := at + strings.IndexFunc(line[at:], missingInWord)
			if from < at {
				break
			}
			to := strings.IndexFunc(line[from:], func(r rune) bool { return !missingInWord(r) })
			if at = from + to; to < 0 {
				at = len(line)
			}
			n.step(1)
			word := line[from:at]
			if len(word) > missingMostWord {
				continue
			}
			n.words[strings.TrimSuffix(strings.TrimSuffix(strings.Trim(word, "^$"), "/*"), "/")] = true
			if !imports {
				n.path(word, out > 0)
			}
			// A key, a flag or a call; in a list it is one more name.
			if out--; word[0] == '-' && (word == "-o" || missingOutRe.MatchString(word)) ||
				missingGivesRe.MatchString(line[at:min(at+8, len(line))]) && missingOutRe.MatchString(word) {
				out = 4
			}
		}
	}
}

func (n *missingNames) path(word string, out bool) {
	word = strings.TrimRight(strings.ReplaceAll(word, `\`, "/"), ".")
	before, _, star := strings.Cut(word, "*")
	if star {
		word = path.Dir(before + "x")
	}
	word = strings.TrimLeft(path.Clean("/"+strings.TrimLeft(word, "-.@~/$^")), "/")
	if word == "" {
		return
	}
	stem := missingStem(word)
	if out {
		n.outs[stem] = true
	}
	parts := strings.Split(stem, "/")
	if star || len(parts) == 1 && stem == word {
		return // a word, or a pattern for whatever is there
	}
	n.note(parts)
	if last := len(parts) - 1; last > 0 && (parts[last] == "index" || strings.HasSuffix(word, ".go")) {
		n.note(parts[:last])
	}
}

func (n *missingNames) note(parts []string) {
	parts = parts[max(0, len(parts)-missingMostParts):]
	n.whole[strings.Join(parts, "/")] = true
	for i := range parts {
		n.tails[strings.Join(parts[i:], "/")] = true
	}
}

func missingStem(name string) string {
	for _, ext := range append([]string{".go"}, missingExts...) {
		if s, ok := strings.CutSuffix(name, ext); ok {
			return s
		}
	}
	return name
}

// names reports a path that some setting names, or that lies in one a setting
// calls an output.
func (n *missingNames) names(name string) bool {
	stem := missingStem(name)
	if n.tails[stem] {
		return true
	}
	parts := strings.Split(stem, "/")
	parts = parts[max(0, len(parts)-2*missingMostParts):]
	for i := range parts {
		n.step(1)
		if n.whole[strings.Join(parts[i:], "/")] {
			return true
		}
		for j := i + 1; j <= len(parts); j++ {
			if n.outs[strings.Join(parts[i:j], "/")] {
				return true
			}
		}
	}
	return false
}

// generates reports a command that generates something, in the settings above a
// file or anywhere by its own name.
func (n *missingNames) generates(file string) bool {
	return slices.ContainsFunc(n.makes, func(dir string) bool { return dir == "." || strings.HasPrefix(file, dir+"/") })
}

// module is Git's submodule a path lies in: one that is not fetched is empty.
func (n *missingNames) module(name string) string {
	for _, m := range n.modules {
		if name == m || strings.HasPrefix(name, m+"/") {
			return m
		}
	}
	return ""
}

var missingMadeRe = regexp.MustCompile(`(?i)(^|[._-])(gen|generated|autogen|codegen)([._-]|$)`)

// missingIsCalledMade reports a name that says itself that a program writes it.
func missingIsCalledMade(name string) bool {
	return slices.ContainsFunc(strings.Split(name, "/"), missingMadeRe.MatchString)
}
