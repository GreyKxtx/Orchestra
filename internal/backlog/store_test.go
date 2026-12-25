package backlog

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
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

func project(t testing.TB, name string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func put(t testing.TB, root, rel, data string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func get(t testing.TB, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func missing(root, rel string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	return errors.Is(err, fs.ErrNotExist)
}

func add(t testing.TB, s *Store, title string) Row {
	t.Helper()
	r, err := s.Add(Task{Title: title, State: StateTodo, From: FromPerson})
	if err != nil {
		t.Fatalf("Add(%q): %v", title, err)
	}
	return r
}

func list(t testing.TB, s *Store) Listing {
	t.Helper()
	l, err := s.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func ids(l Listing) string {
	var out []string
	for _, r := range l.Tasks {
		out = append(out, r.ID)
	}
	return strings.Join(out, " ")
}

// link makes dir a link to target: a junction on Windows, which needs no
// right of its own.
func link(t *testing.T, target, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", dir, target).CombinedOutput(); err != nil {
			t.Skipf("no junctions here: %v %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, dir); err != nil {
		t.Skipf("no links here: %v", err)
	}
}

func taskFile(id, title string) string {
	return "---\nid: " + id + "\nstate: todo\ntitle: " + title + "\n---\n"
}

func TestStore_AddGetList(t *testing.T) {
	setToday(t, "2026-12-27")
	root := project(t, "Orchestra")
	s := Open(Options{Root: root})
	if l := list(t, s); len(l.Tasks) != 0 || !missing(root, ".orchestra") {
		t.Errorf("reading an empty project: %+v, or it left something behind", l)
	}
	r, err := s.Add(Task{ID: "XX-9", Title: "Первая", Text: "Описание", Paths: []string{"a.go"}, From: FromPerson, Items: []Item{{"раз", false}}})
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "ORC-1" || r.State != StateInbox || r.Created != "2026-12-27" || r.ChangedOutside {
		t.Errorf("Add = %+v", r)
	}
	if !strings.Contains(get(t, root, LocalDir+"/ORC-1.md"), "## Готово, когда\n") {
		t.Error("a Russian title got headings in another language")
	}
	if got, err := s.Get("ORC-1"); err != nil || !reflect.DeepEqual(got, r) {
		t.Errorf("Get = %+v, %v, want what Add gave", got, err)
	}
	for _, id := range []string{"ORC-2", "", "../ORC-1", "orc-1"} {
		if _, err := s.Get(id); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Get(%q): %v, want fs.ErrNotExist", id, err)
		}
	}
	for i := 2; i <= 11; i++ {
		add(t, s, fmt.Sprint(i))
	}
	if got := ids(list(t, s)); got != "ORC-1 ORC-2 ORC-3 ORC-4 ORC-5 ORC-6 ORC-7 ORC-8 ORC-9 ORC-10 ORC-11" {
		t.Errorf("order: %s", got)
	}
	closed, err := s.Add(Task{Title: "Closed", State: StateDone})
	if err != nil || closed.Closed != "2026-12-27" {
		t.Errorf("a task added as done: %+v, %v", closed, err)
	}
	for name, task := range map[string]Task{
		"no title": {}, "our heading": {Title: "x", Text: "## Log"}, "state": {Title: "x", State: "doing"},
		"items": {Title: "x", Items: make([]Item, MaxItems+1)}, "file": {Title: "x", Log: bigLog()},
	} {
		if _, err := s.Add(task); !errors.Is(err, ErrInvalid) && !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s: %v, want a refusal", name, err)
		}
	}
	if got := len(list(t, s).Tasks); got != 12 {
		t.Errorf("%d tasks after the refusals, want 12", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.List(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled List: %v", err)
	}
}

func bigLog() []Entry {
	log := make([]Entry, 300)
	for i := range log {
		log[i] = Entry{Who: WhoAgent, Text: strings.Repeat("x", MaxEntry)}
	}
	return log
}

const childRoot = "BACKLOG_TEST_CHILD_ROOT"

func TestStore_TwoProcessesGetDifferentIDs(t *testing.T) {
	const each = 25
	if root := os.Getenv(childRoot); root != "" {
		s := Open(Options{Root: root})
		for i := range each {
			add(t, s, fmt.Sprintf("%d of %d", i, os.Getpid()))
		}
		return
	}
	root := project(t, "Orchestra")
	var procs []*exec.Cmd
	for range 2 {
		cmd := exec.Command(os.Args[0], "-test.run=^TestStore_TwoProcessesGetDifferentIDs$")
		cmd.Env = append(os.Environ(), childRoot+"="+root)
		cmd.Stdout, cmd.Stderr = new(bytes.Buffer), new(bytes.Buffer)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		procs = append(procs, cmd)
	}
	for _, cmd := range procs {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("%v\n%s%s", err, cmd.Stdout, cmd.Stderr)
		}
	}
	l := list(t, Open(Options{Root: root}))
	titles := map[string]bool{}
	for i, r := range l.Tasks {
		if want := fmt.Sprintf("ORC-%d", i+1); r.ID != want || r.ChangedOutside {
			t.Errorf("task %d: %s, changed outside %v", i, r.ID, r.ChangedOutside)
		}
		titles[r.Title] = true
	}
	if len(l.Tasks) != 2*each || len(titles) != 2*each || l.Foreign != 0 || len(l.Problems) != 0 {
		t.Errorf("%d tasks, %d titles, %d foreign, %v", len(l.Tasks), len(titles), l.Foreign, l.Problems)
	}
}

func TestStore_ADeletedNumberIsNotReused(t *testing.T) {
	root := project(t, "Orchestra")
	s := Open(Options{Root: root})
	add(t, s, "one")
	add(t, s, "two")
	if err := s.Delete("ORC-2", ""); err != nil {
		t.Fatal(err)
	}
	if r := add(t, s, "three"); r.ID != "ORC-3" {
		t.Errorf("after deleting ORC-2: %s, want ORC-3", r.ID)
	}
	// One that came with somebody's commit was never given out here.
	put(t, root, LocalDir+"/ORC-40.md", taskFile("ORC-40", "pulled"))
	if err := s.Delete("ORC-40", ""); err != nil {
		t.Fatal(err)
	}
	if r := add(t, s, "next"); r.ID != "ORC-41" {
		t.Errorf("after deleting a pulled ORC-40: %s", r.ID)
	}
	// And one a person has seen may go with a pull.
	put(t, root, LocalDir+"/ORC-50.md", taskFile("ORC-50", "pulled"))
	if err := s.Seen("ORC-50", fsutil.ComputeSHA256([]byte(taskFile("ORC-50", "pulled")))); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, LocalDir, "ORC-50.md")); err != nil {
		t.Fatal(err)
	}
	if r := add(t, s, "next"); r.ID != "ORC-51" {
		t.Errorf("after ORC-50 went away: %s", r.ID)
	}
	for _, broken := range []string{"", "{", `{"last":{"ORC":-5,"X":99999999999},"seen":null}`, "[]"} {
		if broken == "" {
			if err := os.Remove(filepath.Join(root, ".orchestra", "backlog.json")); err != nil {
				t.Fatal(err)
			}
		} else {
			put(t, root, ".orchestra/backlog.json", broken)
		}
		before := len(list(t, s).Tasks)
		add(t, s, "without the memory")
		if got := len(list(t, s).Tasks); got != before+1 {
			t.Errorf("memory %q: %d tasks after %d", broken, got, before)
		}
	}
}

func TestStore_ForeignFolderIsLeftAlone(t *testing.T) {
	t.Run("small", func(t *testing.T) { foreignFolder(t, false) })
	t.Run("large", func(t *testing.T) { foreignFolder(t, true) })
}

func foreignFolder(t *testing.T, large bool) {
	root := project(t, "Orchestra")
	theirs := map[string]string{
		"tasks/worker.py": "print(1)\n", "tasks/README.md": "# Tasks\n", "tasks/ORC-1.md": "# ORC-1\n\nnotes of ours\n",
	}
	if large {
		theirs["tasks/ORC-1.md"] = strings.Repeat("a long text of theirs\n", MaxFile/10)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	for rel, data := range theirs {
		put(t, root, rel, data)
		if err := os.Chtimes(filepath.Join(root, rel), old, old); err != nil {
			t.Fatal(err)
		}
	}
	intact := func(after string) {
		t.Helper()
		for rel, data := range theirs {
			st, err := os.Stat(filepath.Join(root, rel))
			if err != nil || !st.ModTime().Equal(old) || get(t, root, rel) != data {
				t.Errorf("after %s, %s is not what it was (%v)", after, rel, err)
			}
		}
	}
	s := Open(Options{Root: root, Dir: "tasks"})
	if l := list(t, s); len(l.Tasks) != 0 || l.Foreign != 3 || len(l.Problems) != 0 {
		t.Errorf("List = %+v, want 3 foreign files", l)
	}
	if r := add(t, s, "ours"); r.ID != "ORC-2" {
		t.Errorf("Add gave %s; ORC-1.md is somebody's file", r.ID)
	}
	intact("Add")
	if _, err := s.Get("ORC-1"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Get: %v", err)
	}
	if _, err := s.Update("ORC-1", "", Edit{Title: ptr("x")}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Update: %v", err)
	}
	if err := s.Seen("ORC-1", fsutil.ComputeSHA256([]byte(theirs["tasks/ORC-1.md"]))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Seen: %v", err)
	}
	if err := s.Delete("ORC-1", ""); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Delete: %v", err)
	}
	intact("the refusals")
	if n, err := s.Move("docs/tasks", func() error { return nil }); n != 1 || err != nil {
		t.Errorf("Move = %d, %v", n, err)
	}
	intact("Move")
	if !missing(root, "tasks/ORC-2.md") || !missing(root, "docs/tasks/ORC-1.md") {
		t.Error("Move took the wrong files")
	}
}

func TestStore_UpdateWithAnOldHash(t *testing.T) {
	root := project(t, "Orchestra")
	s := Open(Options{Root: root})
	r := add(t, s, "one")
	second, err := s.Update("ORC-1", r.Hash, Edit{Title: ptr("two")})
	if err != nil || second.Title != "two" || second.Hash == r.Hash || second.ChangedOutside {
		t.Fatalf("Update = %+v, %v", second, err)
	}
	before := get(t, root, LocalDir+"/ORC-1.md")
	if _, err := s.Update("ORC-1", r.Hash, Edit{Title: ptr("three")}); !errors.Is(err, ErrStale) {
		t.Errorf("an old hash: %v, want ErrStale", err)
	}
	if err := s.Delete("ORC-1", r.Hash); !errors.Is(err, ErrStale) {
		t.Errorf("Delete with an old hash: %v", err)
	}
	if err := s.Seen("ORC-1", r.Hash); !errors.Is(err, ErrStale) {
		t.Errorf("Seen with an old hash: %v", err)
	}
	if err := s.Seen("ORC-1", ""); !errors.Is(err, ErrStale) {
		t.Errorf("Seen without a hash: %v", err)
	}
	if get(t, root, LocalDir+"/ORC-1.md") != before {
		t.Error("a refused edit changed the file")
	}
	if _, err := s.Update("ORC-1", "", Edit{Title: ptr("three")}); err != nil {
		t.Errorf("without a hash: %v", err)
	}
	if err := s.Delete("ORC-1", ""); err != nil || !missing(root, LocalDir+"/ORC-1.md") {
		t.Errorf("Delete: %v", err)
	}
	if _, err := s.Update("ORC-1", "", Edit{}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Update of a deleted task: %v", err)
	}
}

func TestStore_TwoEditsAtOnce(t *testing.T) {
	// A reader that has waited its time out may see a task between the two
	// writes of an edit; on a slow disk this many edits take longer than that.
	wait := settleWait
	settleWait = time.Minute
	t.Cleanup(func() { settleWait = wait })
	root := project(t, "Orchestra")
	const n = 10
	task := Task{Title: "one"}
	for i := range n {
		task.Items = append(task.Items, Item{Text: fmt.Sprint(i)})
	}
	if _, err := Open(Options{Root: root}).Add(task); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	edit := func(e Edit) {
		defer wg.Done()
		if _, err := Open(Options{Root: root}).Update("ORC-1", "", e); err != nil {
			t.Error(err)
		}
	}
	// Whoever reads meanwhile sees a whole task, and none changed by a stranger.
	stop, read := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(read)
		s := Open(Options{Root: root})
		for {
			select {
			case <-stop:
				return
			default:
			}
			l, err := s.List(context.Background())
			if err != nil || len(l.Tasks) != 1 || l.Tasks[0].ChangedOutside || len(l.Tasks[0].Items) != n {
				t.Errorf("read during the edits: %+v, %v", l, err)
				return
			}
		}
	}()
	for i := range n {
		wg.Add(2)
		go edit(Edit{Tick: &TickEdit{i, fmt.Sprint(i), true}})
		go edit(Edit{Log: &Entry{Who: WhoAgent, Text: fmt.Sprint(i)}})
	}
	wg.Wait()
	close(stop)
	<-read
	r, err := Open(Options{Root: root}).Get("ORC-1")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range r.Items {
		if !item.Done {
			t.Errorf("item %s lost its tick", item.Text)
		}
	}
	if len(r.Log) != n || r.ChangedOutside {
		t.Errorf("%d entries of %d, changed outside %v", len(r.Log), n, r.ChangedOutside)
	}
}

