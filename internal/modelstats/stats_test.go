package modelstats

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func event(turn, path, hash string, o Outcome) Event {
	return Event{
		At: time.Unix(1_800_000_000, 0), Session: "s1", Turn: turn,
		Provider: "local", Model: "small", Mode: "build",
		Path: path, Hash: hash, Outcome: o,
	}
}

func add(t *testing.T, root string, ev ...Event) {
	t.Helper()
	if err := Append(root, ev...); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root string) []Summary {
	t.Helper()
	got, err := Read(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func want(t *testing.T, root string, sums ...Summary) {
	t.Helper()
	if got := read(t, root); !slices.Equal(got, sums) {
		t.Fatalf("got  %+v\nwant %+v", got, sums)
	}
}

func small(tasks, accepted, rejected, auto int) Summary {
	return Summary{Provider: "local", Model: "small", Tasks: tasks, Accepted: accepted, Rejected: rejected, Auto: auto}
}

// foldAt makes the log fold at n bytes for one test.
func foldAt(t *testing.T, n int64) {
	t.Helper()
	old := maxLogBytes
	maxLogBytes = n
	t.Cleanup(func() { maxLogBytes = old })
}

func logBytes(t *testing.T, root string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(logRel)))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSummary_FourTasksIsNotEnoughFiveIs(t *testing.T) {
	root := t.TempDir()
	for i := range 4 {
		// Several files decided in one turn are one task.
		turn := fmt.Sprint("t", i)
		add(t, root, event(turn, "a.go", "h1", Accepted), event(turn, "b.go", "h2", Rejected))
	}
	want(t, root, small(4, 4, 4, 0))
	if read(t, root)[0].Enough() {
		t.Fatal("four tasks are said to be enough")
	}
	add(t, root, event("t4", "a.go", "h1", Rejected))
	want(t, root, small(5, 4, 5, 0))
	if !read(t, root)[0].Enough() {
		t.Fatal("five tasks are said not to be enough")
	}
}

func TestSummary_UndoneLeavesAcceptedAndRedoneReturns(t *testing.T) {
	root := t.TempDir()
	add(t, root, event("t1", "a.go", "h1", Accepted), event("t1", "b.go", "h2", Accepted))
	want(t, root, small(1, 2, 0, 0))
	add(t, root, event("t1", "a.go", "h1", Undone))
	want(t, root, small(1, 1, 1, 0))
	add(t, root, event("t1", "a.go", "h1", Undone)) // said twice, counted once
	want(t, root, small(1, 1, 1, 0))
	add(t, root, event("t1", "a.go", "h1", Redone))
	want(t, root, small(1, 2, 0, 0))
}

func TestSummary_RepeatAddsNothingAndTheLastDecisionStands(t *testing.T) {
	root := t.TempDir()
	add(t, root, event("t1", "a.go", "h1", Accepted), event("t1", "a.go", "h1", Accepted))
	add(t, root, event("t1", "a.go", "h1", Accepted))
	want(t, root, small(1, 1, 0, 0))
	add(t, root, event("t1", "a.go", "h1", Rejected))
	want(t, root, small(1, 0, 1, 0))
	// The same text made by another turn is another version.
	add(t, root, event("t2", "a.go", "h1", Accepted))
	want(t, root, small(2, 1, 1, 0))
}

func TestSummary_AutoCountsForNobody(t *testing.T) {
	root := t.TempDir()
	add(t, root, event("t1", "a.go", "h1", Auto), event("t2", "a.go", "h2", Auto))
	want(t, root, small(0, 0, 0, 2))
	// A rewind takes it back and returns it: still nobody judged the edit.
	add(t, root, event("t1", "a.go", "h1", Undone))
	want(t, root, small(0, 0, 0, 2))
	add(t, root, event("t1", "a.go", "h1", Redone))
	want(t, root, small(0, 0, 0, 2))
}

// An edit whose accept was not recorded (nobody knew who pressed) can still be
// rewound: that must not leave a rejection with no decision behind it.
func TestSummary_RewindOfAnUnrecordedAcceptCountsForNobody(t *testing.T) {
	root := t.TempDir()
	add(t, root, event("t1", "a.go", "h1", Undone), event("t2", "a.go", "h2", Redone))
	want(t, root)
}

func TestSummary_SameNameOtherProviderIsAnotherModel(t *testing.T) {
	root := t.TempDir()
	other := event("t1", "a.go", "h1", Rejected)
	other.Provider = "cloud"
	add(t, root, event("t1", "a.go", "h1", Accepted), other)
	want(t, root,
		Summary{Provider: "cloud", Model: "small", Tasks: 1, Rejected: 1},
		small(1, 1, 0, 0))
}

func TestAppend_HoldsNoContent(t *testing.T) {
	root := t.TempDir()
	add(t, root, event("t1", "a.go", "h1", Accepted), Event{Session: "s", Turn: "t", Model: "m", Path: "p", Hash: "h", Outcome: Auto})
	keys := []string{"at", "hash", "mode", "model", "outcome", "path", "provider", "session", "turn"}
	lines := bytes.Split(bytes.TrimSpace(logBytes(t, root)), []byte("\n"))
	if len(lines) != 2 {
		t.Fatalf("%d lines, want one per decision", len(lines))
	}
	for _, line := range lines {
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatal(err)
		}
		var got []string
		for k := range m {
			got = append(got, k)
		}
		slices.Sort(got)
		if !slices.Equal(got, keys) {
			t.Errorf("the line holds %v, want %v", got, keys)
		}
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(filepath.Join(root, filepath.FromSlash(logRel)))
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Errorf("the log is %v, want 0600", st.Mode().Perm())
		}
	}
}

