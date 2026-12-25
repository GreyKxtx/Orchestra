// Package dbschema reads a project's database out of its files: the tables,
// their fields, links and indexes, and the places of the code that use them.
//
// It is given texts and gives back a model. It knows no disk, no core and no
// code graph, and it never opens a database: TestPackage_ImportsNoDatabase
// holds the list of what it may not import. What it could not read it says
// (Whole, Why) and never guesses, because a finding built on half a schema is
// a confident mistake.
//
// # Names
//
// A name in the model is written so that sameName can compare it. MySQL and
// SQLite names, and those of an unknown dialect, are kept without quotes. A
// PostgreSQL name keeps its quotes only where they mean something ("userId",
// "two words"), as the server's own quote_ident does. The schema of a table is
// a part of its name ("auth.users"), except public and main, which are the
// ones a plain name is looked up in; so is dbo while the dialect is not known.
// It is the same with a database MySQL is told to USE: the tables of the one in
// force when the first table is made are written without it. nameOf makes such a
// name out of a token.
//
// A PostgreSQL name is compared by the 63 bytes the server keeps of it, and
// shown as it is written. One of more than 255 bytes is cut, and its table is
// not whole.
package dbschema
