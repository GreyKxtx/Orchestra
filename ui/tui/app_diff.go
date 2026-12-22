package tui

import (
	"github.com/orchestra/orchestra/ui/tui/rpcclient"
	"github.com/orchestra/orchestra/ui/tui/state"
)

// buildDiffFiles converts lastCommitDiff to session DiffFile slice.
func (a *App) buildDiffFiles() []state.DiffFile {
	if len(a.lastCommitDiff) == 0 {
		return nil
	}
	out := make([]state.DiffFile, len(a.lastCommitDiff))
	for i, fd := range a.lastCommitDiff {
		out[i] = state.DiffFile{Path: fd.Path, Before: fd.Before, After: fd.After}
	}
	return out
}

func (a *App) showCommitDiff() {
	if len(a.lastCommitDiff) == 0 && !a.session.HasDiff() {
		return
	}
	// Prefer toggling in-chat RoleDiff when lastCommitDiff is empty (reopen).
	if len(a.lastCommitDiff) == 0 {
		if a.session.ToggleLastDiff() {
			a.review.SetShown(a.session.HasDiff())
			a.syncDiffReviewCursor()
			a.chat.SetMessages(a.session.Messages)
			a.layout()
			a.updateStatusHints()
		}
		return
	}
	if a.review.Shown() {
		a.session.RemoveDiff()
		a.review.Hide()
		a.chat.SetDiffReviewCursor(-1)
	} else {
		a.session.AddDiffFiles(a.buildDiffFiles())
		a.session.ExpandLastDiff()
		a.review.Show()
	}
	a.syncDiffReviewCursor()
	a.chat.SetMessages(a.session.Messages)
	a.layout()
	a.updateStatusHints()
}

// syncDiffStateFromSession rebuilds lastCommitDiff from the newest diff row so
// /diff and d work after session reopen.
func (a *App) syncDiffStateFromSession() {
	a.lastCommitDiff = nil
	a.review.SetShown(false)
	last := a.session.LastDiffIndex()
	if last < 0 {
		return
	}
	m := a.session.Messages[last]
	for _, df := range m.DiffFiles {
		a.lastCommitDiff = append(a.lastCommitDiff, rpcclient.FileDiff{Path: df.Path, Before: df.Before, After: df.After})
	}
	a.review.SetShown(true)
	if m.DiffExpanded {
		a.review.ResetCursor()
	}
}
