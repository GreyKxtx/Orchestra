package dbschema

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"
)

// maxFile is the size of a file that is still read. A larger one is a dump of
// rows, as a rule; when it may be a part of a schema, the schema is not whole.
const maxFile = 1 << 20

// Folders with nothing of the project's own database in them. So are those
// whose names begin with "." or "_".
var otherFolders = map[string]bool{
	"testdata": true, "vendor": true, "node_modules": true, "example": true, "examples": true,
}

// isRead reports whether a file is one of the project's own.
func isRead(file string) bool {
	parts := strings.Split(file, "/")
	for _, folder := range parts[:len(parts)-1] {
		if otherFolders[strings.ToLower(folder)] || strings.HasPrefix(folder, "_") || strings.HasPrefix(folder, ".") && folder != "." && folder != ".." {
			return false
		}
	}
	return !strings.HasSuffix(file, "_test.go")
}

// folderOf is the folder of a file, "." for the project itself.
func folderOf(file string) string { return path.Dir(file) }

// The languages in which the names of tables are looked for. Go is read.
var otherLanguages = map[string]bool{
	".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".vue": true, ".svelte": true,
	".py": true, ".rb": true, ".php": true, ".java": true, ".kt": true, ".kts": true, ".scala": true, ".groovy": true,
	".cs": true, ".fs": true, ".vb": true, ".rs": true, ".swift": true, ".dart": true, ".ex": true, ".exs": true,
	".c": true, ".cc": true, ".cpp": true, ".h": true, ".hpp": true, ".m": true, ".lua": true, ".pl": true, ".pm": true,
	".prisma": true, ".graphql": true,
}

type way int

const (
	wayUp    way = iota
	wayDown      // how a migration is undone
	wayAgain     // Flyway runs it after all the others, whenever it changes
)

// stepName is what the name of a migration says.
type stepName struct {
	folder  string // of all the migrations
	tool    string // "" when any of them may have it
	version string // as written
	number  []string
	name    string
	way     way
	sure    bool // that it is the way back: it says so after a point
	// byFolder is for one that is sure only by the folder it lies in, which may
	// be named after something else.
	byFolder bool
}

var (
	flywayName = regexp.MustCompile(`^([VUR])([0-9]+(?:[._][0-9]+)*)?__(.*)\.sql$`)
	numbered   = regexp.MustCompile(`^([0-9]+(?:[.][0-9]+)*)(?:[-_. ]+(.*))?$`)
	dated      = regexp.MustCompile(`^((?:19|20)[0-9]{2})[-_.]([0-9]{2})[-_.]([0-9]{2})(?:[-_.T]([0-9]{2})[-_.]?([0-9]{2})[-_.]?([0-9]{2}))?(?:[-_. ]+(.*))?$`)
	wayBack    = regexp.MustCompile(`(?i)(?:^|[-_. ])(?:down|rollback|undo|revert)$`)
	wayOn      = regexp.MustCompile(`(?i)[.]up$`)
)

var backFolders = map[string]bool{"down": true, "rollback": true, "rollbacks": true, "undo": true, "revert": true}

// readStepName reads the name of a file of SQL as the one of a migration. ok
// is false for one that has no number.
func readStepName(file string) (s stepName, ok bool) {
	folder, base := folderOf(file), path.Base(file)
	s.folder = folder
	if m := flywayName.FindStringSubmatch(base); m != nil && (m[1] == "R") == (m[2] == "") {
		s.tool, s.version, s.name = ToolFlyway, m[2], m[3]
		s.number = strings.FieldsFunc(m[2], func(r rune) bool { return r == '.' || r == '_' })
		s.way = map[string]way{"V": wayUp, "U": wayDown, "R": wayAgain}[m[1]]
		s.sure = s.way == wayDown
		return s, true
	}
	stem := strings.TrimSuffix(base, path.Ext(base))
	switch strings.ToLower(stem) {
	case "migration", "up", "down": // <time>_x/migration.sql
		if s.version, s.name, s.number = readNumber(path.Base(folder)); s.number == nil {
			return s, false
		}
		s.folder = folderOf(folder)
		if strings.EqualFold(stem, "migration") {
			s.tool = ToolPrisma
		} else {
			s.tool = ToolNumbered
		}
		if strings.EqualFold(stem, "down") {
			s.way, s.sure = wayDown, true
		}
		return s, true
	}
	if rest := wayOn.ReplaceAllString(stem, ""); rest != stem {
		stem, s.tool = rest, ToolMigrate
	} else if rest := wayBack.ReplaceAllString(stem, ""); rest != stem && rest != "" {
		// 003_add_rollback.sql may be a step forward: see migrationFolder.read.
		if s.sure = stem[len(rest)] == '.'; s.sure {
			s.tool = ToolMigrate
		}
		stem, s.way = rest, wayDown
	}
	if s.version, s.name, s.number = readNumber(stem); s.number == nil {
		return s, false
	}
	if backFolders[strings.ToLower(path.Base(folder))] {
		s.byFolder = !s.sure
		s.folder, s.way, s.sure = folderOf(folder), wayDown, true
	}
	return s, true
}

