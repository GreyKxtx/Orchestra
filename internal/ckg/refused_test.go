package ckg

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/treeparse"
	"github.com/orchestra/orchestra/protocol"
)

// A file the parser is not given (internal/treeparse) is one whose content is
// unknown: not empty, not wrong, not right.

// inOwnProcess runs the calling test in a process of its own, since a parser
// that runs out of stack ends the one it is in. It reports true in the parent.
func inOwnProcess(t *testing.T) bool {
	t.Helper()
	const mark = "CKG_TEST_CHILD"
	if os.Getenv(mark) == t.Name() {
		return false
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.timeout=5m")
	cmd.Env = append(os.Environ(), mark+"="+t.Name())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the process ended with %v:\n%.1500s", err, out)
	}
	return true
}

func tooDeep() string { return strings.Repeat("{a:", 20_000) }

func TestUpdateGraph_GoesOnWithoutAFileTooDeepToParse(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	root, store, orch := newIndexedTree(t)
	deep := []string{"deep.css", "deep.html", "deep.js", "deep.ts", "deep.tsx", "script.html", "style.html"}
	for _, name := range deep {
		writeGoFile(t, root, name, tooDeep())
	}
	writeGoFile(t, root, "deep.html", strings.Repeat("<b>{", 20_000))
	writeGoFile(t, root, "script.html", "<p id=\"x\"></p><script>"+tooDeep()+"</script>")
	writeGoFile(t, root, "style.html", "<p id=\"x\"></p><style>"+tooDeep()+"</style>")
	writeGoFile(t, root, "good.ts", "export function good() {}\n")
	feed := &listFeed{full: true}
	store.SetChangeFeed(feed)
	update(t, orch)
	if !hasSymbol(t, store, "good") || !hasSymbol(t, store, "Alpha") {
		t.Error("the other files did not reach the graph")
	}
	if slices.Sort(feed.pending); !slices.Equal(feed.pending, deep) {
		t.Errorf("not read, by the pass: %v", feed.pending)
	}
	stamps, err := store.fileStampsUnlocked(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range deep {
		if _, ok := stamps[name]; ok {
			t.Errorf("the graph says it has read %s", name)
		}
	}
}

func TestUpdateGraph_AFileThatGrewTooDeepKeepsItsSymbols(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	root, store, orch := newIndexedTree(t)
	writeGoFile(t, root, "x.ts", "export function before() {}\n")
	update(t, orch)
	writeGoFile(t, root, "x.ts", tooDeep())
	update(t, orch)
	if !hasSymbol(t, store, "before") {
		t.Error("what the graph had of the file is gone")
	}
	writeGoFile(t, root, "x.ts", "export function after() {}\n")
	update(t, orch)
	if !hasSymbol(t, store, "after") || hasSymbol(t, store, "before") {
		t.Error("the file that can be parsed again was not")
	}
}

func TestValidateSyntax_SaysNothingOfATooDeepFile(t *testing.T) {
	if inOwnProcess(t) {
		return
	}
	for _, name := range []string{"x.ts", "x.js", "x.tsx"} {
		err := ValidateSyntax(name, []byte(tooDeep()))
		if _, wrong := protocol.AsError(err); wrong || !treeparse.Refused(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseSource_ARefusedFileIsNotTriedAgain(t *testing.T) {
	_, store, orch := newIndexedTree(t)
	ctx := context.Background()
	src := []byte(strings.Repeat("a+", 20_000) + "a\n")
	if _, err := orch.parseSource(ctx, "sum.js", src, nil); !treeparse.Refused(err) {
		t.Fatalf("got %v", err)
	}
	// What the store remembers is what answers, in another orchestrator too.
	mark := treeparse.ErrTooSlow
	store.refused.Range(func(k, _ any) bool { store.refused.Store(k, mark); return true })
	again := NewOrchestrator(store, filepath.Dir(orch.root))
	if _, err := again.parseSource(ctx, "other.js", src, nil); err != mark {
		t.Errorf("the same text again: %v", err)
	}
	if _, err := again.parseSource(ctx, "sum.js", []byte("function f() {}"), nil); err != nil {
		t.Errorf("a changed file: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := orch.parseSource(canceled, "ok.js", []byte("let a"), nil); err == nil {
		t.Error("a canceled parse gave a result")
	}
	if _, err := orch.parseSource(ctx, "ok.js", []byte("let a"), nil); err != nil {
		t.Errorf("a canceled parse was remembered: %v", err)
	}
}
