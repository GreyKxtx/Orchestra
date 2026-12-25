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
//
// # What makes a database
//
// A folder of migrations is a database, and so is a folder whose files of SQL
// make tables, and a package of Go whose strings do; in this order, and only
// when at least half of its tables are not those of one that was found before:
// such a one is a dump, or the same schema written for a second server. The
// steps of a migration are run one after another, and what undoes them never.
// Of strings and of files without numbers nobody knows the order, so they only
// add to each other, see unordered.
//
// A folder of migrations that changes tables it does not make goes on from the
// schema that makes them, a dump or the strings of a package, when one is
// nearest and no other folder goes on from it as well: the two are one database.
//
// Two folders of migrations are two databases, as each service of a repository
// may have a table users. What one of them says of a table counts for the other
// only with a sign that they are one: it changes, drops or links to a table that
// it never makes and the other makes, or Flyway goes through both. See
// histories.
//
// A table is whole only when every change to it that was seen was run in a known
// order. One that stands anywhere else, or in what may be a way back by its name
// and has no step beside it of its number and name, makes the table partial, and
// WhyAt says where it is; so does what a dump has beside the migrations. See
// elsewhere. A script that only drops, and drops every table there is, clears a
// database and changes nothing in it.
//
// That something is missing is told of a closed database only: its tables come
// from one kind of source, SQL or Go, which was read whole, and the project
// shows nothing else that makes schemas. A library on the list in makers.go
// does, by a manifest, a lock file without one or an import, unless all it does
// is in the files that were read, as with Prisma and Drizzle; so does a file
// that may hold a schema and is of a kind that is not read: a template of SQL, a
// log of Liquibase; and a script, also one in package.json or a Taskfile, that
// tells a client of a database to change a table, or tells it what cannot be
// read. One that only opens a client, runs files of SQL of the project, or makes
// a database, a user or a query does not. A tool whose files are all it does is
// a maker again when a script pushes its schema past them.
//
// A maker counts for the databases of its program. Two modules are two programs
// when they lie beside each other with no manifest or list of modules above
// both, and neither names the other by its path, itself or through a third. One
// that lies in no module counts for all. See openBy and scripts.go.
//
// The ways a change can be missed have no end, so a table that is whole is not
// enough to say that a field, a key or an index is missing. Every text that may
// change a schema and was not run as a part of it leaves its words: a routine, a
// block, a procedure that is called, SQL in another language, what is taken for
// a way back by its name alone. What is missing and has its name among them, or
// is in another description of a table of that name, is not reported, and the
// table is partial, with the file. A file that may hold such a text and was not
// read silences all that is missing, in every database. See evidence.
//
// # What an edit is
//
// Propose turns edits of a schema into the next migration of its folder, or into
// other text of the Go files whose strings are the schema. It is given back as
// text: the package writes nothing and runs nothing. A migration that is there
// never changes. An edit is refused, with a code and the place that stands in
// the way, wherever the schema is not sure: the rules are those for saying that
// something is missing, for a whole and closed database.
//
// The text of CREATE TABLE in a program changes no database there is already, so
// an edit of it needs a way for those: a list of fields that the program adds
// where they are not there, or one version number by which it drops the table
// and makes it again, and which is then one more. The rows of all the tables
// that are made again by that number are gone, which a note says. An index is
// taken out without that, and the databases that are there keep it. Only a text
// that stands in one literal without an escape is edited.
//
// The queries of the project follow a field to its new name: those that are
// whole, in SQL or in Go, and in which it is certain what every name means.
// Every other place that may mean the field is told and left as it is.
//
// What is asked for comes from a person or a model and goes into SQL. So a name
// is a plain word, a type is one of a list or an enum of PostgreSQL that the
// migrations make, and a default is NULL, TRUE, FALSE, one number, one text of
// signs that end nothing, or the time now; there is no list of what is
// forbidden. Names that are there already are written with their quotes.
//
// The project is then read once more with the new files, and has to give the
// schema that was asked for, which is made without any SQL; and with the way
// back run after them, the one there was. PostgreSQL and MySQL have looked at
// none of it: for them the words are those of their manuals.
//
// # Limits
//
// A project's own Exec that hands its text to an own Query, which puts more to
// it, is not seen through: such a text is taken for whole.
//
// The others are silent, or say that a person has to look:
//
//   - Migrations written in another language than SQL are not read; beside those
//     in SQL they make the schema partial.
//   - Tables an ORM makes out of types, as gorm's AutoMigrate does, are not
//     seen. One that is not on the list of makers is not known at all, and nor
//     is a builder of statements the project wrote for itself.
//   - A client that is called anywhere else is not seen: by a program, as with
//     Go's exec.Command, in a Dockerfile, in the files of compose or CI, in a
//     script whose name has no ending, through a function or an alias. Nor is
//     one that is not on the list, as duckdb or cockroach sql.
//   - Behind a command that is not known, as $(COMPOSE) exec db or retry 5, a
//     client is seen when an option follows it: $(COMPOSE) exec db psql < up.txt
//     is not. Nor is one a variable has from a command or a default:
//     PSQL=$(which psql), PSQL=${PSQL:-psql}.
//   - Of a client only what stands in its command is read. The next line of a
//     folded text of YAML (>-) is not a part of it, and neither *args of a
//     justfile nor a variable alone, psql $OPTS, is taken for more options.
//   - What follows a command of the client in its line is left out, as after
//     \t on \\ or \g. A function that a query with FROM or an INSERT calls is
//     taken to change nothing, unless it is given a text.
//   - "psql)" is taken for a name in a "case" where only such names stand before
//     it on its line and the line above does not end in "|", "&" or "(".
//   - A name that \gexec runs in one place of a script and \i in another is lost,
//     and so is a client in a variable behind more than eight other commands.
//   - A quote inside $( ) inside quotes ends the outer one, as in
//     "$(psql -c "SELECT 1")", and -c or -e of another command that names a
//     client counts as the client's: grep mysql -c. Such a script opens the
//     database for no reason.
//   - A file of SQL that a script runs is known by its name alone: one of the
//     same name that the script makes elsewhere is taken for the project's.
//   - A script that takes many times its length to read is given up, and counts
//     as one that cannot be read.
//   - Thousands of modules that name each other in one chain take long.
//   - In the text between the tags of JSX a "/*" or "//" after a space begins a
//     comment, and what it hides leaves no words.
//   - A text in a file of another kind that a program takes in, as Go does with
//     embed, is not looked at; nor is a file in another language than Go that is
//     too large or cannot be read.
//   - The names in words are not told apart from other words: a routine that
//     changes one table silences what is missing in another it only names.
//   - DROP TABLE and DROP INDEX in another string or file of the source that
//     makes the table do not drop it: as a rule they clear the way for it.
//   - What a project's migrations no longer make is taken for lost, although it
//     may be the dump beside them that is old.
//   - One database whose migrations lie in two folders without such a sign is
//     taken for two. A text that is not run, or that may change any table, still
//     speaks of the databases of all the services.
//   - Of two databases with the same tables, as one schema for two servers, no
//     query says which it is for: all of them are to be looked at.
//   - Of the types of a project's own only an enum of PostgreSQL is taken for a
//     new field, without a default and from the schema public; and of the
//     defaults that are computed only the time now.
//   - SQLite looks at all the views when it renames a field or drops one: beside
//     a view that is broken already it refuses the proposal, or its way back.
//   - A table of PostgreSQL that others inherit from gives them its new field:
//     when one of them has it with another type, the server refuses.
//   - Views, triggers and routines that use a renamed field are only told, and
//     so are the queries that are put together, have an escape or stand in a
//     test. A field of a row that is read by its name after SELECT *, or by the
//     name the query gave it, is not told by itself.
//   - Whether a server is old enough for a statement is told by a note, as its
//     version is not known.
//   - A file that is called a way back and has the number of a step beside it is
//     taken for one when the two have one name, or one of them has none; and so is
//     one of its name in a folder down/. If it is run as a step of its own, what
//     it changes is not seen. Beside a step of another name it makes the tables
//     it names partial.
//   - PostgreSQL finds a plain name along the search path the connection was
//     given; a query is only looked up in public.
package dbschema
