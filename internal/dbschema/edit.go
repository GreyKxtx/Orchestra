package dbschema

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

// Edit is one change of a schema that is asked for.
type Edit struct {
	Kind    string  `json:"kind"` // see the kinds below
	Table   string  `json:"table"`
	Column  string  `json:"column,omitempty"`
	To      string  `json:"to,omitempty"` // the new name
	Type    string  `json:"type,omitempty"`
	NotNull bool    `json:"not_null,omitempty"`
	Default *string `json:"default,omitempty"` // as SQL writes it
	Index   string  `json:"index,omitempty"`
}

// The kinds of Edit.Kind.
const (
	EditAddColumn    = "add_column"
	EditRenameColumn = "rename_column"
	EditDropIndex    = "drop_index"
)

// maxEdits is how many edits one proposal takes.
const maxEdits = 100

// FileChange is a file as it is to be. Before is what it was read as, for who
// writes it to see that it is still the same.
type FileChange struct {
	Path   string `json:"path"`
	Before string `json:"before"`
	After  string `json:"after"`
	New    bool   `json:"new,omitempty"`
}

// Proposal is what would do the edits; nothing of it is written. ByHand is the
// places the edits concern and no file here changes.
type Proposal struct {
	Files  []FileChange `json:"files"`
	ByHand []Hand       `json:"by_hand,omitempty"`
	Notes  []string     `json:"notes,omitempty"` // codes, see Note*
	// Rebuilt is the tables that are made anew in a database that is there, and
	// lose their rows; see NoteTableIsRebuilt.
	Rebuilt []string `json:"rebuilt,omitempty"`
}

// The notes of a proposal.
const (
	NoteNoRollback            = "no_rollback"                // the tool, or the folder, keeps no way back
	NoteRenameNeedsSQLite     = "needs_sqlite_3_25"          // RENAME COLUMN
	NoteRollbackNeedsSQLite   = "rollback_needs_sqlite_3_35" // DROP COLUMN
	NoteRenameNeedsMySQL      = "needs_mysql_8"              // RENAME COLUMN; MariaDB has it since 10.5
	NoteSeveralStatements     = "needs_multi_statements"     // a connection of MySQL takes one statement at a time unless told otherwise
	NoteOrderByNumber         = "order_by_number"            // by its name alone the new file comes before the last one
	NoteIndexComesBackPlain   = "index_comes_back_plain"     // what was said of the index after it was made is not in the way back
	NoteTableIsRebuilt        = "table_is_rebuilt"           // a database that is there loses what its tables hold: they are made anew
	NoteOldDatabasesKeepIndex = "old_databases_keep_index"   // only one that is made from now on is without the index
)

// Refusal says why there is no proposal: one edit that cannot be done safely is
// the end of all of them.
type Refusal struct {
	Code string `json:"code"`         // see Refuse*
	Edit int    `json:"edit"`         // its number; -1 when it is not about one
	At   *Place `json:"at,omitempty"` // what stands in the way
}

func (r *Refusal) Error() string {
	at := ""
	if r.At != nil {
		at = fmt.Sprintf(" (%s:%d)", r.At.File, r.At.Line)
	}
	if r.Edit < 0 {
		return "the schema cannot be edited: " + r.Code + at
	}
	return fmt.Sprintf("edit %d cannot be done: %s%s", r.Edit, r.Code, at)
}

// The codes of a refusal. RefusalCodes lists them.
const (
	// Of the database.
	RefuseStale         = "stale"                // it is not there, or not as it was when the edit was made
	RefuseNoUpgradePath = "no_upgrade_path"      // nothing in its files makes an old one into a new one, or it is not certain what does
	RefuseGenerated     = "generated_migrations" // a tool writes its migrations out of something else
	RefuseDialect       = "unknown_dialect"      // and the dialects write this differently
	RefuseOpen          = "open_database"        // it was not read whole, or something else changes it too
	RefuseSettings      = "depends_on_settings"  // what a name means there is set outside of the migration
	RefuseNotVerified   = "not_verified"         // the files, read again, do not give the schema that was asked for

	// Of the table.
	RefusePartialTable = "partial_table"     // it was not read whole
	RefuseElsewhere    = "changed_elsewhere" // a text that was not read as a part of the schema names it
	RefuseOtherMaker   = "other_maker"       // the migrations do not make it
	RefuseVirtual      = "virtual_table"

	// Of the edit.
	RefuseBadEdit       = "bad_edit"          // no such kind, what it needs is not there, or what it has no use for is
	RefuseUnknownName   = "unknown_name"      // the table, the field or the index is not there
	RefuseBadName       = "bad_name"          // it is not a plain name, or a word of SQL
	RefuseCapitals      = "name_has_capitals" // PostgreSQL makes them small unless every query has quotes
	RefuseNameTaken     = "name_taken"
	RefuseNeedsDefault  = "not_null_needs_default" // the rows that are there would have nothing
	RefuseDefault       = "default_not_plain"      // not a number, a text, NULL, TRUE, FALSE or the time now
	RefuseDefaultType   = "default_not_of_type"    // a server would not take it for a field of this type
	RefuseDefaultMoves  = "default_not_constant"   // SQLite adds no field with a default that is another one each time
	RefuseNoDefault     = "type_without_default"   // no default is known for the type, and one is given or NOT NULL asks for one
	RefuseBadType       = "bad_type"
	RefuseUniqueIndex   = "unique_index"   // it is a rule for the rows
	RefuseImplicitIndex = "implicit_index" // a key or a rule of the table makes it
	RefuseKeyColumn     = "key_column"     // a link of a table leads to it
	RefuseInUse         = "in_use"         // the server would refuse, or a migration that runs again would fail
	RefuseMayBeInUse    = "may_be_in_use"  // the same, if an expression that is older than a renaming means it
	RefuseNoWayBack     = "no_way_back"    // how the index was made cannot be told
)

// RefusalCodes is every code a Refusal may have.
var RefusalCodes = []string{
	RefuseStale, RefuseNoUpgradePath, RefuseGenerated, RefuseDialect, RefuseOpen, RefuseSettings, RefuseNotVerified,
	RefusePartialTable, RefuseElsewhere, RefuseOtherMaker, RefuseVirtual,
	RefuseBadEdit, RefuseUnknownName, RefuseBadName, RefuseCapitals, RefuseNameTaken, RefuseNeedsDefault, RefuseDefault, RefuseDefaultType,
	RefuseDefaultMoves, RefuseNoDefault, RefuseBadType, RefuseUniqueIndex, RefuseImplicitIndex, RefuseKeyColumn, RefuseInUse, RefuseMayBeInUse,
	RefuseNoWayBack,
}

