package trajectory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeLog(t *testing.T, root, id, content string) string {
	t.Helper()
	p := Path(root, id)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func eventLine(seq int, payload string) string {
	data, _ := json.Marshal(payload)
	return fmt.Sprintf(`{"seq":%d,"time_ms":1,"type":"step","source":"core","data":%s}`, seq, data) + "\n"
}

// A line that will not parse was dropped without a word: a log with a hole in
// it read as a log of a shorter session.
func TestReadLog_CountsTheLinesItCannotRead(t *testing.T) {
	root := t.TempDir()
	p := writeLog(t, root, "s1", eventLine(1, "a")+"{\"seq\":2,\"ty\n"+eventLine(3, "c")+"not json\n"+eventLine(5, "e"))
	if err := os.WriteFile(p+".1", []byte("garbage\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	log, err := ReadLog(root, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if !log.Recorded || len(log.Events) != 3 || log.Unreadable != 3 {
		t.Fatalf("recorded %v, %d events, %d unreadable; want true, 3, 3", log.Recorded, len(log.Events), log.Unreadable)
	}
}

// Every turn begins by finding the sequence's last number. It is at the end of
// the log, whatever is there: a torn or broken line, an event longer than a
// read's chunk, blank lines, or nothing but broken lines at all.
func TestLastSeq_FromTheEnd(t *testing.T) {
	long := strings.Repeat("x", 3*tailChunk)
	cases := []struct {
		name, content string
		want          int64
	}{
		{"empty", "", 0},
		{"one event", eventLine(7, "a"), 7},
		{"no final newline", strings.TrimSuffix(eventLine(1, "a")+eventLine(2, "b"), "\n"), 2},
		{"torn tail", eventLine(1, "a") + eventLine(2, "b") + `{"seq":3,"ti` + "\n", 2},
		{"blank lines", eventLine(4, "a") + "\n\r\n\n", 4},
		{"longer than a chunk", eventLine(1, "a") + eventLine(2, long), 2},
		{"before a broken line longer than a chunk", eventLine(8, "a") + "{" + long + "\n", 8},
		{"nothing readable", "x\ny\n", 0},
		{"far behind", eventLine(9, "a") + strings.Repeat("broken\n", tailChunk/3), 9},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := writeLog(t, t.TempDir(), "s1", tc.content)
			got, err := lastSeq(p)
			if err != nil || got != tc.want {
				t.Fatalf("lastSeq = %d, %v; want %d", got, err, tc.want)
			}
		})
	}
}

// Opening the log for a turn does not read the log: a session near the
// rotation limit cost tens of megabytes of JSON before the model was asked.
func TestLastSeq_ReadsOnlyTheTail(t *testing.T) {
	root := t.TempDir()
	var b strings.Builder
	for i := 1; b.Len() < 40*tailChunk; i++ {
		b.WriteString(eventLine(i, strings.Repeat("y", 500)))
	}
	b.WriteString(eventLine(1_000_000, "last"))
	p := writeLog(t, root, "s1", b.String())
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	r := &countingReaderAt{f: f}
	got, err := lastSeqAt(r, int64(b.Len()))
	if err != nil || got != 1_000_000 {
		t.Fatalf("lastSeqAt = %d, %v", got, err)
	}
	if r.n > 2*tailChunk {
		t.Fatalf("read %d bytes of %d to find the last event", r.n, b.Len())
	}
}

type countingReaderAt struct {
	f *os.File
	n int
}

func (c *countingReaderAt) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.f.ReadAt(p, off)
	c.n += n
	return n, err
}

// The older generation is asked only when the current file has no event of its
// own: right after a rotation.
func TestNewWriter_SequenceGoesOnAfterRotation(t *testing.T) {
	root := t.TempDir()
	p := writeLog(t, root, "s1", "")
	if err := os.WriteFile(p+".1", []byte(eventLine(41, "a")), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := NewWriter(root, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Append("step", nil); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	log, err := ReadLog(root, "s1")
	if err != nil || len(log.Events) != 2 || log.Events[1].Seq != 42 {
		t.Fatalf("events after the rotation: %+v, %v", log.Events, err)
	}
}
