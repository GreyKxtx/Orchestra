package orchestrastate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/contract"
	"github.com/orchestra/orchestra/internal/wsview"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// ConsentKind is what the user is asked to allow.
type ConsentKind string

const (
	// ConsentWaiver: write code without the PRD, the contract, or both (G7).
	ConsentWaiver ConsentKind = "waiver"
	// ConsentMaintenance: leave the phases of a job under way for a hotfix,
	// where neither gate applies.
	ConsentMaintenance ConsentKind = "maintenance"
	// ConsentPRD: the PRD as it is written is approved (G1).
	ConsentPRD ConsentKind = "prd"
)

// Consent is a step in state.md that is the user's to allow, not the Lead's.
type Consent struct {
	Kind ConsentKind
	// Waivers are the gates a ConsentWaiver opens.
	Waivers []string
	// Key names the question: an answer holds for the same key only, so a PRD
	// revised after a no is a new question.
	Key string
}

// Grant records the user's yes in st. A waiver and maintenance are already in
// the document that asked for them; the approval of a PRD is the runtime's
// field, and this is where it is set.
func (c Consent) Grant(st *State) {
	if c.Kind == ConsentPRD {
		st.PRDStatus = prdApprovedStatus
	}
}

// NeedsConsent lists what next — a state.md the Lead wrote, after
// KeepRuntimeOwned — asks for and only the user may give, over prev, the state
// on file (nil for none).
//
// The Lead sizes a job itself: one it finds small starts in execution with
// both gates waived, and nobody is asked. That is a choice made before the
// job goes by the phases. Once it does, a waiver, or maintenance, is a way
// round a gate that refused — and the model that was refused used to write
// itself the waiver (ORC-3). The same for "status: approved" in PRD.md: the
// Product Lead writes that file.
func NeedsConsent(projectRoot string, v wsview.View, enforcement string, prev, next *State) ([]Consent, error) {
	if next == nil || strings.EqualFold(strings.TrimSpace(enforcement), EnforcementPromptOnly) {
		return nil, nil
	}
	var p State
	if prev != nil {
		p = *prev
	}
	gated, gateErr := gatesInForce(projectRoot, v, &p)
	var out []Consent

	var waived []string
	if gated || goesByPhases(next.Phase) {
		carried := carriedGateWaivers(&p, next.Phase)
		for _, w := range []string{WaiverPRD, WaiverContract} {
			if next.HasWaiver(w) && !slices.Contains(carried, w) {
				waived = append(waived, w)
			}
		}
	}
	// A way round the gates is refused, not asked about, when it cannot be told
	// whether they are in force.
	wayRound := len(waived) > 0 || (next.Phase == PhaseMaintenance && p.Phase != PhaseMaintenance)
	if gateErr != nil && wayRound && !goesByPhases(next.Phase) {
		return nil, outsideRefusal(gateErr)
	}
	if len(waived) > 0 {
		out = append(out, Consent{Kind: ConsentWaiver, Waivers: waived, Key: "waiver:" + strings.Join(waived, "+")})
	}
	if gated && next.Phase == PhaseMaintenance && p.Phase != PhaseMaintenance {
		out = append(out, Consent{Kind: ConsentMaintenance, Key: "maintenance"})
	}
	switch next.Phase {
	case PhaseDocumentation, PhaseContract, PhaseExecution:
		if prdApproved(next) || next.HasWaiver(WaiverPRD) {
			break
		}
		if prd, err := v.ReadFile(PRDFileRel); err == nil {
			sum := sha256.Sum256(prd)
			out = append(out, Consent{Kind: ConsentPRD, Key: "prd:" + hex.EncodeToString(sum[:])})
		} else if errors.Is(err, fsutil.ErrOutsideWorkspace) && next.Phase != p.Phase {
			return nil, outsideRefusal(err)
		}
	}
	return out, nil
}

// goesByPhases: the phases that lead a job up to its contract.
func goesByPhases(p Phase) bool {
	switch p {
	case PhaseDiscovery, PhaseDocumentation, PhaseContract:
		return true
	}
	return false
}

// gatesInForce reports whether the job on file goes by the phases, so the PRD
// and contract gates are the user's to lift. A delivered job is over, and so
// is a hotfix: the next one is the Lead's to size. In execution, or with no
// phase declared, the project tells: a PRD or a frozen contract is what a job
// that goes by the phases leaves. An error names a record that leads out of the
// project and could have told: the gates then count as in force.
func gatesInForce(projectRoot string, v wsview.View, st *State) (bool, error) {
	switch {
	case goesByPhases(st.Phase):
		return true, nil
	case st.Phase == PhaseDelivery || st.Phase == PhaseMaintenance:
		return false, nil
	}
	if wsview.Exists(v, PRDFileRel) {
		return true, nil
	}
	_, frozen, err := contract.Load(projectRoot)
	if frozen {
		return true, nil
	}
	if outside := wsview.Outside(v, PRDFileRel); outside != nil {
		return true, outside
	}
	if errors.Is(err, fsutil.ErrOutsideWorkspace) {
		return true, err
	}
	return err != nil, nil
}

// carriedGateWaivers are the prd/contract waivers on file that still hold in
// phase next. They were given for one job: discovery opens the next one, and
// so does going back to the phases from execution, delivery or maintenance.
func carriedGateWaivers(prev *State, next Phase) []string {
	if prev.Phase != next && goesByPhases(next) && (next == PhaseDiscovery || !goesByPhases(prev.Phase)) {
		return nil
	}
	var out []string
	for _, w := range []string{WaiverPRD, WaiverContract} {
		if prev.HasWaiver(w) {
			out = append(out, w)
		}
	}
	return out
}
