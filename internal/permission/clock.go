package permission

import (
	"context"
	"sync"
	"time"
)

// Clock holds the time limits of one piece of work. They stand still while the
// person is asked for it (Asking): how long somebody thinks is not the work's to
// answer for. The clock of what started the work stands still with it, or that
// limit would end both.
type Clock struct {
	parent *Clock

	mu     sync.Mutex
	open   int // questions before the person
	since  time.Time
	asked  time.Duration
	limits map[*limit]struct{}
}

type limit struct {
	left  time.Duration
	since time.Time
	timer *time.Timer
	fire  func()
}

func (l *limit) start() {
	l.since = time.Now()
	l.timer = time.AfterFunc(l.left, l.fire)
}

type clockKey struct{}

// WithClock gives what runs under the returned context a clock of its own.
func WithClock(ctx context.Context) (context.Context, *Clock) {
	parent, _ := ctx.Value(clockKey{}).(*Clock)
	c := &Clock{parent: parent, limits: map[*limit]struct{}{}}
	return context.WithValue(ctx, clockKey{}, c), c
}

// Asking stops the clock of the work behind ctx until the returned func is
// called. Without a clock it does nothing.
func Asking(ctx context.Context) (answered func()) {
	first, _ := ctx.Value(clockKey{}).(*Clock)
	for c := first; c != nil; c = c.parent {
		c.stop()
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			for c := first; c != nil; c = c.parent {
				c.goOn()
			}
		})
	}
}

func (c *Clock) stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.open++; c.open > 1 {
		return
	}
	c.since = time.Now()
	for l := range c.limits {
		if !l.timer.Stop() {
			delete(c.limits, l) // it has run out already
			continue
		}
		l.left = max(l.left-c.since.Sub(l.since), 0)
	}
}

func (c *Clock) goOn() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.open--; c.open > 0 {
		return
	}
	c.asked += time.Since(c.since)
	for l := range c.limits {
		l.start()
	}
}

// Asked is how long the clock has stood still so far.
func (c *Clock) Asked() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.open > 0 {
		return c.asked + time.Since(c.since)
	}
	return c.asked
}

// After calls fire, on its own goroutine, when d has passed on the clock. cancel
// takes it back.
func (c *Clock) After(d time.Duration, fire func()) (cancel func()) {
	l := &limit{left: d, fire: fire}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.limits[l] = struct{}{}
	if c.open == 0 {
		l.start()
	}
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.limits, l)
		if l.timer != nil {
			l.timer.Stop()
		}
	}
}

// WithTimeout is context.WithTimeout on the clock. The context has no Deadline:
// nobody knows when that will be.
func (c *Clock) WithTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	ctx := &limitedCtx{Context: parent, done: make(chan struct{})}
	unhook := context.AfterFunc(parent, func() { ctx.end(parent.Err()) })
	cancel := c.After(d, func() { ctx.end(context.DeadlineExceeded) })
	return ctx, func() {
		unhook()
		cancel()
		ctx.end(context.Canceled)
	}
}

type limitedCtx struct {
	context.Context
	done chan struct{}
	mu   sync.Mutex
	err  error
}

func (c *limitedCtx) end(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		c.err = err
		close(c.done)
	}
}

func (c *limitedCtx) Done() <-chan struct{} { return c.done }

func (c *limitedCtx) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// StopsClock is r with the clock of the work that asks stopped until r answers.
func StopsClock(r Requester) Requester {
	if r == nil {
		return nil
	}
	return clockedRequester{r}
}

type clockedRequester struct{ Requester }

func (r clockedRequester) RequestPermission(ctx context.Context, req Request) (Response, error) {
	defer Asking(ctx)()
	return r.Requester.RequestPermission(ctx, req)
}

type patienceKey struct{}

// WithPatience has a wait for tasks under ctx leave out the time their
// questions are before the person.
func WithPatience(ctx context.Context) context.Context {
	return context.WithValue(ctx, patienceKey{}, true)
}

// Patient reports whether ctx is WithPatience's.
func Patient(ctx context.Context) bool {
	p, _ := ctx.Value(patienceKey{}).(bool)
	return p
}
