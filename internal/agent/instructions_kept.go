package agent

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/agent/digest"
	agenthistory "github.com/orchestra/orchestra/internal/agent/history"
	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/tools"
	"github.com/orchestra/orchestra/internal/tools/fs"
	"github.com/orchestra/orchestra/llm"
)

// The project document and a folder's rules reach an agent in its system
// prompt or in front of a file it read (tools.discoverInstructions). The read
// goes when the history is cut or summarised, so every request is looked at as
// it is sent: what was given and is in none of its messages is lost. A
// folder's rules are then forgotten and come with the next read there; the
// document goes into the leading message, which no cut takes.

// keptInstructions is what one Run knows of them. Its maps go by
// tools.InstructionSource.
type keptInstructions struct {
	lead   map[string]string // the document's parts for the leading message, read once
	tooBig map[string]bool   // left out of a request, and said so
	// The read answers of this Run by the hash of their text, also as they
	// are sent: a call written in the text of an answer has no name in the
	// history. After a resume they are unknown and the text is given again.
	answers map[[sha256.Size]byte]bool
}

// noteRead remembers a message that the read tool answered with.
func (k *keptInstructions) noteRead(tool, message string) {
	if tool != "read" || !strings.Contains(message, tools.InstructionLabel) {
		return
	}
	if k.answers == nil {
		k.answers = map[[sha256.Size]byte]bool{}
	}
	k.answers[sha256.Sum256([]byte(message))] = true
}

// instructionPart is one file's text in a message.
type instructionPart struct {
	file string
	text string // from its label on
}

func (p instructionPart) source() string { return tools.InstructionSource(p.file) }

// splitInstructions takes apart the parts joined by tools.InstructionSep. No part can
// hold another's label (tools.instructionPart).
func splitInstructions(text string) []instructionPart {
	var parts []instructionPart
	for text != "" {
		part, rest, _ := strings.Cut(text, tools.InstructionSep+tools.InstructionLabel)
		if rest != "" {
			rest = tools.InstructionLabel + rest
		}
		text = rest
		label, _, ok := strings.Cut(part, ":\n")
		if file, labelled := strings.CutPrefix(label, tools.InstructionLabel); ok && labelled {
			parts = append(parts, instructionPart{file: file, text: part})
		}
	}
	return parts
}

// readAnswer is an answer of the read tool that opens with instructions.
type readAnswer struct {
	before, after string // what stands around the answer's JSON
	answer        fs.FSReadResponse
	parts         []instructionPart
	content       string // the file's own
}

// text is the message with these parts in place of the ones it had.
func (r readAnswer) text(parts []string) (string, bool) {
	r.answer.Content = r.content
	if len(parts) > 0 {
		r.answer.Content = fs.WithReminder(strings.Join(parts, tools.InstructionSep), r.content)
	}
	data, err := json.Marshal(r.answer)
	return r.before + string(data) + r.after, err == nil
}

// readAnswers finds, by index, the messages the runtime put instructions into.
// It is the call that tells, and the place in its answer: the text of a
// person, of a goal or of another tool may look the same and is theirs.
func (k *keptInstructions) readAnswers(messages []llm.Message) map[int]readAnswer {
	found := map[int]readAnswer{}
	reads := map[string]bool{}
	for i, msg := range messages {
		if msg.Role == llm.RoleAssistant {
			reads = map[string]bool{}
			for _, call := range msg.ToolCalls {
				if digest.NormalizeToolName(call.Function.Name) == "read" {
					reads[call.ID] = true
				}
			}
			continue
		}
		if msg.Role != llm.RoleTool || !strings.Contains(msg.Content, tools.InstructionLabel) {
			continue
		}
		if !reads[msg.ToolCallID] && !k.answers[sha256.Sum256([]byte(msg.Content))] {
			continue
		}
		if r, ok := parseReadAnswer(msg.Content); ok {
			found[i] = r
		}
	}
	return found
}

// parseReadAnswer reads the answer's JSON. A hook's note may stand before it,
// with JSON of its own.
func parseReadAnswer(text string) (readAnswer, bool) {
	const open = `{"path":`
	for at := strings.Index(text, open); at >= 0; {
		r := readAnswer{before: text[:at]}
		dec := json.NewDecoder(strings.NewReader(text[at:]))
		if dec.Decode(&r.answer) == nil && r.answer.FileHash != "" {
			r.after = text[at+int(dec.InputOffset()):]
			var reminder string
			reminder, r.content = fs.CutReminder(r.answer.Content)
			r.parts = splitInstructions(reminder)
			return r, len(r.parts) > 0
		}
		next := strings.Index(text[at+1:], open)
		if next < 0 {
			break
		}
		at += 1 + next
	}
	return readAnswer{}, false
}

