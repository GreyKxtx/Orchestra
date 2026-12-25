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
// begins or ends as no changed file's does. The beginning counts only where it
// is surely one from the folder of the importing file: a place too many costs a
// look, and one too few hides a user.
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
	for _, l := range links {
		if !l.Untold() || isScriptTest(l.File) {
			continue
		}
		begins, ends := fixedPath(l)
		if !slices.ContainsFunc(changed, func(f string) bool {
			return f != l.File && (scriptLoads(f) || path.Ext(f) != "" && strings.HasSuffix(ends, path.Ext(f))) && fitsPath(f, begins, ends)
		}) {
			continue
		}
		if w.untold.Count++; w.untold.Count == 1 {
			w.untold.File, w.untold.Line, w.untold.Raw = l.File, l.Line, l.Raw
		}
		w.diff.notFollowed[NotFollowedUntoldImport] = true
	}
}

// scriptLoads reports a file that a script can import, some with a bundler,
// where nothing is said of its kind. With its ending written, a bundler takes any.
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
	// What takes a path from the folder of the file, and what it is given.
	untoldArgument = regexp.MustCompile(`^(require(?:\.resolve|\.context)?|import(?:\.defer|\.source|\.meta\.resolve|\.meta\.glob|\.meta\.webpackContext)?|new URL)(?:<[^(]*>)?\((.*)\)$`)
	untoldSource   = regexp.MustCompile(`\bfrom\s*(?:"([^"]*)"|'([^']*)')`)
	beginsWithText = regexp.MustCompile(`^(?:"([^"]*)"|'([^']*)')\s*(\+|,|$)`)
	endsWithText   = regexp.MustCompile(`\+\s*(?:"([^"]*)"|'([^']*)')$`)
	oneTemplate    = regexp.MustCompile("^`([^`]*)`$")
	filledIn       = regexp.MustCompile(`\$\{[^{}]*\}`)
	plainOptions   = regexp.MustCompile(`^\{[\w\s:'",]*\}$`)
)

// noPath is the beginning of a path that is no file's here.
const noPath = "\x00"

// fixedPath is what an import nobody can tell the target of says of its path
// all the same: how it begins, from the root, and how it ends. Either is ""
// where it does not surely say so.
func fixedPath(l ImportLink) (begins, ends string) {
	if statementNotRead(l.Raw) {
		if from := untoldSource.FindAllStringSubmatch(l.Raw, 2); len(from) == 1 {
			begins = beforeQuery(from[0][1] + from[0][2])
			if ext := path.Ext(begins); ext != ".." && !slices.Contains(scriptExts, ext) {
				ends = ext
			}
		}
		return fromFolder(l.File, begins), asWritten(ends)
	}
	raw, elsewhere := strings.CutSuffix(l.Raw, unknownFolder)
	m := untoldArgument.FindStringSubmatch(raw)
	if m == nil || strings.HasSuffix(raw, "(as a value)") {
		return "", ""
	}
	arg := m[2]
	if t := oneTemplate.FindStringSubmatch(arg); t != nil {
		begins, ends = templateEnds(t[1])
	} else if t := beginsWithText.FindStringSubmatch(arg); t != nil && t[3] != "+" {
		begins, ends = patternEnds(m[1], t[1]+t[2], strings.TrimSpace(arg[len(t[0]):]))
	} else if !strings.ContainsAny(arg, "?#|&,`…") { // else it may be one of several
		if t != nil && !strings.Contains(arg[len(t[0]):], "..") {
			begins = t[1] + t[2]
		}
		if t := endsWithText.FindStringSubmatch(arg); t != nil {
			ends = t[1] + t[2]
		}
	}
	if m[1] == "new URL" && begins != "" && !strings.ContainsAny(begins[:1], "./") && !strings.Contains(begins, ":") {
		begins = "./" + begins
	}
	if elsewhere {
		begins = ""
	}
	for _, back := range []string{"./", "//"} { // x/../b.js is b.js in some folder
		if i := strings.LastIndex(ends, back); i >= 0 {
			ends = ends[i+len(back):]
		}
	}
	return fromFolder(l.File, begins), asWritten(ends)
}

// templateEnds are the beginning and the end of a template with something
// filled in. What comes after "?" or "#" is not of the name.
func templateEnds(text string) (begins, ends string) {
	fixed := filledIn.Split(text, -1)
	if len(fixed) < 2 || strings.Contains(strings.Join(fixed, ""), "${") {
		return "", ""
	}
	for i, part := range fixed {
		name := beforeQuery(part)
		if i == 0 {
			begins = name
		}
		if name != part { // the name ends here
			if i == 0 {
				return begins, ""
			}
			ends = name
			break
		}
		ends = part
	}
	if strings.Contains(strings.Join(fixed[1:], " "), "..") {
		begins = "" // it may lead out again
	}
	return begins, ends
}

// patternEnds are those of import.meta.glob("./*.ts") and the like, whose
// first argument is the whole text.
func patternEnds(call, text, options string) (begins, ends string) {
	switch call {
	case "require.context", "import.meta.webpackContext":
		return text, ""
	case "new URL": // a folder
		return beforeQuery(text), ""
	case "import.meta.glob":
	default: // the whole path, but from a folder nobody knows
		return "", ""
	}
	whole := text
	if i := strings.IndexAny(text, "*?[{(!"); i >= 0 {
		if star := strings.LastIndex(text, "*"); star >= 0 && !strings.ContainsAny(text, "?[{(!") {
			ends = text[star+1:]
		}
		if text = text[:i]; strings.Contains(whole[i:], "..") {
			text = "" // it may lead out again
		}
	}
	if options != "" && (!plainOptions.MatchString(options) || strings.Contains(options, "base")) {
		return "", ends
	}
	return text, ends
}

func beforeQuery(text string) string {
	if i := strings.IndexAny(text, "?#"); i >= 0 {
		return text[:i]
	}
	return text
}

// asWritten is a text that names of files have as it is: with an escape, or
// with a space, of which Raw keeps one, it may be another.
func asWritten(text string) string {
	if strings.ContainsAny(text, "%\\ ") {
		return ""
	}
	return text
}

// fromFolder is the beginning of a relative path written in file, from the
// root. "": it is not relative, and says nothing.
func fromFolder(file, begins string) string {
	begins = asWritten(begins)
	if !strings.HasPrefix(begins, "./") && !strings.HasPrefix(begins, "../") {
		return ""
	}
	last := strings.LastIndex(begins, "/")
	dir, rest := path.Join(path.Dir(file), begins[:last]), begins[last+1:]
	switch {
	case rest == "." || rest == "..": // and a slash after it
		return ""
	case dir == ".":
		return rest
	case dir == ".." || strings.HasPrefix(dir, "../"):
		return noPath
	}
	return dir + "/" + rest
}

// fitsPath reports a file an import with this beginning and this end may mean:
// without its extension, with the one it has when it is compiled, or by its
// folder. Case is not looked at: some systems do not.
func fitsPath(file, begins, ends string) bool {
	file, begins, ends = strings.ToLower(file), strings.ToLower(begins), strings.ToLower(ends)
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