func TestStore_ChangedOutside(t *testing.T) {
	root := project(t, "Orchestra")
	s := Open(Options{Root: root})
	r := add(t, s, "one")
	outside := func(want bool, when string) Row {
		t.Helper()
		got, err := s.Get("ORC-1")
		if err != nil || got.ChangedOutside != want {
			t.Errorf("%s: ChangedOutside = %v (%v)", when, got.ChangedOutside, err)
		}
		if l := list(t, s); l.Tasks[0].ChangedOutside != want {
			t.Errorf("%s: the list says otherwise", when)
		}
		return got
	}
	outside(false, "added")
	put(t, root, LocalDir+"/ORC-1.md", get(t, root, LocalDir+"/ORC-1.md")+"\nmore\n")
	outside(true, "written around the store")
	if got, err := s.Update("ORC-1", "", Edit{Log: &Entry{Who: WhoAgent, Text: "x", Outside: true}}); err != nil || !got.ChangedOutside {
		t.Errorf("Update took the mark off: %+v, %v", got, err)
	}
	r = outside(true, "after an edit of ours")
	if err := s.Seen("ORC-1", r.Hash); err != nil {
		t.Fatal(err)
	}
	r = outside(false, "seen by a person")
	if r.Log[0].Outside {
		t.Error("the entry is still somebody else's text after a person has seen it")
	}

	put(t, root, LocalDir+"/ORC-7.md", taskFile("ORC-7", "made by hand"))
	if got, err := s.Get("ORC-7"); err != nil || !got.ChangedOutside {
		t.Errorf("a file made around the store: %+v, %v", got, err)
	}
	if err := os.Remove(filepath.Join(root, ".orchestra", "backlog.json")); err != nil {
		t.Fatal(err)
	}
	for _, r := range list(t, s).Tasks {
		if !r.ChangedOutside {
			t.Errorf("%s is not marked though nothing is remembered", r.ID)
		}
	}
}

