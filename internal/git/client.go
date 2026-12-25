package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// errNoRepo is git's own word that a folder is in no repository.
var errNoRepo = errors.New("not a git repository")

// IsRepo reports whether root is in a git repository. With an error git gave no
// answer, for the reason in it: that is not a no.
func IsRepo(root string) (bool, error) {
	_, err := revParse(root, "--is-inside-work-tree")
	if errors.Is(err, errNoRepo) {
		return false, nil
	}
	return err == nil, err
}

// revParse asks git about the repository dir is in; errNoRepo if there is none.
func revParse(dir, what string) (string, error) {
	cmd, err := ReadCommand(context.Background(), dir, "rev-parse", what)
	if err != nil {
		return "", err
	}
	cmd.Env = append(cmd.Env, "LC_ALL=C") // its words are read below
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		said := strings.TrimSpace(stderr.String())
		if strings.Contains(said, "not a git repository") {
			return "", errNoRepo
		}
		return "", fmt.Errorf("git rev-parse: %w: %s", err, said)
	}
	return strings.TrimSpace(out.String()), nil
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
