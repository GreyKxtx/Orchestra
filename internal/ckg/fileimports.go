package ckg

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/orchestra/orchestra/patch/fsutil"
)

// What FileImports and UnitImports answer beside the states of ImportLinks.
const (
	// ImportUnknown is about a whole file: it may import more than the links
	// beside this one say. Its text does not parse cleanly, or the graph does
	// not hold the text the disk has. No Raw, no Line, no Target.
	ImportUnknown ImportState = "unknown"
	// ImportUnsupported is about a whole file: imports are not read in its
	// language. No Raw, no Line, no Target.
	ImportUnsupported ImportState = "unsupported"
	// ImportUndecided is an import that may be somebody else's library or a
	// module of this project that is not there yet, and then Target is where that
	// one would be; or one that has several places here, and then there is no
	// Target.
	ImportUndecided ImportState = "undecided"
	// ImportSettingsPending is an import that a settings file may lead somewhere,
	// while that file is broken, or is a tsconfig.json, jsconfig.json or
	// package.json of which the texts have another version than the disk.
	// Settings is that file. No Target.
	ImportSettingsPending ImportState = "settings_pending"
)

// ErrImportsUnavailable: the graph is being built or written, was never built
// or only in part, or cannot be read. It says nothing about the imports.
var ErrImportsUnavailable = errors.New("the graph cannot answer about imports now")

func unavailable(err error) error { return fmt.Errorf("%w: %w", ErrImportsUnavailable, err) }

// importsRetry is how long a held lock is left alone between two attempts.
const importsRetry = 2 * time.Millisecond

// FileImports parses the given texts and resolves their imports against the
// graph's files and the texts themselves, which stand for the files of their
// paths. From the disk it reads settings only (go.mod, go.work, tsconfig.json,
// package.json), and it writes nothing. A go.mod or go.work among the texts
// stands for the disk's, an empty one for one that is gone; for the other
// settings see ImportSettingsPending. A file that is Gone leads nowhere and has
// no imports, whatever its Content.
//
// The links come in the order of the texts, a file's ImportUnknown after its
// others. A text without a link has no imports.
//
// An import meant for this project that leads to nothing yet is
// ImportUnresolved, and unlike in ImportLinks it has a Target when its place
// can be told: the package's folder in Go, elsewhere the path as the import
// gives it, which often lacks the extension. Without a Target nobody knows the
// place, as of "@/x" with no setting for it.
//
// A path that leads out of the project is an error, and then nothing is
// answered. It waits for the graph until ctx ends and then gives
// ErrImportsUnavailable; what it finds is only as fresh as the last refresh.
// Not to be called under a context of OverlayContext.
func (o *Orchestrator) FileImports(ctx context.Context, files []StagedFile) ([]ImportLink, error) {
	return o.FileImportsAmong(ctx, files, nil)
}

// FileImportsAmong is FileImports for a few files of a tree that differs from
// the graph's in others too. The others are there, or Gone, and nothing is said
// of their imports: only of a settings file does the Content matter. A path
// that leads out of the project is passed over among them.
func (o *Orchestrator) FileImportsAmong(ctx context.Context, files, others []StagedFile) ([]ImportLink, error) {
	if o == nil || o.store == nil {
		return nil, unavailable(errStoreClosed)
	}
	texts := make([]StagedFile, len(files))
	for i, f := range files {
		rel, err := o.ownPath(f.Path)
		if err != nil {
			return nil, err
		}
		texts[i] = StagedFile{Path: rel, Content: f.Content, Gone: f.Gone}
		if f.Gone {
			texts[i].Content = nil
		}
	}
	r, err := o.newPlacer(ctx, nil)
	if err != nil {
		return nil, err
	}
	around := make([]StagedFile, 0, len(others)+len(texts))
	for _, f := range others {
		if !filepath.IsLocal(filepath.FromSlash(f.Path)) {
			continue
		}
		if f.Path = path.Clean(filepath.ToSlash(f.Path)); f.Gone {
			f.Content = nil
		}
		around = append(around, f)
	}
	around = append(around, texts...)
	r.takeSettings(around)
	for _, f := range around {
		if f.Gone {
			delete(r.files, f.Path)
		} else {
			r.addFile(f.Path)
		}
	}
	var out []ImportLink
	for _, f := range texts {
		if f.Gone {
			continue
		}
		lang := LanguageFromExt(path.Ext(f.Path))
		if !LinksImports(lang) {
			out = append(out, ImportLink{File: f.Path, Language: lang, State: ImportUnsupported})
			continue
		}
		imports, err := readImports(ctx, f.Path, f.Content)
		if ctx.Err() != nil {
			return nil, unavailable(ctx.Err())
		}
		for _, i := range imports {
			l := ImportLink{Import: i, File: f.Path, Language: lang}
			if ok, err := r.place(ctx, &l); err != nil {
				return nil, unavailable(err)
			} else if ok {
				out = append(out, l)
			}
		}
		// The parser reads on past an error and may lose an import there.
		if err != nil || !parsesCleanly(f.Path, f.Content) {
			out = append(out, ImportLink{File: f.Path, Language: lang, State: ImportUnknown})
		}
	}
	return out, nil
}

