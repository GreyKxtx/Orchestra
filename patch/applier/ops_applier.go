package applier

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/patch/fsutil"
	"github.com/orchestra/orchestra/patch/ops"
	"github.com/orchestra/orchestra/patch/relpath"
	"github.com/orchestra/orchestra/protocol"
)

// applyMu serialises all in-process apply runs so concurrent ApplyAnyOps
// calls on the same project can't clobber each other's `.orchestra.bak`
// backups (a second writer's atomic rename would overwrite the first
// writer's backup, permanently losing the pre-edit version of files in
// both runs). Cross-process races are still possible; H9 in the audit
// ledger notes that a real fix would need a per-project file lock.
var applyMu sync.Mutex

// filePlan is the per-file planning record built up during ApplyAnyOps:
// the canonical relative path, its absolute path (after symlink/junction
// validation), the original content (`before`), the post-apply content
// (`after`), whether the file already exists on disk and its permission
// mode. Hoisted out of ApplyAnyOps so writeBackupsParallel and other
// helpers can refer to the same shape without re-declaring it.
type filePlan struct {
	rel    string
	abs    string
	exists bool
	perm   os.FileMode
	before []byte
	after  []byte
}

// pathResolver caches absolute-path lookups for a single ApplyAnyOps run
// and centralises the workspace-rel canonicalisation. The cache is keyed
// on the canonical relative path so the same op kind doesn't pay
// safeAbsPath's symlink-resolution cost twice. Not safe for concurrent
// use — one resolver per ApplyAnyOps invocation.
type pathResolver struct {
	rootAbs  string
	rootReal string
	absByRel map[string]string
}

func newPathResolver(rootAbs, rootReal string) *pathResolver {
	return &pathResolver{
		rootAbs:  rootAbs,
		rootReal: rootReal,
		absByRel: make(map[string]string),
	}
}

// getAbs returns the validated absolute path for rel, memoising the
// safeAbsPath result.
func (r *pathResolver) getAbs(rel string) (string, error) {
	if v, ok := r.absByRel[rel]; ok {
		return v, nil
	}
	abs, err := safeAbsPath(r.rootAbs, r.rootReal, rel)
	if err != nil {
		return "", err
	}
	r.absByRel[rel] = abs
	return abs, nil
}

// canonRel canonicalises a user/LLM-supplied path into the workspace-
// relative slash form used as map keys and op identifiers. Empty / "."
// inputs are rejected; ".." escapes are NOT rejected here — that check
// lives in safeAbsPath, which compares the resolved absolute path against
// rootReal. Splitting the check this way lets a rel path like
// `foo/../bar.go` resolve to `bar.go` (cleaned) without rejection.
func (r *pathResolver) canonRel(p string) (string, error) {
	rp := filepath.ToSlash(strings.TrimSpace(p))
	if rp == "" {
		return "", protocol.NewError(protocol.InvalidLLMOutput, "path is empty", nil)
	}
	rp = filepath.Clean(filepath.FromSlash(rp))
	rp = filepath.ToSlash(rp)
	if rp == "." {
		return "", protocol.NewError(protocol.InvalidLLMOutput, "path is invalid", map[string]any{"path": p})
	}
	return rp, nil
}

// ApplyAnyOps applies a mixed set of ops (replace_range, write_atomic, mkdir_all).
//
// Policy: all-or-nothing for validation (no writes on error). If validation succeeds
// and opts.DryRun=false, writes are applied in deterministic path order.
//
// Concurrency safety (H9 in audit ledger):
//   - applyMu serialises in-process callers so concurrent apply runs in the
//     same Orchestra process don't clobber each other's `.orchestra.bak`.
//   - acquireProjectLock takes an exclusive POSIX flock / Windows LockFileEx
//     on `<project>/.orchestra/apply.lock` so two SEPARATE Orchestra
//     processes (e.g. CLI + TUI core, two TUIs, CI parallel jobs) wait
//     on each other instead of racing the same files.
func ApplyAnyOps(root string, in []ops.AnyOp, opts ApplyOptions) (*ApplyResult, error) {
	applyMu.Lock()
	defer applyMu.Unlock()
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("root is empty")
	}
	if !opts.DryRun {
		// Only acquire the cross-process lock when we're actually going to
		// mutate disk. Dry-run callers (preview, plan) should never block.
		release, err := acquireProjectLock(root)
		if err != nil {
			return nil, fmt.Errorf("acquire project apply lock: %w", err)
		}
		defer release()
	}
	b, err := newApplyBatch(root)
	if err != nil {
		return nil, err
	}
	if err := b.collect(in); err != nil {
		return nil, err
	}
	if err := b.plan(); err != nil {
		return nil, err
	}
	result := b.preview()
	if opts.DryRun {
		return result, nil
	}
	if opts.Check != nil {
		if err := b.check(opts.Check); err != nil {
			return nil, err
		}
	}
	if err := b.revalidate(); err != nil {
		return nil, err
	}
	if err := b.applyMkdirs(); err != nil {
		return nil, err
	}
	if opts.Backup && opts.BackupSuffix != "" {
		if err := b.writeBackups(opts.BackupSuffix); err != nil {
			return nil, err
		}
	}
	if err := b.writeFiles(); err != nil {
		return nil, err
	}
	return result, nil
}

