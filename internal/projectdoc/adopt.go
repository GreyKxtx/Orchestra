package projectdoc

import (
	"fmt"
	"slices"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// AdoptRequest asks for a document made by Orchestra.
type AdoptRequest struct {
	From string // "": an empty document; else the name of a file State gave
	Lang string // of the headings: "ru" or "en"
	Hash string // of From; for From "", of ORCHESTRA.md ("" when there is none). A preview does not look at it
}

// AdoptPreview is what Adopt would do.
type AdoptPreview struct {
	Before, After string   // From (for From "", ORCHESTRA.md) and the new ORCHESTRA.md
	Shadows       []string // what the model reads now and would not any more
	Moved         []string // headings that become other text, outside the topics
	// Hash is of Before as it lies on the disk, "" when there is no such file:
	// the one to adopt with, so that what is written is what was shown.
	Hash string
}

// PreviewAdopt shows what Adopt would write and writes nothing.
func (s *Store) PreviewAdopt(r AdoptRequest) (AdoptPreview, error) {
	if err := fsutil.CheckWriteInWorkspace(s.root, s.path(FileName)); err != nil {
		return AdoptPreview{}, err
	}
	if err := s.checkLocks(); err != nil {
		return AdoptPreview{}, err
	}
	own, exists, err := s.readOwn()
	if err != nil {
		return AdoptPreview{}, err
	}
	_, p, err := s.planAdopt(own, exists, r, false)
	return p, err
}

// Adopt writes the document.
//
//   - No document, or the old template: six headings, "Stack" and "Commands"
//     from the build files. Languages the template names and they do not
//     stay, first in "Stack".
//   - From "" while another agent's file is read: six empty headings, so that
//     file is read on until a person writes the first text.
//   - A file somebody wrote: all its text stays, known topics where they are;
//     Marker and the missing headings are added. Another agent's file is copied
//     and stays as it is.
//
// A topic over its limit does not stand in the way: the file is whole, and the
// topic is saved again once it fits.
func (s *Store) Adopt(r AdoptRequest) (State, error) {
	release, err := s.lock()
	if err != nil {
		return State{}, err
	}
	defer release()
	own, exists, err := s.readOwn()
	if err != nil {
		return State{}, err
	}
	d, _, err := s.planAdopt(own, exists, r, true)
	if err != nil {
		return State{}, err
	}
	if err := s.writeFile(FileName, own, d.Bytes()); err != nil {
		return State{}, err
	}
	return s.Read()
}

func (s *Store) planAdopt(own []byte, exists bool, r AdoptRequest, checkHash bool) (Document, AdoptPreview, error) {
	fail := func(err error) (Document, AdoptPreview, error) { return Document{}, AdoptPreview{}, err }
	others := s.fallbacks()
	st := s.stateOf(own, exists, others)
	ownHash := ""
	if exists {
		ownHash = fsutil.ComputeSHA256(own)
	}
	hasText := st.Kind == KindHandwritten || st.Kind == KindAdopted && !st.Doc.Empty()

	from, hash := source{name: r.From, data: own}, ownHash
	switch {
	case r.From == "" || r.From == FileName:
		if checkHash && r.Hash != hash || r.From == FileName && !exists {
			return fail(ErrStale)
		}
		if r.From == "" && hasText {
			return fail(ErrHasText)
		}
	case slices.Contains(fallbackNames, r.From):
		if hasText {
			return fail(ErrHasText)
		}
		i := slices.IndexFunc(others, func(o source) bool { return o.name == r.From })
		if i < 0 {
			return fail(ErrStale)
		}
		from = others[i]
		// State.Hash may be of an ORCHESTRA.md without text and says nothing of
		// this file; the preview's hash does.
		hash = fsutil.ComputeSHA256(from.data)
		if checkHash && r.Hash != hash {
			return fail(ErrStale)
		}
	default:
		return fail(fmt.Errorf("a document is not made from %q", r.From))
	}

	var d Document
	var err error
	switch {
	case r.From != "" && r.From != FileName || hasText:
		if d, err = adoptText(from, r.Lang); err != nil {
			return fail(err)
		}
	case st.File != "" && st.File != FileName:
		d = blank(r.Lang)
	case st.Kind == KindTemplate:
		d = newDocument(s.root, r.Lang, templateLanguages(own))
	default:
		d = New(s.root, r.Lang)
	}
	p := AdoptPreview{Hash: hash, Before: string(from.data), After: string(d.Bytes())}
	if st.File != "" && st.File != FileName && s.stateOf(d.Bytes(), true, others).File == FileName {
		p.Shadows = []string{st.File}
	}
	for _, piece := range d.restPieces() {
		var f fence
		for _, raw := range splitLines(piece) {
			line := lineText(raw)
			if f.step(line) {
				continue
			}
			if level, title := heading(line); (level == 1 || level == 2) && title != "" {
				p.Moved = append(p.Moved, title)
			}
		}
	}
	return d, p, nil
}

// adoptText adds Marker and the headings a file does not have, and nothing
// else.
func adoptText(from source, lang string) (Document, error) {
	if open := openFence(string(from.data)); open.mark != "" {
		return Document{}, fmt.Errorf("%s: the code block that starts on line %d is not closed: %w", from.name, open.line, ErrBreaksTopics)
	}
	before := Parse(from.data)
	if l := before.Lang(); l != "" {
		lang = l
	}
	d := before
	if !d.Adopted() {
		d.parts = slices.Insert(slices.Clone(d.parts), 0, part{body: Marker + d.eol() + d.eol()})
	}
	for _, t := range Topics {
		if !d.Has(t.ID) {
			d = d.with(t.ID, "", lang)
		}
	}
	// The new file has to read as the old one with the headings added.
	after := Parse(d.Bytes())
	same := after.Adopted() && slices.Equal(after.restPieces(), before.restPieces())
	for _, t := range Topics {
		same = same && after.Has(t.ID) && after.Text(t.ID) == before.Text(t.ID)
	}
	if !same {
		return Document{}, fmt.Errorf("%s: %w", from.name, ErrBreaksTopics)
	}
	return after, nil
}
