package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsRepo(t *testing.T) {
	tmpDir := t.TempDir()

	// Not a repo initially
	if repo, err := IsRepo(tmpDir); repo || err != nil {
		t.Errorf("a folder in no repository: %v, %v", repo, err)
	}

	// Initialize git repo
	cmd := exec.Command("git", "-C", tmpDir, "init")
	if err := cmd.Run(); err != nil {
		t.Fatalf("Failed to init git repo: %v", err)
	}

	// Now it should be a repo
	if repo, err := IsRepo(tmpDir); !repo || err != nil {
		t.Errorf("a repository: %v, %v", repo, err)
	}
}

// Where git gives no answer there is a reason, and it is not said to be "no".
func TestIsRepo_NoAnswerIsNotANo(t *testing.T) {
	dir, _ := gitRepo(t)
	config, err := os.ReadFile(filepath.Join(dir, ".git", "config"))
	if err != nil {
		t.Fatal(err)
	}
	check := func(name, reason string) {
		t.Helper()
		repo, err := IsRepo(dir)
		if repo || err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: %v, %v", name, repo, err)
		}
		if _, err := MainRepoRoot(dir); err == nil || !strings.Contains(err.Error(), reason) || strings.Contains(err.Error(), "not a git repository") {
			t.Errorf("%s: MainRepoRoot: %v", name, err)
		}
	}
	put(t, filepath.Join(dir, ".git", "config"), "[core\n")
	check("a broken config", "bad config")
	put(t, filepath.Join(dir, ".git", "config"), string(config))
	t.Run("another owner", func(t *testing.T) {
		t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
		check("another owner", "dubious ownership")
	})
	fakeGit(t, "[ \"$1\" = version ] && echo git version 2.30.2\nexit 1", "if \"%1\"==\"version\" (echo git version 2.30.2.windows.1& exit /b 0)\r\nexit /b 1")
	check("an old git", "git 2.30 is too old")
}

func TestIsClean(t *testing.T) {
	tmpDir := t.TempDir()

	// Initialize git repo
	cmd := exec.Command("git", "-C", tmpDir, "init")
	if err := cmd.Run(); err != nil {
		t.Fatalf("Failed to init git repo: %v", err)
	}

	// Configure git (needed for tests)
	exec.Command("git", "-C", tmpDir, "config", "user.email", "test@test.com").Run()
	exec.Command("git", "-C", tmpDir, "config", "user.name", "Test User").Run()

	// Should be clean initially (empty repo)
	clean, status, err := IsClean(tmpDir)
	if err != nil {
		t.Fatalf("IsClean failed: %v", err)
	}
	if !clean {
		t.Errorf("Expected clean repo, got status: %s", status)
	}

	// Create a file
	testFile := filepath.Join(tmpDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("test"), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Should be dirty now
	clean, status, err = IsClean(tmpDir)
	if err != nil {
		t.Fatalf("IsClean failed: %v", err)
	}
	if clean {
		t.Error("Expected dirty repo after creating file")
	}
	if status == "" {
		t.Error("Expected non-empty status output")
	}
}

func TestCommitAll(t *testing.T) {
	tmpDir := t.TempDir()

	// Initialize git repo
	cmd := exec.Command("git", "-C", tmpDir, "init")
	if err := cmd.Run(); err != nil {
		t.Fatalf("Failed to init git repo: %v", err)
	}

	// Configure git
	exec.Command("git", "-C", tmpDir, "config", "user.email", "test@test.com").Run()
	exec.Command("git", "-C", tmpDir, "config", "user.name", "Test User").Run()

	// Create a file
	testFile := filepath.Join(tmpDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("test"), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Commit
	if err := CommitAll(tmpDir, "test commit"); err != nil {
		t.Fatalf("CommitAll failed: %v", err)
	}

	// Should be clean now
	clean, _, err := IsClean(tmpDir)
	if err != nil {
		t.Fatalf("IsClean failed: %v", err)
	}
	if !clean {
		t.Error("Expected clean repo after commit")
	}
}
