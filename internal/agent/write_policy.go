package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/orchestra/orchestra/internal/agent/guard"

	"github.com/orchestra/orchestra/internal/contract"
	"github.com/orchestra/orchestra/internal/plan"
	"github.com/orchestra/orchestra/internal/roles"
	"github.com/orchestra/orchestra/internal/tools/toolpath"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// modeSpec returns the registry entry of the agent's mode. A mode outside the
// registry — "" or a custom agent's name — runs with build's tools, and so
// with build's write policy.
func (a *Agent) modeSpec() roles.Spec {
	if spec, ok := roles.Lookup(string(a.opts.Mode)); ok {
		return spec
	}
	spec, _ := roles.Lookup(string(ModeBuild))
	return spec
}

// fileChangingTools change files, or run a skill that may. A read-only mode
// refuses all of them.
var fileChangingTools = map[string]bool{
	"write": true, "edit": true, "fs.delete": true, "fs.rename": true,
	"ast_rename": true, "lsp.rename": true, "skill_invoke": true,
}

// writeScopeRefusal applies the mode's write policy (roles.Spec.Write) to a
// call: a read-only mode refuses whatever changes files, and a scoped mode
// refuses write and edit outside its scope. The final answer's patches meet
// the same scopes through finalPatchRefusal.
func (a *Agent) writeScopeRefusal(name string, input json.RawMessage) error {
	spec := a.modeSpec()
	if spec.NoExec && name == "bash" {
		return fmt.Errorf("%s mode is read-only", a.modeLabel())
	}
	if spec.ReadOnly() {
		if fileChangingTools[name] {
			return readOnlyRefusal(a.modeLabel(), spec)
		}
		return nil
	}
	if err := a.runtimeOwnedCallRefusal(name, input); err != nil {
		return err
	}
	if name != "write" && name != "edit" {
		return nil
	}
	switch spec.Write {
	case roles.WritePlan, roles.WriteOrchestraLead, roles.WriteDeptLead:
		if !a.leadWritablePath(guard.ExtractWriteOrEditPath(input)) {
			return a.leadScopeRefusal(spec)
		}
		if err := a.checkDeptPlaybookNarrowing(input); err != nil {
			return err
		}
		return a.checkLocalPlaybookOverlayGate(name, input)
	case roles.WriteTargets:
		return a.checkWorkerEditScope(name, input)
	case roles.WriteProduct:
		return a.checkProductEditScope(name, input)
	case roles.WriteDocs:
		return a.checkDocsEditScope(name, input)
	}
	return nil
}

func readOnlyRefusal(label string, spec roles.Spec) error {
	if spec.Tools.Caps {
		return fmt.Errorf("%s mode is read-only (bash allowed for verification commands)", label)
	}
	return fmt.Errorf("%s mode is read-only", label)
}

// leadScopeRefusal refuses a write outside a planning mode's documents.
//
// A refusal that names only where writes ARE allowed answers a question the
// model did not ask. It wanted this file changed, and being told it may write
// to .orchestra/plans/*.md instead leaves it with nowhere to go — so it calls
// write again, and again, until the denied-repeat breaker ends the turn with
// nothing done. That is measured, not supposed: an orchestra run against a
// local model spent every one of its steps this way.
//
// So each of these says what to do with the file as well as what not to do.
// The route is in the system prompt already; the point is that it is here too,
// at the moment of the refusal.
func (a *Agent) leadScopeRefusal(spec roles.Spec) error {
	label := "plan mode"
	scope := fmt.Sprintf("%s or .orchestra/plans/*.md", a.effectivePlanPath())
	nextStep := ""
	switch spec.Write {
	case roles.WriteOrchestraLead:
		label = "orchestra lead"
		scope = fmt.Sprintf("%s, .orchestra/plans/*.md, .orchestra/playbooks/local/{dept}.md%s (state.md and .orchestra/depts/*.md through update_working_state)",
			a.effectivePlanPath(), ownedArtifactsScope(contract.OwnerOrchestrator))
		nextStep = ". To change this file, delegate it: task(subagent_type=\"worker\", prompt=\"…\") — the worker edits, you do not"
	case roles.WritePlan:
		nextStep = ". Plan mode does not edit; describe the change in the plan, and it is applied after you plan_exit"
	case roles.WriteDeptLead:
		label = "architecture mode"
		scope = fmt.Sprintf("%s, .orchestra/plans/*.md, .orchestra/playbooks/{dept}.md, .orchestra/playbooks/local/{dept}.md (decision_ref required), .orchestra/specs/** (not conventions.md)%s",
			a.effectivePlanPath(), ownedArtifactsScope(deptType(a.opts.Dept)))
	}
	return fmt.Errorf("%s: writes are allowed only to %s%s", label, scope, nextStep)
}

