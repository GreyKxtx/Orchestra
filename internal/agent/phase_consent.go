package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/orchestra/orchestra/internal/decisions"
	"github.com/orchestra/orchestra/internal/orchestrastate"
	"github.com/orchestra/orchestra/internal/tools"
)

// Some steps of the phase machine are the user's to allow: going on without a
// PRD or a contract once a job goes by the phases, leaving them for a hotfix,
// and the approval of the PRD (orchestrastate.NeedsConsent). The Lead takes
// the step by writing state.md, and the runtime puts it to the user here,
// before the file is touched.

// phaseConsents is what the user said to the steps one write of state.md asks
// for, by the question's key.
type phaseConsents struct {
	granted map[string]bool
	// asked are the questions put to the user in this call, for the record.
	asked []consentAnswer
	// prdAnswer is what the user said to a PRD they did not approve: the write
	// may still be a legal one, and the Lead has to hear it.
	prdAnswer string
}

type consentAnswer struct {
	consent  orchestrastate.Consent
	question string
	answer   string
	granted  bool
}

// askPhaseConsents puts to the user what next needs from them. A refusal of a
// waiver or of maintenance is an error, and the file stays as it was; a PRD
// that is not approved is left to the gates, which know what it closes.
//
// It runs outside the state file's lock: the user may take minutes, and the
// lock is what every other writer of the file waits for.
func (a *Agent) askPhaseConsents(ctx context.Context, prev, next *orchestrastate.State) (phaseConsents, error) {
	res := phaseConsents{granted: map[string]bool{}}
	view := a.tools.View(a.staging())
	needs, err := orchestrastate.NeedsConsent(a.tools.WorkspaceRoot(), view, a.opts.PhaseEnforcement, prev, next)
	if err != nil {
		return res, err
	}
	if len(needs) == 0 {
		return res, nil
	}
	// A step the gates refuse whatever the user says is not worth asking about.
	allowed := *next
	for _, c := range needs {
		c.Grant(&allowed)
	}
	if err := a.guardStateTransition(prev, &allowed); err != nil {
		return res, err
	}

	var ask []consentAnswer
	var items []tools.QuestionItem
	for _, c := range needs {
		if said, no := a.consentsDeclined[c.Key]; no {
			if err := res.declined(c, said, true); err != nil {
				return res, err
			}
			continue
		}
		q := consentQuestion(c, a.userSpeaksRussian)
		ask = append(ask, consentAnswer{consent: c, question: q.Question})
		items = append(items, q)
	}
	if len(items) == 0 {
		return res, nil
	}
	if a.opts.QuestionAsker == nil {
		for _, q := range ask {
			if q.consent.Kind != orchestrastate.ConsentPRD {
				return res, fmt.Errorf("runtime_guard: %s is the user's to allow, and there is nobody to ask here; unblock: %s",
					consentLabel(q.consent), consentUnblock(q.consent))
			}
		}
		return res, nil
	}
	answers, err := a.opts.QuestionAsker.Ask(ctx, items)
	if err != nil {
		return res, fmt.Errorf("runtime_guard: asking the user about %s failed: %w; unblock: %s",
			consentLabel(ask[0].consent), err, consentUnblock(ask[0].consent))
	}
	var refused error
	for i := range ask {
		q := &ask[i]
		if i < len(answers) {
			q.answer = strings.TrimSpace(answers[i])
		}
		q.granted = isAffirmativeAnswer(q.answer) || isYesAnswer(q.answer, items[i].Options[0])
		if q.granted {
			res.granted[q.consent.Key] = true
			continue
		}
		if a.consentsDeclined == nil {
			a.consentsDeclined = map[string]string{}
		}
		a.consentsDeclined[q.consent.Key] = q.answer
		if err := res.declined(q.consent, q.answer, false); err != nil && refused == nil {
			refused = err
		}
	}
	res.asked = ask
	if refused != nil {
		a.recordPhaseConsents(res)
	}
	return res, refused
}

// declined notes a no: an error for a step that cannot be taken without a yes.
func (r *phaseConsents) declined(c orchestrastate.Consent, said string, before bool) error {
	when := ""
	if before {
		when = " earlier in this turn"
	}
	if said == "" {
		said = "no answer"
	}
	if c.Kind == orchestrastate.ConsentPRD {
		r.prdAnswer = fmt.Sprintf("the user did not approve PRD.md%s; they said: %q. Have product revise it before asking again", when, said)
		return nil
	}
	return fmt.Errorf("runtime_guard: the user did not allow %s%s; they said: %q. state.md is unchanged; do not retry; unblock: %s",
		consentLabel(c), when, said, consentUnblock(c))
}

