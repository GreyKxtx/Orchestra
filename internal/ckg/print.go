package ckg

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// FilesPrint is a fingerprint of the files the graph holds of the disk, their
// paths and their contents' hashes: the same print, the same files. Under an
// overlay it is still the disk's, so that what was worked out from a turn's
// staged files can tell whether the disk moved meanwhile.
func (o *Orchestrator) FilesPrint(ctx context.Context) (string, error) {
	defer o.store.readLock(ctx)()
	if o.store.db == nil {
		return "", errStoreClosed
	}
	rows, err := o.store.q(ctx).QueryContext(ctx, `SELECT path, hash FROM main.files ORDER BY path`)
	if err != nil {
		return "", fmt.Errorf("files print: %w", err)
	}
	defer rows.Close()
	sum := sha256.New()
	for rows.Next() {
		var path, hash string
		if err := rows.Scan(&path, &hash); err != nil {
			return "", fmt.Errorf("files print: %w", err)
		}
		fmt.Fprintf(sum, "%s\x00%s\x00", path, hash)
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("files print: %w", err)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}
