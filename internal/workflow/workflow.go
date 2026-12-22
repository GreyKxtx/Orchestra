// Package workflow orchestrates multi-stage agent pipelines defined as
// YAML files in .orchestra/workflows/. Each stage invokes a named skill,
// captures its final output, and feeds it forward into downstream stages
// via {stage.output} substitution. Loops on completion markers (e.g.
// plan verifier re-routing back to planner on `## ISSUES FOUND`) are
// first-class.
//
// It is the one mechanism for work in a fixed order; work whose shape the
// model decides as it goes belongs to internal/tasks. A stage is a skill, run
// by skillrun. internal/workflow/catalog finds a project's workflows, the ones
// built into the program (apply --pipeline) among them.
package workflow

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Workflow is one parsed yaml definition.
type Workflow struct {
	Name        string  `yaml:"name"`
	Description string  `yaml:"description,omitempty"`
	Stages      []Stage `yaml:"stages"`

	// Apply says when a run that applies writes what its stages did. Empty:
	// as they go, so that a later stage finds the files on disk — to build
	// them, to commit them. ApplyAtEnd: once, after the last stage, and not at
	// all when the workflow fails. Over RPC every workflow applies at its end.
	Apply string `yaml:"apply,omitempty"`

	// Source is the absolute file path the workflow was loaded from, or what
	// the catalog calls one that has no file.
	Source string `yaml:"-"`
	// BuiltIn: the workflow comes with the program.
	BuiltIn bool `yaml:"-"`
}

// ApplyAtEnd is the one value of Workflow.Apply.
const ApplyAtEnd = "at_end"

// Clone is a copy whose stages are its own to change.
func (w *Workflow) Clone() *Workflow {
	c := *w
	c.Stages = append([]Stage(nil), w.Stages...)
	return &c
}

// Stage is one node in the workflow DAG.
type Stage struct {
	// ID is the unique stage identifier referenced by other stages via
	// depends_on and inputs substitution. Must be unique within a workflow.
	ID string `yaml:"id"`

	// Skill is the skill name to invoke (must resolve via skills.Find).
	Skill string `yaml:"skill"`

	// DependsOn lists stage IDs that must complete before this one starts.
	// Used for topological ordering and the {ID.output} substitution scope.
	DependsOn []string `yaml:"depends_on,omitempty"`

	// Inputs are the parts of the user query handed to the skill, a blank line
	// apart, with $ARGUMENTS, {ID.output} and the other references of
	// stageInputs filled in. One whose references are all empty is left out.
	Inputs []string `yaml:"inputs,omitempty"`

	// Parallel, when > 1, runs this stage N times concurrently with the same
	// inputs. Outputs are joined with separator lines for downstream stages.
	Parallel int `yaml:"parallel,omitempty"`

	// MaxSteps is the step limit of the stage's child; 0 is the project's
	// agent.max_steps. A child that reaches it has not finished, and fails the
	// stage.
	MaxSteps int `yaml:"max_steps,omitempty"`

	// LoopUntilMarker, when non-empty, re-runs the stage (or the stage
	// specified by OnMarker mapping) until the marker appears in the output
	// or MaxAttempts is exhausted.
	LoopUntilMarker string `yaml:"loop_until_marker,omitempty"`

	// OnMarker maps a marker → action when LoopUntilMarker is set but the
	// stage emitted a different marker. Actions:
	//   "redo:<stage_id>"  → re-run that earlier stage with updated inputs
	//   "fail"             → abort the whole workflow with that marker as reason
	// When unset and a non-loop_until marker is seen, defaults to "fail".
	OnMarker map[string]string `yaml:"on_marker,omitempty"`

	// MaxAttempts caps how often the stage runs, whether it loops on itself or
	// sends an earlier stage back (redo). Default 3 when LoopUntilMarker set.
	MaxAttempts int `yaml:"max_attempts,omitempty"`

	// Verdict: the stage is a review. Its answer is read as accept or reject
	// (readVerdict), which gives it the marker VerdictAccepted or
	// VerdictRejected and, as its output, what the answer had to say.
	Verdict bool `yaml:"verdict,omitempty"`

	// OnExhausted says how the stage ends when MaxAttempts are used up and
	// LoopUntilMarker has not appeared: "fail" (the default) aborts the
	// workflow, "accept" goes on with the last attempt's output.
	OnExhausted string `yaml:"on_exhausted,omitempty"`
}

