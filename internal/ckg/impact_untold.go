package ckg

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// UntoldImports are the imports of scripts that may be of a changed file and do
// not say so: how many there are, and the first of them, by file and line.
type UntoldImports struct {
	Count int
	File  string
	Line  int
	Raw   string
}

// noteUntold looks for them. A test's are left out, and those whose path
// begins or ends as no changed file's does.
func (w *impactWalk) noteUntold(links []ImportLink) {
	var changed []string
	for file := range w.diff.callables {
		changed = append(changed, file)
	}
	for what := range w.diff.imported {
		if !what.goDir {
			changed = append(changed, what.path)
		}
	}
	changed = slices.DeleteFunc(changed, func(f string) bool { return !scriptLoads(f) })
	if len(changed) == 0 {
		return
	}
	packages := map[string]bool{} // somebody else's
	for _, l := range links {
		if l.State == ImportExternal && l.Language != "go" && l.Language != "python" {
			name, _ := packageName(l.Raw)
			packages[name] = name != ""
		}
	}
	for _, l := range links {
		if !l.Untold() || isScriptTest(l.File) {
			continue
		}
		begins, ends := fixedPath(l, packages)
		if !slices.ContainsFunc(changed, func(f string) bool { return f != l.File && fitsPath(f, begins, ends) }) {
			continue
		}
		if w.untold.Count++; w.untold.Count == 1 {
			w.untold.File, w.untold.Line, w.untold.Raw = l.File, l.Line, l.Raw
		}
		w.diff.notFollowed[NotFollowedUntoldImport] = true
	}
}

// scriptLoads reports a file that a script can import, some with a bundler.
func scriptLoads(file string) bool {
	switch ext := path.Ext(file); ext {
	case ".json", ".css", ".scss", ".sass", ".less", ".vue", ".svelte":
		return true
	default:
		return slices.Contains(scriptExts, ext)
	}
}

// isScriptTest is what the project check takes for a test, among scripts.
func isScriptTest(file string) bool {
	file = strings.ToLower(file)
	stem := strings.TrimSuffix(file, path.Ext(file))
	if strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") {
		return true
	}
	return slices.ContainsFunc(strings.Split(path.Dir(file), "/"), func(dir string) bool {
		return slices.Contains([]string{"test", "tests", "__tests__", "__mocks__", "testdata", "e2e"}, dir)
	})
}

var (
	untoldArgument = regexp.MustCompile(`^(?:(?:require|import)(?:\.\w+)*(?:<[^(]*>)?|new URL)\((.*)\)$`)
	untoldSource   = regexp.MustCompile(`\bfrom\s*(?:"([^"\\]*)"|'([^'\\]*)')`)
	beginsWithText = regexp.MustCompile(`^(?:"([^"\\]*)"|'([^'\\]*)')\s*(\+|,|$)`)
	endsWithText   = regexp.MustCompile(`\+\s*(?:"([^"\\]*)"|'([^'\\]*)')$`)
	oneTemplate    = regexp.MustCompile("^`([^`\\\\]*)`$")
)

// noPath is the beginning of a path that is no file's here.
const noPath = "\x00"

// fixedPath is what an import nobody can tell the target of says of its path
// all the same: how it begins, from the root, and how it ends.
func fixedPath(l ImportLink, packages map[string]bool) (begins, ends string) {
	if m := untoldSource.FindStringSubmatch(l.Raw); m != nil && statementNotRead(l.Raw) {
		return fromRoot(l.File, m[1]+m[2], packages), ""
	}
	m := untoldArgument.FindStringSubmatch(l.Raw)
	if m == nil || strings.HasSuffix(l.Raw, "(as a value)") {
		return "", ""
	}
	arg := m[1]
	cut := strings.HasSuffix(arg, "…")
	if t := oneTemplate.FindStringSubmatch(arg); t != nil {
		if first, last := strings.Index(t[1], "${"), strings.LastIndex(t[1], "}"); first >= 0 && last > first {
			begins, ends = t[1][:first], t[1][last+1:]
		}
	} else if t := beginsWithText.FindStringSubmatch(arg); t != nil {
		begins = t[1] + t[2]
		if t[3] == "+" {
			if cut || strings.ContainsAny(arg, "?|&,`") {
				return "", "" // it may be one of several
			}
		} else if strings.HasPrefix(l.Raw, "require(") || strings.HasPrefix(l.Raw, "require.resolve(") {
			return "", "" // the whole path, but from a folder nobody knows
		} else if i := strings.IndexAny(begins, "*?[{(!"); i >= 0 { // import.meta.glob
			if star := strings.LastIndex(begins, "*"); star >= 0 && !strings.ContainsAny(begins, "?[{(!") {
				ends = begins[star+1:]
			}
			begins = begins[:i]
		}
	}
	if t := endsWithText.FindStringSubmatch(arg); t != nil && !strings.ContainsAny(arg, "?|&,`") {
		ends = t[1] + t[2]
	}
	if i := strings.IndexAny(ends, "?#"); i >= 0 {
		ends = ends[:i]
	}
	return fromRoot(l.File, begins, packages), ends
}

// fromRoot is the beginning of a path written in file. "": it says nothing.
func fromRoot(file, begins string, packages map[string]bool) string {
	switch {
	case strings.HasPrefix(begins, "./") || strings.HasPrefix(begins, "../"):
		dir, rest := begins[:strings.LastIndex(begins, "/")], begins[strings.LastIndex(begins, "/")+1:]
		if rest == "." || rest == ".." {
			rest = ""
		}
		dir = path.Join(path.Dir(file), dir)
		switch {
		case dir == ".":
			return rest
		case dir == ".." || strings.HasPrefix(dir, "../"):
			return noPath
		}
		return dir + "/" + rest
	case strings.Contains(begins, ":") && !strings.HasPrefix(begins, "file:"):
		return noPath // node:, https:
	case strings.Contains(begins, "/"):
		if name, _ := packageName(begins); packages[name] {
			return noPath
		}
	}
	return ""
}

// fitsPath reports a file an import with this beginning and this end may mean:
// without its extension, with the one it has when it is compiled, or by its
// folder.
func fitsPath(file, begins, ends string) bool {
	ext := path.Ext(file)
	stem := strings.TrimSuffix(strings.TrimSuffix(file, ext), ".d")
	names := []string{file, stem}
	switch ext {
	case ".ts", ".tsx":
		names = append(names, stem+".js", stem+".jsx")
	case ".mts":
		names = append(names, stem+".mjs")
	case ".cts":
		names = append(names, stem+".cjs")
	}
	if path.Base(stem) == "index" {
		names = append(names, path.Dir(stem), path.Dir(stem)+"/")
	}
	return slices.ContainsFunc(names, func(name string) bool {
		return strings.HasPrefix(name, begins) && strings.HasSuffix(name, ends)
	})
}
