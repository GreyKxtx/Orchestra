package dbschema

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// aTable is a table read whole. A field is "name", or "name!" when it is never
// empty; the first one is the key.
func aTable(name string, columns ...string) Table {
	t := Table{Name: name, Whole: true, At: Place{File: "a.sql", Line: 1}}
	for _, c := range columns {
		name, notNull := strings.CutSuffix(c, "!")
		t.Columns = append(t.Columns, Column{Name: name, NotNull: notNull})
	}
	t.Key = []string{t.Columns[0].Name}
	return t
}

func (t Table) but(change func(t *Table)) Table {
	change(&t)
	return t
}

func aDatabase(dialect string, tables ...Table) Database {
	return Database{ID: "db", Dialect: dialect, Tables: tables, Whole: true}
}

func linkTo(table string, to ...string) func(*Table) {
	return func(t *Table) {
		t.Links = append(t.Links, Link{Columns: []string{"a"}, Table: table, To: append([]string{}, to...), At: Place{File: "a.sql", Line: 2}})
	}
}

func withIndex(x Index) func(*Table) {
	return func(t *Table) { t.Indexes = append(t.Indexes, x) }
}

// filtered is a query of the function that looks rows of t up by a.
func filtered(file, fn string) Query {
	at := Place{File: file, Line: 5}
	return Query{At: at, Func: fn, Whole: true, Uses: []Use{{Table: "t", Column: "a", How: "filter", Func: fn, At: at}}}
}

