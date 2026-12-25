package fsutil

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Read-modify-write under the lock loses nothing, however many writers race.
func TestLockFile_SerialisesReadModifyWrite(t *testing.T) {
	dir := t.TempDir()
	counter := filepath.Join(dir, "counter")
	lock := filepath.Join(dir, "counter.lock")
	if err := os.WriteFile(counter, []byte("0"), 0o644); err != nil {
		t.Fatal(err)
	}
	const writers = 40
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := LockFile(lock)
			if err != nil {
				t.Error(err)
				return
			}
			defer release()
			data, _ := os.ReadFile(counter)
			n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
			if err := AtomicWriteFile(counter, []byte(strconv.Itoa(n+1)), 0o644); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	data, _ := os.ReadFile(counter)
	if got := strings.TrimSpace(string(data)); got != strconv.Itoa(writers) {
		t.Fatalf("counter = %s, want %d: an update was lost", got, writers)
	}
	release, err := LockFile(lock)
	if err != nil {
		t.Fatal(err)
	}
	release()
	release() // idempotent
}

// AtomicWriteFile keeps its hands off the permissions of a directory that is
// not Orchestra's own.
func TestAtomicWriteFile_LeavesOtherDirectoriesAlone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions")
	}
	dir := filepath.Join(t.TempDir(), "docs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWriteFile(filepath.Join(dir, "x.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o755 {
		t.Fatalf("a user directory's mode changed to %o", got)
	}
	orch := filepath.Join(t.TempDir(), ".orchestra")
	if err := AtomicWriteFile(filepath.Join(orch, "plan.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(orch); info.Mode().Perm() != 0o700 {
		t.Fatalf(".orchestra stays private, got %o", info.Mode().Perm())
	}
}

// TryLockFile tells a held lock from a free one without waiting, whoever
// holds it: another process's lock goes with the process.
func TestTryLockFile(t *testing.T) {
	if path := os.Getenv("ORCHESTRA_TEST_HOLD_LOCK"); path != "" {
		if _, err := LockFile(path); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(path+".held", nil, 0o644)
		time.Sleep(time.Minute) // killed by the test
		return
	}
	path := filepath.Join(t.TempDir(), "owner")
	if _, err := TryLockFile(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a lock file that does not exist: %v, and it must not be made", err)
	}
	release, err := LockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryLockFile(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("a lock this process holds: %v, want ErrLocked", err)
	}
	release()

	holder := exec.Command(os.Args[0], "-test.run=TestTryLockFile$")
	holder.Env = append(os.Environ(), "ORCHESTRA_TEST_HOLD_LOCK="+path)
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(path + ".held"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = holder.Process.Kill()
			t.Fatal("the other process never took the lock")
		}
	}
	_, err = TryLockFile(path)
	_ = holder.Process.Kill()
	_ = holder.Wait()
	if !errors.Is(err, ErrLocked) {
		t.Fatalf("a lock another process holds: %v, want ErrLocked", err)
	}
	// The OS may take a moment to drop a killed process's lock.
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		release, err := TryLockFile(path)
		if err == nil {
			release()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the holder is dead, and its lock is still held: %v", err)
		}
	}
}

// AtomicWriteFileIf asks when the new file is ready; a refusal comes back as it
// is and leaves the old file and nothing beside it.
func TestAtomicWriteFileIf_ARefusalChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("refused")
	if err := AtomicWriteFileIf(path, []byte("new"), 0o644, func() error { return refused }); err != refused {
		t.Errorf("err = %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != "old" {
		t.Errorf("the file is %q", data)
	}
	if left, _ := filepath.Glob(path + "*"); len(left) != 1 {
		t.Errorf("left behind: %v", left)
	}
	if err := AtomicWriteFileIf(path, []byte("new"), 0o644, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "new" {
		t.Errorf("the file is %q", data)
	}
}