// NoteCodes is every code Proposal.Notes may have.
var NoteCodes = []string{
	NoteNoRollback, NoteRenameNeedsSQLite, NoteRollbackNeedsSQLite, NoteRenameNeedsMySQL, NoteSeveralStatements, NoteOrderByNumber,
	NoteIndexComesBackPlain, NoteTableIsRebuilt, NoteOldDatabasesKeepIndex,
}

// Propose gives a migration that does the edits, one after another, to the
// database dbID, or the Go files with a schema that has them; version is the
// Version it had when they were made. No migration that is there changes; the
// queries follow a field to its new name.
//
// The error is that of ctx or a *Refusal. The files are read again with the new
// ones among them: a proposal is given only when that gives the schema that was
// asked for, and the way back the one there was.
func (r *Reader) Propose(ctx context.Context, in Input, dbID, version string, edits []Edit, now time.Time) (*Proposal, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, dbs, err := r.pass(ctx, in)
	if err != nil {
		return nil, err
	}
	n := slices.IndexFunc(dbs, func(db Database) bool { return db.ID == dbID })
	if n < 0 || dbs[n].Version != version {
		return nil, &Refusal{Code: RefuseStale, Edit: -1}
	}
	if len(edits) == 0 || len(edits) > maxEdits {
		return nil, &Refusal{Code: RefuseBadEdit, Edit: -1}
	}
	e, refused := p.editor(&dbs[n], n)
	if refused != nil {
		return nil, refused
	}
	for i := range edits {
		if p.stopped() {
			return nil, p.err
		}
		if refused := e.edit(&edits[i]); refused != nil {
			refused.Edit = i
			return nil, refused
		}
	}
	var step *newStep
	if e.goes == nil {
		var ok bool
		if step, ok = e.folder.next(e.slug(edits), now, e.up, e.down); !ok {
			return nil, &Refusal{Code: RefuseNotVerified, Edit: -1}
		}
	} else if refused := e.goChanges(); refused != nil {
		return nil, refused
	}
	e.follow()
	changed, refused := e.changed()
	if p.stopped() {
		return nil, p.err
	}
	if refused != nil {
		return nil, refused
	}
	files := changed
	if step != nil {
		files = slices.Concat(step.files, changed)
	}
	out := &Proposal{Files: files, ByHand: e.hands(), Notes: e.notesWith(step), Rebuilt: e.rebuilt}
	if p.stopped() {
		return nil, p.err
	}
	if ok, err := e.verify(step, changed, now); err != nil {
		return nil, err
	} else if !ok {
		return nil, &Refusal{Code: RefuseNotVerified, Edit: -1}
	}
	return out, nil
}

// editor is a schema while edits are made to it, one after another.
type editor struct {
	p       *project
	db      *Database
	n       int              // the number of the database
	folder  *migrationFolder // nil when the tables stand in strings of Go
	goes    *inGo            // nil when they do not
	dialect string
	s       *schemaState // for its names alone
	facts   *historyFacts
	tables  []Table // as the edits so far leave them
	byName  map[string]int
	edited  map[int]bool // the tables that are the editor's own
	renamed map[int]bool

	was      map[int][]string    // of the tables that are edited, the names the fields have in the files, "" for a new one
	splices  map[string][]splice // what changes in the files that are there
	expected map[int]reading     // what the queries that are changed ask for then, by their number
	asks     map[string]asking   // see index

	up, down []string // statements; down in the order of up
	hand     []Hand
	dropped  []droppedIndex
	notes    map[string]bool
	rebuilt  []string
}

// droppedIndex is an index that is gone, in small letters.
type droppedIndex struct{ table, name string }

func refuse(code string, at *Place) *Refusal { return &Refusal{Code: code, Edit: -1, At: at} }

// editor looks at what is asked of the database as a whole.
func (p *project) editor(db *Database, n int) (*editor, *Refusal) {
	if db.From != "migrations" && db.From != "go" {
		return nil, refuse(RefuseNoUpgradePath, nil)
	}
	var folder *migrationFolder
	for i := range p.history {
		f := &p.history[i]
		if slices.ContainsFunc(db.Sources, func(s Place) bool { return s.File == f.files[0].path }) {
			folder = f
		}
	}
	if db.From == "go" {
		folder = nil
	}
	switch {
	case folder == nil && db.From != "go":
		return nil, refuse(RefuseNotVerified, nil)
	case folder != nil && (folder.tool == ToolPrisma || folder.tool == ToolDrizzle || p.atlas[folder.id]):
		return nil, refuse(RefuseGenerated, nil)
	case !db.Whole:
		return nil, refuse(RefuseOpen, db.WhyAt)
	}
	if by, ok := p.evidence.silent[n]; ok {
		return nil, refuse(RefuseOpen, by.at)
	}
	if p.evidence.all != nil {
		return nil, refuse(RefuseOpen, p.evidence.all.at)
	}
	e := &editor{
		p: p, db: db, n: n, folder: folder, dialect: db.Dialect, s: newSchemaState(db.Dialect),
		tables: slices.Clone(p.schemas[n].Tables), byName: map[string]int{}, edited: map[int]bool{}, renamed: map[int]bool{}, notes: map[string]bool{},
		was: map[int][]string{}, splices: map[string][]splice{}, expected: map[int]reading{},
	}
	for i := range e.tables {
		e.byName[foldAs(e.dialect, e.tables[i].Name)] = i
	}
	if folder == nil {
		if refused := e.openGo(); refused != nil {
			return nil, refused
		}
		return e, nil
	}
	if folder.tool == ToolFlyway {
		folder.beside = p.newestBeside(folder)
	}
	e.facts = p.factsOfHistory(folder, e.dialect)
	if e.facts.settings != nil {
		return nil, refuse(RefuseSettings, e.facts.settings)
	}
	return e, nil
}

