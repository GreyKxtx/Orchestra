package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	agentformat "github.com/orchestra/orchestra/internal/agent/format"
	"github.com/orchestra/orchestra/internal/roles"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/schema"
)

// Every mode can ask to become another. A mode is the user's promise about
// what a turn may do — Ask only answers, Plan only plans — so the switch is
// theirs to make: the model asks with mode_switch, or calls the tool it needs
// and is refused, and the agent puts the question to the user. On yes the turn
// ends here asking for the new mode (Result.SwitchToMode) and its caller goes
// on in that mode with the same conversation (ContinueInSwitchedMode); on no
// the model is told to stay, and the turn is not asked again.

// offersModeSwitch: a top-level turn with someone to ask, which has a switch
// left. A child's mode is its caller's choice, and a custom agent's tool list
// is its author's.
func (a *Agent) offersModeSwitch() bool {
	return !a.opts.IsChild && a.opts.QuestionAsker != nil && len(a.opts.CustomTools) == 0 && !a.opts.modeSwitchesSpent
}

// switchesSpentNote answers a turn that asks for a switch it no longer has.
// Asking the user would be worse than refusing: their yes could not be kept.
var switchesSpentNote = fmt.Sprintf("this turn has already switched modes %d times, and that is the most one turn may. Finish with an answer that says what is left to do and in which mode; the user goes on from there", maxModeSwitches)

