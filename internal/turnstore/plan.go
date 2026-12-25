package turnstore

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Verdict is what a rewind does with one file.
type Verdict string

const (
	VerdictRestore Verdict = "restore" // it becomes what it was
	VerdictSame    Verdict = "same"    // it already is
	VerdictChanged Verdict = "changed" // somebody else changed it: not touched
	VerdictCannot  Verdict = "cannot"  // there is nothing to return it from
)

// Reasons of VerdictChanged and VerdictCannot, beside the Why of a State.
const (
	reasonSince     = "since"      // changed after the last turn that is cut
	reasonBetween   = "between"    // changed between two turns that are cut
	reasonOtherTurn = "other_turn" // a turn that stays wrote it after one that goes
	reasonUnknown   = "unknown"    // a write ended nobody knows how
	reasonLost      = "lost"       // the kept bytes are gone or damaged
	reasonOutside   = "outside"    // its folder is a link now
	reasonWrite     = "write"      // the system refused
)

// Item is one file of the list. Then is what it was at the start of the first
// cut turn.
type Item struct {
	Path      string
	Verdict   Verdict
	Reason    string
	Now, Then State
}

// Outside is what a cut turn did that no journal takes back.
type Outside struct{ Turn, Kind, What string }

// Plan is what a rewind to the start of the first of Turns would do.
type Plan struct {
	Session string
	Turns   []string
	Items   []Item
	Outside []Outside
	Pending []byte // the undecided edits at the start of the first cut turn
	Known   bool   // false: this chat has no record from that time
	Digest  string // of all of the above
}

// Plan lists what returning the files to the start of cut[0] would do; cut are
// the turns from there to the end of the chat. It changes nothing.
func (s *Store) Plan(ctx context.Context, session string, cut []string) (Plan, error) {
	defer s.enter(false)()
	sess, err := s.load(session)
	if err != nil {
		return Plan{}, err
	}
	p, _, err := s.plan(ctx, sess, session, cut)
	return p, err
}

// plan also gives, by pathKey, the records each item undoes.
func (s *Store) plan(ctx context.Context, sess *chatLog, id string, cut []string) (Plan, map[string][]int64, error) {
	p := Plan{Session: id, Turns: slices.Clone(cut)}
	seqs := map[string][]int64{}
	gone := map[string]bool{}
	for _, turn := range cut {
		gone[turn] = true
	}
	if p.Known = sess.knows(cut); p.Known {
		pending, err := s.readBlob(sess.starts[cut[0]].pending)
		if err != nil {
			// What waited for a decision is lost, and with it the start.
			p.Known = false
		}
		p.Pending = pending
	}
	if p.Known {
		undone := s.undone(sess, cut)
		chains := map[string][]*record{}
		for _, r := range sess.records {
			key := pathKey(r.Path)
			// A chain begins with the first change that is cut.
			if r.outcome == missed || undone[r.Seq] || chains[key] == nil && !gone[r.Owner.Turn] {
				continue
			}
			chains[key] = append(chains[key], r)
		}
		damaged := sess.damagedAt > sess.starts[cut[0]].line
		for key, chain := range chains {
			if err := ctx.Err(); err != nil {
				return Plan{}, nil, err
			}
			p.Items = append(p.Items, s.item(chain, gone, damaged))
			for _, r := range chain {
				if gone[r.Owner.Turn] {
					seqs[key] = append(seqs[key], r.Seq)
				}
			}
		}
		slices.SortFunc(p.Items, func(a, b Item) int { return strings.Compare(a.Path, b.Path) })
		for _, o := range sess.outside {
			if gone[o.turn] {
				p.Outside = append(p.Outside, Outside{Turn: o.turn, Kind: o.kind, What: o.what})
			}
		}
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return Plan{}, nil, fmt.Errorf("sum up the list of files: %w", err)
	}
	p.Digest = fsutil.ComputeSHA256(raw)
	return p, seqs, nil
}

// knows reports that the journal covers the turns: the start of the first is
// there, and something of every other one. A turn without a line may have
// changed files nobody can name.
func (sess *chatLog) knows(cut []string) bool {
	if len(cut) == 0 {
		return false
	}
	if _, ok := sess.starts[cut[0]]; !ok {
		return false
	}
	seen := map[string]bool{}
	for turn := range sess.starts {
		seen[turn] = true
	}
	for _, r := range sess.records {
		seen[r.Turn] = true
	}
	for _, turn := range cut {
		if !seen[turn] {
			return false
		}
	}
	return true
}

// item judges one file by its changes from the first that is cut on. It goes
// back only along an unbroken chain: each change found what the one before it
// left, and the disk holds what the last one left.
func (s *Store) item(chain []*record, gone map[string]bool, damaged bool) Item {
	first, last := chain[0], chain[len(chain)-1]
	it := Item{Path: last.Path, Then: first.Before}
	say := func(v Verdict, reason string) Item {
		it.Verdict, it.Reason = v, reason
		return it
	}
	abs, ok := s.sameFile(it.Path)
	if !ok {
		return say(VerdictCannot, reasonOutside)
	}
	it.Now, _ = s.readState(abs)
	if same(it.Now, it.Then) {
		return say(VerdictSame, "")
	}
	journal := damaged
	for i, r := range chain {
		switch {
		case !gone[r.Owner.Turn]:
			return say(VerdictChanged, reasonOtherTurn)
		case r.outcome != landed:
			return say(VerdictChanged, reasonUnknown)
		case i > 0 && !same(chain[i-1].After, r.Before):
			return say(VerdictChanged, reasonBetween)
		}
		journal = journal || r.Before.Why == whyJournal
	}
	switch {
	case !same(last.After, it.Now):
		return say(VerdictChanged, reasonSince)
	case journal:
		return say(VerdictCannot, whyJournal)
	case !it.Then.Absent && !it.Then.Kept:
		return say(VerdictCannot, it.Then.Why)
	case !it.Then.Absent && !s.hasBlob(it.Then):
		return say(VerdictCannot, reasonLost)
	case it.Now.Why == whySize:
		// The rewind could not be undone.
		return say(VerdictCannot, whySize)
	}
	return say(VerdictRestore, "")
}

// hasBlob is the quick look: the body is there and has its size. Restore reads
// it against its hash before it writes anything.
func (s *Store) hasBlob(st State) bool {
	fi, err := os.Stat(s.blobPath(st.Hash))
	return err == nil && fi.Mode().IsRegular() && fi.Size() == st.Size
}

// sameFile is the path of a recorded file, if its name still leads to the same
// place: a folder on the way may have become a link.
func (s *Store) sameFile(path string) (string, bool) {
	rel, abs, err := s.resolve(path)
	return abs, err == nil && pathKey(rel) == pathKey(path)
}
