package checks

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/arch"
	"github.com/orchestra/orchestra/internal/ckg"
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

var (
	missingPackageRe = regexp.MustCompile(`^(@[A-Za-z0-9~-][\w.~-]*/)?[A-Za-z0-9~-][\w.~-]*$`)
	missingConfigRe  = regexp.MustCompile(`^(package\.json|deno\.jsonc?|import_map\.json|[jt]sconfig([.-][\w.-]+)?\.json|\.babelrc(\.\w+)?|(babel|vite|vitest|webpack|rollup|rspack|rsbuild|esbuild|jest|metro|next|nuxt|astro|svelte|tsup|craco|config-overrides|app|electron[.-]vite|quasar|vue|farm|snowpack|parcel)[\w.-]*\.(js|ts|mjs|cjs|mts|cts|json))$`)

	missingOfNode = map[string]bool{}
	missingExts   = []string{".d.ts", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts"}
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
	patterns  []string // of the ambient ones, those with a star
	outside   bool     // a package.json lies above the project
}

// missingChain are the settings above a folder.
type missingChain struct {
	manifests []string // nearest first
	other     bool     // Deno, which has its own way with names
}

func missingScriptsOf(m *missing) *missingScripts {
	s := &missingScripts{missing: m, manifests: map[string]*missingManifest{}, chains: map[string]missingChain{}, ambient: map[string]bool{},
		outside: missingOutside(m.p.Root, true, "package.json", "package.yaml", "pnpm-workspace.yaml")}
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
			c := missingChain{}
			for _, f := range files {
				switch base := path.Base(f); {
				case base == "package.json":
					c.manifests = append(c.manifests, f)
				case strings.HasPrefix(base, "deno.") || base == "import_map.json":
					c.other = true
				}
			}
			s.chains["\x00"+d] = c // of the folder alone
		}
	}
	c := s.chains["\x00"+dir]
	if file := path.Join(dir, "package.json"); len(c.manifests) == 0 && s.tree.hasFile(file) {
		c.manifests = []string{file} // one the list of files has no room for
	}
	if dir != "." {
		up := s.chain(path.Dir(dir))
		c = missingChain{manifests: slices.Concat(c.manifests, up.manifests), other: c.other || up.other}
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

func missingPrefix(raw string) (prefix, rest string) {
	i := strings.IndexByte(raw, '/')
	return raw[:i+1], raw[i+1:]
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

// look judges an import that leads to no file of the graph. there: it is found
// after all.
func (s *missingScripts) look(l ckg.ImportLink) (there bool) {
	raw, _, _ := strings.Cut(l.Raw, "?")
	if raw == "" || strings.ContainsAny(raw, "!:*{}<>$ ") || strings.HasPrefix(raw, "/") || strings.HasPrefix(path.Base(raw), "+") {
		return false // a loader's, an address, a pattern, or what a framework makes up
	}
	if raw[0] != '.' && strings.Contains(raw, "/..") {
		return false // whatever it stands for is left again
	}
	dir := path.Dir(l.File)
	c := s.chain(dir)
	if c.other {
		return false
	}
	if raw == "." || raw == ".." || strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../") {
		return s.file(l, []string{path.Join(dir, raw)}, true)
	}
	if len(c.manifests) == 0 {
		return false
	}
	// A package that is named or its own comes before other meanings of names
	// that begin so.
	name, _ := missingPackage(raw)
	if s.own[name] || s.declared(c, name) {
		return false
	}
	if n := len(l.Meant); n > 0 {
		// Of a name that is no more than a path below baseUrl nobody knows
		// whether it is a package.
		if first := l.Meant[0]; first != raw && !strings.HasSuffix(first, "/"+raw) {
			return s.file(l, l.Meant, false)
		}
		if at, _ := s.tree.script(l.Meant[0]); at == missingThere {
			return true
		}
	}
	if strings.HasPrefix(raw, "@/") || strings.HasPrefix(raw, "~") || strings.HasPrefix(raw, "#") {
		if m := s.manifest(c.manifests[0]); strings.HasPrefix(raw, "#") && (m == nil || m.hasOther) {
			return false
		}
		prefix, _ := missingPrefix(raw)
		if prefix == "" {
			prefix = raw
		}
		s.wait(l, arch.Place{File: c.manifests[0]}, rules.Hit{Kind: missingTarget, Subject: prefix, Note: "no settings that are read here say what it stands for"})
		return false
	}
	s.pack(l, c, raw)
	return false
}

// file judges an import of a file that may be at any of the targets. beside: it
// says itself where, and no setting does.
func (s *missingScripts) file(l ckg.ImportLink, targets []string, beside bool) (there bool) {
	what, at, near := targets[0], missingNothing, ""
	for i, t := range targets {
		if t == ".." || strings.HasPrefix(t, "../") || path.IsAbs(t) {
			return false
		}
		switch now, nearly := s.tree.script(t); {
		case now == missingThere:
			return true
		case now == missingUntold:
			s.parts["folders that lead elsewhere, or cannot be read, are not looked into"] = true
			return false
		case i == 0:
			at, near = now, nearly
		}
	}
	h := rules.Hit{Kind: missingTarget, Line: l.Line, Subject: l.Raw, Note: "there is no such file: " + what}
	for _, t := range targets {
		if took := s.tree.took(t); took != "" && !s.tree.isHidden(took) {
			h.Note = "this change took away " + took
			s.sure = append(s.sure, missingSure{l, h, nil, what, true})
			return false
		}
	}
	why := ""
	switch {
	case at == missingFolderless:
		// One line for all that is to be in it.
		folder := s.tree.top(path.Dir(what))
		if why = s.doubt(l, what); near != "" {
			why = "there is " + near + ", which only some systems take for it"
		}
		s.ask(l, folder+"/", why, "there is no such folder")
		return false
	case near == what:
		why = "there is a folder of the name, without an index"
	case near != "":
		why = "there is " + near + ", which only some systems take for it"
	default:
		why = s.doubt(l, what)
	}
	if !beside && why == "" {
		why = "a setting says that " + l.Raw + " leads there"
	}
	if why != "" {
		s.ask(l, what, why, "there is no such file")
		return false
	}
	s.sure = append(s.sure, missingSure{l, h, nil, what, false})
	return false
}

// pack puts a package nobody names before a person.
func (s *missingScripts) pack(l ckg.ImportLink, c missingChain, raw string) {
	name, scope := missingPackage(raw)
	if !missingPackageRe.MatchString(name) || missingOfNode[name] {
		return
	}
	if s.ambient[raw] || slices.ContainsFunc(s.patterns, func(p string) bool {
		before, after, _ := strings.Cut(p, "*")
		return strings.HasPrefix(raw, before) && strings.HasSuffix(raw, after)
	}) {
		return
	}
	if s.outside {
		s.parts["a package.json lies above the opened folder, so packages that are not named here are not told"] = true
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
	h := rules.Hit{Kind: missingModule, Subject: name, Note: "no package.json above names it"}
	first, _, _ := strings.Cut(raw, "/")
	switch dir := path.Dir(c.manifests[0]); {
	case s.named.words[name] || scope != "" && s.named.words[scope]:
		h.Note += "; other settings do: it may stand for something else"
	case slices.ContainsFunc(c.manifests, func(file string) bool {
		at, _ := s.tree.script(path.Join(path.Dir(file), "node_modules", name))
		return at == missingThere || at == missingUntold // pnpm links them
	}):
		h.Note += "; it is installed: another package brings it"
	case slices.ContainsFunc([]string{"", "src", "app"}, func(under string) bool { return s.tree.dir(path.Join(dir, under, first)).state == missingListed }):
		h.Note += "; there is a folder called so"
	}
	s.wait(l, arch.Place{File: c.manifests[0]}, h, rests...)
}
