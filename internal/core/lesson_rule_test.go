package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/internal/lessons"
	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/protocol"
)

func TestRPC_LessonRuleRespond_AcceptAppendsToOrchestraMD(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "ORCHESTRA.md"), []byte("Team rules.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, h := setupInitializedCore(t, root, &fixedLLM{})
	params := RuleSuggestionRespondParams{
		Accept:   true,
		Dept:     "engineering",
		File:     "src/App.jsx",
		Verify:   "StaleContent: search block not found",
		RuleLine: "Перед правкой src/App.jsx — прочитать файл целиком",
	}
	raw, _ := json.Marshal(params)
	out, err := h.Handle(context.Background(), "lesson.rule_respond", raw)
	if err != nil {
		t.Fatalf("lesson.rule_respond: %v", err)
	}
	res, ok := out.(*RuleSuggestionRespondResult)
	if !ok {
		t.Fatalf("unexpected result type %T", out)
	}
	if !res.Applied {
		t.Fatal("Applied = false, want true on accept")
	}

	data, err := os.ReadFile(filepath.Join(root, "ORCHESTRA.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Team rules.") {
		t.Errorf("existing content lost: %q", data)
	}
	if !strings.Contains(string(data), "src/App.jsx") {
		t.Errorf("rule line not appended: %q", data)
	}
}

func TestRPC_LessonRuleRespond_AcceptCreatesFileWhenMissing(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()

	_, h := setupInitializedCore(t, root, &fixedLLM{})
	params := RuleSuggestionRespondParams{
		Accept:   true,
		Dept:     "engineering",
		File:     "src/App.jsx",
		Verify:   "StaleContent",
		RuleLine: "Перед правкой src/App.jsx — прочитать файл целиком",
	}
	raw, _ := json.Marshal(params)
	if _, err := h.Handle(context.Background(), "lesson.rule_respond", raw); err != nil {
		t.Fatalf("lesson.rule_respond: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(root, "ORCHESTRA.md"))
	if err != nil {
		t.Fatalf("ORCHESTRA.md must be created, got: %v", err)
	}
	if !strings.Contains(string(data), "src/App.jsx") {
		t.Errorf("rule line missing: %q", data)
	}
}

// A2's fallback chain must be respected: appending must land in whichever
// file is actually feeding the agent (AGENTS.md here), not create a second,
// competing ORCHESTRA.md the fallback logic would then ignore.
func TestRPC_LessonRuleRespond_AcceptRespectsFallbackFile(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("Agents rules.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, h := setupInitializedCore(t, root, &fixedLLM{})
	params := RuleSuggestionRespondParams{Accept: true, Dept: "engineering", File: "a.go", Verify: "x", RuleLine: "rule for a.go"}
	raw, _ := json.Marshal(params)
	if _, err := h.Handle(context.Background(), "lesson.rule_respond", raw); err != nil {
		t.Fatalf("lesson.rule_respond: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "ORCHESTRA.md")); err == nil {
		t.Fatal("must not create a competing ORCHESTRA.md when AGENTS.md already exists")
	}
	data, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "rule for a.go") {
		t.Errorf("rule line not appended to the fallback file: %q", data)
	}
}

func TestRPC_LessonRuleRespond_DeclineDoesNotTouchAnyFile(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()

	_, h := setupInitializedCore(t, root, &fixedLLM{})
	params := RuleSuggestionRespondParams{Accept: false, Dept: "engineering", File: "src/App.jsx", Verify: "x", RuleLine: "should never be written"}
	raw, _ := json.Marshal(params)
	out, err := h.Handle(context.Background(), "lesson.rule_respond", raw)
	if err != nil {
		t.Fatalf("lesson.rule_respond: %v", err)
	}
	if out.(*RuleSuggestionRespondResult).Applied {
		t.Error("Applied = true, want false on decline")
	}
	if _, err := os.Stat(filepath.Join(root, "ORCHESTRA.md")); err == nil {
		t.Fatal("declining must not create ORCHESTRA.md")
	}
}

// Whichever way the human answers, the signal must reset — otherwise the
// very next occurrence re-prompts immediately instead of needing three more.
func TestRPC_LessonRuleRespond_ClearsTheSignalEitherWay(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()
	key := lessons.FileAntiPatternKey("src/App.jsx", "StaleContent", "")
	lessons.BumpRuleSignal(root, "engineering", key)
	lessons.BumpRuleSignal(root, "engineering", key)
	if got := lessons.BumpRuleSignal(root, "engineering", key); got != 3 {
		t.Fatalf("setup: count = %d, want 3", got)
	}

	_, h := setupInitializedCore(t, root, &fixedLLM{})
	params := RuleSuggestionRespondParams{Accept: false, Dept: "engineering", File: "src/App.jsx", Verify: "StaleContent"}
	raw, _ := json.Marshal(params)
	if _, err := h.Handle(context.Background(), "lesson.rule_respond", raw); err != nil {
		t.Fatalf("lesson.rule_respond: %v", err)
	}

	if got := lessons.BumpRuleSignal(root, "engineering", key); got != 1 {
		t.Errorf("count after respond = %d, want 1 (cleared then bumped once)", got)
	}
}

// The turn result's RuleSuggestion must reach the RPC client as JSON, not
// get dropped on the floor between agent.Result and SessionMessageResult.
func TestRuleSuggestionPayload_MirrorsAgentRuleSuggestion(t *testing.T) {
	sug := &agent.RuleSuggestion{
		Dept: "engineering", File: "src/App.jsx", Count: 3,
		Verify: "StaleContent", RuleLine: "read first", Text: "3x StaleContent on src/App.jsx",
	}
	got := ruleSuggestionPayload(sug)
	if got == nil {
		t.Fatal("payload must not be nil for a non-nil suggestion")
	}
	if got.File != sug.File || got.Count != sug.Count || got.RuleLine != sug.RuleLine || got.Text != sug.Text || got.Dept != sug.Dept || got.Verify != sug.Verify {
		t.Errorf("payload = %+v, want a field-for-field mirror of %+v", got, sug)
	}
	if ruleSuggestionPayload(nil) != nil {
		t.Error("payload for a nil suggestion must be nil")
	}
}

var testRule = RuleSuggestionRespondParams{
	Accept: true, Dept: "engineering", File: "src/App.jsx", Verify: "StaleContent", RuleLine: "read src/App.jsx whole first",
}

// ruleProject has a rule suggested (three repeats) and the files given.
func ruleProject(t *testing.T, files map[string]string) (*Core, string) {
	t.Helper()
	isolateHome(t)
	root := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for range lessons.RuleSuggestThreshold {
		bumpTestRule(root)
	}
	c, _ := setupInitializedCore(t, root, &fixedLLM{})
	return c, root
}

func bumpTestRule(root string) int {
	return lessons.BumpRuleSignal(root, testRule.Dept, lessons.FileAntiPatternKey(testRule.File, testRule.Verify, ""))
}

func readProjectFile(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func document(text map[projectdoc.TopicID]string) string {
	d := projectdoc.Parse([]byte(projectdoc.Marker + "\n\n## About\n"))
	for _, topic := range projectdoc.Topics {
		d = d.With(topic.ID, text[topic.ID])
	}
	return string(d.Bytes())
}

func TestLessonRule_GoesToTheRulesTopic(t *testing.T) {
	before := map[projectdoc.TopicID]string{projectdoc.TopicAbout: "A.", projectdoc.TopicRules: "- One.", projectdoc.TopicDecisions: "- D."}
	c, root := ruleProject(t, map[string]string{"ORCHESTRA.md": document(before), "CLAUDE.md": "theirs"})
	res, err := c.RuleSuggestionRespond(testRule)
	if err != nil || !res.Applied {
		t.Fatalf("%+v, %v", res, err)
	}
	before[projectdoc.TopicRules] += "\n- " + testRule.RuleLine
	if got := readProjectFile(t, root, "ORCHESTRA.md"); got != document(before) {
		t.Errorf("got\n%s", got)
	}
	if readProjectFile(t, root, "CLAUDE.md") != "theirs" {
		t.Error("the other file changed")
	}
	if n := bumpTestRule(root); n != 1 {
		t.Errorf("the count was not cleared: %d", n)
	}
}

// Nothing is written into an empty document while another file is read: with
// its first text the model would stop reading that file, and nobody agreed.
func TestLessonRule_AnEmptyDocumentLeavesTheOtherFileRead(t *testing.T) {
	c, root := ruleProject(t, map[string]string{"ORCHESTRA.md": document(nil), "CLAUDE.md": "theirs\n"})
	if _, err := c.RuleSuggestionRespond(testRule); err != nil {
		t.Fatal(err)
	}
	if got := readProjectFile(t, root, "CLAUDE.md"); got != "theirs\n\n- "+testRule.RuleLine+"\n" {
		t.Errorf("CLAUDE.md: %q", got)
	}
	if readProjectFile(t, root, "ORCHESTRA.md") != document(nil) {
		t.Error("the document changed")
	}
}

func TestLessonRule_FullTopicKeepsTheSignal(t *testing.T) {
	full := document(map[projectdoc.TopicID]string{projectdoc.TopicRules: strings.Repeat("x", 1200)})
	c, root := ruleProject(t, map[string]string{"ORCHESTRA.md": full})
	res, err := c.RuleSuggestionRespond(testRule)
	perr, ok := protocol.AsError(err)
	if res != nil || !ok || perr.Code != protocol.InvalidParams {
		t.Fatalf("%+v, %v", res, err)
	}
	for _, want := range []string{"Code rules", "400", "\"Document\" tab", "ORCHESTRA.md"} {
		if !strings.Contains(perr.Message, want) {
			t.Errorf("%q does not say %q", perr.Message, want)
		}
	}
	if readProjectFile(t, root, "ORCHESTRA.md") != full {
		t.Error("the document changed")
	}
	if n := bumpTestRule(root); n != 4 {
		t.Errorf("the count is %d", n)
	}
}

func TestLessonRule_FailedWriteKeepsTheSignal(t *testing.T) {
	c, root := ruleProject(t, nil)
	if err := os.Mkdir(filepath.Join(root, "ORCHESTRA.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if res, err := c.RuleSuggestionRespond(testRule); err == nil {
		t.Fatalf("written into a folder: %+v", res)
	}
	if n := bumpTestRule(root); n != 4 {
		t.Errorf("the count is %d", n)
	}
}

func TestLessonRule_HandwrittenFileGetsALine(t *testing.T) {
	for name, tc := range map[string]struct{ file, text, eol string }{
		"by hand":             {"ORCHESTRA.md", "## Code rules\n\n- One.\n\n## Other\n\ntext\n", "\n"},
		"no end of line":      {"ORCHESTRA.md", "mine", "\n"},
		"CRLF":                {"AGENTS.md", "theirs\r\n", "\r\n"},
		"personal rules only": {"ORCHESTRA.local.md", "mine\n", "\n"},
	} {
		t.Run(name, func(t *testing.T) {
			c, root := ruleProject(t, map[string]string{tc.file: tc.text})
			if _, err := c.RuleSuggestionRespond(testRule); err != nil {
				t.Fatal(err)
			}
			if got, want := readProjectFile(t, root, tc.file), tc.text+tc.eol+"- "+testRule.RuleLine+tc.eol; got != want {
				t.Errorf("got %q", got)
			}
		})
	}
}

// Answers in two windows, and an edit of the document between them, all stay.
func TestLessonRule_ManyAtOnceLoseNothing(t *testing.T) {
	for name, text := range map[string]string{"document": document(nil), "by hand": "mine\n"} {
		t.Run(name, func(t *testing.T) {
			c, root := ruleProject(t, map[string]string{"ORCHESTRA.md": text})
			var wg sync.WaitGroup
			for i := range 8 {
				p := testRule
				p.RuleLine = fmt.Sprintf("rule number %d", i)
				wg.Go(func() {
					if _, err := c.RuleSuggestionRespond(p); err != nil {
						t.Error(err)
					}
				})
			}
			wg.Wait()
			got := readProjectFile(t, root, "ORCHESTRA.md")
			for i := range 8 {
				if strings.Count(got, fmt.Sprintf("- rule number %d\n", i)) != 1 {
					t.Errorf("rule %d:\n%s", i, got)
				}
			}
		})
	}
}

// A file that changed at every try is said in a sentence, not as an internal
// error with the store's words.
func TestLessonRule_AFileThatKeepsChangingIsExplained(t *testing.T) {
	perr, ok := protocol.AsError(ruleError(fmt.Errorf("x: %w", projectdoc.ErrStale)))
	if !ok || perr.Code != protocol.StaleContent {
		t.Fatalf("%+v", perr)
	}
	for _, want := range []string{"not added", "suggested again"} {
		if !strings.Contains(perr.Message, want) {
			t.Errorf("%q does not say %q", perr.Message, want)
		}
	}
}
