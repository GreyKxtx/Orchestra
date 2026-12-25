package agent

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	agenthistory "github.com/orchestra/orchestra/internal/agent/history"
	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/tools"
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
	tooBig map[string]bool   // left out, and said so
}

// A read's answer is JSON, where a line end is \n and < may be \u003c; the
// leading message has the text as it is.
const (
	lineEndRe   = `(?:\n|\\n)`
	jsonContent = `"content":"`
	tagRe       = `system-reminder(?:>|\\u003e)`
)

var (
	// Anchored to where the text is put: a file or a command's output that
	// quotes the label is no instruction.
	reminderRe = regexp.MustCompile(`(?s)((?:` + jsonContent + `|^|\n)(?:<|\\u003c)` + tagRe + lineEndRe + `)(Instructions from .*?)(` +
		lineEndRe + `(?:<|\\u003c)/` + tagRe + `(?:` + lineEndRe + `{2})?)`)
	partRe = regexp.MustCompile(`(?:^|` + lineEndRe + `{2}---` + lineEndRe + `{2})Instructions from ([^\n]+?):` + lineEndRe)
)

// instructionPart is one file's text in a message.
type instructionPart struct {
	file string
	text string // from its label on, as the message has it
}

func (p instructionPart) source() string { return tools.InstructionSource(p.file) }

// splitInstructions takes the parts out of a joined text.
func splitInstructions(text string) []instructionPart {
	at := partRe.FindAllStringSubmatchIndex(text, -1)
	parts := make([]instructionPart, len(at))
	for i, m := range at {
		end := len(text)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		start := m[0] + strings.Index(text[m[0]:], "Instructions from ")
		parts[i] = instructionPart{file: text[m[2]:m[3]], text: text[start:end]}
	}
	return parts
}

// instructionsOf are the parts a message carries. Text from outside may look
// like them and is not.
func instructionsOf(msg llm.Message) []instructionPart {
	m := reminderIn(msg)
	if m == nil {
		return nil
	}
	return splitInstructions(messageText(msg)[m[4]:m[5]])
}

func reminderIn(msg llm.Message) []int {
	if msg.Role != llm.RoleTool && msg.Role != llm.RoleUser {
		return nil
	}
	text := messageText(msg)
	if !strings.Contains(text, "Instructions from ") || strings.HasPrefix(text, untrustedMark) {
		return nil
	}
	m := reminderRe.FindStringSubmatchIndex(text)
	if m != nil && strings.HasPrefix(text[m[2]:m[3]], jsonContent) != (msg.Role == llm.RoleTool) {
		return nil
	}
	return m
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
func withoutRepeats(messages []llm.Message, have map[string]bool) []llm.Message {
	have = cloneSet(have)
	out := messages
	for i := len(messages) - 1; i > 0; i-- {
		parts := instructionsOf(messages[i])
		if len(parts) == 0 {
			continue
		}
		var keep []string
		for _, p := range parts {
			if !have[p.source()] {
				have[p.source()] = true
				keep = append(keep, p.text)
			}
		}
		if len(keep) == len(parts) {
			continue
		}
		text, m := messageText(messages[i]), reminderIn(messages[i])
		block := ""
		if len(keep) > 0 {
			sep := "\n\n---\n\n"
			if messages[i].Role == llm.RoleTool {
				sep = `\n\n---\n\n`
			}
			block = text[m[2]:m[3]] + strings.Join(keep, sep) + text[m[6]:m[7]]
		} else if messages[i].Role == llm.RoleTool {
			block = jsonContent
		}
		if &out[0] == &messages[0] {
			out = slices.Clone(messages)
		}
		out[i] = withText(messages[i], text[:m[0]]+block+text[m[1]:])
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
// the read that brought it.
func (a *Agent) fitInstructions(ctx context.Context, messages []llm.Message, budget int, cut func([]llm.Message) []llm.Message) []llm.Message {
	system := map[string]bool{}
	if a.carriesMemory() {
		if a.injectedMemory().ProjectDoc != "" {
			system[tools.InstructionSource("ORCHESTRA.md")] = true
		}
		system[tools.InstructionSource(memory.LocalInstructionsFile)] = true
	}
	for _, p := range splitInstructions(a.queryInstructions) {
		system[p.source()] = true
	}
	messages = withoutRepeats(messages, system)
	out := cut(messages)
	// The newest reads may not fit because of the instructions before them.
	// They go without: a model that never sees its read asks for it again.
	var stripped map[string]bool
	if !keepsNewest(out, messages) {
		if bare, from := withoutNewest(messages); len(from) > 0 {
			if cutBare := cut(bare); keepsNewest(cutBare, bare) {
				messages, out, stripped = bare, cutBare, from
			}
		}
	}

	given := a.tools.GivenInstructions(ctx)
	if len(given) == 0 {
		return out
	}
	present := presentIn(out, system)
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
		with := slices.Clone(withoutRepeats(messages, leadHas))
		with[1] = withText(with[1], messageText(with[1])+"\n\n<system-reminder>\n"+strings.Join(lead, "\n\n---\n\n")+"\n</system-reminder>\n")
		if with = cut(with); (budget <= 0 || historyBytes(with) <= budget) && (keepsNewest(with, messages) || !keepsNewest(out, messages)) {
			out = with
			present = presentIn(out, system)
		} else {
			for _, file := range files {
				a.instructionsTooBig(file)
			}
		}
	}

	for _, file := range given {
		source := tools.InstructionSource(file)
		switch {
		case present[source] || isRootSource(source) || a.kept.tooBig[source]:
		case stripped[source]:
			// It stays given: the next read would only bring it to be cut again.
			a.instructionsTooBig(file)
		default:
			a.tools.ForgetInstructions(ctx, file)
		}
	}
	return out
}

// withoutNewest is the request without the instructions in the answers to the
// newest calls, and what they were from.
func withoutNewest(messages []llm.Message) ([]llm.Message, map[string]bool) {
	start := len(messages) - 1
	for start > 2 && messages[start].Role != llm.RoleAssistant {
		start--
	}
	from := presentIn(messages[start:], nil)
	if len(from) == 0 {
		return messages, nil
	}
	// From one message before them: withoutRepeats spares the first.
	bare := slices.Clone(messages)
	copy(bare[start:], withoutRepeats(messages[start-1:], from)[1:])
	return bare, from
}

// isRootSource: the project document or ORCHESTRA.local.md.
func isRootSource(source string) bool {
	return source == "." || source == memory.LocalInstructionsFile
}

func presentIn(messages []llm.Message, system map[string]bool) map[string]bool {
	present := cloneSet(system)
	for _, msg := range messages {
		for _, p := range instructionsOf(msg) {
			present[p.source()] = true
		}
	}
	return present
}

// keepsNewest reports that a cut left the newest answer of a tool. What the model just
// did is worth more to it than any instructions.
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
	cut := false
	for _, msg := range history {
		for _, p := range instructionsOf(msg) {
			text := p.text
			if msg.Role == llm.RoleTool && json.Unmarshal([]byte(`"`+p.text+`"`), &text) != nil {
				continue
			}
			a.tools.AdoptInstructions(ctx, p.file, text)
		}
		cut = cut || msg.Role == llm.RoleUser &&
			(strings.HasPrefix(msg.Content, checkpointHeader) || strings.HasPrefix(msg.Content, agenthistory.GapMarkerPrefix))
	}
	// After a cut or a summary nothing tells whether it had the document. It
	// gets it with the next request, as it would have.
	if cut && !a.carriesMemory() {
		a.tools.AdoptRootInstructions(ctx)
	}
}
