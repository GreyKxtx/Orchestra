package githistory

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/subproc"
)

// asGit has this test program play git: one that starts another program of
// the same name for the work, as git for Windows does.
const asGit = "GITHISTORY_TEST_GIT"

func TestMain(m *testing.M) {
	mark := os.Getenv(asGit)
	if mark == "" {
		os.Exit(m.Run())
	}
	args := os.Args[1:]
	switch {
	case slices.Contains(args, "config"):
		os.Exit(1) // no filters
	case slices.Contains(args, "--is-shallow-repository"):
		fmt.Println("false")
	case slices.Contains(args, "--verify"):
		fmt.Println(strings.Repeat("1", 40))
	case slices.Contains(args, "log"):
		at := exec.Command(os.Args[0], "work")
		at.Stdout = os.Stdout
		if err := at.Start(); err != nil {
			os.Exit(2)
		}
		_ = os.WriteFile(mark+".new", []byte(strconv.Itoa(at.Process.Pid)), 0o600)
		_ = os.Rename(mark+".new", mark)
		_ = at.Wait()
	case slices.Contains(args, "work"):
		time.Sleep(2 * time.Minute)
	}
	os.Exit(0)
}

func TestRead_WhatGitStartedEndsWithTheLimit(t *testing.T) {
	bin, name := t.TempDir(), "git"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	self, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = self.Close() }()
	to, err := os.OpenFile(filepath.Join(bin, name), os.O_CREATE|os.O_WRONLY, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(to, self); err != nil {
		t.Fatal(err)
	}
	if err := to.Close(); err != nil {
		t.Fatal(err)
	}
	mark := filepath.Join(t.TempDir(), "pid")
	t.Setenv(asGit, mark)
	t.Setenv("PATH", bin)
	old := readFor
	defer func() { readFor = old }()
	// The machine may be too busy to get as far as the log in a short time.
	for readFor = 3 * time.Second; readFor < time.Minute; readFor *= 2 {
		if _, err := Read(t.Context(), t.TempDir(), 0); err == nil {
			t.Fatal("a history without an end was read")
		}
		said, err := os.ReadFile(mark)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		pid, err := strconv.Atoi(string(said))
		if err != nil {
			t.Fatal(err)
		}
		for range 40 {
			if !subproc.Alive(pid) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
		t.Fatal("what git started goes on after the limit")
	}
	t.Skip("git was never started in time")
}
