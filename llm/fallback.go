package llm

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// FallbackClient runs on a primary provider and moves to a secondary one when
// the primary becomes unreachable.
//
// The failure it exists for is an endpoint that is down for hours, not a
// flaky packet: in the August field run a dead tunnel produced 183 identical
// connect errors across a day, one per step, each paying the full dial
// timeout. So the switch latches — after the first failover every later call
// goes straight to the secondary, and the primary is not probed again for the
// life of this client (a new run, or a restarted core, starts on the primary
// again).
//
// Only connect-level failures fail over. A 400, a refused tool schema or a
// content filter is the provider answering, not an outage; retrying that
// elsewhere would hide a bad request behind a second bill.
type FallbackClient struct {
	primary       Client
	primaryName   string
	secondary     Client
	secondaryName string

	// OnSwitch, when set, is called once — on the failover itself — with the
	// provider names and the error that caused it. Set it before first use.
	OnSwitch func(from, to string, err error)

	mu       sync.Mutex
	switched bool
}

// NewFallbackClient wraps primary with a standby secondary. The names are
// labels for messages and usage records, not lookups.
func NewFallbackClient(primary Client, primaryName string, secondary Client, secondaryName string) *FallbackClient {
	return &FallbackClient{
		primary:       primary,
		primaryName:   primaryName,
		secondary:     secondary,
		secondaryName: secondaryName,
	}
}

// ActiveProvider names the provider currently in use.
func (f *FallbackClient) ActiveProvider() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.switched {
		return f.secondaryName
	}
	return f.primaryName
}

// FallbackInUse reports whether the stack c has gone over to its fallback, with
// the names of the two providers.
func FallbackInUse(c Client) (from, to string, moved bool) {
	walkStack(c, func(l Client) bool {
		f, ok := l.(*FallbackClient)
		if ok {
			f.mu.Lock()
			from, to, moved = f.primaryName, f.secondaryName, f.switched
			f.mu.Unlock()
		}
		return ok
	})
	return from, to, moved
}

// active returns the client to try first, and whether a failover is still
// available.
func (f *FallbackClient) active() (Client, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.switched {
		return f.secondary, false
	}
	return f.primary, true
}

type switchObserverKey struct{}

// WithSwitchObserver returns ctx with a function that is told of a failover a
// call under ctx sets off. A client may serve several turns at once, so who
// is to hear of it is the call's to say. The names are the providers'; why is
// a word (SwitchUnreachable), not the error, whose text may hold an address.
func WithSwitchObserver(ctx context.Context, fn func(from, to, why string)) context.Context {
	return context.WithValue(ctx, switchObserverKey{}, fn)
}

// SwitchUnreachable is why a FallbackClient moves: the primary cannot be
// reached.
const SwitchUnreachable = "unreachable"

// markSwitched latches the failover and fires OnSwitch and ctx's observer
// exactly once, even if two concurrent calls both saw the primary fail.
func (f *FallbackClient) markSwitched(ctx context.Context, cause error) {
	f.mu.Lock()
	first := !f.switched
	f.switched = true
	cb := f.OnSwitch
	from, to := f.primaryName, f.secondaryName
	f.mu.Unlock()
	if !first {
		return
	}
	if cb != nil {
		cb(from, to, cause)
	}
	if tell, _ := ctx.Value(switchObserverKey{}).(func(from, to, why string)); tell != nil {
		tell(from, to, SwitchUnreachable)
	}
}

// failoverError explains both halves: which provider went down and how the
// standby answered. A bare secondary error reads like the standby is broken.
func (f *FallbackClient) failoverError(primaryErr, secondaryErr error) error {
	return &failoverError{msg: fmt.Sprintf("provider %q is unreachable (%v) and the fallback %q also failed: %v",
		f.primaryName, primaryErr, f.secondaryName, secondaryErr), standby: secondaryErr}
}

// failoverError is the standby's failure, told with the reason it was asked.
// Its text has the primary's outage in it, so what kind of failure it is goes
// by standby (IsUnreachableError, IsTransientLLMError): a standby that refused a prompt as too long
// for it is one to compact for, not another outage.
type failoverError struct {
	msg     string
	standby error
}

func (e *failoverError) Error() string { return e.msg }

func (e *failoverError) Unwrap() error { return e.standby }

