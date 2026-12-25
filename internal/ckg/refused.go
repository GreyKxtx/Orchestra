package ckg

import (
	"sync"
	"time"

	"github.com/orchestra/orchestra/internal/treeparse"
)

// maxRefusals is how many refused texts are remembered.
const maxRefusals = 1024

// firstPause is how long a text refused for time is left alone; each further
// refusal of it doubles that.
const firstPause = time.Minute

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
// the text. An error of another kind says nothing of the text.
func (r *refusals) note(key string, err error) {
	if err != nil && !treeparse.Refused(err) {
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
		x.pause = max(firstPause, 2*r.errs[key].pause)
		x.until = r.time().Add(x.pause)
	}
	if r.errs == nil || len(r.errs) >= maxRefusals {
		r.errs = map[string]refusal{} // what is still in the tree comes back with the next pass
	}
	r.errs[key] = x
}

// refused are the texts refused to those who have no store.
var refused refusals

// parseOnce is parse, unless a text like src was refused before. A pass names
// a file it could not take in to the next one, so without this the file would
// cost its parse every time. The store holds it, since orchestrators come and
// go with the calls; the text's hash is the key, so a file that changed is
// parsed.
func (s *Store) parseOnce(ext string, src []byte, parse func() (parsedFile, error)) (parsedFile, error) {
	key := refusalKey(ext, src)
	if err := s.refused.get(key); err != nil {
		return parsedFile{}, err
	}
	f, err := parse()
	s.refused.note(key, err)
	return f, err
}
