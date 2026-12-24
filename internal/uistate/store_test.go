package uistate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

var projectScope = "sha256:" + strings.Repeat("a1", 32)

func storeAt(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sub", "ui.json")
	return Open(path), path
}

func merge(t *testing.T, s *Store, scope, patch string) {
	t.Helper()
	if err := s.Merge(scope, json.RawMessage(patch)); err != nil {
		t.Fatalf("Merge(%s, %s): %v", scope, patch, err)
	}
}

func wantState(t *testing.T, s *Store, scope, want string) {
	t.Helper()
	got, err := s.Get(scope)
	if err != nil {
		t.Fatalf("Get(%s): %v", scope, err)
	}
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("Get(%s) = %q: %v", scope, got, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("Get(%s) = %s, want %s", scope, got, want)
	}
}

func TestStore_AbsentFileIsEmptyAndNothingIsCreated(t *testing.T) {
	s, path := storeAt(t)
	wantState(t, s, ScopeApp, `{}`)
	wantState(t, s, projectScope, `{}`)
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a read created %s: %v", filepath.Dir(path), err)
	}
}

func TestStore_MergeIsShallowByTopLevelKeyAndKeepsScopesApart(t *testing.T) {
	s, path := storeAt(t)
	merge(t, s, ScopeApp, `{"theme":"dark","browser":{"url":"a","zoom":null},"scale":125}`)
	merge(t, s, projectScope, `{"theme":"light"}`)
	merge(t, s, ScopeApp, `{"browser":{"url":"b"},"scale":null,"lang":"ru"}`)

	wantState(t, s, ScopeApp, `{"theme":"dark","browser":{"url":"b"},"lang":"ru"}`)
	wantState(t, s, projectScope, `{"theme":"light"}`)
	// Another Store on the same file, as another process has.
	wantState(t, Open(path), ScopeApp, `{"theme":"dark","browser":{"url":"b"},"lang":"ru"}`)

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("the file is not one object keyed by scope: %s", b)
	}
	if len(doc) != 2 || doc[ScopeApp] == nil || doc[projectScope] == nil {
		t.Fatalf("scopes in the file: %s", b)
	}
}

func TestStore_ConcurrentMergesOnOnePathKeepEveryKey(t *testing.T) {
	_, path := storeAt(t)
	stores := []*Store{Open(path), Open(path)}
	const each = 25
	var wg sync.WaitGroup
	for i, s := range stores {
		wg.Add(1)
		go func(i int, s *Store) {
			defer wg.Done()
			for n := 0; n < each; n++ {
				patch := fmt.Sprintf(`{"k%d_%d":%d}`, i, n, n)
				if err := s.Merge(ScopeApp, json.RawMessage(patch)); err != nil {
					t.Errorf("Merge: %v", err)
					return
				}
			}
		}(i, s)
	}
	wg.Wait()

	raw, err := Open(path).Get(ScopeApp)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]int
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2*each {
		t.Fatalf("%d keys survived, want %d: %s", len(got), 2*each, raw)
	}
}

func TestStore_BadScopeIsRefused(t *testing.T) {
	s, path := storeAt(t)
	bad := []string{"", "../x", "App", "app ", "sha256:", "sha256:abc", "sha256:" + strings.Repeat("g", 64),
		"sha256:" + strings.Repeat("A", 64), projectScope + "0", projectScope + "\n", strings.Repeat("x", 4096)}
	for _, scope := range bad {
		if _, err := s.Get(scope); !errors.Is(err, ErrBadScope) {
			t.Errorf("Get(%q) = %v, want ErrBadScope", scope, err)
		}
		if err := s.Merge(scope, json.RawMessage(`{"a":1}`)); !errors.Is(err, ErrBadScope) {
			t.Errorf("Merge(%q) = %v, want ErrBadScope", scope, err)
		}
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a refused write created the file: %v", err)
	}
}