// UnitImports are the imports the graph holds for the folder's own files, not
// those of the folders below it. "." is the root. States, targets and errors
// are those of FileImports. Of the files that are code and that the project's
// ignore rules let in, one the graph does not have as the disk has it is
// ImportUnknown: new or changed since the last refresh, too large, unreadable.
func (o *Orchestrator) UnitImports(ctx context.Context, folder string) ([]ImportLink, error) {
	if o == nil || o.store == nil {
		return nil, unavailable(errStoreClosed)
	}
	folder, err := o.ownPath(cmp.Or(folder, "."))
	if err != nil {
		return nil, err
	}
	held := map[string]*unitFile{}
	r, err := o.newPlacer(ctx, func(s *Store) error { return readUnit(ctx, s, folder, held) })
	if err != nil {
		return nil, err
	}
	names, err := o.unitNames(folder, held)
	if err != nil {
		return nil, unavailable(err)
	}
	var out []ImportLink
	for _, rel := range names {
		if err := ctx.Err(); err != nil {
			return nil, unavailable(err)
		}
		lang, f := LanguageFromExt(path.Ext(rel)), held[rel]
		if !LinksImports(lang) {
			out = append(out, ImportLink{File: rel, Language: lang, State: ImportUnsupported})
			continue
		}
		if f != nil {
			for _, l := range f.links {
				if ok, err := r.place(ctx, &l); err != nil {
					return nil, unavailable(err)
				} else if ok {
					out = append(out, l)
				}
			}
		}
		if f == nil || !o.heldWhole(rel, f.stamp) {
			out = append(out, ImportLink{File: rel, Language: lang, State: ImportUnknown})
		}
	}
	return out, nil
}

// ownPath is a path under the root as the graph names it. It refuses one that
// leads out of the project, through a link too, before anything is read there.
func (o *Orchestrator) ownPath(p string) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(p)) {
		return "", fmt.Errorf("imports of %q: %w", p, fsutil.ErrOutsideWorkspace)
	}
	rel := path.Clean(filepath.ToSlash(p))
	if _, _, err := fsutil.ResolveInWorkspace(o.root, rel); err != nil {
		return "", fmt.Errorf("imports of %q: %w", p, err)
	}
	return rel, nil
}

// newPlacer reads from the graph what imports are resolved against, and more
// with also. The lock is held for the reading alone. It is asked for in tries:
// a lock that is waited for does not look at ctx, and a goroutine that waits in
// its place would outlive the answer.
func (o *Orchestrator) newPlacer(ctx context.Context, also func(*Store) error) (*placer, error) {
	s := o.store
	if sc, ok := ctx.Value(overlayKey{}).(*overlayScope); ok && sc != nil {
		return nil, unavailable(errors.New("it answers from a turn's staged files"))
	}
	for !s.indexMu.TryRLock() {
		select {
		case <-ctx.Done():
			return nil, unavailable(ctx.Err())
		case <-time.After(importsRetry):
		}
	}
	defer s.indexMu.RUnlock()
	if s.db == nil {
		return nil, unavailable(errStoreClosed)
	}
	r := &placer{
		importResolver: importResolver{root: o.root, files: map[string]bool{}, dirs: map[string]bool{},
			goPackages: map[string][]string{}, goModules: map[string]bool{}, tsconfigs: map[string]*tsconfig{}},
		ignores:    o.scanner.ignores,
		mods:       o.scanner.modules,
		moduleDirs: map[string][]string{},
	}
	if err := r.readFiles(ctx, s); err != nil {
		return nil, unavailable(err)
	}
	if err := builtWhole(ctx, s, len(r.files)); err != nil {
		return nil, unavailable(err)
	}
	for _, home := range r.goHomes {
		r.addModule(home.module, home.at)
	}
	if also != nil {
		if err := also(s); err != nil {
			return nil, unavailable(err)
		}
	}
	return r, nil
}

