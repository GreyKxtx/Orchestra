package memory

import (
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/orchestra/orchestra/internal/lessons"
	"github.com/orchestra/orchestra/internal/projectdoc"
	"github.com/orchestra/orchestra/patch/fsutil"
)

// FallbackNames lists the project-instruction filenames Orchestra reads, in
// priority order (ORCHESTRA.md first). Exported so `orchestra init` can
// check whether one already exists before writing a stub — ORCHESTRA.md
// wins this fallback at runtime, so an empty stub over a real AGENTS.md
// would shadow it instead of adding to it.
var FallbackNames = append([]string(nil), orchestraFallbackNames...)

// FindProjectInstructions returns the content and filename of the first
// candidate among FallbackNames in dir that has something to say, or ("", "")
// when none has: an empty project document does not hide the next file.
func FindProjectInstructions(dir string) (content, name string) {
	return readOrchestraFile(dir, dir)
}

// orchestraFallbackNames is the candidate chain for project instructions,
// checked in order. Most repos already carry one of these for another
// agent by the time Orchestra shows up; ignoring it means starting blind
// on a repo that already has guidance — the field-run demo project had
// none of ORCHESTRA.md and got no project memory at all as a result.
var orchestraFallbackNames = []string{"ORCHESTRA.md", "AGENTS.md", "CLAUDE.md", ".cursorrules"}

// localOrchestraFile is a personal, gitignored overlay (`orchestra init`
// adds it to .gitignore) — "my" rules layered onto the team's project
// instructions, the same relationship CLAUDE.local.md has to CLAUDE.md.
const localOrchestraFile = "ORCHESTRA.local.md"

// readOrchestraFile returns the content and filename of the first existing,
// non-empty candidate in dir, with ORCHESTRA.local.md (if present) appended,
// or ("", "") when nothing at all exists. root is the project's root, of which
// dir may be a subfolder: the files in dir, and what they @import, are read
// only if they resolve inside it.
func readOrchestraFile(dir, root string) (content, name string) {
	if raw, n := teamFile(dir, root); raw != "" {
		return appendLocalOrchestra(dir, root, projectdoc.ExpandImports(raw, dir, root)), n
	}
	// No team file at all — a personal ORCHESTRA.local.md still counts as
	// project instructions instead of being silently dropped on a repo that
	// doesn't (yet) have a shared one.
	if local := readLocalOrchestra(dir, root); local != "" {
		return local, localOrchestraFile
	}
	return "", ""
}

// readLocalOrchestra returns ORCHESTRA.local.md's trimmed content (with its
// own @import lines expanded), or "".
func readLocalOrchestra(dir, root string) string {
	data, err := fsutil.ReadInWorkspace(root, filepath.Join(dir, localOrchestraFile))
	if err != nil {
		return ""
	}
	raw := projectdoc.Instructions(string(data))
	if raw == "" {
		return ""
	}
	return projectdoc.ExpandImports(raw, dir, root)
}

// appendLocalOrchestra layers ORCHESTRA.local.md onto raw, when present.
func appendLocalOrchestra(dir, root, raw string) string {
	local := readLocalOrchestra(dir, root)
	if local == "" {
		return raw
	}
	return raw + "\n\n" + local
}

// orchestraFileName reports which file backs the orchestra layer in the
// workspace root — "ORCHESTRA.md" unless a fallback is what's actually
// there, so List()/Read() can tell the operator which file is really
// feeding the agent instead of always naming the one that may not exist.
func (s *Store) orchestraFileName() string {
	if s.workspaceRoot == "" {
		return "ORCHESTRA.md"
	}
	if _, name := readOrchestraFile(s.workspaceRoot, s.workspaceRoot); name != "" {
		return name
	}
	return "ORCHESTRA.md"
}

func (s *Store) readLayerRaw(layer string) string {
	switch layer {
	case layerOrchestra:
		if s.workspaceRoot == "" {
			return ""
		}
		content, _ := readOrchestraFile(s.workspaceRoot, s.workspaceRoot)
		return content
	case layerUserOrchestra:
		// Deliberately NOT gated on cfg.GlobalEnabled. That switch governs the
		// agent's global *memory*; these are the user's instructions, and
		// someone who turned off the agent's global notes still means their own
		// standing rules to apply.
		dir, ok := userOrchestraDir()
		if !ok {
			return ""
		}
		data, err := os.ReadFile(filepath.Join(dir, "ORCHESTRA.md"))
		if err != nil {
			return ""
		}
		raw := projectdoc.Instructions(string(data))
		if raw == "" {
			return ""
		}
		// @import lines resolve against the file's own directory, the same way
		// they do for a project's ORCHESTRA.md, and stay in that directory.
		return projectdoc.ExpandImportsWithin(raw, dir, dir, "~/.orchestra")
	case layerGlobal:
		if !s.cfg.GlobalEnabled {
			return ""
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		data, err := os.ReadFile(filepath.Join(home, ".orchestra", "memory.md"))
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(data))
	default:
		return ""
	}
}

