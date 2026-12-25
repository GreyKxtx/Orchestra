package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// fakeShadow is a shadow directory as a core leaves it, with a link to a
// directory of the user's in its copy.
func fakeShadow(t *testing.T, temp, name, linkTo string, link func(target, link string) error) string {
	t.Helper()
	dir := filepath.Join(temp, name)
	writeUnder(t, dir, map[string]string{"owner": "", "ws/a.txt": "copy", "ws/deep/b.txt": "copy"})
	if err := link(linkTo, filepath.Join(dir, "ws", "node_modules")); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "owner"), old, old); err != nil {
		t.Fatal(err)
	}
	return dir
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// A core that was killed leaves its shadows, up to half a gigabyte each; the
// next process removes them. It removes nothing else: not the shadow of a core
// at work, not a directory it cannot tell is its own, and nothing behind a
// link.
func TestRemoveDeadShadows(t *testing.T) {
	temp := t.TempDir()
	users := filepath.Join(t.TempDir(), "node_modules")
	writeUnder(t, users, map[string]string{"dep/index.js": "the user's"})

	dead := fakeShadow(t, temp, "orchestra-shadow-dead", users, linkDir)
	alive := fakeShadow(t, temp, "orchestra-shadow-alive", users, linkDir)
	release, err := fsutil.LockFile(filepath.Join(alive, "owner"))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	starting := fakeShadow(t, temp, "orchestra-shadow-starting", users, linkDir)
	now := time.Now()
	if err := os.Chtimes(filepath.Join(starting, "owner"), now, now); err != nil {
		t.Fatal(err)
	}
	unmarked := filepath.Join(temp, "orchestra-shadow-unmarked")
	writeUnder(t, unmarked, map[string]string{"ws/a.txt": "whose?"})
	other := filepath.Join(temp, "something-else")
	writeUnder(t, other, map[string]string{"owner": "", "ws/a.txt": "x"})
	// A directory of the user's that looks like a shadow, behind a link that
	// is named like one.
	lookalike := t.TempDir()
	writeUnder(t, lookalike, map[string]string{"owner": "", "ws/a.txt": "the user's"})
	old := now.Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(lookalike, "owner"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := linkDir(lookalike, filepath.Join(temp, "orchestra-shadow-link")); err != nil {
		t.Fatal(err)
	}

	removeDeadShadows(temp)

	if exists(dead) {
		t.Error("the dead core's shadow is still there")
	}
	for _, kept := range []string{alive, starting, unmarked, other} {
		if !exists(filepath.Join(kept, "ws", "a.txt")) {
			t.Errorf("%s was removed", filepath.Base(kept))
		}
	}
	if !exists(filepath.Join(lookalike, "ws", "a.txt")) {
		t.Error("a link was followed into the user's directory")
	}
	if !exists(filepath.Join(users, "dep", "index.js")) {
		t.Fatal("the user's node_modules went with the shadow it was linked into")
	}
}

// Closing a shadow removes its links, not what they lead to.
func TestShadow_CloseLeavesTheLinkedDirectory(t *testing.T) {
	r, root := newShadowRunner(t)
	writeUnder(t, root, map[string]string{"node_modules/dep/index.js": "the user's"})
	overlay := r.overlayAt(context.Background())
	sh, err := r.shadowFor(context.Background(), overlay)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(sh.Root(), "node_modules", "dep", "index.js")); err != nil || string(data) != "the user's" {
		t.Fatalf("a command cannot read node_modules: %q, %v", data, err)
	}
	home := sh.home.dir
	r.closeShadowOf(overlay)
	if exists(home) {
		t.Error("the shadow is still there")
	}
	if !exists(filepath.Join(root, "node_modules", "dep", "index.js")) {
		t.Fatal("closing the shadow deleted the user's node_modules")
	}
}

// A directory that could not be linked is named once: a command that fails for
// the lack of node_modules would otherwise read as the edit's fault.
func TestShadow_SaysWhatCouldNotBeLinked(t *testing.T) {
	r, _ := newShadowRunner(t)
	overlay := r.overlayAt(context.Background())
	sh, err := r.shadowFor(context.Background(), overlay)
	if err != nil {
		t.Fatal(err)
	}
	sh.unseen["node_modules"] = false
	if _, note := sh.collect(context.Background(), overlay, r.fsTools); !strings.Contains(note, "cannot see node_modules") {
		t.Errorf("note = %q", note)
	}
	if _, note := sh.collect(context.Background(), overlay, r.fsTools); note != "" {
		t.Errorf("said again: %q", note)
	}
}
