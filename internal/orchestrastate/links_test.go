package orchestrastate_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/contract"
	"github.com/orchestra/orchestra/internal/decisions"
	"github.com/orchestra/orchestra/internal/orchestrastate"
	"github.com/orchestra/orchestra/internal/wsview"
	"github.com/orchestra/orchestra/patch/fsutil"
)

const (
	strict      = orchestrastate.EnforcementStrict
	stateRel    = ".orchestra/state.md"
	prdRel      = ".orchestra/product/PRD.md"
	epochRel    = ".orchestra/contract/EPOCH.yaml"
	manifest    = ".orchestra/docs/MANIFEST.md"
	conventions = ".orchestra/playbooks/conventions.md"
)

// The two ways a record leads out: the file itself, or .orchestra as a whole.
var linkModes = []string{"a linked file", "a linked .orchestra"}

func put(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// linkedRecord is a project holding records, of which out resolves outside it
// in the way mode says.
func linkedRecord(t *testing.T, mode, out string, records map[string]string) (root, outside string) {
	t.Helper()
	root, outside = t.TempDir(), t.TempDir()
	if mode == linkModes[0] {
		for rel, body := range records {
			if rel != out {
				put(t, root, rel, body)
			}
		}
		put(t, outside, out, records[out])
		link := filepath.Join(root, filepath.FromSlash(out))
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(outside, filepath.FromSlash(out)), link); err != nil {
			t.Skipf("cannot make a file symlink here: %v", err)
		}
		return root, outside
	}
	for rel, body := range records {
		put(t, outside, rel, body)
	}
	target, link := filepath.Join(outside, ".orchestra"), filepath.Join(root, ".orchestra")
	if runtime.GOOS == "windows" {
		if o, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, o)
		}
	} else if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	return root, outside
}

func refusedAsOutside(t *testing.T, err error, rel string) {
	t.Helper()
	if err == nil {
		t.Error("the gate opened")
		return
	}
	if !strings.Contains(err.Error(), "leads outside the project") || !strings.Contains(err.Error(), rel) {
		t.Errorf("the refusal must name %s and say it leads outside: %v", rel, err)
	}
	if strings.Contains(err.Error(), "SECRET") {
		t.Errorf("the refusal quotes the file: %v", err)
	}
}

func TestGates_ALinkedRecordIsNotAMissingOne(t *testing.T) {
	for _, mode := range linkModes {
		t.Run(mode, func(t *testing.T) {
			t.Run("waiver consent, linked PRD without a contract", func(t *testing.T) {
				root, _ := linkedRecord(t, mode, prdRel, map[string]string{prdRel: "SECRET"})
				prev := &orchestrastate.State{Phase: orchestrastate.PhaseExecution}
				next := &orchestrastate.State{Phase: orchestrastate.PhaseExecution, Waivers: []string{orchestrastate.WaiverPRD}}
				_, err := orchestrastate.NeedsConsent(root, wsview.Disk(root), strict, prev, next)
				refusedAsOutside(t, err, prdRel)
			})
			t.Run("maintenance consent", func(t *testing.T) {
				root, _ := linkedRecord(t, mode, prdRel, map[string]string{prdRel: "SECRET"})
				prev := &orchestrastate.State{Phase: orchestrastate.PhaseExecution}
				next := &orchestrastate.State{Phase: orchestrastate.PhaseMaintenance}
				_, err := orchestrastate.NeedsConsent(root, wsview.Disk(root), strict, prev, next)
				refusedAsOutside(t, err, prdRel)
			})
			t.Run("delivery without an approved PRD", func(t *testing.T) {
				root, _ := linkedRecord(t, mode, prdRel, map[string]string{prdRel: "SECRET"})
				err := orchestrastate.GuardPhaseTransition(root, wsview.Disk(root), strict,
					orchestrastate.PhaseExecution, orchestrastate.PhaseDelivery, &orchestrastate.State{})
				refusedAsOutside(t, err, prdRel)
			})
			t.Run("delivery with a linked docs manifest", func(t *testing.T) {
				root, _ := linkedRecord(t, mode, manifest, map[string]string{manifest: "SECRET"})
				err := orchestrastate.GuardPhaseTransition(root, wsview.Disk(root), strict,
					orchestrastate.PhaseExecution, orchestrastate.PhaseDelivery, &orchestrastate.State{PRDStatus: "approved"})
				refusedAsOutside(t, err, manifest)
			})
			t.Run("contract phase with linked conventions", func(t *testing.T) {
				root, _ := linkedRecord(t, mode, conventions, map[string]string{conventions: "SECRET"})
				err := orchestrastate.GuardPhaseTransition(root, wsview.Disk(root), strict,
					orchestrastate.PhaseDocumentation, orchestrastate.PhaseContract, &orchestrastate.State{})
				refusedAsOutside(t, err, conventions)
			})
			t.Run("enterprise NFR, linked PRD", func(t *testing.T) {
				root, _ := linkedRecord(t, mode, prdRel, map[string]string{prdRel: "---\nproject_profile: enterprise\n---\nSECRET"})
				issues := strings.Join(contract.VerifyArtifacts(wsview.Disk(root)), "\n")
				if !strings.Contains(issues, prdRel+" leads outside the project") {
					t.Errorf("the freeze would take the default profile: %q", issues)
				}
			})
			t.Run("the state file", func(t *testing.T) {
				body := "---\norchestra:\n  phase: SECRET\n---\n"
				root, outside := linkedRecord(t, mode, stateRel, map[string]string{stateRel: body})
				st, found, err := orchestrastate.Load(root)
				if st != nil || found || !errors.Is(err, fsutil.ErrOutsideWorkspace) || errors.Is(err, fs.ErrNotExist) {
					t.Errorf("Load: %v %v %v", st, found, err)
				}
				refusedAsOutside(t, orchestrastate.GuardSpawn(root, wsview.Disk(root), strict, "explore"), stateRel)
				refusedAsOutside(t, orchestrastate.GuardWorkOrderContract(root, wsview.Disk(root), strict, nil), stateRel)
				err = orchestrastate.Rewrite(root, func(*orchestrastate.State) (string, error) { return "mine", nil })
				refusedAsOutside(t, err, stateRel)
				if got, _ := os.ReadFile(filepath.Join(outside, filepath.FromSlash(stateRel))); string(got) != body {
					t.Errorf("state.md outside was changed: %q", got)
				}
			})
			t.Run("the contract epoch", func(t *testing.T) {
				root, _ := linkedRecord(t, mode, epochRel, map[string]string{epochRel: "epoch: SECRET\n"})
				_, found, err := contract.Load(root)
				if found || !errors.Is(err, fsutil.ErrOutsideWorkspace) || errors.Is(err, fs.ErrNotExist) {
					t.Errorf("Load: %v %v", found, err)
				}
				refusedAsOutside(t, orchestrastate.GuardPhaseTransition(root, wsview.Disk(root), strict,
					orchestrastate.PhaseContract, orchestrastate.PhaseExecution, &orchestrastate.State{}), epochRel)
			})
			t.Run("the decision log is not appended to", func(t *testing.T) {
				rel := decisions.FileRel
				root, outside := linkedRecord(t, mode, rel, map[string]string{rel: "SECRET\n"})
				if err := decisions.Append(root, []decisions.Entry{{Question: "q", Answer: "a"}}); !errors.Is(err, fsutil.ErrOutsideWorkspace) {
					t.Errorf("Append: %v", err)
				}
				if got, _ := os.ReadFile(filepath.Join(outside, filepath.FromSlash(rel))); string(got) != "SECRET\n" {
					t.Errorf("decisions.md outside was changed: %q", got)
				}
			})
		})
	}
}