// userOrchestraDir returns ~/.orchestra, or ok=false when there is no
// resolvable home directory (a service account, a stripped container).
func userOrchestraDir() (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", false
	}
	return filepath.Join(home, ".orchestra"), true
}

func (s *Store) List() []LayerSummary {
	var out []LayerSummary
	if raw := s.readLayerRaw(layerUserOrchestra); raw != "" {
		path := "~/.orchestra/ORCHESTRA.md"
		out = append(out, LayerSummary{
			Layer: layerUserOrchestra, Path: path, Bytes: len(raw),
			Preview: preview(raw, 120),
		})
	}
	if raw := s.readLayerRaw(layerOrchestra); raw != "" {
		out = append(out, LayerSummary{
			Layer: layerOrchestra, Path: s.orchestraFileName(), Bytes: len(raw),
			Preview: preview(raw, 120),
		})
	}
	if s.cfg.SessionEnabled && s.sessionID != "" {
		if raw := s.readSessionFile(0); raw != "" {
			out = append(out, LayerSummary{
				Layer: layerSession, Path: relPath(s.sessionFilePath(), s.workspaceRoot),
				Bytes: len(raw), Preview: preview(raw, 120),
			})
		}
	}
	memDir := filepath.Join(s.workspaceRoot, ".orchestra", "memory")
	if entries, err := os.ReadDir(memDir); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			f := filepath.Join(memDir, e.Name())
			data, err := fsutil.ReadInWorkspace(s.workspaceRoot, f)
			if err != nil {
				continue
			}
			raw := strings.TrimSpace(string(data))
			if raw == "" {
				continue
			}
			out = append(out, LayerSummary{
				Layer: layerRepo, Path: relPath(f, s.workspaceRoot),
				Bytes: len(raw), Preview: preview(raw, 120),
			})
		}
	}
	if entries, err := os.ReadDir(filepath.Join(s.workspaceRoot, filepath.FromSlash(lessons.RelDir))); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			f := filepath.Join(s.workspaceRoot, filepath.FromSlash(lessons.RelDir), e.Name())
			data, err := fsutil.ReadInWorkspace(s.workspaceRoot, f)
			if err != nil {
				continue
			}
			raw := strings.TrimSpace(string(data))
			if raw == "" {
				continue
			}
			out = append(out, LayerSummary{
				Layer: layerLessons, Path: relPath(f, s.workspaceRoot),
				Bytes: len(raw), Preview: preview(raw, 120),
			})
		}
	}
	if s.cfg.GlobalEnabled {
		if raw := s.readLayerRaw(layerGlobal); raw != "" {
			out = append(out, LayerSummary{
				Layer: layerGlobal, Path: "~/.orchestra/memory.md",
				Bytes: len(raw), Preview: preview(raw, 120),
			})
		}
	}
	return out
}

// Read loads memory by layer or path. Empty layer+path lists all layers (metadata only).
func (s *Store) Read(layer, path string, maxBytes int) ReadResult {
	layer = strings.ToLower(strings.TrimSpace(layer))
	path = strings.TrimSpace(path)
	if maxBytes <= 0 {
		maxBytes = s.cfg.InjectBytes()
	}

	if layer == "" && path == "" {
		return ReadResult{Entries: s.List()}
	}

	if path != "" {
		content, resolvedLayer, err := s.readByPath(path, maxBytes)
		if err != nil {
			return ReadResult{Content: "error: " + err.Error()}
		}
		truncated := len(content) >= maxBytes || strings.HasSuffix(content, truncationMarker)
		return ReadResult{Layer: resolvedLayer, Path: path, Content: content, Truncated: truncated}
	}

	switch layer {
	case layerUserOrchestra, "user":
		raw := s.sliceLayer(layerUserOrchestra, maxBytes)
		return ReadResult{Layer: layerUserOrchestra, Path: "~/.orchestra/ORCHESTRA.md",
			Content: raw, Truncated: strings.HasSuffix(raw, truncationMarker)}
	case layerOrchestra, "project":
		raw := s.sliceLayer(layerOrchestra, maxBytes)
		return ReadResult{Layer: layerOrchestra, Path: s.orchestraFileName(), Content: raw, Truncated: strings.HasSuffix(raw, truncationMarker)}
	case layerSession:
		if s.sessionID == "" {
			return ReadResult{Content: "no active session_id"}
		}
		raw := s.readSessionFile(maxBytes)
		return ReadResult{Layer: layerSession, Path: relPath(s.sessionFilePath(), s.workspaceRoot), Content: raw}
	case layerRepo:
		raw := s.sliceRepoMemory(maxBytes, true)
		return ReadResult{Layer: layerRepo, Path: ".orchestra/memory/", Content: raw, Truncated: len(raw) >= maxBytes}
	case layerLessons:
		raw := s.sliceLessonsMemory(maxBytes)
		rel := filepath.ToSlash(lessons.RelDir) + "/"
		return ReadResult{Layer: layerLessons, Path: rel, Content: raw, Truncated: len(raw) >= maxBytes}
	case layerGlobal:
		raw := s.sliceLayer(layerGlobal, maxBytes)
		return ReadResult{Layer: layerGlobal, Path: "~/.orchestra/memory.md", Content: raw}
	case "all":
		// The escape hatch hybrid points the model at: always every layer.
		return ReadResult{Content: s.tieredInject(maxBytes, injectScope{global: true, repoFiles: true, project: true}), Truncated: true}
	default:
		return ReadResult{Content: fmt.Sprintf("unknown layer %q (want orchestra-user|orchestra|session|repo|lessons|global|all)", layer)}
	}
}

