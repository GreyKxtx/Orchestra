package projectdoc

import (
	"regexp"
	"slices"
	"strings"
)

// tomlFile is as much of a TOML file as the build files need: its keys by
// table, in order, with their values as written.
type tomlFile []tomlEntry

type tomlEntry struct{ table, key, value string }

var tomlTableRe = regexp.MustCompile(`^\[+\s*([^\]]+?)\s*\]+\s*(?:#.*)?$`)

// readTOML reads a file that has at least one of the tables, or any table when
// none is named; one without them is not what its name says.
func readTOML(root, name string, tables ...string) (tomlFile, bool) {
	text, ok := readManifest(root, name)
	if !ok {
		return nil, false
	}
	t := parseTOML(text)
	return t, slices.ContainsFunc(t, func(e tomlEntry) bool {
		return e.key == "" && (len(tables) == 0 || slices.Contains(tables, e.table))
	})
}

func parseTOML(text string) tomlFile {
	var t tomlFile
	table := ""
	for text != "" {
		line, rest, _ := strings.Cut(text, "\n")
		at := text
		text = rest
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if m := tomlTableRe.FindStringSubmatch(line); m != nil {
			table = m[1]
			t = append(t, tomlEntry{table: table})
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, "[") {
			at = at[strings.IndexByte(at, '['):]
			items, end := tomlArray(at)
			if end < 0 {
				break // never closed: nothing after it can be told apart
			}
			_, text, _ = strings.Cut(at[end:], "\n")
			value = strings.Join(items, "\n")
		}
		t = append(t, tomlEntry{table, strings.Trim(strings.TrimSpace(key), `"'`), value})
	}
	return t
}

// tomlArray reads the strings of the array s starts with and where it ends, -1
// if it does not.
func tomlArray(s string) (items []string, end int) {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '[':
			depth++
		case ']':
			if depth--; depth == 0 {
				return items, i
			}
		case '#':
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				return items, -1
			}
			i += end
		case '"', '\'':
			end := strings.IndexByte(s[i+1:], c)
			if end < 0 {
				return items, -1
			}
			items = append(items, s[i+1:i+1+end])
			i += end + 1
		}
	}
	return items, -1
}

func (t tomlFile) value(table, key string) string {
	for _, e := range t {
		if e.table == table && e.key == key {
			return e.value
		}
	}
	return ""
}

// keys are the names a table gives, as `name = …` or as `[table.name]`.
func (t tomlFile) keys(table string) []string {
	var out []string
	for _, e := range t {
		switch name, sub := strings.CutPrefix(e.table, table+"."); {
		case e.table == table && e.key != "":
			out = append(out, e.key)
		case sub && e.key == "":
			out = append(out, strings.Trim(name, `"'`))
		}
	}
	return out
}

// unquote is a TOML string without its quotes; "" for anything else.
func unquote(v string) string {
	if len(v) < 2 || v[0] != '"' && v[0] != '\'' {
		return ""
	}
	s, _, ok := strings.Cut(v[1:], v[:1])
	if !ok {
		return ""
	}
	return s
}
