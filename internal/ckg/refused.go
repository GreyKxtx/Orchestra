package ckg

import (
	"sync"

	"github.com/orchestra/orchestra/internal/treeparse"
)

// maxRefusals is how many refused texts a store remembers.
const maxRefusals = 1024

// refusals are texts the parser refused for good (treeparse.Settled), by
// extension and hash.
type refusals struct {
	mu   sync.Mutex
	errs map[string]error
}

func refusalKey(ext string, src []byte) string { return ext + " " + hashBytes(src) }

func (r *refusals) get(key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.errs[key]
}

// note remembers err if the same text would be refused again. One refused for
// time is not remembered: the computer may have been busy.
func (r *refusals) note(key string, err error) {
	if !treeparse.Settled(err) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.errs == nil || len(r.errs) >= maxRefusals {
		r.errs = map[string]error{} // what is still in the tree comes back with the next pass
	}
	r.errs[key] = err
}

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
