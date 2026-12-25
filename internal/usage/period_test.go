package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func run(finished string, entries ...Entry) Record {
	return Record{RunID: finished, FinishedAt: finished, Entries: entries}
}

func spent(model string, tokens int, usd float64) Entry {
	return Entry{Provider: "p", Model: model, Calls: 1, PromptTokens: tokens, TotalTokens: tokens, CostUSD: usd}
}

var september = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)

func TestSummarize_CountsOnlyThePeriod(t *testing.T) {
	first, last := run("2026-09-01T00:00:00Z", spent("a", 10, 1)), run("2026-09-20T23:00:00.123456789+02:00", spent("a", 5, 0.5), spent("b", 7, 2))
	records := []Record{
		last,
		run("2026-08-31T23:59:59.999Z", spent("a", 1000, 100)),
		// Still August in UTC.
		run("2026-09-01T01:00:00+02:00", spent("b", 1000, 100)),
		first,
	}
	if got := Since(records, september); len(got) != 2 || got[0].RunID != last.RunID || got[1].RunID != first.RunID {
		t.Errorf("Since: %+v", got)
	}
	got := Summarize(records, september)
	if got.Total.TotalTokens != 22 || got.Total.Calls != 3 || got.Total.CostUSD != 3.5 {
		t.Errorf("total %+v", got.Total)
	}
	if len(got.Models) != 2 || got.Models[0].Model != "a" || got.Models[0].TotalTokens != 15 || got.Models[1].TotalTokens != 7 {
		t.Errorf("models %+v", got.Models)
	}
	// There are earlier runs, so the period is whole.
	if !got.Since.Equal(september) {
		t.Errorf("since %v", got.Since)
	}
}

// The window says from when it counts: a project used for a week has no month.
func TestSummarize_StartsAtTheFirstRecordWhenItIsLater(t *testing.T) {
	first := september.Add(48 * time.Hour)
	records := []Record{
		run(first.Add(time.Hour).Format(time.RFC3339), spent("a", 1, 0)),
		run(first.Format(time.RFC3339), spent("a", 1, 0)),
	}
	for _, from := range []time.Time{september, {}} {
		if got := Summarize(records, from); !got.Since.Equal(first) || got.Total.Calls != 2 {
			t.Errorf("from %v: %+v", from, got)
		}
	}
	if got := Summarize(nil, september); !got.Since.Equal(september) || len(got.Models) != 0 || got.Total.Calls != 0 {
		t.Errorf("nothing spent: %+v", got)
	}
}

func TestSummarize_NoPriceIsNotZeroDollars(t *testing.T) {
	got := Summarize([]Record{
		run("2026-08-01T00:00:00Z", spent("local", 5, 3)), // priced once, before the period
		run("2026-09-02T00:00:00Z", spent("local", 5, 0), spent("cloud", 5, 0)),
		run("2026-09-03T00:00:00Z", spent("cloud", 5, 0.25)),
	}, september)
	priced := map[string]bool{}
	for _, m := range got.Models {
		priced[m.Model] = m.Priced
	}
	if len(priced) != 2 || priced["local"] || !priced["cloud"] {
		t.Errorf("models %+v", got.Models)
	}
}

func TestSummarize_UndatedRecordIsInNoPeriod(t *testing.T) {
	records := []Record{run("", spent("a", 1, 1)), run("yesterday", spent("a", 1, 1)), run("2026-09-02", spent("a", 1, 1))}
	records[0].StartedAt = "2026-09-02T00:00:00Z"
	for _, from := range []time.Time{september, {}} {
		if got := Since(records, from); len(got) != 0 {
			t.Errorf("from %v: %+v", from, got)
		}
		if got := Summarize(records, from); got.Total.Calls != 0 || len(got.Models) != 0 || !got.Since.Equal(from) {
			t.Errorf("from %v: %+v", from, got)
		}
	}
}

func TestLoad_ReadsTheRotatedFileToo(t *testing.T) {
	root := t.TempDir()
	write := func(name string, records ...Record) {
		t.Helper()
		path := filepath.Join(root, ".orchestra", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		var data []byte
		for _, r := range records {
			line, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			data = append(append(data, line...), '\n')
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	load := func(want ...string) []Record {
		t.Helper()
		got, err := Load(root)
		if err != nil || len(got) != len(want) {
			t.Fatalf("got %+v, %v, want %v", got, err, want)
		}
		for i, r := range got {
			if r.RunID != want[i] {
				t.Errorf("%d: got %s, want %s", i, r.RunID, want[i])
			}
		}
		return got
	}
	const first, second, third = "2026-09-03T00:00:00Z", "2026-09-10T00:00:00Z", "2026-09-20T00:00:00Z"
	write("usage.jsonl.1", run(first, spent("a", 1, 1)), run(second, spent("a", 2, 1)))
	load(first, second) // right after a rotation there is no other file
	write("usage.jsonl", run(third, spent("a", 4, 1)))
	s := Summarize(load(first, second, third), september)
	if s.Total.TotalTokens != 7 || s.Since.Format(time.RFC3339) != first {
		t.Errorf("got %+v", s)
	}
	if err := os.Remove(filepath.Join(root, ".orchestra", "usage.jsonl.1")); err != nil {
		t.Fatal(err)
	}
	load(third)
}
