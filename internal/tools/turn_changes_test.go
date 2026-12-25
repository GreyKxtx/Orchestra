package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/memory"
	"github.com/orchestra/orchestra/internal/tools/fs"
	"github.com/orchestra/orchestra/internal/toolspec"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
)

// turnBench is one turn over a small project, and the calls a model makes in it.
type turnBench struct {
	t    *testing.T
	r    *Runner
	turn *Turn
	ctx  context.Context
	root string
}

func newTurnBench(t *testing.T, opts TurnOptions, disk map[string]string) *turnBench {
	t.Helper()
	r, root := newTurnRunner(t, RunnerOptions{BlockExecInDryRun: true, ShadowExec: true, DisableASTGate: true})
	for rel, text := range disk {
		writeUnder(t, root, map[string]string{rel: text})
	}
	turn := r.NewTurn(opts)
	t.Cleanup(turn.Close)
	return &turnBench{t: t, r: r, turn: turn, ctx: WithTurn(context.Background(), turn), root: root}
}

var (
	previews = TurnOptions{DryRun: true}
	applies  = TurnOptions{DryRun: true, Apply: true}
	atTheEnd = TurnOptions{DryRun: true, Apply: true, AtEnd: true}
	straight = TurnOptions{Apply: true}
)

// write is the write tool, and in a turn that applies the agent's commit of it.
func (b *turnBench) write(path, text string) {
	b.t.Helper()
	b.writeIn(b.ctx, path, text)
	if b.turn.Overlay().CommitsToDisk() {
		if _, err := b.r.CommitStagedPath(b.ctx, path, false); err != nil {
			b.t.Fatalf("commit %s: %v", path, err)
		}
	}
}

func (b *turnBench) writeIn(ctx context.Context, path, text string) {
	b.t.Helper()
	hash := b.r.overlayAt(ctx).CurrentHash(path)
	if _, err := b.r.FSWrite(ctx, FSWriteRequest{Path: path, Content: text, FileHash: hash}); err != nil {
		b.t.Fatalf("write %s: %v", path, err)
	}
}

func (b *turnBench) remove(path string) {
	b.t.Helper()
	if _, err := b.r.FSDelete(b.ctx, FSDeleteRequest{Path: path, Recursive: true}); err != nil {
		b.t.Fatalf("delete %s: %v", path, err)
	}
}

func (b *turnBench) move(from, to string) {
	b.t.Helper()
	if _, err := b.r.FSRename(b.ctx, FSRenameRequest{Path: from, NewPath: to}); err != nil {
		b.t.Fatalf("rename %s: %v", from, err)
	}
}

func (b *turnBench) next(apply bool) {
	b.turn.End()
	b.turn.Begin(apply, "s", memory.DefaultConfig(), nil)
}

func (b *turnBench) onDisk(path, text string) {
	b.t.Helper()
	writeUnder(b.t, b.root, map[string]string{path: text})
}

