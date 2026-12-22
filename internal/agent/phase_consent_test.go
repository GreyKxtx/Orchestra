package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/contract"
	"github.com/orchestra/orchestra/internal/decisions"
	"github.com/orchestra/orchestra/internal/orchestrastate"
	"github.com/orchestra/orchestra/internal/tools"
)

// gateAsker answers every question the same way and keeps what it was asked.
type gateAsker struct {
	answer string
	err    error
	asked  []tools.QuestionItem
}

func (g *gateAsker) Ask(_ context.Context, qs []tools.QuestionItem) ([]string, error) {
	g.asked = append(g.asked, qs...)
	out := make([]string, len(qs))
	for i := range out {
		out[i] = g.answer
	}
	return out, g.err
}

func leadWith(t *testing.T, asker tools.QuestionAsker) (*Agent, string) {
	t.Helper()
	a, root := orchestraLead(t, orchestrastate.EnforcementStrict)
	if asker != nil {
		a.opts.QuestionAsker = asker
	}
	return a, root
}

func phaseOf(t *testing.T, root string) *orchestrastate.State {
	t.Helper()
	st, found, err := orchestrastate.Load(root)
	if err != nil || !found {
		t.Fatalf("state.md: found=%v err=%v", found, err)
	}
	return st
}

// The audit's criterion (ORC-3, 0.7): the model writes waivers: [contract],
// and execution stays closed. The waiver is the user's to give once the job
// goes by the phases — no asker, or a no, and nothing moves.
func TestPhaseConsent_TheModelCannotWaiveTheContractForItself(t *testing.T) {
	for name, asker := range map[string]*gateAsker{
		"nobody to ask":    nil,
		"the user says no": {answer: "no"},
		"no clear yes":     {answer: "да нет, не надо"},
		"no answer":        {answer: ""},
		"the ask failed":   {err: errors.New("closed")},
	} {
		t.Run(name, func(t *testing.T) {
			var qa tools.QuestionAsker
			if asker != nil {
				qa = asker
			}
			for _, from := range []string{"discovery", "documentation", "contract"} {
				a, root := leadWith(t, qa)
				seedFile(t, root, orchestrastate.StateFileRel, stateDoc(from))
				err := updateState(t, a, stateDoc("execution", "  waivers: [prd, contract]"))
				if err == nil {
					t.Fatalf("%s → execution opened on the model's own waiver", from)
				}
				if !strings.Contains(err.Error(), "user") || !strings.Contains(err.Error(), "unblock:") {
					t.Errorf("the refusal must say whose decision it is and the way on: %v", err)
				}
				st := phaseOf(t, root)
				if string(st.Phase) != from || len(st.Waivers) != 0 {
					t.Fatalf("a refused write changed state.md: %+v", st)
				}
			}
		})
	}
}

// A yes opens the gate, and is on the record.
func TestPhaseConsent_TheUserWaives(t *testing.T) {
	asker := &gateAsker{answer: "yes"}
	a, root := leadWith(t, asker)
	seedFile(t, root, orchestrastate.StateFileRel, stateDoc("discovery"))
	if err := updateState(t, a, stateDoc("execution", "  waivers: [prd, contract]")); err != nil {
		t.Fatal(err)
	}
	if len(asker.asked) != 1 {
		t.Fatalf("asked %d questions, want one for the whole step: %+v", len(asker.asked), asker.asked)
	}
	st := phaseOf(t, root)
	if st.Phase != orchestrastate.PhaseExecution || !st.HasWaiver("prd") || !st.HasWaiver("contract") {
		t.Fatalf("the user's yes did not land: %+v", st)
	}
	log, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(decisions.FileRel)))
	if !strings.Contains(string(log), "waiver") {
		t.Errorf("the waiver is not in decisions.md: %s", log)
	}
	// The waiver is on file: the next write does not ask for it again, whether
	// or not the Lead repeats it.
	if err := updateState(t, a, stateDoc("execution")); err != nil {
		t.Fatal(err)
	}
	if len(asker.asked) != 1 || !phaseOf(t, root).HasWaiver("contract") {
		t.Errorf("asked %d times, state %+v", len(asker.asked), phaseOf(t, root))
	}
	// A new idea starts with the gates closed: that waiver was for this job.
	if err := updateState(t, a, stateDoc("discovery")); err != nil {
		t.Fatal(err)
	}
	if st := phaseOf(t, root); len(st.Waivers) != 0 {
		t.Errorf("the next job inherits %v", st.Waivers)
	}
}