// applyBatch is one ApplyAnyOps run: the ops grouped by kind and canonical
// path, then the plan of every file they touch. Its methods are the phases,
// in the order ApplyAnyOps runs them; each validates what it takes and
// returns the first error, so nothing is written before every op has been
// checked.
type applyBatch struct {
	resolver *pathResolver
	rootReal string

	replaceByPath map[string][]ops.ReplaceRangeOp
	writeByPath   map[string]ops.WriteAtomicOp
	mkdirByPath   map[string]ops.MkdirAllOp

	plans map[string]*filePlan
	// paths is every planned file, sorted: the order of the preview, the
	// revalidation and the writes.
	paths []string
}

func newApplyBatch(root string) (*applyBatch, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("abs root: %w", err)
	}
	rootReal := rootAbs
	if rp, err := fsutil.RealPath(rootAbs); err == nil {
		rootReal = rp
	}
	return &applyBatch{
		resolver:      newPathResolver(rootAbs, rootReal),
		rootReal:      rootReal,
		replaceByPath: make(map[string][]ops.ReplaceRangeOp),
		writeByPath:   make(map[string]ops.WriteAtomicOp),
		mkdirByPath:   make(map[string]ops.MkdirAllOp),
		plans:         make(map[string]*filePlan),
	}, nil
}

