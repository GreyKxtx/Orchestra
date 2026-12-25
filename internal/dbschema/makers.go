package dbschema

import (
	"bytes"
	"go/parser"
	gotoken "go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// That something is missing is told of a database only when it is closed: its
// tables come from one kind of source, which was read whole, and the project
// shows nothing else that makes schemas. The ways to write a change in code
// have no end, but the libraries that do it are few, and a project names them.

// maker is what a file shows of a hand in the schema that is not read.
type maker struct {
	why  string // WhyOtherMaker or WhyNotRead
	tool string // whose whole output may be a folder of migrations, see bySQL
	at   Place  // the name of the library, or where the client is called
}

// kindOfMaker is a library, by the name that stands in a manifest.
type kindOfMaker struct{ name, tool string }

func listOf(names string) (out []kindOfMaker) {
	for _, n := range strings.Fields(names) {
		name, tool, _ := strings.Cut(n, "=")
		out = append(out, kindOfMaker{name, tool})
	}
	return out
}

// The libraries that change schemas, by the language of the manifest. A name
// that ends with "*" is the beginning of several. What stands after "=" is the
// tool that writes all it does to files of SQL.
var makersOf = map[string][]kindOfMaker{
	"go": listOf(`gorm.io/* github.com/jinzhu/gorm github.com/go-gormigrate/* github.com/uptrace/bun github.com/uptrace/bun/migrate
		github.com/go-pg/* entgo.io/*=atlas ariga.io/*=atlas xorm.io/* github.com/go-xorm/* github.com/beego/beego* github.com/astaxie/beego*
		github.com/gobuffalo/pop* github.com/gobuffalo/fizz* github.com/go-rel/* github.com/huandu/go-sqlbuilder`),
	"js": listOf(`prisma=prisma @prisma/*=prisma drizzle-orm=drizzle drizzle-kit=drizzle typeorm sequelize sequelize-* knex objection
		bookshelf kysely @mikro-orm/* @strapi/strapi strapi payload @payloadcms/db-* umzug node-pg-migrate db-migrate* waterline @adonisjs/lucid`),
	"py": listOf(`alembic sqlalchemy flask-sqlalchemy flask-migrate sqlmodel django peewee peewee-migrate tortoise-orm aerich pony
		yoyo-migrations piccolo`),
	"php": listOf(`laravel/framework laravel/lumen-framework illuminate/database doctrine/orm doctrine/migrations
		doctrine/doctrine-bundle doctrine/doctrine-migrations-bundle robmorgan/phinx cakephp/* yiisoft/yii2 yiisoft/db*
		codeigniter4/framework topthink/framework topthink/think-orm drupal/core* magento/*`),
	"rb": listOf(`rails activerecord sequel rom-sql hanami hanami-model`),
	"java": listOf(`hibernate-core hibernate-orm spring-boot-starter-data-jpa quarkus-hibernate-orm* micronaut-hibernate-jpa eclipselink
		liquibase-core quarkus-liquibase exposed-core exposed exposed-dao ebean ktorm-core`),
	"net": listOf(`microsoft.entityframeworkcore* entityframework npgsql.entityframeworkcore* pomelo.entityframeworkcore*
		fluentmigrator* nhibernate* linq2db* sqlsugar* freesql*`),
	"rs":    listOf(`sea-orm sea-orm-migration sea-orm-cli sea-query barrel rbatis`),
	"ex":    listOf(`ecto_sql ecto`),
	"swift": listOf(`github.com/vapor/fluent*`),
}

// manifests is the files a module of a project begins with; "" is one that
// lists no libraries, or whose locked versions do.
var manifests = map[string]string{
	"go.mod": "go", "package.json": "js", "composer.json": "php", "gemfile": "rb", "gems.rb": "rb", "pyproject.toml": "py",
	"pipfile": "py", "setup.py": "py", "setup.cfg": "py", "requirements.txt": "py", "pom.xml": "java", "build.gradle": "java",
	"build.gradle.kts": "java", "cargo.toml": "rs", "mix.exs": "ex", "package.swift": "swift", "packages.config": "net", "directory.packages.props": "net",
}

// locks name what a manifest took in with all that it needs itself, so they
// are asked only where there is no manifest.
var locks = map[string]string{
	"package-lock.json": "js", "yarn.lock": "js", "pnpm-lock.yaml": "js", "composer.lock": "php", "gemfile.lock": "rb",
	"poetry.lock": "py", "pipfile.lock": "py", "uv.lock": "py", "cargo.lock": "rs", "mix.lock": "ex", "package.resolved": "swift",
}

var requirements = regexp.MustCompile(`^(?:requirements[\w.-]*\.(?:txt|in))$`)

func manifestOf(file string) (language string, ok bool) {
	base := strings.ToLower(path.Base(file))
	if language, ok = manifests[base]; ok {
		return language, true
	}
	switch path.Ext(base) {
	case ".csproj", ".fsproj", ".vbproj":
		return "net", true
	}
	if requirements.MatchString(base) || path.Base(folderOf(file)) == "requirements" && strings.HasSuffix(base, ".txt") {
		return "py", true
	}
	return "", false
}

// find gives the library of a name in small letters.
func find(language, name string) (kindOfMaker, bool) {
	if language == "go" && strings.HasPrefix(name, "github.com/uptrace/bun/driver/") {
		return kindOfMaker{}, false // it is used without the rest
	}
	for _, k := range makersOf[language] {
		if start, many := strings.CutSuffix(k.name, "*"); name == k.name || many && strings.HasPrefix(name, start) {
			return k, true
		}
		if language == "go" && strings.HasPrefix(name, k.name+"/") {
			return k, true // a package of it, or its second version
		}
	}
	return kindOfMaker{}, false
}

// nameInManifest is what a library can be called in any of them.
var nameInManifest = regexp.MustCompile(`[@A-Za-z_][\w./@-]*`)

// makersInManifest looks for the libraries in a manifest or a lock file.
func makersInManifest(file, language, src string) (out []maker) {
	lines := linesOf(src)
	json := strings.HasSuffix(file, ".json") || strings.HasSuffix(file, "composer.lock") || strings.HasSuffix(strings.ToLower(file), "pipfile.lock")
	hash := language == "py" || language == "rb" || language == "ex" || language == "rs"
	for i, start := range lines {
		end := len(src)
		if i+1 < len(lines) {
			end = lines[i+1]
		}
		line := src[start:end]
		if language == "go" && (strings.Contains(line, "// indirect") || strings.HasPrefix(line, "module ")) {
			continue
		}
		if n := strings.IndexByte(line, '#'); hash && n >= 0 {
			line = line[:n]
		}
		if language == "go" {
			line, _, _ = strings.Cut(line, "//")
		}
		for _, m := range nameInManifest.FindAllStringIndex(line, -1) {
			if json && !isKeyAt(line, m[1]) && !strings.HasSuffix(file, ".lock") {
				continue
			}
			name := strings.ToLower(line[m[0]:m[1]])
			if language == "py" {
				name = strings.ReplaceAll(name, "_", "-")
			}
			if json || language == "js" {
				name = strings.TrimPrefix(name, "node_modules/")
				if n := strings.LastIndexByte(name, '@'); n > 0 { // knex@^2.0.0 of yarn
					name = name[:n]
				}
			}
			if k, ok := find(language, name); ok {
				at := placesIn(file, lines, start)(m[0], m[1])
				out = append(out, maker{WhyOtherMaker, k.tool, at})
			}
		}
	}
	return out
}

// isKeyAt reports whether a text of JSON that ends there is the name of a value.
func isKeyAt(line string, end int) bool {
	rest, ok := strings.CutPrefix(line[end:], `"`)
	return ok && strings.HasPrefix(strings.TrimLeft(rest, " \t"), ":")
}

// How the libraries are taken in by the code, by the end of its file's name.
// The name is the last group that matched.
var (
	importsJS = regexp.MustCompile(`(?:\bfrom|\brequire\(|\bimport\(?)\s*['"]([^'"\n]+)['"]`)
	importsPy = regexp.MustCompile(`(?m)^[ \t]*(?:from|import)[ \t]+(alembic|sqlalchemy|flask_sqlalchemy|flask_migrate|sqlmodel|django\.db|peewee|playhouse|tortoise|pony|yoyo|piccolo)\b`)
	importsOf = map[string]*regexp.Regexp{
		".java": importsJava, ".kt": importsJava, ".kts": importsJava, ".scala": importsJava, ".groovy": importsJava,
		".cs": importsNet, ".fs": importsNet, ".vb": importsNet,
		".php":   regexp.MustCompile(`\b(Illuminate\\(?:Database|Support\\Facades\\Schema)|Doctrine\\(?:ORM|Migrations|DBAL\\Schema)|Phinx\\|Cake\\ORM|Migrations\\AbstractMigration|yii\\db\\Migration|CodeIgniter\\Database)`),
		".rb":    regexp.MustCompile(`\b(ActiveRecord::|Sequel\.(?:migration|connect)|ROM::SQL)`),
		".rs":    regexp.MustCompile(`\buse\s+(?:::)?(sea_orm|sea_orm_migration|sea_query|barrel|rbatis)\b`),
		".swift": regexp.MustCompile(`(?m)^[ \t]*import[ \t]+(Fluent\w*)`),
		".ex":    importsEx, ".exs": importsEx, ".py": importsPy,
	}
	importsJava = regexp.MustCompile(`\b(org\.flywaydb\.core\.api\.migration|org\.hibernate|javax\.persistence|jakarta\.persistence|liquibase\.|org\.jetbrains\.exposed|io\.ebean|org\.ktorm)`)
	importsNet  = regexp.MustCompile(`\b(Microsoft\.EntityFrameworkCore|System\.Data\.Entity|FluentMigrator|NHibernate|LinqToDB|SqlSugar|FreeSql)\b`)
	importsEx   = regexp.MustCompile(`\buse\s+(Ecto\.(?:Migration|Schema|Repo))\b`)
)

// makersInOther looks for the libraries in code that is not read; its comments
// are blank.
func makersInOther(file, src string) (out []maker) {
	ext := strings.ToLower(path.Ext(file))
	var lines []int
	add := func(tool string, m []int) {
		if lines == nil {
			lines = linesOf(src)
		}
		out = append(out, maker{WhyOtherMaker, tool, placesIn(file, lines, 0)(m[2], m[3])})
	}
	switch ext {
	case ".prisma":
		return []maker{{WhyOtherMaker, ToolPrisma, Place{File: file, Line: 1}}}
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".vue", ".svelte":
		for _, m := range importsJS.FindAllStringSubmatchIndex(src, -1) {
			name := src[m[2]:m[3]]
			if parts := strings.SplitN(name, "/", 3); strings.HasPrefix(name, "@") && len(parts) > 2 {
				name = parts[0] + "/" + parts[1]
			} else if !strings.HasPrefix(name, "@") {
				name = parts[0] // knex/types
			}
			if k, ok := find("js", strings.ToLower(name)); ok {
				add(k.tool, m)
			}
		}
	default:
		if imports := importsOf[ext]; imports != nil {
			if m := imports.FindStringSubmatchIndex(src); m != nil {
				add("", m)
			}
		}
	}
	return out
}

// goSteps is a migration of goose that is written in Go.
var goSteps = regexp.MustCompile(`\b(?:AddMigration|AddNamedMigration|NewGoMigration|WithGoMigrations)`)

func makersInGo(file string, src []byte, imports []string) (out []maker) {
	for _, imported := range imports {
		k, ok := find("go", imported)
		if !ok && (!strings.HasPrefix(imported, "github.com/pressly/goose") || !goSteps.Match(src)) {
			continue
		}
		start := max(bytes.Index(src, []byte(imported)), 0)
		line := 1 + bytes.Count(src[:start], []byte("\n"))
		out = append(out, maker{WhyOtherMaker, k.tool, Place{File: file, Line: line, Start: start, End: start + len(imported)}})
	}
	return out
}

// makersInDamaged is for a file of Go that cannot be read, as while it is being
// typed in: what it takes in stands before the damage, or it was seen before.
func (p *project) makersInDamaged(f sourceFile) (out []maker) {
	if file, _ := parser.ParseFile(gotoken.NewFileSet(), f.path, f.src, parser.ImportsOnly); file != nil {
		var imports []string
		for _, spec := range file.Imports {
			if name, err := strconv.Unquote(spec.Path.Value); err == nil {
				imports = append(imports, name)
			}
		}
		out = makersInGo(f.path, f.src, imports)
	}
	if old := p.old.gos[f.path]; len(out) == 0 && old != nil {
		return old.makers
	}
	return out
}

// Files that are SQL by their name and are not read: of a template nobody
// knows what it will be.
var otherSQL = regexp.MustCompile(`(?i)\.(?:pgsql|psql|ddl|mysql|plsql|dbml|sql\.(?:tmpl|tpl|gotmpl|gotpl|template|erb|j2|jinja2?|mustache|hbs|ejs|in|gz|bz2|xz|zst|zip))$`)

// isOtherTest reports whether a file in another language is a test, by the
// habits of any of them: Go's are never read.
func isOtherTest(file string) bool {
	parts := strings.Split(strings.ToLower(file), "/")
	for _, folder := range parts[:len(parts)-1] {
		switch folder {
		case "test", "tests", "__tests__", "__mocks__", "spec", "specs", "androidtest":
			return true
		}
	}
	return testName.MatchString(path.Base(file))
}

var testName = regexp.MustCompile(`^(?:test_.*|conftest)\.py$|[._](?:test|tests|spec)\.\w+$|[a-z0-9]Tests?\.(?:java|kt|cs|php|scala|groovy|swift|fs|vb)$`)

// withoutComments puts white space in the place of comments. Where it cannot be
// told what is one, it stays.
func withoutComments(ext, src string) string {
	slashes, hash := true, false
	switch ext {
	case ".py", ".rb", ".ex", ".exs", ".pl", ".pm", ".sh", ".graphql":
		slashes, hash = false, true
	case ".php":
		hash = true
	case ".lua", ".vb":
		return src
	}
	if !(slashes && strings.Contains(src, "/")) && !(hash && strings.Contains(src, "#")) {
		return src
	}
	out := []byte(src)
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	for i := 0; i < len(src); {
		c := src[i]
		// In /\/*$/ and [^/*] none begins, nor in src/* between the tags of JSX.
		inPattern := i > 0 && (src[i-1] == '\\' || src[i-1] == '[' || src[i-1] == '^' || isWordByte(src[i-1]))
		switch {
		case (c == '"' || c == '\'') && i+2 < len(src) && src[i+1] == c && src[i+2] == c: // of Python and others
			end := strings.Index(src[i+3:], src[i:i+3])
			if end < 0 {
				return string(out)
			}
			i += 3 + end + 3
		case c == '"' || c == '\'' || c == '`' && slashes:
			for i++; i < len(src) && src[i] != c && (src[i] != '\n' || c == '`' || ext == ".php" || ext == ".sh"); i++ {
				if src[i] == '\\' {
					i++
				}
			}
			i++
		case hash && c == '#' && !strings.HasPrefix(src[i:], "#{") && !strings.HasPrefix(src[i:], "#[") && (i == 0 || src[i-1] <= ' ' || src[i-1] == ';'),
			slashes && strings.HasPrefix(src[i:], "//") && (i == 0 || src[i-1] != ':') && !inPattern:
			end := strings.IndexByte(src[i:], '\n')
			if end < 0 {
				end = len(src) - i
			}
			blank(i, i+end)
			i += end
		case slashes && strings.HasPrefix(src[i:], "/*") && !inPattern:
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return string(out)
			}
			blank(i, i+2+end+2)
			i += 2 + end + 2
		default:
			i++
		}
	}
	return string(out)
}

