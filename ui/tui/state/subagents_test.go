package state

import (
	"testing"
	"time"
)

func TestSubagentTracker_QueuedStartedDone(t *testing.T) {
	tr := NewSubagentTracker()
	tr.OnQueued("b", "worker", `{"target_files":["handler.go"]}`, "waiting target_file lock")
	tr.OnStarted("a", "worker", `{"intent":"edit","target_files":["router.go","handler.go"]}`, time.Now())
	snaps := tr.Snapshot(time.Now())
	if len(snaps) != 2 {
		t.Fatalf("len=%d", len(snaps))
	}
	if snaps[0].TaskID != "b" || snaps[0].Status != "queued" {
		t.Fatalf("first=%+v", snaps[0])
	}
	if snaps[1].Goal != "router.go" || snaps[1].Status != "running" {
		t.Fatalf("second=%+v", snaps[1])
	}

	tr.OnDone("a", "worker", "done", "ok", "", time.Now().Add(time.Second))
	snaps = tr.Snapshot(time.Now())
	if snaps[1].Status != "done" || snaps[1].ResultSummary != "ok" {
		t.Fatalf("done=%+v", snaps[1])
	}
	if !tr.HasActive() {
		t.Fatal("queued B must keep HasActive")
	}
	tr.Reset()
	if tr.HasActive() || len(tr.Snapshot(time.Now())) != 0 {
		t.Fatal("reset must clear tracker")
	}
}

// A child stopped at its step limit ends "incomplete": it is neither done nor
// failed, and says why it stopped. A failure is told before what was done.
func TestSubagentTracker_HowItEnded(t *testing.T) {
	for _, c := range []struct{ status, summary, err, want, text string }{
		{"done", "all edited", "", "done", "all edited"},
		{"incomplete", "two of three", "stopped at the step limit", "incomplete", "stopped at the step limit · two of three"},
		{"incomplete", "", "", "incomplete", ""},
		{"error", "half", "no such model", "failed", "no such model"},
		{"error", "half", "", "failed", "half"},
		{"cancelled", "", "", "failed", "cancelled"},
		{"something_new", "", "", "failed", "something_new"},
	} {
		tr := NewSubagentTracker()
		tr.OnStarted("a", "worker", "goal", time.Now())
		tr.OnDone("a", "worker", c.status, c.summary, c.err, time.Now())
		got := tr.Snapshot(time.Now())[0]
		if got.Status != c.want || got.ResultSummary != c.text {
			t.Errorf("%s: status=%q text=%q, want %q %q", c.status, got.Status, got.ResultSummary, c.want, c.text)
		}
		if tr.HasActive() {
			t.Errorf("%s: still active", c.status)
		}
	}
}
