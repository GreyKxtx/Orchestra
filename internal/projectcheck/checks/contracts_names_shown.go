package checks

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// What has to be shown before a name is said to be missing for certain. None
// of it is a list of what goes wrong: a library, a file, a route or a handler
// that is not one of those named here leaves the answer to a person, and to
// forget one costs a fact and tells no false one.
//
//   - Every library of the project is known to serve nothing by itself.
//   - Every route is made of words and of parameters that are a whole segment.
//   - Every call with an address and a handler was read as a route, and what
//     answers for a whole server or below an address is a router that is read.
//   - No file of settings speaks of what stands before a server.
//   - The call is one that goes to the server of the page, or to one of the
//     project's by its port.
//   - A message is sent on a channel that is made here and has its other end
//     here.

var (
	// contractsGoServes are the packages of the standard library that serve.
	contractsGoServes = regexp.MustCompile(`^(?:expvar|net/rpc(?:/.*)?|net/http/(?:pprof|cgi|fcgi|httputil|httptest))$`)
	contractsGoLibs   = regexp.MustCompile(`^(?:github\.com/(?:go-chi/(?:cors|render|httprate|jwtauth|httplog)|gin-contrib/(?:cors|sessions|gzip|zap)|labstack/gommon|gorilla/(?:handlers|sessions|csrf|websocket|securecookie)|rs/(?:cors|zerolog)|justinas/(?:nosurf|alice)|google/(?:uuid|go-cmp)|spf13/(?:cobra|pflag|viper)|sirupsen/logrus|jackc/(?:pgx|pgconn)|lib/pq|jmoiron/sqlx|mattn/go-sqlite3|go-sql-driver/mysql|redis/go-redis|golang-jwt/jwt|joho/godotenv|pkg/errors|stretchr/testify|go-playground/validator|coder/websocket|fatih/color|BurntSushi/toml)|go\.uber\.org/(?:zap|multierr|atomic)|golang\.org/x/(?:crypto|sync|text|time|exp|sys|term|mod|oauth2|net/(?:html|http2|idna))|gopkg\.in/yaml|go\.yaml\.in/yaml|gorm\.io/(?:gorm|driver))(?:[/.].*)?$`)
	// contractsGoRouters are the libraries of routers, with those of their
	// packages that answer nothing: such a one has others that do.
	contractsGoRouters = regexp.MustCompile(`^github\.com/(?:go-chi/chi(?:/v\d+)?(?:/middleware)?|gin-gonic/gin(?:/(?:binding|render))?|labstack/echo(?:/v\d+)?(?:/middleware)?|gorilla/mux|julienschmidt/httprouter|gofiber/fiber(?:/v\d+)?(?:/middleware/(?:cors|logger|recover|requestid|compress|helmet|limiter|csrf|session|timeout|basicauth|keyauth|encryptcookie))?)$`)

	contractsScriptLibs = regexp.MustCompile(`^(?:(?:node:)?(?:assert|buffer|child_process|cluster|crypto|dns|events|fs|http|https|http2|net|os|path|perf_hooks|process|querystring|readline|stream|string_decoder|timers|tls|tty|url|util|v8|vm|worker_threads|zlib)(?:/.*)?` +
		`|express|cors|helmet|morgan|compression|cookie-parser|cookie-session|body-parser|express-session|express-rate-limit|csurf|hpp|passport|passport-(?:local|jwt)|multer|response-time|connect-timeout|errorhandler|express-async-errors|pino|pino-http|winston` +
		`|koa|@koa/(?:router|cors)|koa-(?:router|bodyparser|logger|helmet|compress|session)|fastify|@fastify/(?:cors|helmet|cookie|session|formbody|multipart|rate-limit|compress|sensible|jwt)|hono(?:/(?:cors|logger|jwt|cookie|compress|etag|secure-headers|timing|request-id|validator|http-exception))?|@hono/node-server` +
		`|axios|react|react-dom(?:/.*)?|react/.*|react-router(?:-dom)?|react-redux|redux|@reduxjs/toolkit|@tanstack/react-query|swr|zustand|jotai|immer|vue|vue-router|pinia|vuex|svelte|preact|solid-js|@angular/(?:core|common|router|forms|animations|platform-browser)(?:/.*)?|rxjs(?:/.*)?|zone\.js|jquery` +
		`|lodash(?:[/.-].*)?|date-fns|dayjs|moment|zod|yup|uuid|nanoid|clsx|classnames|tslib|dotenv|bcrypt|bcryptjs|jsonwebtoken|pg|mysql2|mongoose|mongodb|redis|ioredis|knex|eventemitter3|mitt|ms|chalk|debug|commander|yargs|marked|dompurify|i18next|react-i18next|tailwindcss|autoprefixer|postcss|sass` +
		`|typescript|ts-node|tsx|esbuild|rollup|webpack|webpack-cli|vite|vitest|jest|ts-jest|mocha|chai|sinon|nodemon|rimraf|cross-env|prettier|eslint|eslint-.*|@eslint/.*|@typescript-eslint/.*|typescript-eslint|@vitejs/plugin-.*|@testing-library/.*|playwright|@playwright/test|husky|lint-staged|@types/.*|@babel/.*)$`)

	// contractsProxies is what code says that sends an address elsewhere.
	contractsProxies = regexp.MustCompile(`(?i)proxy|proxies|\brewrites?\b`)

	// contractsRebases is what a script says that makes a client ask elsewhere.
	contractsRebases = regexp.MustCompile(`\bbaseURL\b|\binterceptors\b|\bdefaults\b|\badapter\s*:`)

	contractsSettings = regexp.MustCompile(`(?i)prox(?:y|ies)|PathPrefix|upstream|ingress|rewrite|redirect|\blocation\b|\bfunctions\b|\bhandlers?\b|routes?\b|gateway|"?\bpaths"?\s*:|"target"`)
	// contractsSettled are files that are no settings of a server.
	contractsSettled  = regexp.MustCompile(`(?i)(?:^|/)(?:[jt]sconfig[^/]*\.json|package-lock\.json|npm-shrinkwrap\.json|pnpm-lock\.yaml|yarn\.lock|go\.(?:mod|sum|work|work\.sum)|licen[cs]e[^/]*|notice[^/]*|readme[^/]*|authors|codeowners|\.(?:gitignore|gitattributes|editorconfig|prettierrc(?:\.json)?|prettierignore|eslintrc(?:\.json)?|eslintignore|npmignore|dockerignore|nvmrc|node-version)|[^/]*\.(?:md|txt|rst|adoc|csv|tsv|sql|svg|png|jpe?g|gif|ico|webp|avif|bmp|pdf|woff2?|ttf|otf|eot|mp[34]|webm|wav|ogg|css|scss|less|map|snap|patch|diff|sum|lock|po|pot|proto|graphql))$`)
	contractsReadable = regexp.MustCompile(`(?i)(?:^|/)(?:(?:gnu)?makefile|justfile|procfile|\.env[^/]*|dockerfile[^/]*|[^/]*\.(?:json|jsonc|json5|ya?ml|toml|ini|env|properties|xml))$`)
	// contractsPages are pages, and contractsPageCode what one has when it has
	// code of its own or of nobody knows whom, or says where its paths go.
	contractsPages    = regexp.MustCompile(`(?i)\.(?:html?|tmpl|gohtml)$`)
	contractsPageCode = regexp.MustCompile(`(?i)<base\b|<script\b[^>]*>\s*[^\s<]|<script\b[^>]*\bsrc\s*=\s*["']?(?:https?:)?//|\son\w+\s*=|\{\{`)

	// contractsWord is a segment of words alone, contractsWhole one that is a
	// parameter from its start to its end.
	contractsWord  = regexp.MustCompile(`^[\w.~%@$+=,;!'-]+$`)
	contractsWhole = regexp.MustCompile(`^(?::\w+|\{\w*(?:\.\.\.)?\}|\{\$\}|\[(?:\[?\.\.\.)?\w+\]?\]|\*\w*)$`)
)