func TestJudge_EveryKindFiresAndIsSilent(t *testing.T) {
	noKey := func(t *Table) { t.Key = nil }
	partial := func(t *Table) { t.Whole, t.Why = false, WhyCopied }
	unique := Index{Columns: []string{"a"}, Unique: true, Implicit: true}
	three := []Query{filtered("x/a.go", "f"), filtered("x/a.go", "g"), filtered("x/b.go", "h")}
	queried := func(db Database, q ...Query) Database { db.Queries = q; return db }
	brokenUp := func(db Database) Database { db.Whole, db.Why = false, WhyUnclosed; return db }
	links := func(dialect string, to func(*Table), target Table, more ...func(*Table)) Database {
		a := aTable("t", "id", "a", "b").but(to).but(withIndex(Index{Name: "by_a", Columns: []string{"a"}}))
		for _, m := range more {
			a = a.but(m)
		}
		return aDatabase(dialect, a, target)
	}
	indexed := func(xs ...Index) Database {
		a := aTable("t", "id", "a", "b").but(linkTo("u"))
		a.Indexes = xs
		return aDatabase(Postgres, a, aTable("u", "id"))
	}
	repeated := func(xs ...Index) Database {
		a := aTable("t", "id", "a", "b")
		a.Indexes = xs
		return aDatabase(Postgres, a)
	}
	missing := func(whole bool) Query {
		return Query{Whole: whole, Missing: []Use{{Table: "t", Column: "nope", How: "read", At: Place{File: "a.go", Line: 3}}}}
	}
	history := func(tool, from string, down *Place) Database {
		db := aDatabase(SQLite, aTable("t", "id"))
		db.From, db.Tool = from, tool
		db.Migrations = []Migration{{Version: "1", Name: "first", Up: Place{File: "1.up.sql", End: 9}, Down: down}}
		return db
	}
	// asks is a query of the function to t, with how each field is asked of.
	asks := func(fn string, fields ...string) Query {
		q := filtered("x/"+fn+".go", fn)
		at := q.At
		q.Uses = nil
		for _, f := range fields {
			how, name, _ := strings.Cut(f, " ")
			table, column, ok := strings.Cut(name, ".")
			if !ok {
				table, column = "T", name
			}
			q.Uses = append(q.Uses, Use{Table: table, Column: column, How: how, At: at})
		}
		return q
	}
	long := Index{Name: "long", Columns: []string{"a", "b"}}
	short := Index{Name: "short", Columns: []string{"a"}}

	type example struct {
		name string
		db   Database
	}
	cases := map[string]struct {
		fires, silent []example
	}{
		KindNoKey: {
			fires: []example{
				{"nothing", aDatabase(SQLite, aTable("t", "a").but(noKey))},
				{"a unique field that may be empty", aDatabase(SQLite, aTable("t", "a").but(noKey).but(withIndex(unique)))},
				{"unique in a part of the rows", aDatabase(SQLite, aTable("t", "a!").but(noKey).but(withIndex(Index{Columns: []string{"a"}, Unique: true, Partial: true})))},
				{"unique by an expression", aDatabase(SQLite, aTable("t", "a!").but(noKey).but(withIndex(Index{Columns: []string{""}, Unique: true})))},
			},
			silent: []example{
				{"a key", aDatabase(SQLite, aTable("t", "a"))},
				{"a unique field that is never empty", aDatabase(SQLite, aTable("t", "a!").but(noKey).but(withIndex(unique)))},
				{"virtual", aDatabase(SQLite, aTable("t", "a").but(noKey).but(func(t *Table) { t.Virtual = true }))},
				{"partial", aDatabase(SQLite, aTable("t", "a").but(noKey).but(partial))},
				{"the tool's own", aDatabase(SQLite, aTable("goose_db_version", "a").but(noKey), aTable("audit.schema_migrations", "a").but(noKey))},
				{"a schema that is not whole", brokenUp(aDatabase(SQLite, aTable("t", "a").but(noKey)))},
			},
		},
		KindDeadLink: {
			fires: []example{
				{"no table", links(Postgres, linkTo("gone", "id"), aTable("u", "id"))},
				{"no field", links(Postgres, linkTo("u", "gone"), aTable("u", "id"))},
				{"no field in MySQL", links(MySQL, linkTo("u", "gone"), aTable("u", "id"))},
				{"not unique", links(Postgres, linkTo("u", "b"), aTable("u", "id", "b"))},
				{"unique in a part of the rows", links(SQLite, linkTo("u", "b"), aTable("u", "id", "b").but(withIndex(Index{Columns: []string{"b"}, Unique: true, Partial: true})))},
				{"the key it means is not there", links(SQLite, linkTo("u"), aTable("u", "id").but(noKey))},
				{"the key it means is of two fields", links(SQLite, linkTo("u"), aTable("u", "id", "b").but(func(t *Table) { t.Key = []string{"id", "b"} }))},
				{"another case in quotes", links(Postgres, linkTo("u", `"Id"`), aTable("u", "id"))},
			},
			silent: []example{
				{"the key", links(Postgres, linkTo("u", "id"), aTable("u", "id"))},
				{"the key that is meant", links(Postgres, linkTo("u"), aTable("u", "id"))},
				{"another case", links(Postgres, linkTo("U", "ID"), aTable("u", "id"))},
				{"unique", links(Postgres, linkTo("u", "b"), aTable("u", "id", "b").but(withIndex(Index{Columns: []string{"b"}, Unique: true})))},
				{"not unique in MySQL", links(MySQL, linkTo("u", "b"), aTable("u", "id", "b"))},
				{"a schema that is not whole", brokenUp(links(Postgres, linkTo("gone", "id"), aTable("u", "id")))},
				{"to a table that is not whole", links(Postgres, linkTo("u", "gone"), aTable("u", "id").but(partial))},
				{"from a table that is not whole", links(Postgres, linkTo("gone", "id"), aTable("u", "id"), partial)},
				{"into a schema made elsewhere", links(Postgres, linkTo("auth.users", "id"), aTable("u", "id"))},
			},
		},
		KindLinkNoIndex: {
			fires: []example{
				{"none", indexed()},
				{"not at the beginning", indexed(Index{Name: "x", Columns: []string{"b", "a"}})},
				{"by an expression", indexed(Index{Name: "x", Columns: []string{"", "a"}})},
				{"of some rows", indexed(Index{Name: "x", Columns: []string{"a"}, Partial: true, Where: "b > 1"})},
				{"of the rows where another field is not empty", indexed(Index{Name: "x", Columns: []string{"a"}, Partial: true, Where: "b IS NOT NULL"})},
				{"GIN", indexed(Index{Name: "x", Columns: []string{"a"}, Method: "gin"})},
				{"hash of two", indexed(Index{Name: "x", Columns: []string{"a", "b"}, Method: "hash"})},
			},
			silent: []example{
				{"an index", indexed(long)},
				{"unique", indexed(unique)},
				{"hash", indexed(Index{Name: "x", Columns: []string{"a"}, Method: "hash"})},
				{"of the rows that have it", indexed(Index{Name: "x", Columns: []string{"a"}, Partial: true, Where: "(t.A is not null)"})},
				{"the key begins with it", aDatabase(SQLite, aTable("t", "a", "b").but(linkTo("u")), aTable("u", "id"))},
				{"a dead link", links(Postgres, linkTo("u", "gone"), aTable("u", "id"), func(t *Table) { t.Indexes = nil })},
				{"MySQL", links(MySQL, linkTo("u", "id"), aTable("u", "id"), func(t *Table) { t.Indexes = nil })},
				{"a table that is not whole", links(Postgres, linkTo("u", "id"), aTable("u", "id"), func(t *Table) { t.Indexes = nil }, partial)},
			},
		},
		KindFilterNoIndex: {
			fires: []example{
				{"three functions", queried(aDatabase(SQLite, aTable("t", "id", "a")), three...)},
				{"one name in three packages", queried(aDatabase(SQLite, aTable("t", "id", "a")), filtered("x/a.go", "f"), filtered("y/a.go", "f"), filtered("a.go", "f"))},
				{"beside one that is only compared", queried(aDatabase(SQLite, aTable("t", "id", "a")),
					asks("f", "filter id", "filter a"), asks("g", "filter id", "lookup a"), asks("h", "lookup a"))},
				{"beside a lookup without an index", queried(aDatabase(SQLite, aTable("t", "id", "a", "b").but(withIndex(Index{Columns: []string{"id", "b"}}))),
					asks("f", "lookup b", "filter a"), asks("g", "lookup b", "filter a"), asks("h", "filter a"))},
				{"joined to rows that are not found", queried(aDatabase(SQLite, aTable("t", "id", "a"), aTable("u", "id", "b")),
					asks("f", "join id", "filter a", "lookup u.b"), asks("g", "join id", "filter a", "filter u.id"), asks("h", "join id", "filter a"))},
				{"joined without an index", queried(aDatabase(SQLite, aTable("t", "id", "a", "b"), aTable("u", "id")),
					asks("f", "join b", "filter a", "lookup u.id"), asks("g", "join b", "filter a", "lookup u.id"), asks("h", "join b", "filter a", "lookup u.id"))},
				{"GIN", queried(aDatabase(Postgres, aTable("t", "id", "a").but(withIndex(Index{Columns: []string{"a"}, Method: "gin"}))), three...)},
			},
			silent: []example{
				{"two functions", queried(aDatabase(SQLite, aTable("t", "id", "a")), filtered("x/a.go", "f"), filtered("x/a.go", "g"), filtered("x/b.go", "f"))},
				{"beside the key", queried(aDatabase(SQLite, aTable("t", "id", "a")),
					asks("f", "lookup id", "filter a"), asks("g", "filter a", "lookup id"), asks("h", "lookup id", "lookup a"), asks("i", "filter a"))},
				{"beside the first field of an index", queried(aDatabase(SQLite, aTable("t", "id", "a", "b", "c").but(withIndex(Index{Columns: []string{"b", "c"}}))),
					asks("f", "lookup b", "filter a"), asks("g", "lookup b", "filter a"), asks("h", "lookup b", "filter a"))},
				{"joined by an index to rows that are found", queried(aDatabase(SQLite, aTable("t", "id", "a"), aTable("u", "id", "t_id")),
					asks("f", "join id", "filter a", "lookup u.id"), asks("g", "lookup u.id", "join u.t_id", "join id", "filter a"), asks("h", "join id", "lookup u.id", "filter a"))},
				{"no function", queried(aDatabase(SQLite, aTable("t", "id", "a")), filtered("x/a.sql", ""), filtered("y/a.sql", ""), filtered("z/a.sql", ""))},
				{"an index", queried(repeated(long), three...)},
				{"the key", queried(aDatabase(SQLite, aTable("t", "a")), three...)},
				{"said of the link", queried(indexed(), three...)},
				{"a table that is not whole", queried(aDatabase(SQLite, aTable("t", "id", "a").but(partial)), three...)},
				{"no such table", queried(aDatabase(SQLite, aTable("u", "id", "a")), three...)},
			},
		},
		KindIndexRepeated: {
			fires: []example{
				{"the beginning of another", repeated(long, short)},
				{"the same twice", repeated(short, Index{Name: "again", Columns: []string{"A"}, Method: "btree"})},
				{"the beginning of a rule", repeated(short, Index{Columns: []string{"a", "b"}, Unique: true, Implicit: true})},
				{"the same twice, by other operators", repeated(
					Index{Name: "x", Columns: []string{"a"}, Options: []string{"text_pattern_ops"}},
					Index{Name: "y", Columns: []string{"a", "b"}, Options: []string{"TEXT_PATTERN_OPS", "DESC"}})},
				{"the key", repeated(Index{Name: "x", Columns: []string{"id"}})},
			},
			silent: []example{
				{"other operators", repeated(short, Index{Name: "x", Columns: []string{"a"}, Options: []string{"text_pattern_ops"}})},
				{"from the last to the first", repeated(long, Index{Name: "x", Columns: []string{"a"}, Options: []string{"DESC"}})},
				{"so many letters of it", repeated(Index{Name: "x", Columns: []string{"a"}, Options: []string{"(10)"}}, short)},
				{"another order", repeated(long, Index{Name: "x", Columns: []string{"b"}})},
				{"unique", repeated(long, Index{Name: "x", Columns: []string{"a"}, Unique: true})},
				{"with a condition", repeated(long, Index{Name: "x", Columns: []string{"a"}, Partial: true, Where: "b = 1"})},
				{"beside one with a condition", repeated(short, Index{Name: "x", Columns: []string{"a", "b"}, Partial: true, Where: "b = 1"})},
				{"an expression", repeated(Index{Name: "x", Columns: []string{""}}, Index{Name: "y", Columns: []string{""}})},
				{"GIN beside an ordinary one", repeated(short, Index{Name: "x", Columns: []string{"a"}, Method: "gin"})},
				{"fulltext before an ordinary one", repeated(Index{Name: "x", Columns: []string{"a", "b"}, Method: "fulltext"}, short)},
				{"a table that is not whole", aDatabase(Postgres, aTable("t", "id", "a", "b").but(withIndex(long)).but(withIndex(short)).but(partial))},
			},
		},
		KindUnknownColumn: {
			fires: []example{{"a field no table has", queried(aDatabase(SQLite, aTable("t", "id")), missing(true))}},
			silent: []example{
				{"a query that is not whole", queried(aDatabase(SQLite, aTable("t", "id")), missing(false))},
				{"a schema that is not whole", queried(brokenUp(aDatabase(SQLite, aTable("t", "id"))), missing(true))},
				{"a table that is not whole", queried(aDatabase(SQLite, aTable("t", "id").but(partial)), missing(true))},
			},
		},
		KindNoRollback: {
			fires: []example{
				{"no way back", history(ToolMigrate, "migrations", nil)},
				{"an empty one", history(ToolGoose, "migrations", &Place{File: "1.sql", Start: 5, End: 5})},
			},
			silent: []example{
				{"a way back", history(ToolMigrate, "migrations", &Place{File: "1.down.sql", End: 5})},
				{"a tool that knows none", history(ToolPrisma, "migrations", nil)},
				{"a tool that is not known", history("", "migrations", nil)},
				{"no migrations", history("", "sql", nil)},
			},
		},
	}

	for _, k := range kindsOf {
		c, ok := cases[k.kind]
		if !ok || len(c.fires) == 0 || len(c.silent) == 0 {
			t.Errorf("%s has no example of both", k.kind)
			continue
		}
		delete(cases, k.kind)
		of := func(db Database) (out []Finding) {
			_, found := Judge([]Database{db})
			for _, f := range found {
				if f.Kind == k.kind {
					out = append(out, f)
				}
			}
			return out
		}
		for _, e := range c.fires {
			got := of(e.db)
			if len(got) != 1 {
				t.Errorf("%s, %s: %d findings, want one: %+v", k.kind, e.name, len(got), got)
				continue
			}
			if f := got[0]; f.Part != k.part || f.Fact != k.fact || f.DB != "db" || len(f.At) == 0 {
				t.Errorf("%s, %s: %+v", k.kind, e.name, f)
			}
		}
		for _, e := range c.silent {
			if got := of(e.db); len(got) != 0 {
				t.Errorf("%s, %s: it is not silent: %+v", k.kind, e.name, got)
			}
		}
	}
	for kind := range cases {
		t.Errorf("examples of %s, which is no kind", kind)
	}
	for _, kind := range enabled {
		if !slices.ContainsFunc(kindsOf, func(k struct {
			kind, part string
			fact       bool
		}) bool {
			return k.kind == kind
		}) {
			t.Errorf("%s is on and is no kind", kind)
		}
	}
}

