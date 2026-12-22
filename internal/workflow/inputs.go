package workflow

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// stageInputs fills in the references of the stages' inputs:
//
//	$ARGUMENTS         the task the workflow was started with
//	$RUNTIME_EVIDENCE  the spans of the trace the run was given, if any
//	$RETRY             which attempt of the stage this is, from the second on
//	{ID.output}        what stage ID last answered
//	{ID.changes}       the files stage ID last changed, one per line
//	{ID.output:N}, {ID.changes:N}   the first N bytes of it
//
// A stage that has not run yet — a coder asked to mind a critic that comes
// after it — is empty, and so is $RETRY on the first attempt. An input whose
// references all come out empty is left out whole: without a critique, "put
// right what the critic found" is not said either. An input without a
// reference always stays, and so does one with anything to say in it.
type stageInputs struct {
	refs     *regexp.Regexp
	args     string
	evidence string
}

func newStageInputs(w *Workflow, opts RunOptions) stageInputs {
	ids := make([]string, len(w.Stages))
	for i, s := range w.Stages {
		ids[i] = regexp.QuoteMeta(s.ID)
	}
	// Longest first: alternation takes the first that matches.
	sort.Slice(ids, func(i, j int) bool { return len(ids[i]) > len(ids[j]) })
	return stageInputs{
		// Only this workflow's stages are references: braces are common in
		// what people write.
		refs: regexp.MustCompile(`\$ARGUMENTS|\$RUNTIME_EVIDENCE|\$RETRY|` +
			`\{(` + strings.Join(ids, "|") + `)\.(output|changes)(?::(\d+))?\}`),
		args:     opts.Arguments,
		evidence: opts.RuntimeEvidence,
	}
}

// query is the user turn of one attempt of s: its inputs, filled in, a blank
// line apart. A stage without inputs is given the task itself.
func (in stageInputs) query(s *Stage, attempt int, last map[string]*StageOutcome) string {
	if len(s.Inputs) == 0 {
		return in.args
	}
	parts := make([]string, 0, len(s.Inputs))
	for _, tmpl := range s.Inputs {
		if text, ok := in.fill(tmpl, attempt, last); ok {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// fill replaces every reference of tmpl in one pass, so what a stage said is
// passed on as it said it, whatever it looks like. ok is false when tmpl has
// references and none of them had anything to say.
func (in stageInputs) fill(tmpl string, attempt int, last map[string]*StageOutcome) (text string, ok bool) {
	found, filled := false, false
	text = replaceAllSubmatchFunc(in.refs, tmpl, func(m []string) string {
		found = true
		var val string
		switch m[0] {
		case "$ARGUMENTS":
			val = in.args
		case "$RUNTIME_EVIDENCE":
			val = in.evidence
		case "$RETRY":
			if attempt > 1 {
				val = strconv.Itoa(attempt)
			}
		default:
			if out := last[m[1]]; out != nil {
				val = out.Output
				if m[2] == "changes" {
					val = out.changes()
				}
			}
			val = clip(val, m[3])
		}
		filled = filled || strings.TrimSpace(val) != ""
		return val
	})
	return text, filled || !found
}

func replaceAllSubmatchFunc(re *regexp.Regexp, s string, repl func([]string) string) string {
	return re.ReplaceAllStringFunc(s, func(m string) string { return repl(re.FindStringSubmatch(m)) })
}

// clip is the first limit bytes of s, cut between characters; an empty limit
// is all of it.
func clip(s, limit string) string {
	n, err := strconv.Atoi(limit)
	if err != nil || len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "\n...(truncated)"
}
