package core

import (
	"errors"
	"fmt"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/lessons"
	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/protocol"
	"github.com/orchestra/orchestra/protocol/wire"
)

// RuleSuggestionPayload mirrors agent.RuleSuggestion on the wire.
type RuleSuggestionPayload = wire.RuleSuggestion

// ruleSuggestionPayload converts a turn's RuleSuggestion (or nil) into its
// wire form.
func ruleSuggestionPayload(s *agent.RuleSuggestion) *RuleSuggestionPayload {
	if s == nil {
		return nil
	}
	return &RuleSuggestionPayload{
		Dept: s.Dept, File: s.File, Count: s.Count,
		Verify: s.Verify, RuleLine: s.RuleLine, Text: s.Text,
	}
}

// --- lesson.rule_respond ---

// RuleSuggestionRespond is the human's answer to a RuleSuggestion: accept puts
// RuleLine where the model reads the project's rules (projectdoc.AddRule: the
// topic "Code rules" of a document Orchestra made, the end of any other
// instructions file); decline does nothing to any file. An answer that was
// carried out clears the (dept, file, verify) signal, so the same combination
// needs three fresh occurrences before asking again. A rule that could not be
// written keeps it, and is suggested again.
func (c *Core) RuleSuggestionRespond(params RuleSuggestionRespondParams) (*RuleSuggestionRespondResult, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "core is nil", nil)
	}
	root := c.workspaceRoot
	if params.Accept {
		if err := appendProjectInstructionsLine(root, params.RuleLine); err != nil {
			return nil, ruleError(err)
		}
	}
	lessons.ClearRuleSignal(root, params.Dept, lessons.FileAntiPatternKey(params.File, params.Verify, ""))
	return &RuleSuggestionRespondResult{Applied: params.Accept}, nil
}

// appendProjectInstructionsLine adds line as a new bullet to whichever file
// backs the orchestra layer, creating ORCHESTRA.md if none exists yet.
func appendProjectInstructionsLine(root, line string) error {
	// Memory knows one file more than the document's store: ORCHESTRA.local.md
	// on its own.
	_, name := memory.FindProjectInstructions(root)
	return projectdoc.Open(root).AddRule(line, name)
}

// ruleError says what the person can do about a rule that was not written.
func ruleError(err error) error {
	var over *projectdoc.OverLimitError
	switch {
	case errors.As(err, &over):
		topic, _ := projectdoc.TopicByID(over.Topic)
		return protocol.NewError(protocol.InvalidParams, fmt.Sprintf(
			"the rule does not fit into %q: with it the topic takes %d tokens of %d. Shorten the topic in ORCHESTRA.md or in the \"Document\" tab; the rule will be suggested again.",
			topic.Title("en"), over.Tokens, over.Limit),
			map[string]any{"topic": string(over.Topic), "tokens": over.Tokens, "limit": over.Limit})
	case errors.Is(err, projectdoc.ErrStale):
		return protocol.NewError(protocol.StaleContent,
			"the project's instructions file kept changing while the rule was being written, so the rule was not added. It will be suggested again.", nil)
	case errors.Is(err, projectdoc.ErrBadLine), errors.Is(err, projectdoc.ErrBreaksTopics):
		return protocol.NewError(protocol.InvalidParams, err.Error(), nil)
	}
	return err
}

// The wire types of this file live in protocol/wire (ARCH-4); the aliases
// keep the package's names.
type (
	RuleSuggestionRespondParams = wire.RuleSuggestionRespondParams
	RuleSuggestionRespondResult = wire.RuleSuggestionRespondResult
)