func TestAppend_WithoutAModelIsNotWritten(t *testing.T) {
	root := t.TempDir()
	nameless := event("t1", "a.go", "h1", Accepted)
	nameless.Model = " "
	add(t, root, nameless)
	if _, err := os.Stat(filepath.Join(root, ".orchestra")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a folder was made for nothing: %v", err)
	}
	add(t, root, nameless, event("t1", "b.go", "h2", Accepted))
	want(t, root, small(1, 1, 0, 0))
}

func TestAppend_RefusesWhatCannotBeCounted(t *testing.T) {
	for name, spoil := range map[string]func(*Event){
		"outcome": func(e *Event) { e.Outcome = "liked" },
		"session": func(e *Event) { e.Session = "" },
		"turn":    func(e *Event) { e.Turn = "" },
		"path":    func(e *Event) { e.Path = "" },
		"hash":    func(e *Event) { e.Hash = "" },
	} {
		root := t.TempDir()
		bad := event("t1", "a.go", "h1", Accepted)
		spoil(&bad)
		if err := Append(root, event("t1", "b.go", "h2", Accepted), bad); err == nil {
			t.Errorf("%s: no error", name)
		}
		if got := read(t, root); len(got) != 0 {
			t.Errorf("%s: a part of a refused batch was written: %+v", name, got)
		}
	}
}

func TestRead_SkipsADamagedLine(t *testing.T) {
	root := t.TempDir()
	add(t, root, event("t1", "a.go", "h1", Accepted))
	path := filepath.Join(root, filepath.FromSlash(logRel))
	good := logBytes(t, root)
	// Garbage, an outcome from the future, and a line cut off by a crash.
	spoiled := append([]byte("{not json\n\n"), good...)
	spoiled = append(spoiled, bytes.Replace(good, []byte(`"accepted"`), []byte(`"liked"`), 1)...)
	spoiled = append(spoiled, good[:len(good)/2]...)
	if err := os.WriteFile(path, spoiled, 0o600); err != nil {
		t.Fatal(err)
	}
	want(t, root, small(1, 1, 0, 0))
	// What is written after the cut line is not lost with it.
	add(t, root, event("t2", "a.go", "h2", Accepted))
	want(t, root, small(2, 2, 0, 0))
}

func TestRead_NoLogIsNoNumbersAndNoFolder(t *testing.T) {
	root := t.TempDir()
	want(t, root)
	if _, err := os.Stat(filepath.Join(root, ".orchestra")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("reading made a folder: %v", err)
	}
	add(t, root, event("t1", "a.go", "h1", Accepted))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Read(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled read gave %v", err)
	}
}

func TestAppend_DoesNotFollowALinkOut(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, ".orchestra")); err != nil {
		t.Skip("no links here:", err)
	}
	if err := Append(root, event("t1", "a.go", "h1", Accepted)); err == nil {
		t.Error("written through a link out of the project")
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("left outside the project: %v", entries)
	}
}

