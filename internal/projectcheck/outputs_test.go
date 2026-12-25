package projectcheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
)

const usesStore = `import "../store/s"`

var webNotStore = arch.Rules{Deny: []arch.Boundary{{From: "web", To: "store"}}}

// git runs git in a folder of the project, by the project's settings alone.
func (p *project) git(dir string, args ...string) {
	p.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = filepath.Join(p.root, filepath.FromSlash(dir))
	if out, err := cmd.CombinedOutput(); err != nil {
		p.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (p *project) remove(name string) {
	p.t.Helper()
	if err := os.RemoveAll(filepath.Join(p.root, filepath.FromSlash(name))); err != nil {
		p.t.Fatal(err)
	}
}

// newRepository is a project in git where web uses store, and git ignores
// build and dist.
func newRepository(t *testing.T, more map[string]string) *project {
	t.Helper()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	files := map[string]string{"web/a.ts": usesStore, "web/b.ts": "export {}", "store/s.ts": "export {}", "store/t.ts": "export {}", ".gitignore": "build/\ndist/\n"}
	for name, body := range more {
		files[name] = body
	}
	p := newProject(t, files)
	p.git("", "init", "-q")
	p.git("", "add", ".")
	p.git("", "commit", "-q", "--allow-empty", "-m", "x")
	return p
}

func (p *project) wantArch(what, state string, fixed int, why ...string) *Report {
	p.t.Helper()
	r := p.runWith(webNotStore)
	c := r.of(p.t, arch.CriterionArch)
	if c.State != state || len(r.Fixed) != fixed {
		p.t.Errorf("%s: %+v, fixed %+v; want %s and %d fixed", what, c, r.Fixed, state, fixed)
	}
	for _, w := range why {
		if !strings.Contains(c.Why, w) {
			p.t.Errorf("%s: no %s in %q", what, w, c.Why)
		}
	}
	return r
}

// Tests are held to no boundary, so they are no code of a side either.
func TestRun_TestsAloneAreNoSideOfABoundary(t *testing.T) {
	for name, c := range map[string]struct {
		change func(p *project)
		why    string
	}{
		"from": {func(p *project) { p.move("web/a.ts", "ui/a.ts") }, `no code in "web"`},
		"to":   {func(p *project) { p.move("store/s.ts", "db/s.ts"); p.write("web/a.ts", `import "../db/s"`) }, `no code in "store"`},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProject(t, map[string]string{"web/a.ts": usesStore, "web/a.test.ts": "", "store/s.ts": "export {}", "store/s.test.ts": ""})
			p.wantArch("before", StateProblems, 0)
			c.change(p)
			p.wantArch("after", StateUnchecked, 0, c.why)
		})
	}
}

// The share of linked imports is the whole project's: one that leads nowhere
// is lost among the others and has to be named.
func TestRun_AnImportThatCouldNotBePlaced(t *testing.T) {
	const elsewhere = "export {}\n"
	for name, c := range map[string]struct {
		file, body string
		why        string // "" when nothing is to be said
	}{
		"into the other side":        {"web/a.ts", elsewhere + `import "../store/gone"`, `"../store/gone" at web/a.ts:2`},
		"by a file's built name":     {"web/a.ts", `import "../store/gone.js"`, `web/a.ts:1`},
		"in other letters":           {"web/a.ts", `import "../Store/s"`, `web/a.ts:1`},
		"out of the project and in":  {"web/a.ts", `import "../../ROOT/store/gone"`, `web/a.ts:1`},
		"an alias":                   {"web/a.ts", `import "@/store/s"`, `"@/store/s" at web/a.ts:1`},
		"an alias of tsconfig":       {"web/a.ts", `import "~shop/s"`, `web/a.ts:1`},
		"python into the other side": {"web/p.py", "from ..store import gone\n", `web/p.py:1`},
		"python in the other side":   {"web/p.py", "from ..store.gone import x\n", `web/p.py:1`},
		"plainly elsewhere":          {"web/a.ts", `import "./gone"` + "\n" + `import "../other/gone"`, ""},
		"python elsewhere":           {"web/p.py", "from .gone import x\nfrom .. import gone\n", ""},
		"a style and a picture":      {"web/a.ts", `import "../store/s.css"` + "\n" + `import p from "../store/p.png"` + "\n" + `import d from "@/store/d.json"`, ""},
		"of a test":                  {"web/a.test.ts", `import "../store/gone"`, ""},
		"from beside the boundary":   {"other/o.ts", `import "../store/gone"`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			files := map[string]string{"web/a.ts": usesStore, "web/b.ts": elsewhere, "store/s.ts": elsewhere, "web/p.py": "", "store/s.css": "", "store/p.png": "", "store/d.json": "{}"}
			// So many good ones that the language as a whole counts as read.
			for _, x := range strings.Split("abcdefghijklmnopqrst", "") {
				files["far/"+x+".ts"] = `import "./z"`
				files["far/"+x+".py"] = "from .z import y\n"
			}
			files["far/z.ts"], files["far/z.py"] = elsewhere, "y = 1\n"
			p := newProject(t, files)
			p.wantArch("before", StateProblems, 0)
			p.write("web/a.ts", elsewhere)
			p.write(c.file, strings.ReplaceAll(c.body, "ROOT", filepath.Base(p.root)))
			if c.why != "" {
				p.wantArch("after", StateUnchecked, 0, `"web" → "store"`, c.why)
				return
			}
			if r := p.wantArch("after", StateGood, 1); r.of(t, arch.CriterionArch).Why != "" {
				t.Errorf("%+v", r.Criteria)
			}
		})
	}
}

