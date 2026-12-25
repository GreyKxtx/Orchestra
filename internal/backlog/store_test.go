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
	"sync/atomic"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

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

// setting is backlog.dir as every window reads it from the disk.
type setting struct {
	mu  sync.Mutex
	dir string
}

func (s *setting) now() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dir, nil
}

func (s *setting) set(dir string) func() error {
	return func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.dir = dir
		return nil
	}
}

// memoryOf is where the tests keep a project's memory: outside of it.
func memoryOf(root string) string { return filepath.Join(filepath.Dir(root), "memory", "backlog.json") }

func open(root string, dir *setting) *Store {
	return Open(Options{Root: root, Dir: dir.now, Memory: memoryOf(root)})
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
	s := open(root, new(setting))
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
		s := open(root, new(setting))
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
	l := list(t, open(root, new(setting)))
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
	s := open(root, new(setting))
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
			if err := os.Remove(memoryOf(root)); err != nil {
				t.Fatal(err)
			}
		} else {
			put(t, filepath.Dir(memoryOf(root)), "backlog.json", broken)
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
	dir := &setting{dir: "tasks"}
	s := open(root, dir)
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
	if n, err := s.Move("docs/tasks", dir.set("docs/tasks")); n != 1 || err != nil {
		t.Errorf("Move = %d, %v", n, err)
	}
	intact("Move")
	if !missing(root, "tasks/ORC-2.md") || !missing(root, "docs/tasks/ORC-1.md") {
		t.Error("Move took the wrong files")
	}
}

func TestStore_UpdateWithAnOldHash(t *testing.T) {
	root := project(t, "Orchestra")
	s := open(root, new(setting))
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
	if _, err := open(root, new(setting)).Add(task); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	edit := func(e Edit) {
		defer wg.Done()
		if _, err := open(root, new(setting)).Update("ORC-1", "", e); err != nil {
			t.Error(err)
		}
	}
	// Whoever reads meanwhile sees a whole task, and none changed by a stranger.
	stop, read := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(read)
		s := open(root, new(setting))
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
	r, err := open(root, new(setting)).Get("ORC-1")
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
	s := open(root, new(setting))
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
	if err := os.Remove(memoryOf(root)); err != nil {
		t.Fatal(err)
	}
	for _, r := range list(t, s).Tasks {
		if !r.ChangedOutside {
			t.Errorf("%s is not marked though nothing is remembered", r.ID)
		}
	}
}