// The values of Stage.OnExhausted.
const (
	OnExhaustedFail   = "fail"
	OnExhaustedAccept = "accept"
)

// Load reads a yaml workflow from disk and validates its shape. The returned
// workflow's Source is set to the absolute path.
func Load(path string) (*Workflow, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("workflow: abs %s: %w", path, err)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf("workflow: read %s: %w", abs, err)
	}
	return Parse(abs, data)
}

// Parse reads a workflow from data and validates its shape. source is where
// data came from, and names a workflow that does not name itself.
func Parse(source string, data []byte) (*Workflow, error) {
	var w Workflow
	if err := yaml.Unmarshal(data, &w); err != nil {
		return nil, fmt.Errorf("workflow: parse %s: %w", source, err)
	}
	w.Source = source
	if w.Name == "" {
		// Fall back to filename without extension so workflows that omit
		// the field still get a stable id for logging.
		w.Name = strings.TrimSuffix(filepath.Base(source), filepath.Ext(source))
	}
	if err := Validate(&w); err != nil {
		return nil, err
	}
	return &w, nil
}

// Validate checks structural invariants: unique stage ids, valid depends_on
// references, no cycles, on_marker actions reference existing stages.
// Returns an error describing the first problem found.
func Validate(w *Workflow) error {
	if w.Name == "" {
		return fmt.Errorf("workflow: name is empty")
	}
	if len(w.Stages) == 0 {
		return fmt.Errorf("workflow %q: no stages", w.Name)
	}
	if w.Apply != "" && w.Apply != ApplyAtEnd {
		return fmt.Errorf("workflow %q: unknown apply %q (expected %s)", w.Name, w.Apply, ApplyAtEnd)
	}
	seen := make(map[string]bool, len(w.Stages))
	for i, s := range w.Stages {
		if s.ID == "" {
			return fmt.Errorf("workflow %q: stage[%d] has empty id", w.Name, i)
		}
		if seen[s.ID] {
			return fmt.Errorf("workflow %q: duplicate stage id %q", w.Name, s.ID)
		}
		seen[s.ID] = true
		if s.Skill == "" {
			return fmt.Errorf("workflow %q: stage %q has empty skill", w.Name, s.ID)
		}
		if s.Parallel < 0 {
			return fmt.Errorf("workflow %q: stage %q: parallel must be >= 0", w.Name, s.ID)
		}
		if err := validateVerdict(s); err != nil {
			return fmt.Errorf("workflow %q: stage %q: %w", w.Name, s.ID, err)
		}
		if s.MaxSteps < 0 {
			return fmt.Errorf("workflow %q: stage %q: max_steps must be >= 0", w.Name, s.ID)
		}
		if s.MaxAttempts < 0 {
			return fmt.Errorf("workflow %q: stage %q: max_attempts must be >= 0", w.Name, s.ID)
		}
		switch s.OnExhausted {
		case "", OnExhaustedFail, OnExhaustedAccept:
		default:
			return fmt.Errorf("workflow %q: stage %q: unknown on_exhausted %q (expected fail or accept)", w.Name, s.ID, s.OnExhausted)
		}
		if s.OnExhausted != "" && s.LoopUntilMarker == "" {
			return fmt.Errorf("workflow %q: stage %q: on_exhausted needs loop_until_marker: a stage that does not loop has no attempts to run out of", w.Name, s.ID)
		}
	}
	// depends_on references must exist.
	for _, s := range w.Stages {
		for _, dep := range s.DependsOn {
			if !seen[dep] {
				return fmt.Errorf("workflow %q: stage %q depends_on unknown stage %q", w.Name, s.ID, dep)
			}
			if dep == s.ID {
				return fmt.Errorf("workflow %q: stage %q depends_on itself", w.Name, s.ID)
			}
		}
		// on_marker "redo:<id>" must reference an existing stage.
		for marker, action := range s.OnMarker {
			if strings.HasPrefix(action, "redo:") {
				target := strings.TrimPrefix(action, "redo:")
				if !seen[target] {
					return fmt.Errorf("workflow %q: stage %q on_marker[%q]=redo:%s references unknown stage", w.Name, s.ID, marker, target)
				}
			} else if action != "fail" {
				return fmt.Errorf("workflow %q: stage %q on_marker[%q]: unknown action %q (expected redo:<id> or fail)", w.Name, s.ID, marker, action)
			}
		}
	}
	// Cycle check via topological sort.
	if _, err := TopoSort(w); err != nil {
		return err
	}
	return nil
}