// want compares what the turn changed: "-" is no file, "?" a text not known.
func (b *turnBench) want(want ...string) {
	b.t.Helper()
	side := func(exists, known bool, text string) string {
		switch {
		case !exists:
			return "-"
		case !known:
			return "?"
		}
		return fmt.Sprintf("%q", text)
	}
	var got []string
	for _, f := range b.turn.Changes().Files {
		if !f.Known && f.Before+f.After != "" {
			b.t.Errorf("%s is not known, and has a text", f.Path)
		}
		got = append(got, f.Path+": "+side(f.Existed, f.Known, f.Before)+" > "+side(f.Exists, f.Known, f.After))
	}
	if !slices.Equal(got, want) {
		b.t.Errorf("the turn changed\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTurnChanges_ACarriedEditIsBefore(t *testing.T) {
	b := newTurnBench(t, previews, map[string]string{"a.txt": "disk\n"})
	b.write("a.txt", "first turn\n")
	b.want(`a.txt: "disk\n" > "first turn\n"`)
	b.next(false)
	b.want()
	b.write("a.txt", "second turn\n")
	b.want(`a.txt: "first turn\n" > "second turn\n"`)
	b.write("a.txt", "first turn\n")
	b.want()
}

func TestTurnChanges_ACarriedEditLeftAloneIsNotMine(t *testing.T) {
	b := newTurnBench(t, previews, map[string]string{"a.txt": "disk\n", "b.txt": "disk b\n"})
	b.write("a.txt", "waits\n")
	b.next(false)
	b.write("b.txt", "mine\n")
	// The person accepts the waiting edit while the turn runs: still theirs.
	var chosen []ops.AnyOp
	for _, op := range b.turn.PendingOps() {
		if op.Path == "a.txt" {
			chosen = append(chosen, op)
		}
	}
	if _, err := b.r.FSApplyStagedOps(b.ctx, FSApplyOpsRequest{Ops: chosen}); err != nil {
		t.Fatal(err)
	}
	b.turn.Overlay().SettleWritten("a.txt", fsutil.ComputeSHA256([]byte("waits\n")))
	b.want(`b.txt: "disk b\n" > "mine\n"`)
	// A chat that is opened again brings its waiting edits, and they are no
	// change of the turn's.
	b.turn.RestorePending(chosen)
	b.want()
}

func TestTurnChanges_SurvivesTheCommit(t *testing.T) {
	b := newTurnBench(t, applies, map[string]string{"a.txt": "disk\r\nlast\r\n"})
	for i := range 3 {
		b.write("a.txt", fmt.Sprintf("edit %d\nlast\n", i))
	}
	if b.turn.HasStagedChanges() {
		t.Fatal("the edits are not committed")
	}
	b.want(`a.txt: "disk\r\nlast\r\n" > "edit 2\r\nlast\r\n"`)
	// What somebody else writes there afterwards is not the turn's.
	b.onDisk("a.txt", "a person\n")
	b.want(`a.txt: "disk\r\nlast\r\n" > "edit 2\r\nlast\r\n"`)
}

func TestTurnChanges_DeleteRenameCreate(t *testing.T) {
	for name, opts := range map[string]TurnOptions{"applies": applies, "at the end": atTheEnd, "straight": straight} {
		t.Run(name, func(t *testing.T) {
			b := newTurnBench(t, opts, map[string]string{
				"gone.txt": "gone\n", "old.txt": "moved\n", "d/one.txt": "1\n", "d/two.txt": "2\n", "again.txt": "before\n",
				"empty.txt": "",
			})
			b.remove("gone.txt")
			b.remove("empty.txt")
			b.move("old.txt", "new.txt")
			b.move("d", "e")
			b.write("e/one.txt", "one\n")
			b.write("made.txt", "made\n")
			b.write("nothing.txt", "")
			b.remove("again.txt")
			b.write("again.txt", "after\n")
			// Come and gone: no change of the turn's.
			b.write("brief.txt", "x\n")
			b.remove("brief.txt")
			b.write("walks.txt", "w\n")
			b.move("walks.txt", "walked.txt")
			b.want(
				`again.txt: "before\n" > "after\n"`,
				`d/one.txt: "1\n" > -`,
				`d/two.txt: "2\n" > -`,
				`e/one.txt: - > "one\n"`,
				`e/two.txt: - > "2\n"`,
				`empty.txt: "" > -`,
				`gone.txt: "gone\n" > -`,
				`made.txt: - > "made\n"`,
				`new.txt: - > "moved\n"`,
				`nothing.txt: - > ""`,
				`old.txt: "moved\n" > -`,
				`walked.txt: - > "w\n"`,
			)
			if opts.AtEnd {
				before := b.turn.Changes()
				if _, _, err := b.r.ApplyStaged(b.ctx, false, false); err != nil {
					t.Fatal(err)
				}
				if after := b.turn.Changes(); !slices.Equal(before.Files, after.Files) {
					t.Errorf("writing it all changed what the turn did:\n%+v\n%+v", before, after)
				}
			}
		})
	}
}

// A delete and a rename take the edit that waited with them, and a preview that
// says it did neither changed nothing.
func TestTurnChanges_DeleteAndRenameOverAWaitingEdit(t *testing.T) {
	b := newTurnBench(t, previews, map[string]string{"a.txt": "disk\n", "b.txt": "disk b\n"})
	b.write("a.txt", "waits\n")
	b.write("b.txt", "waits b\n")
	b.next(false)
	b.remove("a.txt")
	b.move("b.txt", "c.txt")
	b.want()
	b.next(true)
	b.remove("a.txt")
	b.move("b.txt", "c.txt")
	b.want(`a.txt: "waits\n" > -`, `b.txt: "waits b\n" > -`, `c.txt: - > "waits b\n"`)
}

func TestTurnChanges_WrittenBackIsNoChange(t *testing.T) {
	for name, opts := range map[string]TurnOptions{"preview": previews, "applies": applies, "straight": straight} {
		t.Run(name, func(t *testing.T) {
			b := newTurnBench(t, opts, map[string]string{"a.txt": "disk\n"})
			b.write("a.txt", "other\n")
			b.write("a.txt", "disk\n")
			b.want()
			b.write("a.txt", "third\n")
			b.want(`a.txt: "disk\n" > "third\n"`)
			if !opts.DryRun || opts.Apply {
				b.remove("a.txt")
				b.write("a.txt", "disk\n")
				b.want()
			}
		})
	}
}

func TestTurnChanges_AChildsEditsComeWithItsCommit(t *testing.T) {
	b := newTurnBench(t, previews, map[string]string{"a.txt": "disk\n", "b.txt": "disk b\n"})
	b.write("b.txt", "waits\n")
	b.next(false)

	child := b.r.ForkLayer(b.ctx)
	ctx := WithLayer(b.ctx, child)
	grandchild := b.r.ForkLayer(ctx)
	b.writeIn(ctx, "a.txt", "child\n")
	b.writeIn(WithLayer(b.ctx, grandchild), "b.txt", "grandchild\n")
	b.want()
	if _, err := grandchild.Commit(); err != nil {
		t.Fatal(err)
	}
	b.want()
	if _, err := child.Commit(); err != nil {
		t.Fatal(err)
	}
	b.want(`a.txt: "disk\n" > "child\n"`, `b.txt: "waits\n" > "grandchild\n"`)

	// One that is dropped leaves nothing, and so does one that lost a file to
	// a task that committed first.
	dropped, first, second := b.r.ForkLayer(b.ctx), b.r.ForkLayer(b.ctx), b.r.ForkLayer(b.ctx)
	b.writeIn(WithLayer(b.ctx, dropped), "a.txt", "dropped\n")
	b.r.DropLayer(b.ctx, dropped)
	b.writeIn(WithLayer(b.ctx, first), "a.txt", "first\n")
	b.writeIn(WithLayer(b.ctx, second), "a.txt", "second\n")
	b.writeIn(WithLayer(b.ctx, second), "c.txt", "second\n")
	if _, err := first.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Commit(); err == nil {
		t.Fatal("two tasks changed one file, and both committed")
	}
	b.want(`a.txt: "disk\n" > "first\n"`, `b.txt: "waits\n" > "grandchild\n"`)

	// A child's delete of what the turn has only staged comes with the commit.
	last := b.r.ForkLayer(b.ctx)
	if _, err := b.r.FSDelete(WithLayer(b.ctx, last), FSDeleteRequest{Path: "a.txt"}); err != nil {
		t.Fatal(err)
	}
	b.write("new.txt", "n\n")
	if _, err := b.r.FSDelete(WithLayer(b.ctx, last), FSDeleteRequest{Path: "new.txt"}); err != nil {
		t.Fatal(err)
	}
	b.want(`a.txt: "disk\n" > "first\n"`, `b.txt: "waits\n" > "grandchild\n"`, `new.txt: - > "n\n"`)
	if _, err := last.Commit(); err != nil {
		t.Fatal(err)
	}
	b.want(`a.txt: "disk\n" > "first\n"`, `b.txt: "waits\n" > "grandchild\n"`)
}

// In a turn that applies as it goes a child's delete and rename act on the disk
// there and then, and stay when its layer is dropped.
func TestTurnChanges_AChildsDeleteOnDiskStaysWhenItIsDropped(t *testing.T) {
	b := newTurnBench(t, applies, map[string]string{"a.txt": "disk\n", "b.txt": "disk b\n"})
	child := b.r.ForkLayer(b.ctx)
	ctx := WithLayer(b.ctx, child)
	b.writeIn(ctx, "a.txt", "child\n")
	b.writeIn(ctx, "b.txt", "child\n")
	if _, err := b.r.FSDelete(ctx, FSDeleteRequest{Path: "a.txt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.r.FSRename(ctx, FSRenameRequest{Path: "b.txt", NewPath: "c.txt"}); err != nil {
		t.Fatal(err)
	}
	b.r.DropLayer(b.ctx, child)
	b.want(`a.txt: "disk\n" > -`, `b.txt: "disk b\n" > -`, `c.txt: - > "disk b\n"`)
}

func TestTurnChanges_LargeFilesAreUnknown(t *testing.T) {
	large := strings.Repeat("0123456789abcde\n", 1<<16) + "end\n"
	b := newTurnBench(t, applies, map[string]string{"large.txt": large, "small.txt": "s\n", "image.bin": "\x89PNG\x00\x01"})
	b.write("large.txt", strings.Replace(large, "end\n", "END\n", 1))
	b.write("small.txt", large)
	b.remove("image.bin")
	b.want("image.bin: ? > -", "large.txt: ? > ?", "small.txt: ? > ?")
	b.write("small.txt", "less\n")
	b.want("image.bin: ? > -", "large.txt: ? > ?", `small.txt: "s\n" > "less\n"`)
}

func TestTurnChanges_ResumeSaysSo(t *testing.T) {
	disk := map[string]string{
		"same.txt": "same\n", "moved.txt": "moved\n", "waited.txt": "waited\n", "carried.txt": "carried\n", "accepted.txt": "accepted\n",
	}
	hash := func(s string) string { return fsutil.ComputeSHA256([]byte(s)) }
	staged := []fs.StagedSnapshot{
		{Path: "same.txt", Content: "turn\n", DiskHash: hash("same\n")},
		{Path: "moved.txt", Content: "turn\n", DiskHash: hash("moved\n")},
		{Path: "waited.txt", Content: "turn\n", DiskHash: hash("waited\n"), Waited: true},
		{Path: "carried.txt", Content: "waits\n", DiskHash: hash("carried\n"), Carried: true, Waited: true},
		{Path: "new.txt", Content: "turn\n", IsNew: true},
		{Path: "taken.txt", Content: "turn\n", IsNew: true},
	}
	want := []string{"moved.txt: ? > ?", `new.txt: - > "turn\n"`, `same.txt: "same\n" > "turn\n"`, "taken.txt: - > ?", "waited.txt: ? > ?"}

	t.Run("a run", func(t *testing.T) {
		b := newTurnBench(t, previews, disk)
		b.onDisk("moved.txt", "a person\n")
		b.onDisk("taken.txt", "a person\n")
		b.turn.RestoreStaged(staged)
		b.turn.MarkResumed()
		b.want(want...)
		if !b.turn.Changes().Resumed {
			t.Error("the turn does not say it was resumed")
		}
		b.write("moved.txt", "more\n")
		b.write("same.txt", "more\n")
		b.want("moved.txt: ? > ?", `new.txt: - > "turn\n"`, `same.txt: "same\n" > "more\n"`, "taken.txt: - > ?", "waited.txt: ? > ?")
	})
	t.Run("a session", func(t *testing.T) {
		b := newTurnBench(t, previews, disk)
		var pending []ops.AnyOp
		for _, f := range staged {
			wa := &ops.WriteAtomicOp{Op: ops.OpFileWriteAtomic, Path: f.Path, Content: f.Content,
				Conditions: ops.WriteAtomicConditions{MustNotExist: f.IsNew, FileHash: f.DiskHash}}
			pending = append(pending, ops.AnyOp{Op: wa.Op, Path: wa.Path, WriteAtomic: wa})
		}
		b.onDisk("moved.txt", "a person\n")
		b.onDisk("taken.txt", "a person\n")
		b.onDisk("accepted.txt", "turn\n")
		b.turn.RestorePending(pending)
		b.next(false)
		b.turn.MarkResumed()
		b.turn.Overlay().OwnStaged(append(slices.Clone(staged),
			// The person accepted it between the crash and the resume.
			fs.StagedSnapshot{Path: "accepted.txt", Content: "turn\n", DiskHash: hash("accepted\n")}))
		b.want(append([]string{"accepted.txt: ? > ?"}, want...)...)
		b.next(false)
		if got := b.turn.Changes(); got.Resumed || len(got.Files) != 0 {
			t.Errorf("the next turn is the resumed one still: %+v", got)
		}
	})
}

// What the interrupted turn had written is not told apart from what was there
// before it: nobody noted that. Only a file its checkpoint has an edit of, or
// one that waited, says what it was.
func TestTurnChanges_AResumedTurnKnowsNoFormerText(t *testing.T) {
	b := newTurnBench(t, applies, map[string]string{"a.txt": "disk\n", "b.txt": "disk b\n", "c.txt": "disk c\n", "d.txt": "disk d\n", "e.txt": "disk e\n"})
	b.write("a.txt", "dead turn\n")
	b.write("b.txt", "dead turn\n")
	b.writeIn(b.ctx, "b.txt", "dead turn again\n")
	b.writeIn(b.ctx, "c.txt", "dead turn\n")
	left := b.turn.StagedSnapshot()
	b.turn.Close()

	b.turn = b.r.NewTurn(applies)
	t.Cleanup(b.turn.Close)
	b.ctx = WithTurn(context.Background(), b.turn)
	b.turn.RestoreStaged(append(left, fs.StagedSnapshot{Path: "e.txt", Content: "waits\n", DiskHash: fsutil.ComputeSHA256([]byte("disk e\n")), Carried: true}))
	b.turn.MarkResumed()
	b.want("b.txt: ? > ?", `c.txt: "disk c\n" > "dead turn\n"`)
	// A second death: the next checkpoint still says so.
	for _, f := range b.turn.StagedSnapshot() {
		if f.Rewritten != (f.Path == "b.txt") {
			t.Errorf("%s: Rewritten = %v", f.Path, f.Rewritten)
		}
	}
	b.write("a.txt", "resumed\n")
	b.write("new.txt", "resumed\n")
	b.write("e.txt", "resumed\n")
	if _, err := b.r.FSDelete(b.ctx, FSDeleteRequest{Path: "nothing.txt"}); err == nil {
		t.Fatal("deleted what is not there")
	}
	b.remove("d.txt")
	b.want("a.txt: ? > ?", "b.txt: ? > ?", `c.txt: "disk c\n" > "dead turn\n"`, "d.txt: ? > -", `e.txt: "waits\n" > "resumed\n"`, "new.txt: - > ?")
	b.next(true)
	b.write("a.txt", "next\n")
	b.want(`a.txt: "resumed\n" > "next\n"`)
}

// Two chats work on one file at once: neither says the other's lines are its own.
func TestTurnChanges_TwoChatsInOneFile(t *testing.T) {
	b := newTurnBench(t, applies, map[string]string{"a.txt": "one\ntwo\n"})
	turn := b.r.NewTurn(applies)
	t.Cleanup(turn.Close)
	other := &turnBench{t: t, r: b.r, turn: turn, ctx: WithTurn(context.Background(), turn), root: b.root}
	b.write("a.txt", "ONE\ntwo\n")
	other.write("a.txt", "ONE\ntwo\nother\n")
	b.write("a.txt", "ONE\nTWO\nother\n")
	b.want("a.txt: ? > ?")
	other.want(`a.txt: "ONE\ntwo\n" > "ONE\ntwo\nother\n"`)
}

// A command left running writes when it likes, in every turn it lives in.
func TestTurnChanges_ACommandStillRunning(t *testing.T) {
	b := newTurnBench(t, applies, map[string]string{"a.txt": "disk\n"})
	onDisk := func() bool { return b.turn.Changes().CommandsOnDisk }
	start := func(ctx context.Context) string {
		t.Helper()
		got, err := b.r.ExecBashBackground(ctx, helperCommand(t, "wait", ""))
		if err != nil {
			t.Fatal(err)
		}
		return got.BgID
	}
	stop := func(id string) {
		t.Helper()
		if _, err := b.r.ExecBashKill(b.ctx, ExecBashKillRequest{BgID: id}); err != nil {
			t.Fatal(err)
		}
	}
	id := start(b.ctx)
	b.next(true)
	if !onDisk() {
		t.Error("a command of the last turn is still running, and this one does not say so")
	}
	stop(id)
	if !onDisk() {
		t.Error("it ended during the turn: it ran in it all the same")
	}
	b.next(true)
	if onDisk() {
		t.Error("nothing runs any more")
	}
	// Another chat's, that began and ended while this turn went on.
	turn := b.r.NewTurn(applies)
	t.Cleanup(turn.Close)
	stop(start(WithTurn(context.Background(), turn)))
	if !onDisk() {
		t.Error("another chat's command ran on the disk during the turn")
	}
	b.turn.End()
	if onDisk() {
		t.Error("the turn is over")
	}

	// One in the shadow writes nothing here.
	b = newTurnBench(t, previews, nil)
	id = start(b.ctx)
	b.next(false)
	if onDisk() {
		t.Error("a command in the shadow is said to run on the disk")
	}
	stop(id)
}

// The person throws an edit away while the turn runs: it is nowhere, so it is no
// change. What the turn had written to the disk before stays its own.
func TestTurnChanges_ADiscardedEditIsNone(t *testing.T) {
	b := newTurnBench(t, previews, map[string]string{"a.txt": "disk\n"})
	b.write("a.txt", "turn\n")
	b.turn.DropStaged([]string{"a.txt"})
	b.want()
	b.write("a.txt", "again\n")
	b.want(`a.txt: "disk\n" > "again\n"`)

	b = newTurnBench(t, applies, map[string]string{"a.txt": "disk\n"})
	b.write("a.txt", "written\n")
	b.writeIn(b.ctx, "a.txt", "not yet\n")
	b.turn.DropStaged([]string{"a.txt"})
	b.want(`a.txt: "disk\n" > "written\n"`)
}

// The person throws away an edit whose file the turn had renamed: the disk has
// the renamed file with the text below the edit, and that is what the turn left.
func TestTurnChanges_ADiscardedEditOfARenamedFile(t *testing.T) {
	b := newTurnBench(t, previews, map[string]string{"b.txt": "disk b\n"})
	b.write("b.txt", "waits\n")
	b.next(true)
	b.move("b.txt", "c.txt")
	b.want(`b.txt: "waits\n" > -`, `c.txt: - > "waits\n"`)
	b.turn.DropStaged([]string{"c.txt"})
	b.want(`b.txt: "waits\n" > -`, `c.txt: - > "disk b\n"`)
}

// What a hook makes of the file the tool has just written is the turn's own;
// what it does to another file is not, nor what somebody wrote before it.
func TestTurnChanges_AHookOverTheWrittenFile(t *testing.T) {
	disk := map[string]string{"a.txt": "disk\n", "b.txt": "b\n"}
	hook := func(b *turnBench, path string, does func()) {
		ran := b.r.HookOver(b.ctx, path)
		does()
		ran()
	}
	for name, opts := range map[string]TurnOptions{"applies": applies, "straight": straight} {
		t.Run(name, func(t *testing.T) {
			b := newTurnBench(t, opts, disk)
			b.write("a.txt", "turn\n")
			hook(b, "a.txt", func() { b.onDisk("a.txt", "formatted\n") })
			b.want(`a.txt: "disk\n" > "formatted\n"`)
			b.write("a.txt", "again\n")
			hook(b, "a.txt", func() { b.onDisk("a.txt", "formatted again\n") })
			b.want(`a.txt: "disk\n" > "formatted again\n"`)

			// Another file of the turn.
			b.write("b.txt", "turn b\n")
			hook(b, "b.txt", func() { b.onDisk("a.txt", "by the way\n") })
			b.write("a.txt", "last\n")
			b.want("a.txt: ? > ?", `b.txt: "b\n" > "turn b\n"`)

			// Somebody was there before the hook.
			b = newTurnBench(t, opts, disk)
			b.write("a.txt", "turn\n")
			b.onDisk("a.txt", "a person\n")
			hook(b, "a.txt", func() { b.onDisk("a.txt", "a person, formatted\n") })
			b.write("a.txt", "again\n")
			b.want("a.txt: ? > ?")
		})
	}

	// An edit is staged over the version the hook changes: it stays what the turn
	// left, and what lies below it is the hook's version once it is discarded.
	b := newTurnBench(t, applies, disk)
	b.write("a.txt", "turn\n")
	b.writeIn(b.ctx, "a.txt", "waits\n")
	hook(b, "a.txt", func() { b.onDisk("a.txt", "formatted\n") })
	b.want(`a.txt: "disk\n" > "waits\n"`)
	b.turn.DropStaged([]string{"a.txt"})
	b.want(`a.txt: "disk\n" > "formatted\n"`)
}

// A hook can also delete the file or put the former text back, and two calls can
// have their hooks over one file at once: the first to end is the turn's, the
// other's work cannot be told from somebody else's.
func TestTurnChanges_WhatAHookCanDoToTheFile(t *testing.T) {
	disk := map[string]string{"a.txt": "disk\n"}
	b := newTurnBench(t, applies, disk)
	b.write("a.txt", "turn\n")
	ran := b.r.HookOver(b.ctx, "a.txt")
	if err := os.Remove(filepath.Join(b.root, "a.txt")); err != nil {
		t.Fatal(err)
	}
	ran()
	b.want(`a.txt: "disk\n" > -`)
	b.write("a.txt", "again\n")
	b.want(`a.txt: "disk\n" > "again\n"`)

	ran = b.r.HookOver(b.ctx, "a.txt")
	b.onDisk("a.txt", "disk\n")
	ran()
	b.want()

	b.write("a.txt", "turn\n")
	first, second := b.r.HookOver(b.ctx, "a.txt"), b.r.HookOver(b.ctx, "a.txt")
	b.onDisk("a.txt", "one\n")
	first()
	b.want(`a.txt: "disk\n" > "one\n"`)
	b.onDisk("a.txt", "two\n")
	second()
	b.want(`a.txt: "disk\n" > "one\n"`)
	b.write("a.txt", "last\n")
	b.want("a.txt: ? > ?")
}

// A task's edit owes its post_tool hook until it is on the disk. The debt goes
// with the edit: up when the layer commits, along when the file moves, away when
// the edit is dropped. Where nothing will be written the hook is due at once.
func TestOwedHooks_GoWithTheEdit(t *testing.T) {
	owed := func(b *turnBench) string {
		var out []string
		for _, h := range b.r.TakeOwedHooks(b.ctx) {
			out = append(out, h.Tool+":"+h.Path)
		}
		return strings.Join(out, " ")
	}
	for name, tc := range map[string]struct {
		turn TurnOptions
		want string
	}{"applies": {applies, "edit:b.txt write:d/c.txt"}, "at its end": {atTheEnd, "edit:b.txt write:d/c.txt"}, "preview": {previews, ""}} {
		t.Run(name, func(t *testing.T) {
			b := newTurnBench(t, tc.turn, map[string]string{"a.txt": "a\n", "b.txt": "b\n"})
			outer := b.r.ForkLayer(b.ctx)
			outerCtx := WithLayer(b.ctx, outer)
			inner := b.r.ForkLayer(outerCtx)
			innerCtx := WithLayer(outerCtx, inner)
			stage := func(ctx context.Context, tool, path string) {
				b.writeIn(ctx, path, tool+" "+path+"\n")
				if got := b.r.OweHook(ctx, path, tool); got != (tc.want != "") {
					t.Errorf("OweHook = %v", got)
				}
			}
			stage(innerCtx, "write", "b.txt")
			stage(innerCtx, "edit", "b.txt")
			stage(innerCtx, "write", "c.txt")
			stage(innerCtx, "write", "gone.txt")
			if _, err := b.r.FSRename(innerCtx, FSRenameRequest{Path: "c.txt", NewPath: "d/c.txt"}); err != nil {
				t.Fatal(err)
			}
			if _, err := b.r.FSDelete(innerCtx, FSDeleteRequest{Path: "gone.txt"}); err != nil {
				t.Fatal(err)
			}
			for _, layer := range []*fs.Overlay{inner, outer} {
				if _, err := layer.Commit(); err != nil {
					t.Fatal(err)
				}
			}
			dropped := b.r.ForkLayer(b.ctx)
			stage(WithLayer(b.ctx, dropped), "write", "a.txt")
			dropped.Discard()

			// A core that takes the turn up from its checkpoint owes them too.
			again := b.r.NewTurn(tc.turn)
			defer again.Close()
			again.RestoreStaged(b.turn.StagedSnapshot())
			resumed := *b
			resumed.ctx = WithTurn(context.Background(), again)
			if got := owed(&resumed); got != tc.want {
				t.Errorf("after a resume owed %q, want %q", got, tc.want)
			}
			if got := owed(b); got != tc.want {
				t.Errorf("owed %q, want %q", got, tc.want)
			}
			if got := owed(b); got != "" {
				t.Errorf("owed again: %q", got)
			}
		})
	}
}

// What a preview's command wrote in the shadow is the turn's edit, against the
// version the command found. What stays in the shadow is none.
func TestTurnChanges_ACommandsEditsFromTheShadow(t *testing.T) {
	b := newTurnBench(t, previews, map[string]string{"a.txt": "disk\n"})
	if _, err := b.r.ExecRun(b.ctx, helperCommand(t, "write-file", "a.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.r.ExecRun(b.ctx, helperCommand(t, "write-file", "new.txt")); err != nil {
		t.Fatal(err)
	}
	b.want(`a.txt: "disk\n" > "from command\n"`, `new.txt: - > "from command\n"`)
	if b.turn.Changes().CommandsOnDisk {
		t.Error("a command in the shadow is said to have run on the disk")
	}

	b = newTurnBench(t, previews, map[string]string{"a.txt": "disk\n"})
	sh, err := b.r.shadowReady(b.ctx, b.turn, "x")
	if err != nil {
		t.Fatal(err)
	}
	writeUnder(t, sh.Root(), map[string]string{
		"a.txt": "from the command\n", "big.bin": "\x00", "large.txt": strings.Repeat("x", 1<<20+1),
	})
	b.onDisk("a.txt", "a person, meanwhile\n")
	sh.collect(b.ctx, b.turn.Overlay(), b.r.fsTools)
	b.want("a.txt: ? > ?")
}

// The file behind a link is not read, and a folder taken away through its link
// is still there.
func TestTurnChanges_Links(t *testing.T) {
	b := newTurnBench(t, applies, map[string]string{"real/a.txt": "disk\n"})
	link := filepath.Join(b.root, "link")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, filepath.Join(b.root, "real")).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(filepath.Join(b.root, "real"), link); err != nil {
		t.Fatal(err)
	}
	b.write("link/a.txt", "through\n")
	b.want(`real/a.txt: "disk\n" > "through\n"`)
	if _, err := b.r.FSDelete(b.ctx, FSDeleteRequest{Path: "link"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(b.root, "real", "a.txt")); err != nil {
		t.Fatal(err)
	}
	b.want("link: ? > -", `real/a.txt: "disk\n" > "through\n"`)
}

func TestTurnChanges_NothingIsKeptAfterTheTurn(t *testing.T) {
	b := newTurnBench(t, previews, map[string]string{"a.txt": "disk\n"})
	b.write("a.txt", "turn\n")
	b.turn.MarkResumed()
	b.turn.End()
	if got := b.turn.Changes(); len(got.Files) != 0 || got.Resumed || got.CommandsOnDisk {
		t.Errorf("after its end the turn still holds %+v", got)
	}
	if len(b.turn.PendingOps()) != 1 {
		t.Error("the edit does not wait any more")
	}
}

type fakeMCP struct{}

func (fakeMCP) Call(context.Context, string, json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func (fakeMCP) ReadOnly(name string) bool { return strings.HasSuffix(name, ":look") }

func TestTurnChanges_ServersThatMayChangeFiles(t *testing.T) {
	for _, tc := range []struct {
		caller MCPCaller
		tool   string
		want   bool
	}{
		{fakeMCP{}, "mcp:s:look", false},
		{fakeMCP{}, "mcp:s:save", true},
		// A caller that cannot tell is taken for one that may.
		{struct{ MCPCaller }{fakeMCP{}}, "mcp:s:look", true},
	} {
		b := newTurnBench(t, previews, nil)
		b.r.SetMCPCaller(tc.caller)
		if _, err := b.r.Call(b.ctx, tc.tool, json.RawMessage(`{}`)); err != nil {
			t.Fatal(err)
		}
		if got := b.turn.Changes().CommandsOnDisk; got != tc.want {
			t.Errorf("%s: CommandsOnDisk = %v, want %v", tc.tool, got, tc.want)
		}
	}
}

// writingTool says how what a tool does to files reaches Turn.Changes. Exactly
// one of its fields is set.
type writingTool struct {
	// files calls the tool, which changes a.go, and the turn says so.
	files func(b *turnBench) error
	// disk calls the tool, which may change any file of the workspace: the turn
	// says CommandsOnDisk.
	disk func(b *turnBench) error
	// none is why there is no file of the project to tell of.
	none string
}

const turnSource = "package a\n\nfunc Old() {}\n"

func callTool(name string, args map[string]any) func(b *turnBench) error {
	return func(b *turnBench) error {
		raw, err := json.Marshal(args)
		if err != nil {
			return err
		}
		_, err = b.r.Call(b.ctx, name, raw)
		return err
	}
}

// Every tool that does not only read says here how its changes are told. A tool
// added later fails until somebody has said it for that one too.
func TestTurnChanges_EveryWritingToolIsCovered(t *testing.T) {
	hash := fsutil.ComputeSHA256([]byte(turnSource))
	const (
		ownRecords = "writes Orchestra's own records and notes, under .orchestra or in the user's home"
		talks      = "changes no file: it talks to the person or to another agent"
		children   = "its agents write into layers, which reach the turn by Overlay.Commit (AChildsEditsComeWithItsCommit)"
		started    = "looks at or ends a command, told when that was started"
		browser    = "the browser keeps its own files under .orchestra/browser"
		checkouts  = "makes and removes checkouts under .orchestra/worktrees"
	)
	covered := map[string]writingTool{
		"write":      {files: callTool("write", map[string]any{"path": "a.go", "content": "package a\n", "file_hash": hash})},
		"edit":       {files: callTool("edit", map[string]any{"path": "a.go", "search": "Old", "replace": "New"})},
		"ast_rename": {files: callTool("ast_rename", map[string]any{"path": "a.go", "old_name": "Old", "new_name": "New"})},
		"fs.delete":  {files: callTool("fs.delete", map[string]any{"path": "a.go"})},
		"fs.rename":  {files: callTool("fs.rename", map[string]any{"path": "a.go", "new_path": "b.go"})},
		"fs.apply_ops": {files: callTool("fs.apply_ops", map[string]any{"ops": []any{map[string]any{
			"op": ops.OpFileWriteAtomic, "path": "a.go", "content": "package a\n", "conditions": map[string]any{"file_hash": hash},
		}}})},

		"bash":         {disk: callTool("bash", map[string]any{"command": "git", "args": []string{"--version"}})},
		"git.checkout": {disk: callTool("git.checkout", map[string]any{"new_branch": "other"})},
		"git.commit":   {disk: callTool("git.commit", map[string]any{"message": "m", "add": []string{"a.go"}})},
		// Nowhere to push to; the hooks before a push run all the same.
		"git.push": {disk: func(b *turnBench) error { _ = callTool("git.push", map[string]any{})(b); return nil }},

		"bash.output":         {none: started},
		"bash.kill":           {none: started},
		"git.branch":          {none: "makes and removes names of commits, no file"},
		"git.worktree.add":    {none: checkouts},
		"git.worktree.remove": {none: checkouts},
		"git.worktree.prune":  {none: checkouts},
		"gh.pr.create":        {none: "publishes a branch that is pushed already"},
		"lsp.rename":          {none: "proposes edits, which write or edit makes"},
		"project_check":       {none: ownRecords},

		"todowrite":            {none: ownRecords},
		"todoread":             {none: ownRecords},
		"memory_write":         {none: ownRecords},
		"memory_read":          {none: ownRecords},
		"memory_search":        {none: ownRecords},
		"lesson_promote":       {none: ownRecords},
		"playbook_promote":     {none: ownRecords},
		"update_working_state": {none: ownRecords},
		"contract_freeze":      {none: ownRecords + "; the linter it may start tells the turn itself (spectralLint in internal/agent)"},

		"question":    {none: talks},
		"plan_exit":   {none: talks},
		"mode_switch": {none: talks},
		"task_cancel": {none: talks},
		"task_result": {none: talks},

		"task":         {none: children},
		"task_spawn":   {none: children},
		"task_wait":    {none: children},
		"skill_invoke": {none: children},
		"send_message": {none: children},
		"agent_post":   {none: talks},
		"task_board":   {none: talks},

		"browser.navigate": {none: browser},
		"browser.click":    {none: browser},
		"browser.type":     {none: browser},
		"browser.fill":     {none: browser},
		"browser.select":   {none: browser},
		"browser.eval":     {none: browser},
		"browser.wait":     {none: browser},
		"browser.close":    {none: browser},
	}

	real := map[string]bool{}
	for _, s := range toolspec.All() {
		if !s.Parallel {
			real[s.Name] = true
		}
	}
	for name := range toolDispatchTable {
		if s, ok := toolspec.Lookup(name); !ok || !s.Parallel {
			real[name] = true
		}
	}
	for name := range real {
		if _, ok := covered[name]; !ok {
			t.Errorf("%s may change files, and nobody said how Turn.Changes learns of it", name)
		}
	}
	for name, how := range covered {
		if !real[name] {
			t.Errorf("%s is no tool that changes anything any more", name)
		}
		ways := 0
		for _, set := range []bool{how.files != nil, how.disk != nil, how.none != ""} {
			if set {
				ways++
			}
		}
		if ways != 1 {
			t.Errorf("%s is covered in %d ways, want one", name, ways)
		}
		if how.none != "" {
			continue
		}
		for turnName, opts := range map[string]TurnOptions{"applies": applies, "straight": straight} {
			t.Run(name+"/"+turnName, func(t *testing.T) {
				b := newTurnBench(t, opts, map[string]string{"a.go": turnSource})
				if how.disk != nil {
					gitInit(t, b.root)
					b.onDisk("a.go", turnSource+"\n// more\n")
				}
				if got := b.turn.Changes(); len(got.Files) != 0 || got.CommandsOnDisk {
					t.Fatalf("before the call: %+v", got)
				}
				call := how.files
				if call == nil {
					call = how.disk
				}
				if err := call(b); err != nil {
					t.Fatal(err)
				}
				got := b.turn.Changes()
				if got.CommandsOnDisk != (how.disk != nil) {
					t.Errorf("CommandsOnDisk = %v", got.CommandsOnDisk)
				}
				if how.files != nil && (len(got.Files) == 0 || got.Files[0].Path != "a.go" || got.Files[0].Before != turnSource || !got.Files[0].Known) {
					t.Errorf("the turn says it changed %+v", got.Files)
				}
			})
		}
	}
}

func gitInit(t *testing.T, root string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	for _, args := range [][]string{
		{"init", "-q"}, {"config", "user.email", "t@example.com"}, {"config", "user.name", "t"},
		{"add", "a.go"}, {"commit", "-q", "-m", "first"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}
