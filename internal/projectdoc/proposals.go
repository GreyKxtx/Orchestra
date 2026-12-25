package projectdoc

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// Proposal is a line the model wants in the document. A person puts it there
// or declines it.
type Proposal struct {
	ID        string    `json:"id"`
	Topic     TopicID   `json:"topic"`
	Line      string    `json:"line"`
	Why       string    `json:"why,omitempty"`
	RunID     string    `json:"run_id,omitempty"`
	SessionID string    `json:"session_id,omitempty"`
	At        time.Time `json:"at"`
}

// ProposeResult is what became of a proposal.
type ProposeResult string

const (
	ProposeRecorded       ProposeResult = "recorded"
	ProposeAlreadyOpen    ProposeResult = "already_open"
	ProposeDeclinedBefore ProposeResult = "declined_before"
	ProposeInDocument     ProposeResult = "in_document"
	ProposeTooMany        ProposeResult = "too_many"
)

// ProposalTopics are the topics a line may be proposed for. Commands are run,
// and the stack is a fact: both come from the build files. What the project is,
// a person says.
var ProposalTopics = []TopicID{TopicDecisions, TopicRules, TopicArchitecture}

const (
	maxOpenProposals     = 10
	maxDeclinedProposals = 500
	maxProposalLine      = 200 // letters
	maxProposalWhy       = 300
)

type proposals struct {
	Open     []Proposal `json:"open"`
	Declined []string   `json:"declined"` // as proposalKey gives them, oldest first
}

// proposalKey is what of a line is compared: not its case, spaces, list mark,
// the date in front or the full stop.
func proposalKey(line string) string {
	line = strings.TrimRight(dateRe.ReplaceAllString(oneLine(line), ""), ". ")
	return strings.ToLower(strings.ReplaceAll(line, " ", ""))
}

// loadProposals fails on a file it cannot read: an empty list in its place
// would bring back what was declined.
func (s *Store) loadProposals() (proposals, error) {
	var p proposals
	data, err := fsutil.ReadInWorkspace(s.root, s.path(proposalsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &p)
	}
	if err == nil && string(bytes.TrimSpace(data)) == "null" {
		err = errors.New("it holds nothing") // no error to json, and no list either
	}
	if err != nil {
		return proposals{}, fmt.Errorf("read %s: %w", proposalsFile, err)
	}
	return p, nil
}

func (s *Store) saveProposals(p proposals) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	path := s.path(proposalsFile)
	if err := fsutil.CheckWriteInWorkspace(s.root, path); err != nil {
		return err
	}
	return fsutil.AtomicWriteFile(path, append(data, '\n'), 0o600)
}

func (p proposals) find(id string) int {
	return slices.IndexFunc(p.Open, func(o Proposal) bool { return o.ID == id })
}

// Proposals are the ones that wait for an answer, oldest first.
func (s *Store) Proposals() ([]Proposal, error) {
	p, err := s.loadProposals()
	return p.Open, err
}

