package fs

import (
	"context"

	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/protocol"
)

func (c *Client) ApplyOps(ctx context.Context, req FSApplyOpsRequest) (*FSApplyOpsResponse, error) {
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "client is nil", nil)
	}
	for _, op := range req.Ops {
		if _, _, err := resolveForWrite(c.Root, opPath(op)); err != nil {
			return nil, err
		}
	}
	res, err := applier.ApplyAnyOps(c.Root, req.Ops, applier.ApplyOptions{
		DryRun:       req.DryRun,
		Backup:       req.Backup,
		BackupSuffix: ".orchestra.bak",
		Check:        c.applyCheck(ctx),
	})
	if err != nil {
		return nil, err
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