// historyFacts is what the model does not have of the statements of a history.
type historyFacts struct {
	settings *Place           // a statement that says what a name means, for others than its own file
	strict   bool             // SQLite: a table is STRICT
	renames  bool             // something is renamed
	moved    bool             // a table is, or it is not known what
	fields   map[string]bool  // the tables of which a field is, by the last part of the name
	guards   []guard          // MySQL: expressions of the tables
	routines []guard          // what the database keeps as a text and reads when it runs
	again    map[string]Place // the names in what runs after every other migration
	stars    []star
	enums    map[string]bool // PostgreSQL: the types that are lists of words; false for one that changed since
	newIndex bool            // an index was renamed
	told     map[string]bool // the indexes of which something was said after they were made, by the last part of the name
}

// star is a view, or what the database runs by itself, that takes all the fields
// of something.
type star struct {
	at     Place
	reason string
	names  map[string]bool
	row    bool // of the row a trigger runs for
	held   bool // the model has what is left of its kind at the end, see Database.ByHand
}

// guard is a text with names in it.
type guard struct {
	at    Place
	table string // whose it is, in small letters
	names map[string]bool
}

func newFacts() *historyFacts {
	return &historyFacts{again: map[string]Place{}, enums: map[string]bool{}, told: map[string]bool{}, fields: map[string]bool{}}
}

// factsOfHistory goes through the statements that make the schema.
func (p *project) factsOfHistory(f *migrationFolder, dialect string) *historyFacts {
	facts := newFacts()
	for _, m := range f.files {
		if m.way == wayDown {
			continue
		}
		lines := linesOf(m.sql)
		path := false // it says itself where names are looked for
		for _, up := range m.up {
			if p.stopped() {
				return facts
			}
			at := placesIn(m.path, lines, up[0])
			toks, _ := lexFor(dialect, blankMark(m.sql[up[0]:up[1]]))
			for i, stmt := range split(toks) {
				if i%1000 == 0 && p.stopped() {
					return facts
				}
				if stmt = code(dialect, stmt); len(stmt) > 0 {
					path = path || slices.ContainsFunc(stmt, func(t token) bool { return strings.Contains(strings.ToLower(t.text), "search_path") })
					facts.look(dialect, stmt, at)
					facts.lookAtTypes(dialect, stmt, path)
				}
				if m.way == wayAgain {
					for _, t := range stmt {
						for name := range namesIn(dialect, []token{t}) {
							if _, ok := facts.again[name]; !ok {
								facts.again[name] = at(t.start, t.end)
							}
						}
					}
				}
			}
		}
	}
	return facts
}

func (f *historyFacts) look(dialect string, stmt []token, at func(start, end int) Place) {
	has := func(words ...string) bool {
		return slices.ContainsFunc(stmt, func(t token) bool { return slices.ContainsFunc(words, t.is) })
	}
	first, place := stmt[0], placeOf(stmt, at)
	switch {
	case first.is("USE") && dialect != Postgres, first.is("ATTACH") && dialect != MySQL,
		first.is("ALTER") && len(stmt) > 1 && (stmt[1].is("ROLE") || stmt[1].is("USER") || stmt[1].is("DATABASE") || stmt[1].is("SYSTEM")) && has("search_path"):
		f.settings = cmp.Or(f.settings, &place)
	case first.is("CREATE") && has("TABLE") && has("STRICT"):
		f.strict = true
	case first.is("RENAME"), first.is("ALTER") && has("RENAME", "CHANGE"):
		f.renames = true
		f.renamedIn(dialect, stmt)
	}
	if first.is("CREATE") && slices.ContainsFunc(stmt[:min(len(stmt), 12)], func(t token) bool {
		return t.is("FUNCTION") || t.is("PROCEDURE") || t.is("EVENT") || t.is("TRIGGER")
	}) {
		f.routines = append(f.routines, guard{at: place, names: namesIn(dialect, stmt)})
	}
	f.lookAtStars(dialect, stmt, place)
	f.lookAtIndex(dialect, stmt)
	if dialect != MySQL && dialect != "" {
		return
	}
	c := &cursor{toks: stmt}
	if _, index, ok := tableStatement(c); !ok || index {
		return
	}
	_ = c.take("IF", "NOT", "EXISTS") || c.take("IF", "EXISTS")
	table := nameOf(dialect, c.next())
	for c.sign(".") {
		table = nameOf(dialect, c.next())
	}
	for !c.done() {
		var in []token
		switch {
		case c.take("PARTITION", "BY"):
			in = c.rest()
		case c.take("CHECK"), c.take("AS"):
			in, _ = c.group()
		default:
			c.next()
		}
		if len(in) > 0 {
			f.guards = append(f.guards, guard{placeOf(in, at), lastName(table), namesIn(dialect, in)})
		}
	}
}

// renamedIn keeps what a statement gives another name. An index is none of it,
// and nor is a field that CHANGE leaves its name.
func (f *historyFacts) renamedIn(dialect string, stmt []token) {
	c := &cursor{toks: stmt}
	named := func() string {
		name := nameOf(dialect, c.next())
		for c.sign(".") {
			name = nameOf(dialect, c.next())
		}
		return lastName(name)
	}
	moves := func(from string) {
		f.moved = true
		_ = c.take("TO") || c.take("AS")
		if to := named(); !c.see("TO") { // that would be RENAME b TO c, of a field
			f.movesStars(from, to)
		}
	}
	if verb, index, ok := tableStatement(c); index {
		return
	} else if !ok || verb != "ALTER" {
		f.moved = true
		if c = (&cursor{toks: stmt}); c.take("RENAME", "TABLE") {
			for more := true; more && !c.done(); more = c.sign(",") {
				moves(named())
			}
		}
		return
	}
	_ = c.take("IF", "EXISTS") || c.take("ONLY")
	table := named()
	for !c.done() {
		switch {
		case c.take("RENAME", "INDEX"), c.take("RENAME", "KEY"):
		case c.take("RENAME", "COLUMN"):
			f.fields[table] = true
		case c.take("RENAME"):
			moves(table)
		case c.take("CHANGE"):
			c.take("COLUMN")
			if !strings.EqualFold(named(), named()) {
				f.fields[table] = true
			}
		default:
			c.next()
		}
	}
}

// movesStars gives the views that were made before it the new name of a table.
func (f *historyFacts) movesStars(from, to string) {
	for _, s := range f.stars {
		if s.names[from] {
			s.names[to] = true
		}
	}
}

// mayBe reports whether an expression that stands in one table may be about the
// fields of another, or of that one by names they no longer have.
func (f *historyFacts) mayBe(in, of string) bool { return f.moved || in == of && f.fields[of] }