func TestStore_SeenAcceptsWhatTheAgentWrote(t *testing.T) {
	s := Open(Options{Root: project(t, "Orchestra")})
	r, err := s.Add(Task{Title: "one", From: FromAgentOutside})
	if err != nil || r.From != FromAgentOutside {
		t.Fatalf("%+v, %v", r, err)
	}
	if err := s.Seen(r.ID, r.Hash); err != nil {
		t.Fatal(err)
	}
	if r, err = s.Get(r.ID); err != nil || r.From != FromAgent || r.ChangedOutside {
		t.Errorf("%+v, %v", r, err)
	}
}

func TestStore_BrokenFilesAreShownNotEdited(t *testing.T) {
	root := project(t, "Orchestra")
	conflict, err := os.ReadFile("testdata/conflict.md")
	if err != nil {
		t.Fatal(err)
	}
	put(t, root, LocalDir+"/ORC-12.md", string(conflict))
	put(t, root, LocalDir+"/ORC-13.md", taskFile("ORC-13", "x")+strings.Repeat("x", MaxFile))
	s := Open(Options{Root: root})
	l := list(t, s)
	if ids(l) != "ORC-12" || l.Tasks[0].Broken != BrokenConflict || !reflect.DeepEqual(l.Problems, []Problem{{"ORC-13.md", ProblemTooLarge}}) {
		t.Errorf("List = %+v", l)
	}
	if _, err := s.Update("ORC-12", "", Edit{Title: ptr("x")}); !errors.Is(err, ErrReadOnly) {
		t.Errorf("Update: %v", err)
	}
	if err := s.Seen("ORC-12", l.Tasks[0].Hash); !errors.Is(err, ErrReadOnly) {
		t.Errorf("Seen: %v", err)
	}
	if err := s.Delete("ORC-12", ""); !errors.Is(err, ErrReadOnly) {
		t.Errorf("Delete: %v", err)
	}
	if get(t, root, LocalDir+"/ORC-12.md") != string(conflict) {
		t.Error("the file changed")
	}
}