// builtWhole refuses a graph that a pass left in part. The last thing a pass
// writes is that the calls of its files are linked; one that was cut before its
// first file left none, though it had seen some. A pass that found nothing to
// write after such a one (Locked is 0) does not link its calls, but tells that
// every file is there: it walked the tree, or the change feed named none.
func builtWhole(ctx context.Context, s *Store, files int) error {
	last := s.LastRefresh()
	if files == 0 {
		if last == (RefreshStats{}) || last.Seen > 0 {
			return errors.New("it was not built yet")
		}
		return nil
	}
	var cut bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE linked = 0)`).Scan(&cut); err != nil {
		return err
	}
	complete := last != (RefreshStats{}) && last.Locked == 0 && (last.Walked || last.Seen == 0)
	if cut && !complete {
		return errors.New("a refresh of it was cut")
	}
	return nil
}

// addFile makes a text one of the files imports may lead to.
func (r *placer) addFile(rel string) {
	lang := LanguageFromExt(path.Ext(rel))
	if !LinksImports(lang) {
		return
	}
	r.files[rel] = true
	for d := path.Dir(rel); !r.dirs[d]; d = path.Dir(d) {
		r.dirs[d] = true
	}
	if lang != "go" {
		return
	}
	module, dir := r.moduleOf(path.Dir(rel))
	if module == "" {
		return
	}
	r.addModule(module, dir)
	r.nameGoPackage(path.Dir(rel))
}

// takeSettings takes the settings files among the texts. Those of Go stand for
// the disk's; the others are only noted, if the disk has something else.
func (r *placer) takeSettings(texts []StagedFile) {
	r.takeGoTexts(texts)
	for _, f := range texts {
		if !strings.EqualFold(path.Ext(f.Path), ".json") {
			continue
		}
		text := bytes.TrimPrefix(f.Content, []byte("\xef\xbb\xbf"))
		if had, ok := r.read(f.Path); !ok || !bytes.Equal(had, text) {
			if r.pending == nil {
				r.pending = map[string][]byte{}
			}
			r.pending[f.Path] = text
		}
	}
}

// ---- a folder's files ----

type unitFile struct {
	stamp FileStamp
	links []ImportLink
}

// readUnit reads the graph's files right in folder, with their imports.
func readUnit(ctx context.Context, s *Store, folder string, held map[string]*unitFile) error {
	// The names that begin with "folder/", as a range of the index: "0" is the
	// character after "/".
	where, args := `instr(f.path, '/') = 0`, []any{}
	if folder != "." {
		where, args = `f.path > ? AND f.path < ?`, []any{folder + "/", folder + "0"}
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT f.path, f.language, f.hash, f.mtime_ns, f.size,
		       COALESCE(i.line, 0), COALESCE(i.raw, ''), COALESCE(i.name, ''), COALESCE(i.type_only, 0), COALESCE(i.lazy, 0)
		FROM files f LEFT JOIN imports i ON i.file_id = f.id WHERE `+where+` ORDER BY f.path, i.line, i.raw, i.name`, args...)
	if err != nil {
		return fmt.Errorf("imports: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var l ImportLink
		var st FileStamp
		if err := rows.Scan(&l.File, &l.Language, &st.Hash, &st.MTimeNS, &st.Size, &l.Line, &l.Raw, &l.Name, &l.TypeOnly, &l.Lazy); err != nil {
			return fmt.Errorf("imports: %w", err)
		}
		if path.Dir(l.File) != folder {
			continue
		}
		f := held[l.File]
		if f == nil {
			f = &unitFile{stamp: st}
			held[l.File] = f
		}
		if l.Raw != "" {
			f.links = append(f.links, l)
		}
	}
	return rows.Err()
}

// unitNames are the files of held and the code the disk has in the folder.
func (o *Orchestrator) unitNames(folder string, held map[string]*unitFile) ([]string, error) {
	names := map[string]bool{}
	for rel := range held {
		names[rel] = true
	}
	entries, err := os.ReadDir(filepath.Join(o.root, filepath.FromSlash(folder)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		rel := path.Join(folder, e.Name())
		if !e.IsDir() && Indexable(path.Ext(rel)) && !o.scanner.ignores.ignored(rel, false) {
			names[rel] = true
		}
	}
	out := make([]string, 0, len(names))
	for rel := range names {
		out = append(out, rel)
	}
	slices.Sort(out)
	return out, nil
}

// heldWhole says that the graph has this file as the disk has it, from a text
// that parsed cleanly.
func (o *Orchestrator) heldWhole(rel string, held FileStamp) bool {
	abs := filepath.Join(o.root, filepath.FromSlash(rel))
	info, err := os.Lstat(abs)
	if err != nil || !info.Mode().IsRegular() || held.MTimeNS == 0 ||
		info.ModTime().UnixNano() != held.MTimeNS || info.Size() != held.Size {
		return false
	}
	key := path.Ext(rel) + " " + held.Hash
	if clean, known := parsedClean.get(key); known {
		return clean
	}
	src, err := o.scanner.readFile(abs)
	if err != nil || hashBytes(src) != held.Hash {
		return false
	}
	clean := parsesCleanly(rel, src)
	parsedClean.set(key, clean)
	return clean
}

// parsesCleanly is ValidateSyntax that also refuses a text with a zero byte: in
// UTF-16 a program is no error to the parser, and no program either.
func parsesCleanly(rel string, text []byte) bool {
	return bytes.IndexByte(text, 0) < 0 && ValidateSyntax(rel, text) == nil
}

// parsedClean remembers which texts parse cleanly, by extension and hash: the
// graph does not say, and a large folder takes long to parse.
var parsedClean = &cleanTexts{}

const maxCleanTexts = 50000

type cleanTexts struct {
	mu    sync.Mutex
	texts map[string]bool
}

func (c *cleanTexts) get(key string) (clean, known bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	clean, known = c.texts[key]
	return clean, known
}

func (c *cleanTexts) set(key string, clean bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.texts == nil || len(c.texts) >= maxCleanTexts {
		c.texts = map[string]bool{}
	}
	c.texts[key] = clean
}
