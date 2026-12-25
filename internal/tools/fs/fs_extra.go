package fs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/protocol"
)

func (c *Client) Delete(ctx context.Context, req FSDeleteRequest) (*FSDeleteResponse, error) {
	c = c.at(ctx)
	if c == nil {
		return nil, fmt.Errorf("client is nil")
	}
	p := strings.TrimSpace(req.Path)
	if p == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "path is empty", nil)
	}

	abs, relSlash, err := resolveForWrite(c.Root, p)
	if err != nil {
		return nil, err
	}
	if repo := repositoryIn(c.Root, abs); repo != "" {
		return nil, protocol.NewError(protocol.InvalidParams,
			"refusing to delete "+relSlash+": it holds a git repository ("+repo+"), and its history would go with it. "+
				"Delete the files you mean, or ask the user",
			map[string]any{"path": relSlash, "reason": "git directory"})
	}

	if _, statErr := os.Stat(abs); os.IsNotExist(statErr) || c.Overlay.gone(relSlash) {
		// What is only staged so far is deleted in the overlay.
		if len(c.Overlay.stagedUnder(relSlash)) > 0 {
			if err := c.deleteStaged(ctx, abs, relSlash, req.Recursive); err != nil {
				return nil, err
			}
			return &FSDeleteResponse{Path: relSlash, Boundaries: c.Boundaries()}, nil
		}
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "path does not exist",
			map[string]any{"path": relSlash})
	}

	if c.isDryRun() && c.Overlay.AppliesAtEnd() {
		if err := c.deleteStaged(ctx, abs, relSlash, req.Recursive); err != nil {
			return nil, err
		}
		return &FSDeleteResponse{
			Path: relSlash,
			Pending: relSlash + " is deleted for this run, and will be removed from the disk with the run's other changes, " +
				"when all of it is done.",
			Boundaries: c.Boundaries(),
		}, nil
	}
	if c.isDryRun() && !c.Overlay.CommitsToDisk() {
		return &FSDeleteResponse{
			Path: relSlash,
			Pending: relSlash + " was NOT deleted: this run only previews changes. " +
				"The file is still there; nothing further will remove it in this run.",
		}, nil
	}

	var going tree
	if c.gatesChange("", "") {
		going, _ = c.treeAt(abs, relSlash) // what cannot be listed cannot be removed either
	}
	defer c.Overlay.changingDisk(relSlash, "")()
	var removeErr error
	if req.Recursive {
		removeErr = os.RemoveAll(abs)
	} else {
		removeErr = os.Remove(abs)
	}
	if removeErr != nil {
		return nil, protocol.NewError(protocol.ExecFailed,
			fmt.Sprintf("delete failed: %s", removeErr),
			map[string]any{"path": relSlash, "recursive": req.Recursive})
	}
	c.Overlay.dropDeleted(relSlash)
	c.Overlay.forgetOrigins(relSlash)
	c.gateRemoval(going.files)

	if c.Hooks.OnDidClose != nil {
		c.Hooks.OnDidClose(ctx, relSlash)
	}

	return &FSDeleteResponse{Path: relSlash, Boundaries: c.Boundaries()}, nil
}

// repositoryIn returns the first .git at or under abs, relative to root, or
// "". Links are not followed: deleting one leaves what it points to.
func repositoryIn(root, abs string) string {
	found := ""
	_ = filepath.WalkDir(abs, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if rel, rerr := filepath.Rel(root, p); rerr == nil && fsutil.IsGitPath(d.Name()) {
			found = filepath.ToSlash(rel)
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func (c *Client) Rename(ctx context.Context, req FSRenameRequest) (*FSRenameResponse, error) {
	c = c.at(ctx)
	if c == nil {
		return nil, fmt.Errorf("client is nil")
	}
	src := strings.TrimSpace(req.Path)
	dst := strings.TrimSpace(req.NewPath)
	if src == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "path is empty", nil)
	}
	if dst == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "new_path is empty", nil)
	}

	absSrc, relSrc, err := resolveForWrite(c.Root, src)
	if err != nil {
		return nil, err
	}
	absDst, relDst, err := resolveForWrite(c.Root, dst)
	if err != nil {
		return nil, err
	}

	if absSrc == absDst {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "source and destination paths are identical",
			map[string]any{"path": relSrc})
	}

	_, statErr := os.Stat(absSrc)
	onDisk := !os.IsNotExist(statErr) && !c.Overlay.gone(relSrc)
	if !onDisk && len(c.Overlay.stagedUnder(relSrc)) == 0 {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "source path does not exist",
			map[string]any{"path": relSrc})
	}

	if _, statErr := os.Stat(absDst); (statErr == nil && !c.Overlay.gone(relDst)) || len(c.Overlay.stagedUnder(relDst)) > 0 {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "destination path already exists",
			map[string]any{"new_path": relDst})
	}

	if c.isDryRun() && (!onDisk || c.Overlay.AppliesAtEnd()) {
		if err := c.moveStaged(ctx, absSrc, relSrc, relDst); err != nil {
			return nil, err
		}
		resp := &FSRenameResponse{Path: relSrc, NewPath: relDst, Boundaries: c.Boundaries()}
		if onDisk {
			resp.Pending = relSrc + " is " + relDst + " for this run, and will be moved on disk with the run's other changes, " +
				"when all of it is done."
		}
		return resp, nil
	}
	if c.isDryRun() && !c.Overlay.CommitsToDisk() {
		return &FSRenameResponse{
			Path:    relSrc,
			NewPath: relDst,
			Pending: relSrc + " was NOT renamed: this run only previews changes. " +
				"It is still at its old name; nothing further will move it in this run.",
		}, nil
	}

	if c.gatesChange("", "") {
		t, err := c.treeAt(absSrc, relSrc)
		if err != nil {
			return nil, protocol.NewError(protocol.ExecFailed, fmt.Sprintf("rename failed: %s", err), map[string]any{"path": relSrc})
		}
		var o *Overlay // what is staged of these files moves with them
		if c.isDryRun() {
			o = c.Overlay
		}
		if err := c.gateMove(o, t.files, relSrc, relDst); err != nil {
			return nil, err
		}
	}

	if mkErr := os.MkdirAll(filepath.Dir(absDst), 0o755); mkErr != nil {
		return nil, protocol.NewError(protocol.ExecFailed, "failed to create parent directories",
			map[string]any{"new_path": relDst, "error": mkErr.Error()})
	}

	defer c.Overlay.changingDisk(relSrc, relDst)()
	if renameErr := os.Rename(absSrc, absDst); renameErr != nil {
		return nil, protocol.NewError(protocol.ExecFailed,
			fmt.Sprintf("rename failed: %s", renameErr),
			map[string]any{"path": relSrc, "new_path": relDst})
	}
	c.Overlay.moveRenamed(relSrc, relDst)
	c.Overlay.forgetOrigins(relSrc)
	c.moveDone(true)

	if c.Hooks.OnDidClose != nil {
		c.Hooks.OnDidClose(ctx, relSrc)
	}

	return &FSRenameResponse{Path: relSrc, NewPath: relDst, Boundaries: c.Boundaries()}, nil
}