// collect groups the ops by kind and canonical slash path (stable ordering
// later), validating each path against the workspace as it goes.
func (b *applyBatch) collect(in []ops.AnyOp) error {
	for _, anyOp := range in {
		opName := strings.TrimSpace(anyOp.Op)
		var err error
		switch opName {
		case ops.OpFileReplaceRange:
			if anyOp.ReplaceRange == nil {
				return protocol.NewError(protocol.InvalidLLMOutput, "missing replace_range payload", map[string]any{"op": opName})
			}
			err = b.collectReplaceRange(*anyOp.ReplaceRange)
		case ops.OpFileWriteAtomic:
			if anyOp.WriteAtomic == nil {
				return protocol.NewError(protocol.InvalidLLMOutput, "missing write_atomic payload", map[string]any{"op": opName})
			}
			err = b.collectWriteAtomic(*anyOp.WriteAtomic)
		case ops.OpFileMkdirAll:
			if anyOp.MkdirAll == nil {
				return protocol.NewError(protocol.InvalidLLMOutput, "missing mkdir_all payload", map[string]any{"op": opName})
			}
			err = b.collectMkdirAll(*anyOp.MkdirAll)
		default:
			if opName == "" {
				opName = "<empty>"
			}
			return protocol.NewError(protocol.InvalidLLMOutput, "unsupported op", map[string]any{"op": opName})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (b *applyBatch) collectReplaceRange(rr ops.ReplaceRangeOp) error {
	if rr.Op == "" {
		rr.Op = ops.OpFileReplaceRange
	}
	rel, err := b.resolver.canonRel(rr.Path)
	if err != nil {
		return err
	}
	rr.Path = rel
	if _, err := b.resolver.getAbs(rel); err != nil {
		return err
	}
	b.replaceByPath[rel] = append(b.replaceByPath[rel], rr)
	return nil
}

func (b *applyBatch) collectWriteAtomic(wa ops.WriteAtomicOp) error {
	if wa.Op == "" {
		wa.Op = ops.OpFileWriteAtomic
	}
	rel, err := b.resolver.canonRel(wa.Path)
	if err != nil {
		return err
	}
	wa.Path = rel
	if _, ok := b.replaceByPath[rel]; ok {
		return protocol.NewError(protocol.InvalidLLMOutput, "conflicting ops for same path", map[string]any{"path": rel})
	}
	if _, exists := b.writeByPath[rel]; exists {
		return protocol.NewError(protocol.InvalidLLMOutput, "duplicate write_atomic for path", map[string]any{"path": rel})
	}
	if _, err := b.resolver.getAbs(rel); err != nil {
		return err
	}
	b.writeByPath[rel] = wa
	return nil
}

func (b *applyBatch) collectMkdirAll(md ops.MkdirAllOp) error {
	if md.Op == "" {
		md.Op = ops.OpFileMkdirAll
	}
	rel, err := b.resolver.canonRel(md.Path)
	if err != nil {
		return err
	}
	md.Path = rel
	if _, err := b.resolver.getAbs(rel); err != nil {
		return err
	}
	// M16 in audit ledger: dedupe by canonical rel path BUT reject
	// conflicting Mode values for the same path. Previously last-
	// write-wins silently picked one Mode, hiding patch bugs that
	// emit the same directory with different perms.
	if existing, ok := b.mkdirByPath[rel]; ok && existing.Mode != 0 && md.Mode != 0 && existing.Mode != md.Mode {
		return protocol.NewError(protocol.InvalidLLMOutput,
			"conflicting mkdir_all mode for same path",
			map[string]any{"path": rel, "mode_a": existing.Mode, "mode_b": md.Mode})
	}
	b.mkdirByPath[rel] = md // dedupe by canonical rel path
	return nil
}

// loadPlan reads the file an op touches, once per file.
func (b *applyBatch) loadPlan(rel string) (*filePlan, error) {
	if fp, ok := b.plans[rel]; ok {
		return fp, nil
	}
	abs, err := b.resolver.getAbs(rel)
	if err != nil {
		return nil, err
	}

	st, statErr := os.Stat(abs)
	exists := false
	perm := os.FileMode(0644)
	var before []byte
	if statErr == nil {
		if st.IsDir() {
			return nil, protocol.NewError(protocol.InvalidLLMOutput, "path is a directory", map[string]any{"path": rel})
		}
		exists = true
		perm = st.Mode().Perm()
		bs, rerr := os.ReadFile(abs)
		if rerr != nil {
			return nil, fmt.Errorf("failed to read file %s: %w", rel, rerr)
		}
		before = bs
	} else if !os.IsNotExist(statErr) {
		return nil, fmt.Errorf("failed to stat file %s: %w", rel, statErr)
	}

	fp := &filePlan{
		rel:    rel,
		abs:    abs,
		exists: exists,
		perm:   perm,
		before: before,
		after:  append([]byte(nil), before...),
	}
	b.plans[rel] = fp
	return fp, nil
}

// plan computes every file's content after its ops: the replace_range edits,
// then the write_atomic writes with their conditions. Nothing touches disk.
func (b *applyBatch) plan() error {
	for rel, fileOps := range b.replaceByPath {
		fp, err := b.loadPlan(rel)
		if err != nil {
			return err
		}
		after, err := applyReplaceRangeOps(rel, fp.before, fileOps)
		if err != nil {
			return err
		}
		fp.after = after
	}
	for rel, wa := range b.writeByPath {
		fp, err := b.loadPlan(rel)
		if err != nil {
			return err
		}
		if wa.Conditions.MustNotExist && fp.exists {
			return protocol.NewError(protocol.AlreadyExists, "file already exists", map[string]any{
				"path": rel,
			})
		}
		actualHash := fsutil.ComputeSHA256(fp.before)
		if strings.TrimSpace(wa.Conditions.FileHash) != "" && strings.TrimSpace(wa.Conditions.FileHash) != actualHash {
			return protocol.NewError(protocol.StaleContent, "cannot apply op: file_hash mismatch", map[string]any{
				"path":          rel,
				"expected_hash": wa.Conditions.FileHash,
				"actual_hash":   actualHash,
			})
		}

		perm := fp.perm
		if wa.Mode != 0 {
			perm = os.FileMode(wa.Mode) & os.ModePerm
		} else if !fp.exists {
			perm = 0644
		}
		fp.perm = perm
		fp.after = []byte(wa.Content)
	}
	b.paths = make([]string, 0, len(b.plans))
	for p := range b.plans {
		b.paths = append(b.paths, p)
	}
	sort.Strings(b.paths)
	return nil
}

// preview is the result the caller reads: a diff per planned file and the
// files a write would change, in path order.
func (b *applyBatch) preview() *ApplyResult {
	result := &ApplyResult{
		Diffs:        make([]FileDiff, 0, len(b.paths)),
		ChangedFiles: make([]string, 0, len(b.paths)),
	}
	for _, rel := range b.paths {
		fp := b.plans[rel]
		// M11 + M12 in audit ledger: cap each side of the diff at 64 KiB
		// and refuse binary content (NUL byte in first 8 KiB). A 100 MB
		// file with a 1-line change otherwise produced 200 MB of strings
		// in the JSON-RPC response; a binary edit silently corrupted on
		// non-UTF8 byte sequences during JSON encoding. Mutations still
		// land on disk — the cap only affects the preview payload returned
		// to the caller.
		result.Diffs = append(result.Diffs, FileDiff{
			Path:   rel,
			Before: diffPreviewBytes(fp.before),
			After:  diffPreviewBytes(fp.after),
		})
		if planWrites(fp.exists, fp.before, fp.after) {
			result.ChangedFiles = append(result.ChangedFiles, rel)
		}
	}
	return result
}

// check asks fn about every file a write would change. It gives the whole
// texts, where the preview's are capped.
func (b *applyBatch) check(fn func(path, before, after string) error) error {
	for _, rel := range b.paths {
		fp := b.plans[rel]
		if !planWrites(fp.exists, fp.before, fp.after) {
			continue
		}
		if err := fn(rel, string(fp.before), string(fp.after)); err != nil {
			return err
		}
	}
	return nil
}

// revalidate re-reads every file about to be written and refuses the batch
// if one drifted since it was planned (TOCTOU, N2 in audit ledger).
//
// The cross-process apply lock (acquireProjectLock) keeps two Orchestra
// processes from racing each other, but a NON-Orchestra writer (vim, IDE
// auto-save, build tool) can mutate a file between loadPlan reading it and
// atomicWriteFile below. If we noticed that during planning (the file_hash
// checks), we'd already have returned StaleContent — but the planning read
// happened earlier, and the mutation could land in the gap. Re-hash each
// modified file right before we touch it and bail before any write if it has
// drifted.
func (b *applyBatch) revalidate() error {
	for _, rel := range b.paths {
		fp := b.plans[rel]
		if !planWrites(fp.exists, fp.before, fp.after) {
			// We're not going to write this file (no change planned), so
			// drift here doesn't matter.
			continue
		}
		current, statErr := os.ReadFile(fp.abs)
		switch {
		case statErr == nil:
			if !fp.exists {
				return protocol.NewError(protocol.StaleContent,
					"file created between plan and apply",
					map[string]any{"path": rel})
			}
			if fsutil.ComputeSHA256(current) != fsutil.ComputeSHA256(fp.before) {
				return protocol.NewError(protocol.StaleContent,
					"file changed between plan and apply",
					map[string]any{"path": rel})
			}
		case os.IsNotExist(statErr):
			if fp.exists {
				return protocol.NewError(protocol.StaleContent,
					"file deleted between plan and apply",
					map[string]any{"path": rel})
			}
		default:
			return fmt.Errorf("revalidate %s: %w", rel, statErr)
		}
	}
	return nil
}

// applyMkdirs creates the mkdir_all directories, sorted for determinism.
func (b *applyBatch) applyMkdirs() error {
	mkdirPaths := make([]string, 0, len(b.mkdirByPath))
	for p := range b.mkdirByPath {
		mkdirPaths = append(mkdirPaths, p)
	}
	sort.Strings(mkdirPaths)
	for _, rel := range mkdirPaths {
		md := b.mkdirByPath[rel]
		abs, err := b.resolver.getAbs(rel)
		if err != nil {
			return err
		}
		mode := os.FileMode(0755)
		if md.Mode != 0 {
			mode = os.FileMode(md.Mode) & os.ModePerm
		}
		if err := os.MkdirAll(abs, mode); err != nil {
			return fmt.Errorf("failed to create directory %s: %w", rel, err)
		}
		// Best-effort: ensure directory doesn't escape via symlink/junction.
		if realDir, err := fsutil.RealPath(abs); err == nil && !isWithinRoot(b.rootReal, realDir) {
			return protocol.NewError(protocol.PathTraversal, "path escapes workspace (via symlink/junction)", map[string]any{
				"path": rel,
			})
		}
	}
	return nil
}

// writeBackups keeps the pre-edit version of every file about to change,
// in parallel, before any main write.
//
// P4 in audit ledger (Sprint 6): backups were written sequentially on the
// hot path, one atomicWriteFile per file before each main write. For a 1-3
// file batch that was already fine; for larger batches the sync I/O
// accumulated. Backups are independent — a parallel fan-out (capped at 8 to
// avoid disk saturation) preserves the "backup-before-write" invariant
// without changing the main-write loop's determinism.
func (b *applyBatch) writeBackups(suffix string) error {
	var targets []backupSpec
	for _, rel := range b.paths {
		fp := b.plans[rel]
		if fp.exists && !bytes.Equal(fp.before, fp.after) {
			targets = append(targets, backupSpec{
				rel:  rel,
				abs:  fp.abs,
				data: fp.before,
				perm: fp.perm,
			})
		}
	}
	return writeBackupsParallel(targets, suffix, b.rootReal)
}

// writeFiles applies the planned writes in path order. Sequential because
// writes carry order-sensitive correctness (e.g. an mkdir preceding a file
// write within the same batch).
func (b *applyBatch) writeFiles() error {
	for _, rel := range b.paths {
		fp := b.plans[rel]
		if !planWrites(fp.exists, fp.before, fp.after) {
			continue
		}
		if err := atomicWriteFile(fp.abs, fp.after, fp.perm, b.rootReal); err != nil {
			return fmt.Errorf("failed to write file: %w", err)
		}
	}
	return nil
}

// planWrites reports whether a planned file has to be written to disk.
//
// Differing bytes are the ordinary case. The other one is a file that is not
// there yet: creating it empty leaves before and after both empty, so a plain
// bytes.Equal check skips the write — and the caller is told the write
// succeeded while nothing was created. That is what `write` with
// must_not_exist and no content did, reporting bytes_written 0 and success
// over a path that then read back as missing.
//
// Taking the parameters rather than a filePlan because filePlan is a
// function-local type inside ApplyAnyOps, as backupSpec below notes.
func planWrites(exists bool, before, after []byte) bool {
	if !exists {
		return true
	}
	return !bytes.Equal(before, after)
}

// backupSpec is the minimum data writeBackupsParallel needs from a
// filePlan. Decoupled because filePlan is a function-local type inside
// ApplyAnyOps and writeBackupsParallel is a package-level helper.
type backupSpec struct {
	rel  string
	abs  string
	data []byte
	perm os.FileMode
}

// writeBackupsParallel fans out atomic backup writes with bounded
// concurrency. Returns the first error from any worker (subsequent
// errors are silently dropped — the caller bails on the first anyway).
// Order-of-backup doesn't affect correctness because each backup is
// independent.
func writeBackupsParallel(targets []backupSpec, suffix, rootReal string) error {
	if len(targets) == 0 {
		return nil
	}
	if len(targets) == 1 {
		// Fast path: avoid goroutine overhead for the common case.
		fp := targets[0]
		if err := atomicWriteFile(fp.abs+suffix, fp.data, fp.perm, rootReal); err != nil {
			return fmt.Errorf("failed to create backup: %w", err)
		}
		return nil
	}
	const maxParallel = 8
	workers := len(targets)
	if workers > maxParallel {
		workers = maxParallel
	}
	jobs := make(chan backupSpec, len(targets))
	for _, fp := range targets {
		jobs <- fp
	}
	close(jobs)

	var (
		wg      sync.WaitGroup
		firstMu sync.Mutex
		first   error
	)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for fp := range jobs {
				firstMu.Lock()
				had := first != nil
				firstMu.Unlock()
				if had {
					return // sibling already failed — stop early
				}
				if werr := atomicWriteFile(fp.abs+suffix, fp.data, fp.perm, rootReal); werr != nil {
					firstMu.Lock()
					if first == nil {
						first = fmt.Errorf("failed to create backup for %s: %w", fp.rel, werr)
					}
					firstMu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	return first
}

func applyReplaceRangeOps(relPath string, before []byte, fileOps []ops.ReplaceRangeOp) ([]byte, error) {
	baseHash := fsutil.ComputeSHA256(before)

	// Apply from bottom to top so earlier edits don't shift later ranges.
	sort.Slice(fileOps, func(i, j int) bool {
		a := fileOps[i].Range.Start
		b := fileOps[j].Range.Start
		if a.Line != b.Line {
			return a.Line > b.Line
		}
		return a.Col > b.Col
	})

	after := append([]byte(nil), before...)

	for _, op := range fileOps {
		if op.Op == "" {
			op.Op = ops.OpFileReplaceRange
		}
		if op.Op != ops.OpFileReplaceRange {
			return nil, protocol.NewError(protocol.InvalidLLMOutput, "unsupported op", map[string]any{
				"op":   op.Op,
				"path": relPath,
			})
		}
		if strings.TrimSpace(op.Path) == "" {
			return nil, protocol.NewError(protocol.InvalidLLMOutput, "op.path is empty", nil)
		}
		if op.Range.Start.Line < 0 || op.Range.Start.Col < 0 || op.Range.End.Line < 0 || op.Range.End.Col < 0 {
			return nil, protocol.NewError(protocol.InvalidLLMOutput, "range must be non-negative", map[string]any{
				"path":  relPath,
				"range": op.Range,
			})
		}

		// If the caller provided a file_hash condition, enforce it strictly.
		// This makes --from-plan deterministic and prevents applying to a changed file.
		if strings.TrimSpace(op.Conditions.FileHash) != "" && strings.TrimSpace(op.Conditions.FileHash) != baseHash {
			return nil, staleContentErr(relPath, op, baseHash, "file_hash mismatch")
		}

		allowFuzzy := op.Conditions.AllowFuzzy
		fuzzyWindow := op.Conditions.FuzzyWindow
		if allowFuzzy && fuzzyWindow <= 0 {
			fuzzyWindow = 2
		}

		startOff, endOff, err := offsetsForRange(after, op.Range)
		if err == nil && startOff <= endOff {
			// Strict check first.
			if bytes.Equal(after[startOff:endOff], []byte(op.Expected)) {
				after = replaceBytes(after, startOff, endOff, []byte(op.Replacement))
				continue
			}
		}

		// Strict failed (range mismatch/out of bounds). Try fuzzy if allowed.
		if allowFuzzy {
			matchStart, matchEnd, matches, findErr := fuzzyFindInWindow(after, op.Expected, op.Range.Start.Line, fuzzyWindow)
			if findErr != nil {
				return nil, staleContentErr(relPath, op, baseHash, findErr.Error())
			}
			if matches == 0 {
				return nil, staleContentErr(relPath, op, baseHash, "fuzzy match not found")
			}
			if matches > 1 {
				return nil, protocol.NewError(protocol.AmbiguousMatch, "fuzzy match ambiguous", map[string]any{
					"path":     relPath,
					"matches":  matches,
					"window":   fuzzyWindow,
					"expected": preview(op.Expected, 200),
				})
			}
			after = replaceBytes(after, matchStart, matchEnd, []byte(op.Replacement))
			continue
		}

		return nil, staleContentErr(relPath, op, baseHash, "strict match failed (and fuzzy disabled)")
	}

	return after, nil
}

func safeAbsPath(rootAbs, rootReal, relPath string) (string, error) {
	// S5 in audit ledger (Sprint 6): lexical validation (empty / "." /
	// "..") is shared with resolver via internal/relpath. Symlink/junction
	// checks below stay here — they need rootAbs/rootReal context that
	// relpath doesn't know about.
	rp, perr := relpath.Normalize(relPath)
	if perr != nil {
		return "", perr
	}
	abs := filepath.Join(rootAbs, filepath.FromSlash(rp))
	abs = filepath.Clean(abs)

	// Defensive lexical recheck after filepath.Join — Windows drive-letter
	// shenanigans (`C:foo.go`) can sneak past relpath.Normalize because
	// Clean alone doesn't detect them.
	rel, err := filepath.Rel(rootAbs, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", protocol.NewError(protocol.PathTraversal, "path escapes workspace", map[string]any{
			"path": relPath,
		})
	}

	// Symlink/junction escape protection: validate the deepest existing parent directory.
	dir := filepath.Dir(abs)
	if realDir, ok, rerr := evalDeepestExistingDir(dir); rerr != nil {
		return "", protocol.NewError(protocol.PathTraversal, "cannot resolve path (symlink/junction)", map[string]any{
			"path":  relPath,
			"error": rerr.Error(),
		})
	} else if ok {
		if !isWithinRoot(rootReal, realDir) {
			return "", protocol.NewError(protocol.PathTraversal, "path escapes workspace (via symlink/junction)", map[string]any{
				"path": relPath,
			})
		}
		if len(realDir) >= len(rootReal) && fsutil.IsGitPath(realDir[len(rootReal):]) {
			return "", gitPathErr(relPath)
		}
	}
	if fsutil.IsGitPath(rp) {
		return "", gitPathErr(relPath)
	}

	// Refuse to write to symlink files (atomic rename would replace the symlink itself).
	if fi, err := os.Lstat(abs); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return "", protocol.NewError(protocol.PathTraversal, "path is a symlink", map[string]any{
				"path": relPath,
			})
		}
	}
	return abs, nil
}

// gitPathErr refuses an op under .git: a hook or a config written there runs
// with the next git command (fsutil.IsGitPath).
func gitPathErr(relPath string) error {
	return protocol.NewError(protocol.InvalidParams, "refusing "+relPath+": it is git's own store", map[string]any{
		"path": relPath, "reason": "git directory",
	})
}

func evalDeepestExistingDir(dir string) (real string, ok bool, _ error) {
	d := filepath.Clean(dir)
	for {
		st, err := os.Stat(d)
		if err == nil && st.IsDir() {
			rd, err := fsutil.RealPath(d)
			if err != nil {
				return "", false, err
			}
			return rd, true, nil
		}
		parent := filepath.Dir(d)
		if parent == d || parent == "." || parent == string(os.PathSeparator) {
			return "", false, nil
		}
		d = parent
	}
}

// isWithinRoot checks if targetAbs is within rootAbs using realpath comparison.
// On Windows, handles case-insensitive comparison, extended paths (\\?\ prefix),
// and 8.3 short names (RealPath expands KORSUN~1 → KorsunAndrii).
func isWithinRoot(rootAbs, targetAbs string) bool {
	// Expand junctions/symlinks/8.3 names when the path exists. Callers often
	// pass a non-eval'd root (e.g. t.TempDir()) while the target side has
	// already been resolved — without this, Windows short-path roots
	// falsely fail the containment check.
	if rp, err := fsutil.RealPath(rootAbs); err == nil {
		rootAbs = rp
	}
	if tp, err := fsutil.RealPath(targetAbs); err == nil {
		targetAbs = tp
	}

	// Normalize both paths
	r := filepath.Clean(rootAbs)
	t := filepath.Clean(targetAbs)

	// Handle Windows extended paths (\\?\ prefix)
	if runtime.GOOS == "windows" {
		// Remove \\?\ prefix if present for comparison
		r = strings.TrimPrefix(r, `\\?\`)
		t = strings.TrimPrefix(t, `\\?\`)
		// Case-insensitive comparison on Windows
		r = strings.ToLower(r)
		t = strings.ToLower(t)
	}

	// Exact match
	if r == t {
		return true
	}

	// Ensure root ends with separator for prefix check
	sep := string(os.PathSeparator)
	if !strings.HasSuffix(r, sep) {
		r += sep
	}

	// Check if target starts with root + separator
	// This prevents false positives like "C:\repo2" matching "C:\repo"
	return strings.HasPrefix(t, r)
}

func atomicWriteFile(path string, data []byte, perm os.FileMode, rootReal string) error {
	dir := filepath.Dir(path)

	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}
	// Best-effort TOCTOU mitigation: after mkdir, ensure the real directory stays within root.
	if strings.TrimSpace(rootReal) != "" {
		if realDir, err := fsutil.RealPath(dir); err == nil && !isWithinRoot(rootReal, realDir) {
			return protocol.NewError(protocol.PathTraversal, "path escapes workspace (via symlink/junction)", map[string]any{
				"path": filepath.ToSlash(path),
			})
		}
	}

	// The write itself is the one every Orchestra artifact uses: temp file
	// in the same directory, fsync, rename with a retry for Windows sharing
	// violations, and an in-place overwrite as the last resort so the target
	// never goes missing (H9). Backup (.orchestra.bak) was already written
	// in ApplyAnyOps for any pre-existing file.
	return fsutil.AtomicWriteFile(path, data, perm)
}

func staleContentErr(path string, op ops.ReplaceRangeOp, actualHash string, reason string) error {
	return protocol.NewError(protocol.StaleContent, "cannot apply op: "+reason, map[string]any{
		"path":          path,
		"expected_hash": op.Conditions.FileHash,
		"actual_hash":   actualHash,
		"range":         op.Range,
		"expected":      preview(op.Expected, 200),
	})
}

func preview(s string, max int) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "\n...(truncated)"
}

// diffPreviewSize caps each side of a FileDiff. 64 KiB is enough to show a
// few hundred lines of context — anything beyond is noise on the wire.
const diffPreviewSize = 64 * 1024

// diffPreviewBytes converts raw file bytes to a JSON-safe preview string
// for FileDiff. Binary files (NUL byte in first 8 KiB) are reported as a
// placeholder so a downstream JSON encoder doesn't choke on non-UTF8
// bytes. M11 + M12 in audit ledger.
func diffPreviewBytes(b []byte) string {
	sniff := 8 * 1024
	if sniff > len(b) {
		sniff = len(b)
	}
	for i := 0; i < sniff; i++ {
		if b[i] == 0 {
			return "<binary file omitted from diff preview>"
		}
	}
	if len(b) <= diffPreviewSize {
		return string(b)
	}
	return string(b[:diffPreviewSize]) + "\n...(truncated; full file written to disk)"
}

func replaceBytes(in []byte, start, end int, replacement []byte) []byte {
	out := make([]byte, 0, len(in)-max(0, end-start)+len(replacement))
	out = append(out, in[:start]...)
	out = append(out, replacement...)
	out = append(out, in[end:]...)
	return out
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func offsetsForRange(content []byte, r ops.Range) (start, end int, _ error) {
	lineStarts := computeLineStarts(content)
	start, err := offsetForPos(lineStarts, content, r.Start)
	if err != nil {
		return 0, 0, err
	}
	end, err = offsetForPos(lineStarts, content, r.End)
	if err != nil {
		return 0, 0, err
	}
	if end < start {
		return 0, 0, fmt.Errorf("range end precedes start")
	}
	return start, end, nil
}

func computeLineStarts(content []byte) []int {
	// lineStarts contains the byte offset for each line start.
	// line 0 always starts at offset 0, even for empty file.
	starts := make([]int, 0, 64)
	starts = append(starts, 0)
	for i := 0; i < len(content); i++ {
		if content[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func offsetForPos(lineStarts []int, content []byte, p ops.Position) (int, error) {
	if p.Line < 0 || p.Col < 0 {
		return 0, fmt.Errorf("negative position")
	}
	if p.Line >= len(lineStarts) {
		return 0, fmt.Errorf("line out of range")
	}
	lineStart := lineStarts[p.Line]

	// Find line end (exclusive, without '\n').
	lineEnd := len(content)
	if p.Line+1 < len(lineStarts) {
		// next line start - 1 is '\n' (or EOF)
		lineEnd = lineStarts[p.Line+1] - 1
		if lineEnd < lineStart {
			lineEnd = lineStart
		}
	}
	lineLen := lineEnd - lineStart
	if p.Col > lineLen {
		return 0, fmt.Errorf("col out of range")
	}
	return lineStart + p.Col, nil
}

func fuzzyFindInWindow(content []byte, expected string, startLine int, window int) (matchStart, matchEnd, matches int, _ error) {
	if window < 0 {
		return 0, 0, 0, fmt.Errorf("invalid fuzzy window")
	}

	lineStarts := computeLineStarts(content)
	if len(lineStarts) == 0 {
		lineStarts = []int{0}
	}
	if startLine < 0 {
		startLine = 0
	}
	if startLine >= len(lineStarts) {
		startLine = len(lineStarts) - 1
	}

	startL := startLine - window
	if startL < 0 {
		startL = 0
	}
	endL := startLine + window
	if endL >= len(lineStarts) {
		endL = len(lineStarts) - 1
	}

	winStart := lineStarts[startL]
	// endL is inclusive; take start offset of line endL+1 as the end, or EOF.
	winEnd := len(content)
	if endL+1 < len(lineStarts) {
		winEnd = lineStarts[endL+1]
	}
	if winEnd < winStart {
		winEnd = winStart
	}

	hay := content[winStart:winEnd]
	needle := []byte(expected)

	// Count occurrences (up to 2).
	idx := 0
	for {
		j := bytes.Index(hay[idx:], needle)
		if j < 0 {
			break
		}
		matches++
		if matches > 1 {
			return 0, 0, matches, nil
		}
		matchStart = winStart + idx + j
		matchEnd = matchStart + len(needle)
		idx = idx + j + max(1, len(needle))
	}

	return matchStart, matchEnd, matches, nil
}
