package dbschema

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func changesOf(changes []Change) string {
	var out []string
	for _, c := range changes {
		s := c.What + " " + c.Table
		if c.Column != "" {
			s += "." + c.Column
		}
		if c.Index != "" {
			s += "#" + c.Index
		}
		if c.From != "" {
			s += " was " + c.From
		}
		out = append(out, s)
	}
	return strings.Join(out, "; ")
}

func TestCompare(t *testing.T) {
	const lite = "PRAGMA foreign_keys = ON;\n"
	const base = lite + "CREATE TABLE a (id integer PRIMARY KEY, b text, c text, d integer);\nCREATE INDEX a_b ON a (b) WHERE c IS NOT NULL;\nCREATE TABLE q (a_id integer);"
	for _, c := range []struct{ name, before, after, want string }{
		{"nothing", base, base, ""},
		{"written otherwise", base, lite + "CREATE TABLE Q (A_ID INTEGER);\nCREATE TABLE A (id INTEGER PRIMARY KEY, B text, c TEXT, d integer);\nCREATE INDEX a_b ON a (b) WHERE c IS NOT NULL;", ""},
		{"a field", base, base + "\nALTER TABLE a ADD COLUMN e text;", "added a.e"},
		{"a field that went", base, base + "\nALTER TABLE a DROP COLUMN d;", "removed a.d"},
		{"a field with another name", base, base + "\nALTER TABLE a RENAME COLUMN c TO z;", "renamed a.z was c"},
		{"two beside each other", base, base + "\nALTER TABLE a RENAME COLUMN c TO y;\nALTER TABLE a RENAME COLUMN b TO z;", "renamed a.y was c; renamed a.z was b"},
		{"names in a ring", base, base + "\nALTER TABLE a RENAME COLUMN c TO x;\nALTER TABLE a RENAME COLUMN b TO y;", "renamed a.x was c; renamed a.y was b"},
		{"one went and one came", base, base + "\nALTER TABLE a DROP COLUMN b;\nALTER TABLE a ADD COLUMN z text;", "removed a#a_b; removed a.b; added a.z"},
		{"another in its place", base, strings.Replace(base, ", d integer", ", z real", 1), "removed a.d; added a.z"},
		{"a type", base, strings.Replace(base, ", d integer", ", d real", 1), "changed a.d"},
		{"NOT NULL", base, strings.Replace(base, ", d integer", ", d integer NOT NULL", 1), "changed a.d"},
		{"a default", base, strings.Replace(base, ", d integer", ", d integer DEFAULT 1", 1), "changed a.d"},
		{"an index", base, base + "\nCREATE INDEX n ON q (a_id);", "added q#n"},
		{"an index that went", base, base + "\nDROP INDEX a_b;", "removed a#a_b"},
		{"an index with another name", base, base + "\nDROP INDEX a_b;\nCREATE INDEX n ON a (b) WHERE c IS NOT NULL;", "renamed a#n was a_b"},
		{"an index on another field", base, strings.Replace(base, "ON a (b)", "ON a (d)", 1), "changed a#a_b"},
		{"its condition", base, strings.Replace(base, "WHERE c", "WHERE b", 1), "changed a#a_b"},
		{"its order", base, strings.Replace(base, "ON a (b)", "ON a (b DESC)", 1), "changed a#a_b"},
		{"a rule", base, strings.Replace(base, "a_id integer", "a_id integer UNIQUE", 1), "changed q"},
		{"two rules", base, strings.Replace(base, "a_id integer", "a_id integer UNIQUE, b integer, UNIQUE (a_id, b)", 1), "changed q; added q.b"},
		{"a rule on another field", strings.Replace(base, "b text", "b text UNIQUE", 1), strings.Replace(base, "c text", "c text UNIQUE", 1), "changed a"},
		{"the key", base, strings.Replace(base, "id integer PRIMARY KEY", "id integer", 1), "changed a"},
		{"a key that came", base, strings.Replace(base, "a_id integer", "a_id integer PRIMARY KEY", 1), "changed q"},
		{"a key that came, in PostgreSQL", "CREATE EXTENSION x; CREATE TABLE u (id int);", "CREATE EXTENSION x; CREATE TABLE u (id int PRIMARY KEY);", "changed u; changed u.id"},
		{"a link", base, strings.Replace(base, "a_id integer", "a_id integer REFERENCES a (id)", 1), "changed q"},
		{"a table", base, base + "\nCREATE TABLE z (id integer);\nDROP TABLE q;", "removed q; added z"},
		{"all of it", "", base, "added a; added q"},
	} {
		read := func(sql string) []Database {
			if sql == "" {
				return nil
			}
			return []Database{readOne(t, files{"m/1_x.sql": sql})}
		}
		before, after := read(c.before), read(c.after)
		got := changesOf(Compare(before, after))
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
		if (got == "") != (len(Compare(after, before)) == 0) {
			t.Errorf("%s: back there is %s", c.name, changesOf(Compare(after, before)))
		}
		for range 5 {
			if again := changesOf(Compare(before, after)); again != got {
				t.Errorf("%s: now %s and then %s", c.name, got, again)
			}
		}
	}
	two := func(first, second string) []Database {
		return readAll(t, files{"x/1_x.sql": first, "y/1_x.sql": second}.input())
	}
	const x, y = "CREATE TABLE a (id integer);", "CREATE TABLE b (id integer);"
	if got := changesOf(Compare(two(x, y), two(x+"CREATE TABLE c (id integer);", y+"CREATE TABLE a (id integer);"))); got != "added c; added a" {
		t.Errorf("of two databases: %s", got)
	}
}

