package projectcheck

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/arch"
)

func (p *project) idOf(from, to string) string { return arch.FindingID(arch.KindBoundary, from, to) }

// What a person has to know of a crossing whose file is gone: every folder it
// may be in, and both ways to settle it.
func TestRun_TheWaysOutForAHeldCrossing(t *testing.T) {
	p := newRepository(t, nil)
	p.write("web/dist/o.js", "")
	p.write("web/p/dist/o.js", "")
	p.write("web/q/build/o.js", "")
	p.write("web/r/build/o.js", "")
	p.wantArch("before", StateProblems, 0)
	p.remove("web/a.ts")
	why := []string{`"web/dist"`, `"web/p/dist"`, `"web/q/build"`, `"web/r/build"`, "web/a.ts → store/s.ts", "--accept", p.idOf("web/a.ts", "store/s.ts"), "without all of these folders"}
	p.wantArch("deleted", StateUnchecked, 0, why...)
	for _, d := range []string{"web/dist", "web/p/dist", "web/q/build", "web/r/build"} {
		p.move(d, "away/"+strings.ReplaceAll(d, "/", "_"))
	}
	p.wantArch("one check without them", StateGood, 1)
	p.move("away/web_dist", "web/dist")
	p.wantArch("and back", StateGood, 0)
}

// A file that moved into the other side is not under the first one any more.
func TestRun_OutputOfTheOtherSideHidesNoCrossing(t *testing.T) {
	p := newRepository(t, nil)
	p.write("store/dist/o.js", "")
	p.wantArch("before", StateProblems, 0)
	p.remove("web/a.ts")
	p.wantArch("deleted", StateGood, 1, `"store/dist"`)
}

func TestAccept_ACrossingOutOfSightIsDropped(t *testing.T) {
	accept := func(p *project, from, to string) {
		p.t.Helper()
		if err := Accept(p.root, p.idOf(from, to), "deleted"); err != nil {
			p.t.Fatal(err)
		}
	}
	back := func(p *project, file string) {
		p.t.Helper()
		p.write(file, usesStore)
		if r := p.wantArch("back", StateProblems, 0); r.Findings[0].Status != arch.StatusNew {
			p.t.Errorf("%+v", r.Findings)
		}
	}
	t.Run("known", func(t *testing.T) {
		p := newRepository(t, nil)
		p.write("web/dist/o.js", "")
		p.wantArch("before", StateProblems, 0)
		p.remove("web/a.ts")
		p.wantArch("deleted", StateUnchecked, 0)
		accept(p, "web/a.ts", "store/s.ts")
		p.wantArch("accepted", StateGood, 0)
		back(p, "web/a.ts")
	})
	t.Run("new", func(t *testing.T) {
		p := newRepository(t, map[string]string{"web/a.ts": "export {}"})
		p.write("web/dist/o.js", "")
		p.wantArch("before", StateGood, 0)
		p.write("web/c.ts", usesStore)
		p.wantArch("a new one", StateProblems, 0)
		p.remove("web/c.ts")
		p.wantArch("deleted", StateUnchecked, 0, p.idOf("web/c.ts", "store/s.ts"))
		accept(p, "web/c.ts", "store/s.ts")
		p.wantArch("accepted", StateGood, 0)
		back(p, "web/c.ts")
	})
	t.Run("in sight", func(t *testing.T) {
		p := newRepository(t, nil)
		p.write("web/dist/o.js", "")
		p.wantArch("before", StateProblems, 0)
		accept(p, "web/a.ts", "store/s.ts")
		if r := p.wantArch("accepted", StateGood, 0); r.Findings[0].Status != arch.StatusAccepted {
			t.Errorf("%+v", r.Findings)
		}
	})
}

// A renamed file is in sight under its new name.
func TestRun_ARenamedFileBesideABuild(t *testing.T) {
	const uses = "package web\n\nimport _ \"m/store\"\n"
	for name, c := range map[string]struct{ from, to, uses, mended string }{
		"a file":                   {"web/a.ts", "web/n.ts", usesStore, "export {}"},
		"a file to another folder": {"web/a.ts", "web/in/a.ts", `import "../../store/s"`, "export {}"},
		"a file of a Go package":   {"web/x.go", "web/y.go", uses, "package web\n"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newRepository(t, map[string]string{"go.mod": "module m\n", "web/w.go": "package web\n", "store/s.go": "package store\n", "web/a.ts": "export {}"})
			p.write(c.from, c.uses)
			p.write("web/dist/o.js", "")
			if name == "a file to another folder" {
				p.write(c.from, usesStore)
			}
			p.wantArch("before", StateProblems, 0)
			p.move(c.from, c.to)
			p.write(c.to, c.uses)
			if r := p.runWith(webNotStore); len(r.Findings) != 1 || strings.Contains(r.of(t, arch.CriterionArch).Why, "--accept") {
				t.Errorf("renamed: %+v", r.Criteria)
			}
			p.write(c.to, c.mended)
			if r := p.runWith(webNotStore); r.of(t, arch.CriterionArch).State != StateGood {
				t.Errorf("mended: %+v", r.Criteria)
			}
		})
	}
	// One new crossing stands for one file that is gone, and an old one for none.
	t.Run("two gone and one new", func(t *testing.T) {
		p := newRepository(t, map[string]string{"web/b.ts": usesStore, "web/k.ts": usesStore})
		p.write("web/dist/o.js", "")
		p.wantArch("before", StateProblems, 0)
		p.move("web/a.ts", "web/n.ts")
		p.remove("web/b.ts")
		p.wantArch("after", StateProblems, 1, "--accept")
	})
}

