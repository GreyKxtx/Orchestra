package proof

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

func TestStatus_ClaimWithoutLocalRecordIsUnchecked(t *testing.T) {
	if got := StatusOf(nil, nil, "code"); got != StatusNone {
		t.Errorf("no claim: %q", got)
	}
	p := newProject(t, sources())
	p.want(p.tree, goTest, StatusUnchecked, "nothing was run here")

	// The records came with the folder from another place: a clone, a copy.
	p.check(p.tree, goTest, Passed, nil)
	p.want(p.tree, goTest, StatusPassed, "run here")
	q := newProject(t, sources())
	if err := os.CopyFS(filepath.Join(q.root, ".orchestra"), os.DirFS(filepath.Join(p.root, ".orchestra"))); err != nil {
		t.Fatal(err)
	}
	q.want(q.tree, goTest, StatusUnchecked, "run elsewhere")
}

func TestStatus_ChangedCommandForgetsTheResult(t *testing.T) {
	p := newProject(t, sources())
	p.check(p.tree, goTest, Passed, nil)
	for _, c := range []Claim{
		{Kind: Command, Command: "go vet ./..."},
		{Kind: Command, Command: goTest.Command, ExpectExit: 2},
		{Kind: Command, Command: goTest.Command, ExpectStdout: "ok"},
	} {
		p.want(p.tree, c, StatusUnchecked, fmt.Sprintf("%+v", c))
	}
}

func TestStatus_ShotWaitsForThePerson(t *testing.T) {
	shot := Claim{Kind: Shot, Shot: "shot-1-abcdef01.png"}
	place := Claim{Kind: Place, Path: "main.go", Quote: "package main"}
	// attach records what the claim shows, seen by nobody or by whom it says.
	attach := func(p *project, c Claim, code, by string) {
		p.t.Helper()
		r := Record{Task: "ORC-1", Item: "i1", Claim: c.Digest(), Result: Passed, CodeDigest: code, ConfirmedBy: by, At: time.Now()}
		if err := p.store.Put(r, nil); err != nil {
			p.t.Fatal(err)
		}
	}
	for _, c := range []Claim{shot, place} {
		p := newProject(t, sources())
		p.want(p.tree, c, StatusUnchecked, "came with the task, nothing of it is here")
		code := p.measure(p.tree, c).Digest()
		attach(p, c, code, "")
		p.want(p.tree, c, StatusWaiting, "attached")
		attach(p, c, code, "model")
		p.want(p.tree, c, StatusWaiting, "a model is not a person")
		attach(p, c, code, Person)
		p.want(p.tree, c, StatusPassed, "the person confirmed it")
	}
	// A picture shows the code it was taken of, whenever it is looked at.
	p := newProject(t, sources())
	code := p.measure(p.tree, shot).Digest()
	attach(p, shot, code, "")
	p.write("main.go", "package main // new\n")
	p.want(p.tree, shot, StatusStale, "the code changed before anybody looked")
	attach(p, shot, code, Person)
	p.want(p.tree, shot, StatusStale, "an old picture confirmed")
}

func TestStatus_NotRunIsNotFailed(t *testing.T) {
	for _, now := range []string{"code", "other", ""} {
		r := &Record{Claim: goTest.Digest(), Result: NotRun, Reason: "refused"}
		if got := StatusOf(&goTest, r, now); got != StatusNotRun {
			t.Errorf("not run, code %q: %q", now, got)
		}
	}
	// The code could not be measured: a pass is not claimed.
	if got := StatusOf(&goTest, &Record{Claim: goTest.Digest(), Result: Passed}, ""); got != StatusStale {
		t.Errorf("no measure on either side: %q", got)
	}
	if got := StatusOf(&goTest, &Record{Claim: goTest.Digest(), Result: "great", CodeDigest: "code"}, "code"); got != StatusUnchecked {
		t.Errorf("an unknown result: %q", got)
	}
}

func run(task, item string, i int) Record {
	return Record{Task: task, Item: item, Claim: "c", Result: Passed, ExitCode: i, CodeDigest: "code", At: time.Unix(int64(1000-i), 0)}
}

