package dbschema

// Place is where something stands. Start and End are byte offsets in the file as it is.
type Place struct {
	File  string `json:"file"`
	Line  int    `json:"line"`
	Start int    `json:"-"`
	End   int    `json:"-"`
}

// Column is a field of a table. At begins with its name and ends with its
// definition; for a renamed one it is the new name in the statement that gave it.
type Column struct {
	Name      string  `json:"name"`
	Type      string  `json:"type,omitempty"`
	NotNull   bool    `json:"not_null,omitempty"`
	Default   *string `json:"default,omitempty"`   // as written
	Generated bool    `json:"generated,omitempty"` // computed from other fields; an identity or a serial is not
	At        Place   `json:"at"`
}

// Link is a foreign key.
type Link struct {
	Columns  []string `json:"columns"`
	Table    string   `json:"table"`
	To       []string `json:"to"` // empty, never nil: the key of Table
	OnDelete string   `json:"on_delete,omitempty"`
	OnUpdate string   `json:"on_update,omitempty"`
	At       Place    `json:"at"`
}

// Index is an index of a table. At is the statement or the clause that makes it.
type Index struct {
	Name    string   `json:"name,omitempty"` // "" for one the table makes itself
	Columns []string `json:"columns"`        // "" stands for an expression
	// Options is what is written after each of the fields: DESC, a COLLATE, a
	// class of operators, "(10)" for so many letters of it; INCLUDE (x) stands
	// after the last. nil when nothing is.
	Options  []string `json:"options,omitempty"`
	Unique   bool     `json:"unique,omitempty"`
	Partial  bool     `json:"partial,omitempty"`
	Implicit bool     `json:"implicit,omitempty"` // PRIMARY KEY or UNIQUE
	Where    string   `json:"where,omitempty"`
	// Method is what is written after USING, in small letters: gin, gist, hash;
	// and fulltext or spatial for MySQL. "" when nothing is written.
	Method string `json:"method,omitempty"`
	At     Place  `json:"at"`
}

// Table is a table of the database. At begins with its name.
//
// The key of a SQLite table that is its rowid (INTEGER PRIMARY KEY) has no
// index in Indexes, as it has none in the database: look at Key as well.
type Table struct {
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
	Key     []string `json:"key,omitempty"`
	Links   []Link   `json:"links,omitempty"`
	Indexes []Index  `json:"indexes,omitempty"`
	Virtual bool     `json:"virtual,omitempty"`
	// WithoutRowid is SQLite's: its rows have no rowid beside the key.
	WithoutRowid bool   `json:"without_rowid,omitempty"`
	Whole        bool   `json:"whole"`
	Why          string `json:"why,omitempty"`    // a code, see Why*
	WhyAt        *Place `json:"why_at,omitempty"` // what the reason is about, where one place is
	At           Place  `json:"at"`
}

// Migration is one step of the schema's history.
type Migration struct {
	Version string `json:"version"`
	Name    string `json:"name"`
	Up      Place  `json:"up"`
	Down    *Place `json:"down,omitempty"` // nil or empty: it cannot be undone
}

// Database is one database of the project.
type Database struct {
	ID         string      `json:"id"` // the folder of its source; stays while the folder does
	Name       string      `json:"name"`
	From       string      `json:"from"` // migrations | sql | go
	Tool       string      `json:"tool,omitempty"`
	Dialect    string      `json:"dialect,omitempty"` // sqlite | postgres | mysql | ""
	Sources    []Place     `json:"sources"`
	Tables     []Table     `json:"tables"`
	Migrations []Migration `json:"migrations,omitempty"`
	Queries    []Query     `json:"-"`
	ByHand     []Hand      `json:"by_hand,omitempty"`
	Whole      bool        `json:"whole"`
	Why        string      `json:"why,omitempty"`
	WhyAt      *Place      `json:"why_at,omitempty"`
	Version    string      `json:"version"` // hash of all that the schema was read from
}

// Use is one mention of a table or a field in a query.
type Use struct {
	Table  string `json:"table"`
	Column string `json:"column,omitempty"` // "" the table, "*" all its fields
	How    string `json:"how"`              // read | write | filter | lookup | join, see HowLookup
	Func   string `json:"func,omitempty"`
	At     Place  `json:"at"`
}

// Query is one query of the code.
type Query struct {
	At    Place
	Func  string
	Whole bool // its text is known to the last letter
	Uses  []Use
	// Missing is the fields no table of the query has. Judge reports them only
	// when the schema is whole: in one that is not, a table may be missing that
	// has the field.
	Missing []Use
}

// Hand is a place a person has to look at.
type Hand struct {
	Table  string `json:"table,omitempty"`
	Column string `json:"column,omitempty"`
	Reason string `json:"reason"` // see the reasons below
	At     Place  `json:"at"`
}

// HowLookup is a Use.How beside "filter": rows are looked up by the field with
// "=" or IN, and nothing beside it lets others through. To a person it is a
// filter as well.
const HowLookup = "lookup"

// The dialects of Database.Dialect; "" is one that could not be told.
const (
	SQLite   = "sqlite"
	Postgres = "postgres"
	MySQL    = "mysql"
)

// The reasons of Hand.Reason.
const (
	HandBuiltQuery = "built_query"    // the query is put together while the code runs
	HandDynamicDDL = "dynamic_ddl"    // so is a statement that changes a table
	HandMention    = "mention"        // the name stands in what is not read as a query
	HandAmbiguous  = "ambiguous"      // it may be of one table or of another, or of two databases
	HandView       = "view"           // a view names it
	HandUnsure     = "unknown_syntax" // a field no table has, or a word that is not known
	HandQuery      = "query"          // a query names what an edit changes, see Proposal.ByHand
	HandCopy       = "copy"           // so does another description of the table: a dump, a schema in code
	HandUnjudged   = "not_judged"     // from here on the statement was not judged, or not all of it; no table is named
)

// Why a table or a schema was not read whole.
const (
	WhyUnclosed         = "unclosed"          // a string or a comment has no end
	WhyUnknownStatement = "unknown_statement" // it is changed in a way that is not read
	WhyUnknownTable     = "unknown_table"     // a table is changed that nothing made
	WhyUnknownColumn    = "unknown_column"    // a field is changed that nothing made
	WhyCopied           = "copied"            // its fields come from a query or another table
	WhyDefinedTwice     = "defined_twice"     // it is made twice, in two ways
	WhyDynamicDDL       = "dynamic_ddl"       // the statement is put together while the code runs
	WhyUnreadable       = "unreadable"        // a file could not be read
	WhyTooLarge         = "too_large"         // reading it would take too long
	WhyTruncated        = "truncated"         // not every file of the project is known
	WhySameNumber       = "same_number"       // two migrations have one number, their order is unknown
	WhyUnplaced         = "unplaced"          // it is changed in another place, and when that runs is not known
	WhyDump             = "dump_has_more"     // a dump has what the migrations do not make
	WhyOtherMaker       = "other_maker"       // something else in the project changes schemas, and what it does is not read
	WhyNotRead          = "not_read"          // a file may hold a schema and is of a kind that is not read
)
