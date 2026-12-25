package plan

import (
	"strings"

	"github.com/orchestra/orchestra/internal/playbooks"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// OrchestraStateRelPath is the Lead scratchpad file (relative to project root).
const OrchestraStateRelPath = ".orchestra/state.md"

// OrchestraDeptsRelDir holds department-instance scratchpads (spec §5.8),
// one .md file per instance (frontend.md, frontend@web.md).
const OrchestraDeptsRelDir = ".orchestra/depts/"

// IsOrchestraLeadWritablePath reports paths the orchestra Lead may write with
// write and edit: plans and local playbook overlays. state.md and the
// department scratchpads are the runtime's, changed through
// update_working_state; the contract artifact it owns is granted by its
// ownership (contract.OwnedBy).
func IsOrchestraLeadWritablePath(path, assignedPlan string) bool {
	if IsWritablePath(path, assignedPlan) {
		return true
	}
	_, ok := playbooks.ParseLocalOverlayPath(NormalizeRelPath(path))
	return ok
}

// IsRuntimeOwnedPath reports one of the records every project has
// (BuiltinRecords).
func IsRuntimeOwnedPath(path string) bool {
	_, ok := BuiltinRecords().Owns(path)
	return ok
}

// HoldsRuntimeOwnedPath reports a path that is one of those records or a
// directory above one: deleting or renaming it takes the records with it.
func HoldsRuntimeOwnedPath(path string) bool {
	_, ok := BuiltinRecords().HoldsOwned(path)
	return ok
}

// Dept Lead (architecture subagent) L2 surface (spec §6.1): per-dept
// playbooks and epic specs. conventions.md (L1) stays with the Docs Lead.
const (
	OrchestraPlaybooksRelDir = ".orchestra/playbooks/"
	OrchestraConventionsRel  = ".orchestra/playbooks/conventions.md"
	OrchestraSpecsRelDir     = ".orchestra/specs/"
)

// IsConventionsPath reports the L1 conventions, by any name a file system
// takes for them.
func IsConventionsPath(path string) bool {
	return fsutil.CanonicalPath(path) == OrchestraConventionsRel
}

// IsDeptLeadWritablePath reports paths an architecture-mode Dept Lead may
// write: plan files, its L2 playbook `.orchestra/playbooks/{dept}.md`
// (never conventions.md — that is the Docs Lead's L1), and Brief/ТЗ files
// under `.orchestra/specs/`.
func IsDeptLeadWritablePath(path, assignedPlan string) bool {
	if IsWritablePath(path, assignedPlan) {
		return true
	}
	p := NormalizeRelPath(path)
	if strings.HasPrefix(p, OrchestraSpecsRelDir) && p != strings.TrimSuffix(OrchestraSpecsRelDir, "/") {
		return true
	}
	if IsConventionsPath(p) {
		return false
	}
	if _, ok := playbooks.ParseLocalOverlayPath(p); ok {
		return true
	}
	return strings.HasPrefix(p, OrchestraPlaybooksRelDir) && strings.HasSuffix(p, ".md") &&
		!strings.Contains(strings.TrimPrefix(p, OrchestraPlaybooksRelDir), "/")
}