func TestStore_KeepsTheLastTenAndCutsOutput(t *testing.T) {
	root := t.TempDir()
	s, err := OpenStore(root, testKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Latest("ORC-1", "i1"); ok {
		t.Fatal("a run before the first")
	}
	if _, err := os.Stat(filepath.Join(root, ".orchestra")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("opening and reading made a folder: %v", err)
	}
	for i := range 14 {
		if err := s.Put(run("ORC-1", "i1", i), fmt.Appendf(nil, "output %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Put(run("ORC-1", "i2", 77), nil); err != nil {
		t.Fatal(err)
	}
	// The last one put, whatever the clock said.
	r, ok := s.Latest("ORC-1", "i1")
	if !ok || r.ExitCode != 13 {
		t.Fatalf("the latest is %+v", r)
	}
	if out, err := s.Output(*r); err != nil || string(out) != "output 13" {
		t.Errorf("its output is %q, %v", out, err)
	}
	if r, ok := s.Latest("ORC-1", "i2"); !ok || r.ExitCode != 77 || r.Output != "" {
		t.Errorf("the other item's run is %+v", r)
	}
	outputs := 0
	err = filepath.WalkDir(filepath.Join(root, ".orchestra", "proofs"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(path, ".txt") {
			outputs++
		}
		if st, err := d.Info(); err != nil {
			return err
		} else if runtime.GOOS != "windows" && strings.HasSuffix(path, ".txt") && st.Mode().Perm() != 0o600 {
			t.Errorf("%s is %v", path, st.Mode().Perm())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if outputs != KeptRuns {
		t.Errorf("%d outputs are kept, want %d", outputs, KeptRuns)
	}

	long := []byte("FIRST " + strings.Repeat("я", OutputLimit) + " LAST")
	if err := s.Put(run("ORC-1", "i1", 20), long); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Latest("ORC-1", "i1")
	out, err := s.Output(*r)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > OutputLimit || len(out) < OutputLimit*9/10 {
		t.Errorf("%d bytes are kept of %d", len(out), len(long))
	}
	if !bytes.HasPrefix(out, []byte("FIRST ")) || !bytes.HasSuffix(out, []byte(" LAST")) || !bytes.Contains(out, []byte("bytes left out")) || !utf8.Valid(out) {
		t.Errorf("the cut lost an end, a letter or does not say so: %.40q … %.40q", out, out[len(out)-40:])
	}
}

// Names of tasks and items come with a project; none of them is a way out of
// the folder or into another item's records.
func TestStore_NamesAreNotPaths(t *testing.T) {
	root := t.TempDir()
	s, err := OpenStore(root, testKey)
	if err != nil {
		t.Fatal(err)
	}
	names := [][2]string{{"../../x", "i"}, {"a", "b/c"}, {"a/b", "c"}, {"A", "b/c"}, {"con", "nul:x"}}
	for i, n := range names {
		if err := s.Put(run(n[0], n[1], i), []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	for i, n := range names {
		if r, ok := s.Latest(n[0], n[1]); !ok || r.ExitCode != i {
			t.Errorf("%v: %+v", n, r)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != ".orchestra" {
		t.Errorf("written beside the folder: %v", entries)
	}
	if data, err := os.ReadFile(filepath.Join(root, ".orchestra", "proofs", ".gitignore")); err != nil || string(data) != "*\n" {
		t.Errorf("git may take the records: %q, %v", data, err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	forged := run("a", "b/c", 0)
	for _, out := range []string{"../../secret.txt", "secret.txt", "/etc/passwd"} {
		forged.Output = out
		if data, err := s.Output(forged); err == nil {
			t.Errorf("output %q was read: %q", out, data)
		}
	}
}

func TestStore_RefusesARecordOfNothing(t *testing.T) {
	s, err := OpenStore(t.TempDir(), testKey)
	if err != nil {
		t.Fatal(err)
	}
	for name, spoil := range map[string]func(*Record){
		"task": func(r *Record) { r.Task = "" }, "item": func(r *Record) { r.Item = "" },
		"claim": func(r *Record) { r.Claim = "" }, "result": func(r *Record) { r.Result = "great" },
	} {
		r := run("ORC-1", "i1", 0)
		spoil(&r)
		if err := s.Put(r, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := OpenStore("", testKey); err == nil {
		t.Error("a store without a project")
	}
}

func TestStore_DamagedRecordsAreNoRecords(t *testing.T) {
	root := t.TempDir()
	s, err := OpenStore(root, testKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(run("ORC-1", "i1", 1), nil); err != nil {
		t.Fatal(err)
	}
	found, err := filepath.Glob(filepath.Join(root, ".orchestra", "proofs", "*", "runs.json"))
	if err != nil || len(found) != 1 {
		t.Fatalf("records: %v, %v", found, err)
	}
	if err := os.WriteFile(found[0], []byte(`{"runs":[{"result":"pas`), 0o600); err != nil {
		t.Fatal(err)
	}
	if r, ok := s.Latest("ORC-1", "i1"); ok {
		t.Errorf("read from a damaged file: %+v", r)
	}
	if err := s.Put(run("ORC-1", "i1", 2), nil); err != nil {
		t.Fatal(err)
	}
	if r, ok := s.Latest("ORC-1", "i1"); !ok || r.ExitCode != 2 {
		t.Errorf("after the damage: %+v", r)
	}
}

func TestStore_ManyWriters(t *testing.T) {
	root := t.TempDir()
	var wg sync.WaitGroup
	for w := range 6 {
		wg.Go(func() {
			s, err := OpenStore(root, testKey)
			if err != nil {
				t.Error(err)
				return
			}
			for i := range 5 {
				if err := s.Put(run("ORC-1", "i1", w*10+i), []byte("x")); err != nil {
					t.Error(err)
				}
				if r, ok := s.Latest("ORC-1", "i1"); !ok {
					t.Error("no run after one was put")
				} else if _, err := s.Output(*r); err != nil && !errors.Is(err, fs.ErrNotExist) {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
}