func TestJudge_WhatAFindingSays(t *testing.T) {
	a := aTable("t", "id", "a", "b").but(linkTo("u", "id"))
	a.Indexes = []Index{{Columns: []string{"b", "a"}, Unique: true, Implicit: true}, {Name: "by_b", Columns: []string{"b"}}, {Name: "b_a", Columns: []string{"b", "a"}}}
	db := aDatabase(SQLite, a, aTable("u", "id"))
	db.Queries = []Query{{Whole: true, Missing: []Use{
		{Table: "T", Column: "nope", At: Place{File: "b.go", Line: 1}}, {Table: "t", Column: "nope", At: Place{File: "a.go", Line: 7}}}}}
	_, found := Judge([]Database{db})
	var got []string
	for _, f := range found {
		got = append(got, fmt.Sprintf("%s %q %d", f.Kind, f.About(), len(f.At)))
	}
	want := []string{
		`link_no_index ["db" "t" "a" "" "u"] 1`,
		`index_repeated ["db" "t" "b" "by_b" "(b, a)"] 1`,
		`index_repeated ["db" "t" "b, a" "b_a" "(b, a)"] 1`,
		`unknown_column ["db" "t" "nope" "" ""] 2`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if f := found[len(found)-1]; f.N != 2 || f.At[0].File != "a.go" {
		t.Errorf("%+v", f)
	}
}

// A field that could be of several tables is one finding in one query, and
// another one in a query of other tables.
func TestJudge_UnrelatedQueriesAreNotOneFinding(t *testing.T) {
	db := aDatabase(SQLite, aTable("t", "id"), aTable("u", "id"), aTable("v", "id"))
	for i, tables := range [][]string{{"u", "t", "u"}, {"v", "u"}, {"t", "u"}} {
		q := Query{Whole: true, Missing: []Use{{Column: "nope", At: Place{File: "a.go", Line: i + 1}}}}
		for _, name := range tables {
			q.Uses = append(q.Uses, Use{Table: name, How: "read"})
		}
		db.Queries = append(db.Queries, q)
	}
	_, found := Judge([]Database{db})
	var got []string
	for _, f := range found {
		got = append(got, fmt.Sprintf("%q of %q in %d", f.Column, f.Other, f.N))
	}
	if want := []string{`"nope" of "t, u" in 2`, `"nope" of "u, v" in 1`}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestJudge_NoDatabaseNoParts(t *testing.T) {
	for _, dbs := range [][]Database{nil, {}} {
		if parts, found := Judge(dbs); len(parts) != 0 || len(found) != 0 {
			t.Errorf("%v, %v", parts, found)
		}
	}
}

func partNamed(t *testing.T, name string, dbs ...Database) Part {
	t.Helper()
	parts, _ := Judge(dbs)
	for _, p := range parts {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no part %s in %+v", name, parts)
	return Part{}
}

func TestJudge_PartialSchemaIsNotClean(t *testing.T) {
	clean := aDatabase(SQLite, aTable("t", "id"))
	clean.Queries = []Query{{Whole: true}}
	built := clean
	built.Queries = []Query{{Whole: true}, {Whole: false}}
	broken := clean
	broken.Whole, broken.Why = false, WhyDynamicDDL
	half := aDatabase(SQLite, aTable("t", "id"), aTable("u", "id").but(func(t *Table) { t.Whole, t.Why = false, WhyCopied }))
	half.Queries = clean.Queries
	silent := aDatabase(SQLite, aTable("t", "id"))
	unjudged, unsure := clean, clean
	unjudged.ByHand = []Hand{{Reason: HandMention}, {Reason: HandUnjudged}}
	unsure.ByHand = []Hand{{Column: "value", Reason: HandUnsure}}
	asked := clean
	asked.ByHand = []Hand{{Table: "t", Reason: HandMention}}

	for _, c := range []struct {
		name    string
		dbs     []Database
		part    string
		checked bool
		why     string
	}{
		{"clean", []Database{clean}, PartQueries, true, ""},
		{"clean", []Database{clean}, PartKeys, true, ""},
		{"clean", []Database{clean}, PartIndexes, true, ""},
		{"partial", []Database{broken}, PartQueries, false, WhyDynamicDDL},
		{"partial", []Database{broken}, PartKeys, false, WhyDynamicDDL},
		{"partial", []Database{broken}, PartIndexes, true, WhyDynamicDDL},
		{"one of two is partial", []Database{clean, broken}, PartQueries, true, WhyDynamicDDL},
		{"a table is partial", []Database{half}, PartQueries, true, WhyCopied},
		{"a table is partial", []Database{half}, PartKeys, true, WhyCopied},
		{"a query is built", []Database{built}, PartQueries, true, WhyBuiltQuery},
		{"a part of a query is not judged", []Database{unjudged}, PartQueries, true, WhyUnjudged},
		{"a word of a query is not known", []Database{unsure}, PartQueries, true, WhyUnjudged},
		{"a table is mentioned elsewhere", []Database{asked}, PartQueries, true, ""},
		{"no queries", []Database{silent}, PartQueries, false, WhyNoQueries},
	} {
		if p := partNamed(t, c.part, c.dbs...); p.Checked != c.checked || p.Why != c.why || !p.Applies || p.Share {
			t.Errorf("%s: %+v, want checked %v because %q", c.name, p, c.checked, c.why)
		}
	}
}

func TestJudge_RollbackIsAShare(t *testing.T) {
	db := aDatabase(SQLite, aTable("t", "id"))
	db.From, db.Tool = "migrations", ToolMigrate
	for i := range 10 {
		m := Migration{Version: fmt.Sprint(i)}
		if i < 3 {
			m.Down = &Place{File: "x", Start: 1, End: 2}
		}
		db.Migrations = append(db.Migrations, m)
	}
	if p := partNamed(t, PartRollback, db); !p.Applies || !p.Share || !p.Checked || p.Have != 3 || p.Of != 10 {
		t.Errorf("%+v", p)
	}
	// A tool that has undo in one edition only: whoever writes it, uses it.
	db.Tool = ToolFlyway
	if p := partNamed(t, PartRollback, db); !p.Applies || p.Have != 3 {
		t.Errorf("%+v", p)
	}
	db.Migrations = db.Migrations[3:]
	if p := partNamed(t, PartRollback, db); p.Applies || p.Checked || p.Of != 0 {
		t.Errorf("%+v", p)
	}
}

func TestJudge_StableOrderAndIDs(t *testing.T) {
	make := func(line int, reversed bool) []Database {
		var dbs []Database
		for _, id := range []string{"a", "b"} {
			db := aDatabase(SQLite)
			db.ID, db.Tables = id, nil
			for _, name := range []string{"t", "u", "v"} {
				tab := aTable(name, "id", "a", "b").but(linkTo("gone", "id")).but(func(t *Table) { t.Key = nil })
				tab.Indexes = []Index{{Name: "x", Columns: []string{"b"}}, {Name: "y", Columns: []string{"b", "a"}}, {Columns: []string{"id"}}}
				tab.At.Line += line
				db.Tables = append(db.Tables, tab)
			}
			for i, fn := range []string{"f", "g", "h", "i"} {
				q := filtered(fn+".go", fn)
				q.Uses[0].At.Line += line
				q.Missing = []Use{{Table: "u", Column: fn, At: Place{File: "x.go", Line: line + i}}}
				db.Queries = append(db.Queries, q)
			}
			if reversed {
				slices.Reverse(db.Tables)
			}
			dbs = append(dbs, db)
		}
		if reversed {
			slices.Reverse(dbs)
		}
		return dbs
	}
	parts, first := Judge(make(0, false))
	if len(first) < 20 {
		t.Fatalf("only %d findings", len(first))
	}
	for range 20 {
		if p, f := Judge(make(0, false)); !reflect.DeepEqual(p, parts) || !reflect.DeepEqual(f, first) {
			t.Fatal("the same databases are judged in another order")
		}
	}
	names := func(found []Finding) (out []string) {
		for _, f := range found {
			out = append(out, f.Kind+strings.Join(f.About(), "|"))
		}
		return out
	}
	for _, other := range [][]Database{make(40, false), make(0, true)} {
		if _, f := Judge(other); !slices.Equal(names(f), names(first)) {
			t.Error("the findings have other names after a shift, or come in another order")
		}
	}
	if all := names(first); len(slices.Compact(slices.Sorted(slices.Values(all)))) != len(all) {
		t.Errorf("two findings have one name: %q", all)
	}
}

// The tables here are what a file of a megabyte can hold.
// The work is counted and not timed: it is as much as there is to look at once.
func TestJudge_TablesOfAQueryAreWorkedOutOnce(t *testing.T) {
	const n = 5000
	db := aDatabase(SQLite)
	q := Query{Whole: true}
	for i := range n {
		q.Uses = append(q.Uses, Use{Table: fmt.Sprintf("t%04d", i), Column: "a", How: "read"})
		q.Missing = append(q.Missing, Use{Column: fmt.Sprint("nope", i)})
	}
	db.Queries = []Query{q, {Whole: true, Uses: q.Uses}}
	j := newJudge(&db)
	j.queries(&Part{})
	if len(j.found) != n || j.walked != n {
		t.Errorf("%d findings, %d uses walked over, want %d of both", len(j.found), j.walked, n)
	}
	// Every finding carries the names, so they are not all given.
	if other := j.found[n-1].Other; other != "t0000, t0001, t0002, t0003, t0004, t0005, t0006, t0007, …" {
		t.Errorf("the tables are %.200q", other)
	}
}

func TestJudge_CostIsBounded(t *testing.T) {
	a := aTable("t", "id")
	var wide []string
	for i := range 20000 {
		name := fmt.Sprint("c", i)
		a.Columns = append(a.Columns, Column{Name: name})
		a.Links = append(a.Links, Link{Columns: []string{name}, Table: "t", To: []string{"id"}})
		a.Indexes = append(a.Indexes, Index{Name: "i" + name, Columns: []string{name, "id"}}, Index{Name: "j" + name, Columns: []string{name}})
		wide = append(wide, name)
	}
	a.Indexes = append(a.Indexes, Index{Name: "wide", Columns: wide})
	a.Links = append(a.Links, Link{Columns: wide, Table: "t", To: wide})
	db := aDatabase(Postgres, a)
	for range 20000 {
		db.Queries = append(db.Queries, filtered("a.go", "f"))
	}
	start := time.Now()
	_, found := Judge([]Database{db})
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("it took %v", took)
	} else {
		t.Logf("%d findings in %v", len(found), took)
	}
}

// A link that names no fields leads to the key, and that one is looked at once
// for all of them.
func TestJudge_KeyIsLookedAtOnceForAllLinks(t *testing.T) {
	const n = 3000
	to, from := Table{Name: "wide", Whole: true}, aTable("many", "a")
	for i := range n {
		name := fmt.Sprint("c", i)
		to.Columns = append(to.Columns, Column{Name: name})
		to.Key = append(to.Key, name)
		from.Links = append(from.Links, Link{Columns: []string{"a"}, Table: "wide"})
	}
	db := aDatabase(SQLite, to, from)
	j := newJudge(&db)
	j.keys(&Part{})
	j.indexes(&Part{})
	if j.walked > n+1 {
		t.Errorf("%d fields of keys were gone over, want no more than %d", j.walked, n+1)
	}
	if dead := slices.DeleteFunc(j.found, func(f Finding) bool { return f.Kind != KindDeadLink }); len(dead) != n {
		t.Errorf("%d dead links, want %d", len(dead), n)
	}
}

// A key without a name of its own is called by its fields in every finding
// about it, so not by thousands of them.
func TestJudge_NameOfAWideKeyIsShort(t *testing.T) {
	a := Table{Name: "t", Whole: true}
	for i := range 3000 {
		name := fmt.Sprintf("c%04d", i)
		a.Columns = append(a.Columns, Column{Name: name, NotNull: true})
		a.Key = append(a.Key, name)
	}
	a.Indexes = []Index{{Name: "i", Columns: []string{"c0000"}}}
	_, found := Judge([]Database{aDatabase(SQLite, a)})
	i := slices.IndexFunc(found, func(f Finding) bool { return f.Kind == KindIndexRepeated })
	if i < 0 {
		t.Fatal("the index is not said to be repeated")
	}
	if other := found[i].Other; strings.Count(other, "c") != maxIndexed || !strings.HasSuffix(other, ", c0063, …)") {
		t.Errorf("the key is called %.60q… (%d bytes)", other, len(other))
	}
}

// A kind that was wrong more often than right is taken out of enabled. Nothing
// else is said in its place, and it hides nothing from the others.
func TestJudge_DisabledKindIsNotReported(t *testing.T) {
	all := enabled
	t.Cleanup(func() { enabled = all })

	bad := aTable("t", "id", "a").but(linkTo("u")).but(func(t *Table) { t.Key = nil })
	db := aDatabase(SQLite, bad, aTable("u", "id"))
	db.Queries = []Query{filtered("x/a.go", "f"), filtered("x/a.go", "g"), filtered("x/b.go", "h")}

	for _, c := range []struct{ off, want string }{
		{"", "no_key link_no_index"}, // one index is missing, and is asked for once
		{KindNoKey, "link_no_index"},
		{KindLinkNoIndex, "no_key filter_no_index"},
		{KindFilterNoIndex, "no_key link_no_index"},
	} {
		enabled = slices.DeleteFunc(slices.Clone(all), func(kind string) bool { return kind == c.off })
		parts, found := Judge([]Database{db})
		var kinds []string
		for _, f := range found {
			kinds = append(kinds, f.Kind)
		}
		if got := strings.Join(kinds, " "); got != c.want {
			t.Errorf("without %q: %s, want %s", c.off, got, c.want)
		}
		if len(parts) != 4 || !parts[0].Checked || !parts[1].Checked {
			t.Errorf("without %q: the parts are %+v", c.off, parts)
		}
	}
}