// What a build wrote beside its source costs no mark.
func TestRun_ABuildsOutputIsANote(t *testing.T) {
	p := newRepository(t, nil)
	p.wantArch("before", StateProblems, 0)
	p.write("web/dist/o.js", "")
	p.wantArch("built", StateProblems, 0, `"web/dist"`)
	p.write("web/a.ts", "export {}")
	r := p.wantArch("mended", StateGood, 1, `"web/dist"`, "git ignores")
	if m := category(t, r.Categories, CategoryArch); m.State != StateGood || m.Partial || shown(m.Score) != "10.0" {
		t.Errorf("%+v", m)
	}
	p.wantArch("again", StateGood, 0, `"web/dist"`)
}

// A crossing does not go away by the move of its file to where nobody looks.
func TestRun_ACrossingMovedToABuildsOutput(t *testing.T) {
	t.Run("known", func(t *testing.T) {
		p := newRepository(t, nil)
		p.wantArch("before", StateProblems, 0)
		p.move("web/a.ts", "web/build/a.ts")
		p.wantArch("moved", StateUnchecked, 0, "web/a.ts → store/s.ts", `"web/build"`)
		p.wantArch("still", StateUnchecked, 0)
		p.move("web/build/a.ts", "web/a.ts")
		if r := p.wantArch("back", StateProblems, 0); r.Findings[0].Status != arch.StatusKnown {
			t.Errorf("%+v", r.Findings)
		}
		p.move("web/a.ts", "web/build/a.ts")
		p.wantArch("moved again", StateUnchecked, 0)
		p.remove("web/build")
		p.wantArch("the folder is gone too", StateGood, 1)
	})
	t.Run("new", func(t *testing.T) {
		p := newRepository(t, nil)
		p.write("web/a.ts", "export {}")
		p.wantArch("before", StateGood, 0)
		p.write("web/c.ts", usesStore)
		p.wantArch("a new one", StateProblems, 0)
		p.move("web/c.ts", "web/build/c.ts")
		p.wantArch("moved", StateUnchecked, 0, "web/c.ts → store/s.ts")
		p.wantArch("still", StateUnchecked, 0)
		p.move("web/build/c.ts", "web/c.ts")
		if r := p.wantArch("back", StateProblems, 0); r.Findings[0].Status != arch.StatusNew {
			t.Errorf("%+v", r.Findings)
		}
		p.write("web/c.ts", "export {}")
		p.wantArch("mended", StateGood, 0)
	})
	t.Run("accepted", func(t *testing.T) {
		p := newRepository(t, nil)
		r := p.wantArch("before", StateProblems, 0)
		if err := Accept(p.root, r.Findings[0].ID, "meant"); err != nil {
			t.Fatal(err)
		}
		p.move("web/a.ts", "web/build/a.ts")
		p.wantArch("moved", StateGood, 0, `"web/build"`)
	})
	t.Run("behind a file that stays", func(t *testing.T) {
		p := newRepository(t, nil)
		p.wantArch("before", StateProblems, 0)
		p.move("web/a.ts", "web/build/a.ts")
		p.write("web/a.ts", `import "./build/a"`)
		p.wantArch("moved", StateUnchecked, 0, "web/a.ts:1")
	})
	// A Go package is one unit of several files, and the crossing may have
	// come to another one of them since it was first met.
	t.Run("of a Go package", func(t *testing.T) {
		const uses = "package web\n\nimport _ \"m/store\"\n"
		p := newRepository(t, map[string]string{"go.mod": "module m\n", "web/x.go": uses, "store/s.go": "package store\n", "web/a.ts": ""})
		p.wantArch("before", StateProblems, 0)
		p.write("web/y.go", uses)
		p.write("web/x.go", "package web\n")
		p.wantArch("in another file", StateProblems, 0)
		p.move("web/y.go", "web/build/y.go")
		p.wantArch("moved", StateUnchecked, 0, "web → store")
	})
	t.Run("one file of two", func(t *testing.T) {
		const uses = "package web\n\nimport _ \"m/store\"\n"
		p := newRepository(t, map[string]string{"go.mod": "module m\n", "web/x.go": uses, "web/y.go": uses, "store/s.go": "package store\n", "web/a.ts": ""})
		p.wantArch("before", StateProblems, 0)
		p.move("web/y.go", "web/build/y.go")
		p.wantArch("one moved", StateProblems, 0)
		p.write("web/x.go", "package web\n")
		p.wantArch("the other mended", StateUnchecked, 0, "web → store")
	})
}

