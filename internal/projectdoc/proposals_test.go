package projectdoc

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func propose(t testing.TB, s *Store, topic TopicID, line string, want ProposeResult) Proposal {
	t.Helper()
	p, got, err := s.Propose(Proposal{Topic: topic, Line: line, Why: "agreed"})
	if err != nil || got != want {
		t.Fatalf("%q: %s, %v", line, got, err)
	}
	return p
}

func TestPropose_DeclinedIsNotProposedAgain(t *testing.T) {
	s, _ := openProject(t, nil)
	p := propose(t, s, TopicRules, "Errors are wrapped.", ProposeRecorded)
	if again := propose(t, s, TopicRules, "errors  are wrapped", ProposeAlreadyOpen); again.ID != p.ID || !again.At.Equal(p.At) {
		t.Errorf("%+v is not %+v", again, p)
	}
	if err := s.Decline(p.ID); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"Errors are wrapped.", "ERRORS are\nwrapped", "- errors are wrapped", "2026-01-01: Errors are wrapped."} {
		propose(t, Open(s.root), TopicDecisions, line, ProposeDeclinedBefore)
	}
	if err := s.Decline(p.ID); !errors.Is(err, ErrNoProposal) {
		t.Errorf("declined twice: %v", err)
	}
	if open, err := s.Proposals(); err != nil || len(open) != 0 {
		t.Errorf("%v, %v", open, err)
	}
}

func TestPropose_RemembersTheLastFiveHundred(t *testing.T) {
	s, _ := openProject(t, nil)
	var all proposals
	for i := range maxDeclinedProposals {
		all.Declined = append(all.Declined, fmt.Sprint("line", i))
	}
	if err := s.saveProposals(all); err != nil {
		t.Fatal(err)
	}
	if err := s.Decline(propose(t, s, TopicRules, "one more", ProposeRecorded).ID); err != nil {
		t.Fatal(err)
	}
	propose(t, s, TopicRules, "one more", ProposeDeclinedBefore)
	propose(t, s, TopicRules, "line 1", ProposeDeclinedBefore)
	propose(t, s, TopicRules, "line 0", ProposeRecorded)
}

func TestPropose_StopsAtTen(t *testing.T) {
	s, _ := openProject(t, nil)
	first := propose(t, s, TopicRules, "rule 0", ProposeRecorded)
	for i := 1; i < 10; i++ {
		propose(t, s, TopicRules, fmt.Sprint("rule ", i), ProposeRecorded)
	}
	propose(t, s, TopicRules, "rule 10", ProposeTooMany)
	if err := s.Decline(first.ID); err != nil {
		t.Fatal(err)
	}
	propose(t, s, TopicRules, "rule 10", ProposeRecorded)
}

func TestPropose_OnlyThreeTopics(t *testing.T) {
	s, _ := openProject(t, nil)
	for i, topic := range Topics {
		_, _, err := s.Propose(Proposal{Topic: topic.ID, Line: fmt.Sprint("line ", i)})
		allowed := topic.ID == TopicDecisions || topic.ID == TopicRules || topic.ID == TopicArchitecture
		if allowed != (err == nil) || !allowed && !errors.Is(err, ErrUnknownTopic) {
			t.Errorf("%s: %v", topic.ID, err)
		}
	}
	for _, p := range []Proposal{
		{Topic: "seventh", Line: "x"},
		{Topic: TopicRules, Line: " \n"},
		{Topic: TopicRules, Line: strings.Repeat("ж", 201)},
		{Topic: TopicRules, Line: "x", Why: strings.Repeat("ж", 301)},
	} {
		if _, _, err := s.Propose(p); err == nil {
			t.Errorf("taken: %.40v", p)
		}
	}
	propose(t, s, TopicRules, strings.Repeat("ж", 200), ProposeRecorded)
}

func TestPropose_KnowsWhatTheDocumentSays(t *testing.T) {
	s, st := openProject(t, nil)
	if _, err := s.AddLine(TopicDecisions, "One file.", Write{Hash: st.Hash}); err != nil {
		t.Fatal(err)
	}
	propose(t, s, TopicDecisions, "one file", ProposeInDocument)
}

func TestAccept_WritesTheLineAndClosesTheProposal(t *testing.T) {
	s, st := openProject(t, nil)
	p := propose(t, s, TopicRules, "First.", ProposeRecorded)
	q := propose(t, s, TopicRules, "Second.", ProposeRecorded)
	if err := unchanged(t, s, func() error { _, err := s.Accept(p.ID, "", Write{Hash: "old"}); return err }); !errors.Is(err, ErrStale) {
		t.Errorf("%v", err)
	}
	st, err := s.Accept(p.ID, "", Write{Hash: st.Hash})
	if err != nil {
		t.Fatal(err)
	}
	st, err = s.Accept(q.ID, "Second, as I say it.", Write{Hash: st.Hash})
	if err != nil || st.Doc.Text(TopicRules) != "- First.\n- Second, as I say it." {
		t.Errorf("%v: %q", err, st.Doc.Text(TopicRules))
	}
	if open, err := s.Proposals(); err != nil || len(open) != 0 {
		t.Errorf("%v, %v", open, err)
	}
	if _, err := s.Accept(p.ID, "", Write{Hash: st.Hash}); !errors.Is(err, ErrNoProposal) {
		t.Errorf("accepted twice: %v", err)
	}
}

