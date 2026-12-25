package core

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/protocol"
)

// These tests hold the document's store to the applier's lock. They are here
// because internal/projectdoc knows nothing of the applier.

const (
	documentEdits     = 40
	documentEditorEnv = "ORCHESTRA_TEST_DOCUMENT_EDITOR"
)

// TestDocumentEditorProcess is the other process of the test below: it adds
// lines to ORCHESTRA.md the way an applied edit does.
func TestDocumentEditorProcess(t *testing.T) {
	root := os.Getenv(documentEditorEnv)
	if root == "" {
		t.Skip("run by TestDocument_ARuleAndAnAppliedEditLoseNothing")
	}
	path := filepath.Join(root, "ORCHESTRA.md")
	for i := 0; i < documentEdits; {
		data, err := os.ReadFile(path)
		if err != nil {
			continue // between a rename's two names
		}
		text := strings.Replace(string(data), "## About\n", fmt.Sprintf("## About\n\nedit number %d.", i), 1)
		_, err = applier.ApplyAnyOps(root, []ops.AnyOp{{Op: ops.OpFileWriteAtomic, WriteAtomic: &ops.WriteAtomicOp{
			Op: ops.OpFileWriteAtomic, Path: "ORCHESTRA.md", Content: text,
			Conditions: ops.WriteAtomicConditions{FileHash: fsutil.ComputeSHA256(data)},
		}}}, applier.ApplyOptions{})
		var stale *protocol.Error
		if errors.As(err, &stale) && stale.Code == protocol.StaleContent {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		i++
	}
}

func TestDocument_ARuleAndAnAppliedEditLoseNothing(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "ORCHESTRA.md"), []byte(document(nil)), 0o644); err != nil {
		t.Fatal(err)
	}
	other := exec.Command(os.Args[0], "-test.run=^TestDocumentEditorProcess$", "-test.timeout=60s")
	other.Env = append(os.Environ(), documentEditorEnv+"="+root)
	var said strings.Builder
	other.Stdout, other.Stderr = &said, &said
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	// Start together: the other process takes a moment to come up.
	for deadline := time.Now().Add(30 * time.Second); ; {
		if data, _ := os.ReadFile(filepath.Join(root, "ORCHESTRA.md")); strings.Contains(string(data), "edit number 0.") {
			break
		}
		if time.Now().After(deadline) {
			_ = other.Process.Kill()
			_ = other.Wait()
			t.Fatalf("the other process did not write: %s", said.String())
		}
		time.Sleep(time.Millisecond)
	}
	for i := range documentEdits {
		if err := projectdoc.Open(root).AddRule(fmt.Sprintf("rule %d.", i), ""); err != nil {
			t.Errorf("rule %d: %v", i, err)
		}
	}
	if err := other.Wait(); err != nil {
		t.Fatalf("%v: %s", err, said.String())
	}
	got := readProjectFile(t, root, "ORCHESTRA.md")
	var lost []string
	for i := range documentEdits {
		for _, want := range []string{fmt.Sprintf("edit number %d.", i), fmt.Sprintf("- rule %d.", i)} {
			if strings.Count(got, want) != 1 {
				lost = append(lost, want)
			}
		}
	}
	if len(lost) > 0 {
		t.Errorf("%d of %d lost: %v", len(lost), 2*documentEdits, lost)
	}
}

// Every write of the store waits for an edit that is being applied.
func TestDocument_EveryWriteWaitsForTheApplier(t *testing.T) {
	adopted := document(map[projectdoc.TopicID]string{projectdoc.TopicAbout: "A."})
	hash := projectdoc.Write{Hash: fsutil.ComputeSHA256([]byte(adopted))}
	line := projectdoc.Proposal{Topic: projectdoc.TopicRules, Line: "one rule"}
	for name, tc := range map[string]struct {
		text  string
		write func(s *projectdoc.Store, id string) error
	}{
		"SetTopic": {adopted, func(s *projectdoc.Store, _ string) error {
			_, err := s.SetTopic(projectdoc.TopicAbout, "B.", hash)
			return err
		}},
		"AddLine": {adopted, func(s *projectdoc.Store, _ string) error {
			_, err := s.AddLine(projectdoc.TopicRules, "r", hash)
			return err
		}},
		"AddRule": {adopted, func(s *projectdoc.Store, _ string) error { return s.AddRule("r", "") }},
		"Adopt": {"", func(s *projectdoc.Store, _ string) error {
			_, err := s.Adopt(projectdoc.AdoptRequest{Lang: "en"})
			return err
		}},
		"Propose": {adopted, func(s *projectdoc.Store, _ string) error {
			_, _, err := s.Propose(projectdoc.Proposal{Topic: projectdoc.TopicRules, Line: "another"})
			return err
		}},
		"Accept": {adopted, func(s *projectdoc.Store, id string) error {
			_, err := s.Accept(id, "", hash)
			return err
		}},
		"Decline": {adopted, func(s *projectdoc.Store, id string) error { return s.Decline(id) }},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			s, id := projectdoc.Open(root), ""
			if tc.text != "" {
				if err := os.WriteFile(filepath.Join(root, "ORCHESTRA.md"), []byte(tc.text), 0o644); err != nil {
					t.Fatal(err)
				}
				p, _, err := s.Propose(line)
				if err != nil {
					t.Fatal(err)
				}
				id = p.ID
			}
			release, err := fsutil.LockFile(filepath.Join(root, ".orchestra", "apply.lock"))
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- tc.write(s, id) }()
			select {
			case err := <-done:
				release()
				t.Fatalf("written while an edit was being applied (%v)", err)
			case <-time.After(150 * time.Millisecond):
			}
			release()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}
