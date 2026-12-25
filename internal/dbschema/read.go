package dbschema

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
)

// Input is a project to read.
type Input struct {
	Files     []string // paths under the project, "/" between the parts
	Read      func(path string) ([]byte, error)
	Truncated bool // not all the files of the project are listed
}

// Reader reads the databases of a project, and keeps what each file was read
// as until its content changes. It may be used by several goroutines, one of
// which reads at a time.
type Reader struct {
	mu     sync.Mutex
	kept   memory
	parsed int // how many files were taken apart, for the tests
	ran    int // how many schemas were put together, for the tests
	looked int // how many names of tables were looked up between databases, for the tests
	asked  int // how often a query was read against a database, for the tests
}

// memory is what is known of files, by path, and of schemas, by what they were
// made of. Each says itself what content it is about.
type memory struct {
	sql      map[string]keptFacts
	gos      map[string]*goRead
	packages map[string][]goPackage // by folder
	schemas  map[string]source      // by the hash of all that went into them
	answers  map[string]*fileAnswers
}

type keptFacts struct {
	hash string
	sqlFacts
}

func newMemory() memory {
	return memory{map[string]keptFacts{}, map[string]*goRead{}, map[string][]goPackage{}, map[string]source{}, map[string]*fileAnswers{}}
}

func NewReader() *Reader { return &Reader{kept: newMemory()} }

// Read finds the databases of the project and reads them: a folder of
// migrations is one; so is a folder with files of SQL that make tables, and a
// package of Go whose strings do, unless those are the tables of one that was
// found before. The queries of the project go to the database that has their
// tables. The only error is that of ctx; a file that cannot be read makes the
// schema it belongs to partial.
//
// What it gives is kept for the next time, and not to be changed.
func (r *Reader) Read(ctx context.Context, in Input) ([]Database, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, dbs, err := r.pass(ctx, in)
	return dbs, err
}

// pass is Read with what the pass has learned beside the databases.
func (r *Reader) pass(ctx context.Context, in Input) (*project, []Database, error) {
	p := r.over(ctx, in, r.kept)
	dbs, err := p.read()
	if err != nil {
		// What was read is read, whatever the rest is.
		maps.Copy(r.kept.sql, p.now.sql)
		maps.Copy(r.kept.gos, p.now.gos)
		maps.Copy(r.kept.packages, p.now.packages)
		maps.Copy(r.kept.schemas, p.now.schemas)
		maps.Copy(r.kept.answers, p.now.answers)
		return nil, nil, err
	}
	r.kept = p.now
	return p, dbs, nil
}

// over is a pass that begins with what is known.
func (r *Reader) over(ctx context.Context, in Input, known memory) *project {
	return &project{r: r, ctx: ctx, in: in, old: known, now: newMemory(), evidence: newEvidence()}
}

// project is one pass over the files.
type project struct {
	r          *Reader
	ctx        context.Context
	err        error // of ctx, see stopped
	in         Input
	old, now   memory
	evidence   *evidence
	makers     []maker            // what else has a hand in the schemas
	makersAt   map[string][]maker // one of each kind, by its program, see openBy
	modules    map[string]bool    // the folders with a manifest, or with a list of modules
	listed     map[string]bool    // those with a list
	links      []link
	names      map[string][]string // the programs that one names, "" for all
	namedBy    map[string][]string
	oneProgram bool            // a list names every module there is
	atlas      map[string]bool // the folders whose files Atlas writes

	sql      []*sqlFile
	folders  []string // with files of Go, in order
	gos      map[string][]string
	others   []string // in the languages that are not read
	all      []string // but those of SQL
	packages []*goPackage
	history  []migrationFolder
	copies   []copyOf
	schemas  []Database // as the files give them, before anything is asked of them
	dialect  string     // of the drivers the project uses, when there is but one
}

// hasher makes one key out of several texts, so that ("a", "b") is not ("ab").
type hasher struct{ b []byte }

func newHash() *hasher { return &hasher{} }

func (h *hasher) add(parts ...string) {
	for _, p := range parts {
		h.b = binary.AppendUvarint(h.b, uint64(len(p)))
		h.b = append(h.b, p...)
	}
}

func (h *hasher) sum() string {
	sum := sha256.Sum256(h.b)
	return hex.EncodeToString(sum[:])
}

func hashOf(parts ...string) string {
	h := newHash()
	h.add(parts...)
	return h.sum()
}

// sourceFile is a file with its content, or with why it has none.
type sourceFile struct {
	path string
	hash string
	src  []byte
	why  string
	// speaks is of one that was not read, see mayDescribe. Of one that nobody
	// can open anything may be true.
	speaks func() bool
}

func (p *project) load(file string) sourceFile {
	f := sourceFile{path: file}
	src, err := p.in.Read(file)
	if err != nil {
		f.why, f.hash, f.speaks = WhyUnreadable, WhyUnreadable, func() bool { return true }
		return f
	}
	sum := sha256.Sum256(src)
	f.hash = hex.EncodeToString(sum[:])
	switch {
	case bytes.IndexByte(src, 0) >= 0: // UTF-16, or no text at all
		f.why = WhyUnreadable
	case len(src) > maxFile:
		f.why = WhyTooLarge
	default:
		f.src = src
		return f
	}
	f.speaks = func() bool { return mayDescribe(src) }
	return f
}