// runtimeOwnedCallRefusal refuses, in every mode, a call that would change one
// of the records only their own tools change (tools.Runner.Records), or take
// away or bring in a value of a file that is protected the same way. What write
// and edit do to such a value is seen in the text they leave
// (tools.ResultCheck).
func (a *Agent) runtimeOwnedCallRefusal(name string, input json.RawMessage) error {
	switch name {
	case "write", "edit", "ast_rename":
		return a.runtimeOwnedWriteRefusal(guard.ExtractWriteOrEditPath(input))
	case "fs.delete", "fs.rename":
		a.tools.RefreshRecords() // in a turn that applies, the disk changes with this call
		records, err := a.tools.PlacedRecords()
		if err != nil {
			return err
		}
		var req struct {
			Path    string `json:"path"`
			NewPath string `json:"new_path"`
		}
		_ = json.Unmarshal(input, &req)
		// A folder of records is a record's place, there yet or not: what is
		// renamed onto it brings its files under their names.
		for _, p := range []string{req.Path, req.NewPath} {
			if err := a.runtimeOwnedRefusal(p, records.HoldsOwned); err != nil {
				return err
			}
		}
		return a.ownedValueMoveRefusal(records, req.Path, req.NewPath)
	}
	return nil
}

// runtimeOwnedWriteRefusal refuses a change to the text of a record.
func (a *Agent) runtimeOwnedWriteRefusal(path string) error {
	records, err := a.tools.PlacedRecords()
	if err != nil {
		return err
	}
	return a.runtimeOwnedRefusal(path, records.Owns)
}