// otherFacts is what is kept of a file in a language that is not read.
func otherFacts(file, src string) sqlFacts {
	if isOtherTest(file) {
		return sqlFacts{}
	}
	src = withoutComments(strings.ToLower(path.Ext(file)), src)
	f := sqlFacts{strays: straysInOther(file, src), makers: makersInOther(file, src)}
	language, ok := manifestOf(file)
	if ok {
		f.makers = append(f.makers, makersInManifest(file, language, src)...)
	}
	if ok || listsModules.MatchString(path.Base(file)) {
		f.modules = modulesIn(file, src)
	}
	return f
}

// findMakers looks through the files that are neither code nor SQL. A manifest
// says it best, so what they show comes before what the code did.
func (p *project) findMakers() {
	inCode := p.makers
	p.makers = nil
	defer func() { p.makers = append(p.makers, inCode...) }()
	listed := map[string]bool{} // the folders with a manifest, by language
	p.atlas, p.modules, p.listed = map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, file := range p.all {
		if path.Base(file) == "atlas.sum" {
			p.atlas[folderOf(file)] = true
		}
		if language, ok := manifestOf(file); ok {
			listed[folderOf(file)+"\x00"+language] = true
			p.modules[folderOf(file)] = true
		}
		if listsModules.MatchString(path.Base(file)) {
			p.modules[folderOf(file)], p.listed[folderOf(file)] = true, true
		}
	}
	for _, file := range p.all {
		ext := strings.ToLower(path.Ext(file))
		if ext == ".go" || otherLanguages[ext] {
			continue
		}
		if otherSQL.MatchString(file) && !isOtherTest(file) {
			p.makers = append(p.makers, maker{WhyNotRead, "", Place{File: file, Line: 1}})
			continue
		}
		language, isManifest := manifestOf(file)
		if !isManifest {
			if language = locks[strings.ToLower(path.Base(file))]; language != "" && listed[folderOf(file)+"\x00"+language] {
				continue
			}
		}
		log := ext == ".xml" || ext == ".yaml" || ext == ".yml" || ext == ".json" && strings.Contains(strings.ToLower(file), "changelog")
		log = log || ext == ".hcl"
		script, list := isScript(file), listsModules.MatchString(path.Base(file))
		if language == "" && !log && !script && !list || isOtherTest(file) {
			continue
		}
		if p.stopped() {
			return
		}
		f := p.load(file)
		if f.why != "" {
			if language != "" || script || strings.Contains(strings.ToLower(file), "changelog") {
				p.makers = append(p.makers, maker{f.why, "", Place{File: file, Line: 1}})
			}
			continue
		}
		facts, ok := p.old.sql[file]
		if !ok || facts.hash != f.hash {
			facts = keptFacts{hash: f.hash}
			src := string(f.src)
			switch {
			case language != "":
				facts.makers = makersInManifest(file, language, src)
				if path.Base(file) == "package.json" {
					more, runs := makersInScript(file, scriptsOfNPM(src), p.stopped)
					facts.makers, facts.runs = append(facts.makers, more...), runs
				}
			case path.Base(file) == "db_schema.xml": // of Magento
				facts.makers = []maker{{WhyNotRead, "", Place{File: file, Line: 1}}}
			case ext == ".hcl":
				if m := tableOfAtlas.FindStringIndex(src); m != nil {
					facts.makers = []maker{{WhyNotRead, "atlas", placesIn(file, linesOf(src), 0)(m[0], m[1])}}
				}
			case script:
				facts.makers, facts.runs = makersInScript(file, src, p.stopped)
			case strings.Contains(src, "databaseChangeLog"):
				start := strings.Index(src, "databaseChangeLog")
				facts.makers = []maker{{WhyNotRead, "", placesIn(file, linesOf(src), 0)(start, start+len("databaseChangeLog"))}}
			}
			if isManifest || list {
				facts.modules = modulesIn(file, src)
			}
			if p.stopped() {
				return // what a script says may not be all
			}
		}
		p.now.sql[file] = facts
		p.makers = append(p.makers, facts.makers...)
		p.link(file, facts.modules)
		for _, name := range facts.runs {
			if !p.hasScript(name) {
				p.makers = append(p.makers, maker{WhyNotRead, "", Place{File: file, Line: 1}})
				break
			}
		}
	}
}