// runModeSwitch is the mode_switch tool.
func (a *Agent) runModeSwitch(ctx context.Context, c inProcessCall) inProcessOutcome {
	if a.opts.modeSwitchesSpent {
		return inProcessOutcome{err: fmt.Errorf("mode_switch: %s", switchesSpentNote)}
	}
	if !a.offersModeSwitch() {
		return inProcessOutcome{err: fmt.Errorf("mode_switch is unavailable here: finish with a final answer, and the user switches modes themselves")}
	}
	var req struct {
		Mode   string `json:"mode"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(c.input, &req); err != nil {
		return inProcessOutcome{err: err}
	}
	target := Mode(strings.ToLower(strings.TrimSpace(req.Mode)))
	if !slices.Contains(tools.ModeSwitchTargets, string(target)) {
		return inProcessOutcome{err: fmt.Errorf("mode_switch: %q is not a mode to switch to; one of %s", req.Mode, strings.Join(tools.ModeSwitchTargets, ", "))}
	}
	// Not an error: the model was told the mode, and a turn routed to build
	// after a conversation in plan still reaches for it. Saying "go on" costs
	// nothing; a red error in the chat cost the user a scare.
	if target == a.currentMode() {
		out, _ := json.Marshal(map[string]string{
			"status":  "already",
			"mode":    string(target),
			"message": "This turn is already in " + string(target) + " mode — go on with the task in it.",
		})
		return inProcessOutcome{out: out}
	}
	return a.askModeSwitch(ctx, c, target, strings.TrimSpace(req.Reason))
}

// askModeSwitch puts the switch to the user and answers the call that led to
// it: on yes the turn ends asking for target, on no the model stays.
func (a *Agent) askModeSwitch(ctx context.Context, c inProcessCall, target Mode, reason string) inProcessOutcome {
	from := a.currentMode()
	q := modeSwitchQuestion(from, target, reason, a.userSpeaksRussian)
	answers, err := a.opts.QuestionAsker.Ask(ctx, []tools.QuestionItem{q})
	if err != nil {
		return inProcessOutcome{err: err}
	}
	said := answerInWords(answers, q.Options)
	if len(answers) > 0 && isYesAnswer(answers[0], q.Options[0]) {
		return inProcessOutcome{
			reply: switchReply("switched", target, fmt.Sprintf("The user switched this turn to %s mode. Go on with the task in it; repeat the call %s mode refused if it is still needed.", target, from), said),
			early: &Result{Steps: c.step, SwitchToMode: target, Todos: a.todos},
		}
	}
	a.modeSwitchDeclined = true
	return inProcessOutcome{reply: switchReply("declined", "", fmt.Sprintf("The user declined switching to %s mode. Stay in %s mode: do what it allows, and say in your answer what is left for the user to do.", target, from), said)}
}

// switchReply is the tool reply to a switch the user answered, with what they
// said when it was more than picking an option.
func switchReply(status string, mode Mode, message, said string) string {
	reply := struct {
		Status  string `json:"status"`
		Mode    Mode   `json:"mode,omitempty"`
		Message string `json:"message"`
		Said    string `json:"user_answer,omitempty"`
	}{status, mode, message, said}
	b, _ := json.Marshal(reply)
	return string(b)
}

// answerInWords is the user's answer when it says more than a yes, a no or an
// option of the question; "" otherwise.
func answerInWords(answers, options []string) string {
	if len(answers) == 0 {
		return ""
	}
	said := strings.TrimSpace(answers[0])
	if len(strings.Fields(said)) < 2 || slices.Contains(options, said) {
		return ""
	}
	return said
}

// unrunCallReplies answers the calls a response held after the one that
// switched the mode: they were not run, and the next half cannot start on a
// call with no reply — the provider refuses such a history.
func unrunCallReplies(calls []ToolCall, to Mode) []llm.Message {
	var out []llm.Message
	for _, tc := range calls {
		if tc.ID == "" {
			continue
		}
		out = append(out, llm.Message{Role: llm.RoleTool, ToolCallID: tc.ID,
			Content: switchReply("not_run", "", fmt.Sprintf("Not run: the turn went on in %s mode before this call. Repeat it if it is still needed.", to), "")})
	}
	return out
}

// modeSwitchTarget is the mode to offer when a call is refused for this
// mode's sake — a tool the mode does not offer, a write outside what it may
// write — and build would take it. "" when the refusal is not the mode's
// (consent, a runtime-owned path) or there is nobody to ask.
func (a *Agent) modeSwitchTarget(name string, input json.RawMessage) Mode {
	if !a.offersModeSwitch() || a.modeSwitchDeclined {
		return ""
	}
	if spec := a.modeSpec(); spec.Write == roles.WriteAny && a.offersTool(name) {
		return "" // build already: the refusal is about something else
	}
	if !buildOffers(name, a.opts.AllowExec) {
		return ""
	}
	if a.runtimeOwnedCallRefusal(name, input) != nil {
		return "" // build refuses these too
	}
	if a.offeredToolRefusal(name) != nil || a.writeScopeRefusal(name, input) != nil {
		return ModeBuild
	}
	return ""
}

// buildOffers reports whether build mode would offer name.
func buildOffers(name string, allowExec bool) bool {
	if name == "bash" {
		return allowExec
	}
	spec, ok := roles.Lookup(string(ModeBuild))
	return ok && slices.Contains(spec.Tools.Names, name)
}

// switchForRefusedCall asks the user to switch when the call was refused for
// the mode's sake. handled reports that the call was answered here.
func (a *Agent) switchForRefusedCall(ctx context.Context, history *[]llm.Message, tc ToolCall, name, toolCallID string, steps int, reason string) (serialToolOutcome, bool) {
	target := a.modeSwitchTarget(name, tc.Input)
	if target == "" {
		return serialToolOutcome{}, false
	}
	why := fmt.Sprintf("%s: %s", name, reason)
	if a.userSpeaksRussian {
		why = fmt.Sprintf("нужен инструмент %s (%s)", name, reason)
	}
	c := inProcessCall{id: toolCallID, name: name, input: tc.Input, step: steps}
	res := a.askModeSwitch(ctx, c, target, why)
	content := res.reply
	if res.err != nil {
		content = formatToolErrorJSON(name, tc.Input, res.err)
	}
	if a.opts.OnEvent != nil {
		a.opts.OnEvent(AgentEvent{Step: steps, Stream: toolCallCompletedStreamEvent(name, toolCallID, []byte(content), res.err)})
	}
	*history = append(*history, llm.Message{Role: llm.RoleTool, ToolCallID: toolCallID, Content: content})
	if res.early != nil {
		return serialToolOutcome{EarlyResult: res.early}, true
	}
	return serialToolOutcome{}, true
}

func (a *Agent) currentMode() Mode {
	if a.opts.Mode == "" {
		return ModeBuild
	}
	return a.opts.Mode
}

func modeSwitchQuestion(from, to Mode, reason string, russian bool) tools.QuestionItem {
	if russian {
		q := fmt.Sprintf("Агенту нужен режим %s (сейчас %s). Переключиться?", modeTitle(to), modeTitle(from))
		if reason != "" {
			q = fmt.Sprintf("Агенту нужен режим %s (сейчас %s): %s. Переключиться?", modeTitle(to), modeTitle(from), reason)
		}
		return tools.QuestionItem{Question: q, Options: []string{
			"Да, переключить в " + modeTitle(to),
			"Нет, остаться в " + modeTitle(from),
		}}
	}
	q := fmt.Sprintf("The agent needs %s mode (now %s). Switch?", modeTitle(to), modeTitle(from))
	if reason != "" {
		q = fmt.Sprintf("The agent needs %s mode (now %s): %s. Switch?", modeTitle(to), modeTitle(from), reason)
	}
	return tools.QuestionItem{Question: q, Options: []string{
		"Yes, switch to " + modeTitle(to),
		"No, stay in " + modeTitle(from),
	}}
}

func modeTitle(m Mode) string {
	s := string(m)
	if s == "" {
		return "Build"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// isYesAnswer reads the user's answer to a yes/no switch: the yes option, its
// number, or words of their own that start with a yes and take nothing back.
// "Да нет, не надо" starts with a yes too; an answer that is not clearly a yes
// is not consent.
func isYesAnswer(answer, yesOption string) bool {
	ans := strings.ToLower(strings.TrimSpace(answer))
	if ans == "" {
		return false
	}
	if ans == strings.ToLower(yesOption) {
		return true
	}
	words := strings.FieldsFunc(strings.ReplaceAll(ans, "’", "'"), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\''
	})
	if len(words) == 0 {
		return false
	}
	switch words[0] {
	case "1":
		return len(words) == 1
	case "yes", "y", "да":
	default:
		return false
	}
	return !slices.ContainsFunc(words, takesBack)
}

// takesBack: a word that turns a yes into a no, or into something unclear.
func takesBack(word string) bool {
	switch word {
	case "no", "nope", "not", "never", "dont", "cancel", "stop", "stay",
		"не", "нет", "неа", "нельзя", "отмена", "стоп", "останься", "остаться":
		return true
	}
	return strings.HasSuffix(word, "n't")
}

// speaksRussian: the user's own words — the query, or the latest user message
// before it — are in Cyrillic. The switch question is put in their language.
func speaksRussian(userQuery string, history []llm.Message) bool {
	if hasCyrillic(userQuery) {
		return true
	}
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == llm.RoleUser {
			return hasCyrillic(history[i].Content)
		}
	}
	return false
}

func hasCyrillic(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}
	return false
}

// modeSwitchedQuery is the turn's message for the half that runs in the new
// mode: the conversation above holds the task.
func modeSwitchedQuery(from, to Mode) string {
	if from == ModePlan && to == ModeBuild {
		return planApprovedQuery
	}
	return fmt.Sprintf("The user switched this turn from %s to %s mode. Go on with the task in the conversation above, from where %s mode stopped.", from, to, from)
}

// maxModeSwitches bounds one turn's switches: each needs a yes, but a model
// that keeps asking must not keep the turn alive forever. In the half after
// the last one no switch is offered (Options.modeSwitchesSpent).
const maxModeSwitches = 3

// SwitchPreparer readies the turn for the mode the user switched it to. It
// hears of each switch, and changes in next what depends on the mode — the
// labels and the window of the client that runs it, the subtask runner with
// its agency, the plan file, the skills — leaving the rest, the caller's
// callbacks above all, as it is. The client it returns runs the half; nil
// keeps the turn's. Only the turn's owner can do this: an Agent knows its
// options, not the config they came from.
type SwitchPreparer func(from, to Mode, next *Options) (llm.Client, error)

// ContinueInSwitchedMode runs the rest of a turn in the mode the user switched
// it to (Result.SwitchToMode), and again if that half switches in its turn,
// merging every half into one result. prepare may be nil: only the mode
// changes then.
//
// On an error — a Stop is one — the history and the result still say what was
// done: the caller persists them, and the half that failed is part of the
// turn like the ones before it.
func ContinueInSwitchedMode(
	ctx context.Context,
	llmClient llm.Client,
	validator *schema.Validator,
	toolRunner *tools.Runner,
	opts Options,
	history []llm.Message,
	res *Result,
	prepare SwitchPreparer,
) ([]llm.Message, *Result, error) {
	from := opts.Mode
	if from == "" {
		from = ModeBuild
	}
	for n := 1; res != nil && res.SwitchToMode != ""; n++ {
		to := res.SwitchToMode
		res.SwitchToMode = ""
		next := switchedOptions(opts, res, from, to)
		next.modeSwitchesSpent = n >= maxModeSwitches
		client := llmClient
		if prepare != nil {
			c, err := prepare(from, to, &next)
			if err != nil {
				keepStaged(ctx, toolRunner, opts, res)
				return history, res, fmt.Errorf("switch to %s mode: %w", to, err)
			}
			if c != nil {
				client = c
			}
		}
		ag, err := New(client, validator, toolRunner, next)
		if err != nil {
			keepStaged(ctx, toolRunner, opts, res)
			return history, res, err
		}
		if next.OnStepHistory != nil {
			// The switch is a step of the turn: a crash from here on resumes
			// in the new mode, and does not ask the user again.
			snap := append([]llm.Message(nil), history...)
			agentformat.SafeRun("OnStepHistory", func() { next.OnStepHistory(res.Steps, snap, res.HistoryRewritten) })
		}
		outHist, nextRes, err := ag.Run(ctx, history, modeSwitchedQuery(from, to))
		if outHist != nil {
			history = outHist
		}
		if err != nil {
			if nextRes == nil {
				nextRes = ag.unfinishedResult()
			}
			res = mergeAgentResults(res, nextRes)
			keepStaged(ctx, toolRunner, opts, res)
			return history, res, err
		}
		pending := Mode("")
		if nextRes != nil {
			pending = nextRes.SwitchToMode
		}
		res = mergeAgentResults(res, nextRes)
		res.SwitchToMode = pending
		from = to
	}
	return history, res, nil
}

// switchedOptions is opts for the half that runs in to, going on from what res
// says of the turn so far.
func switchedOptions(opts Options, res *Result, from, to Mode) Options {
	next := opts
	next.Mode = to
	next.JustSwitchedFromPlan = from == ModePlan && to == ModeBuild
	// Carry todos written so far; otherwise InitialTodos stays at the
	// pre-turn snapshot and the merge can wipe the checklist.
	if len(res.Todos) > 0 {
		next.InitialTodos = append([]tools.TodoItem(nil), res.Todos...)
	}
	// What the turn read before the switch is in this half's history: an ask
	// turn that read a web page is no less tainted for going on in build.
	if res.tainted != "" {
		next.Tainted = res.tainted
	}
	// "Rewritten" is said of the turn, not of this half (Options.OnStepHistory).
	if inner := opts.OnStepHistory; inner != nil && res.HistoryRewritten {
		next.OnStepHistory = func(step int, history []llm.Message, _ bool) { inner(step, history, true) }
	}
	return next
}

// unfinishedResult is what is known of a run that ended in an error.
func (a *Agent) unfinishedResult() *Result {
	res := &Result{
		Todos:         a.todos,
		ApplyResponse: a.turnCommitted,
		Applied:       a.turnCommitted != nil,
		tainted:       a.taintSource(),
	}
	if a.loop != nil {
		res.Steps = a.loop.steps
		res.HistoryRewritten = a.loop.historyRewritten
	}
	return res
}

// keepStaged puts what a preview has staged into the result of a turn that
// ended in an error: a result without them says that nothing is pending.
func keepStaged(ctx context.Context, toolRunner *tools.Runner, opts Options, res *Result) {
	if opts.Apply {
		return
	}
	ctx = context.WithoutCancel(ctx) // the error may be the user's Stop
	staged := toolRunner.StagedOps(tools.LayerContext(ctx))
	if len(staged) == 0 {
		return
	}
	res.Ops = staged
	if resp, err := toolRunner.FSApplyOps(ctx, tools.FSApplyOpsRequest{Ops: staged, DryRun: true}); err == nil {
		res.ApplyResponse = resp
	}
}
