package checks

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

var (
	missingPackageRe = regexp.MustCompile(`^(@[A-Za-z0-9~-][\w.~-]*/)?[A-Za-z0-9~-][\w.~-]*$`)
	missingConfigRe  = regexp.MustCompile(`^(package\.json|deno\.jsonc?|import_map\.json|[jt]sconfig([.-][\w.-]+)?\.json|\.babelrc(\.\w+)?|(babel|vite|vitest|webpack|rollup|rspack|rsbuild|esbuild|jest|metro|next|nuxt|astro|svelte|tsup|craco|config-overrides|app|electron[.-]vite|quasar|vue|farm|snowpack|parcel)[\w.-]*\.(js|ts|mjs|cjs|mts|cts|json))$`)

	missingOfNode = map[string]bool{}
	// Names a framework gives to what is its own.
	missingOfTools = map[string]bool{"bun": true, "@theme": true, "@theme-original": true, "@theme-init": true, "@site": true, "@generated": true}
	missingExts    = []string{".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx"}
)

func init() {
	for _, name := range strings.Fields(`assert async_hooks buffer child_process cluster console constants crypto dgram diagnostics_channel dns domain events fs
		http http2 https inspector module net os path perf_hooks process punycode querystring readline repl stream string_decoder sys test timers tls trace_events
		tty url util v8 vm wasi worker_threads zlib`) {
		missingOfNode[name] = true
	}
}

func missingIsScriptSetting(file string) bool { return missingConfigRe.MatchString(path.Base(file)) }

// missingManifest is a package.json.
type missingManifest struct {
	name     string
	names    map[string]bool // what it depends on, in whatever way
	hasOther bool            // it says itself what "#x" means
}

type missingScripts struct {
	*missing
	manifests map[string]*missingManifest // by path; nil: nobody can look at it, or make it out
	chains    map[string]missingChain     // by folder
	own       map[string]bool             // the packages of the project
	ambient   map[string]bool
	patterns  []string           // of the ambient ones, those with a star
	mentioned map[[2]string]bool // by settings' folder and name
	texts     map[string]string
	names     map[string][]missingName // by tsconfig
	bases     map[[2]string][]string   // where names like "@/" lead by the imports that are found, by settings' folder
	waiting   map[[2]string]*missingAlias
	inOrder   [][2]string
}

// missingChain are the settings above a folder.
type missingChain struct {
	manifests []string // nearest first
	configs   []string // the others
	settled   string   // the folder of the nearest
	other     bool     // Deno, which has its own way with names
}

// missingAlias is a name that may stand for a folder, by settings not found or
// not understood: one matter, however many files use it.
type missingAlias struct {
	hit   rules.Hit
	first arch.Place
	files map[string]bool
}

func missingScriptsOf(m *missing) *missingScripts {
	s := &missingScripts{missing: m, manifests: map[string]*missingManifest{}, chains: map[string]missingChain{}, texts: map[string]string{}, names: map[string][]missingName{}, ambient: map[string]bool{}, mentioned: map[[2]string]bool{}, waiting: map[[2]string]*missingAlias{}}
	for _, f := range m.facts {
		for _, name := range f.ambient {
			if strings.Contains(name, "*") && !s.ambient[name] {
				s.patterns = append(s.patterns, name)
			}
			s.ambient[name] = true
		}
	}
	return s
}

// chain finds the settings that govern a folder.
func (s *missingScripts) chain(dir string) missingChain {
	if c, had := s.chains[dir]; had {
		return c
	}
	if s.own == nil { // the first time: sort the project's settings by folder
		s.own = map[string]bool{}
		byDir := map[string][]string{}
		for _, f := range s.p.Files {
			if !missingIsScriptSetting(f.Path) || missingIsExample(f.Path) {
				continue
			}
			byDir[path.Dir(f.Path)] = append(byDir[path.Dir(f.Path)], f.Path)
			if path.Base(f.Path) == "package.json" {
				if m := s.manifest(f.Path); m != nil && m.name != "" {
					s.own[m.name] = true
				}
			}
		}
		for d, files := range byDir {
			slices.Sort(files)
			c := missingChain{settled: d}
			for _, f := range files {
				switch base := path.Base(f); {
				case base == "package.json":
					c.manifests = append(c.manifests, f)
				case strings.HasPrefix(base, "deno.") || base == "import_map.json":
					c.other = true
				default:
					c.configs = append(c.configs, f)
				}
			}
			s.chains["\x00"+d] = c // of the folder alone
		}
	}
	c := s.chains["\x00"+dir]
	if file := path.Join(dir, "package.json"); len(c.manifests) == 0 && s.tree.hasFile(file) {
		c.manifests, c.settled = []string{file}, dir // one the list of files has no room for
	}
	if dir != "." {
		up := s.chain(path.Dir(dir))
		c = missingChain{
			manifests: slices.Concat(c.manifests, up.manifests), configs: slices.Concat(c.configs, up.configs),
			settled: c.settled, other: c.other || up.other,
		}
		if c.settled == "" {
			c.settled = up.settled
		}
	}
	s.chains[dir] = c
	return c
}

