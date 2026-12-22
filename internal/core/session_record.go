package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	coresession "github.com/orchestra/orchestra/internal/core/session"
	"github.com/orchestra/orchestra/internal/uimodel"
	"github.com/orchestra/orchestra/protocol"
)

// turnRecord writes a session's turn into its chat as the turn is made, from
// the notifications its client gets. The answer used to be saved by the client
// that drew it, each in its own way and only if it was still there at the end.
//
// It keeps the session's memory current; the disk follows with the snapshots a
// turn makes anyway, and at its end.
type turnRecord struct {
	sess *coresession.Session
	id   string
	// skip: a resumed turn's rows from before its core died stay as they are.
	skip int

	// mu: deltas arrive from the debouncer's timer as well as from the agent.
	// It is taken before the session's lock, never under it.
	mu  sync.Mutex
	rec *uimodel.TurnRecorder
}

// newTurnRecord begins the record of the turn whose first rows are in place.
// The caller holds the session's lock.
func newTurnRecord(sess *coresession.Session, id string) *turnRecord {
	return &turnRecord{sess: sess, id: id, skip: sess.TurnRows(id), rec: uimodel.NewTurnRecorder(id, time.Now())}
}

// tee records what goes out through notify, which may be nil: a turn nobody
// watches is recorded too.
func (r *turnRecord) tee(notify func(method string, params any)) func(string, any) {
	return func(method string, params any) {
		r.mu.Lock()
		if r.rec.Notify(time.Now(), method, params) {
			r.publish()
		}
		r.mu.Unlock()
		if notify != nil {
			notify(method, params)
		}
	}
}

// setAgent says which mode and model answer. The model is the session's too:
// a list of chats names it.
func (r *turnRecord) setAgent(mode, model string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rec.SetAgent(mode, model)
	r.sess.Lock()
	defer r.sess.Unlock()
	r.sess.SetModel(model)
}

// finish ends the record. It says false when that has been done.
func (r *turnRecord) finish(err error, cancelled bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.rec.Finish(time.Now(), err, cancelled) {
		return false
	}
	r.publish()
	return true
}

// publish puts the rows into the session. The caller holds r.mu.
func (r *turnRecord) publish() {
	rows := uimodel.ToSessionfile(r.rec.Rows())
	r.sess.Lock()
	defer r.sess.Unlock()
	r.sess.SetTurnRows(r.id, r.skip, rows)
}

// turnFailure is why a turn failed, in the words its client is answered with.
func turnFailure(err error) error {
	if pe, ok := protocol.AsError(err); ok && pe.Message != "" {
		return errors.New(pe.Message)
	}
	return err
}

// saysCancelled reports whether err is what cancelled work says last. A
// provider's client passes it on as text.
func saysCancelled(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return errors.Is(err, context.Canceled) || strings.Contains(text, "canceled") || strings.Contains(text, "cancelled")
}

// saveSession writes the session to disk; the turn goes on without it.
func (c *Core) saveSession(sess *coresession.Session, when string) {
	sess.Lock()
	defer sess.Unlock()
	if err := sess.Snapshot(c.workspaceRoot); err != nil {
		fmt.Fprintf(os.Stderr, "core: session %s snapshot %s failed: %v\n", sess.ID, when, err)
	}
}