func (s *Store) sliceLessonsMemory(maxBytes int) string {
	if maxBytes <= 0 || s.workspaceRoot == "" {
		return ""
	}
	dir := filepath.Join(s.workspaceRoot, filepath.FromSlash(lessons.RelDir))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	var parts []string
	remaining := maxBytes
	for _, name := range names {
		dept := strings.TrimSuffix(name, ".md")
		chunk := lessons.Tail(s.workspaceRoot, dept, remaining)
		if chunk == "" {
			continue
		}
		parts = append(parts, chunk)
		remaining -= len(chunk)
		if remaining <= 0 {
			break
		}
	}
	return strings.Join(parts, "\n\n")
}

func (s *Store) readByPath(path string, maxBytes int) (content, layer string, err error) {
	path = filepath.ToSlash(path)
	switch {
	case path == "ORCHESTRA.md" || path == "AGENTS.md" || path == "CLAUDE.md" || path == ".cursorrules" || path == localOrchestraFile:
		layer = layerOrchestra
		content = s.sliceLayer(layerOrchestra, maxBytes)
	case strings.HasPrefix(path, ".orchestra/memory/"):
		abs, pathErr := s.memoryFilePath(path)
		if pathErr != nil {
			return "", "", pathErr
		}
		if strings.HasPrefix(path, lessons.RelDir+"/") {
			data, readErr := os.ReadFile(abs)
			if readErr != nil {
				return "", layerLessons, readErr
			}
			layer = layerLessons
			content = strings.TrimSpace(string(data))
			if len(content) > maxBytes {
				content = tailBytes(content, maxBytes)
			}
			break
		}
		data, readErr := os.ReadFile(abs)
		if readErr != nil {
			return "", layerRepo, readErr
		}
		layer = layerRepo
		content = strings.TrimSpace(string(data))
		if len(content) > maxBytes {
			content = tailBytes(content, maxBytes)
		}
	case path == "~/.orchestra/memory.md":
		layer = layerGlobal
		content = s.sliceLayer(layerGlobal, maxBytes)
	default:
		return "", "", fmt.Errorf("path not in memory store: %s", path)
	}
	return content, layer, nil
}

// memoryFilePath resolves a workspace-relative path that names a file under
// .orchestra/memory/ and refuses one that leaves that directory. The prefix
// used to be checked on the raw string while filepath.Join resolved "..", so
// ".orchestra/memory/../../../<anything>" read any file on disk into the
// model's context — past the workspace containment and the credential-file
// refusal every other tool goes through.
func (s *Store) memoryFilePath(rel string) (string, error) {
	if s.workspaceRoot == "" {
		return "", fmt.Errorf("memory store has no workspace")
	}
	if pathpkg.Clean(rel) != rel || strings.Contains("/"+rel+"/", "/../") ||
		!strings.HasPrefix(rel, memoryRelDir+"/") {
		return "", fmt.Errorf("path not in memory store: %s", rel)
	}
	abs, _, err := fsutil.ResolveInWorkspace(s.workspaceRoot, rel)
	if err != nil {
		return "", fmt.Errorf("path not in memory store: %w", err)
	}
	if _, err := os.Lstat(abs); err != nil {
		return "", err
	}
	// Symlinks inside the memory directory must not lead out of it.
	memDir := filepath.Join(s.workspaceRoot, filepath.FromSlash(memoryRelDir))
	realDir, realAbs := memDir, abs
	if r, err := fsutil.RealPath(memDir); err == nil {
		realDir = r
	}
	if r, err := fsutil.RealPath(abs); err == nil {
		realAbs = r
	}
	inside, err := filepath.Rel(realDir, realAbs)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) || filepath.IsAbs(inside) {
		return "", fmt.Errorf("path not in memory store: %s", rel)
	}
	return abs, nil
}

// memoryRelDir is the workspace-relative directory memory_read may read from.
const memoryRelDir = ".orchestra/memory"
