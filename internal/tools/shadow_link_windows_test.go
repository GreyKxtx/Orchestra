//go:build windows

package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Without the right to make symlinks node_modules used to be missing from the
// shadow without a word. A junction needs no right, reads like the directory,
// and goes without taking it along.
func TestMakeJunction(t *testing.T) {
	for name, dir := range map[string]string{
		"plain":            "node_modules",
		"spaces, Cyrillic": "мои пакеты & co",
		"past MAX_PATH":    filepath.Join(strings.Repeat("d", 120), strings.Repeat("e", 120), "node_modules"),
	} {
		t.Run(name, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), dir)
			writeUnder(t, target, map[string]string{"dep/index.js": "x"})
			shadow := filepath.Join(t.TempDir(), "ws", dir)
			if err := os.MkdirAll(filepath.Dir(shadow), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := makeJunction(target, shadow); err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(filepath.Join(shadow, "dep", "index.js")); err != nil || string(data) != "x" {
				t.Fatalf("read through the junction: %q, %v", data, err)
			}
			if got, err := os.Readlink(shadow); err != nil || got != target {
				t.Errorf("the junction leads to %q, %v; want %q", got, err, target)
			}
			if err := os.RemoveAll(filepath.Dir(shadow)); err != nil {
				t.Fatal(err)
			}
			if !exists(filepath.Join(target, "dep", "index.js")) {
				t.Fatal("removing the shadow deleted what the junction leads to")
			}
		})
	}
	if err := makeJunction(`\\server\share\dir`, filepath.Join(t.TempDir(), "j")); err == nil {
		t.Error("a junction to the network was made")
	}
}

// The sweep and the junction together: what a core on an account without the
// symlink right leaves behind.
func TestRemoveDeadShadows_LeavesWhatAJunctionLeadsTo(t *testing.T) {
	temp := t.TempDir()
	users := filepath.Join(t.TempDir(), "node_modules")
	writeUnder(t, users, map[string]string{"dep/index.js": "the user's"})
	dead := fakeShadow(t, temp, "orchestra-shadow-dead", users, makeJunction)
	removeDeadShadows(temp)
	if exists(dead) {
		t.Error("the dead core's shadow is still there")
	}
	if !exists(filepath.Join(users, "dep", "index.js")) {
		t.Fatal("the user's node_modules went with it")
	}
}

// A command's walk of the shadow does not go through a junction either: what
// is behind it is not the command's work.
func TestShadow_CollectDoesNotEnterAJunction(t *testing.T) {
	r, root := newShadowRunner(t)
	writeUnder(t, root, map[string]string{"node_modules/dep/index.js": "x"})
	overlay := r.overlayAt(context.Background())
	sh, err := r.shadowFor(context.Background(), overlay)
	if err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	writeUnder(t, elsewhere, map[string]string{"theirs.txt": "x"})
	if err := makeJunction(elsewhere, filepath.Join(sh.Root(), "linked")); err != nil {
		t.Fatal(err)
	}
	if staged, note := sh.collect(context.Background(), overlay, r.fsTools); len(staged) != 0 || note != "" {
		t.Errorf("staged %v, note %q", staged, note)
	}
}