// ownedValueMoveRefusal refuses to delete or rename a file with a protected
// value in it, and to rename one that has such a value onto the file's name.
func (a *Agent) ownedValueMoveRefusal(records plan.Records, src, dst string) error {
	refuse := func(file, before, after string) error {
		v, changed, err := records.ChangedValue(file, before, after)
		if err != nil {
			return err
		}
		if changed {
			return fmt.Errorf("%s holds %s, which goes neither away nor in with the file: %s", file, strings.Join(v.Key, "."), v.Route)
		}
		return nil
	}
	for _, name := range a.namesOf(src) {
		for _, v := range records.ValuesUnder(name) {
			for _, file := range []string{path.Join(name, v.Below), v.File} {
				text, err := a.textInView(file)
				if err == nil {
					err = refuse(v.File, text, "")
				}
				if err != nil {
					return err
				}
			}
		}
	}
	from, ok := a.projectRel(src)
	if !ok {
		return nil // outside the project: the runner refuses it
	}
	for _, name := range a.namesOf(dst) {
		for _, v := range records.ValuesUnder(name) {
			text, err := a.textInView(path.Join(from, v.Below))
			if err == nil {
				err = refuse(v.File, "", text)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// textInView is the file as the agent sees it, "" where there is none. A file
// that cannot be read is an error: what is in it is unknown.
func (a *Agent) textInView(rel string) (string, error) {
	b, err := a.tools.View(a.staging()).ReadFile(rel)
	if err == nil {
		return string(b), nil
	}
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return "", nil
	}
	if info, statErr := os.Stat(filepath.Join(a.tools.WorkspaceRoot(), filepath.FromSlash(rel))); statErr == nil && info.IsDir() {
		return "", nil
	}
	return "", fmt.Errorf("%s may hold a protected setting and cannot be read: %w", rel, err)
}

// projectRel is a call's path relative to the project, spelled as the file tools
// spell it; false for none and for one they refuse.
func (a *Agent) projectRel(p string) (string, bool) {
	if a.tools == nil || strings.TrimSpace(p) == "" {
		return "", false
	}
	_, rel, err := toolpath.ResolveWorkspacePath(a.tools.WorkspaceRoot(), p)
	return rel, err == nil
}

// namesOf is a call's path in the project by every name it may be known under:
// as it is written, as the file tools spell it, and as the path of what it leads
// to.
func (a *Agent) namesOf(p string) []string {
	written := strings.TrimSpace(p)
	if written == "" {
		return nil
	}
	if filepath.IsAbs(written) && a.tools != nil {
		if r, err := filepath.Rel(a.tools.WorkspaceRoot(), written); err == nil {
			written = r
		}
	}
	names := []string{filepath.ToSlash(written)}
	add := func(name string, ok bool) {
		if ok && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	add(a.projectRel(p))
	add(a.realPath(p))
	return names
}

// runtimeOwnedRefusal refuses a change to a repository's .git, and to one of
// the records owned knows. The records change only through the tools that keep
// their rules. state.md written with write skipped every one of them: the
// phase-transition guard, and the
// waivers and runtime fields kept from the file, so a Lead could grant itself
// the user's waivers and walk the delivery gate. A decision log the model
// writes is a user approval it gave itself (dept playbooks check it), and an
// EPOCH.yaml it writes is a contract nobody froze.
func (a *Agent) runtimeOwnedRefusal(path string, owned func(string) (plan.Record, bool)) error {
	names := a.namesOf(path)
	if slices.ContainsFunc(names, fsutil.IsGitPath) {
		return fmt.Errorf("%s is git's own store: what is written there runs with the next git command. Use git (the git tools, or bash) for what you need, or ask the user", plan.NormalizeRelPath(names[0]))
	}
	for _, name := range names {
		if rec, ok := owned(name); ok {
			return fmt.Errorf("%s is the runtime's record, not a file to write: %s", plan.NormalizeRelPath(name), rec.Route)
		}
	}
	return nil
}

// leadsTo reports a path that is one of those, by the name it is given or by
// the file it leads to: a link, or the short name Windows keeps beside a long
// one (DECISI~1.MD), says nothing of what is behind it. It is for what a role
// may not touch; what it may is told by the name alone.
func (a *Agent) leadsTo(path string, those func(string) bool) bool {
	if those(path) {
		return true
	}
	real, ok := a.realPath(path)
	return ok && those(real)
}

// realPath is path relative to the workspace, links and short names resolved.
func (a *Agent) realPath(path string) (string, bool) {
	if a.tools == nil {
		return "", false
	}
	real, err := toolpath.RealRel(a.tools.WorkspaceRoot(), path)
	return real, err == nil
}

// ownedArtifactsScope lists, for a refusal, the contract artifacts owner may
// write.
func ownedArtifactsScope(owner string) string {
	var names []string
	for _, name := range contract.RequiredArtifacts {
		if contract.OwnedBy(contract.DirRel+"/"+name, owner) {
			names = append(names, contract.DirRel+"/"+name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return ", " + strings.Join(names, ", ") + " (the contract your role owns)"
}

// deptType strips a department instance suffix: backend@api → backend, the
// owner name in contract.DefaultOwners.
func deptType(dept string) string {
	dept = strings.TrimSpace(dept)
	if i := strings.Index(dept, "@"); i > 0 {
		return dept[:i]
	}
	return dept
}