// lookAtTypes keeps the types a project makes that are lists of words. One that
// is dropped or gets another name is none any more, whatever comes after it.
func (f *historyFacts) lookAtTypes(dialect string, stmt []token, path bool) {
	if dialect != Postgres {
		return
	}
	if stmt[0].is("DO") {
		toks, _ := blockOf(dialect, stmt)
		for i := range toks {
			if toks[i].is("TYPE") && i > 0 {
				f.lookAtTypes(dialect, toks[i-1:], path)
			}
		}
		return
	}
	c := &cursor{toks: stmt}
	made := c.take("CREATE", "TYPE")
	if !made && !c.take("DROP", "TYPE") && !c.take("ALTER", "TYPE") {
		return
	}
	c.take("IF", "EXISTS")
	for !c.done() {
		if c.see("public") && c.at(1, ".") {
			c.i += 2
		}
		name := nameOf(dialect, c.next())
		switch {
		case made:
			_, known := f.enums[name]
			if elsewhere := c.at(0, "."); !elsewhere {
				f.enums[name] = !known && !path && c.see("AS", "ENUM")
			}
			return
		case !c.see("ADD", "VALUE") && !c.see("RENAME", "VALUE") && !c.see("OWNER"):
			f.enums[name] = false
		}
		if !c.sign(",") && !c.sign(".") {
			return
		}
	}
}

// lookAtStars keeps the views and routines with a "*" for all the fields.
func (f *historyFacts) lookAtStars(dialect string, stmt []token, place Place) {
	if !stmt[0].is("CREATE") {
		return
	}
	s, reason := star{at: place}, ""
	for _, t := range stmt[:min(len(stmt), 12)] {
		switch {
		case reason != "":
		case t.is("VIEW"):
			reason, s.held = HandView, true
		case t.is("FUNCTION"), t.is("PROCEDURE"), t.is("EVENT"), t.is("TRIGGER"):
			reason, s.held = HandMention, t.is("TRIGGER")
		}
	}
	if reason == "" {
		return
	}
	all := slices.Clone(stmt)
	for _, t := range stmt {
		if t.kind == text && reason == HandMention {
			before, after := quotesOf(t)
			all = append(all, code(dialect, inside(dialect, t, before, after))...)
		}
	}
	s.reason = reason
	found := false
	for i, t := range all {
		if t.is("TABLE") && i > 0 && all[i-1].is("AS") && reason == HandView {
			found = true // TABLE a is SELECT * FROM a
		}
		if t.text != "*" || i == 0 {
			continue
		}
		if all[i-1].text != "(" && i+1 < len(all) && (all[i+1].is("FROM") || all[i+1].text == ",") {
			found = true // whatever stands before it, no product ends here
		}
		switch before := all[i-1]; {
		case before.is("SELECT"), before.is("DISTINCT"), before.is("ALL"), before.is("RETURNING"), before.text == ",":
			found = true
		case before.text == ".":
			found = true
			s.row = s.row || i > 1 && (all[i-2].is("NEW") || all[i-2].is("OLD"))
		}
	}
	if found {
		s.names = namesIn(dialect, all)
		f.stars = append(f.stars, s)
	}
}

// lookAtIndex keeps the indexes of which something is said after they are made.
func (f *historyFacts) lookAtIndex(dialect string, stmt []token) {
	c := &cursor{toks: stmt}
	alters := c.see("ALTER", "TABLE")
	switch {
	case c.take("COMMENT", "ON", "INDEX"), c.take("CLUSTER"):
	case c.take("ALTER", "INDEX"):
		if slices.ContainsFunc(stmt, func(t token) bool { return t.is("RENAME") }) {
			f.newIndex = true
			return
		}
	case alters && slices.ContainsFunc(stmt, func(t token) bool { return t.is("RENAME") }):
		f.newIndex = f.newIndex || slices.ContainsFunc(stmt, func(t token) bool { return t.is("INDEX") || t.is("KEY") })
		return
	case alters: // CLUSTER ON x, ALTER INDEX x INVISIBLE
		for !c.done() && !c.take("CLUSTER", "ON") && !c.take("ALTER", "INDEX") {
			c.next()
		}
	}
	if c.i == 0 {
		return
	}
	for _, t := range c.rest() {
		if isName(t) {
			f.told[strings.ToLower(unquote(nameOf(dialect, t)))] = true
		}
		if alters {
			return
		}
	}
}

// namesIn is the names among the tokens, and the words of the texts, folded.
func namesIn(dialect string, toks []token) map[string]bool {
	out := map[string]bool{}
	for _, t := range toks {
		switch {
		case isName(t):
			out[foldAs(dialect, nameOf(dialect, t))] = true
		case t.kind == text:
			for _, w := range strings.FieldsFunc(t.text, func(r rune) bool { return !isLetter(r) && !isDigit(r) }) {
				out[strings.ToLower(w)] = true
			}
		}
	}
	return out
}

func (e *editor) edit(edit *Edit) *Refusal {
	need := func(only bool, all ...string) bool { return only && !slices.Contains(all, "") }
	ok := false
	switch edit.Kind {
	case EditAddColumn:
		ok = need(edit.To == "" && edit.Index == "", edit.Table, edit.Column)
	case EditRenameColumn:
		ok = need(edit.Index == "" && edit.Type == "" && !edit.NotNull && edit.Default == nil, edit.Table, edit.Column, edit.To)
	case EditDropIndex:
		ok = need(edit.Column == "" && edit.To == "" && edit.Type == "" && !edit.NotNull && edit.Default == nil, edit.Table, edit.Index)
	}
	if !ok {
		return refuse(RefuseBadEdit, nil)
	}
	n, ok := e.byName[foldAs(e.dialect, edit.Table)]
	if !ok {
		return refuse(RefuseUnknownName, nil)
	}
	if refused := e.table(n); refused != nil {
		return refused
	}
	if !e.edited[n] {
		e.edited[n] = true
		e.tables[n] = ownTable(e.tables[n])
		for _, c := range e.tables[n].Columns {
			e.was[n] = append(e.was[n], c.Name)
		}
	}
	t := &e.tables[n]
	name := ""
	if e.goes == nil {
		var code string
		if name, code = e.tableName(t); code != "" {
			return refuse(code, &t.At)
		}
	}
	switch edit.Kind {
	case EditAddColumn:
		return e.addColumn(n, name, edit)
	case EditRenameColumn:
		return e.renameColumn(n, name, edit)
	}
	return e.dropIndex(n, name, edit)
}