// Complete implements Client.
func (f *FallbackClient) Complete(ctx context.Context, req CompleteRequest) (*CompleteResponse, error) {
	c, canFail := f.active()
	resp, err := c.Complete(ctx, req)
	if err == nil || !canFail || !IsUnreachableError(err) {
		return resp, err
	}
	f.markSwitched(ctx, err)
	resp, secErr := f.secondary.Complete(ctx, req)
	if secErr != nil {
		return nil, f.failoverError(err, secErr)
	}
	return resp, nil
}

// CompleteStream implements Streamer.
//
// Failover happens only when the primary fails before producing any event.
// Once tokens have reached the caller the turn cannot be restarted elsewhere
// without duplicating output, and a mid-stream stall is a transient anyway.
func (f *FallbackClient) CompleteStream(ctx context.Context, req CompleteRequest) (<-chan StreamEvent, error) {
	c, canFail := f.active()
	s, ok := c.(Streamer)
	if !ok {
		return nil, ErrStreamingUnsupported
	}
	ch, err := s.CompleteStream(ctx, req)
	if err == nil || !canFail || !IsUnreachableError(err) {
		return ch, err
	}
	f.markSwitched(ctx, err)
	sec, ok := f.secondary.(Streamer)
	if !ok {
		return nil, ErrStreamingUnsupported
	}
	ch, secErr := sec.CompleteStream(ctx, req)
	if secErr != nil {
		return nil, f.failoverError(err, secErr)
	}
	return ch, nil
}

// Plan implements Client.
func (f *FallbackClient) Plan(ctx context.Context, prompt string) (string, error) {
	c, canFail := f.active()
	out, err := c.Plan(ctx, prompt)
	if err == nil || !canFail || !IsUnreachableError(err) {
		return out, err
	}
	f.markSwitched(ctx, err)
	out, secErr := f.secondary.Plan(ctx, prompt)
	if secErr != nil {
		return "", f.failoverError(err, secErr)
	}
	return out, nil
}

// Unwrap exposes the primary, so the stack helpers (LoggerOf,
// DiscoverLimits) reach the provider client beneath.
func (f *FallbackClient) Unwrap() Client { return f.primary }

// ContextTokens reports the window of the provider that answers, 0 when nobody
// knows it. An agent is sized to it anew when the client moves over, and a
// prompt the standby has no room for is compacted and sent again.
func (f *FallbackClient) ContextTokens() int {
	c, _ := f.active()
	return ContextTokensOf(c)
}

// MaybeWrapFallback returns a FallbackClient when cfg names a resolvable
// standby provider; otherwise it returns main untouched.
//
// logger, when non-nil, is attached to the standby too — otherwise a run that
// fails over would stop writing llm_log.jsonl exactly when the log matters.
func MaybeWrapFallback(main Client, reg ProviderRegistry, cfg LLMConfig, logger *Logger) Client {
	name := strings.TrimSpace(cfg.FallbackProvider)
	if name == "" {
		return main
	}
	fbCfg, ok := reg.FindProvider(name)
	if !ok || strings.TrimSpace(fbCfg.APIBase) == "" {
		return main // without an address there is nowhere to go
	}
	// A standby on the same endpoint goes down with the primary; wrapping it
	// would only add a second dial timeout to every step of the outage.
	if sameEndpoint(fbCfg.APIBase, cfg.APIBase) {
		return main
	}
	fbCfg.FallbackProvider = "" // one hop only: no chains, no cycles
	secondary := NewClient(fbCfg)
	attachLogger(secondary, logger)
	fb := NewFallbackClient(main, providerLabel(cfg), secondary, name)
	if logger != nil {
		fb.OnSwitch = func(from, to string, err error) {
			logger.LogProviderSwitch(from, to, err.Error())
		}
	}
	return fb
}

func sameEndpoint(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(strings.TrimSpace(a), "/"),
		strings.TrimRight(strings.TrimSpace(b), "/"))
}

// providerLabel names a config for messages and usage records.
func providerLabel(cfg LLMConfig) string {
	if p := strings.TrimSpace(cfg.Provider); p != "" {
		return p
	}
	return "primary"
}

// clientUnwrapper is implemented by the Client decorators (router, fallback).
type clientUnwrapper interface{ Unwrap() Client }
