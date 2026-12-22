package git

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// IsRepo checks if the given directory is a git repository
func IsRepo(root string) bool {
	cmd, err := ReadCommand(context.Background(), root, "rev-parse", "--is-inside-work-tree")
	return err == nil && cmd.Run() == nil
}

// IsClean checks if git repository is clean (no uncommitted changes)
// Returns: (isClean, statusOutput, error)
func IsClean(root string) (bool, string, error) {
	cmd, err := ReadCommand(context.Background(), root, "status", "--porcelain")
	if err != nil {
		return false, "", fmt.Errorf("failed to check git status: %w", err)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	if err := cmd.Run(); err != nil {
		return false, "", fmt.Errorf("failed to check git status: %w", err)
	}

	status := strings.TrimSpace(out.String())
	return status == "", status, nil
}

// CommitAll stages all changes and creates a commit
func CommitAll(root, message string) error {
	// Stage all changes
	cmd := exec.Command("git", SafeArgs("-C", root, "add", "-A")...)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to stage changes: %w", err)
	}

	// Create commit
	cmd = exec.Command("git", SafeArgs("-C", root, "commit", "-m", message)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		// Check if there's nothing to commit
		if strings.Contains(stderr.String(), "nothing to commit") {
			return fmt.Errorf("nothing to commit")
		}
		return fmt.Errorf("failed to create commit: %w", err)
	}

	return nil
}