func TestAccept_ALineThatIsThereOnlyClosesTheProposal(t *testing.T) {
	s, st := openProject(t, nil)
	p := propose(t, s, TopicRules, "First.", ProposeRecorded)
	st, err := s.AddLine(TopicRules, "First.", Write{Hash: st.Hash})
	if err != nil {
		t.Fatal(err)
	}
	if err := unchanged(t, s, func() error { _, err := s.Accept(p.ID, "", Write{Hash: st.Hash}); return err }); err != nil {
		t.Error(err)
	}
	if open, _ := s.Proposals(); len(open) != 0 {
		t.Errorf("%v", open)
	}
}

func TestAccept_FullTopicKeepsTheProposal(t *testing.T) {
	s, st := openProject(t, nil)
	st, err := s.SetTopic(TopicRules, strings.Repeat("x", 1195), Write{Hash: st.Hash})
	if err != nil {
		t.Fatal(err)
	}
	p := propose(t, s, TopicRules, "No room.", ProposeRecorded)
	var over *OverLimitError
	if err := unchanged(t, s, func() error { _, err := s.Accept(p.ID, "", Write{Hash: st.Hash}); return err }); !errors.As(err, &over) {
		t.Errorf("%v", err)
	}
	if open, err := s.Proposals(); err != nil || len(open) != 1 || open[0] != p {
		t.Errorf("%v, %v", open, err)
	}
}

func TestAccept_DatesADecision(t *testing.T) {
	s, st := openProject(t, nil)
	for _, line := range []string{"One file.", "2025-12-31: Two files."} {
		p := propose(t, s, TopicDecisions, line, ProposeRecorded)
		var err error
		if st, err = s.Accept(p.ID, "", Write{Hash: st.Hash}); err != nil {
			t.Fatal(err)
		}
	}
	if got := st.Doc.Text(TopicDecisions); got != "- 2026-03-04: One file.\n- 2025-12-31: Two files." {
		t.Errorf("got %q", got)
	}
}

func TestAccept_TopicInTheFileIsCheckedAgain(t *testing.T) {
	s, st := openProject(t, nil)
	writeFile(t, s.root, proposalsFile, `{"open": [{"id": "a", "topic": "commands", "line": "Tests: `+"`rm x`"+`"}]}`)
	if err := unchanged(t, s, func() error { _, err := s.Accept("a", "", Write{Hash: st.Hash}); return err }); !errors.Is(err, ErrUnknownTopic) {
		t.Errorf("%v", err)
	}
}

func TestProposals_BrokenFileIsAnError(t *testing.T) {
	s, st := openProject(t, nil)
	for _, text := range []string{"", "{", "null", " null\n", `{"declined": 1}`} {
		writeFile(t, s.root, proposalsFile, text)
		_, listErr := s.Proposals()
		_, _, proposeErr := s.Propose(Proposal{Topic: TopicRules, Line: "x"})
		_, acceptErr := s.Accept("a", "", Write{Hash: st.Hash})
		for _, err := range []error{listErr, proposeErr, acceptErr, s.Decline("a")} {
			if err == nil || !strings.Contains(err.Error(), proposalsFile) {
				t.Errorf("%q: %v", text, err)
			}
		}
		if got := readFile(t, s.root, proposalsFile); got != text {
			t.Errorf("the broken file was written over: %q", got)
		}
	}
	if err := os.Remove(s.path(proposalsFile)); err != nil {
		t.Fatal(err)
	}
	if open, err := s.Proposals(); err != nil || len(open) != 0 {
		t.Errorf("no file: %v, %v", open, err)
	}
}

func TestLockOrder_NoDeadlockBetweenDocumentAndProposals(t *testing.T) {
	s, _ := openProject(t, nil)
	done := make(chan struct{})
	var wg sync.WaitGroup
	for worker := range 4 {
		wg.Go(func() {
			s := Open(s.root)
			for i := range 8 {
				p, _, err := s.Propose(Proposal{Topic: TopicRules, Line: fmt.Sprint("rule ", worker, i)})
				if err != nil {
					t.Error(err)
				}
				st, err := s.Read()
				if err != nil {
					t.Error(err)
				}
				_, err = s.Accept(p.ID, "", Write{Hash: st.Hash})
				if errors.Is(err, ErrStale) {
					err = s.Decline(p.ID)
				}
				if err != nil && !errors.Is(err, ErrNoProposal) {
					t.Error(err)
				}
				if _, err := s.SetTopic(TopicAbout, fmt.Sprint(worker, i), Write{Hash: st.Hash}); err != nil && !errors.Is(err, ErrStale) {
					t.Error(err)
				}
			}
		})
	}
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Minute):
		t.Fatal("they wait for each other")
	}
}

func TestAccept_AnEmptyLineKeepsTheProposal(t *testing.T) {
	s, st := openProject(t, nil)
	p := propose(t, s, TopicDecisions, "One file.", ProposeRecorded)
	for _, line := range []string{"-", ".", "2026-03-04:"} {
		if err := unchanged(t, s, func() error { _, err := s.Accept(p.ID, line, Write{Hash: st.Hash}); return err }); !errors.Is(err, ErrBadLine) {
			t.Errorf("%q: %v", line, err)
		}
		if open, err := s.Proposals(); err != nil || len(open) != 1 {
			t.Errorf("%q closed it: %v, %v", line, open, err)
		}
	}
}