// Propose records a line for a person to answer. Topic, Line, Why and the two
// ids of the turn are the caller's; the proposal comes back with its ID and
// time, for "already_open" those of the one that waits.
func (s *Store) Propose(p Proposal) (Proposal, ProposeResult, error) {
	if !slices.Contains(ProposalTopics, p.Topic) {
		return Proposal{}, "", fmt.Errorf("%w to propose a line for: %q", ErrUnknownTopic, p.Topic)
	}
	p.Line, p.Why = oneLine(p.Line), oneLine(p.Why)
	key := proposalKey(p.Line)
	if key == "" {
		return Proposal{}, "", fmt.Errorf("%w: it is empty", ErrBadLine)
	}
	if n := utf8.RuneCountInString(p.Line); n > maxProposalLine {
		return Proposal{}, "", fmt.Errorf("%w: it has %d letters of %d", ErrBadLine, n, maxProposalLine)
	}
	if n := utf8.RuneCountInString(p.Why); n > maxProposalWhy {
		return Proposal{}, "", fmt.Errorf("%w: the reason has %d letters of %d", ErrBadLine, n, maxProposalWhy)
	}
	release, err := s.lock()
	if err != nil {
		return Proposal{}, "", err
	}
	defer release()
	own, _, err := s.readOwn()
	if err != nil {
		return Proposal{}, "", err
	}
	d := Parse(own)
	if !d.Adopted() {
		return Proposal{}, "", ErrNotAdopted
	}
	all, err := s.loadProposals()
	if err != nil {
		return Proposal{}, "", err
	}
	if d.hasLine(key) {
		return p, ProposeInDocument, nil
	}
	if slices.Contains(all.Declined, key) {
		return p, ProposeDeclinedBefore, nil
	}
	for _, o := range all.Open {
		if proposalKey(o.Line) == key {
			return o, ProposeAlreadyOpen, nil
		}
	}
	if len(all.Open) >= maxOpenProposals {
		return p, ProposeTooMany, nil
	}
	sum := sha256.Sum256([]byte(string(p.Topic) + "\n" + key))
	p.ID, p.At = hex.EncodeToString(sum[:6]), s.now().UTC().Truncate(time.Second)
	all.Open = append(all.Open, p)
	if err := s.saveProposals(all); err != nil {
		return Proposal{}, "", err
	}
	return p, ProposeRecorded, nil
}

// hasLine reports a line of the document, in a topic or outside, with this key.
func (d Document) hasLine(key string) bool {
	return slices.ContainsFunc(d.parts, func(p part) bool {
		return slices.ContainsFunc(splitLines(p.body), func(l string) bool { return proposalKey(l) == key })
	})
}

// Accept puts a proposal into the document, as line if the person changed it
// ("" is as proposed), and closes it. The document goes first: a full topic, a
// changed file or a crash leaves the proposal waiting.
func (s *Store) Accept(id, line string, w Write) (State, error) {
	release, err := s.lock()
	if err != nil {
		return State{}, err
	}
	defer release()
	all, err := s.loadProposals()
	if err != nil {
		return State{}, err
	}
	i := all.find(id)
	if i < 0 {
		return State{}, ErrNoProposal
	}
	p := all.Open[i]
	// The file lies in the project: what it says of the topic is checked again.
	if !slices.Contains(ProposalTopics, p.Topic) {
		return State{}, fmt.Errorf("%w to propose a line for: %q", ErrUnknownTopic, p.Topic)
	}
	if strings.TrimSpace(line) == "" {
		line = p.Line
	}
	key := proposalKey(line)
	if key == "" {
		return State{}, fmt.Errorf("%w: it is empty", ErrBadLine)
	}
	if err := fsutil.CheckWriteInWorkspace(s.root, s.path(proposalsFile)); err != nil {
		return State{}, err
	}
	own, _, err := s.readOwn()
	if err != nil {
		return State{}, err
	}
	var st State
	if d := Parse(own); d.Adopted() && d.hasLine(key) {
		// Written by an Accept that did not get to close it, or by hand.
		st, err = s.Read()
	} else {
		st, err = s.addLine(p.Topic, line, w)
	}
	if err != nil {
		return State{}, err
	}
	all.Open = slices.Delete(all.Open, i, i+1)
	return st, s.saveProposals(all)
}

// Decline closes a proposal and remembers it: the line is not proposed again.
func (s *Store) Decline(id string) error {
	release, err := s.lock()
	if err != nil {
		return err
	}
	defer release()
	all, err := s.loadProposals()
	if err != nil {
		return err
	}
	i := all.find(id)
	if i < 0 {
		return ErrNoProposal
	}
	all.Declined = append(all.Declined, proposalKey(all.Open[i].Line))
	if n := len(all.Declined) - maxDeclinedProposals; n > 0 {
		all.Declined = slices.Delete(all.Declined, 0, n)
	}
	all.Open = slices.Delete(all.Open, i, i+1)
	return s.saveProposals(all)
}