// describe reads the schemas; queries is the files of SQL that only ask them.
func (p *project) describe() (dbs []Database, queries []*sqlFile, err error) {
	p.sort()
	if err := p.readSQL(); err != nil {
		return nil, nil, err
	}
	if err := p.readGo(); err != nil {
		return nil, nil, err
	}
	if dbs, queries, err = p.databases(); err != nil {
		return nil, nil, err
	}
	for i := range dbs {
		if db := &dbs[i]; p.in.Truncated && db.Whole {
			db.Whole, db.Why = false, WhyTruncated
		}
	}
	p.schemas = slices.Clone(dbs)
	for i := range p.schemas {
		p.schemas[i].Tables = slices.Clone(dbs[i].Tables)
	}
	return dbs, queries, nil
}

func (p *project) read() ([]Database, error) {
	dbs, queries, err := p.describe()
	if err != nil {
		return nil, err
	}
	if len(dbs) == 0 {
		return nil, p.ctx.Err()
	}
	if err := p.ask(dbs, queries); err != nil {
		return nil, err
	}
	p.findMakers()
	if p.silence(dbs); p.stopped() {
		return nil, p.err
	}
	for i := range dbs {
		slices.SortStableFunc(dbs[i].ByHand, compareHands)
		dbs[i].ByHand = slices.Compact(dbs[i].ByHand)
	}
	return dbs, nil
}

// sort parts the files by what they are.
func (p *project) sort() {
	p.gos = map[string][]string{}
	files := slices.Clone(p.in.Files)
	slices.Sort(files)
	for _, file := range slices.Compact(files) {
		if !isRead(file) {
			continue
		}
		ext := strings.ToLower(path.Ext(file))
		if ext == ".sql" {
			p.sql = append(p.sql, &sqlFile{path: file})
			continue
		}
		p.all = append(p.all, file)
		switch folder := folderOf(file); {
		case ext == ".go":
			if p.gos[folder] == nil {
				p.folders = append(p.folders, folder)
			}
			p.gos[folder] = append(p.gos[folder], file)
		case otherLanguages[ext]:
			p.others = append(p.others, file)
		}
	}
}

func (p *project) readSQL() error {
	for _, f := range p.sql {
		if err := p.ctx.Err(); err != nil {
			return err
		}
		src := p.load(f.path)
		f.hash, f.sql, f.why = src.hash, string(src.src), src.why
		facts, ok := p.old.sql[f.path]
		if !ok || facts.hash != f.hash {
			p.r.parsed++
			had := ok && facts.speaks
			if facts = (keptFacts{f.hash, factsOf(f.sql)}); f.why != "" {
				facts.speaks = src.speaks()
			}
			// One that is being typed in still has what it had.
			facts.speaks = facts.speaks || had && facts.unclosed
		}
		f.sqlFacts, p.now.sql[f.path] = facts.sqlFacts, facts
	}
	return nil
}

func (p *project) readGo() error {
	votes := map[string]int{}
	for _, folder := range p.folders {
		files := make([]sourceFile, 0, len(p.gos[folder]))
		h := newHash()
		for _, file := range p.gos[folder] {
			if err := p.ctx.Err(); err != nil {
				return err
			}
			f := p.load(file)
			files = append(files, f)
			h.add(f.path, f.hash)
		}
		key := h.sum()
		packages := p.old.packages[folder]
		if len(packages) == 0 || packages[0].key != key {
			packages = p.readFolder(folder, key, files)
		} else {
			for _, f := range files {
				p.now.gos[f.path] = p.old.gos[f.path]
			}
		}
		p.now.packages[folder] = packages
		for i := range packages {
			p.packages = append(p.packages, &packages[i])
			for d := range packages[i].drivers {
				votes[d] = 1
			}
		}
	}
	if len(votes) == 1 {
		p.dialect = winner(votes)
	}
	return nil
}

// readFolder reads the packages of a folder; there is always one, though it may
// have no files that say anything.
func (p *project) readFolder(folder, key string, files []sourceFile) []goPackage {
	byName := map[string][]int{}
	reads := make([]*goRead, len(files))
	lost := ""
	for i, f := range files {
		g := p.old.gos[f.path]
		if g == nil || g.hash != f.hash {
			had := g != nil && g.speaks
			g = &goRead{hash: f.hash, why: f.why}
			if f.why != "" {
				g.speaks = f.speaks()
			} else {
				if g.skipped = isGenerated(f.src); g.skipped {
					g.strays = straysInCode(f.path, f.src, nil)
				} else {
					var err error
					if g.name, g.consts, err = constsOnly(f.path, f.src); err != nil {
						g.why = WhyUnreadable
					}
				}
				// One that is being typed in still has what it had.
				g.speaks = mayDescribe(f.src) || had && g.why != ""
			}
			if g.why != "" {
				g.makers = p.makersInDamaged(f)
			}
		} else {
			again := *g // what is kept is not changed while the pass may still be given up
			g = &again
		}
		reads[i], p.now.gos[f.path] = g, g
		switch {
		case g.why != "":
			lost = g.why
		case !g.skipped:
			byName[g.name] = append(byName[g.name], i)
		}
	}
	var out []goPackage
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		var of []sourceFile
		var known []*goRead
		for _, i := range byName[name] {
			of, known = append(of, files[i]), append(known, reads[i])
		}
		out = append(out, p.readPackage(folder, of, known))
	}
	if len(out) == 0 {
		out = []goPackage{{folder: folder}}
	}
	for i := range out {
		out[i].key, out[i].lost = key, cmp.Or(out[i].lost, lost)
	}
	return out
}
