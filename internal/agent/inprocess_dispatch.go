package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/orchestra/orchestra/internal/agent/guard"

	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/llm"
	"github.com/orchestra/orchestra/protocol/wire"
)

// inProcessCall is a gated call to a tool the agent answers itself.
type inProcessCall struct {
	id    string
	name  string
	input json.RawMessage
	step  int
	// report, when the call was announced, is what its events carry.
	report *callReport
}

// inProcessOutcome is what an in-process tool returns.
type inProcessOutcome struct {
	out []byte
	// err is a tool error: the model is told, and the breaker counts it.
	err error
	// reply, when set, is the tool message verbatim in place of out or err.
	reply string
	// early ends the turn here: a child's task_result, an approved plan_exit.
	early *Result
}

func outcome(out []byte, err error) inProcessOutcome { return inProcessOutcome{out: out, err: err} }

// inProcessTool is one entry of the table the dispatcher consults before
// tools.Runner. needs, when set, is what the tool requires of this run; a call
// without it goes on to the Runner, which does not know the tool. waits marks
// a tool that asks the person, or runs or waits on another agent that may:
// that wait is no time of its own, and its call reports no duration.
type inProcessTool struct {
	needs func(a *Agent) bool
	waits bool
	// lookup, when set, marks a tool that only tells the model something it
	// can use later, and returns what makes two calls the same one. Such calls
	// share the repeat budget of the reads, and are no progress: failures
	// before and after one are still in a row.
	lookup func(a *Agent, input json.RawMessage) json.RawMessage
	run    func(a *Agent, ctx context.Context, c inProcessCall) inProcessOutcome
}

func hasSubtasks(a *Agent) bool { return a.opts.SubtaskRunner != nil }

func runTaskTool(a *Agent, ctx context.Context, c inProcessCall) inProcessOutcome {
	return outcome(a.handleTaskTool(ctx, c.name, c.id, c.input))
}

func runTodoTool(a *Agent, _ context.Context, c inProcessCall) inProcessOutcome {
	out, err := a.handleTodoTool(c.name, c.input)
	if err == nil && c.name == "todowrite" && a.opts.OnEvent != nil {
		payload, _ := json.Marshal(a.todos)
		a.opts.OnEvent(AgentEvent{Step: c.step, Stream: llm.StreamEvent{
			Kind:    llm.StreamEventTodosUpdated,
			Content: string(payload),
		}})
	}
	return outcome(out, err)
}

// inProcessTools are the tools the agent answers itself: session state,
// delegation, skills, questions and plan mode (toolspec.Spec.InProcess). They
// were a chain of `if name == …` blocks in the serial dispatcher, each with its
// own copy of the logging, history and breaker bookkeeping.
var inProcessTools = map[string]inProcessTool{
	"task_result": {run: (*Agent).runTaskResult},
	"skill_invoke": {
		waits: true,
		needs: func(a *Agent) bool { return a.opts.SkillRunner != nil },
		run: func(a *Agent, ctx context.Context, c inProcessCall) inProcessOutcome {
			return outcome(a.handleSkillInvoke(ctx, c.input))
		},
	},
	"task":         {needs: hasSubtasks, waits: true, run: runTaskTool},
	"task_spawn":   {needs: hasSubtasks, run: runTaskTool},
	"task_wait":    {needs: hasSubtasks, waits: true, run: runTaskTool},
	"task_cancel":  {needs: hasSubtasks, run: runTaskTool},
	"send_message": {needs: hasSubtasks, waits: true, run: runTaskTool},
	"agent_post":   {needs: hasSubtasks, waits: true, run: runTaskTool},
	"task_board":   {needs: hasSubtasks, run: runTaskTool},
	"todowrite":    {run: runTodoTool},
	"todoread":     {run: runTodoTool},
	"contract_freeze": {waits: true, run: func(a *Agent, ctx context.Context, _ inProcessCall) inProcessOutcome {
		return outcome(a.handleContractFreeze(ctx))
	}},
	"lesson_promote": {run: func(a *Agent, ctx context.Context, c inProcessCall) inProcessOutcome {
		return outcome(a.handleLessonPromote(ctx, c.input))
	}},
	"playbook_promote": {run: func(a *Agent, ctx context.Context, c inProcessCall) inProcessOutcome {
		return outcome(a.handlePlaybookPromote(ctx, c.input))
	}},
	"update_working_state": {waits: true, run: func(a *Agent, ctx context.Context, c inProcessCall) inProcessOutcome {
		return outcome(a.handleUpdateWorkingState(ctx, c.input))
	}},
	"question":    {waits: true, run: (*Agent).runQuestion},
	"plan_exit":   {waits: true, run: (*Agent).runPlanExit},
	"mode_switch": {waits: true, run: (*Agent).runModeSwitch},
	toolLoad:      {lookup: (*Agent).loadKey, run: (*Agent).runToolLoad},
}

