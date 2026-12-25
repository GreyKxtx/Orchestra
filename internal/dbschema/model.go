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
	Name     string   `json:"name,omitempty"` // "" for one the table makes itself
	Columns  []string `json:"columns"`        // "" stands for an expression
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
	Whole   bool     `json:"whole"`
	Why     string   `json:"why,omitempty"` // a code, see Why*
	At      Place    `json:"at"`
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
	Version    string      `json:"version"` // hash of the sources' paths and contents
}

// Use is one mention of a table or a field in a query.
type Use struct {
	Table  string `json:"table"`
	Column string `json:"column,omitempty"` // "" the table, "*" all its fields
	How    string `json:"how"`              // read | write | filter | join
	Func   string `json:"func,omitempty"`
	At     Place  `json:"at"`
}

// Query is one query of the code.
type Query struct {
	At      Place
	Func    string
	Whole   bool // its text is known to the last letter
	Uses    []Use
	Missing []Use // fields no table of the query has
}

// Hand is a place a person has to look at.
type Hand struct {
	Table  string `json:"table,omitempty"`
	Column string `json:"column,omitempty"`
	Reason string `json:"reason"` // built_query | dynamic_ddl | mention | ambiguous | view
	At     Place  `json:"at"`
}

// The dialects of Database.Dialect; "" is one that could not be told.
const (
	SQLite   = "sqlite"
	Postgres = "postgres"
	MySQL    = "mysql"
)

// The reasons of Hand.Reason.
const (
	HandBuiltQuery = "built_query"
	HandDynamicDDL = "dynamic_ddl"
	HandMention    = "mention"
	HandAmbiguous  = "ambiguous"
	HandView       = "view"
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
)