// ValidateAgainstSkills cross-checks a workflow against the resolved skill
// catalogue. It assumes `Validate(w)` already passed. `markersFor(skillName)`
// returns the skill's completion markers, or nil when the skill is unknown
// (caller should have rejected unknown skills upstream).
//
// Rejects:
//   - any stage with `loop_until_marker` set whose referenced skill exposes
//     no CompletionMarkers — such a stage would loop until `max_attempts`
//     and then fail, wasting LLM budget on a guaranteed dead-end. A verdict
//     stage gets its markers from the workflow, not from the skill.
func ValidateAgainstSkills(w *Workflow, markersFor func(skillName string) []string) error {
	for _, s := range w.Stages {
		if s.LoopUntilMarker == "" || s.Verdict {
			continue
		}
		markers := markersFor(s.Skill)
		if len(markers) == 0 {
			return fmt.Errorf("workflow %q: stage %q has loop_until_marker=%q but skill %q exposes no completion_markers — the loop can never satisfy its exit condition",
				w.Name, s.ID, s.LoopUntilMarker, s.Skill)
		}
	}
	return nil
}

// TopoSort returns stage IDs in dependency order. Errors out on cycles.
func TopoSort(w *Workflow) ([]string, error) {
	indeg := make(map[string]int, len(w.Stages))
	successors := make(map[string][]string, len(w.Stages))
	byID := make(map[string]*Stage, len(w.Stages))
	for i := range w.Stages {
		s := &w.Stages[i]
		byID[s.ID] = s
		indeg[s.ID] = len(s.DependsOn)
		for _, dep := range s.DependsOn {
			successors[dep] = append(successors[dep], s.ID)
		}
	}
	// Kahn's algorithm. Process ids in deterministic order so that
	// multi-root workflows produce stable output.
	var ready []string
	for id, d := range indeg {
		if d == 0 {
			ready = append(ready, id)
		}
	}
	sort.Strings(ready)
	out := make([]string, 0, len(w.Stages))
	for len(ready) > 0 {
		next := ready[0]
		ready = ready[1:]
		out = append(out, next)
		// Append newly-ready successors in sorted order.
		var newly []string
		for _, succ := range successors[next] {
			indeg[succ]--
			if indeg[succ] == 0 {
				newly = append(newly, succ)
			}
		}
		sort.Strings(newly)
		ready = append(ready, newly...)
	}
	if len(out) != len(w.Stages) {
		return nil, fmt.Errorf("workflow %q: cycle detected in stage dependencies", w.Name)
	}
	return out, nil
}

// Discover walks the standard workflow locations (project then user) and
// returns the merged list. Project workflows override user workflows with
// the same name. Returns an empty slice when no directories exist.
func Discover(projectRoot string) ([]*Workflow, error) {
	dirs := []string{filepath.Join(projectRoot, ".orchestra", "workflows")}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".orchestra", "workflows"))
	}

	byName := make(map[string]*Workflow)
	order := []string{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			ext := strings.ToLower(filepath.Ext(name))
			if ext != ".yaml" && ext != ".yml" {
				continue
			}
			w, err := Load(filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			if _, exists := byName[w.Name]; !exists {
				order = append(order, w.Name)
			}
			// First write wins (project before user) — matches skills precedence.
			if _, exists := byName[w.Name]; !exists {
				byName[w.Name] = w
			}
		}
	}
	out := make([]*Workflow, 0, len(byName))
	for _, n := range order {
		out = append(out, byName[n])
	}
	return out, nil
}

// Find returns the workflow with the given name from the list, or nil.
func Find(workflows []*Workflow, name string) *Workflow {
	for _, w := range workflows {
		if w.Name == name {
			return w
		}
	}
	return nil
}
