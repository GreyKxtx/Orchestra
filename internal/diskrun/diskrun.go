// Package diskrun tells the turn behind a context that a program is about to
// run in the workspace itself, where it may change any file: a hook, a linter.
// It is a package of its own so that whoever starts such a program needs
// nothing of the tools.
package diskrun

import "context"

type markKey struct{}

// WithMark makes mark what Ran calls for ctx.
func WithMark(ctx context.Context, mark func()) context.Context {
	return context.WithValue(ctx, markKey{}, mark)
}

// Ran says that a program is about to run in the workspace. Without a turn
// behind ctx nobody is told.
func Ran(ctx context.Context) {
	if mark, _ := ctx.Value(markKey{}).(func()); mark != nil {
		mark()
	}
}