func (s *missingScripts) manifest(file string) *missingManifest {
	if m, had := s.manifests[file]; had {
		return m
	}
	s.manifests[file] = nil
	src, ok := s.p.Read(file)
	if !ok {
		return nil
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal([]byte(strings.TrimPrefix(string(src), "\ufeff")), &doc) != nil {
		s.unclear[file] = true
		return nil
	}
	m := &missingManifest{names: map[string]bool{}, hasOther: len(doc["imports"]) > 0}
	_ = json.Unmarshal(doc["name"], &m.name)
	for key, value := range doc {
		if !strings.HasSuffix(strings.ToLower(key), "dependencies") {
			continue
		}
		var by map[string]json.RawMessage
		if json.Unmarshal(value, &by) == nil {
			for name := range by {
				m.names[name] = true
			}
			continue
		}
		var list []string // bundledDependencies
		if json.Unmarshal(value, &list) == nil {
			for _, name := range list {
				m.names[name] = true
			}
		}
	}
	s.manifests[file] = m
	return m
}

// text is a settings file as it is written, "" when nobody can look at it.
func (s *missingScripts) text(file string) string {
	text, had := s.texts[file]
	if !had {
		src, _ := s.p.Read(file)
		text = string(src)
		s.texts[file] = text
	}
	return text
}

// mentions reports a name in quotes, or as a key, in one of the settings.
func (s *missingScripts) mentions(c missingChain, name, scope string) bool {
	key := [2]string{c.settled, name}
	if found, had := s.mentioned[key]; had {
		return found
	}
	found, words := false, []string{" " + name + ":"}
	for _, quote := range []string{`"`, `'`, `"^`} {
		for _, end := range []string{`"`, `'`, "/", "$", "("} { // and not another that begins so
			words = append(words, quote+name+end)
		}
	}
	if scope != "" { // for all that begins so
		for _, quote := range []string{`"`, `'`, `"^`} {
			for _, end := range []string{`"`, `'`, "/*", "/(", `/"`, `/'`} {
				words = append(words, quote+scope+end)
			}
		}
	}
	for _, file := range c.configs { // all are read: one that cannot be may have it
		text := s.text(file)
		found = found || slices.ContainsFunc(words, func(w string) bool { return strings.Contains(text, w) })
	}
	for _, file := range c.manifests { // jest has its settings there
		text := s.text(file)
		found = found || slices.ContainsFunc(words, func(w string) bool { return strings.Contains(text, w) })
	}
	s.mentioned[key] = found
	return found
}

func missingPrefix(raw string) (prefix, rest string) {
	i := strings.IndexByte(raw, '/')
	return raw[:i+1], raw[i+1:]
}

// missingName is an entry of "paths" in a tsconfig.json.
type missingName struct{ before, after, to string }

var (
	missingPathsRe = regexp.MustCompile(`"([^"*\s][^"*]*)(\*?)([^"*]*)"\s*:\s*\[([^\]]*)\]`)
	missingBaseRe  = regexp.MustCompile(`"baseUrl"\s*:\s*"([^"]*)"`)
	missingOneRe   = regexp.MustCompile(`"([^"]*)"`)
)

// named is where a name leads by the settings of TypeScript above a file. The
// graph reads the nearest tsconfig.json alone; a template of many projects has
// the names in a tsconfig.app.json that one refers to.
func (s *missingScripts) named(c missingChain, raw string) (targets []string) {
	for _, file := range c.configs {
		if base := path.Base(file); !strings.HasPrefix(base, "tsconfig") && !strings.HasPrefix(base, "jsconfig") {
			continue
		}
		names, had := s.names[file]
		if !had {
			names = missingNamesIn(file, s.text(file))
			s.names[file] = names
		}
		for _, n := range names {
			if len(raw) >= len(n.before)+len(n.after) && strings.HasPrefix(raw, n.before) && strings.HasSuffix(raw, n.after) {
				targets = append(targets, path.Join(".", strings.Replace(n.to, "*", raw[len(n.before):len(raw)-len(n.after)], 1)))
			}
		}
	}
	return targets
}

func missingNamesIn(file, text string) (names []missingName) {
	_, paths, ok := strings.Cut(text, `"paths"`)
	if !ok {
		return nil
	}
	from := path.Dir(file)
	if m := missingBaseRe.FindStringSubmatch(text); m != nil {
		from = path.Join(from, m[1])
	}
	for _, m := range missingPathsRe.FindAllStringSubmatch(paths, 200) {
		if m[2] == "" {
			continue // one name for one thing, and lists of other settings
		}
		for _, to := range missingOneRe.FindAllStringSubmatch(m[4], 20) {
			names = append(names, missingName{m[1], m[3], path.Join(from, to[1])})
		}
	}
	return names
}

// lead says where the names of a folder that begin so lead, as the imports show
// that are found.
func (s *missingScripts) lead(settled, prefix string) []string {
	if s.bases == nil {
		s.bases = map[[2]string][]string{}
		for _, l := range s.p.Imports {
			if l.State != ckg.ImportLinked || l.Language == "go" || strings.HasPrefix(l.Raw, ".") {
				continue
			}
			prefix, rest := missingPrefix(l.Raw)
			if prefix == "" || rest == "" {
				continue
			}
			to := l.Target
			for _, cut := range []string{path.Ext(rest), ""} {
				bare := strings.TrimSuffix(rest, cut)
				for _, t := range []string{strings.TrimSuffix(to, path.Ext(to)), path.Dir(to)} {
					base, ok := strings.CutSuffix("/"+t, "/"+bare)
					key := [2]string{s.chain(path.Dir(l.File)).settled, prefix}
					base = path.Clean("." + base)
					if ok && len(s.bases[key]) < 20 && !slices.Contains(s.bases[key], base) {
						s.bases[key] = append(s.bases[key], base)
					}
				}
			}
		}
	}
	return s.bases[[2]string{settled, prefix}]
}

// there reports a file under the name an import has for it.
func (s *missingScripts) there(target string) bool {
	if s.tree.has(target) {
		return true
	}
	ext := path.Ext(target)
	return slices.Contains(missingExts, ext) && s.tree.has(strings.TrimSuffix(target, ext))
}

// look judges an import that leads to no file of the graph. there: it is found
// after all.
func (s *missingScripts) look(l ckg.ImportLink) (there bool) {
	raw, _, _ := strings.Cut(l.Raw, "?")
	if raw == "" || strings.ContainsAny(raw, "!:*{}<>$ ") || strings.HasPrefix(raw, "/") || strings.HasPrefix(path.Base(raw), "+") {
		return false // a loader's, an address, a pattern, or what a framework makes up
	}
	dir := path.Dir(l.File)
	c := s.chain(dir)
	if c.other {
		return false
	}
	if raw == "." || raw == ".." || strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../") {
		return s.file(l, c, []string{path.Join(dir, raw)})
	}
	if len(c.manifests) == 0 {
		return false
	}
	// A package that is named or its own comes before other meanings of names
	// that begin so.
	if name, _ := missingPackage(raw); s.own[name] || s.declared(c, name) {
		return false
	}
	if targets := s.named(c, raw); len(targets) > 0 {
		return s.file(l, c, targets)
	}
	prefix, rest := missingPrefix(raw)
	if prefix != "" {
		if bases := s.lead(c.settled, prefix); len(bases) > 0 {
			var targets []string
			for _, b := range bases {
				targets = append(targets, path.Join(b, rest))
			}
			return s.file(l, c, targets)
		}
	}
	if strings.HasPrefix(raw, "@/") || strings.HasPrefix(raw, "~") || strings.HasPrefix(raw, "#") {
		if m := s.manifest(c.manifests[0]); strings.HasPrefix(raw, "#") && (m == nil || m.hasOther) {
			return false
		}
		if prefix == "" {
			prefix = raw
		}
		s.wait(l, c, rules.Hit{Kind: missingTarget, Subject: prefix, Note: "no settings that are read here say what it stands for"})
		return false
	}
	s.pack(l, c, raw)
	return false
}

