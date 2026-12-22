package core

import (
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/agent"
	"github.com/orchestra/orchestra/llm"
)

const defaultStreamDebounceMS = 30

// streamDebounceInterval returns the coalesce window for message_delta /
// reasoning_delta RPC notifications. ORCH_STREAM_DEBOUNCE_MS=0 disables debounce.
func streamDebounceInterval() time.Duration {
	raw := os.Getenv("ORCH_STREAM_DEBOUNCE_MS")
	if raw == "" {
		return time.Duration(defaultStreamDebounceMS) * time.Millisecond
	}
	ms, err := strconv.Atoi(raw)
	if err != nil || ms <= 0 {
		return 0
	}
	return time.Duration(ms) * time.Millisecond
}

type deltaDebouncer struct {
	interval time.Duration
	emit     func(agent.AgentEvent)

	// sending is held from taking the text to having handed it on, so that no
	// event overtakes text the timer has taken, and a flush returns only once
	// that text is out. It is taken before mu. emit must not call handle or
	// flush: it would wait for itself.
	sending sync.Mutex

	mu      sync.Mutex
	timer   *time.Timer
	pending *agent.AgentEvent
}

func newDeltaDebouncer(interval time.Duration, emit func(agent.AgentEvent)) *deltaDebouncer {
	return &deltaDebouncer{interval: interval, emit: emit}
}

func (d *deltaDebouncer) handle(ev agent.AgentEvent) {
	kind := ev.Stream.Kind
	if kind != llm.StreamEventMessageDelta && kind != llm.StreamEventReasoningDelta {
		d.sending.Lock()
		defer d.sending.Unlock()
		d.sendPending()
		d.emit(ev)
		return
	}
	for !d.hold(ev) {
		d.flush()
	}
}

// hold keeps a delta for the timer. False: text of another step or kind is
// held and has to go first.
func (d *deltaDebouncer) hold(ev agent.AgentEvent) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.pending == nil:
		d.pending = &ev
	case d.pending.Step != ev.Step || d.pending.Stream.Kind != ev.Stream.Kind:
		return false
	default:
		d.pending.Stream.Content += ev.Stream.Content
	}
	d.scheduleFlushLocked()
	return true
}

func (d *deltaDebouncer) flush() {
	d.sending.Lock()
	defer d.sending.Unlock()
	d.sendPending()
}

// sendPending hands the held text on. The caller holds sending.
func (d *deltaDebouncer) sendPending() {
	d.mu.Lock()
	ev := d.pending
	d.pending = nil
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	d.mu.Unlock()
	if ev != nil {
		d.emit(*ev)
	}
}

func (d *deltaDebouncer) scheduleFlushLocked() {
	if d.timer != nil {
		d.timer.Stop()
	}
	d.timer = time.AfterFunc(d.interval, d.flush)
}

// wrapStreamDebounce returns emit with its deltas coalesced, and flush, which
// sends the ones still held: a turn that ends without another event — it was
// stopped — said them too.
func wrapStreamDebounce(emit func(agent.AgentEvent)) (handle func(agent.AgentEvent), flush func()) {
	if iv := streamDebounceInterval(); iv > 0 {
		d := newDeltaDebouncer(iv, emit)
		return d.handle, d.flush
	}
	return emit, func() {}
}