// The folded log gives the numbers of the one that was never folded, also for
// what is decided about an old version after the fold.
func TestFold_KeepsTheNumbers(t *testing.T) {
	plain, folded := t.TempDir(), t.TempDir()
	outcomes := []Outcome{Accepted, Rejected, Auto}
	var history []Event
	for i := range 300 {
		e := event(fmt.Sprint("t", i/4), fmt.Sprintf("dir/file%d.go", i%7), fmt.Sprint("h", i), outcomes[i%3])
		if i%5 == 0 {
			e.Provider = "cloud"
		}
		history = append(history, e)
		if i%9 == 0 {
			e.Outcome = Undone
			history = append(history, e)
		}
	}
	check := func(when string) {
		t.Helper()
		if a, b := read(t, plain), read(t, folded); !reflect.DeepEqual(a, b) {
			t.Fatalf("%s:\nplain  %+v\nfolded %+v", when, a, b)
		}
	}
	for start := 0; start < len(history); start += 20 {
		batch := history[start:min(start+20, len(history))]
		add(t, plain, batch...)
		func() {
			old := maxLogBytes
			defer func() { maxLogBytes = old }()
			maxLogBytes = 6000
			add(t, folded, batch...)
		}()
		check(fmt.Sprint("after ", start))
	}
	if a, b := len(logBytes(t, plain)), len(logBytes(t, folded)); b*2 > a {
		t.Fatalf("nothing was folded: %d bytes against %d", b, a)
	}
	again := func(e Event, o Outcome) Event { e.Outcome = o; return e }
	for name, e := range map[string]Event{
		"a repeat":                again(history[0], history[0].Outcome),
		"a rewind":                again(history[4], Undone),
		"a rewind taken back":     again(history[0], Redone),
		"another decision":        again(history[2], Accepted),
		"a new file, an old task": event("t0", "new.go", "h-new", Rejected),
	} {
		add(t, plain, e)
		add(t, folded, e)
		check(name)
	}
}

// Past the bound with nothing but folded lines the log is not rewritten at
// every decision.
func TestFold_IsNotRepeatedForNothing(t *testing.T) {
	root := t.TempDir()
	foldAt(t, 2000)
	var many []Event
	for i := range 400 {
		many = append(many, event(fmt.Sprint("t", i), "a.go", fmt.Sprint("h", i), Accepted))
	}
	add(t, root, many...)
	rewritten := 0
	for i := range 20 {
		before := logBytes(t, root)
		add(t, root, event(fmt.Sprint("late", i), "a.go", "h", Accepted))
		if !bytes.HasPrefix(logBytes(t, root), before) {
			rewritten++
		}
	}
	if rewritten == 0 || rewritten > 5 {
		t.Errorf("20 decisions rewrote the log %d times", rewritten)
	}
	want(t, root, small(420, 420, 0, 0))
}

func TestAppend_ManyWriters(t *testing.T) {
	root := t.TempDir()
	foldAt(t, 4000)
	const writers, each = 8, 12
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() {
			for i := range each {
				if err := Append(root, event(fmt.Sprintf("t%d-%d", w, i), "a.go", "h", Accepted)); err != nil {
					t.Error(err)
				}
				if _, err := Read(context.Background(), root); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	want(t, root, small(writers*each, writers*each, 0, 0))
}

// The numbers stay on the computer: the package can reach neither the network
// nor what exports traces.
func TestStats_NoNetworkNoTelemetry(t *testing.T) {
	const module = "github.com/orchestra/orchestra/"
	list := func(args ...string) []string {
		out, err := exec.Command("go", append([]string{"list"}, args...)...).Output()
		if err != nil {
			t.Fatalf("go list: %v", err)
		}
		return strings.Fields(string(out))
	}
	for _, imp := range list("-f", `{{join .Imports "\n"}}`, ".") {
		if imp == "net" || strings.HasPrefix(imp, "net/") {
			t.Errorf("the package imports %s", imp)
		}
	}
	// The standard net comes in under the file locks of Windows, so of what is
	// below only what would use it is refused.
	for _, dep := range list("-deps", ".") {
		if dep == "net/http" || dep == "net/rpc" || dep == "crypto/tls" || strings.HasPrefix(dep, module+"internal/") && dep != module+"internal/modelstats" {
			t.Errorf("the package reaches %s", dep)
		}
	}
}
