package fs

import (
	"path"
	"strings"
)

// Where files came from.
//
// A file the runtime moves takes along what its imports led to at its old place
// (Hooks.OriginsOf): there the project had them already, and a gate that knows
// the new place alone would call each one new as soon as the file is touched.
// The overlay keeps it beside the edits. A move in a draft belongs to the layer
// it was made in; one on the disk happened for everybody, so the turn's own
// overlay has it, and it outlives the drafts.

// Origin is what the imports of a moved file led to before it moved.
type Origin struct {
	// Uses are pairs of units, the file's own at that place and the one used.
	Uses [][2]string
	// Unknown: it could not be told.
	Unknown bool
}

type origin struct {
	Origin
	onDisk bool
}

func (a Origin) and(b Origin) Origin {
	return Origin{Uses: append(append([][2]string(nil), a.Uses...), b.Uses...), Unknown: a.Unknown || b.Unknown}
}

// origin is that of the file; of a Go file that of all the files of its
// package, which import as one.
func (o *Overlay) origin(relSlash string) (out Origin) {
	hidden := map[string]bool{}
	for ; o != nil; o = o.parent {
		o.mu.RLock()
		key := o.key(relSlash)
		for k, from := range o.origins {
			if !hidden[k] && (k == key || path.Ext(relSlash) == ".go" && path.Ext(k) == ".go" && path.Dir(k) == path.Dir(key)) {
				out = out.and(from.Origin)
			}
		}
		for k := range o.removed {
			hidden[k] = true
		}
		o.mu.RUnlock()
	}
	return out
}

// moved records the files of a move that was carried out, by their new names.
func (o *Overlay) moved(from map[string]Origin, onDisk bool) {
	if o == nil {
		return
	}
	for onDisk && o.parent != nil {
		o = o.parent
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for to, was := range from {
		key := o.key(to)
		delete(o.origins, key)
		if len(was.Uses) == 0 && !was.Unknown {
			continue
		}
		if o.origins == nil {
			o.origins = map[string]origin{}
		}
		o.origins[key] = origin{was, onDisk}
	}
}

// forgetOrigins drops what is known of the files at relSlash or under it, in
// this overlay and its owners': they are gone from the disk.
func (o *Overlay) forgetOrigins(relSlash string) {
	for ; o != nil; o = o.parent {
		o.mu.Lock()
		dir := o.key(relSlash)
		for key := range o.origins {
			if underPath(key, dir) {
				delete(o.origins, key)
			}
		}
		o.mu.Unlock()
	}
}

// originOf is what the file had before it moved, in this very call too.
func (c *Client) originOf(relSlash string) Origin {
	out := c.Overlay.origin(relSlash)
	if c.call == nil {
		return out
	}
	for to, from := range c.call.moving {
		if to == relSlash || strings.HasSuffix(to, ".go") && strings.HasSuffix(relSlash, ".go") && path.Dir(to) == path.Dir(relSlash) {
			out = out.and(from)
		}
	}
	return out
}