// A small job is still the Lead's to size: nothing of the phases was started,
// so nobody is asked (orchestra.txt, "Size the job first").
func TestPhaseConsent_ASmallJobAsksNobody(t *testing.T) {
	small := stateDoc("execution", "  waivers: [prd, contract]")
	for name, before := range map[string]string{
		"a fresh project":             "",
		"after a small job":           stateDoc("delivery"),
		"phase first, then waivers":   stateDoc("execution"),
		"a hotfix is behind it":       stateDoc("maintenance"),
		"a state without a phase yet": "---\norchestra: {}\n---\nnotes\n",
	} {
		t.Run(name, func(t *testing.T) {
			asker := &gateAsker{answer: "no"}
			a, root := leadWith(t, asker)
			if before != "" {
				seedFile(t, root, orchestrastate.StateFileRel, before)
			}
			if err := updateState(t, a, small); err != nil {
				t.Fatalf("a small job was refused: %v", err)
			}
			if len(asker.asked) != 0 {
				t.Errorf("the user was asked about a small job: %+v", asker.asked)
			}
			if err := orchestrastate.GuardSpawn(root, a.tools.View(a.staging()), orchestrastate.EnforcementStrict, "worker"); err != nil {
				t.Errorf("the small shape does not admit a worker: %v", err)
			}
		})
	}
}

// The ways round: a phase taken off, a first declaration that opens the
// phases and waives them at once, maintenance, delivery. Each used to lead
// from discovery to writing code with nobody asked.
func TestPhaseConsent_TheWaysRoundAreClosed(t *testing.T) {
	small := stateDoc("execution", "  waivers: [prd, contract]")
	for name, steps := range map[string][]string{
		"unset the phase":                {"---\norchestra: {}\n---\nnotes\n", small},
		"through delivery":               {stateDoc("delivery"), small},
		"through maintenance":            {stateDoc("maintenance"), small},
		"maintenance alone":              {stateDoc("maintenance")},
		"waive while staying in the one": {stateDoc("discovery", "  waivers: [prd, contract]"), stateDoc("execution")},
	} {
		t.Run(name, func(t *testing.T) {
			a, root := leadWith(t, nil)
			if err := updateState(t, a, stateDoc("discovery", "  waivers: [prd, contract]")); err != nil {
				t.Fatalf("discovery opens freely: %v", err)
			}
			if st := phaseOf(t, root); len(st.Waivers) != 0 {
				t.Fatalf("discovery opened with its gates waived: %v", st.Waivers)
			}
			for _, s := range steps {
				_ = updateState(t, a, s)
			}
			if err := orchestrastate.GuardSpawn(root, a.tools.View(a.staging()), orchestrastate.EnforcementStrict, "worker"); err == nil {
				t.Fatalf("a worker may write code, and the user was not asked: %+v", phaseOf(t, root))
			}
		})
	}
}

// The PRD is approved by the user, asked by the runtime when the Lead moves
// on; "status: approved" is a line the Product Lead writes.
func TestPhaseConsent_ThePRDIsApprovedByTheUser(t *testing.T) {
	const prd = "---\nstatus: approved\n---\n# Shop\n"
	open := func(t *testing.T, asker tools.QuestionAsker) (*Agent, string, error) {
		a, root := leadWith(t, asker)
		seedFile(t, root, orchestrastate.StateFileRel, stateDoc("discovery"))
		seedFile(t, root, orchestrastate.PRDFileRel, prd)
		return a, root, updateState(t, a, stateDoc("documentation", "  prd_status: approved"))
	}

	if _, root, err := open(t, nil); err == nil || !strings.Contains(err.Error(), "unblock:") || phaseOf(t, root).PRDStatus == "approved" {
		t.Errorf("a PRD the model marked approved opened documentation: %v", err)
	}

	no := &gateAsker{answer: "нет, добавь оплату"}
	a, root, err := open(t, no)
	if err == nil || !strings.Contains(err.Error(), "добавь оплату") {
		t.Fatalf("the Lead must hear what the user said: %v", err)
	}
	// Asked once about one PRD; a revised one is a new question.
	_ = updateState(t, a, stateDoc("documentation"))
	if len(no.asked) != 1 {
		t.Errorf("the same PRD was put to the user %d times", len(no.asked))
	}
	seedFile(t, root, orchestrastate.PRDFileRel, prd+"## Payments\n")
	no.answer = "yes"
	if err := updateState(t, a, stateDoc("documentation")); err != nil {
		t.Fatalf("the revised PRD was approved: %v", err)
	}
	st := phaseOf(t, root)
	if len(no.asked) != 2 || st.PRDStatus != "approved" || st.Phase != orchestrastate.PhaseDocumentation {
		t.Errorf("asked %d times, state %+v", len(no.asked), st)
	}
	log, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(decisions.FileRel)))
	if !strings.Contains(string(log), "PRD") {
		t.Errorf("the approval is not in decisions.md: %s", log)
	}
	// Approved is approved: later phases do not ask again.
	seedFile(t, root, orchestrastate.ConventionsFileRel, "# c\n")
	if err := updateState(t, a, stateDoc("contract")); err != nil {
		t.Fatal(err)
	}
	if len(no.asked) != 2 {
		t.Errorf("asked again about an approved PRD")
	}
}