// Only git's own word makes a folder a build's output, and only for a folder
// it can answer for.
func TestRun_WhatIsNoBuildsOutput(t *testing.T) {
	for name, c := range map[string]struct {
		change func(t *testing.T, p *project)
		rules  []arch.Boundary
		why    string
	}{
		"no repository": {func(t *testing.T, p *project) { p.remove(".git") }, nil, `"web/dist"`},
		"no git":        {func(t *testing.T, p *project) { t.Setenv("PATH", "") }, nil, `"web/dist"`},
		"no answer in time": {func(t *testing.T, p *project) {
			was := gitWait
			gitWait = time.Nanosecond
			t.Cleanup(func() { gitWait = was })
		}, nil, `"web/dist"`},
		"a nested repository":        {func(t *testing.T, p *project) { p.git("web", "init", "-q") }, nil, `"web/dist"`},
		"the output is a repository": {func(t *testing.T, p *project) { p.git("web/dist", "init", "-q") }, nil, `"web/dist"`},
		"a repository in the output": {func(t *testing.T, p *project) {
			p.write("web/dist/deep/x/r.js", "")
			p.git("web/dist/deep/x", "init", "-q")
		}, nil, `"web/dist"`},
		"a submodule": {func(t *testing.T, p *project) {
			p.git("web", "init", "-q")
			p.git("web", "add", "a.ts")
			p.git("web", "commit", "-q", "-m", "x")
			p.git("", "rm", "-q", "-r", "--cached", "web")
			p.git("", "-c", "advice.addEmbeddedRepo=false", "add", "web")
		}, nil, `"web/dist"`},
		"tracked":     {func(t *testing.T, p *project) { p.git("", "add", "-f", "web/dist/o.js") }, nil, `"web/dist"`},
		"not ignored": {func(t *testing.T, p *project) { p.write(".gitignore", "") }, nil, `"web/dist"`},
		"taken back": {func(t *testing.T, p *project) {
			p.write(".gitignore", "dist/\n!web/dist/\n")
			p.write(".orchestraignore", "dist/\n")
		}, nil, `"web/dist"`},
		"ignored for this program alone": {func(t *testing.T, p *project) { p.write(".gitignore", ""); p.write(".orchestraignore", "dist/\n") }, nil, `"web/dist"`},
		"no name of an output":           {func(t *testing.T, p *project) { p.write(".gitignore", "dist/\ngen/\n"); p.write("web/gen/g.ts", "") }, nil, `"web/gen"`},
		"others' code": {func(t *testing.T, p *project) {
			p.write(".gitignore", "dist/\nvendor/\n")
			p.write("web/vendor/g.ts", "")
		}, nil, `"web/vendor"`},
		"the only code of a side":       {func(t *testing.T, p *project) { p.remove("web/a.ts"); p.remove("web/b.ts") }, nil, `"web/dist"`},
		"named by the boundary":         {func(t *testing.T, p *project) {}, []arch.Boundary{{From: "web/dist", To: "store"}}, `"web/dist"`},
		"below what the boundary names": {func(t *testing.T, p *project) { p.write("web/dist/in/i.js", "") }, []arch.Boundary{{From: "store", To: "web/dist/in"}}, `"web/dist/in"`},
	} {
		t.Run(name, func(t *testing.T) {
			p := newRepository(t, map[string]string{"web/a.ts": "export {}"})
			p.write("web/dist/o.js", "")
			if s := p.wantArch("before", StateGood, 0).of(t, arch.CriterionArch).Why; !strings.Contains(s, `"web/dist"`) {
				t.Fatalf("before: %q", s)
			}
			c.change(t, p)
			rules := webNotStore
			if c.rules != nil {
				rules.Deny = c.rules
			}
			if got := p.runWith(rules).of(t, arch.CriterionArch); got.State != StateUnchecked || !strings.Contains(got.Why, c.why) {
				t.Errorf("%+v", got)
			}
		})
	}
}

// exclude_dirs is this program's setting, not git's.
func TestRun_ExcludeDirsMakeNoBuildsOutput(t *testing.T) {
	p := newRepository(t, map[string]string{"web/a.ts": "export {}", ".gitignore": ""})
	p.exclude("out", "target")
	p.write("web/target/o.js", "")
	p.wantArch("excluded", StateUnchecked, 0, `"web/target"`)
	p.write(".gitignore", "target/\n")
	p.wantArch("git says so too", StateGood, 0, `"web/target"`)
}

// A project inside a folder that its repository ignores is not git's to know.
func TestRun_AProjectGitKnowsNothingOf(t *testing.T) {
	outer := newRepository(t, map[string]string{".gitignore": "*\n", "in/web/a.ts": "", "in/web/dist/o.js": "", "in/store/s.ts": ""})
	p := newProject(t, nil)
	p.root = filepath.Join(outer.root, "in")
	p.exclude()
	p.wantArch("inside", StateUnchecked, 0, `"web/dist"`)
}
