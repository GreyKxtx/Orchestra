package checks

import (
	"path"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{
		Sub: "tests.empty", Rev: 1,
		Trial: "Off: outside of one project 1 of 7 findings was right. On the first projects in Go, TypeScript and JavaScript most of what it found was wrong: tests there for a crash, a race or a hang, and programs started by other tests. It leaves those alone since. " +
			"Of 5 looked at only after that, 4 had findings: 50, all looked at, 44 right. 43 of them, all right, are of one project, 35 being one placeholder copied into its packages; without it 1 of 7 was right. " +
			"The wrong ones were tests for a crash or a hang and one in a folder that is never built; for all but one of these it was changed again, and no project was new to it after that.",
		Langs: append([]string{"go"}, rules.Scripts...),
		Join: &rules.Join{
			Collect: emptyCollect,
			Done:    emptyDone,
			// A method of the package may stand in any file beside the test. Of a
			// script the file a name is from is known, and without it nothing is said.
			CouldHold: func(f arch.Finding, u rules.Unseen) bool {
				return u.Language == "go" && path.Dir(u.Path) == path.Dir(f.Places[0].File)
			},
		},
	})
}

// emptyFile is the code of tests in one file.
type emptyFile struct {
	script  bool
	may     bool // something in it can fail a test
	funcs   []emptyFunc
	imports map[string]string
}

type emptyFunc struct {
	name     string
	line     int
	judged   bool // a test that should compare something, and none tests.disabled has a word for
	may      bool // it can fail a test
	handed   []string
	mentions []string
}

func emptyCollect(f *rules.File) any {
	code := rules.TestCodeOf(f)
	if code == nil || code.Unread {
		return nil
	}
	taken := map[string]bool{} // tests of the other check: a place is one finding
	for _, m := range code.Marks {
		name := m.Name
		if f.Language == "go" {
			name, _, _ = strings.Cut(name, "/")
		}
		taken[name] = true
	}
	out := emptyFile{script: f.Language != "go", imports: code.Imports}
	for _, fn := range code.Funcs {
		e := emptyFunc{name: fn.Name, line: fn.Line, may: fn.Away || fn.Compares(), mentions: fn.Refs}
		// One that is fuzzed is there for the panics, too.
		e.judged = fn.Test && !fn.Crash && !fn.Off && !taken[fn.Name] && (out.script && f.Test || strings.HasPrefix(fn.Name, "Test"))
		for _, h := range fn.Handed {
			e.handed = append(e.handed, h.Name)
		}
		out.may = out.may || e.may
		out.funcs = append(out.funcs, e)
	}
	return out
}

// emptyAt is a function with the file it is in.
type emptyAt struct {
	file string
	*emptyFunc
}

func emptyDone(p *rules.Project, got []rules.Got) rules.Outcome {
	packages, scripts, dirs := map[string][]emptyAt{}, map[string]emptyFile{}, []string(nil)
	for _, g := range got {
		file := g.Fact.(emptyFile)
		if file.script {
			scripts[g.Path] = file
			continue
		}
		dir := path.Dir(g.Path)
		if packages[dir] == nil {
			dirs = append(dirs, dir)
		}
		for i := range file.funcs {
			packages[dir] = append(packages[dir], emptyAt{g.Path, &file.funcs[i]})
		}
	}
	o := rules.Outcome{State: rules.StateDone}
	for _, dir := range dirs {
		o.Findings = append(o.Findings, emptyFindings(packages[dir], nil)...)
	}
	targets := map[[2]string]string{}
	for _, l := range p.Imports {
		if l.State == ckg.ImportLinked && scripts[l.File].script {
			targets[[2]string{l.File, l.Raw}] = l.Target
		}
	}
	for _, g := range got {
		file := g.Fact.(emptyFile)
		if !file.script || !slices.ContainsFunc(file.funcs, func(f emptyFunc) bool { return f.judged }) {
			continue
		}
		// What stands in no function runs beside each test: a hook that compares.
		if slices.ContainsFunc(file.funcs, func(f emptyFunc) bool { return f.name == "" && f.may }) {
			continue
		}
		var funcs []emptyAt
		for i := range file.funcs {
			funcs = append(funcs, emptyAt{g.Path, &file.funcs[i]})
		}
		o.Findings = append(o.Findings, emptyFindings(funcs, func(name string) (named string, may, is bool) {
			raw, is := file.imports[name]
			if is {
				target := targets[[2]string{g.Path, raw}]
				if target == "" && !rules.IsScriptTestCode(path.Join(path.Dir(g.Path), raw)) {
					return "", false, true
				}
				named, may = emptyHelper(target, scripts)
			}
			return named, may, is
		})...)
	}
	return o
}