// contractsPlain reports a route of words and of whole parameters.
func contractsPlain(segments []string) bool {
	return !slices.ContainsFunc(segments, func(s string) bool { return !contractsWord.MatchString(s) && !contractsWhole.MatchString(s) })
}

// contractsUnknown reports code that may serve by itself: a library nobody
// knows, or a file taken for a router that makes none.
func contractsUnknown(p *rules.Project, got []rules.Got, files []contractsFacts) bool {
	modules, dirs, makes := map[string]bool{}, map[string]bool{}, map[string][]string{}
	for _, f := range p.Files {
		p.Checkpoint()
		if f.Module != "" {
			modules[f.Module] = true
		} else if f.Language == "go" {
			dirs[path.Dir(f.Path)] = true
		}
	}
	for i, g := range got {
		makes[g.Path] = files[i].Routers
	}
	own := map[string]bool{}
	for i, g := range got {
		p.Checkpoint()
		for _, pkg := range files[i].Uses3rd {
			is, had := own[pkg]
			if !had {
				is = contractsOwn(pkg, modules, dirs)
				own[pkg] = is
			}
			if !is {
				return true
			}
		}
		for _, m := range files[i].Mounts {
			if !slices.ContainsFunc(contractsModule(g.Path, m.From), func(of string) bool { return slices.Contains(makes[of], m.Ref) }) {
				return true
			}
		}
	}
	return false
}

// contractsOwn reports a package of Go that is the project's: by a module, or
// by a folder of its name when no module is known.
func contractsOwn(pkg string, modules, dirs map[string]bool) bool {
	for at := pkg; at != "." && at != "/"; at = path.Dir(at) {
		if modules[at] {
			return true
		}
	}
	for at := pkg; len(modules) == 0 && at != ""; _, at, _ = strings.Cut(at, "/") {
		if dirs[at] {
			return true
		}
	}
	return false
}