// A record that was never written means what it did before.
func TestGates_AMissingRecordStillMeansWhatItDid(t *testing.T) {
	root := t.TempDir()
	disk := wsview.Disk(root)
	prev := &orchestrastate.State{Phase: orchestrastate.PhaseExecution}
	for _, next := range []*orchestrastate.State{
		{Phase: orchestrastate.PhaseExecution, Waivers: []string{orchestrastate.WaiverPRD}},
		{Phase: orchestrastate.PhaseMaintenance},
		{Phase: orchestrastate.PhaseDocumentation},
	} {
		if needs, err := orchestrastate.NeedsConsent(root, disk, strict, prev, next); err != nil || len(needs) != 0 {
			t.Errorf("%s: %+v, %v", next.Phase, needs, err)
		}
	}
	if err := orchestrastate.GuardPhaseTransition(root, disk, strict,
		orchestrastate.PhaseExecution, orchestrastate.PhaseDelivery, &orchestrastate.State{}); err != nil {
		t.Errorf("delivery: %v", err)
	}
	if _, found, err := orchestrastate.Load(root); found || err != nil {
		t.Errorf("state: %v %v", found, err)
	}
	if _, found, err := contract.Load(root); found || err != nil {
		t.Errorf("epoch: %v %v", found, err)
	}
	if err := orchestrastate.GuardSpawn(root, disk, strict, "worker"); err != nil {
		t.Errorf("spawn: %v", err)
	}
	if issues := strings.Join(contract.VerifyArtifacts(disk), "\n"); strings.Contains(issues, "PRD") {
		t.Errorf("artifacts: %s", issues)
	}
}

// .orchestra kept elsewhere with no such record in it: there is nothing to
// refuse over, and reads and gates answer as for any missing file.
func TestGates_AMissingRecordInALinkedFolderIsMissing(t *testing.T) {
	root, _ := linkedRecord(t, linkModes[1], ".orchestra/other.md", map[string]string{".orchestra/other.md": "x"})
	if _, found, err := orchestrastate.Load(root); found || err != nil {
		t.Errorf("state: %v %v", found, err)
	}
	if _, found, err := contract.Load(root); found || err != nil {
		t.Errorf("epoch: %v %v", found, err)
	}
	disk := wsview.Disk(root)
	if err := orchestrastate.GuardSpawn(root, disk, strict, "worker"); err != nil {
		t.Errorf("spawn: %v", err)
	}
	if _, err := disk.ReadFile(prdRel); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("PRD: %v", err)
	}
}
