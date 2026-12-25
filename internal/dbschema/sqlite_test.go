package dbschema

import (
	"database/sql"
	"encoding/json"
	"sort"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// openSQLite is an empty database in memory with the statements run in it.
func openSQLite(t *testing.T, statements ...string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	// Every connection to :memory: is a database of its own.
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, s := range statements {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("SQLite refuses %q: %v", s, err)
		}
	}
	return db
}

// sqliteTables is the schema as SQLite itself tells it, in the package's own
// types and without what it does not tell: places and the text of WHERE.
func sqliteTables(t *testing.T, db *sql.DB) []Table {
	t.Helper()
	var tables []Table
	for _, r := range rows(t, db, `SELECT name, type, wr FROM pragma_table_list
		WHERE schema = 'main' AND type IN ('table', 'virtual') AND name NOT LIKE 'sqlite~_%' ESCAPE '~'`) {
		tab := Table{Name: r[0].(string), Virtual: r[1] == "virtual", WithoutRowid: r[2].(int64) != 0, Whole: true}
		key := map[int64]string{}
		for _, c := range rows(t, db, `SELECT name, type, "notnull", dflt_value, pk, hidden FROM pragma_table_xinfo(?)`, tab.Name) {
			// 1 is a column a virtual table keeps to itself; 2 and 3 are computed ones.
			if c[5].(int64) == 1 {
				continue
			}
			col := Column{Name: c[0].(string), Type: c[1].(string), NotNull: c[2].(int64) != 0, Generated: c[5].(int64) > 1}
			if d, ok := c[3].(string); ok {
				col.Default = &d
			}
			if n := c[4].(int64); n > 0 {
				key[n] = col.Name
			}
			tab.Columns = append(tab.Columns, col)
		}
		for n := int64(1); key[n] != ""; n++ {
			tab.Key = append(tab.Key, key[n])
		}
		var last int64 = -1
		for _, f := range rows(t, db, `SELECT id, "table", "from", "to", on_delete, on_update FROM pragma_foreign_key_list(?) ORDER BY id, seq`, tab.Name) {
			if f[0].(int64) != last {
				last = f[0].(int64)
				tab.Links = append(tab.Links, Link{Table: f[1].(string), To: []string{}, OnDelete: f[4].(string), OnUpdate: f[5].(string)})
			}
			l := &tab.Links[len(tab.Links)-1]
			l.Columns = append(l.Columns, f[2].(string))
			if to, ok := f[3].(string); ok {
				l.To = append(l.To, to)
			}
		}
		for _, x := range rows(t, db, `SELECT name, "unique", origin, partial FROM pragma_index_list(?)`, tab.Name) {
			idx := Index{Name: x[0].(string), Unique: x[1].(int64) != 0, Implicit: x[2] != "c", Partial: x[3].(int64) != 0}
			for _, c := range rows(t, db, `SELECT name, "desc", coll FROM pragma_index_xinfo(?) WHERE key ORDER BY seqno`, idx.Name) {
				name, _ := c[0].(string)
				idx.Columns = append(idx.Columns, name)
				if idx.Implicit || name == "" {
					continue
				}
				option := ""
				if c[2] != "BINARY" {
					option = "COLLATE " + c[2].(string)
				}
				if c[1].(int64) != 0 {
					option += " DESC"
				}
				idx.Options = withOption(idx.Options, len(idx.Columns), strings.TrimSpace(option))
			}
			if idx.Implicit {
				idx.Name = ""
			}
			tab.Indexes = append(tab.Indexes, idx)
		}
		tables = append(tables, tab)
	}
	return tables
}

func rows(t *testing.T, db *sql.DB, query string, args ...any) [][]any {
	t.Helper()
	r, err := db.Query(query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer r.Close()
	names, err := r.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out [][]any
	for r.Next() {
		vals := make([]any, len(names))
		ptrs := make([]any, len(names))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := r.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		out = append(out, vals)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// shapeOf writes a schema so that two can be compared as text: without places,
// in one order, and with the spellings evened out that mean the same.
func shapeOf(t *testing.T, tables []Table) string {
	t.Helper()
	tight := func(s string) string {
		for len(s) > 1 && s[0] == '(' && s[len(s)-1] == ')' {
			s = strings.TrimSpace(s[1 : len(s)-1])
		}
		return strings.Join(strings.Fields(s), "")
	}
	action := func(s string) string {
		if s == "NO ACTION" {
			return ""
		}
		return s
	}
	out := make([]Table, 0, len(tables))
	for _, tab := range tables {
		tab.At = Place{}
		tab.Columns = append([]Column(nil), tab.Columns...)
		for i := range tab.Columns {
			c := &tab.Columns[i]
			// SQLite tells the types it knows in capitals.
			c.At, c.Type = Place{}, strings.ToUpper(tight(c.Type))
			if c.Default != nil {
				d := tight(*c.Default)
				c.Default = &d
			}
			if tab.Virtual { // its module says what they are, or nothing
				c.Type, c.NotNull = "", false
			}
		}
		tab.Links = append([]Link(nil), tab.Links...)
		for i := range tab.Links {
			l := &tab.Links[i]
			l.At, l.OnDelete, l.OnUpdate = Place{}, action(l.OnDelete), action(l.OnUpdate)
		}
		tab.Indexes = append([]Index(nil), tab.Indexes...)
		for i := range tab.Indexes {
			tab.Indexes[i].At, tab.Indexes[i].Where = Place{}, ""
		}
		sortByText(tab.Links)
		sortByText(tab.Indexes)
		out = append(out, tab)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	b, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func sortByText[T any](s []T) {
	key := func(v T) string { b, _ := json.Marshal(v); return string(b) }
	sort.Slice(s, func(i, j int) bool { return key(s[i]) < key(s[j]) })
}
