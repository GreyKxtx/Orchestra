package parse

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

const (
	// MaxDiagnostics is the most diagnostics one output gives: a list of that
	// length may not be the whole of it.
	MaxDiagnostics = 1000
	maxMessage     = 2 << 10
	// maxDiagLine is what is looked at of one line of a compiler.
	maxDiagLine = 8 << 10
)

// Diagnostic is one thing a compiler or a checker said. File is from the
// project's root, with slashes; it is empty, and Line and Col are 0, when
// what is said is of no file of the project.
type Diagnostic struct {
	File      string
	Line, Col int
	Package   string // the import path, for Go
	Message   string
}

// Go reads the output of go build and go vet. root is the folder the command
// ran in: the go command names files from there. exit is its exit code, not 0
// also when it was stopped.
//
// Whether the command failed is for the code to say, not for the list: a good
// build may have warnings in it. A command that failed never gives an empty
// one; when nothing it wrote is understood, the end of it is given as it is.
func Go(out, root string, exit int) []Diagnostic {
	d := goDiagnostics{diagnostics: diagnostics{of: newGoProject(root)}, failed: exit != 0, all: true}
	eachLine(out, d.line)
	return d.whole(out, exit)
}

// eachLine gives fn the lines of out as they are to be read, and as they came.
func eachLine(out string, fn func(line, raw string)) {
	for line := range strings.Lines(out) {
		fn(plainLine(line), line)
	}
}

func plainLine(line string) string {
	return strings.TrimRight(clean(head(line, maxDiagLine)), " \t\n")
}

// diagnostics gathers what is said, each thing once.
type diagnostics struct {
	of   project
	list []Diagnostic
	seen map[said]bool
	// from is the build that speaks, where that is known: the same words of
	// another build are said again.
	from  string
	froms []string // of each of the list
	open  bool     // the next indented line goes on with the last of the list
	raw   string   // the line that is read, as it came
}

type said struct {
	from, path, line, col, message string
}

func (d *diagnostics) add(file, line, col, pkg, message string) {
	d.open = false
	// What is kept is copied: a word must not hold on to the whole output.
	file, line, col, pkg = strings.Clone(file), strings.Clone(line), strings.Clone(col), strings.Clone(pkg)
	message = strings.Clone(head(message, maxMessage))
	key := said{d.from, file, line, col, head(message, maxPath)}
	if d.seen[key] || len(d.list) >= MaxDiagnostics {
		return
	}
	if d.seen == nil {
		d.seen = map[said]bool{}
	}
	d.seen[key] = true
	got := Diagnostic{Package: pkg, Message: message}
	// A name that lost letters nobody sees is the name of another file.
	if strings.Contains(d.raw, file) {
		got.File = d.of.rel(file)
	}
	if got.File != "" {
		got.Line, _ = strconv.Atoi(line)
		got.Col, _ = strconv.Atoi(col)
	}
	d.list = append(d.list, got)
	d.froms = append(d.froms, d.from)
	d.open = true
}

// whole is the list, never empty for a command that failed.
func (d *diagnostics) whole(out string, exit int) []Diagnostic {
	if exit != 0 && len(d.list) == 0 {
		message := fmt.Sprintf("the command failed (exit code %d)", exit)
		if words := strings.TrimSpace(clean(tail(out, maxMessage/2))); words != "" {
			// What is not UTF-8 grows when it is cleaned.
			message += ":\n" + tail(words, maxMessage/2)
		} else {
			message += " and said nothing"
		}
		d.add("", "", "", "", message)
	}
	return d.list
}

func (d *diagnostics) goOn(line string) {
	if !d.open {
		return
	}
	last := &d.list[len(d.list)-1]
	if len(last.Message)+1+len(line) > maxMessage {
		d.open = false
		return
	}
	last.Message += "\n" + line
}

