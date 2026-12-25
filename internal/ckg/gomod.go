package ckg

import (
	"bufio"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// ParseModulePath reads go.mod from rootDir and returns the module path.
// Returns ("", nil) if go.mod is missing (workspace is not a Go module).
// Comments and blank lines are skipped; only the first `module ...` directive is honoured.
func ParseModulePath(rootDir string) (string, error) {
	f, err := os.Open(filepath.Join(rootDir, "go.mod"))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	defer f.Close()
	return parseModuleDirective(f)
}

func parseModuleDirective(r io.Reader) (string, error) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "module ") {
			line, _, _ = strings.Cut(line, "//")
			mod := strings.TrimSpace(strings.TrimPrefix(line, "module"))
			mod = strings.Trim(mod, `"`)
			return mod, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", nil
}

// goModules knows which Go module each directory of a workspace belongs to:
// the one of the nearest go.mod at or above it. A repository's module is often
// not at its root, and a go.work puts several side by side; a file named by
// another module than its own has symbols no call to them finds, since calls
// go by import path.
type goModules struct {
	root string

	mu sync.Mutex
	// own is the module path each directory's own go.mod declares, "" when it
	// has none. Filled on demand.
	own map[string]string
}

func newGoModules(root string) *goModules {
	return &goModules{root: root, own: map[string]string{}}
}

// reset forgets what was read: a go.mod may have come, gone or changed.
func (m *goModules) reset() {
	m.mu.Lock()
	m.own = map[string]string{}
	m.mu.Unlock()
}

// listed tells the modules what a walk found in a directory: most have no
// go.mod, and the disk need not be asked for one.
func (m *goModules) listed(dir string, entries []fs.DirEntry) {
	for _, e := range entries {
		if e.Name() == "go.mod" {
			return
		}
	}
	m.mu.Lock()
	m.own[dir] = ""
	m.mu.Unlock()
}

// of is the module dir belongs to and the directory that module is rooted at,
// both paths under the workspace; "", "" outside any module. staged are module
// paths by directory from go.mod files not on disk yet, which come first: ""
// where the one on disk is gone, or declares nothing any more.
func (m *goModules) of(dir string, staged map[string]string) (path, moduleDir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for {
		p, known := staged[dir]
		if !known {
			p, known = m.own[dir]
		}
		if !known {
			// One that cannot be read declares nothing we know of.
			p = m.declared(dir)
			m.own[dir] = p
		}
		if p != "" || dir == "" {
			return p, dir
		}
		dir = parentDir(dir)
	}
}

// declared is the module the go.mod in dir names, "" without one. A link that
// leads out of the project is no go.mod of it, and is not opened.
func (m *goModules) declared(dir string) string {
	at := filepath.Join(m.root, filepath.FromSlash(dir))
	file := filepath.Join(at, "go.mod")
	if fi, err := os.Lstat(file); err != nil {
		return ""
	} else if !fi.Mode().IsRegular() {
		if _, _, err := fsutil.ResolveInWorkspace(m.root, file); err != nil {
			return ""
		}
	}
	p, _ := ParseModulePath(at)
	return p
}

// ParseCrateName reads Cargo.toml from rootDir and returns the crate package name.
// Returns ("", nil) if Cargo.toml is missing.
func ParseCrateName(rootDir string) (string, error) {
	f, err := os.Open(filepath.Join(rootDir, "Cargo.toml"))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	inPackage := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			inPackage = line == "[package]"
			continue
		}
		if inPackage && strings.HasPrefix(line, "name") {
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				name := strings.TrimSpace(parts[1])
				name = strings.Trim(name, `"'`)
				return name, nil
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", nil
}