func TestStore_PatchMustBeAnObject(t *testing.T) {
	s, _ := storeAt(t)
	merge(t, s, ScopeApp, `{"theme":"dark"}`)
	for _, patch := range []string{``, `null`, `[]`, `"x"`, `1`, `{`, `{"a":1}{"b":2}`} {
		if err := s.Merge(ScopeApp, json.RawMessage(patch)); !errors.Is(err, ErrBadPatch) {
			t.Errorf("Merge(%q) = %v, want ErrBadPatch", patch, err)
		}
	}
	wantState(t, s, ScopeApp, `{"theme":"dark"}`)
}

func TestStore_TheLimitHoldsForThePatchAndForTheFile(t *testing.T) {
	s, path := storeAt(t)
	big := func(key string, n int) string { return `{"` + key + `":"` + strings.Repeat("x", n) + `"}` }

	if err := s.Merge(ScopeApp, json.RawMessage(big("a", MaxSize))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("an oversized patch: %v, want ErrTooLarge", err)
	}
	merge(t, s, ScopeApp, big("a", MaxSize/2))
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Each patch fits; the two together do not.
	if err := s.Merge(projectScope, json.RawMessage(big("b", MaxSize/2))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("an oversized file: %v, want ErrTooLarge", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("a refused write changed the file")
	}
	// A state at the limit can still be reduced.
	merge(t, s, ScopeApp, `{"a":null}`)
	wantState(t, s, ScopeApp, `{}`)
}

func TestStore_ADamagedFileReadsAsEmptyAndIsCopiedBeforeTheFirstWrite(t *testing.T) {
	for name, content := range map[string]string{
		"truncated":          `{"app":{"theme":"da`,
		"not an object":      `[1,2]`,
		"null":               `null`,
		"empty":              ``,
		"a scope not object": `{"app":{"theme":"dark"},"` + projectScope + `":5}`,
	} {
		t.Run(name, func(t *testing.T) {
			s, path := storeAt(t)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			wantState(t, s, projectScope, `{}`)

			// A write that is refused leaves the file as it was.
			if err := s.Merge(ScopeApp, json.RawMessage(`[]`)); err == nil {
				t.Fatal("a bad patch was accepted")
			}
			if b, _ := os.ReadFile(path); string(b) != content {
				t.Fatalf("file = %q, want it untouched", b)
			}

			merge(t, s, ScopeApp, `{"lang":"ru"}`)
			kept, err := os.ReadFile(path + DamagedSuffix)
			if err != nil {
				t.Fatalf("no copy of the damaged file: %v", err)
			}
			if string(kept) != content {
				t.Fatalf("copy = %q, want %q", kept, content)
			}
			// The next write is over a good file: the copy stays as it was.
			merge(t, s, ScopeApp, `{"scale":1}`)
			if b, _ := os.ReadFile(path + DamagedSuffix); string(b) != content {
				t.Fatalf("copy overwritten: %q", b)
			}
		})
	}
}

func TestStore_AScopeThatIsNotAnObjectDoesNotTakeTheOthersWithIt(t *testing.T) {
	s, path := storeAt(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"app":{"theme":"dark"},"`+projectScope+`":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	wantState(t, s, ScopeApp, `{"theme":"dark"}`)
	merge(t, s, projectScope, `{"a":1}`)
	wantState(t, s, ScopeApp, `{"theme":"dark"}`)
	wantState(t, s, projectScope, `{"a":1}`)
}

func TestStore_NoWriteWithoutTheLock(t *testing.T) {
	s, path := storeAt(t)
	merge(t, s, ScopeApp, `{"theme":"dark"}`)
	lock := path + ".lock"
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.Merge(ScopeApp, json.RawMessage(`{"theme":"light"}`)); err == nil {
		t.Fatal("wrote without the lock")
	}
	wantState(t, s, ScopeApp, `{"theme":"dark"}`)
}

func TestStore_AFileThatCannotBeReadIsNotOverwritten(t *testing.T) {
	s, path := storeAt(t)
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ScopeApp); err == nil {
		t.Fatal("Get of an unreadable file returned no error")
	}
	if err := s.Merge(ScopeApp, json.RawMessage(`{"a":1}`)); err == nil {
		t.Fatal("Merge over an unreadable file returned no error")
	}
}

func TestDefaultPathIsUnderTheHomeDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	got, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".orchestra", "ui.json"); got != want {
		t.Fatalf("DefaultPath = %q, want %q", got, want)
	}
}
