package fs

import (
	"context"
	"os"
	"strings"

	"github.com/orchestra/orchestra/patch/applier"
	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/patches"
	"github.com/orchestra/orchestra/patch/resolver"
	"github.com/orchestra/orchestra/protocol"
)

func (c *Client) Edit(ctx context.Context, req FSEditRequest) (*FSEditResponse, error) {
	c = c.at(ctx)
	if c == nil {
		return nil, protocol.NewError(protocol.ExecFailed, "client is nil", nil)
	}

	path := strings.TrimSpace(req.Path)
	if path == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "path is empty", nil)
	}
	if req.Search == "" {
		return nil, protocol.NewError(protocol.InvalidLLMOutput, "search is empty", nil)
	}
	absPath, relSlash, err := resolveForWrite(c.Root, path)
	if err != nil {
		return nil, err
	}

	if c.isDryRun() && c.Overlay != nil {
		relSlash = c.Overlay.Spelling(relSlash)
		var currentContent []byte
		if staged, _, ok := c.Overlay.stagedContent(relSlash); ok {
			currentContent = []byte(staged)
		} else {
			b, readErr := c.Overlay.readDisk(relSlash)
			if readErr != nil && !os.IsNotExist(readErr) {
				return nil, readErr
			}
			currentContent = b
		}
		// A file_hash names the version the model read. The disk path's
		// applier checks it; the staging path ignored it (LLM-13) and
		// edited whatever the file had become since.
		if want := strings.TrimSpace(req.FileHash); want != "" {
			if have := fsutil.ComputeSHA256(currentContent); have != want {
				return nil, protocol.NewError(protocol.StaleContent, "file changed since it was read (file_hash mismatch): read it again", map[string]any{
					"path": relSlash, "expected_hash": want, "current_hash": have,
				})
			}
		}
		newContent, err := c.applyEditSearchReplace(ctx, relSlash, currentContent, req.Search, req.Replace, req.TargetSymbol)
		if err != nil {
			return nil, hintOurBackslash(err, relSlash, req.Search, func(search string) bool {
				_, err := c.applyEditSearchReplace(ctx, relSlash, currentContent, search, req.Replace, req.TargetSymbol)
				return err == nil
			})
		}
		newHash := fsutil.ComputeSHA256(newContent)
		// An edit shows the agent the lines around it, not the file: another
		// agent's file is still another's after it.
		if err := c.Overlay.stageVersion(ctx, c, relSlash, string(newContent), newHash, c.Overlay.foreignStaged(relSlash)); err != nil {
			return nil, err
		}
		var diags []ToolDiagnostic
		pending := false
		if c.Hooks.Diagnose != nil {
			diags, pending = c.Hooks.Diagnose(ctx, relSlash, string(newContent))
		}
		diags = append(diags, c.extraDiagnostics(string(newContent))...)
		applied, region := describeChange(relSlash, string(currentContent), string(newContent))
		return &FSEditResponse{
			Path:               relSlash,
			FileHash:           newHash,
			Applied:            applied,
			ChangedRegion:      region,
			Diagnostics:        diags,
			DiagnosticsPending: pending,
			Boundaries:         c.Boundaries(),
		}, nil
	}

	patch := patches.Patch{
		Type:     patches.TypeFileSearchReplace,
		Path:     path,
		Search:   req.Search,
		Replace:  req.Replace,
		FileHash: strings.TrimSpace(req.FileHash),
	}

	opsList, err := resolver.ResolveExternalPatches(c.Root, []patches.Patch{patch})
	if err != nil {
		return nil, hintOurBackslash(err, relSlash, req.Search, func(search string) bool {
			patch.Search = search
			_, err := resolver.ResolveExternalPatches(c.Root, []patches.Patch{patch})
			return err == nil
		})
	}

	// An edit's result is only known once the ops are resolved against the
	// file, so the gates run on a dry pass first: the applier hands back
	// the content each file would end up with, and a broken or forbidden one
	// is refused before anything is written.
	if err := c.gateEditResult(relSlash, opsList); err != nil {
		return nil, err
	}

	// Read before applying: afterwards the previous content is gone, and
	// without it the tool cannot tell the model what its edit actually did.
	beforeContent, _ := os.ReadFile(absPath)

	noted := c.writingDisk(ctx)
	_, err = applier.ApplyAnyOps(c.Root, opsList, applier.ApplyOptions{
		DryRun:       false,
		Backup:       req.Backup,
		BackupSuffix: ".orchestra.bak",
		Check:        noted.check(c.applyCheck(ctx)),
	})
	noted.wrote(err)
	if err != nil {
		return nil, err
	}

	content, _, _, newHash, _, readErr := readFileWithHash(absPath, -1)
	if readErr != nil {
		return &FSEditResponse{Path: relSlash}, nil
	}

	var diags []ToolDiagnostic
	pending := false
	if c.Hooks.Diagnose != nil {
		diags, pending = c.Hooks.Diagnose(ctx, relSlash, content)
	}
	diags = append(diags, c.extraDiagnostics(content)...)
	applied, region := describeChange(relSlash, string(beforeContent), content)

	return &FSEditResponse{
		Path:               relSlash,
		FileHash:           newHash,
		Applied:            applied,
		ChangedRegion:      region,
		Diagnostics:        diags,
		DiagnosticsPending: pending,
		Boundaries:         c.Boundaries(),
	}, nil
}
