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
	"github.com/orchestra/orchestra/internal/sessionfile"
	"github.com/orchestra/orchestra/internal/uimodel"
	"github.com/orchestra/orchestra/protocol"
)

// recordSaveEvery is how long the answer so far may be in memory alone.
var recordSaveEvery = 3 * time.Second

// turnRecord writes a session's turn into its chat as the turn is made, from
// the notifications its client gets. The answer used to be saved by the client
// that drew it, each in its own way and only if it was still there at the end.
//
// An event only goes into the recorder. The rows are made when somebody looks:
// the session asks for them (rows) before it is read, changed or saved, so
// session.get and every snapshot have the turn up to its last event. Making
// them at each event cost, in a turn of a few hundred calls, milliseconds for
// every piece of an argument.
//
// The disk gets them with the snapshots a turn makes anyway, at its end, and
// at least every recordSaveEvery while something comes in. A core that is
// killed loses what came after the last of these.
type turnRecord struct {
	sess *coresession.Session
	id   string
	// save writes the session to disk; nil records in memory alone.
	save func()

	// mu: deltas arrive from the debouncer's timer as well as from the agent.
	// The session asks for the rows under its own lock, so that lock is never
	// taken under this one.
	mu      sync.Mutex
	rec     *uimodel.TurnRecorder
	changed bool // since the session last asked
	timer   *time.Timer
	ended   bool
}

// newTurnRecord begins the record of the turn whose first rows are in place: a
// resumed turn's from before its core died stay as they are. The caller holds
// the session's lock.
func newTurnRecord(sess *coresession.Session, id string) *turnRecord {
	r := &turnRecord{sess: sess, id: id, rec: uimodel.NewTurnRecorder(id, time.Now())}
	sess.FollowTurn(id, r.rows)
	return r
}

// rows is what the turn has said, when that changed since the last call.
func (r *turnRecord) rows() ([]sessionfile.UIMessage, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.changed {
		return nil, false
	}
	r.changed = false
	return uimodel.ToSessionfile(r.rec.Rows()), true
}

// tee records what goes out through notify, which may be nil: a turn nobody
// watches is recorded too.
func (r *turnRecord) tee(notify func(method string, params any)) func(string, any) {
	return func(method string, params any) {
		r.mu.Lock()
		if r.rec.Notify(time.Now(), method, params) {
			r.changed = true
			if r.save != nil && r.timer == nil && !r.ended {
				r.timer = time.AfterFunc(recordSaveEvery, r.saveNow)
			}
		}
		r.mu.Unlock()
		if notify != nil {
			notify(method, params)
		}
	}
}

func (r *turnRecord) saveNow() {
	r.mu.Lock()
	r.timer = nil
	ended := r.ended
	r.mu.Unlock()
	if !ended {
		r.save()
	}
}

// setAgent says which mode and model answer. The model is the session's too:
// a list of chats names it.
func (r *turnRecord) setAgent(mode, model string) {
	r.mu.Lock()
	r.rec.SetAgent(mode, model)
	r.changed = true
	r.mu.Unlock()
	r.sess.Lock()
	defer r.sess.Unlock()
	r.sess.SetModel(model)
}

// finish ends the record and leaves its rows in the session. It says false
// when that has been done.
func (r *turnRecord) finish(err error, cancelled bool) bool {
	r.mu.Lock()
	first := r.rec.Finish(time.Now(), err, cancelled)
	if first {
		r.changed, r.ended = true, true
		if r.timer != nil {
			r.timer.Stop()
			r.timer = nil
		}
	}
	r.mu.Unlock()
	if first {
		r.sess.Lock()
		r.sess.UnfollowTurn()
		r.sess.Unlock()
	}
	return first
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

// saveRunning is saveSession for a turn that is still at work: one that has
// ended has saved itself, and the session may be another's by now.
func (c *Core) saveRunning(sess *coresession.Session, turnID string) {
	sess.Lock()
	defer sess.Unlock()
	if sess.RunningTurn() != turnID {
		return
	}
	if err := sess.Snapshot(c.workspaceRoot); err != nil {
		fmt.Fprintf(os.Stderr, "core: session %s mid-turn snapshot failed: %v\n", sess.ID, err)
	}
}