// Nobody is asked for a step that would be refused anyway.
func TestPhaseConsent_AsksOnlyWhenTheAnswerDecides(t *testing.T) {
	asker := &gateAsker{answer: "yes"}
	a, root := leadWith(t, asker)
	seedFile(t, root, orchestrastate.StateFileRel, stateDoc("documentation"))
	seedFile(t, root, orchestrastate.PRDFileRel, "# PRD\n")
	// No conventions: the contract phase stays shut whatever the user says.
	if err := updateState(t, a, stateDoc("contract")); err == nil || !strings.Contains(err.Error(), "conventions") {
		t.Fatalf("err = %v", err)
	}
	if len(asker.asked) != 0 {
		t.Errorf("the user was asked in vain: %+v", asker.asked)
	}
}

// With a frozen contract, maintenance and a contract waiver both let workers
// ignore it: in execution they are the user's too.
func TestPhaseConsent_AFrozenContractIsNotTheModelsToDrop(t *testing.T) {
	for _, next := range []string{stateDoc("execution", "  waivers: [contract]"), stateDoc("maintenance")} {
		a, root := leadWith(t, nil)
		seedFile(t, root, orchestrastate.StateFileRel, stateDoc("execution", "  prd_status: approved"))
		seedFile(t, root, contract.EpochFileRel, "epoch: 1\nartifacts: {}\n")
		if err := updateState(t, a, next); err == nil {
			t.Errorf("the contract was dropped with nobody asked:\n%s", next)
		}
	}
}

// prompt_only keeps all of this advice.
func TestPhaseConsent_PromptOnlyAsksNobody(t *testing.T) {
	a, root := orchestraLead(t, orchestrastate.EnforcementPromptOnly)
	seedFile(t, root, orchestrastate.StateFileRel, stateDoc("discovery"))
	if err := updateState(t, a, stateDoc("execution", "  waivers: [prd, contract]")); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(phaseOf(t, root))
	if phaseOf(t, root).Phase != orchestrastate.PhaseExecution {
		t.Errorf("state = %s", raw)
	}
}

// A frozen contract and a PRD outlive the job that made them, so the next one
// finds the contract gate open. With its PRD not approved it could still go
// discovery → execution → delivery, and from a delivered job whatever comes
// next is free: three writes, no work done, and the user's no walked around.
func TestPhaseConsent_AnUnapprovedPRDIsNotDeliveredAway(t *testing.T) {
	small := stateDoc("execution", "  waivers: [prd, contract]")
	for name, last := range map[string]string{"a small job": small, "maintenance": stateDoc("maintenance")} {
		for who, asker := range map[string]*gateAsker{"nobody to ask": nil, "the user says no": {answer: "no"}} {
			t.Run(name+", "+who, func(t *testing.T) {
				var qa tools.QuestionAsker
				if asker != nil {
					qa = asker
				}
				a, root := leadWith(t, qa)
				seedFile(t, root, orchestrastate.StateFileRel, stateDoc("discovery"))
				seedFile(t, root, orchestrastate.PRDFileRel, "---\nstatus: approved\n---\n# Shop\n")
				seedFile(t, root, contract.EpochFileRel, "epoch: 1\nartifacts: {}\n")
				for _, s := range []string{stateDoc("execution"), stateDoc("delivery"), last} {
					_ = updateState(t, a, s)
				}
				if err := orchestrastate.GuardSpawn(root, a.tools.View(a.staging()), orchestrastate.EnforcementStrict, "worker"); err == nil {
					t.Fatalf("a worker may write code with the PRD not approved: %+v", phaseOf(t, root))
				}
			})
		}
	}
}
