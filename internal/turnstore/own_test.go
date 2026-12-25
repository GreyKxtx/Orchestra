package turnstore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The journal's own path may lead nowhere else, wherever the link stands and
// wherever it goes: what is behind it is not read, written or deleted.
func TestStore_LinkInItsOwnPathIsRefused(t *testing.T) {
	const theirs = "a line\na line without an end"
	for _, inside := range []bool{false, true} {
		for _, link := range []string{".orchestra", ".orchestra/turns", ".orchestra/turns/blobs", ".orchestra/turns/aside", ".orchestra/turns/saved", ".orchestra/turns/chat"} {
			name := "outside " + link
			if inside {
				name = "inside " + link
			}
			t.Run(name, func(t *testing.T) {
				p := newProject(t, Limits{})
				target := t.TempDir()
				if inside {
					target = p.abs("src")
				}
				files := []string{"thesis.txt", "log.jsonl", "pkg/a.go", "chat/log.jsonl", "turns/pkg/a.go", "turns/chat/log.jsonl", "turns/blobs/b.txt",
					strings.Repeat("a", 64)}
				for _, rel := range files {
					abs := filepath.Join(target, filepath.FromSlash(rel))
					if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(abs, []byte(theirs), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.MkdirAll(filepath.Dir(p.abs(link)), 0o755); err != nil {
					t.Fatal(err)
				}
				linkDir(t, target, p.abs(link))
				p.reopen(Limits{})

				// The turn goes on, whatever the journal says.
				_ = p.TurnStarted("chat", "t1", []byte("drafts"))
				_ = p.NoteVersion("chat", "a", hashOf("B"), Origin{Turn: "t1"})
				p.put("a", "A")
				p.write("chat", "t1", "a", "B")
				p.want("a", "B")
				if pl, err := p.Plan(context.Background(), "chat", []string{"t1"}); err != nil || pl.Known || pl.Why != "linked" {
					t.Errorf("plan: %+v, %v", pl, err)
				}
				_ = p.DropSession("chat")
				_ = p.Prune(nil)

				seen := 0
				if err := filepath.WalkDir(target, func(path string, d os.DirEntry, err error) error {
					if err != nil || d.IsDir() {
						return err
					}
					seen++
					if got, err := os.ReadFile(path); err != nil || string(got) != theirs {
						t.Errorf("%s: %q, %v", path, got, err)
					}
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				if seen != len(files) {
					t.Errorf("%d files behind the link, there were %d", seen, len(files))
				}
			})
		}
	}
}

// A log or a body that is a link itself.
func TestStore_LinkedFileOfItsOwnIsRefused(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("theirs", "old")
	p.start("chat", "t1", "")
	link := func(at string) {
		t.Helper()
		_ = os.Remove(at)
		if err := os.Symlink(p.abs("theirs"), at); err != nil {
			t.Skipf("no links to files here: %v", err)
		}
	}
	link(p.blobPath(hashOf("old")))
	if got, err := p.Body(context.Background(), State{Kept: true, Hash: hashOf("old")}); err == nil {
		t.Errorf("read through a link: %q", got)
	}
	p.put("a", "old")
	p.write("chat", "t1", "a", "B")
	link(p.logPath("chat"))
	p.reopen(Limits{})
	p.write("chat", "t1", "a", "C")
	p.want("theirs", "old")
}

// Only what the store makes is deleted from its folders.
func TestPrune_LeavesWhatIsNotItsOwn(t *testing.T) {
	p := newProject(t, Limits{})
	p.put("a", "A")
	p.write("chat", "t1", "a", "B")
	body := strings.TrimPrefix(hashOf("A"), "sha256:")
	left := []string{"blobs/notes.txt", "blobs/" + body + ".txt", "blobs/" + strings.ToUpper(strings.Repeat("a", 64)), "chat/notes.txt", "folder/notes.txt"}
	for _, rel := range left {
		p.put(".orchestra/turns/"+rel, "theirs")
	}
	cut := ".orchestra/turns/blobs/" + body + ".tmp-123"
	p.put(cut, "half")
	if err := p.Prune(nil); err != nil {
		t.Fatal(err)
	}
	for _, rel := range left {
		p.want(".orchestra/turns/"+rel, "theirs")
	}
	for _, rel := range []string{cut, ".orchestra/turns/blobs/" + body, ".orchestra/turns/chat/log.jsonl"} {
		p.wantGone(rel)
	}
}

// Nothing is made behind a link to an empty folder either.
func TestStore_NothingIsMadeBehindALink(t *testing.T) {
	p := newProject(t, Limits{})
	target := t.TempDir()
	linkDir(t, target, p.abs(".orchestra"))
	if pl := p.plan("chat", "t1"); pl.Known || pl.Why != "linked" {
		t.Errorf("%+v", pl)
	}
	_ = p.TurnStarted("chat", "t1", nil)
	p.write("chat", "t1", "a", "B")
	if left, _ := os.ReadDir(target); len(left) != 0 {
		t.Errorf("made behind the link: %v", left)
	}
}
