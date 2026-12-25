package view

import (
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/uimodel"
	"github.com/orchestra/orchestra/ui/tui/state"
)

func TestRenderAssistantMessage_NoticeInChronologicalOrder(t *testing.T) {
	c := NewChat(80, 24)
	m := state.Message{
		Role: state.RoleAssistant,
		Segments: []state.Segment{
			{Kind: state.SegmentText, Text: "AAA_BEFORE"},
			{Kind: state.SegmentNotice, Text: "BBB_COMPACT", NoticeKind: state.SystemKindInfo},
			{Kind: state.SegmentText, Text: "CCC_AFTER"},
		},
	}
	out := c.renderAssistantMessage(m, 80, false, "")
	// Markdown may style tokens; match stable substrings.
	idxBefore := strings.Index(out, "AAA_")
	idxInfo := strings.Index(out, "BBB_COMPACT")
	idxAfter := strings.Index(out, "CCC_")
	if idxBefore < 0 || idxInfo < 0 || idxAfter < 0 {
		t.Fatalf("missing pieces: %q", out)
	}
	if !(idxBefore < idxInfo && idxInfo < idxAfter) {
		t.Fatalf("notice not chronological: before=%d info=%d after=%d\n%s", idxBefore, idxInfo, idxAfter, out)
	}
}

func TestLocalizeRetryHint_emptyResponse(t *testing.T) {
	got := LocalizeRetryHint("Model returned an empty response. Call a tool (read, grep, ls) or answer in plain text.")
	if got == "" || got == "Model returned an empty response. Call a tool (read, grep, ls) or answer in plain text." {
		t.Fatalf("expected Russian localization, got %q", got)
	}
}

func TestRenderSystemMessage_committed(t *testing.T) {
	out := RenderSystemMessage(state.Message{
		Role:       state.RoleSystem,
		SystemKind: state.SystemKindSuccess,
		Text:       "записано на диск: 2 ops",
	}, 80)
	if out == "" {
		t.Fatal("expected rendered system message")
	}
	if !strings.Contains(out, "Done") {
		t.Fatalf("want English Done label, got %q", out)
	}
}

func TestRenderSystemMessage_errorLabelEnglish(t *testing.T) {
	out := RenderSystemMessage(state.Message{
		Role:       state.RoleSystem,
		SystemKind: state.SystemKindError,
		Text:       "stream request failed",
	}, 80)
	if !strings.Contains(out, "Error") || !strings.Contains(out, "stream request failed") {
		t.Fatalf("want English Error label, got %q", out)
	}
	if strings.Contains(out, "Ошибка") {
		t.Fatalf("Russian label should be gone: %q", out)
	}
}

func TestRenderSystemMessage_longErrorWraps(t *testing.T) {
	long := "request failed (status 400): This model's maximum context length is 51200 tokens. However, you requested 12054 output tokens and your prompt contains at least 40000 input tokens, for a total of at least 52054 tokens."
	out := RenderSystemMessage(state.Message{
		Role:       state.RoleSystem,
		SystemKind: state.SystemKindError,
		Text:       long,
	}, 80)
	if !strings.Contains(out, "52054") {
		t.Fatalf("truncated error body, got %q", out)
	}
	if !strings.Contains(out, "\n") {
		t.Fatalf("expected wrapped lines, got single line: %q", out)
	}
}

// The rows have the core's words, the same for every client; the TUI says them
// in its language.
func TestLocalizeNotice(t *testing.T) {
	for in, want := range map[string]string{
		uimodel.StoppedNotice:                                    "ход отменён",
		"CONTEXT_COMPACTED: 40 messages -> 8":                    "Контекст сжат",
		"CONTEXT_PRESSURE at 91%":                                "Бюджет промпта",
		"mode: plan → build":                                     "режим: plan → build",
		"MAX_STEPS - history saved, continue with a new message": "Лимит шагов",
		"MAX_STEPS - tasks still running were cancelled: task_1": "отменены незаконченные задачи: task_1",
		"the turn was stopped (the same call failed 6 times); the edits it had made are kept for review": "ход остановлен",
		"Model returned an empty response. Call a tool.":                                                 "Пустой ответ модели",
		"syntax not checked: a.ts: too deep":                                                             "синтаксис не проверен: a.ts: too deep",
		"something new":                                                                                  "something new",
	} {
		if got := LocalizeNotice(in); !strings.Contains(got, want) {
			t.Errorf("LocalizeNotice(%q) = %q, want %q in it", in, got, want)
		}
	}
	// A failure is told in its own words, whatever they look like.
	if out := RenderAssistantNotice(state.SystemKindError, "mode: no such mode", 80); !strings.Contains(out, "mode: no such mode") {
		t.Errorf("error=%q", out)
	}
}

// What the person said to a running turn is the person's, and is drawn so.
func TestChat_AnInterjectionIsDrawnAsAMessage(t *testing.T) {
	draw := func(m state.Message) string {
		c := NewChat(80, 24)
		c.SetMessages([]state.Message{m})
		return c.View()
	}
	said := draw(state.Message{Role: state.RoleSystem, SystemKind: state.SystemKindInterjection, Text: "wait"})
	if want := draw(state.Message{Role: state.RoleUser, Text: "wait"}); said != want {
		t.Fatalf("interjection:\n%s\nmessage:\n%s", said, want)
	}
}

func TestSessionsDialog_AChatWithoutATitle(t *testing.T) {
	d := NewSessionsDialog([]sessionfile.Meta{{ID: "s1"}})
	if out := d.Render(100, 40); !strings.Contains(out, "без названия") {
		t.Fatalf("the row is empty:\n%s", out)
	}
}