// table looks at what is asked of a table, whatever the edit.
func (e *editor) table(n int) *Refusal {
	t := &e.tables[n]
	switch {
	case isOwnTable(t.Name), !e.makes(t.At.File):
		return refuse(RefuseOtherMaker, &t.At)
	case !e.db.Tables[n].Whole: // it has heard of more than the schemas alone
		return refuse(RefusePartialTable, e.db.Tables[n].WhyAt)
	case t.Virtual:
		return refuse(RefuseVirtual, &t.At)
	}
	if at := standsAt(e.p.evidence.words, lastName(t.Name)); at != nil {
		return refuse(RefuseElsewhere, at)
	}
	return nil
}

// makes reports whether a file is one of those the database is made of.
func (e *editor) makes(file string) bool {
	if e.goes != nil {
		return slices.ContainsFunc(e.db.Sources, func(s Place) bool { return s.File == file })
	}
	return slices.ContainsFunc(e.folder.files, func(m migrationFile) bool { return m.path == file })
}

// ownTable is a table with lists of its own: those of the model are kept for
// the next time it is read.
func ownTable(t Table) Table {
	t.Columns, t.Key, t.Links, t.Indexes = slices.Clone(t.Columns), slices.Clone(t.Key), slices.Clone(t.Links), slices.Clone(t.Indexes)
	for i := range t.Links {
		t.Links[i].Columns, t.Links[i].To = slices.Clone(t.Links[i].Columns), slices.Clone(t.Links[i].To)
	}
	for i := range t.Indexes {
		t.Indexes[i].Columns, t.Indexes[i].Options = slices.Clone(t.Indexes[i].Columns), slices.Clone(t.Indexes[i].Options)
	}
	return t
}

func (e *editor) same(a, b string) bool { return sameName(e.dialect, a, b) }

func (e *editor) column(t *Table, name string) int {
	return slices.IndexFunc(t.Columns, func(c Column) bool { return e.same(c.Name, name) })
}

func (e *editor) has(list []string, name string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return s != "" && e.same(s, name) })
}

func (e *editor) do(up, down string) {
	if e.goes != nil {
		return // see goChanges
	}
	e.up, e.down = append(e.up, up), append(e.down, down)
}

func (e *editor) addColumn(n int, table string, edit *Edit) *Refusal {
	t := &e.tables[n]
	name, code := e.newName(t, edit.Column)
	if code != "" {
		return refuse(code, nil)
	}
	if i := e.column(t, name.model); i >= 0 {
		return refuse(RefuseNameTaken, &t.Columns[i].At)
	}
	if e.goes != nil {
		e.facts.strict = e.strictIn(n)
	}
	typ, ok := readType(e.dialect, e.facts.strict, edit.Type)
	if !ok {
		if typ, ok = e.typeOfProject(edit.Type); !ok {
			return refuse(e.whyNoType(edit.Type), nil)
		}
	}
	col := Column{Name: name.model, Type: typ.sql, NotNull: edit.NotNull}
	sql := typ.sql
	null := true
	if edit.Default != nil {
		value, ok := readDefault(*edit.Default)
		if !ok {
			return refuse(RefuseDefault, nil)
		}
		if !typ.takes(e.dialect, value) {
			return refuse(e.whyNoDefault(&typ, &value), nil)
		}
		null, col.Default = value.kind == isNull, &value.sql
	}
	switch {
	case edit.NotNull && null:
		return refuse(e.whyNoDefault(&typ, nil), nil)
	case edit.NotNull:
		sql += " NOT NULL"
	case typ.class == classMoment && (e.dialect == MySQL || e.dialect == ""):
		// By its settings an old server takes the field for NOT NULL otherwise.
		sql += " NULL"
	}
	if col.Default != nil {
		sql += " DEFAULT " + *col.Default
	}
	at := len(t.Columns)
	if e.goes != nil {
		var refused *Refusal
		if at, refused = e.addInGo(n, name.model, sql); refused != nil {
			return refused
		}
	}
	t.Columns, e.was[n] = slices.Insert(t.Columns, at, col), slices.Insert(e.was[n], at, "")
	e.do("ALTER TABLE "+table+" ADD COLUMN "+name.sql+" "+sql+";", "ALTER TABLE "+table+" DROP COLUMN "+name.sql+";")
	if e.goes == nil && (e.dialect == SQLite || e.dialect == "") {
		e.notes[NoteRollbackNeedsSQLite] = true
	}
	// An INSERT that does not name its fields gives one value too few now, and
	// what asks for all of them gets one more.
	e.uses(t.Name, func(u *Use) bool { return u.Column == "*" })
	e.stars(t)
	e.copies(t.Name, edit.Column)
	return nil
}

// uses puts the places of the queries that an edit concerns with those a person
// has to look at.
func (e *editor) uses(table string, is func(u *Use) bool) {
	for i := range e.db.Queries {
		if i%1000 == 0 && e.p.stopped() {
			return
		}
		q := &e.db.Queries[i]
		for k := range q.Uses {
			if u := &q.Uses[k]; e.same(u.Table, table) && is(u) {
				e.hand = append(e.hand, Hand{Table: u.Table, Column: u.Column, Reason: HandQuery, At: u.At})
			}
		}
	}
}

// stars does the same with the views, the triggers and the routines that take
// all the fields of a table.
func (e *editor) stars(t *Table) {
	for _, s := range e.facts.stars {
		if s.held && !slices.ContainsFunc(e.db.ByHand, func(h Hand) bool {
			return h.Reason == s.reason && h.Table == t.Name && h.At.File == s.at.File && h.At.Start >= s.at.Start && h.At.End <= s.at.End
		}) {
			continue // it was dropped, or made again in another way
		}
		if s.names[lastName(t.Name)] || s.row {
			e.hand = append(e.hand, Hand{Table: t.Name, Column: "*", Reason: s.reason, At: s.at})
		}
	}
}

// copies does the same with the other descriptions of a table.
func (e *editor) copies(table, column string) {
	for _, c := range e.p.copies {
		if c.from != e.db.From || c.dialect != e.db.Dialect || c.version != e.db.Version {
			continue
		}
		for i := range c.db.Tables {
			if t := &c.db.Tables[i]; e.same(t.Name, table) {
				e.hand = append(e.hand, Hand{Table: table, Column: column, Reason: HandCopy, At: t.At})
			}
		}
	}
}

