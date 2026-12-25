package ckg

import (
	"cmp"
	"errors"
	"maps"
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/treeparse"
)

// maxRefusals is how many refused texts are remembered.
const maxRefusals = 1024

// firstPause is how long a text refused for time is left alone; each further
// refusal of it doubles that.
const firstPause = time.Minute

// longestPause is where that ends.
const longestPause = time.Hour

// refusals are texts the parser refused, by extension and hash: for good
// (treeparse.Settled), or until their pause is over when it was for time.
type refusals struct {
	mu   sync.Mutex
	errs map[string]refusal
	now  func() time.Time // time.Now, but for tests
}

type refusal struct {
	err   error
	pause time.Duration // 0 is for good
	until time.Time
}

func refusalKey(ext string, src []byte) string { return ext + " " + hashBytes(src) }

func (r *refusals) time() time.Time {
	if r.now != nil {
		return r.now()
	}
	return time.Now()
}

// get is the refusal that still holds, or nil: the text may be tried.
func (r *refusals) get(key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if x, ok := r.errs[key]; ok && (x.pause == 0 || r.time().Before(x.until)) {
		return x.err
	}
	return nil
}

// note remembers what became of a text that was tried. One refused for time is
// tried again after a pause: the computer may have been busy, and it may be
// the text. One that got no place was not tried, and an error of another kind
// says nothing of the text.
func (r *refusals) note(key string, err error) {
	if err != nil && (!treeparse.Refused(err) || errors.Is(err, treeparse.ErrNoPlace)) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err == nil {
		delete(r.errs, key)
		return
	}
	x := refusal{err: err}
	if !treeparse.Settled(err) {
		x.pause = min(max(firstPause, 2*r.errs[key].pause), longestPause)
		x.until = r.time().Add(x.pause)
	}
	if r.errs == nil {
		r.errs = map[string]refusal{}
	}
	if _, known := r.errs[key]; !known {
		r.makeRoom()
	}
	r.errs[key] = x
}

// makeRoom drops the refusals whose pause is over when there is no room for
// another, and any one when there are none. The oldest would be the wrong one:
// a pass goes by the same files in the same order, so with one too many of
// them each would be dropped right before it is asked for.
func (r *refusals) makeRoom() {
	if len(r.errs) < maxRefusals {
		return
	}
	now := r.time()
	maps.DeleteFunc(r.errs, func(_ string, x refusal) bool { return x.pause != 0 && !now.Before(x.until) })
	for key := range r.errs {
		if len(r.errs) < maxRefusals {
			return
		}
		delete(r.errs, key)
	}
}

// getRead and noteRead are get and note for those who read the tree out. That
// may be refused where the parse is not, and says nothing to who only parses,
// so it has a key of its own.
func (r *refusals) getRead(key string) error {
	return cmp.Or(r.get(key), r.get(readKey(key)))
}

func (r *refusals) noteRead(key string, err error) {
	if treeparse.InReading(err) {
		r.note(readKey(key), err)
		return
	}
	r.note(key, err)
	if err == nil {
		r.note(readKey(key), nil)
	}
}

func readKey(key string) string { return "read " + key }

// refused are the texts refused in this process: to the graph, to those who
// have none, and to the syntax check, so that a text costs its time once.
var refused refusals

// parseOnce is parse, unless a text like src was refused before. A pass names
// a file it could not take in to the next one, so without this the file would
// cost its parse every time. The text's hash is the key, so a file that changed
// is parsed.
func parseOnce(ext string, src []byte, parse func() (parsedFile, error)) (parsedFile, error) {
	key := refusalKey(ext, src)
	if err := refused.getRead(key); err != nil {
		return parsedFile{}, err
	}
	f, err := parse()
	refused.noteRead(key, err)
	return f, err
}