// inProcessHandler returns the handler for name when this run can serve it.
func (a *Agent) inProcessHandler(name string) (inProcessTool, bool) {
	t, found := inProcessTools[name]
	if !found || (t.needs != nil && !t.needs(a)) {
		return inProcessTool{}, false
	}
	return t, true
}

// runInProcessTool runs a gated in-process call and does its bookkeeping.
//
// These tools bypass tools.Runner, so the Runner's llm_log entries are
// mirrored here — otherwise a delegated subtask, a checklist or a skill is
// indistinguishable, in the log, from work the parent did inline, and the
// eval's tool_used check, which reads these entries, could never pass.
func (a *Agent) runInProcessTool(ctx context.Context, cb *guard.CircuitBreaker, history *[]llm.Message, c inProcessCall, t inProcessTool, emitStepDone func(string)) (serialToolOutcome, error) {
	if a.opts.AgentLogger != nil {
		a.opts.AgentLogger.LogToolCall(c.name, len(c.input), string(c.input))
	}
	var key json.RawMessage
	if t.lookup != nil {
		key = t.lookup(a, c.input)
		if blocked, cbErr := a.repeatRefusal(cb, history, ToolCall{ID: c.id, Name: c.name, Input: key}, c.report); blocked {
			return serialToolOutcome{}, cbErr
		}
	}
	start := time.Now()
	handoff := &taintHandoff{source: a.taintSource()}
	res := t.run(a, context.WithValue(ctx, taintHandoffKey{}, handoff), c)
	content := res.reply
	switch {
	case res.early != nil && res.early.SubtaskResult != "":
		content = res.early.SubtaskResult
	case content == "" && res.err != nil:
		content = formatToolErrorJSON(c.name, c.input, res.err)
	case content == "":
		content = string(res.out)
	}
	if a.opts.AgentLogger != nil {
		a.opts.AgentLogger.LogToolResult(c.name, len(content), time.Since(start).Milliseconds(), errText(res.err), content)
	}
	took := time.Since(start)
	if t.waits {
		took = noDuration
	}
	a.ran(ctx, c.report, took, []byte(content), res.err)
	a.reportCallEnd(c.report, []byte(content), res.err)
	if res.early != nil {
		// A switch goes on with this history: the call must have its answer,
		// or the next half starts on an assistant call with no reply.
		if res.early.SwitchToMode != "" {
			*history = append(*history, llm.Message{Role: llm.RoleTool, ToolCallID: c.id, Content: res.reply})
		}
		emitStepDone("final")
		return serialToolOutcome{EarlyResult: res.early}, nil
	}
	a.observeWorkingTool(c.name, c.input, res.out, res.err)
	// A child's result is untrusted when the child read untrusted text.
	source := untrustedSource(c.name, res.out)
	if read := handoff.reported(); source == "" && read != "" {
		source = childSource("", read)
	}
	*history = append(*history, llm.Message{Role: llm.RoleTool, ToolCallID: c.id, Content: a.takeIn(source, content)})
	if res.err != nil {
		if cbErr := cb.RecordToolErrorDetail(c.name, res.err); cbErr != nil {
			return serialToolOutcome{}, cbErr
		}
		return serialToolOutcome{}, nil
	}
	if t.lookup != nil {
		if hint := cb.RecordReadOnlyCall(c.name, key); hint != "" {
			*history = append(*history, llm.Message{Role: llm.RoleUser, Content: hint})
		}
		return serialToolOutcome{}, nil
	}
	cb.ResetToolErrors()
	return serialToolOutcome{}, nil
}