func (e *editor) renameColumn(n int, table string, edit *Edit) *Refusal {
	t := &e.tables[n]
	i := e.column(t, edit.Column)
	if i < 0 {
		return refuse(RefuseUnknownName, nil)
	}
	old := t.Columns[i].Name
	name, code := e.newName(t, edit.To)
	if code != "" {
		return refuse(code, nil)
	}
	from, code := e.quote(old)
	if code != "" && e.goes == nil {
		return refuse(code, &t.Columns[i].At)
	}
	if taken := e.column(t, name.model); taken >= 0 {
		return refuse(RefuseNameTaken, &t.Columns[taken].At)
	}
	for k := range e.tables {
		for _, l := range e.tables[k].Links {
			if e.same(l.Table, t.Name) && (e.has(l.To, old) || len(l.To) == 0 && e.has(t.Key, old)) {
				at := l.At
				return refuse(RefuseKeyColumn, &at)
			}
		}
	}
	if was := e.was[n][i]; e.goes != nil && was != "" {
		if refused := e.renameInGo(n, was); refused != nil {
			return refused
		}
	}
	// MySQL does not rename what an expression of the table names.
	folded := foldAs(e.dialect, old)
	for _, g := range e.facts.guards {
		if e.goes != nil {
			break // it is written anew
		}
		mine := g.table == lastName(t.Name)
		if mine && g.names[folded] {
			return refuse(RefuseInUse, &g.at)
		}
		// Another name now may be another name then.
		if mine && e.renamed[n] || e.facts.mayBe(g.table, lastName(t.Name)) {
			return refuse(RefuseMayBeInUse, &g.at)
		}
	}
	if e.goes == nil && (e.dialect == MySQL || e.dialect == "") {
		for _, x := range t.Indexes {
			if slices.Contains(x.Columns, "") {
				return refuse(RefuseInUse, &x.At)
			}
		}
	}
	if at, ok := e.facts.again[folded]; ok {
		return refuse(RefuseInUse, &at)
	}

	if e.was[n][i] == old { // the files know no other name; their queries see to themselves, see follow
		for _, h := range e.db.ByHand {
			if (h.Table == "" || e.same(h.Table, t.Name)) && (h.Column == "" || e.same(h.Column, old)) {
				e.hand = append(e.hand, h)
			}
		}
		for _, g := range e.facts.routines {
			if g.names[folded] {
				e.hand = append(e.hand, Hand{Table: t.Name, Column: old, Reason: HandMention, At: g.at})
			}
		}
		e.stars(t)
		e.copies(t.Name, old)
	}

	e.renamed[n] = true
	rename := func(list []string) {
		for i := range list {
			if list[i] != "" && e.same(list[i], old) {
				list[i] = name.model
			}
		}
	}
	t.Columns[i].Name = name.model
	rename(t.Key)
	for k := range t.Links {
		rename(t.Links[k].Columns)
	}
	for k := range t.Indexes {
		rename(t.Indexes[k].Columns)
		t.Indexes[k].Where = e.s.renameIn(t.Indexes[k].Where, old, name.model)
	}
	e.do("ALTER TABLE "+table+" RENAME COLUMN "+from+" TO "+name.sql+";", "ALTER TABLE "+table+" RENAME COLUMN "+name.sql+" TO "+from+";")
	if e.goes == nil && (e.dialect == SQLite || e.dialect == "") {
		e.notes[NoteRenameNeedsSQLite] = true
	}
	if e.goes == nil && (e.dialect == MySQL || e.dialect == "") {
		e.notes[NoteRenameNeedsMySQL] = true
	}
	return nil
}

func (e *editor) dropIndex(n int, table string, edit *Edit) *Refusal {
	t := &e.tables[n]
	i := slices.IndexFunc(t.Indexes, func(x Index) bool { return x.Name != "" && e.same(x.Name, edit.Index) })
	if i < 0 {
		if at := e.implicit(t, edit.Index); at != nil {
			return refuse(RefuseImplicitIndex, at)
		}
		return refuse(RefuseUnknownName, nil)
	}
	x := t.Indexes[i]
	switch {
	case x.Implicit:
		return refuse(RefuseImplicitIndex, &x.At)
	case x.Unique:
		return refuse(RefuseUniqueIndex, &x.At)
	case e.dialect == "" && e.goes == nil:
		return refuse(RefuseDialect, nil)
	}
	if at, ok := e.facts.again[foldAs(e.dialect, x.Name)]; ok {
		return refuse(RefuseInUse, &at)
	}
	if at := e.holds(t, i); at != nil {
		return refuse(RefuseInUse, at)
	}
	if e.goes != nil {
		if refused := e.dropInGo(t, &x); refused != nil {
			return refused
		}
		e.goneIndex(t, i)
		return nil
	}
	name, code := e.quote(x.Name)
	if code != "" {
		return refuse(code, &x.At)
	}
	up := "DROP INDEX " + name
	switch schema, _ := cutSchema(table); {
	case e.dialect == MySQL:
		up += " ON " + table
	case schema != "": // an index lies in the schema of its table
		up = "DROP INDEX " + schema + "." + name
	}
	down := ""
	if e.folder.keepsWayBack() {
		var ok bool
		if down, ok = e.createIndex(n, table, name, &x); !ok {
			return refuse(RefuseNoWayBack, &x.At)
		}
	}
	if down != "" && (e.facts.told[strings.ToLower(unquote(x.Name))] || e.facts.newIndex && len(e.facts.told) > 0) {
		e.notes[NoteIndexComesBackPlain] = true
	}
	e.do(up+";", down)
	e.goneIndex(t, i)
	return nil
}

func (e *editor) goneIndex(t *Table, i int) {
	e.dropped = append(e.dropped, droppedIndex{t.Name, strings.ToLower(unquote(t.Indexes[i].Name))})
	t.Indexes = slices.Delete(t.Indexes, i, i+1)
	e.copies(t.Name, "")
}

