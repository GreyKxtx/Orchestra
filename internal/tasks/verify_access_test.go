package tasks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/app"
	"github.com/orchestra/orchestra/internal/permission"
	"github.com/orchestra/orchestra/internal/tools"
)

// The lead writes the acceptance checks and nobody is asked about them, so a
// check the turn's access level would ask about does not run, and says so.
func TestAcceptanceChecks_WhatTheLevelAsksAboutDoesNotRun(t *testing.T) {
	root := t.TempDir()
	tr, err := tools.NewRunner(root, tools.RunnerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	kept := filepath.Join(root, "kept")
	if err := os.Mkdir(kept, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		access permission.Access
		cmd    string
		runs   bool
	}{
		{permission.AccessAsk, "echo fine", false},
		{permission.AccessAuto, "echo fine", true},
		{permission.AccessAuto, "rmdir kept", false},
		{permission.AccessFull, "rmdir missing", true},
		{permission.AccessFull, "git push nowhere", false},
		{"", "rmdir missing", true},
	} {
		r := &TaskRunner{toolRunner: tr}
		r.child.Caps.Exec = true
		r.child.Settings = &app.Settings{Access: tc.access}
		got := r.runAcceptanceChecksAt(context.Background(), []AcceptanceCheck{{Cmd: tc.cmd}})
		if len(got) != 1 || got[0].Skip == tc.runs {
			t.Errorf("%q at %q: %+v", tc.cmd, tc.access, got)
			continue
		}
		if !tc.runs && !strings.Contains(got[0].Detail, "access level") {
			t.Errorf("%q at %q does not say why: %+v", tc.cmd, tc.access, got[0])
		}
	}
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("the check ran: %v", err)
	}
}
