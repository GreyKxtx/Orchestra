package permission

import (
	"context"
	"sync/atomic"
)

// A call can wait for the person where its context does not reach: an MCP
// server's question arrives on its own goroutine. Whoever sees that marks the
// call's context, and the call's time is then not the tool's to report.

type waitMarkKey struct{}

// WithWaitMark returns ctx carrying a mark that MarkWait sets.
func WithWaitMark(ctx context.Context) (context.Context, *atomic.Bool) {
	mark := new(atomic.Bool)
	return context.WithValue(ctx, waitMarkKey{}, mark), mark
}

// MarkWait says the call behind ctx waited for the person for a time nobody
// measured.
func MarkWait(ctx context.Context) {
	if mark, ok := ctx.Value(waitMarkKey{}).(*atomic.Bool); ok {
		mark.Store(true)
	}
}