// implicit gives the rule that makes an index of the name, as far as the model
// tells: it keeps no names of rules.
func (e *editor) implicit(t *Table, name string) *Place {
	_, last := cutSchema(t.Name)
	table := unquote(last)
	if e.dialect == Postgres && e.same(name, madeName(table, "", "pkey")) || e.dialect != Postgres && strings.EqualFold(name, "PRIMARY") {
		return &t.At
	}
	for i := range t.Indexes {
		x := &t.Indexes[i]
		if !x.Implicit {
			continue
		}
		fields := make([]string, 0, len(x.Columns))
		for _, c := range x.Columns {
			fields = append(fields, unquote(c))
		}
		if strings.HasPrefix(strings.ToLower(name), "sqlite_autoindex_") ||
			e.dialect == Postgres && e.same(name, madeName(table, strings.Join(fields, "_"), "key")) ||
			e.dialect != Postgres && len(fields) > 0 && e.same(name, fields[0]) ||
			slices.ContainsFunc(e.source(x.At), func(tok token) bool {
				return isName(tok) && e.same(nameOf(e.dialect, tok), name) && !e.has(x.Columns, name)
			}) {
			return &x.At
		}
	}
	return nil
}

// source is the tokens of a stretch of what makes the schema.
func (e *editor) source(at Place) []token {
	if e.goes != nil {
		if src, code := e.contentOf(at.File); code == "" && at.Start <= at.End && at.End <= len(src) {
			return e.lexed(src[at.Start:at.End])
		}
		return nil
	}
	for _, m := range e.folder.files {
		if m.path == at.File && at.Start <= at.End && at.End <= len(m.sql) {
			toks, _ := lexFor(e.dialect, m.sql[at.Start:at.End])
			return code(e.dialect, toks)
		}
	}
	return nil
}

// holds gives the link for which MySQL needs an index, on either side of it,
// when no other index does for it.
func (e *editor) holds(t *Table, i int) *Place {
	if e.dialect != MySQL {
		return nil
	}
	begins := func(list, with []string) bool {
		if len(with) == 0 || len(list) < len(with) {
			return false
		}
		for i := range with {
			if list[i] == "" || !e.same(list[i], with[i]) {
				return false
			}
		}
		return true
	}
	needed := func(columns []string) bool {
		if !begins(t.Indexes[i].Columns, columns) || begins(t.Key, columns) {
			return false
		}
		for k, x := range t.Indexes {
			if k != i && !x.Partial && begins(x.Columns, columns) {
				return false
			}
		}
		return true
	}
	for k := range t.Links {
		if needed(t.Links[k].Columns) {
			return &t.Links[k].At
		}
	}
	for k := range e.tables {
		for l := range e.tables[k].Links {
			if link := &e.tables[k].Links[l]; e.same(link.Table, t.Name) && needed(link.To) {
				return &link.At
			}
		}
	}
	return nil
}

// Words of an index that the model has no place for.
var unusualIndex = wordSet(`TABLESPACE WITH COMMENT KEY_BLOCK_SIZE PARSER VISIBLE INVISIBLE ENGINE_ATTRIBUTE
	SECONDARY_ENGINE_ATTRIBUTE ALGORITHM LOCK ONLY IGNORED DISTINCT CLUSTERING`)

// createIndex is the statement that makes an index again: out of the model, or,
// when that does not have all of it, the one that made it.
func (e *editor) createIndex(n int, table, name string, x *Index) (string, bool) {
	t := &e.tables[n]
	from := e.source(x.At)
	if len(from) == 0 {
		return "", false
	}
	if slices.Contains(x.Columns, "") || slices.ContainsFunc(from, func(tok token) bool { return tok.in(unusualIndex) }) {
		// What it names may have another name by now, and in another file a
		// name may mean another table.
		schema, _ := cutSchema(t.Name)
		if !from[0].is("CREATE") || e.facts.renames || e.renamed[n] || schema != "" || slices.ContainsFunc(from, func(tok token) bool { return !plainText(tok.text) }) {
			return "", false
		}
		return textOf(slices.DeleteFunc(slices.Clone(from), func(tok token) bool { return tok.is("CONCURRENTLY") })) + ";", true
	}
	method, using := "", ""
	switch {
	case x.Method == "":
	case x.Method == "fulltext" || x.Method == "spatial":
		method = strings.ToUpper(x.Method) + " "
	case !isPlainWord(x.Method):
		return "", false
	case e.dialect == MySQL:
		name += " USING " + x.Method
	default:
		using = " USING " + x.Method
	}
	var fields []string
	include := ""
	for i, c := range x.Columns {
		field, code := e.quote(c)
		if code != "" {
			return "", false
		}
		if i < len(x.Options) && x.Options[i] != "" {
			option := x.Options[i]
			if at := strings.Index(option, "INCLUDE "); at >= 0 {
				if e.facts.renames || e.renamed[n] {
					return "", false
				}
				option, include = strings.TrimSpace(option[:at]), " "+option[at:]
			}
			if strings.HasPrefix(option, "(") {
				field += option
			} else if option != "" {
				field += " " + option
			}
		}
		fields = append(fields, field)
	}
	out := "CREATE " + method + "INDEX " + name + " ON " + table + using + " (" + strings.Join(fields, ", ") + ")" + include
	if x.Partial {
		if x.Where == "" || (e.facts.renames || e.renamed[n]) && !e.plainCondition(t, x.Where) {
			return "", false
		}
		out += " WHERE " + x.Where
	}
	return out + ";", plainText(out)
}

// inCondition is the words a condition may have beside the names of fields.
var inCondition = wordSet("IS NOT NULL AND OR IN LIKE BETWEEN TRUE FALSE")

// plainCondition reports whether the condition of an index can be written down
// after a renaming. The model puts the new name into it as it is, without the
// quotes it may need, and then the name may be another word, or two.
func (e *editor) plainCondition(t *Table, sql string) bool {
	toks, ok := lexFor(e.dialect, sql)
	if !ok {
		return false
	}
	for _, tok := range toks {
		if !isName(tok) || tok.in(inCondition) {
			continue
		}
		if e.column(t, nameOf(e.dialect, tok)) < 0 || tok.kind == word && isReserved(reserved, e.dialect, tok.text) {
			return false
		}
	}
	return !slices.ContainsFunc(t.Columns, func(c Column) bool { return inCondition[strings.ToUpper(unquote(c.Name))] })
}

// plainText reports whether a piece of the author's SQL stands in one line.
func plainText(sql string) bool { return !strings.ContainsAny(sql, "\r\n\x00") }

