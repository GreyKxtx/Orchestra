package climate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var noon = time.Date(2025, 5, 1, 12, 0, 0, 0, time.UTC)

func reading(minutes int, temperature float64) Reading {
	return Reading{Sensor: "north", At: noon.Add(time.Duration(minutes) * time.Minute), Temperature: temperature, Humidity: 60}
}

func TestJudge(t *testing.T) {
	for _, tt := range []struct {
		r    Reading
		want Level
	}{
		{reading(0, 20), Fine},
		{reading(0, 33), Warn},
		{reading(0, 4), Alarm},
		{reading(-11, 20), Silent},
	} {
		if got := Judge(tt.r, noon); got != tt.want {
			t.Errorf("%+v: %s, want %s", tt.r, got, tt.want)
		}
	}
}

func TestHistoryKeepsOrderAndForgets(t *testing.T) {
	h := NewHistory()
	for _, minutes := range []int{0, 2, 1} {
		h.Add(reading(minutes, float64(20+minutes)))
	}
	got := h.Since("north", noon.Add(time.Minute))
	if len(got) != 2 || got[0].Temperature != 21 || got[1].Temperature != 22 {
		t.Errorf("%+v", got)
	}
	late := reading(0, 25)
	late.At = noon.Add(Keep + 90*time.Second)
	h.Add(late)
	if got := h.Since("north", noon); len(got) != 2 {
		t.Errorf("after two days: %+v", got)
	}
}

func TestHistoryTellsWatchers(t *testing.T) {
	h := NewHistory()
	readings, stop := h.Watch()
	h.Add(reading(0, 20))
	if r := <-readings; r.Temperature != 20 {
		t.Errorf("%+v", r)
	}
	stop()
	h.Add(reading(1, 21))
	if len(readings) != 0 {
		t.Error("told after stop")
	}
}

func TestJournalAfterARestart(t *testing.T) {
	name := filepath.Join(t.TempDir(), "readings.jsonl")
	j, old, err := OpenJournal(name, noon)
	if err != nil || len(old) != 0 {
		t.Fatalf("%v, %v", old, err)
	}
	for _, minutes := range []int{-5, 5, 6} {
		if err := j.Write(reading(minutes, 20)); err != nil {
			t.Fatal(err)
		}
	}
	j.Close()
	f, err := os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"sensor":"nor`)
	f.Close()

	j, old, err = OpenJournal(name, noon)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	if len(old) != 2 {
		t.Errorf("%+v", old)
	}
}
