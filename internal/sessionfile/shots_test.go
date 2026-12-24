package sessionfile

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/attachments"
)

func newShot(t *testing.T, root string) string {
	t.Helper()
	rel, _, err := attachments.SaveShot(root, []byte("\x89PNG\r\n\x1a\nx"))
	if err != nil {
		t.Fatal(err)
	}
	return rel
}

// chatNaming saves a chat whose rows name paths, as a tool block and as a
// segment of the answer.
func chatNaming(t *testing.T, root, id string, paths ...string) {
	t.Helper()
	snap := &Snapshot{Version: Version, ID: id}
	for _, p := range paths {
		block := UIToolBlock{Name: "browser.screenshot", Status: "done",
			Attachments: []UIToolAttachment{{Path: p, MIME: "image/png"}}}
		snap.UIMessages = append(snap.UIMessages,
			UIMessage{Role: "assistant", ToolBlocks: []UIToolBlock{block}},
			UIMessage{Role: "assistant", Segments: []UISegment{{Kind: "tools", Tools: []UIToolBlock{block}}}})
	}
	if err := Save(root, snap); err != nil {
		t.Fatal(err)
	}
}

// logNaming writes a log file of the chat (suffix "" or ".1") with a call
// that left paths, as the core records a subagent's.
func logNaming(t *testing.T, root, id, suffix string, paths ...string) {
	t.Helper()
	var lines strings.Builder
	lines.WriteString(`{"seq":1,"type":"turn_start","data":{"text":"` + strings.Repeat("x", 100_000) + `"}}` + "\n")
	for _, p := range paths {
		b, err := json.Marshal(map[string]any{"seq": 2, "type": "agent/event", "data": map[string]any{
			"type": "tool_call_completed", "scope": "child",
			"attachments": []map[string]string{{"path": p, "mime": "image/png"}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		lines.Write(append(b, '\n'))
	}
	if err := os.MkdirAll(sessionsDir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessionsDir(root), id+".events.jsonl"+suffix), []byte(lines.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func there(t *testing.T, root, rel string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

func del(t *testing.T, root, id string) {
	t.Helper()
	if err := Delete(root, id); err != nil {
		t.Fatal(err)
	}
}

func TestDelete_RemovesTheShotsOfTheChat(t *testing.T) {
	root := t.TempDir()
	rows, logged, rotated, other := newShot(t, root), newShot(t, root), newShot(t, root), newShot(t, root)
	chatNaming(t, root, "a", rows)
	logNaming(t, root, "a", "", logged)
	logNaming(t, root, "a", ".1", rotated)
	chatNaming(t, root, "b", other)
	del(t, root, "a")
	for name, rel := range map[string]string{"in the rows": rows, "in the log": logged, "in the older log": rotated} {
		if there(t, root, rel) {
			t.Errorf("the shot %s is left", name)
		}
	}
	if !there(t, root, other) {
		t.Error("another chat's shot is gone")
	}
}

func TestPrune_RemovesTheShotsOfWhatItRemoves(t *testing.T) {
	root := t.TempDir()
	shot := newShot(t, root)
	chatNaming(t, root, "a", shot)
	if removed, err := Prune(root, 0, 0, nil); err != nil || len(removed) != 1 {
		t.Fatalf("removed %v: %v", removed, err)
	}
	if there(t, root, shot) {
		t.Error("the shot is left")
	}
}

// A fork has the rows and not the log: the shot lasts while either has it.
func TestDelete_KeepsAShotAForkNames(t *testing.T) {
	for _, order := range [][2]string{{"parent", "fork"}, {"fork", "parent"}} {
		root := t.TempDir()
		shot := newShot(t, root)
		chatNaming(t, root, "parent", shot)
		logNaming(t, root, "parent", "", shot)
		chatNaming(t, root, "fork", shot)
		del(t, root, order[0])
		if !there(t, root, shot) {
			t.Fatalf("%s deleted: the shot %s still names is gone", order[0], order[1])
		}
		del(t, root, order[1])
		if there(t, root, shot) {
			t.Errorf("both deleted (%s last): the shot is left", order[1])
		}
	}
}

// The chat that made a shot may no longer show it and still has it in its log.
func TestDelete_KeepsAShotAnotherChatsLogNames(t *testing.T) {
	root := t.TempDir()
	shot := newShot(t, root)
	chatNaming(t, root, "parent")
	logNaming(t, root, "parent", ".1", shot)
	chatNaming(t, root, "fork", shot)
	del(t, root, "fork")
	if !there(t, root, shot) {
		t.Error("the shot the parent's log names is gone")
	}
}

func TestDelete_KeepsTheShotWhenAnotherChatCannotBeRead(t *testing.T) {
	for name, spoil := range map[string]func(t *testing.T, root string){
		"not a chat": func(t *testing.T, root string) {
			if err := os.WriteFile(snapshotPath(root, "b"), []byte(`{"ui_messages":[`), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"not a file": func(t *testing.T, root string) {
			if err := os.MkdirAll(snapshotPath(root, "b"), 0o700); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			shot := newShot(t, root)
			chatNaming(t, root, "a", shot)
			spoil(t, root)
			del(t, root, "a")
			if !there(t, root, shot) {
				t.Error("the shot is gone")
			}
		})
	}
}

func link(t *testing.T, target, at string) {
	t.Helper()
	err := os.Symlink(target, at)
	if err == nil {
		return
	}
	info, serr := os.Stat(target)
	if runtime.GOOS != "windows" || serr != nil || !info.IsDir() {
		t.Skipf("no link here: %v", err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", at, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v\n%s", err, out)
	}
}

func put(t *testing.T, file string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A name read from a session file is data: only a shot the core made, in the
// project's own attachments folder, is removed.
func TestDelete_RemovesNothingElse(t *testing.T) {
	const shotName = "shot-1-0123abcd.png"
	root := t.TempDir()
	outside := t.TempDir()
	put(t, filepath.Join(outside, shotName))
	kept := []string{
		attachments.Dir + "/photo.png",
		attachments.Dir + "/shot-mine.png",
		attachments.Dir + "/sub/" + shotName,
		"src/" + shotName,
	}
	for _, rel := range kept {
		put(t, filepath.Join(root, filepath.FromSlash(rel)))
	}
	names := append([]string{
		attachments.Dir + "/../../src/" + shotName,
		filepath.Join(outside, shotName),
		"../" + shotName,
	}, kept...)
	chatNaming(t, root, "a", names...)
	del(t, root, "a")
	for _, rel := range kept {
		if !there(t, root, rel) {
			t.Errorf("%s is gone", rel)
		}
	}
	if !there(t, outside, shotName) {
		t.Error("a file outside the project is gone")
	}
}

func TestDelete_FollowsNoLink(t *testing.T) {
	const shotName = "shot-1-0123abcd.png"
	rel := attachments.Dir + "/" + shotName
	for name, tc := range map[string]struct{ target, at string }{
		"the file":        {"elsewhere/" + shotName, rel},
		"the folder":      {"elsewhere", attachments.Dir},
		"the folder's up": {"elsewhere", ".orchestra/attachments"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			put(t, filepath.Join(root, "elsewhere", shotName))
			if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(filepath.Dir(tc.at))), 0o700); err != nil {
				t.Fatal(err)
			}
			link(t, filepath.Join(root, filepath.FromSlash(tc.target)), filepath.Join(root, filepath.FromSlash(tc.at)))
			chatNaming(t, root, "a", rel)
			del(t, root, "a")
			if !there(t, root, "elsewhere/"+shotName) || !there(t, root, rel) {
				t.Error("removed through a link")
			}
		})
	}
}

// The sweep asks which of its old shots a stored chat still names.
func TestShotsStillNamed(t *testing.T) {
	root := t.TempDir()
	rows, logged, loose := newShot(t, root), newShot(t, root), newShot(t, root)
	chatNaming(t, root, "a", rows)
	logNaming(t, root, "a", "", logged)
	// A log last written before a shot was taken cannot name it.
	stale := newShot(t, root)
	logNaming(t, root, "b", "", stale)
	past := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(sessionsDir(root), "b.events.jsonl"), past, past); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, rel := range []string{rows, logged, loose, stale} {
		names = append(names, filepath.Base(rel))
	}
	got := ShotsStillNamed(root, names)
	want := []bool{true, true, false, false}
	for i, name := range names {
		if got[name] != want[i] {
			t.Errorf("%d: %v, want %v", i, got[name], want[i])
		}
	}
}