// emptyHelper looks at the file of the project a script's test takes a name
// from. may: something in it can fail a test. named: it is there to help tests
// and does not, so a finding rests on it.
func emptyHelper(target string, scripts map[string]emptyFile) (named string, may bool) {
	if target == "" {
		return "", true // not found
	}
	if !rules.IsScriptTestCode(target) {
		return "", false // the code under test
	}
	helper, seen := scripts[target]
	if !seen {
		return "", true
	}
	// With imports of its own it may hand on what is in others.
	return target, helper.may || len(helper.imports) > 0
}

// emptyMost is how many functions are followed for the files a finding rests
// on.
const emptyMost = 200

// emptyFindings are the tests among the functions of a package, or of a
// script, that nothing they call can fail. imported says of a script's name
// whether it is of another file, whether that can, and else which file says so.
func emptyFindings(funcs []emptyAt, imported func(string) (named string, may, is bool)) []arch.Finding {
	byName, mentionedBy := map[string][]int{}, map[string][]int{}
	for i, f := range funcs {
		byName[f.name] = append(byName[f.name], i)
	}
	may := make([]bool, len(funcs))
	var next []int
	fails := func(i int) {
		if !may[i] {
			may[i] = true
			next = append(next, i)
		}
	}
	rests := make([][]string, len(funcs))
	for i, f := range funcs {
		if f.may {
			fails(i)
		}
		for _, h := range f.handed {
			known := len(byName[h]) > 0
			if !known && imported != nil {
				_, _, known = imported(h)
			}
			if !known {
				fails(i) // it is declared nowhere one can look
			}
		}
		for _, m := range f.mentions {
			if len(byName[m]) > 0 {
				mentionedBy[m] = append(mentionedBy[m], i)
			} else if imported != nil {
				named, can, _ := imported(m)
				if can {
					fails(i)
				} else if named != "" {
					rests[i] = append(rests[i], named)
				}
			}
		}
	}
	for len(next) > 0 {
		i := next[len(next)-1]
		next = next[:len(next)-1]
		if funcs[i].name == "" {
			continue
		}
		for _, by := range mentionedBy[funcs[i].name] {
			fails(by)
		}
		delete(mentionedBy, funcs[i].name)
	}
	hits, where := map[string][]rules.Hit{}, map[arch.Place][]arch.Place{}
	var files []string
	for i, f := range funcs {
		if !f.judged || may[i] {
			continue
		}
		if hits[f.file] == nil {
			files = append(files, f.file)
		}
		hits[f.file] = append(hits[f.file], rules.Hit{Kind: "empty_test", Line: f.line, Symbol: f.name, Subject: f.name,
			Note: "neither it nor a helper it calls compares anything: only a crash can fail it"})
		// The helpers it hands itself to are part of the reason.
		reached, had := []int{i}, map[int]bool{i: true}
		for at := 0; at < len(reached) && len(reached) < emptyMost; at++ {
			r := reached[at]
			follow := funcs[r].handed
			if imported != nil {
				follow = funcs[r].mentions
			}
			for _, name := range follow {
				for _, j := range byName[name] {
					if !had[j] {
						had[j] = true
						reached = append(reached, j)
					}
				}
			}
		}
		own := arch.Place{File: f.file, Line: f.line}
		for _, r := range reached {
			if funcs[r].file != f.file {
				where[own] = append(where[own], arch.Place{File: funcs[r].file, Line: funcs[r].line})
			}
			for _, file := range rests[r] {
				where[own] = append(where[own], arch.Place{File: file})
			}
		}
	}
	var out []arch.Finding
	for _, file := range files {
		for _, found := range rules.FindingsOf("tests.empty", file, hits[file]) {
			for _, at := range where[found.Places[0]] {
				if !slices.ContainsFunc(found.Places, func(p arch.Place) bool { return p.File == at.File }) {
					found.Places = append(found.Places, at)
				}
			}
			out = append(out, found)
		}
	}
	return out
}