// runTaskResult ends a child's turn with its result.
func (a *Agent) runTaskResult(_ context.Context, c inProcessCall) inProcessOutcome {
	if !a.opts.IsChild {
		return inProcessOutcome{err: fmt.Errorf("task_result is only valid in subtask / skill_invoke child agents; main agents must emit a normal final response with patches")}
	}
	var req struct {
		Content string `json:"content"`
	}
	_ = json.Unmarshal(c.input, &req)
	// An empty content ends the child with nothing to say, and an empty
	// answer is read downstream as a successful one: workerTaskResultSuccess
	// treats an absent status as success, so the Lead is handed
	// {"status":"verified_success","worker_result":""} — told the job is
	// done and given no account of it. The common way to get here is a
	// model guessing the argument name ({"result":...}, {"summary":...}):
	// the unmarshal above ignores the mismatch and leaves Content blank.
	// Ask for the answer again instead of finishing without one.
	if strings.TrimSpace(req.Content) == "" {
		return inProcessOutcome{err: fmt.Errorf(
			"task_result needs its content argument: the result goes in \"content\" " +
				"as a string, and every other key is ignored. Resend task_result " +
				"with {\"content\": \"<your result>\"}")}
	}
	for _, check := range []func(string) error{a.checkWorkerResultSchema, checkBlockedReasonTaxonomy, a.blockWorkerTaskResult} {
		if err := check(req.Content); err != nil {
			return inProcessOutcome{err: err}
		}
	}
	return inProcessOutcome{early: &Result{Steps: c.step, SubtaskResult: req.Content, Todos: a.todos}}
}

var errQuestionUnavailable = errors.New("question tool unavailable")

// runQuestion puts the model's questions to the user.
func (a *Agent) runQuestion(ctx context.Context, c inProcessCall) inProcessOutcome {
	if a.opts.QuestionAsker == nil {
		return inProcessOutcome{reply: `{"error":"question tool unavailable"}`, err: errQuestionUnavailable}
	}
	var raw struct {
		Questions json.RawMessage `json:"questions"`
	}
	if err := json.Unmarshal(c.input, &raw); err != nil {
		return inProcessOutcome{err: err}
	}
	// A local model often sends the array as a JSON string. Refusing it sent
	// the model round again, and the user was asked the same thing twice.
	qs := raw.Questions
	var inner string
	if json.Unmarshal(qs, &inner) == nil {
		qs = json.RawMessage(inner)
	}
	var req struct{ Questions []tools.QuestionItem }
	if len(qs) > 0 {
		if err := json.Unmarshal(qs, &req.Questions); err != nil {
			return inProcessOutcome{err: fmt.Errorf(`"questions" must be an array of {"question": "...", "options": ["..."]}: %w`, err)}
		}
	}
	// A model that flattens the argument — {"question": "..."} instead of
	// {"questions": [{"question": "..."}]} — unmarshals cleanly into an
	// empty slice. That used to reach the asker as a prompt with no question
	// in it and come back to the model as {"answers":[]}: the user, it seemed,
	// had nothing to say. Refuse instead, and say which shape is wanted.
	if len(req.Questions) == 0 {
		return inProcessOutcome{err: fmt.Errorf(`no questions to ask: the argument is {"questions": [{"question": "...", "options": ["..."]}]} — an array under "questions", even for one question`)}
	}
	for _, item := range req.Questions {
		if strings.TrimSpace(item.Question) == "" {
			return inProcessOutcome{err: fmt.Errorf(`every entry in "questions" needs a non-empty "question"`)}
		}
	}
	answers, err := a.opts.QuestionAsker.Ask(ctx, req.Questions)
	if err != nil {
		return inProcessOutcome{err: err}
	}
	a.logQuestionAnswers(req.Questions, answers)
	b, _ := json.Marshal(map[string]any{"answers": answers})
	return inProcessOutcome{out: b}
}

// runPlanExit asks the user whether to leave plan mode for build: the plan
// mode's own mode_switch, which a no leaves planning rather than declined.
func (a *Agent) runPlanExit(ctx context.Context, c inProcessCall) inProcessOutcome {
	if a.opts.QuestionAsker == nil {
		return inProcessOutcome{reply: `{"status":"refused","message":"plan_exit is unavailable in non-interactive mode. Finish with a final answer — the user will switch modes manually if needed."}`}
	}
	if a.opts.modeSwitchesSpent {
		return inProcessOutcome{reply: switchReply("refused", "", switchesSpentNote, "")}
	}
	reason := "the plan is ready"
	if a.userSpeaksRussian {
		reason = "план готов"
	}
	q := modeSwitchQuestion(ModePlan, ModeBuild, reason, a.userSpeaksRussian)
	q.Kind = wire.QuestionPlan
	answers, err := a.opts.QuestionAsker.Ask(ctx, []tools.QuestionItem{q})
	said := answerInWords(answers, q.Options)
	if err == nil && len(answers) > 0 && isYesAnswer(answers[0], q.Options[0]) {
		return inProcessOutcome{
			reply: switchReply("switched", ModeBuild, "The plan was approved; the turn goes on in build mode.", said),
			early: &Result{Steps: c.step, SwitchToMode: ModeBuild, Todos: a.todos},
		}
	}
	return inProcessOutcome{reply: switchReply("continue", "", "Continue planning. Refine the plan and call plan_exit again when ready.", said)}
}