// check tells whether everything next needs, judged again under the state
// file's lock, is what the user was asked and allowed, and records the grants
// in next.
func (r phaseConsents) check(needs []orchestrastate.Consent, next *orchestrastate.State) error {
	for _, c := range needs {
		switch {
		case r.granted[c.Key]:
			c.Grant(next)
		case c.Kind != orchestrastate.ConsentPRD:
			return fmt.Errorf("runtime_guard: state.md changed while this write was prepared, and %s needs the user's yes now; unblock: read .orchestra/state.md and write it again", consentLabel(c))
		}
	}
	return nil
}

// recordPhaseConsents puts what the user said into the decision log.
func (a *Agent) recordPhaseConsents(r phaseConsents) {
	root := a.tools.WorkspaceRoot()
	if len(r.asked) == 0 || !decisions.Adopted(root) {
		return
	}
	entries := make([]decisions.Entry, 0, len(r.asked))
	for _, q := range r.asked {
		kind := "qa"
		switch {
		case !q.granted:
		case q.consent.Kind == orchestrastate.ConsentPRD:
			kind = "decision"
		default:
			kind = "waiver"
		}
		entries = append(entries, decisions.Entry{Kind: kind, Question: q.question, Answer: q.answer})
	}
	if err := decisions.Append(root, entries); err != nil {
		a.logf("decision log append failed: %v", err)
	}
}

// consentQuestion words a step for the user, in their language.
func consentQuestion(c orchestrastate.Consent, russian bool) tools.QuestionItem {
	yesNo := []string{"yes", "no"}
	if russian {
		yesNo = []string{"да", "нет"}
	}
	prd, frozen := false, false
	for _, w := range c.Waivers {
		prd = prd || w == orchestrastate.WaiverPRD
		frozen = frozen || w == orchestrastate.WaiverContract
	}
	var q string
	switch {
	case c.Kind == orchestrastate.ConsentPRD && russian:
		q = "Gate G1 · PRD готов: " + orchestrastate.PRDFileRel + ". Утверждаете его?"
	case c.Kind == orchestrastate.ConsentPRD:
		q = "Gate G1 · The PRD is written: " + orchestrastate.PRDFileRel + ". Do you approve it?"
	case c.Kind == orchestrastate.ConsentMaintenance && russian:
		q = "Gate G7 · Оркестр хочет выйти из фаз этой задачи и править код как хотфикс, без проверок PRD и контракта. Разрешить?"
	case c.Kind == orchestrastate.ConsentMaintenance:
		q = "Gate G7 · The orchestrator wants to leave this job's phases and change the code as a hotfix, without the PRD and contract checks. Allow it?"
	case russian:
		without := "утверждённого PRD и замороженного контракта"
		if !prd {
			without = "замороженного контракта"
		} else if !frozen {
			without = "утверждённого PRD"
		}
		q = "Gate G7 · Оркестр хочет продолжить эту задачу без " + without + ". Разрешить?"
	default:
		without := "an approved PRD and a frozen contract"
		if !prd {
			without = "a frozen contract"
		} else if !frozen {
			without = "an approved PRD"
		}
		q = "Gate G7 · The orchestrator wants to go on with this job without " + without + ". Allow it?"
	}
	return tools.QuestionItem{Question: q, Options: yesNo}
}

// consentLabel names the step in a message to the model.
func consentLabel(c orchestrastate.Consent) string {
	switch c.Kind {
	case orchestrastate.ConsentMaintenance:
		return "leaving the phases of this job for maintenance"
	case orchestrastate.ConsentPRD:
		return "the approval of PRD.md"
	}
	return fmt.Sprintf("waivers: [%s] on a job that goes by the phases", strings.Join(c.Waivers, ", "))
}

// consentUnblock is the way on without the user's yes, and the user's own way
// to give it where nothing can ask them.
func consentUnblock(c orchestrastate.Consent) string {
	switch c.Kind {
	case orchestrastate.ConsentMaintenance:
		return "go on by the phases | the user sets phase: maintenance in " + orchestrastate.StateFileRel
	case orchestrastate.ConsentPRD:
		return "the user sets prd_status: approved in " + orchestrastate.StateFileRel
	}
	return fmt.Sprintf("go on by the phases (PRD, conventions, contract_freeze) | the user adds waivers: [%s] to %s",
		strings.Join(c.Waivers, ", "), orchestrastate.StateFileRel)
}