// declared reports a package one of the manifests names, or the types of it.
func (s *missingScripts) declared(c missingChain, name string) bool {
	types := "@types/" + strings.Replace(strings.TrimPrefix(name, "@"), "/", "__", 1)
	return slices.ContainsFunc(c.manifests, func(file string) bool {
		m := s.manifest(file)
		return m != nil && (m.names[name] || m.names[types])
	})
}

func missingPackage(raw string) (name, scope string) {
	parts := strings.SplitN(raw, "/", 3)
	if strings.HasPrefix(raw, "@") && len(parts) > 1 {
		return parts[0] + "/" + parts[1], parts[0]
	}
	return parts[0], ""
}

// file judges an import of a file that may be at any of the targets.
func (s *missingScripts) file(l ckg.ImportLink, c missingChain, targets []string) (there bool) {
	made := false
	for _, t := range targets {
		if t == ".." || strings.HasPrefix(t, "../") || path.IsAbs(t) {
			return false
		}
		if s.there(t) {
			return true
		}
		made = made || s.tree.isMade(t, path.Ext(l.File))
	}
	h := rules.Hit{Kind: missingTarget, Line: l.Line, Subject: l.Raw, Note: "there is no such file: " + targets[0], ByHand: made}
	if made {
		h.Note += "; a program may make it"
	}
	var rests []arch.Place
	for _, f := range c.configs {
		if strings.Contains(path.Base(f), "tsconfig") && strings.Contains(s.text(f), `"rootDirs"`) {
			h.ByHand = true
			h.Note += "; " + f + " lays folders over each other"
			rests = append(rests, arch.Place{File: f})
			break
		}
	}
	s.found(l, h, rests...)
	return false
}

