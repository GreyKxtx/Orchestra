// Package depfiles reads which libraries a project asks for, in go.mod and
// package.json, and under which licenses those that lie in the project are.
// It runs nothing, asks no network and does not leave the project's folder.
package depfiles

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// Dep is a library a project asks for.
type Dep struct {
	Name string
	// Version is as the file has it, a range too. Of a library that is
	// replaced it is what stands in: a version, or a folder ("../fork").
	Version string
	// Scope is the part of the file: "require", "tool", "dependencies",
	// "devDependencies", "peerDependencies", "optionalDependencies". The name
	// of a "tool" is a package, of a library that is listed on its own.
	Scope  string
	File   string // the path given with the source
	Line   int
	Direct bool // the project itself needs it, by its own word
	// Unseen is why Licenses could not look at it, "" everywhere else.
	Unseen string
}

// mostManifest is the size of a file that is read. People write them.
const mostManifest = 4 << 20

// GoMod reads a go.mod, in the order of its lines. An error says where the
// file is broken and quotes nothing of it.
func GoMod(path string, src []byte) ([]Dep, error) {
	if len(src) > mostManifest {
		return nil, fmt.Errorf("%s: larger than %d MiB", path, mostManifest>>20)
	}
	var deps, tools []Dep
	var replaced []replacement
	block, line, module := "", 0, false
	for text := range bytes.Lines(bytes.TrimPrefix(src, bom)) {
		line++
		words, comment, ok := modWords(string(text))
		if !ok {
			return nil, fmt.Errorf("%s:%d: this is no line of a go.mod", path, line)
		}
		if len(words) == 0 {
			continue
		}
		verb := block
		switch {
		case block != "" && len(words) == 1 && words[0] == ")":
			block = ""
			continue
		case block == "":
			if verb = words[0]; verb == "" || strings.Trim(verb, "abcdefghijklmnopqrstuvwxyz") != "" {
				return nil, fmt.Errorf("%s:%d: this is no line of a go.mod", path, line)
			}
			if words = words[1:]; len(words) == 1 && words[0] == "(" {
				block = verb
				continue
			}
		}
		switch verb {
		case "module":
			module = module || names(words, 1)
		case "require":
			if !names(words, 2) {
				return nil, fmt.Errorf("%s:%d: a library and its version were expected", path, line)
			}
			why, _, _ := strings.Cut(comment, ";")
			deps = append(deps, Dep{Name: words[0], Version: words[1], Scope: verb, File: path, Line: line,
				Direct: strings.TrimSpace(why) != "indirect"})
		case "tool":
			if !names(words, 1) {
				return nil, fmt.Errorf("%s:%d: a package was expected", path, line)
			}
			tools = append(tools, Dep{Name: words[0], Scope: verb, File: path, Line: line, Direct: true})
		case "replace":
			r, ok := replacementOf(words)
			if !ok {
				return nil, fmt.Errorf("%s:%d: a library and what replaces it were expected", path, line)
			}
			replaced = append(replaced, r)
		}
	}
	if block != "" {
		return nil, fmt.Errorf("%s:%d: a bracket is not closed", path, line)
	}
	if line > 0 && !module && len(bytes.TrimSpace(src)) > 0 {
		return nil, fmt.Errorf("%s: no module is named: this is not a go.mod", path)
	}
	// Both lists may be long, and all of one name.
	by := make(map[[2]string]string, len(replaced))
	for _, r := range replaced {
		by[[2]string{r.name, r.version}] = r.by
	}
	for i, d := range deps {
		// One for this very version goes before one for all.
		if with, ok := by[[2]string{d.Name, d.Version}]; ok {
			deps[i].Version = with
		} else if with, ok := by[[2]string{d.Name, ""}]; ok {
			deps[i].Version = with
		}
	}
	return append(deps, tools...), nil
}

var bom = []byte("\ufeff")

type replacement struct {
	name, version string
	by            string // the version or the folder that stands in
}

func replacementOf(words []string) (replacement, bool) {
	for i, w := range words {
		if w != "=>" {
			continue
		}
		before, after := words[:i], words[i+1:]
		if !names(before, 1) && !names(before, 2) || !names(after, 1) && !names(after, 2) {
			return replacement{}, false
		}
		r := replacement{name: before[0], by: after[len(after)-1]}
		if len(before) == 2 {
			r.version = before[1]
		}
		return r, true
	}
	return replacement{}, false
}

// names reports n words that are not marks.
func names(words []string, n int) bool {
	for _, w := range words {
		if w == "" || strings.ContainsAny(w, "()[],") || w == "=>" {
			return false
		}
	}
	return len(words) == n
}

// modWords are the words of a line, and its comment.
func modWords(line string) (words []string, comment string, ok bool) {
	for {
		line = strings.TrimLeft(line, " \t\r\n")
		switch {
		case line == "":
			return words, "", true
		case strings.HasPrefix(line, "//"):
			return words, strings.TrimSpace(line[2:]), true
		case strings.HasPrefix(line, "/*"):
			return nil, "", false
		case strings.ContainsRune("()[],", rune(line[0])):
			words, line = append(words, line[:1]), line[1:]
		case line[0] == '"' || line[0] == '`':
			quoted, err := strconv.QuotedPrefix(line)
			if err != nil {
				return nil, "", false
			}
			word, err := strconv.Unquote(quoted)
			if err != nil {
				return nil, "", false
			}
			words, line = append(words, word), line[len(quoted):]
		default:
			end := strings.IndexAny(line, " \t\r\n()[],\"`")
			if end < 0 {
				end = len(line)
			}
			if c := strings.Index(line[:end], "//"); c >= 0 {
				end = c
			}
			words, line = append(words, line[:end]), line[end:]
		}
	}
}