// messageText is the text a leading message with images has in its first part.
func messageText(msg llm.Message) string {
	if len(msg.Parts) > 0 && msg.Parts[0].Kind == llm.PartText {
		return msg.Parts[0].Text
	}
	return msg.Content
}

func withText(msg llm.Message, text string) llm.Message {
	if len(msg.Parts) > 0 && msg.Parts[0].Kind == llm.PartText {
		msg.Parts = slices.Clone(msg.Parts)
		msg.Parts[0].Text = text
	} else {
		msg.Content = text
	}
	return msg
}

// withoutRepeats leaves the newest copy of each part, and none of those in
// have. It changes no message of the caller's.
func (k *keptInstructions) withoutRepeats(messages []llm.Message, have map[string]bool) []llm.Message {
	return k.withoutRepeatsFrom(messages, 0, have)
}

// withoutRepeatsFrom is withoutRepeats for the messages from start on.
func (k *keptInstructions) withoutRepeatsFrom(messages []llm.Message, start int, have map[string]bool) []llm.Message {
	answers := k.readAnswers(messages)
	if len(answers) == 0 {
		return messages
	}
	have = cloneSet(have)
	out := slices.Clone(messages)
	for i := len(messages) - 1; i >= start; i-- {
		var keep []string
		for _, p := range answers[i].parts {
			if !have[p.source()] {
				have[p.source()] = true
				keep = append(keep, p.text)
			}
		}
		if len(keep) == len(answers[i].parts) {
			continue
		}
		if text, ok := answers[i].text(keep); ok {
			out[i].Content = text
			k.noteRead("read", text)
		}
	}
	return out
}

func cloneSet(set map[string]bool) map[string]bool {
	out := make(map[string]bool, len(set))
	for k, v := range set {
		out[k] = v
	}
	return out
}

// fitInstructions cuts a request to budget bytes (0: no limit) and sees to the
// instructions in it: each is there once, the document also when the cut took
// the read that brought it. A request made longer comes here again: inLead is
// what the first pass returned, the sources it put into the leading message.
func (a *Agent) fitInstructions(ctx context.Context, messages []llm.Message, budget int, inLead map[string]bool, cut func([]llm.Message) []llm.Message) ([]llm.Message, map[string]bool) {
	system := cloneSet(inLead)
	if a.carriesMemory() {
		if a.injectedMemory().ProjectDoc != "" {
			system[tools.InstructionSource("ORCHESTRA.md")] = true
		}
		system[tools.InstructionSource(memory.LocalInstructionsFile)] = true
	}
	for _, p := range splitInstructions(a.queryInstructions) {
		system[p.source()] = true
	}
	messages = a.kept.withoutRepeats(messages, system)
	out := cut(messages)
	// The newest reads may not fit because of the instructions before them.
	// They go without: a model that never sees its read asks for it again.
	var stripped map[string]bool
	if !keepsNewest(out, messages) {
		if bare, from := a.kept.withoutNewest(messages); len(from) > 0 {
			if cutBare := cut(bare); keepsNewest(cutBare, bare) {
				messages, out, stripped = bare, cutBare, from
			}
		}
	}

	given := a.tools.GivenInstructions(ctx)
	if len(given) == 0 {
		return out, inLead
	}
	present := a.kept.presentIn(out, system)
	var lead []string
	var files []string
	leadHas := cloneSet(system)
	for _, file := range given {
		if source := tools.InstructionSource(file); isRootSource(source) && !present[source] {
			if part := a.leadPart(ctx, file); part != "" {
				lead, files = append(lead, part), append(files, file)
				leadHas[source] = true
			}
		}
	}
	if len(lead) > 0 {
		// The history's copy may fit again in a later request: not beside this one.
		with := slices.Clone(a.kept.withoutRepeats(messages, leadHas))
		with[1] = withText(with[1], messageText(with[1])+"\n\n"+fs.WithReminder(strings.Join(lead, tools.InstructionSep), ""))
		if with = cut(with); (budget <= 0 || historyBytes(with) <= budget) && (keepsNewest(with, messages) || !keepsNewest(out, messages)) {
			out, inLead = with, leadHas
			present = a.kept.presentIn(out, leadHas)
		} else {
			for _, file := range files {
				a.instructionsTooBig(file)
			}
		}
	}

	for _, file := range given {
		source := tools.InstructionSource(file)
		switch {
		case present[source] || isRootSource(source):
		default:
			if stripped[source] {
				a.instructionsTooBig(file) // beside this read; a smaller one may bring them
			}
			a.tools.ForgetInstructions(ctx, file)
		}
	}
	return out, inLead
}