// goDiagnostics reads the go command's words line by line.
type goDiagnostics struct {
	diagnostics
	pkg string
	// failed: words of no known form are kept too, where they are of a build.
	// In a good one they are a linker's warnings.
	failed bool
	// all: so are the words of no build. What go test writes beside its
	// stream is anybody's, what go build writes is not.
	all   bool
	under bool // the lines are of the heading above them
}

var (
	// The name before the path is the tool's: vet: on one system, vet.exe:
	// on another.
	goAt    = regexp.MustCompile(`^(?:(?:vet|vet\.exe|go): )?(.+?\.(?:go|s|S|c|h|cc|cpp|cxx|hpp|m|swig)|.*?go\.(?:mod|work|sum)):(\d{1,9})(?::(\d{1,9}))?: (.*)$`)
	goCycle = regexp.MustCompile(`^package (\S+)$`)
	// goWords is what the go command says of what it was asked to build.
	goWords = regexp.MustCompile(`^(?:found packages \S+ \(|(?:\S+: )?no (?:non-test )?Go files in |package \S+ is not in |pattern .+: |stat .+: |directory .+ (?:outside|does not contain) |main module .+ does not contain |build constraints exclude all Go files|cannot find |named files must |malformed import path )`)
)

func (d *goDiagnostics) line(s, raw string) {
	d.raw = raw
	defer func() { d.raw = "" }()
	if s == "" {
		d.open, d.under = false, false
		return
	}
	if s[0] == ' ' || s[0] == '\t' {
		d.goOn(s)
		return
	}
	d.open = false
	if pkg, ok := strings.CutPrefix(s, "# "); ok {
		d.pkg, d.under = packageName(pkg), true
		return
	}
	if m := goAt.FindStringSubmatch(s); m != nil {
		if m[4] != "too many errors" {
			d.add(m[1], m[2], m[3], d.packageOf(m[1]), m[4])
		}
		return
	}
	if m := goCycle.FindStringSubmatch(s); m != nil {
		d.add("", "", "", m[1], s)
		return
	}
	if word, ok := strings.CutPrefix(s, "go: "); ok && !strings.HasPrefix(word, "errors parsing ") {
		switch first, _, _ := strings.Cut(word, " "); first {
		case "downloading", "finding", "extracting", "added", "upgraded", "downgraded", "removed", "warning:":
		default:
			d.add("", "", "", "", word)
		}
		return
	}
	switch {
	case ofGoTest(s):
		d.under = false
	case !d.failed || s == "too many errors" || strings.HasPrefix(s, "go: "):
	case d.under:
		d.add("", "", "", d.pkg, s)
	case d.all, goWords.MatchString(s):
		d.add("", "", "", "", s)
	}
}

// ofGoTest: the line is go test's word on a package, without -json.
func ofGoTest(s string) bool {
	for _, begin := range []string{"FAIL\t", "ok  \t", "?   \t", "exit status "} {
		if strings.HasPrefix(s, begin) {
			return true
		}
	}
	return s == "FAIL"
}

// packageOf is the package a file's diagnostic is of: the one of the heading,
// unless the file lies in another folder of the module. go vet writes several
// packages at once, and their lines mix.
func (d *goDiagnostics) packageOf(file string) string {
	if d.of.module == "" || !strings.HasSuffix(file, ".go") {
		return d.pkg
	}
	rel := d.of.rel(file)
	if rel == "" {
		return d.pkg
	}
	dir := path.Dir(rel)
	if of, ok := d.of.dir(d.pkg); ok && of == dir {
		return d.pkg
	}
	return path.Join(d.of.module, dir)
}

// packageName is the import path in "p", "p [p.test]" and "[p]".
func packageName(s string) string {
	if inner, ok := strings.CutPrefix(s, "["); ok {
		return head(strings.TrimSuffix(inner, "]"), maxPath)
	}
	s, _, _ = strings.Cut(s, " [")
	return head(s, maxPath)
}
