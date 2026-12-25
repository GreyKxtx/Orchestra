package fs

import (
	"context"
	"fmt"
	"os"

	"github.com/orchestra/orchestra/internal/astedit"
	"github.com/orchestra/orchestra/patch/fsutil"
)

func (c *Client) ASTRename(ctx context.Context, req ASTRenameRequest) (*ASTRenameResponse, error) {
	c = c.at(ctx)
	if c == nil {
		return nil, fmt.Errorf("client is nil")
	}
	if req.Path == "" {
		return nil, fmt.Errorf("ast_rename: path is empty")
	}

	abs, relSlash, err := resolveWorkspacePath(c.Root, req.Path)
	if err != nil {
		return nil, err
	}

	// The file as read and edit show it: the turn's staged version when there
	// is one. The disk's was stale after the turn's first edit.
	text, ok := c.currentText(relSlash)
	if !ok {
		if _, err := os.Stat(abs); err != nil {
			if missing := missingPathError(c.Root, relSlash, err); missing != nil {
				return nil, missing
			}
			return nil, fmt.Errorf("ast_rename: read %s: %w", relSlash, err)
		}
		return nil, fmt.Errorf("ast_rename: %s cannot be read", relSlash)
	}
	prevHash := fsutil.ComputeSHA256([]byte(text))

	res, err := astedit.RenameInFile(ctx, abs, []byte(text), req.OldName, req.NewName)
	if err != nil {
		return nil, err
	}
	resp := &ASTRenameResponse{
		Path:         relSlash,
		Count:        res.Count,
		Sites:        res.Sites,
		SkippedSites: res.Skipped,
	}
	if res.Count == 0 {
		return resp, nil
	}

	writeResp, werr := c.Write(ctx, FSWriteRequest{
		Path:     relSlash,
		Content:  string(res.NewContent),
		FileHash: prevHash,
	})
	if werr != nil {
		return nil, werr
	}
	resp.Wrote = true
	resp.NewHash = writeResp.FileHash
	resp.Boundaries = writeResp.Boundaries
	return resp, nil
}
