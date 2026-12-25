package uimodel

import "testing"

// That a file was not checked is news, not a step that is tried again.
func TestNoticeOf_AnUncheckedFile(t *testing.T) {
	const text = "syntax not checked: a.ts: too deep"
	if kind, got := noticeOf(text); kind != SystemKindInfo || got != text {
		t.Errorf("%q, %q", kind, got)
	}
}