func TestStore_SeenAcceptsWhatTheAgentWrote(t *testing.T) {
	s := open(project(t, "Orchestra"), new(setting))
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
	s := open(root, new(setting))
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
	put(t, memoryOf(root), "x", "")
	s := open(root, new(setting))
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
	if r := add(t, open(root, new(setting)), "x"); r.ID != "ABC-5" {
		t.Errorf("%s, want the prefix most of the files have", r.ID)
	}
	if r := add(t, Open(Options{Root: root, Prefix: "NEW", Memory: memoryOf(root)}), "x"); r.ID != "NEW-1" {
		t.Errorf("%s, want the prefix of the settings", r.ID)
	}
	bad := Open(Options{Root: root, Prefix: "a/b", Memory: memoryOf(root)})
	if _, err := bad.Add(Task{Title: "x"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a prefix that is none: %v", err)
	}
	if got, err := open(root, new(setting)).Prefix(); got != "ABC" || err != nil {
		t.Errorf("Prefix = %q, %v", got, err)
	}
}

func TestStore_RemembersWhatWasImported(t *testing.T) {
	root := project(t, "Orchestra")
	s := open(root, new(setting))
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
	if err := json.Unmarshal([]byte(get(t, filepath.Dir(memoryOf(root)), "backlog.json")), &mem); err != nil || len(mem.Imported) != 1 {
		t.Errorf("remembered: %v, %v", mem.Imported, err)
	}
}

func TestStore_Move(t *testing.T) {
	setup := func(t *testing.T) (string, *setting, *Store, map[string]string) {
		root := project(t, "Orchestra")
		dir := new(setting)
		s := open(root, dir)
		files := map[string]string{}
		for _, title := range []string{"one", "два"} {
			id := add(t, s, title).ID
			files[id+".md"] = get(t, root, LocalDir+"/"+id+".md")
		}
		conflict := "---\r\nid: ORC-9\r\n---\r\n<<<<<<< a\r\n>>>>>>> b\r\n"
		put(t, root, LocalDir+"/ORC-9.md", conflict)
		files["ORC-9.md"] = conflict
		return root, dir, s, files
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
		root, dir, s, files := setup(t)
		saved := 0
		n, err := s.Move("tasks", func() error {
			saved++
			holds(t, root, LocalDir, files)
			holds(t, root, "tasks", files)
			return dir.set("tasks")()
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
		if n, err := s.Move(LocalDir, dir.set("")); n != 3 || err != nil {
			t.Fatalf("back: %d, %v", n, err)
		}
		holds(t, root, LocalDir, files)
		if !missing(root, "tasks") {
			t.Error("tasks is still there, empty")
		}
	})
	t.Run("a name is taken", func(t *testing.T) {
		root, _, s, files := setup(t)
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
		root, _, s, files := setup(t)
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
		root, dir, s, files := setup(t)
		func() {
			defer func() { _ = recover() }()
			_, _ = s.Move("tasks", func() error { panic("the program ended here") })
		}()
		holds(t, root, LocalDir, files)
		if n, err := open(root, dir).Move("tasks", dir.set("tasks")); n != 3 || err != nil {
			t.Fatalf("once more: %d, %v", n, err)
		}
		holds(t, root, "tasks", files)
		if !missing(root, LocalDir) {
			t.Error("the old files are still there")
		}
	})
	t.Run("stopped before the old files were removed", func(t *testing.T) {
		root, dir, _, files := setup(t)
		for name, data := range files {
			put(t, root, "tasks/"+name, data)
		}
		_ = dir.set("tasks")()
		s := open(root, dir)
		if got := len(list(t, s).Tasks); got != 3 {
			t.Fatalf("%d tasks in the new place", got)
		}
		if n, err := s.Move(LocalDir, dir.set(LocalDir)); n != 3 || err != nil {
			t.Errorf("and back: %d, %v", n, err)
		}
		holds(t, root, LocalDir, files)
	})
	t.Run("an old file changed meanwhile", func(t *testing.T) {
		root, dir, s, files := setup(t)
		n, err := s.Move("tasks", func() error {
			put(t, root, LocalDir+"/ORC-1.md", files["ORC-1.md"]+"late\n")
			return dir.set("tasks")()
		})
		if n != 3 || !errors.Is(err, ErrLeftBehind) || !strings.Contains(err.Error(), "ORC-1.md") {
			t.Errorf("Move = %d, %v, want ErrLeftBehind with the name", n, err)
		}
		if get(t, root, LocalDir+"/ORC-1.md") != files["ORC-1.md"]+"late\n" {
			t.Error("what was written meanwhile is lost")
		}
	})
	t.Run("to where it is", func(t *testing.T) {
		root, dir, s, files := setup(t)
		saved := 0
		save := func(to string) func() error {
			return func() error { saved++; return dir.set(to)() }
		}
		if n, err := s.Move(".orchestra/tasks/", save(LocalDir)); n != 0 || err != nil {
			t.Errorf("Move = %d, %v", n, err)
		}
		holds(t, root, LocalDir, files)
		if _, err := s.Move("tasks", save("tasks")); err != nil {
			t.Fatal(err)
		}
		// The same folder by another spelling, where the file system says so.
		if _, err := s.Move("Tasks", save("Tasks")); err != nil {
			t.Fatal(err)
		}
		holds(t, root, "Tasks", files)
		if saved != 3 || len(list(t, s).Tasks) != 3 {
			t.Errorf("saved %d times, %d tasks", saved, len(list(t, s).Tasks))
		}
	})
	t.Run("a list while the setting is saved", func(t *testing.T) {
		_, dir, s, _ := setup(t)
		n, err := s.Move("tasks", func() error {
			if _, err := s.List(context.Background()); err != nil {
				return err
			}
			return dir.set("tasks")()
		})
		if n != 3 || err != nil {
			t.Errorf("Move = %d, %v", n, err)
		}
	})
	t.Run("stopped while a file was being made", func(t *testing.T) {
		root, dir, s, files := setup(t)
		put(t, root, "tasks/ORC-1.md", "")
		if n, err := s.Move("tasks", dir.set("tasks")); n != 3 || err != nil {
			t.Fatalf("Move over an empty file under our name = %d, %v", n, err)
		}
		holds(t, root, "tasks", files)
		put(t, root, "docs/orc-1.md", "")
		if _, err := s.Move("docs", dir.set("docs")); runtime.GOOS == "windows" && !errors.Is(err, fs.ErrExist) {
			t.Errorf("an empty file by another spelling is not a leftover: %v", err)
		}
	})
	t.Run("a copy written to meanwhile", func(t *testing.T) {
		root, _, s, files := setup(t)
		_, err := s.Move("tasks", func() error {
			put(t, root, "tasks/ORC-1.md", files["ORC-1.md"]+"late\n")
			return errors.New("no")
		})
		if err == nil || get(t, root, "tasks/ORC-1.md") != files["ORC-1.md"]+"late\n" {
			t.Errorf("taking the move back lost what was written into the copy (%v)", err)
		}
		holds(t, root, LocalDir, files)
	})
	t.Run("saved, and the setting still names the old folder", func(t *testing.T) {
		root, _, s, files := setup(t)
		n, err := s.Move("tasks", func() error { return nil })
		if n != 0 || !errors.Is(err, ErrNotSaved) || !missing(root, "tasks") {
			t.Errorf("Move = %d, %v, want ErrNotSaved and no copies", n, err)
		}
		holds(t, root, LocalDir, files)
	})
	t.Run("saved, and the setting cannot be read", func(t *testing.T) {
		root, dir, _, files := setup(t)
		saved, cause := false, errors.New("busy")
		s := Open(Options{Root: root, Memory: memoryOf(root), Dir: func() (string, error) {
			if saved {
				saved = false
				return "", cause
			}
			return dir.now()
		}})
		n, err := s.Move("tasks", func() error {
			saved = true
			return dir.set("tasks")()
		})
		if n != 3 || !errors.Is(err, ErrLeftBehind) || !errors.Is(err, cause) {
			t.Errorf("Move = %d, %v, want ErrLeftBehind and the cause", n, err)
		}
		holds(t, root, LocalDir, files)
		holds(t, root, "tasks", files)
		if got := len(list(t, s).Tasks); got != 3 {
			t.Errorf("%d tasks once the setting can be read", got)
		}
	})
	t.Run("an error, and the setting is saved all the same", func(t *testing.T) {
		root, dir, s, files := setup(t)
		cause := errors.New("late")
		n, err := s.Move("tasks", func() error { return errors.Join(dir.set("tasks")(), cause) })
		if n != 3 || errors.Is(err, ErrLeftBehind) || !errors.Is(err, cause) {
			t.Errorf("Move = %d, %v, want the cause alone", n, err)
		}
		holds(t, root, "tasks", files)
		holds(t, root, LocalDir, nil)
		if got := len(list(t, s).Tasks); got != 3 {
			t.Errorf("%d tasks where the setting says", got)
		}
	})
	t.Run("an error, the setting saved, and a file written to meanwhile", func(t *testing.T) {
		root, dir, s, _ := setup(t)
		cause := errors.New("late")
		n, err := s.Move("tasks", func() error {
			put(t, root, LocalDir+"/ORC-1.md", "mine")
			return errors.Join(dir.set("tasks")(), cause)
		})
		if n != 3 || !errors.Is(err, ErrLeftBehind) || !errors.Is(err, cause) || !strings.Contains(err.Error(), "ORC-1.md") {
			t.Errorf("Move = %d, %v, want ErrLeftBehind with the file, and the cause", n, err)
		}
	})
	t.Run("an error, and the setting cannot be read", func(t *testing.T) {
		root, dir, _, files := setup(t)
		busy, cause := false, errors.New("no")
		s := Open(Options{Root: root, Memory: memoryOf(root), Dir: func() (string, error) {
			if busy {
				return "", errors.New("busy")
			}
			return dir.now()
		}})
		n, err := s.Move("tasks", func() error { busy = true; return cause })
		if n != 0 || errors.Is(err, ErrLeftBehind) || !errors.Is(err, cause) {
			t.Errorf("Move = %d, %v, want the cause alone", n, err)
		}
		holds(t, root, "tasks", files)
		holds(t, root, LocalDir, files)
	})
	t.Run("an error with nothing to move", func(t *testing.T) {
		_, dir, s, _ := setup(t)
		cause := errors.New("no")
		n, err := s.Move(LocalDir, func() error { return errors.Join(dir.set(LocalDir)(), cause) })
		if n != 0 || errors.Is(err, ErrLeftBehind) || !errors.Is(err, cause) {
			t.Errorf("Move = %d, %v", n, err)
		}
	})
	t.Run("to nowhere", func(t *testing.T) {
		root, dir, s, files := setup(t)
		if _, err := s.Move("../x", dir.set("../x")); !errors.Is(err, ErrBadDir) {
			t.Errorf("Move out of the project: %v", err)
		}
		holds(t, root, LocalDir, files)
	})
}

// Whatever waits for a move finds the tasks where they went.
func TestStore_WaitsForAMove(t *testing.T) {
	wait := settleWait
	settleWait = time.Minute
	t.Cleanup(func() { settleWait = wait })
	for _, two := range []bool{false, true} {
		for name, c := range map[string]struct {
			do   func(s *Store, dir *setting) (string, error)
			want string
			ids  string
		}{
			"Add": {func(s *Store, _ *setting) (string, error) {
				r, err := s.Add(Task{Title: "two"})
				return r.ID, err
			}, "ORC-2", "ORC-1 ORC-2"},
			"Update": {func(s *Store, _ *setting) (string, error) {
				r, err := s.Update("ORC-1", "", Edit{Title: ptr("new")})
				return r.Title, err
			}, "new", "ORC-1"},
			"Seen": {func(s *Store, _ *setting) (string, error) {
				return "", s.Seen("ORC-1", hashOf(s, "ORC-1"))
			}, "", "ORC-1"},
			"Delete": {func(s *Store, _ *setting) (string, error) { return "", s.Delete("ORC-1", "") }, "", ""},
			"Get": {func(s *Store, _ *setting) (string, error) {
				r, err := s.Get("ORC-1")
				return r.ID, err
			}, "ORC-1", "ORC-1"},
			"List": {func(s *Store, _ *setting) (string, error) {
				l, err := s.List(context.Background())
				return ids(l), err
			}, "ORC-1", "ORC-1"},
			"Prefix": {func(s *Store, _ *setting) (string, error) { return s.Prefix() }, "ABC", "ORC-1"},
			"Imported": {func(s *Store, _ *setting) (string, error) {
				m, err := s.Imported(context.Background())
				return fmt.Sprint(len(m)), err
			}, "1", "ORC-1"},
			"Move": {func(s *Store, dir *setting) (string, error) {
				n, err := s.Move("docs/tasks", dir.set("docs/tasks"))
				return fmt.Sprint(n), err
			}, "1", "ORC-1"},
		} {
			t.Run(fmt.Sprintf("%s, two stores %v", name, two), func(t *testing.T) {
				root := project(t, "Orchestra")
				dir := new(setting)
				first := open(root, dir)
				if _, err := first.Add(Task{Title: "one", From: "docs/x.md#0123456789abcdef"}); err != nil {
					t.Fatal(err)
				}
				if name == "Prefix" { // a sign of its own: the project's name gives ORC as well
					root2 := filepath.Join(root, filepath.FromSlash(LocalDir))
					put(t, root2, "ABC-1.md", taskFile("ABC-1", "x"))
					put(t, root2, "ABC-2.md", taskFile("ABC-2", "x"))
				}
				second := first
				if two {
					second = open(root, dir)
				}
				type answer struct {
					got string
					err error
				}
				done := make(chan answer)
				if _, err := first.Move("tasks", func() error {
					go func() {
						got, err := c.do(second, dir)
						done <- answer{got, err}
					}()
					// Time to begin. Were it late, it would meet a finished move.
					time.Sleep(100 * time.Millisecond)
					return dir.set("tasks")()
				}); err != nil {
					t.Fatal(err)
				}
				if a := <-done; a.got != c.want || a.err != nil {
					t.Errorf("got %q, %v, want %q", a.got, a.err, c.want)
				}
				if name != "Prefix" {
					if got := ids(list(t, second)); got != c.ids {
						t.Errorf("afterwards the list is %q, want %q", got, c.ids)
					}
				}
				if !missing(root, LocalDir) {
					t.Error("something went into the old folder")
				}
			})
		}
	}
}

func hashOf(s *Store, id string) string {
	r, _ := s.Get(id)
	return r.Hash
}

// A reader that has waited its time out asks again where the tasks are.
func TestStore_ReadsThroughAMoveItCouldNotWaitFor(t *testing.T) {
	wait := settleWait
	settleWait = 0
	t.Cleanup(func() { settleWait = wait })
	root := project(t, "Orchestra")
	dir := new(setting)
	add(t, open(root, dir), "one")
	asked := 0
	s := Open(Options{Root: root, Memory: memoryOf(root), Dir: func() (string, error) {
		if asked++; asked == 1 {
			// The other window moves the tasks right after the answer.
			if _, err := open(root, dir).Move("tasks", dir.set("tasks")); err != nil {
				t.Error(err)
			}
			return LocalDir, nil
		}
		return dir.now()
	}})
	// Without a lock file a reader does not wait at all.
	if err := os.Remove(filepath.Join(root, ".orchestra", "backlog.lock")); err != nil {
		t.Fatal(err)
	}
	if got := ids(list(t, s)); got != "ORC-1" {
		t.Errorf("the list is %q", got)
	}
}

func TestStore_BadDir(t *testing.T) {
	root := project(t, "Orchestra")
	s := open(root, &setting{dir: "../elsewhere"})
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
	// The default folder needs no setting, and a clone can bring it as a link.
	for _, to := range []string{".git", ".orchestra/agency", "docs"} {
		at := filepath.Join(root, filepath.FromSlash(LocalDir))
		link(t, filepath.Join(root, filepath.FromSlash(to)), at)
		if got, err := CheckDir(root, LocalDir); (err == nil) != (to == "docs") {
			t.Errorf("%s as a link to %s: %q, %v", LocalDir, to, got, err)
		}
		if err := os.Remove(at); err != nil {
			t.Fatal(err)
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

func TestStore_MemoryIsOutsideTheProject(t *testing.T) {
	root := project(t, "Orchestra")
	s := open(root, new(setting))
	add(t, s, "one")
	if !missing(root, ".orchestra/backlog.json") || get(t, filepath.Dir(memoryOf(root)), "backlog.json") == "" {
		t.Error("the memory is in the project")
	}
	if st, err := os.Stat(memoryOf(root)); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("the memory's mode: %v, %v", st, err)
	}

	// A clone brings a task and a memory that vouches for it.
	pulled := taskFile("ORC-5", "theirs")
	put(t, root, LocalDir+"/ORC-5.md", pulled)
	put(t, root, ".orchestra/backlog.json", fmt.Sprintf(`{"last":{"ORC":999999},"seen":{"ORC-5":%q},"imported":["0123456789abcdef"]}`,
		fsutil.ComputeSHA256([]byte(pulled))))
	if r, err := s.Get("ORC-5"); err != nil || !r.ChangedOutside {
		t.Errorf("the project's own file vouches for a task: %+v, %v", r, err)
	}
	if got, err := s.Imported(context.Background()); err != nil || len(got) != 0 {
		t.Errorf("Imported = %v, %v", got, err)
	}
	if r := add(t, s, "next"); r.ID != "ORC-6" {
		t.Errorf("%s, want ORC-6", r.ID)
	}

	none := Open(Options{Root: root})
	if _, err := none.List(context.Background()); !errors.Is(err, ErrNoMemory) {
		t.Errorf("List without a path of the memory: %v", err)
	}
	if _, err := none.Get("ORC-1"); !errors.Is(err, ErrNoMemory) {
		t.Errorf("Get: %v", err)
	}
	if _, err := none.Add(Task{Title: "x"}); !errors.Is(err, ErrNoMemory) {
		t.Errorf("Add: %v", err)
	}
	if _, err := none.Move("tasks", func() error { return nil }); !errors.Is(err, ErrNoMemory) {
		t.Errorf("Move: %v", err)
	}
	if _, err := Open(Options{Root: root, Memory: "backlog.json"}).Prefix(); !errors.Is(err, ErrNoMemory) {
		t.Errorf("a relative path: %v", err)
	}
}

func TestStore_NewFileIsNeverEmpty(t *testing.T) {
	defer func(old func(string, string) error) { linkFile = old }(linkFile)
	root := project(t, "Orchestra")
	s := open(root, new(setting))
	path := filepath.Join(root, filepath.FromSlash(LocalDir), "ORC-1.md")
	links := 0
	linkFile = func(from, to string) error {
		links++
		if data, err := os.ReadFile(from); err != nil || len(data) == 0 || !missing(root, LocalDir+"/ORC-1.md") {
			t.Errorf("the name is taken before the file is whole (%v)", err)
		}
		return os.Link(from, to)
	}
	if add(t, s, "one"); links != 1 {
		t.Errorf("the new file was put in its place by %d links, want 1", links)
	}
	if err := s.create(path, []byte("x"), 0o644); !errors.Is(err, fs.ErrExist) {
		t.Errorf("over a file that is there: %v", err)
	}
	// Where there are no hard links.
	linkFile = func(from, to string) error {
		return &os.LinkError{Op: "link", Old: from, New: to, Err: errors.ErrUnsupported}
	}
	if r := add(t, s, "two"); r.ID != "ORC-2" || r.ChangedOutside {
		t.Errorf("%+v", r)
	}
	if err := s.create(path, []byte("x"), 0o644); !errors.Is(err, fs.ErrExist) {
		t.Errorf("over a file that is there: %v", err)
	}
	if l := list(t, s); ids(l) != "ORC-1 ORC-2" || l.Foreign != 0 {
		t.Errorf("%+v", l)
	}
}

// A large file is somebody's text: its size must not become our work.
func TestStore_LargeFileCostsLittle(t *testing.T) {
	root := project(t, "Orchestra")
	for i, head := range []string{"title: [\n", "title:\n", "state: x\n", "a: b\n", "<<<<<<< a\n"} {
		id := fmt.Sprintf("ORC-%d", i+1)
		put(t, root, LocalDir+"/"+id+".md", "---\nid: "+id+"\n"+strings.Repeat(head, 3<<20/len(head)))
	}
	var calls, asked atomic.Int64
	defer func(old func([]byte, any) error) { unmarshal = old }(unmarshal)
	unmarshal = func(data []byte, v any) error {
		calls.Add(1)
		asked.Add(int64(len(data)))
		return yaml.Unmarshal(data, v)
	}
	s := open(root, new(setting))
	l := list(t, s)
	if len(l.Tasks) != 0 || len(l.Problems) != 5 {
		t.Errorf("%d tasks, problems %v", len(l.Tasks), l.Problems)
	}
	if calls.Load() > 5*6 || asked.Load() > MaxFile {
		t.Errorf("YAML was asked %d times about %d bytes", calls.Load(), asked.Load())
	}
	data, err := s.readFile(context.Background(), filepath.Join(root, filepath.FromSlash(LocalDir), "ORC-1.md"))
	if err != nil || len(data) > MaxFile+1 {
		t.Errorf("%d bytes were read (%v)", len(data), err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(LocalDir)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.read(ctx, filepath.Join(root, filepath.FromSlash(LocalDir)), entries[0]); !errors.Is(err, context.Canceled) {
		t.Errorf("reading one file after the end of the context: %v", err)
	}
}

func TestStore_FailedAddImportsNothing(t *testing.T) {
	root := project(t, "Orchestra")
	s := open(root, new(setting))
	add(t, s, "one")
	works := linkFile
	defer func() { linkFile = works }()
	// The folder is gone the moment the file is to be made, and a file has its
	// name: neither a link nor anything else can be made in it.
	dir := filepath.Join(root, filepath.FromSlash(LocalDir))
	linkFile = func(string, string) error {
		if err := os.Rename(dir, dir+".away"); err != nil {
			t.Error(err)
		}
		put(t, root, LocalDir, "")
		return errors.ErrUnsupported
	}
	if _, err := s.Add(Task{Title: "two", From: "docs/x.md#0123456789abcdef"}); err == nil {
		t.Fatal("Add into nowhere succeeded")
	}
	linkFile = works
	if err := errors.Join(os.Remove(dir), os.Rename(dir+".away", dir)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Imported(context.Background()); err != nil || len(got) != 0 {
		t.Errorf("Imported = %v, %v, and there is no such task", got, err)
	}
	if r := add(t, s, "three"); r.ID != "ORC-3" {
		t.Errorf("%s, want ORC-3: the number was given out", r.ID)
	}
}

func TestStore_KeepsTheMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there are no such modes here")
	}
	root := project(t, "Orchestra")
	dir := new(setting)
	s := open(root, dir)
	add(t, s, "one")
	if err := os.Chmod(filepath.Join(root, LocalDir, "ORC-1.md"), 0o600); err != nil {
		t.Fatal(err)
	}
	mode := func(rel string) {
		t.Helper()
		if st, err := os.Stat(filepath.Join(root, rel)); err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v", rel, st, err)
		}
	}
	if _, err := s.Update("ORC-1", "", Edit{Title: ptr("x")}); err != nil {
		t.Fatal(err)
	}
	mode(LocalDir + "/ORC-1.md")
	if _, err := s.Move("tasks", dir.set("tasks")); err != nil {
		t.Fatal(err)
	}
	mode("tasks/ORC-1.md")
}

// A stop while a file is written leaves what it was written into.
func TestStore_LeftoversGo(t *testing.T) {
	root := project(t, "Orchestra")
	dir := &setting{dir: "tasks"}
	s := open(root, dir)
	add(t, s, "one")
	ours := []string{"ORC-1.md.tmp-123", "ORC-7.md.tmp-1", "ORC-7.md.tmp-1.tmp-456"}
	theirs := []string{"orc-1.md.tmp-1", "ORC-1.md.tmp-", "ORC-1.md.tmp-x", "ORC-1.md.tmp", "notes.md.tmp-1", "ORC-1.md.tmp-1.bak", "ORC-1.md.tmp-1.tmp-2.tmp-3"}
	leave := func(folder string, names []string) {
		for _, n := range names {
			put(t, root, folder+"/"+n, "x")
		}
	}
	gone := func(when, folder string, want bool) {
		t.Helper()
		for _, n := range ours {
			if missing(root, folder+"/"+n) != want {
				t.Errorf("%s: %s/%s gone is %v", when, folder, n, !want)
			}
		}
	}
	leave("tasks", ours)
	if l := list(t, s); l.Foreign != 0 || len(l.Tasks) != 1 || len(l.Problems) != 0 {
		t.Errorf("List = %+v", l)
	}
	gone("reading", "tasks", false)
	if got := SuggestDir(root); got != "tasks" {
		t.Errorf("SuggestDir passes over the folder: %q", got)
	}
	if _, err := s.Update("ORC-1", "", Edit{Title: ptr("x")}); err != nil {
		t.Fatal(err)
	}
	gone("an edit", "tasks", true)

	leave("tasks", ours)
	leave("docs/tasks", ours)
	if _, err := s.Move("docs/tasks", dir.set("docs/tasks")); err != nil {
		t.Fatal(err)
	}
	gone("a move, in the new folder", "docs/tasks", true)
	if !missing(root, "tasks") {
		t.Error("the old folder stays because of what was left in it")
	}

	leave("docs/tasks", theirs)
	put(t, root, "docs/tasks/ORC-9.md.tmp-1/x", "a folder of that name")
	add(t, s, "two")
	for _, n := range append(theirs, "ORC-9.md.tmp-1/x") {
		if missing(root, "docs/tasks/"+n) {
			t.Errorf("%s was not ours to remove", n)
		}
	}
	if l := list(t, s); l.Foreign != len(theirs)+1 {
		t.Errorf("%d foreign, want %d", l.Foreign, len(theirs)+1)
	}
}

func TestStore_NoNumbersLeft(t *testing.T) {
	root := project(t, "Orchestra")
	put(t, root, LocalDir+"/ORC-999999.md", "theirs")
	if _, err := open(root, new(setting)).Add(Task{Title: "x"}); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "another prefix") {
		t.Errorf("Add: %v, want a word on what helps", err)
	}
}

// A cancelled reader does not go on waiting for the lock.
func TestStore_CancelledWhileWaiting(t *testing.T) {
	wait := settleWait
	settleWait = time.Hour
	t.Cleanup(func() { settleWait = wait })
	root := project(t, "Orchestra")
	s := open(root, new(setting))
	add(t, s, "one")
	unlock, err := fsutil.LockFile(filepath.Join(root, ".orchestra", "backlog.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := s.List(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("List: %v", err)
	}
}

func TestStore_ReadErrorsKeepTheirCause(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "project")
	put(t, root, "a", "")
	put(t, base, "outside/ORC-1.md", "x")
	link(t, filepath.Join(base, "outside"), filepath.Join(root, "out"))
	_, err := open(root, new(setting)).readFile(context.Background(), filepath.Join(root, "out", "ORC-1.md"))
	if !errors.Is(err, fsutil.ErrOutsideWorkspace) || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%v, want ErrOutsideWorkspace", err)
	}
}

func TestStore_LinksAreNotFollowedOut(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "project")
	put(t, base, "outside/ORC-1.md", taskFile("ORC-1", "theirs"))
	put(t, root, "a", "")
	link(t, filepath.Join(base, "outside"), filepath.Join(root, ".orchestra"))
	s := open(root, &setting{dir: "tasks"})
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
	s := open(root, new(setting))
	b.ResetTimer()
	for b.Loop() {
		if l := list(b, s); len(l.Tasks) != 500 {
			b.Fatal(len(l.Tasks))
		}
	}
}