// tableOfAtlas is a table in a schema of Atlas.
var tableOfAtlas = regexp.MustCompile(`(?m)^[ \t]*table[ \t]+"`)

// listsModules is the files that say which modules are built together.
var listsModules = regexp.MustCompile(`(?i)^(?:.*\.slnx?|directory\.build\.props|go\.work|settings\.gradle(?:\.kts)?|pnpm-workspace\.yaml|lerna\.json|nx\.json|turbo\.json|rush\.json)$`)

// Paths that lead out of the folder of a manifest, to another module.
var (
	leadsOut     = regexp.MustCompile("(?m)(?:^|[\\s\"'=:(>,\\[`])(\\.\\.(?:[/\\\\][^\\s\"'<>,;)\\]`]*)?)(?:$|[\\s\"'<,;)\\]`])")
	leadsOutJSON = regexp.MustCompile(`"(?:(?:file|link|portal|workspace):)?(\.\.(?:[/\\][^"]*)?)"`)
	byItsName    = regexp.MustCompile(`"workspace:[^."/]`)
)

// anyModule is a module that is named and lies nobody says where.
const anyModule = "*"

// modulesIn gives the folders outside its own that a manifest, or a list of
// modules, names.
func modulesIn(file, src string) (out []string) {
	paths := leadsOut
	if json := strings.ToLower(path.Ext(file)) == ".json"; json {
		if paths = leadsOutJSON; byItsName.MatchString(src) && !strings.Contains(src, `"workspaces"`) {
			out = append(out, anyModule)
		}
	} else {
		mark := "#"
		if base := path.Base(file); base == "go.mod" || base == "go.work" || strings.HasPrefix(base, "settings.gradle") || strings.HasPrefix(base, "build.gradle") {
			mark = "//"
		}
		var b strings.Builder
		for line := range strings.Lines(src) {
			line, _, _ = strings.Cut(line, mark)
			b.WriteString(line + "\n")
		}
		src = b.String()
	}
	for _, m := range paths.FindAllStringSubmatch(src, -1) {
		to, _, _ := strings.Cut(strings.ReplaceAll(m[1], `\`, "/"), "*")
		if to = path.Join(folderOf(file), to); !slices.Contains(out, to) {
			out = append(out, to)
		}
	}
	return out
}

// link is a module that a file names.
type link struct{ file, to string }

func (p *project) link(file string, folders []string) {
	for _, to := range folders {
		p.links = append(p.links, link{file, to})
	}
}

// sortLinks finds which programs name which: those that a list names are built
// together, and one that a manifest names is a part of what the manifest is of.
func (p *project) sortLinks() {
	p.names, p.namedBy = map[string][]string{}, map[string][]string{}
	add := func(from, to string) {
		if from != to && !slices.Contains(p.names[from], to) {
			p.names[from] = append(p.names[from], to)
			p.namedBy[to] = append(p.namedBy[to], from)
		}
	}
	for _, l := range p.links {
		from := p.programOf(l.file)
		var to []string
		switch at := p.programOf(l.to + "/x"); {
		case l.to == anyModule && (from != folderOf(l.file) || p.listed[from]), l.to == "..", strings.HasPrefix(l.to, "../"):
			continue // it is one of the list there; out of the project
		case l.to == anyModule, l.to == ".":
			to = []string{""}
		case at != ".":
			to = []string{at}
		default: // a folder with modules in it
			for folder := range p.modules {
				if strings.HasPrefix(folder, l.to+"/") {
					to = append(to, p.programOf(folder+"/x"))
				}
			}
			slices.Sort(to)
		}
		list := listsModules.MatchString(path.Base(l.file)) || path.Base(l.file) == "pom.xml"
		p.oneProgram = p.oneProgram || list && slices.Contains(to, "")
		for _, at := range to {
			if add(from, at); list {
				add(at, from)
			}
		}
	}
}

// partsOf gives the programs that are built with some: who names them, one
// through another, and all that these and they themselves name. "" stands for
// every program.
func (p *project) partsOf(programs []string) []string {
	reach := func(next map[string][]string, seen []string) []string {
		for i := 0; i < len(seen); i++ {
			for _, at := range next[seen[i]] {
				if !slices.Contains(seen, at) {
					seen = append(seen, at)
				}
			}
		}
		return seen
	}
	// Who names all names these.
	users := reach(p.namedBy, append(slices.Clone(programs), ""))
	users = slices.DeleteFunc(users, func(at string) bool { return at == "" })
	return reach(p.names, users)
}

// programOf is the highest folder above a file with a manifest or a list of
// modules, "." for none: what lies below it may be one program. Two of them that
// lie beside each other are two.
func (p *project) programOf(file string) string {
	out := "."
	for folder := folderOf(file); folder != "." && folder != "/"; folder = path.Dir(folder) {
		if p.modules[folder] {
			out = folder
		}
	}
	if p.modules["."] {
		return "."
	}
	return out
}

// sortMakers puts the makers by their programs, and all of them under "". One
// of a kind is enough.
func (p *project) sortMakers() {
	p.sortLinks()
	p.makersAt = map[string][]maker{}
	for _, m := range p.makers {
		for _, at := range []string{"", p.programOf(m.at.File)} {
			if !slices.ContainsFunc(p.makersAt[at], func(o maker) bool { return o.why == m.why && o.tool == m.tool }) {
				p.makersAt[at] = append(p.makersAt[at], m)
			}
		}
	}
}

// openBy gives what else has a hand in a database, nil when it is closed.
func (p *project) openBy(db *Database) *unread {
	if !db.Whole {
		return &unread{db.Why, db.WhyAt}
	}
	inGo, inSQL := -1, false
	for i, s := range db.Sources {
		if strings.HasSuffix(s.File, ".go") {
			inGo = max(inGo, i)
		} else {
			inSQL = true
		}
	}
	if inGo >= 0 && inSQL {
		return &unread{WhyOtherMaker, &db.Sources[inGo]}
	}
	var own []string
	for _, s := range db.Sources {
		if at := p.programOf(s.File); !slices.Contains(own, at) {
			own = append(own, at)
		}
	}
	// Of one that stands nowhere it is not known whose it is.
	places := append(p.partsOf(own), ".")
	if p.oneProgram || slices.Contains(own, ".") || slices.Contains(places, "") {
		places = []string{""}
	}
	for _, at := range places {
		for _, m := range p.makersAt[at] {
			if m.tool != "" && (m.tool == db.Tool || m.tool == "atlas" && p.atlas[db.ID]) {
				continue // the files that were read are all it does
			}
			return &unread{m.why, &m.at}
		}
	}
	return nil
}
