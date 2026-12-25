package ckg

import "github.com/orchestra/orchestra/internal/treeparse"

// parseOnce is parse, unless a text like src was refused before: a refusal
// (treeparse.Refused) depends on the text alone, and may have cost seconds. A
// pass names a file it could not take in to the next one, so without this it
// would cost them every time. The store holds it, since orchestrators come and
// go with the calls; the text's hash is the key, so a file that changed is
// parsed.
func (s *Store) parseOnce(ext string, src []byte, parse func() (parsedFile, error)) (parsedFile, error) {
	key := ext + " " + hashBytes(src)
	if err, ok := s.refused.Load(key); ok {
		return parsedFile{}, err.(error)
	}
	f, err := parse()
	if treeparse.Refused(err) {
		s.refused.Store(key, err)
	}
	return f, err
}