// pack judges an import of somebody's package.
func (s *missingScripts) pack(l ckg.ImportLink, c missingChain, raw string) {
	name, scope := missingPackage(raw)
	if !missingPackageRe.MatchString(name) || missingOfNode[name] || missingOfTools[name] || missingOfTools[scope] {
		return
	}
	if s.ambient[raw] || slices.ContainsFunc(s.patterns, func(p string) bool {
		before, after, _ := strings.Cut(p, "*")
		return strings.HasPrefix(raw, before) && strings.HasSuffix(raw, after)
	}) {
		return
	}
	var rests []arch.Place
	unknown := false
	for _, file := range c.manifests {
		if s.manifest(file) == nil {
			unknown = true
			continue
		}
		rests = s.tree.place(rests, file)
	}
	if unknown && len(rests) == 0 { // of others above it is kept back
		return
	}
	h := rules.Hit{Kind: missingModule, Line: l.Line, Subject: name, Note: "no package.json above names it"}
	// What the graph takes for the project's own it has from settings, too.
	if s.mentions(c, name, scope) || l.State == ckg.ImportUnresolved {
		if scope != "" {
			h.Subject = scope + "/"
		}
		h.Note = "no package.json above names it, but other settings do: it may stand for something else"
		s.wait(l, c, h)
		return
	}
	first, _, _ := strings.Cut(raw, "/")
	for _, file := range c.manifests {
		dir := path.Dir(file)
		if s.tree.has(path.Join(dir, "node_modules", name)) {
			h.Note = "it is installed, but no package.json above names it: another package brings it"
			s.wait(l, c, h)
			return
		}
		for _, under := range []string{"", "src", "app"} {
			if s.tree.folders[path.Join(dir, under, first)] {
				h.Note = "no package.json above names it, but there is a folder called so"
				s.wait(l, c, h)
				return
			}
		}
	}
	s.found(l, h, rests...)
}

// wait puts aside what is one matter for all files that import it.
func (s *missingScripts) wait(l ckg.ImportLink, c missingChain, h rules.Hit) {
	key := [2]string{c.manifests[0], h.Kind + " " + h.Subject}
	a := s.waiting[key]
	if a == nil {
		h.Line, h.ByHand = 0, true
		a = &missingAlias{hit: h, first: arch.Place{File: l.File, Line: l.Line}, files: map[string]bool{}}
		s.waiting[key] = a
		s.inOrder = append(s.inOrder, key)
	}
	a.files[l.File] = true
}

// aliases makes the findings that were put aside, of the package.json nearest
// to them.
func (s *missingScripts) aliases() {
	for _, key := range s.inOrder {
		a := s.waiting[key]
		if n := len(a.files); n > 1 {
			a.hit.Note += "; imported in " + strconv.Itoa(n) + " files"
		}
		s.found(ckg.ImportLink{File: key[0]}, a.hit, a.first)
	}
}
