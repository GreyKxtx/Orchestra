// Package catalog is the workflows a project can run: its own, the user's,
// and the ones that come with Orchestra. A built-in workflow is a YAML file
// and skills like any other, embedded in the binary, and gives way to a file
// of the same name in .orchestra/workflows/ or ~/.orchestra/workflows/.
package catalog

import (
	"bytes"
	"embed"
	"fmt"
	"path"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/internal/skills"
	"github.com/orchestra/orchestra/internal/workflow"
)

// Pipeline names the built-in Investigator → Coder → Critic workflow, which
// `apply --pipeline` runs.
const Pipeline = "pipeline"

// SourceBuiltIn stands where a workflow or a skill of a file has its path.
const SourceBuiltIn = "built-in"

//go:embed builtin
var files embed.FS

type builtins struct {
	workflows []*workflow.Workflow
	skills    []*skills.Skill
	err       error
}

// builtin reads the embedded files once. TestBuiltIn_Loads keeps them valid,
// so an error here is a broken build.
var builtin = sync.OnceValue(func() (b builtins) {
	entries, err := files.ReadDir("builtin")
	if err != nil {
		return builtins{err: err}
	}
	for _, e := range entries {
		data, err := files.ReadFile(path.Join("builtin", e.Name()))
		if err != nil {
			return builtins{err: err}
		}
		if strings.HasSuffix(e.Name(), ".yaml") {
			w, err := workflow.Parse(SourceBuiltIn, data)
			if err != nil {
				return builtins{err: fmt.Errorf("built-in %s: %w", e.Name(), err)}
			}
			w.BuiltIn = true
			b.workflows = append(b.workflows, w)
			continue
		}
		s, err := skills.Parse(SourceBuiltIn, bytes.NewReader(data))
		if err != nil {
			return builtins{err: fmt.Errorf("built-in %s: %w", e.Name(), err)}
		}
		s.Origin = SourceBuiltIn
		b.skills = append(b.skills, s)
	}
	return b
})

// Discover lists the workflows of the project at root: its own, the user's
// that it does not redefine, then the built-in ones neither redefines.
func Discover(root string) ([]*workflow.Workflow, error) {
	own, err := workflow.Discover(root)
	if err != nil {
		return nil, err
	}
	b := builtin()
	if b.err != nil {
		return nil, b.err
	}
	for _, w := range b.workflows {
		if workflow.Find(own, w.Name) == nil {
			own = append(own, w.Clone())
		}
	}
	return own, nil
}

// Runnable is a workflow with the skills its stages name.
type Runnable struct {
	*workflow.Workflow
	Skills []*skills.Skill
	Refs   map[string]string
}

// MarkersFor is the completion markers of a skill, for workflow.Run.
func (r *Runnable) MarkersFor(skill string) []string {
	if s := skills.Find(r.Skills, skill); s != nil {
		return s.CompletionMarkers
	}
	return nil
}

// Error is a workflow that cannot be run: there is no such workflow, a stage
// names a skill nobody has (NotFound both), or its stages do not add up.
type Error struct {
	NotFound bool
	msg      string
}

func (e *Error) Error() string { return e.msg }

// Load finds the workflow called name and the skills of its stages, and
// refuses one whose stages do not add up before any of them starts.
//
// The skills of the built-in workflows are found here and nowhere else: in
// skills.Discover they would put skill_invoke, and three skills nobody asked
// for, into every project's turns. A skill of the project or the user with
// such a name takes the built-in's place, as a workflow does.
func Load(root, name string) (*Runnable, error) {
	ws, err := Discover(root)
	if err != nil {
		return nil, fmt.Errorf("discover workflows: %w", err)
	}
	r := &Runnable{Workflow: workflow.Find(ws, name)}
	if r.Workflow == nil {
		return nil, &Error{NotFound: true, msg: fmt.Sprintf("workflow %q not found", name)}
	}
	found, err := skills.DiscoverCached(root)
	if err != nil {
		return nil, fmt.Errorf("discover skills: %w", err)
	}
	r.Skills = append(r.Skills, found...)
	for _, s := range builtin().skills {
		if skills.Find(found, s.Name) == nil {
			r.Skills = append(r.Skills, s)
		}
	}
	if r.Refs, err = skills.DiscoverRefs(root); err != nil {
		return nil, fmt.Errorf("discover refs: %w", err)
	}
	for _, stage := range r.Stages {
		if skills.Find(r.Skills, stage.Skill) == nil {
			return nil, &Error{NotFound: true, msg: fmt.Sprintf("workflow %q: stage %q references unknown skill %q (`orchestra skills list` shows the ones there are)", r.Name, stage.ID, stage.Skill)}
		}
	}
	if err := workflow.ValidateAgainstSkills(r.Workflow, r.MarkersFor); err != nil {
		return nil, &Error{msg: err.Error()}
	}
	return r, nil
}