// readNumber parts "0012_add_users" and "2024-01-31_add_users".
func readNumber(stem string) (version, name string, number []string) {
	if m := dated.FindStringSubmatch(stem); m != nil {
		version = strings.TrimRight(strings.TrimSuffix(stem, m[7]), "-_. ")
		number := strings.Join(m[1:7], "")
		return version, m[7], []string{number + strings.Repeat("0", len("20060102150405")-len(number))}
	}
	if m := numbered.FindStringSubmatch(stem); m != nil {
		return m[1], m[2], strings.Split(m[1], ".")
	}
	return "", "", nil
}

// compareNumbers compares versions part by part, each as a number however long
// it is. What is not there is 0.
func compareNumbers(a, b []string) int {
	for i := range max(len(a), len(b)) {
		of := func(parts []string) string {
			if i < len(parts) {
				return strings.TrimLeft(parts[i], "0")
			}
			return ""
		}
		x, y := of(a), of(b)
		if c := cmp.Or(cmp.Compare(len(x), len(y)), strings.Compare(x, y)); c != 0 {
			return c
		}
	}
	return 0
}

// The lines that part a file into what a migration does and how it is undone.
var sectionLine = regexp.MustCompile(`(?i)^[ \t]*--[ \t]*(\+goose|\+migrate|migrate:)[ \t]*(up|down)\b`)

var toolOfLine = map[string]string{"+goose": ToolGoose, "+migrate": ToolSQLMigrate, "migrate:": ToolDbmate}

// sections parts a file at its marks; tool is "" when it has none. What stands
// before the first mark is run by no tool.
func sections(sql string) (tool string, up, down [][2]int) {
	from, back := -1, false
	add := func(to int) {
		if from < 0 {
			return
		}
		if back {
			down = append(down, [2]int{from, to})
		} else {
			up = append(up, [2]int{from, to})
		}
	}
	for start := 0; start < len(sql); {
		end := len(sql)
		if n := strings.IndexByte(sql[start:], '\n'); n >= 0 {
			end = start + n + 1
		}
		if m := sectionLine.FindStringSubmatch(sql[start:end]); m != nil {
			add(start)
			tool = cmp.Or(tool, toolOfLine[strings.ToLower(m[1])])
			from, back = end, strings.EqualFold(m[2], "down")
		}
		start = end
	}
	add(len(sql))
	return tool, up, down
}

// undoesAnything reports whether the way back of a migration does something. An
// empty one, and SELECT 1, are there to please the tool.
func undoesAnything(sql string) bool {
	toks, _ := lex(sql)
	for _, stmt := range split(toks) {
		stmt = code("", stmt)
		if len(stmt) == 0 || stmt[0].is("SELECT") && !slices.ContainsFunc(stmt, func(t token) bool { return t.is("FROM") || t.text == "(" }) {
			continue
		}
		if stmt[0].is("BEGIN") || stmt[0].is("COMMIT") || stmt[0].is("END") || stmt[0].is("START") || stmt[0].is("SET") {
			continue
		}
		return true
	}
	return false
}

// What a DO block of PostgreSQL has in it when it changes tables.
var blockChanges = regexp.MustCompile(`(?i)\b(?:CREATE|ALTER|DROP)\s[^;]*\b(?:TABLE|INDEX)\b`)

// aboutTables reports whether a text makes a table, and whether it makes or
// changes any.
func aboutTables(toks []token) (makes, changesAny bool) {
	for _, stmt := range split(toks) {
		c := &cursor{toks: code("", stmt)}
		// Neither names a table, and either may change some.
		if c.see("DROP", "SCHEMA") || c.see("DROP", "DATABASE") || c.see("DO") && slices.ContainsFunc(c.toks, func(t token) bool {
			return t.kind == text && blockChanges.MatchString(t.text)
		}) {
			changesAny = true
			continue
		}
		verb, index, ok := tableStatement(c)
		makes = makes || ok && verb == "CREATE" && !index
		changesAny = changesAny || ok
	}
	return makes, changesAny
}

// nameOfDatabase is a word for the folder a schema is in: the last one that
// does not only say that a schema is there.
func nameOfDatabase(folder string) string {
	parts := strings.Split(folder, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		switch p := strings.ToLower(parts[i]); p {
		case "migrations", "migration", "migrate", "db", "database", "sql", "schema", "schemas", "up", "prisma", "drizzle", "", ".", "..",
			"internal", "pkg", "src", "resources", "main", "store", "storage":
		default:
			return parts[i]
		}
	}
	return "database"
}

// linesOf is where every line of a file begins.
func linesOf(sql string) []int {
	lines := []int{0}
	for i := 0; i < len(sql); i++ {
		if sql[i] == '\n' {
			lines = append(lines, i+1)
		}
	}
	return lines
}

// placesIn makes the places of a stretch of a file that begins at base.
func placesIn(file string, lines []int, base int) func(start, end int) Place {
	return func(start, end int) Place {
		return Place{File: file, Line: lineAt(lines, base+start), Start: base + start, End: base + end}
	}
}