// The folder of a virtual environment ignores itself.
func TestRun_AnOutputThatIgnoresItself(t *testing.T) {
	p := newRepository(t, map[string]string{"web/a.ts": "export {}", ".gitignore": ""})
	p.write("web/.venv/lib/o.py", "")
	p.wantArch("not yet", StateUnchecked, 0, `"web/.venv"`)
	p.write("web/.venv/.gitignore", "# made by a tool\n*\n")
	p.wantArch("ignores itself", StateGood, 0, `"web/.venv"`)
	p.write("web/.venv/.gitignore", "*\n!own.py\n")
	p.write("web/.venv/own.py", "")
	p.wantArch("but for one", StateUnchecked, 0, `"web/.venv"`)
	p.write("web/.venv/.gitignore", "*\n")
	p.git("", "add", "-f", "web/.venv/own.py")
	p.wantArch("one is tracked", StateUnchecked, 0, `"web/.venv"`)
}

func TestRun_NoAnswerInTimeIsSaid(t *testing.T) {
	was := gitWait
	defer func() { gitWait = was }()
	p := newRepository(t, map[string]string{"web/a.ts": "export {}"})
	p.write("web/dist/o.js", "")
	gitWait = time.Nanosecond
	p.wantArch("late", StateUnchecked, 0, `"web/dist"`, "in time")
	gitWait = was
	if r := p.wantArch("in time", StateGood, 0); slices.ContainsFunc(r.Criteria, func(c Criterion) bool { return strings.Contains(c.Why, "in time") }) {
		t.Errorf("%+v", r.Criteria)
	}
}

// Which file a new name belongs to.
func TestRun_ARenameIsMatchedToItsOwnFile(t *testing.T) {
	t.Run("not across boundaries", func(t *testing.T) {
		p := newRepository(t, map[string]string{"api/b.ts": "export {}"})
		p.write("web/dist/o.js", "")
		rules := arch.Rules{Deny: []arch.Boundary{{From: "web", To: "store"}, {From: "api", To: "store"}}}
		p.runWith(rules)
		p.move("web/a.ts", "web/build/a.ts")
		p.write("api/c.ts", usesStore)
		r := p.runWith(rules)
		if why := r.of(t, arch.CriterionArch).Why; len(r.Fixed) != 0 || !strings.Contains(why, "web/a.ts → store/s.ts") {
			t.Errorf("fixed %+v, %s", r.Fixed, why)
		}
	})
	for name, uses := range map[string][2]string{
		"by a like name":     {"web/k.ts", "web/k2.ts"},
		"by the same name":   {"web/k.ts", "web/in/k.ts"},
		"by the same folder": {"web/in/k.ts", "web/in/z.ts"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newRepository(t, map[string]string{uses[0]: `import "~store/s"`, "tsconfig.json": `{"compilerOptions":{"baseUrl":".","paths":{"~store/*":["store/*"]}}}`})
			p.wantArch("before", StateProblems, 0)
			p.move("web/a.ts", "web/build/a.ts")
			p.move(uses[0], uses[1])
			r := p.wantArch("after", StateProblems, 1, "web/a.ts → store/s.ts (")
			if len(r.Fixed) == 1 && r.Fixed[0].Subject != uses[0]+" → store/s.ts" {
				t.Errorf("%+v", r.Fixed)
			}
		})
	}
}

// The model is told what is unchecked, but not at length, nor how to settle it.
func TestBriefOf_AHeldCrossing(t *testing.T) {
	p := newRepository(t, nil)
	for _, d := range []string{"1", "2", "3", "4", "5", "6", "7"} {
		p.write("web/"+d+"/dist/o.js", "")
	}
	p.wantArch("before", StateProblems, 0)
	p.remove("web/a.ts")
	r := p.wantArch("deleted", StateUnchecked, 0, `"web/1/dist"`, `"web/7/dist"`, "--accept")
	said := BriefOf(r, arch.CriterionArch, 5).State[0]
	for _, w := range []string{"web/a.ts → store/s.ts", `"web/5/dist"`, "and 2 more", "only the person"} {
		if !strings.Contains(said, w) {
			t.Errorf("no %s in %s", w, said)
		}
	}
	for _, w := range []string{"--accept", "orchestra check", `"web/6/dist"`, p.idOf("web/a.ts", "store/s.ts")} {
		if strings.Contains(said, w) {
			t.Errorf("%s in %s", w, said)
		}
	}
}