// Whatever the model has of a table, a change of it is seen: by it a migration
// that was built is held to what was asked for.
func TestSameTable_SeesEveryField(t *testing.T) {
	table := func() *Table {
		return &Table{Name: "a", Columns: []Column{{Name: "id", Type: "int"}, {Name: "b", Type: "text", Default: ptr("1")}}, Key: []string{"id"},
			Links:   []Link{{Columns: []string{"b"}, Table: "q", To: []string{"id"}}},
			Indexes: []Index{{Name: "x", Columns: []string{"b"}, Options: []string{"DESC"}, Partial: true, Where: "b > 1"}, {Name: "y", Columns: []string{"id"}}}}
	}
	same := map[string]func(t *Table){
		"nothing":   func(t *Table) {},
		"places":    func(t *Table) { t.At.Line, t.Columns[0].At.Line, t.Indexes[0].At.Line, t.Links[0].At.Line = 9, 9, 9, 9 },
		"the order": func(t *Table) { slices.Reverse(t.Indexes) },
		"spaces":    func(t *Table) { t.Indexes[0].Where = "B  >  1" },
	}
	other := map[string]func(t *Table){
		"name": func(t *Table) { t.Name = "z" }, "virtual": func(t *Table) { t.Virtual = true }, "rowid": func(t *Table) { t.WithoutRowid = true },
		"key": func(t *Table) { t.Key = nil }, "column": func(t *Table) { t.Columns[1].Name = "z" }, "columns": func(t *Table) { t.Columns = t.Columns[:1] },
		"order": func(t *Table) { slices.Reverse(t.Columns) }, "type": func(t *Table) { t.Columns[1].Type = "z" }, "null": func(t *Table) { t.Columns[1].NotNull = true },
		"default": func(t *Table) { t.Columns[1].Default = ptr("2") }, "no default": func(t *Table) { t.Columns[1].Default = nil }, "generated": func(t *Table) { t.Columns[1].Generated = true },
		"link": func(t *Table) { t.Links = nil }, "link table": func(t *Table) { t.Links[0].Table = "z" }, "link to": func(t *Table) { t.Links[0].To = nil },
		"link columns": func(t *Table) { t.Links[0].Columns[0] = "id" }, "on delete": func(t *Table) { t.Links[0].OnDelete = "CASCADE" }, "on update": func(t *Table) { t.Links[0].OnUpdate = "CASCADE" },
		"index": func(t *Table) { t.Indexes = t.Indexes[:1] }, "index name": func(t *Table) { t.Indexes[0].Name = "z" }, "index columns": func(t *Table) { t.Indexes[0].Columns[0] = "" },
		"options": func(t *Table) { t.Indexes[0].Options = nil }, "unique": func(t *Table) { t.Indexes[0].Unique = true }, "partial": func(t *Table) { t.Indexes[0].Partial = false },
		"implicit": func(t *Table) { t.Indexes[0].Implicit = true }, "where": func(t *Table) { t.Indexes[0].Where = "b > 2" }, "method": func(t *Table) { t.Indexes[0].Method = "gin" },
	}
	for _, dialect := range []string{SQLite, Postgres, MySQL, ""} {
		for name, change := range same {
			b := table()
			if change(b); !sameTable(dialect, table(), b) {
				t.Errorf("%s: %s makes it another", dialect, name)
			}
		}
		for name, change := range other {
			b := table()
			if change(b); sameTable(dialect, table(), b) || sameTable(dialect, b, table()) {
				t.Errorf("%s: %s is not seen", dialect, name)
			}
		}
	}
}

// To compare two schemas takes the time their size does.
func TestCompare_CostGrowsEvenly(t *testing.T) {
	schemas := map[int][2][]Database{}
	growsEvenly(t, "tables with fields", func(n int) {
		if schemas[n][0] == nil {
			var a, b Table
			for i := range n {
				a.Columns = append(a.Columns, Column{Name: fmt.Sprintf("a%d", i), Type: "int"})
				b.Columns = append(b.Columns, Column{Name: fmt.Sprintf("b%d", i), Type: "int"})
				a.Indexes = append(a.Indexes, Index{Name: fmt.Sprintf("x%d", i), Columns: []string{a.Columns[i].Name}, Partial: true, Where: a.Columns[i].Name + " > 1"})
				b.Indexes = append(b.Indexes, Index{Name: fmt.Sprintf("y%d", i), Columns: []string{b.Columns[i].Name}, Partial: true, Where: b.Columns[i].Name + " > 1"})
			}
			schemas[n] = [2][]Database{{{Tables: []Table{a}}}, {{Tables: []Table{b}}}}
		}
		if got := Compare(schemas[n][0], schemas[n][1]); len(got) != 2*n || got[0].What != ChangeRenamed {
			t.Fatalf("%d changes of %d", len(got), n)
		}
	}, 5000)
}