// What cannot be read is not taken for nothing: writing it anew would lose it.
func TestStore_UnreadableMemory(t *testing.T) {
	root := project(t, "Orchestra")
	put(t, root, LocalDir+"/ORC-1.md", taskFile("ORC-1", "x"))
	put(t, root, ".orchestra/backlog.json/x", "")
	s := Open(Options{Root: root})
	if _, err := s.Add(Task{Title: "x"}); err == nil || !missing(root, LocalDir+"/ORC-2.md") {
		t.Errorf("Add: %v", err)
	}
	if l := list(t, s); len(l.Tasks) != 1 || !l.Tasks[0].ChangedOutside {
		t.Errorf("List = %+v", l)
	}
}

func TestStore_Prefix(t *testing.T) {
	root := project(t, "Orchestra")
	put(t, root, LocalDir+"/ABC-3.md", taskFile("ABC-3", "a"))
	put(t, root, LocalDir+"/ABC-4.md", taskFile("ABC-4", "b"))
	put(t, root, LocalDir+"/XYZ-9.md", taskFile("XYZ-9", "c"))
	put(t, root, LocalDir+"/QQ-1.md", "notes")
	if r := add(t, Open(Options{Root: root}), "x"); r.ID != "ABC-5" {
		t.Errorf("%s, want the prefix most of the files have", r.ID)
	}
	if r := add(t, Open(Options{Root: root, Prefix: "NEW"}), "x"); r.ID != "NEW-1" {
		t.Errorf("%s, want the prefix of the settings", r.ID)
	}
	bad := Open(Options{Root: root, Prefix: "a/b"})
	if _, err := bad.Add(Task{Title: "x"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a prefix that is none: %v", err)
	}
	if got, err := Open(Options{Root: root}).Prefix(); got != "ABC" || err != nil {
		t.Errorf("Prefix = %q, %v", got, err)
	}
}

func TestStore_RemembersWhatWasImported(t *testing.T) {
	root := project(t, "Orchestra")
	s := Open(Options{Root: root})
	a, b := "0123456789abcdef", "fedcba9876543210"
	if _, err := s.Add(Task{Title: "a", From: "docs/x.md#" + a}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("ORC-1", ""); err != nil {
		t.Fatal(err)
	}
	put(t, root, LocalDir+"/ORC-5.md", strings.Replace(taskFile("ORC-5", "b"), "state:", "from: docs/y.md#"+b+"\nstate:", 1))
	if _, err := s.Add(Task{Title: "c", From: "check:p#" + a}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Imported(context.Background())
	if err != nil || !reflect.DeepEqual(got, map[string]bool{a: true, b: true}) {
		t.Errorf("Imported = %v, %v, want the deleted one and the pulled one", got, err)
	}
	var mem struct{ Imported []string }
	if err := json.Unmarshal([]byte(get(t, root, ".orchestra/backlog.json")), &mem); err != nil || len(mem.Imported) != 1 {
		t.Errorf("remembered: %v, %v", mem.Imported, err)
	}
}

func TestStore_Move(t *testing.T) {
	ok := func() error { return nil }
	setup := func(t *testing.T) (string, *Store, map[string]string) {
		root := project(t, "Orchestra")
		s := Open(Options{Root: root})
		files := map[string]string{}
		for _, title := range []string{"one", "два"} {
			id := add(t, s, title).ID
			files[id+".md"] = get(t, root, LocalDir+"/"+id+".md")
		}
		conflict := "---\r\nid: ORC-9\r\n---\r\n<<<<<<< a\r\n>>>>>>> b\r\n"
		put(t, root, LocalDir+"/ORC-9.md", conflict)
		files["ORC-9.md"] = conflict
		return root, s, files
	}
	holds := func(t *testing.T, root, dir string, files map[string]string) {
		t.Helper()
		for name, data := range files {
			if missing(root, dir+"/"+name) || get(t, root, dir+"/"+name) != data {
				t.Errorf("%s/%s is not there as it was", dir, name)
			}
		}
	}

	t.Run("there and back", func(t *testing.T) {
		root, s, files := setup(t)
		saved := 0
		n, err := s.Move("tasks", func() error {
			saved++
			holds(t, root, LocalDir, files)
			holds(t, root, "tasks", files)
			return nil
		})
		if n != 3 || err != nil || saved != 1 {
			t.Fatalf("Move = %d, %v, saved %d times", n, err, saved)
		}
		holds(t, root, "tasks", files)
		if !missing(root, LocalDir) {
			t.Error("the old folder is still there, empty")
		}
		if l := list(t, s); len(l.Tasks) != 3 || l.Tasks[0].ChangedOutside {
			t.Errorf("after the move: %+v", l)
		}
		if n, err := s.Move(LocalDir, ok); n != 3 || err != nil {
			t.Fatalf("back: %d, %v", n, err)
		}
		holds(t, root, LocalDir, files)
		if !missing(root, "tasks") {
			t.Error("tasks is still there, empty")
		}
	})
	t.Run("a name is taken", func(t *testing.T) {
		root, s, files := setup(t)
		put(t, root, "tasks/orc-2.md", "theirs")
		n, err := s.Move("tasks", func() error { t.Error("the setting was saved"); return nil })
		if n != 0 || !errors.Is(err, fs.ErrExist) || !strings.Contains(err.Error(), "orc-2.md") {
			t.Errorf("Move = %d, %v", n, err)
		}
		holds(t, root, LocalDir, files)
		if !missing(root, "tasks/ORC-1.md") {
			t.Error("something was copied before the refusal")
		}
	})
	t.Run("the setting is not saved", func(t *testing.T) {
		root, s, files := setup(t)
		n, err := s.Move("docs/deep/tasks", func() error { return errors.New("no") })
		if n != 0 || err == nil {
			t.Errorf("Move = %d, %v", n, err)
		}
		holds(t, root, LocalDir, files)
		if !missing(root, "docs") {
			t.Error("the copies, or the folders made for them, are still there")
		}
		if got := len(list(t, s).Tasks); got != 3 {
			t.Errorf("%d tasks after the failed move", got)
		}
	})
	t.Run("stopped before the setting was saved", func(t *testing.T) {
		root, s, files := setup(t)
		func() {
			defer func() { _ = recover() }()
			_, _ = s.Move("tasks", func() error { panic("the program ended here") })
		}()
		holds(t, root, LocalDir, files)
		if n, err := Open(Options{Root: root}).Move("tasks", ok); n != 3 || err != nil {
			t.Fatalf("once more: %d, %v", n, err)
		}
		holds(t, root, "tasks", files)
		if !missing(root, LocalDir) {
			t.Error("the old files are still there")
		}
	})
	t.Run("stopped before the old files were removed", func(t *testing.T) {
		root, _, files := setup(t)
		for name, data := range files {
			put(t, root, "tasks/"+name, data)
		}
		s := Open(Options{Root: root, Dir: "tasks"})
		if got := len(list(t, s).Tasks); got != 3 {
			t.Fatalf("%d tasks in the new place", got)
		}
		if n, err := s.Move(LocalDir, ok); n != 3 || err != nil {
			t.Errorf("and back: %d, %v", n, err)
		}
		holds(t, root, LocalDir, files)
	})
	t.Run("an old file changed meanwhile", func(t *testing.T) {
		root, s, files := setup(t)
		n, err := s.Move("tasks", func() error {
			put(t, root, LocalDir+"/ORC-1.md", files["ORC-1.md"]+"late\n")
			return nil
		})
		if n != 3 || !errors.Is(err, ErrLeftBehind) || !strings.Contains(err.Error(), "ORC-1.md") {
			t.Errorf("Move = %d, %v, want ErrLeftBehind with the name", n, err)
		}
		if get(t, root, LocalDir+"/ORC-1.md") != files["ORC-1.md"]+"late\n" {
			t.Error("what was written meanwhile is lost")
		}
	})
	t.Run("to where it is", func(t *testing.T) {
		root, s, files := setup(t)
		saved := 0
		save := func() error { saved++; return nil }
		if n, err := s.Move(".orchestra/tasks/", save); n != 0 || err != nil {
			t.Errorf("Move = %d, %v", n, err)
		}
		holds(t, root, LocalDir, files)
		if _, err := s.Move("tasks", save); err != nil {
			t.Fatal(err)
		}
		// The same folder by another spelling, where the file system says so.
		if _, err := s.Move("Tasks", save); err != nil {
			t.Fatal(err)
		}
		holds(t, root, "Tasks", files)
		if saved != 3 || len(list(t, s).Tasks) != 3 {
			t.Errorf("saved %d times, %d tasks", saved, len(list(t, s).Tasks))
		}
	})
	t.Run("a list while the setting is saved", func(t *testing.T) {
		_, s, _ := setup(t)
		n, err := s.Move("tasks", func() error {
			_, err := s.List(context.Background())
			return err
		})
		if n != 3 || err != nil {
			t.Errorf("Move = %d, %v", n, err)
		}
	})
	t.Run("to nowhere", func(t *testing.T) {
		root, s, files := setup(t)
		if _, err := s.Move("../x", ok); !errors.Is(err, ErrBadDir) {
			t.Errorf("Move out of the project: %v", err)
		}
		holds(t, root, LocalDir, files)
	})
}

func TestStore_BadDir(t *testing.T) {
	root := project(t, "Orchestra")
	s := Open(Options{Root: root, Dir: "../elsewhere"})
	if _, err := s.List(context.Background()); !errors.Is(err, ErrBadDir) {
		t.Errorf("List: %v", err)
	}
	if _, err := s.Add(Task{Title: "x"}); !errors.Is(err, ErrBadDir) {
		t.Errorf("Add: %v", err)
	}
	if !missing(root, "../elsewhere") || !missing(root, ".orchestra") {
		t.Error("something was made for a folder that was refused")
	}
}

func TestCheckDir(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "project")
	put(t, base, "outside/x", "")
	put(t, root, "docs/a.md", "")
	put(t, root, "file", "")
	put(t, root, ".git/config", "")
	put(t, root, ".orchestra/agency/x", "")
	link(t, filepath.Join(base, "outside"), filepath.Join(root, "out"))
	link(t, filepath.Join(root, ".git"), filepath.Join(root, "store"))
	link(t, filepath.Join(root, ".orchestra"), filepath.Join(root, "own"))
	link(t, filepath.Join(root, "docs"), filepath.Join(root, "papers"))
	for dir, want := range map[string]string{
		"tasks": "tasks", "docs/tasks/": "docs/tasks", "./a//b/../c": "a/c", `docs\work`: "docs/work", "docs": "docs",
		LocalDir: LocalDir, ".orchestra/tasks/": LocalDir, ".Orchestra/Tasks": LocalDir, "papers/tasks": "papers/tasks",
		"": "", " ": "", ".": "", "..": "", "../x": "", "a/../../x": "", "/abs": "", filepath.Join(root, "tasks"): "", "C:x": "", "a:b": "",
		"out": "", "out/tasks": "", ".git": "", ".git/x": "", "sub/.git/x": "", ".GIT./x": "", "store/x": "",
		".orchestra": "", ".orchestra/agency": "", ".orchestra/tasks/sub": "", ".orchestra./agency": "", "own/agency": "",
		".orchestra.yml": "", "ORCHESTRA.md": "", "file": "", "file/tasks": "", "tasks.": "", "a\nb": "", "a\x00b": "",
	} {
		got, err := CheckDir(root, dir)
		if got != want || (err == nil) != (want != "") || err != nil && !errors.Is(err, ErrBadDir) {
			t.Errorf("CheckDir(%q) = %q, %v, want %q", dir, got, err, want)
		}
	}
	if _, err := CheckDir("", "tasks"); err == nil {
		t.Error("a project without a root")
	}
}

func TestSuggestDir(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"nothing there":     {nil, "tasks"},
		"only ours":         {map[string]string{"tasks/ORC-1.md": taskFile("ORC-1", "x")}, "tasks"},
		"somebody's folder": {map[string]string{"tasks/worker.py": ""}, "docs/tasks"},
		"ours and theirs":   {map[string]string{"tasks/ORC-1.md": taskFile("ORC-1", "x"), "tasks/sub/x": ""}, "docs/tasks"},
		"a file":            {map[string]string{"tasks": ""}, "docs/tasks"},
		"both":              {map[string]string{"tasks/a": "", "docs/tasks/ORC-1.md": "notes"}, "backlog"},
		"no docs folder":    {map[string]string{"tasks/a": "", "docs": ""}, "backlog"},
	} {
		root := project(t, "p")
		for rel, data := range c.files {
			put(t, root, rel, data)
		}
		if got := SuggestDir(root); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestPrefixFor(t *testing.T) {
	for name, want := range map[string]string{
		"Orchestra": "ORC", "Магазин": "TASK", "a-b": "TASK", "": "TASK", "go": "GO", "my-app": "MY",
		"a-service": "SER", "Магазин shop": "SHO", "3d-print": "PRI", "ſabc": "ABC",
	} {
		got := PrefixFor(name)
		if got != want || !ValidID(got+"-1") {
			t.Errorf("PrefixFor(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestStore_LinksAreNotFollowedOut(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "project")
	put(t, base, "outside/ORC-1.md", taskFile("ORC-1", "theirs"))
	put(t, root, "a", "")
	link(t, filepath.Join(base, "outside"), filepath.Join(root, ".orchestra"))
	s := Open(Options{Root: root, Dir: "tasks"})
	if _, err := s.Add(Task{Title: "x"}); !errors.Is(err, fsutil.ErrOutsideWorkspace) {
		t.Errorf("Add with .orchestra leading out: %v", err)
	}
	if !missing(base, "outside/backlog.json") || !missing(base, "outside/backlog.lock") {
		t.Error("the store wrote outside the project")
	}
}

func BenchmarkStore_List500(b *testing.B) {
	root := project(b, "Orchestra")
	text := strings.Repeat("A line of the description, as long as they are.\n", 20)
	for i := 1; i <= 500; i++ {
		id := fmt.Sprintf("ORC-%d", i)
		put(b, root, LocalDir+"/"+id+".md", string(New(Task{ID: id, State: StateTodo, Title: "A task " + id, Text: text,
			Paths: []string{"internal/backlog"}, From: FromPerson, Created: "2026-12-25",
			Items: []Item{{"one", true}, {"two", false}}, Log: []Entry{{"2026-12-25", WhoAgent, "found it", false}}}, "en")))
	}
	s := Open(Options{Root: root})
	b.ResetTimer()
	for b.Loop() {
		if l := list(b, s); len(l.Tasks) != 500 {
			b.Fatal(len(l.Tasks))
		}
	}
}
