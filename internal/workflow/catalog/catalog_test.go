package catalog

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/skills"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/workflow"
	"github.com/orchestra/orchestra/llm"
)

// project is a project and a home with nothing in them.
func project(t *testing.T) (root, home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return t.TempDir(), home
}

func write(t *testing.T, file, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBuiltIn_Loads(t *testing.T) {
	root, _ := project(t)
	r, err := Load(root, Pipeline)
	if err != nil {
		t.Fatal(err)
	}
	if !r.BuiltIn || r.Source != SourceBuiltIn {
		t.Errorf("built in %v, source %q", r.BuiltIn, r.Source)
	}
	var ids []string
	for _, s := range r.Stages {
		ids = append(ids, s.ID)
	}
	if strings.Join(ids, " ") != "investigator coder critic" {
		t.Errorf("stages = %v", ids)
	}
	if r.Apply != workflow.ApplyAtEnd {
		t.Errorf("apply = %q: the coder would write to disk before the critic has looked", r.Apply)
	}
}

// The investigator and the critic are offered what the registry says those
// two may use; the coder names no tools and has build's.
func TestBuiltIn_ToolLists(t *testing.T) {
	root, _ := project(t)
	r, err := Load(root, Pipeline)
	if err != nil {
		t.Fatal(err)
	}
	names := func(defs []llm.ToolDef) string {
		var out []string
		for _, d := range defs {
			out = append(out, d.Function.Name)
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	for skill, want := range map[string][]llm.ToolDef{
		"pipeline-investigator": tools.ListToolsForInvestigator(),
		"pipeline-critic":       tools.ListToolsForChild(),
	} {
		defs, err := tools.ResolveToolNamesWithPolicy(skills.Find(r.Skills, skill).Tools, tools.Capabilities{})
		if err != nil {
			t.Fatal(err)
		}
		if names(defs) != names(want) {
			t.Errorf("%s:\n  %s\nwant\n  %s", skill, names(defs), names(want))
		}
	}
	if coder := skills.Find(r.Skills, "pipeline-coder"); len(coder.Tools) != 0 || coder.Base != skills.BaseBuild {
		t.Errorf("the coder: base %q, tools %v", coder.Base, coder.Tools)
	}
}

// A workflow of the project comes before the user's, the user's before the
// built-in one; the built-in skills are nobody else's business.
func TestDiscover_AFileTakesTheBuiltInsPlace(t *testing.T) {
	root, home := project(t)
	list := func() map[string]*workflow.Workflow {
		t.Helper()
		ws, err := Discover(root)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]*workflow.Workflow{}
		for _, w := range ws {
			if out[w.Name] != nil {
				t.Errorf("%s is listed twice", w.Name)
			}
			out[w.Name] = w
		}
		return out
	}
	if w := list()[Pipeline]; w == nil || !w.BuiltIn {
		t.Fatalf("the built-in pipeline is not listed: %+v", w)
	}
	if ss, err := skills.Discover(root); err != nil || len(ss) != 0 {
		t.Errorf("skills = %v, %v: a project without skills got some", ss, err)
	}

	const own = "name: pipeline\ndescription: ours\nstages:\n  - id: only\n    skill: pipeline-coder\n"
	users := filepath.Join(home, ".orchestra", "workflows", "pipeline.yaml")
	write(t, users, own)
	if w := list()[Pipeline]; w.BuiltIn || w.Source != users {
		t.Errorf("the user's file does not win: %+v", w)
	}
	projects := filepath.Join(root, ".orchestra", "workflows", "pipeline.yml")
	write(t, projects, own)
	if w := list()[Pipeline]; w.BuiltIn || w.Source != projects {
		t.Errorf("the project's file does not win: %+v", w)
	}

	// Its stages may still name the built-in skills, unless the project has
	// one of that name.
	r, err := Load(root, Pipeline)
	if err != nil {
		t.Fatal(err)
	}
	if s := skills.Find(r.Skills, "pipeline-coder"); s.Origin != SourceBuiltIn {
		t.Errorf("origin = %q", s.Origin)
	}
	root, _ = project(t) // the skills of a project are read once per process
	write(t, filepath.Join(root, ".orchestra", "skills", "pipeline-coder.md"), "---\nname: pipeline-coder\ndescription: ours\n---\nCode.\n")
	if r, err = Load(root, Pipeline); err != nil {
		t.Fatal(err)
	}
	if s := skills.Find(r.Skills, "pipeline-coder"); s.Origin != skills.OriginProject {
		t.Errorf("origin = %q, want the project's skill", s.Origin)
	}
}

// A caller may change the workflow it was given — --pipeline-attempts does.
func TestLoad_GivesACopyOfTheBuiltIn(t *testing.T) {
	root, _ := project(t)
	r, err := Load(root, Pipeline)
	if err != nil {
		t.Fatal(err)
	}
	r.Stages[2].MaxAttempts = 9
	if r, err = Load(root, Pipeline); err != nil || r.Stages[2].MaxAttempts != 2 {
		t.Errorf("max_attempts = %d (%v): the change stayed in the program", r.Stages[2].MaxAttempts, err)
	}
}

func TestLoad_SaysWhatIsMissing(t *testing.T) {
	root, _ := project(t)
	write(t, filepath.Join(root, ".orchestra", "workflows", "w.yaml"), "name: w\nstages:\n  - id: a\n    skill: nobody\n")
	write(t, filepath.Join(root, ".orchestra", "workflows", "loop.yaml"), "name: loop\nstages:\n  - id: a\n    skill: plain\n    loop_until_marker: \"## OK\"\n")
	write(t, filepath.Join(root, ".orchestra", "skills", "plain.md"), "---\nname: plain\ndescription: x\n---\nx\n")
	for name, want := range map[string]struct {
		text     string
		notFound bool
	}{
		"absent": {`workflow "absent" not found`, true},
		"w":      {`unknown skill "nobody"`, true},
		"loop":   {"completion_markers", false},
	} {
		_, err := Load(root, name)
		var e *Error
		if !errors.As(err, &e) || e.NotFound != want.notFound || !strings.Contains(err.Error(), want.text) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