// mentions looks for the names of the dropped indexes in the files that are no
// part of the history: a query may ask for an index by name.
func (e *editor) mentions() {
	if len(e.dropped) == 0 {
		return
	}
	own := map[string]bool{}
	if e.goes == nil {
		for _, m := range e.folder.files {
			own[m.path] = true
		}
	}
	files := slices.Clone(e.p.all)
	for _, file := range e.p.in.Files {
		if isTest(file) {
			files = append(files, file)
		}
	}
	for _, f := range e.p.sql {
		files = append(files, f.path)
	}
	for _, file := range files {
		if own[file] || !isCode(file) {
			continue
		}
		src, err := e.p.in.Read(file)
		if err != nil {
			continue // a file that may matter makes the database an open one
		}
		low := strings.ToLower(string(src))
		if len(low) != len(src) {
			low = string(src) // a letter of another length: the places would be wrong
		}
		var lines []int
		for _, x := range e.dropped {
			if e.p.stopped() {
				return
			}
			for from := 0; ; {
				i := strings.Index(low[from:], x.name)
				if i < 0 {
					break
				}
				start, end := from+i, from+i+len(x.name)
				from = end
				if start > 0 && isWordByte(low[start-1]) || end < len(low) && isWordByte(low[end]) {
					continue
				}
				if e.goes != nil && slices.ContainsFunc(e.goes.cuts[file], func(s splice) bool { return s.start <= start && end <= s.end }) {
					continue
				}
				if lines == nil {
					lines = linesOf(low)
				}
				e.hand = append(e.hand, Hand{Table: x.table, Reason: HandMention, At: placesIn(file, lines, 0)(start, end)})
			}
		}
	}
}

// hands is the places a person has to look at, in order and each once.
func (e *editor) hands() []Hand {
	e.mentions()
	slices.SortStableFunc(e.hand, compareHands)
	return slices.Compact(e.hand)
}

// isCode reports whether a file may hold a query.
func isCode(file string) bool {
	ext := strings.ToLower(path.Ext(file))
	return ext == ".go" || ext == ".sql" || otherLanguages[ext]
}

func compareHands(a, b Hand) int {
	return cmp.Or(strings.Compare(a.At.File, b.At.File), cmp.Compare(a.At.Start, b.At.Start), cmp.Compare(a.At.End, b.At.End),
		strings.Compare(a.Reason, b.Reason), strings.Compare(a.Table, b.Table), strings.Compare(a.Column, b.Column))
}

// notesWith is the notes in the order of NoteCodes.
func (e *editor) notesWith(step *newStep) (out []string) {
	if step == nil {
		return e.noteList()
	}
	if !step.back {
		delete(e.notes, NoteRollbackNeedsSQLite)
		e.notes[NoteNoRollback] = true
	}
	if e.dialect == MySQL && len(e.up) > 1 && (e.folder.tool == ToolMigrate || e.folder.tool == ToolNumbered) {
		e.notes[NoteSeveralStatements] = true
	}
	if step.outOfOrder && (e.folder.tool == ToolNumbered || e.folder.tool == ToolDbmate) {
		e.notes[NoteOrderByNumber] = true
	}
	return e.noteList()
}

func (e *editor) noteList() (out []string) {
	for _, note := range NoteCodes {
		if e.notes[note] {
			out = append(out, note)
		}
	}
	return out
}

// verify reads the project with the new files in it and compares what comes out
// with what was asked for; then once more, with the way back as one more step.
func (e *editor) verify(step *newStep, changed []FileChange, now time.Time) (bool, error) {
	before := e.p.schemas
	after := slices.Clone(before)
	after[e.n].Tables = e.tables
	files, contents := slices.Clone(e.p.in.Files), map[string]string{}
	if step != nil {
		for _, f := range step.files {
			files, contents[f.Path] = append(files, f.Path), f.After
		}
	}
	for _, f := range changed {
		contents[f.Path] = f.After
	}
	in := Input{Files: files, Read: func(file string) ([]byte, error) {
		if src, ok := contents[file]; ok {
			return []byte(src), nil
		}
		return e.p.in.Read(file)
	}}
	known := e.p.now
	reads := func(want []Database, steps int) (*project, bool, error) {
		p := e.p.r.over(e.p.ctx, in, known)
		if len(e.expected) > 0 && steps < 2 {
			dbs, err := p.read()
			if err != nil {
				return nil, false, err
			}
			if len(dbs) != len(want) || !e.followed(dbs[e.n].Queries) {
				return nil, false, nil
			}
		} else if _, _, err := p.describe(); err != nil {
			return nil, false, err
		}
		got := p.schemas
		known = p.now
		if len(got) != len(want) {
			return nil, false, nil
		}
		for i := range got {
			if got[i].ID != want[i].ID || !e.gives(&got[i], &want[i], i == e.n) {
				return nil, false, nil
			}
		}
		return p, len(got[e.n].Migrations) == len(before[e.n].Migrations)+steps, nil
	}
	if step == nil {
		_, ok, err := reads(after, 0)
		return ok, err
	}
	p, ok, err := reads(after, 1)
	if err != nil || !ok {
		return false, err
	}
	last := p.schemas[e.n].Migrations[len(before[e.n].Migrations)]
	if last.Up.File != step.files[0].Path || step.back != (last.Down != nil && last.Down.End > last.Down.Start) {
		return false, nil
	}
	if !step.back {
		return true, nil
	}
	folder := slices.IndexFunc(p.history, func(f migrationFolder) bool { return f.id == e.folder.id })
	if folder < 0 {
		return false, nil
	}
	again, ok := p.history[folder].next("again", now, reversed(e.down), []string{"SELECT 1;"})
	if !ok {
		return false, nil
	}
	in.Files = append(in.Files, again.files[0].Path)
	contents[again.files[0].Path] = again.files[0].After
	_, ok, err = reads(before, 2)
	return ok, err
}

// gives reports whether a schema is the one that was wanted. A copy that was
// not changed with it makes a table of it partial, and is told in ByHand.
func (e *editor) gives(got, want *Database, edited bool) bool {
	if len(got.Tables) != len(want.Tables) || got.Dialect != want.Dialect || got.Tool != want.Tool || got.Whole != want.Whole {
		return false
	}
	for i := range got.Tables {
		a, b := &got.Tables[i], &want.Tables[i]
		if a.Whole != b.Whole && !(edited && b.Whole && a.WhyAt != nil && e.isCopy(a.WhyAt.File)) {
			return false
		}
		if !sameTable(want.Dialect, a, b) {
			return false
		}
	}
	return true
}

func (e *editor) isCopy(file string) bool {
	return slices.ContainsFunc(e.p.copies, func(c copyOf) bool {
		return c.version == e.db.Version && slices.ContainsFunc(c.db.Sources, func(s Place) bool { return s.File == file })
	})
}
