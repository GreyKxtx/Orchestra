package fs

import (
	"context"

	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/protocol"
)

// ApplyOps writes ops a client sent.
func (c *Client) ApplyOps(ctx context.Context, req FSApplyOpsRequest) (*FSApplyOpsResponse, error) {
	return c.applyOps(ctx, req, false)
}

// ApplyStagedOps writes edits that were staged. The folders may have changed
// since, so where each leads is asked again.
func (c *Client) ApplyStagedOps(ctx context.Context, req FSApplyOpsRequest) (*FSApplyOpsResponse, error) {
	return c.applyOps(ctx, req, true)
}

func (c *Client) applyOps(ctx context.Context, req FSApplyOpsRequest, staged bool) (*FSApplyOpsResponse, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "client is nil", nil)
	}
	for _, op := range req.Ops {
		if _, _, err := resolveForWrite(c.Root, opPath(op)); err != nil {
			return nil, err
		}
	}
	checkPlace, checkText := c.checkPlaces(staged), c.applyCheck(ctx)
	noted := &diskWrites{}
	if !staged {
		noted = c.writingDisk(ctx)
	}
	res, err := applier.ApplyAnyOps(c.Root, req.Ops, applier.ApplyOptions{
		DryRun:       req.DryRun,
		Backup:       req.Backup,
		BackupSuffix: ".orchestra.bak",
		Check: noted.check(func(path, before, after string) error {
			if err := checkPlace(path); err != nil {
				return err
			}
			return checkText(path, before, after)
		}),
	})
	noted.wrote(err)
	if err != nil {
		return nil, err
	}
	if staged && !req.DryRun {
		c.landed(ctx, req.Ops)
	}
	return &FSApplyOpsResponse{
		Diffs:        res.Diffs,
		ChangedFiles: res.ChangedFiles,
		Applied:      !req.DryRun,
	}, nil
}

// opPath is the path the applier will act on.
func opPath(op ops.AnyOp) string {
	switch {
	case op.ReplaceRange != nil:
		return op.ReplaceRange.Path
	case op.WriteAtomic != nil:
		return op.WriteAtomic.Path
	case op.MkdirAll != nil:
		return op.MkdirAll.Path
	}
	return op.Path
}