// withoutNewest is the request without the instructions in the answers to the
// newest calls, and what they were from.
func (k *keptInstructions) withoutNewest(messages []llm.Message) ([]llm.Message, map[string]bool) {
	start := len(messages) - 1
	for start > 2 && messages[start].Role != llm.RoleAssistant {
		start--
	}
	from := k.presentIn(messages[start:], nil)
	if len(from) == 0 {
		return messages, nil
	}
	return k.withoutRepeatsFrom(messages, start, from), from
}

// isRootSource: the project document or ORCHESTRA.local.md.
func isRootSource(source string) bool {
	return source == "." || source == memory.LocalInstructionsFile
}

func (k *keptInstructions) presentIn(messages []llm.Message, system map[string]bool) map[string]bool {
	present := cloneSet(system)
	for _, r := range k.readAnswers(messages) {
		for _, p := range r.parts {
			present[p.source()] = true
		}
	}
	return present
}

// keepsNewest reports that a cut left the newest answer of a tool. What the
// model just did is worth more to it than any instructions.
func keepsNewest(out, all []llm.Message) bool {
	if len(all) <= 2 {
		return true
	}
	if len(out) <= 2 {
		return false
	}
	last, was := newestAnswer(out), newestAnswer(all)
	return last.Role == was.Role && last.ToolCallID == was.ToolCallID && messageText(last) == messageText(was)
}

// newestAnswer is the last answer of a tool, or the last message without one.
func newestAnswer(messages []llm.Message) llm.Message {
	for i := len(messages) - 1; i > 1; i-- {
		if messages[i].Role == llm.RoleTool {
			return messages[i]
		}
	}
	return messages[len(messages)-1]
}

// leadPart is the document's text for the leading message: one for the whole
// Run, as a system prompt's is.
func (a *Agent) leadPart(ctx context.Context, file string) string {
	source := tools.InstructionSource(file)
	part, ok := a.kept.lead[source]
	if !ok {
		part = a.tools.InstructionPart(ctx, file)
		if a.kept.lead == nil {
			a.kept.lead = map[string]string{}
		}
		a.kept.lead[source] = part
	}
	return part
}

// leadReserve is the room in bytes the document takes in the leading message
// once a cut has taken the read that brought it.
func (a *Agent) leadReserve(ctx context.Context) int {
	size := 0
	for _, file := range a.tools.GivenInstructions(ctx) {
		if isRootSource(tools.InstructionSource(file)) {
			size += agenthistory.EstimateMessageSize(llm.Message{Content: fs.WithReminder(a.leadPart(ctx, file), "")})
		}
	}
	return size
}

// instructionsTooBig says once in the log what the model goes without.
func (a *Agent) instructionsTooBig(file string) {
	source := tools.InstructionSource(file)
	if a.kept.tooBig[source] {
		return
	}
	if a.kept.tooBig == nil {
		a.kept.tooBig = map[string]bool{}
	}
	a.kept.tooBig[source] = true
	note := "the prompt limit is too small for the instructions of " + file + ": they are left out"
	a.logf("%s", note)
	a.opts.AgentLogger.LogMemoryInject(note)
}

// adoptInstructions learns from the history a Run goes on with what its agent
// was given: another process may have written it. A text that is no longer
// what the file says does not count.
func (a *Agent) adoptInstructions(ctx context.Context, history []llm.Message) {
	for _, r := range a.kept.readAnswers(history) {
		for _, p := range r.parts {
			a.tools.AdoptInstructions(ctx, p.file, p.text)
		}
	}
	cut := false
	for _, msg := range history {
		cut = cut || msg.Role == llm.RoleUser &&
			(strings.HasPrefix(msg.Content, checkpointHeader) || strings.HasPrefix(msg.Content, agenthistory.GapMarkerPrefix))
	}
	// After a cut or a summary nothing tells whether it had the document. It
	// gets it with the next request, as it would have.
	if cut && !a.carriesMemory() {
		a.tools.AdoptRootInstructions(ctx)
	}
}