// contractsModule are the files a module of the project may be, as a script
// names it.
func contractsModule(file, module string) (files []string) {
	if !strings.HasPrefix(module, "./") && !strings.HasPrefix(module, "../") && module != "." && module != ".." {
		return nil
	}
	at := path.Join(path.Dir(file), module)
	bare := at
	if ext := path.Ext(at); ext == ".js" || ext == ".mjs" || ext == ".cjs" || ext == ".jsx" {
		bare = strings.TrimSuffix(at, ext) // of a .ts one speaks as of what is made of it
	}
	files = append(files, at)
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts"} {
		files = append(files, bare+ext)
	}
	for _, ext := range []string{".ts", ".tsx", ".js", ".mjs"} {
		files = append(files, path.Join(at, "index"+ext))
	}
	return files
}

// contractsHidesCode reports a file that may have scripts in it which are not
// read: a component, or a page with some.
func contractsHidesCode(p *rules.Project, f rules.FileInfo) bool {
	switch {
	case f.Test, slices.Contains(contractsLangs, f.Language), contractsMayServe(f.Language), contractsSettled.MatchString(f.Path):
		return false
	case contractsPages.MatchString(f.Path):
		src, ok := p.Read(f.Path)
		return !ok || contractsPageCode.Match(src)
	}
	return !contractsReadable.MatchString(f.Path)
}

// contractsSettingsOpen reports whether something that is no code read here
// may stand before a server or be one.
func contractsSettingsOpen(p *rules.Project) bool {
	return slices.ContainsFunc(p.Files, func(f rules.FileInfo) bool {
		p.Checkpoint()
		switch {
		case f.Test, slices.Contains(contractsLangs, f.Language):
			return false
		case contractsMayServe(f.Language):
			return true
		case contractsHidesCode(p, f):
			return true
		case contractsSettled.MatchString(f.Path), !contractsReadable.MatchString(f.Path):
			return false // a page without any, or no settings
		}
		src, ok := p.Read(f.Path)
		if !ok || contractsSettings.Match(src) {
			return true
		}
		if path.Base(f.Path) != "package.json" {
			return false
		}
		var of struct {
			Dependencies, DevDependencies, OptionalDependencies, PeerDependencies map[string]any
		}
		if json.Unmarshal(src, &of) != nil {
			return true
		}
		for _, all := range []map[string]any{of.Dependencies, of.DevDependencies, of.OptionalDependencies, of.PeerDependencies} {
			for name := range all {
				if !contractsScriptLibs.MatchString(name) {
					return true
				}
			}
		}
		return false
	})
}

// contractsWires is what a file has to do with the channels made in a program:
// things messages are sent and handled on without leaving it.
type contractsWires struct {
	Makes []contractsMade
	Slips []contractsPart // channels, or what may be one, used in another way than to send and to handle
	Takes []string        // modules of the project taken as a whole
}

type contractsMade struct {
	Name  string
	Local bool
}

type contractsChannel struct {
	name  string
	local bool
	open  bool // it may have a handler that was not seen
	heard bool // it has one that was
}

// contractsChannels are the channels by their file and name.
type contractsChannels struct {
	at    map[string]*contractsChannel
	files map[string]bool
}

func contractsChannelsOf(p *rules.Project, got []rules.Got, files []contractsFacts) contractsChannels {
	c := contractsChannels{at: map[string]*contractsChannel{}, files: map[string]bool{}}
	for i, g := range got {
		c.files[g.Path] = true
		for _, m := range files[i].Makes {
			c.at[g.Path+" "+m.Name] = &contractsChannel{name: m.Name, local: m.Local}
		}
	}
	if len(c.at) == 0 {
		return c
	}
	if slices.ContainsFunc(p.Files, func(f rules.FileInfo) bool { p.Checkpoint(); return contractsHidesCode(p, f) }) {
		c.slip(func(string, *contractsChannel) bool { return true })
	}
	for i, g := range got {
		p.Checkpoint()
		for _, s := range files[i].Slips {
			if at := c.of(s, g.Path); at != nil {
				at.open = true
			} else if !s.Here && !c.has(g.Path, s.From) {
				c.slip(func(_ string, ch *contractsChannel) bool { return ch.name == s.Ref })
			}
		}
		for _, module := range files[i].Takes {
			known := c.has(g.Path, module)
			c.slip(func(file string, _ *contractsChannel) bool {
				return !known || slices.Contains(contractsModule(g.Path, module), file)
			})
		}
	}
	return c
}

func (c contractsChannels) has(file, module string) bool {
	return slices.ContainsFunc(contractsModule(file, module), func(of string) bool { return c.files[of] })
}

func (c contractsChannels) slip(which func(file string, ch *contractsChannel) bool) {
	for at, ch := range c.at {
		if file := at[:strings.LastIndex(at, " ")]; !ch.local && which(file, ch) {
			ch.open = true
		}
	}
}

// of is the channel a name in a file is, nil when it is not shown to be one.
func (c contractsChannels) of(name contractsPart, file string) *contractsChannel {
	if name.Here {
		return c.at[file+" "+name.Ref]
	}
	for _, of := range contractsModule(file, name.From) {
		if ch := c.at[of+" "+name.Ref]; ch != nil && !ch.local {
			return ch
		}
	}
	return nil
}
