package dbschema

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// told is the databases with every reason, and the file each reason names.
func told(dbs []Database) string {
	var out []string
	why := func(whole bool, why string, at *Place) string {
		switch {
		case whole:
			return ""
		case at == nil:
			return "? " + why
		}
		return "? " + why + " " + at.File
	}
	for _, db := range dbs {
		var tables []string
		for _, t := range db.Tables {
			var columns []string
			for _, c := range t.Columns {
				columns = append(columns, c.Name)
			}
			tables = append(tables, t.Name+"("+strings.Join(columns, ", ")+")"+why(t.Whole, t.Why, t.WhyAt))
		}
		slices.Sort(tables)
		out = append(out, db.ID+": "+strings.Join(tables, "; ")+why(db.Whole, db.Why, db.WhyAt))
	}
	return strings.Join(out, " | ")
}

// A table is whole only when every change to it that was seen was applied in a
// known order. Of any other it says where it stands.
func TestRead_EveryChangeIsAppliedOrTold(t *testing.T) {
	const a = "CREATE TABLE a (id INT, x INT);"
	const add = "ALTER TABLE a ADD COLUMN y INT;"
	inGo := func(sql string) string { return goFileOf("const q = ~" + sql + "~") }
	const any = "DO $$ DECLARE t text; BEGIN EXECUTE 'ALTER TABLE ' || t || ' ADD y INT'; END $$;"
	for name, c := range map[string]struct {
		f    files
		want string
	}{
		// A schema and numbered changes to it: the order is clear.
		"a base and changes":            {files{"db/schema.sql": a, "db/migrations/001_y.sql": add}, "db/migrations: a(id, x, y)"},
		"in one folder":                 {files{"db/schema.sql": a, "db/001_y.sql": add}, "db: a(id, x, y)"},
		"a base in Go":                  {files{"s/s.go": inGo(a), "m/001_y.sql": add}, "m: a(id, x, y)? other_maker s/s.go"},
		"a field dropped and renamed":   {files{"db/schema.sql": a, "db/m/1_y.sql": "ALTER TABLE a DROP COLUMN x;", "db/m/2_z.sql": "ALTER TABLE a RENAME COLUMN id TO key;"}, "db/m: a(key)"},
		"a table dropped":               {files{"db/schema.sql": a + "CREATE TABLE b (id INT);", "db/m/1_y.sql": "DROP TABLE b;"}, "db/m: a(id, x)"},
		"a base that has them already":  {files{"db/schema.sql": "CREATE TABLE a (id INT, key INT, y INT);", "db/m/1.sql": add, "db/m/2.sql": "ALTER TABLE a DROP COLUMN x;", "db/m/3.sql": "ALTER TABLE a RENAME COLUMN k TO key;"}, "db/m: a(id, key, y)"},
		"a base with another type":      {files{"db/schema.sql": "CREATE TABLE a (id INT, y TEXT);", "db/m/1.sql": add}, "db/m: a(id, y)? defined_twice"},
		"a base for each of two":        {files{"p/schema.sql": a, "p/m/1.sql": add, "q/schema.sql": "CREATE TABLE a (id INT, z INT);", "q/m/1.sql": "ALTER TABLE a ADD w INT;"}, "p/m: a(id, x, y) | q/m: a(id, z, w)"},
		"a base of the same dialect":    {files{"db/my.sql": "CREATE TABLE a (id int AUTO_INCREMENT PRIMARY KEY) ENGINE=InnoDB;", "db/pg.sql": "CREATE TABLE a (id bigserial PRIMARY KEY);", "db/m/1.sql": "ALTER TABLE a ADD y jsonb; ALTER TABLE a ADD t timestamptz;"}, "db/m: a(id, y, t)"},
		"tables of the changes as well": {files{"db/schema.sql": a, "db/m/1.sql": "CREATE TABLE b (id INT);", "db/m/2.sql": add + "ALTER TABLE b ADD y INT;"}, "db/m: a(id, x, y); b(id, y)"},
		"a base that is not whole":      {files{"db/schema.sql": a + "SELECT 'x", "db/m/1.sql": add}, "db/m: a(id, x, y)? unclosed"},
		"a change of what is not there": {files{"db/schema.sql": a, "db/m/1.sql": add + "ALTER TABLE b ADD y INT;"}, "db/m: a(id, x, y)? unknown_table db/m/1.sql"},
		"nobody makes it":               {files{"db/m/1.sql": add}, "db/m: ? unknown_table db/m/1.sql"},
		"dropped if it is there":        {files{"m/1.sql": "DROP TABLE IF EXISTS a;" + a}, "m: a(id, x)"},

		// The order is not clear.
		"two folders of changes":             {files{"m/v1/001.sql": a, "m/v2/002.sql": add}, "m/v1: a(id, x)? unplaced m/v2/002.sql"},
		"a second one with its tables":       {files{"m/v1/001.sql": a, "m/v2/002.sql": "CREATE TABLE b (id INT);" + add}, "m/v1: a(id, x)? unplaced m/v2/002.sql | m/v2: b(id)"},
		"a link to the other one":            {files{"m/v1/001.sql": a, "m/v2/002.sql": "CREATE TABLE b (id INT, a_id INT REFERENCES a (id));"}, "m/v1: a(id, x) | m/v2: b(id, a_id)? unplaced m/v2/002.sql"},
		"two folders over one base":          {files{"schema.sql": a, "p/1.sql": add, "q/1.sql": "ALTER TABLE a ADD z INT;"}, ".: a(id, x)? unplaced p/1.sql"},
		"two bases":                          {files{"s/s.go": inGo(a), "t.sql": a, "m/1.sql": add}, ".: a(id, x)? unplaced m/1.sql"},
		"a field dropped elsewhere":          {files{"m/1.sql": a, "fix/a.sql": "ALTER TABLE a DROP COLUMN x;"}, "m: a(id, x)? unplaced fix/a.sql"},
		"a table dropped elsewhere":          {files{"m/1.sql": a + "CREATE TABLE c (id INT);", "fix/a.sql": "DROP TABLE b, a;"}, "m: a(id, x)? unplaced fix/a.sql; c(id)"},
		"an index of the one table":          {files{"m/1.sql": a + "CREATE INDEX i ON a (x);", "fix/a.sql": "DROP INDEX i;"}, "m: a(id, x)? unplaced fix/a.sql"},
		"every table dropped elsewhere":      {files{"m/1.sql": a + "CREATE TABLE c (id INT);", "scripts/drop_all.sql": "BEGIN; DROP TABLE IF EXISTS c; DROP TABLE a; COMMIT;"}, "m: a(id, x); c(id)"},
		"dropped and made again":             {files{"m/1.sql": a, "fix/a.sql": "DROP TABLE a; ALTER TABLE a ADD y INT;"}, "m: a(id, x)? unplaced fix/a.sql"},
		"every table of one of two":          {files{"p/m/1.sql": a, "r/m/1.sql": a + "CREATE TABLE c (id INT);", "fix/a.sql": "DROP TABLE a;"}, "p/m: a(id, x) | r/m: a(id, x)? unplaced fix/a.sql; c(id)"},
		"a schema they are all in dropped":   {files{"m/1.sql": a, "fix/a.sql": "DROP SCHEMA public CASCADE;"}, "m: a(id, x)"},
		"in a block that runs":               {files{"m/1.sql": a, "fix/a.sql": "DO $$ BEGIN ALTER TABLE a ADD y INT; EXCEPTION WHEN duplicate_column THEN NULL; END $$;"}, "m: a(id, x)? unplaced fix/a.sql"},
		"without its schema":                 {files{"m/1.sql": "CREATE TABLE app.a (id INT);", "fix/a.sql": add}, "m: app.a(id)? unplaced fix/a.sql"},
		"with a schema":                      {files{"m/1.sql": a, "fix/a.sql": "ALTER TABLE app.a ADD y INT;"}, "m: a(id, x)? unplaced fix/a.sql"},
		"a table renamed elsewhere":          {files{"m/1.sql": a, "fix/a.sql": "ALTER TABLE a RENAME TO b;"}, "m: a(id, x)? unplaced fix/a.sql"},
		"an index dropped elsewhere":         {files{"m/1.sql": a + "CREATE INDEX i ON a (x);CREATE TABLE b (id INT);", "fix/a.sql": "DROP INDEX i;"}, "m: a(id, x)? unplaced fix/a.sql; b(id)"},
		"a schema dropped before it is made": {files{"s/s.go": goFileOf("const c = ~" + a + "~\nconst d = ~DROP SCHEMA public CASCADE~")}, "s: a(id, x)"},
		"a schema dropped elsewhere":         {files{"m/1.sql": "CREATE TABLE s.a (id serial);CREATE TABLE b (id INT);", "fix/a.sql": "DROP SCHEMA s CASCADE;"}, "m: b(id); s.a(id)? unplaced fix/a.sql"},
		"dropped by Go":                      {files{"m/1.sql": a, "s/s.go": inGo("DROP TABLE a")}, "m: a(id, x)? unplaced s/s.go"},
		"a dump that changes another":        {files{"m/1.sql": a, "s/b.sql": "CREATE TABLE b (id INT);" + add}, "m: a(id, x)? unplaced s/b.sql | s: b(id)"},
		"nothing that changes it":            {files{"m/1.sql": a, "fix/a.sql": "ALTER TABLE a OWNER TO me; ALTER TABLE a ADD x INT; DROP TABLE IF EXISTS b;"}, "m: a(id, x)"},
		"a field more in Go":                 {files{"m/1.sql": a, "s/s.go": inGo("CREATE TABLE IF NOT EXISTS a (id INT, z INT)")}, "m: a(id, x)? unplaced s/s.go"},
		"in a block that may not run":        {files{"m/1.sql": a, "fix/a.sql": "DO $$ BEGIN IF true THEN ALTER TABLE a ADD y INT; END IF; END $$;"}, "m: a(id, x)? unplaced fix/a.sql"},
		"in a block, any table":              {files{"m/1.sql": a, "fix/a.sql": "DO $$ DECLARE t text; BEGIN FOR t IN SELECT x FROM y LOOP EXECUTE 'ALTER TABLE ' || t || ' ADD y INT'; END LOOP; END $$;"}, "m: a(id, x)? dynamic_ddl fix/a.sql"},
		"any table, by another folder":       {files{"m/1.sql": a, "v/1.sql": "ALTER TABLE a OWNER TO me;", "v/2.sql": "DO $$ DECLARE t text; BEGIN EXECUTE 'ALTER TABLE ' || t || ' ADD y INT'; END $$;"}, "m: a(id, x)? dynamic_ddl v/2.sql"},
		"a block about what is not there":    {files{"s/s.go": goFileOf("const c = ~" + a + "~\nconst d = ~DO $$ BEGIN IF true THEN ALTER TABLE b ADD y INT; END IF; END $$~")}, "s: a(id, x)? unknown_table s/s.go"},
		"a step for undo that only drops":    {files{"m/1_a.sql": a + "CREATE TABLE b (id INT);", "m/2_drop_undo.sql": "DROP TABLE b;"}, "m: a(id, x)? unplaced m/2_drop_undo.sql"},

		"any table, and there is none":  {files{"v/1.sql": "DO $$ DECLARE t text; BEGIN EXECUTE 'ALTER TABLE ' || t || ' ADD y INT'; END $$;"}, "v: ? dynamic_ddl v/1.sql"},
		"any table, by Go":              {files{"m/1.sql": a, "s/s.go": inGo(any)}, "m: a(id, x)? dynamic_ddl s/s.go"},
		"any table, by Go with its own": {files{"m/1.sql": a, "s/s.go": goFileOf("const c = ~CREATE TABLE c (id INT)~\nconst d = ~" + any + "~")}, "m: a(id, x)? dynamic_ddl s/s.go | s: c(id)? dynamic_ddl s/s.go"},
		"any table, beside a dump":      {files{"m/1.sql": a, "s/a.sql": a, "s/fix.sql": any}, "m: a(id, x)? dynamic_ddl s/fix.sql"},

		"a field dropped beside a dump": {files{"m/1.sql": a, "s/a.sql": a, "s/fix.sql": "ALTER TABLE a DROP COLUMN x;"}, "m: a(id, x)? unplaced s/fix.sql"},
		"a table renamed beside a dump": {files{"m/1.sql": a, "s/a.sql": a, "s/fix.sql": "ALTER TABLE a RENAME TO b;"}, "m: a(id, x)? unplaced s/fix.sql"},
		"a field dropped in one folder": {files{"s/a.sql": a, "s/fix.sql": "ALTER TABLE a DROP COLUMN x;"}, "s: a(id, x)? unplaced s/fix.sql"},
		"a table renamed in one folder": {files{"s/a.sql": a + "CREATE TABLE b (id INT);", "s/fix.sql": "RENAME TABLE a TO b;"}, "s: a(id, x)? unplaced s/fix.sql; b(id)? unplaced s/fix.sql"},

		// Of a base itself nobody knows when its own changes run.
		"a step drops what the base adds":   {files{"s/s.go": goFileOf("const c = ~" + a + "~\nconst d = ~ALTER TABLE a ADD z INT~"), "m/1.sql": "ALTER TABLE a ADD w INT; ALTER TABLE a DROP COLUMN z;"}, "m: a(id, x, w)? unplaced m/1.sql"},
		"a step renames what the base adds": {files{"s/s.go": goFileOf("const c = ~" + a + "~\nconst d = ~ALTER TABLE a ADD z INT~"), "m/1.sql": "ALTER TABLE a RENAME COLUMN z TO v;"}, "m: a(id, x, v)? unplaced m/1.sql"},
		"a step beside what the base adds":  {files{"s/s.go": goFileOf("const c = ~" + a + "~\nconst d = ~ALTER TABLE a ADD z INT~"), "m/1.sql": "ALTER TABLE a ADD w INT; ALTER TABLE a DROP COLUMN x;"}, "m: a(id, z, w)? other_maker s/s.go"},

		// A dump says more than the migrations.
		"a dump with a table more": {files{"m/1.sql": a + "CREATE TABLE b (id INT);", "schema.sql": a + "CREATE TABLE b (id INT);CREATE TABLE c (id INT);"}, "m: a(id, x); b(id)? dump_has_more schema.sql"},
		"a dump with a field more": {files{"m/1.sql": a, "schema.sql": "CREATE TABLE a (id INT, x INT, y INT);"}, "m: a(id, x)? dump_has_more schema.sql"},

		// A name that looks like the way back, and may be none.
		"undo in Go":              {files{"s/s.go": goFileOf("const c = ~" + a + "~\nfunc addUndoColumn(q func(string)) { q(~ALTER TABLE a ADD COLUMN undo INT~) }")}, "s: a(id, x, undo)? unplaced s/s.go"},
		"down in Go":              {files{"s/s.go": goFileOf("const c = ~" + a + "~\nfunc addCountDown(q func(string)) { q(~ALTER TABLE a ADD COLUMN count_down INT~) }")}, "s: a(id, x, count_down)? unplaced s/s.go"},
		"a table for undo":        {files{"s/s.go": goFileOf("const c = ~" + a + "~\nconst createUndoLog = ~CREATE TABLE undo_log (id INT)~")}, "s: a(id, x); undo_log(id)? unplaced s/s.go"},
		"dropped by undo":         {files{"s/s.go": goFileOf("const c = ~" + a + "~\nfunc dropUndoThings(q func(string)) { q(~DROP TABLE a~) }")}, "s: a(id, x)? unplaced s/s.go"},
		"beside migrations":       {files{"m/1.sql": a, "s/s.go": goFileOf("func addUndoColumn(q func(string)) { q(~ALTER TABLE a ADD COLUMN undo INT~) }")}, "m: a(id, x)? unplaced s/s.go"},
		"up and down":             {files{"s/s.go": goFileOf("func up0001(q func(string)) { q(~" + a + "~) }\nfunc down0001(q func(string)) { q(~DROP TABLE a; CREATE TABLE old (id INT)~) }")}, "s: a(id, x)"},
		"only down":               {files{"s/s.go": goFileOf("const c = ~" + a + "~\ntype m1 struct{}\nfunc (m1) Down(q func(string)) { q(~DROP TABLE a; CREATE TABLE old (id INT)~) }")}, "s: a(id, x)"},
		"and what it undoes":      {files{"s/s.go": goFileOf("func addA(q func(string)) { q(~" + a + "~) }\nfunc undoAddA(q func(string)) { q(~DROP TABLE a~) }\nfunc addARollback(q func(string)) { q(~DROP TABLE a~) }")}, "s: a(id, x)"},
		"more than it undoes":     {files{"s/s.go": goFileOf("func addCount(q func(string)) { q(~" + a + "~) }\nfunc addCountDown(q func(string)) { q(~ALTER TABLE a ADD down INT~) }")}, "s: a(id, x, down)? unplaced s/s.go"},
		"a file for undo":         {files{"m/1.sql": a, "fix/add_undo.sql": "ALTER TABLE a ADD undo INT;"}, "m: a(id, x)? unplaced fix/add_undo.sql"},
		"a file and its way back": {files{"s/a.sql": a, "s/a_undo.sql": "DROP TABLE a;", "s/rollback.sql": "DROP TABLE a;", "s/down/x.sql": "DROP TABLE a;"}, "s: a(id, x)"},
		"a step for undo":         {files{"m/1_a.sql": a, "m/2_add_undo.sql": "ALTER TABLE a ADD undo INT;"}, "m: a(id, x, undo)? unplaced m/2_add_undo.sql"},
		"the only step":           {files{"schema.sql": a, "m/2_add_undo.sql": "ALTER TABLE a ADD undo INT;"}, "m: a(id, x, undo)? unplaced m/2_add_undo.sql"},

		// The order of the steps.
		"versions with points":  {files{"m/1.9.0_a.sql": a, "m/1.10.0_b.sql": add}, "m: a(id, x, y)"},
		"dates of two lengths":  {files{"m/2024-02-01_b.sql": add, "m/2024-01-31_120000_a.sql": a}, "m: a(id, x, y)"},
		"a step in Java":        {files{"m/V1__a.sql": a, "m/V2__b.java": "class V2__b {}"}, "m: a(id, x)? unknown_statement m/V2__b.java? unknown_statement m/V2__b.java"},
		"a step in Java beside": {files{"src/main/resources/db/migration/V1__a.sql": a, "src/main/java/db/migration/V2__b.java": "class V2__b {}"}, "src/main/resources/db/migration: a(id, x)? unknown_statement src/main/java/db/migration/V2__b.java? unknown_statement src/main/java/db/migration/V2__b.java"},
		"three in one folder": {files{"x/my.sql": "CREATE TABLE a (id int AUTO_INCREMENT PRIMARY KEY) ENGINE=InnoDB;", "x/pg.sql": "CREATE TABLE b (id bigserial PRIMARY KEY);", "x/lite.sql": "CREATE TABLE c (id INTEGER PRIMARY KEY AUTOINCREMENT);"},
			"x: a(id) | x:sql: b(id) | x:sql:2: c(id)"},
	} {
		if got := told(readAll(t, c.f.input())); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}

// What the changes leave unknown is not reported as missing.
func TestRead_ChangesElsewhereMakeNoFindings(t *testing.T) {
	const query = "const q = ~SELECT y FROM a WHERE id = 1~"
	keys := "ALTER TABLE b ADD PRIMARY KEY (id); CREATE INDEX i ON b (a_id);"
	for name, f := range map[string]files{
		"a base":              {"db/schema.sql": "CREATE TABLE a (id INT PRIMARY KEY);", "db/migrations/001_y.sql": "ALTER TABLE a ADD COLUMN y INT;"},
		"a base in Go":        {"s/s.go": goFileOf("const t = ~CREATE TABLE a (id INT PRIMARY KEY)~"), "m/001_y.sql": "ALTER TABLE a ADD COLUMN y INT;"},
		"two folders":         {"m/v1/001.sql": "CREATE TABLE a (id INT PRIMARY KEY);", "m/v2/002.sql": "ALTER TABLE a ADD COLUMN y INT;"},
		"a key and an index":  {"db/schema.sql": "CREATE TABLE a (id INT PRIMARY KEY, y INT); CREATE TABLE b (id INT, a_id INT REFERENCES a (id));", "db/m/1.sql": keys},
		"the same, elsewhere": {"m/v1/1.sql": "CREATE TABLE a (id INT PRIMARY KEY, y INT); CREATE TABLE b (id INT, a_id INT REFERENCES a (id));", "m/v2/2.sql": keys},
		"undo":                {"s/s.go": goFileOf("const t = ~CREATE TABLE a (id INT PRIMARY KEY)~\nfunc addUndoColumn(q func(string)) { q(~ALTER TABLE a ADD y INT~) }")},
	} {
		f["q/q.go"] = goFileOf(query)
		if _, found := Judge(readAll(t, f.input())); len(found) > 0 {
			t.Errorf("%s: %+v", name, found)
		}
	}
}

// A schema in Go depends on the constants of every file of its package.
func TestReader_ConstantOfAnotherFile(t *testing.T) {
	for name, f := range map[string]files{
		"alone":           {},
		"with migrations": {"m/1.sql": "ALTER TABLE t ADD z INT;"},
	} {
		f["s/a.go"] = goFileOf("const cols = ~id INT PRIMARY KEY, name TEXT~")
		f["s/b.go"] = goFileOf("const t = ~CREATE TABLE t (~ + cols + ~)~")
		f["q/q.go"] = goFileOf("const q = ~SELECT email FROM t~")
		r := NewReader()
		read := func() Database {
			dbs, err := r.Read(context.Background(), f.input())
			if err != nil || len(dbs) != 1 {
				t.Fatalf("%s: %+v, %v", name, dbs, err)
			}
			if got, want := asJSON(t, shapesOf(dbs)), asJSON(t, shapesOf(readAll(t, f.input()))); got != want {
				t.Errorf("%s: a kept reader gives\n%s\na new one\n%s", name, got, want)
			}
			return dbs[0]
		}
		before := read()
		// A schema of two kinds of source is not closed, and nothing is missing in it.
		if len(before.Queries) != 1 || (len(before.Queries[0].Missing) == 1) != (name == "alone") {
			t.Fatalf("%s: %+v", name, before.Queries)
		}
		f["s/a.go"] = goFileOf("const cols = ~id INT PRIMARY KEY, name TEXT, email TEXT~")
		after := read()
		if len(after.Queries[0].Missing) != 0 || after.Version == before.Version {
			t.Errorf("%s: missing %+v; the version was %s and is %s", name, after.Queries[0].Missing, before.Version, after.Version)
		}
	}
}

// What the other files of the package say of a schema in Go reaches the
// migrations that go on from it.
func TestReader_BaseInGoChangesWithItsPackage(t *testing.T) {
	const a = "CREATE TABLE a (id INT, x INT)"
	down := goFileOf("const c = ~" + a + "~\nfunc downCount(q func(string)) { q(~ALTER TABLE a ADD z INT~) }")
	up := goFileOf("func upCount() {}\nfunc x(q func(string)) { q(~SELECT 1 FROM a~) }")
	f := files{"m/001.sql": "ALTER TABLE a ADD y INT;", "s/s.go": goFileOf("const c = ~" + a + "~"), "s/b.go": "package store\n"}
	r := NewReader()
	for i, step := range []struct {
		change files
		want   string
	}{
		{nil, "m: a(id, x, y)? other_maker s/s.go"},
		{files{"s/b.go": "package store\n\nfunc {"}, "m: a(id, x, y)? unreadable"},
		{files{"s/b.go": "package store\n"}, "m: a(id, x, y)? other_maker s/s.go"},
		{files{"s/s.go": down, "s/b.go": strings.Replace(up, "{}", "{ q(`DROP TABLE t`) }", 1)}, "m: a(id, x, y)? other_maker s/s.go"},
		{files{"s/b.go": strings.Replace(strings.Replace(up, "{}", "{ q(`DROP TABLE t`) }", 1), "upCount", "other", 1)}, "m: a(id, x, z, y)? unplaced s/s.go"},
		{files{"s/b.go": strings.Replace(up, "{}", "{ q(`DROP TABLE t`) }", 1)}, "m: a(id, x, y)? other_maker s/s.go"},
	} {
		for path, src := range step.change {
			f[path] = src
		}
		dbs, err := r.Read(context.Background(), f.input())
		if err != nil {
			t.Fatal(err)
		}
		if got := told(dbs); got != step.want {
			t.Errorf("step %d:\n got %s\nwant %s", i, got, step.want)
		}
		if fresh := told(readAll(t, f.input())); fresh != step.want {
			t.Errorf("step %d, a new reader:\n got %s\nwant %s", i, fresh, step.want)
		}
	}
}

// A dump beside migrations is compared with them on every pass: the work grows
// as the tables do.
func TestReader_WorkGrowsWithTheTables(t *testing.T) {
	work := func(tables int) int {
		var b strings.Builder
		for i := range tables {
			fmt.Fprintf(&b, "CREATE TABLE t%d (id INT);\n", i)
		}
		f := files{"m/1.sql": b.String(), "schema.sql": b.String()}
		r := NewReader()
		if _, err := r.Read(context.Background(), f.input()); err != nil {
			t.Fatal(err)
		}
		before := r.looked
		dbs, err := r.Read(context.Background(), f.input())
		if err != nil || len(dbs) != 1 || !dbs[0].Whole || len(dbs[0].Tables) != tables {
			t.Fatalf("%d databases, %v", len(dbs), err)
		}
		return r.looked - before
	}
	small, large := work(1000), work(8000)
	if small == 0 || large > 9*small || large > 10*8000 {
		t.Errorf("1,000 tables take %d names, 8,000 take %d", small, large)
	}
}

// Queries are only read against the databases that have a table they name.
func TestReader_QueriesAskOnlyWhoHasTheTable(t *testing.T) {
	const folders, each = 60, 5
	f := files{}
	for i := range folders {
		f[fmt.Sprintf("p%d/m/1.sql", i)] = fmt.Sprintf("CREATE TABLE t%d (id INT);", i)
		body := ""
		for n := range each {
			body += fmt.Sprintf("const q%d = ~SELECT id FROM t%d WHERE id = %d~\n", n, i, n)
		}
		f[fmt.Sprintf("p%d/q.go", i)] = goFileOf(body)
	}
	r := NewReader()
	dbs, err := r.Read(context.Background(), f.input())
	if err != nil || len(dbs) != folders || len(dbs[0].Queries) != each {
		t.Fatalf("%d databases, %v", len(dbs), err)
	}
	if r.asked != folders*each {
		t.Errorf("%d readings of %d queries", r.asked, folders*each)
	}
}

// stops is a context that is over after so many looks at it.
type stops struct {
	context.Context
	left, after int
}

func (s *stops) Err() error {
	if s.left--; s.left < 0 {
		s.after++
		return context.Canceled
	}
	return nil
}

func TestReader_CancelInsideTheSchemas(t *testing.T) {
	var b strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&b, "CREATE TABLE t%d (id INT);\n", i)
	}
	f := files{"m/1.sql": b.String(), "schema.sql": b.String(), "s/s.go": goFileOf("const q = ~" + b.String() + "~")}
	r := NewReader()
	want := asJSON(t, shapesOf(readAll(t, f.input())))
	if _, err := r.Read(context.Background(), f.input()); err != nil {
		t.Fatal(err)
	}
	looks := &stops{Context: context.Background(), left: 1 << 30}
	if _, err := r.Read(looks, f.input()); err != nil {
		t.Fatal(err)
	}
	total := 1<<30 - looks.left
	if total < 3*5000/1000 {
		t.Fatalf("the context is looked at %d times", total)
	}
	for left := range total {
		ctx := &stops{Context: context.Background(), left: left}
		dbs, err := r.Read(ctx, f.input())
		if err != context.Canceled || dbs != nil {
			t.Fatalf("stopped after %d of %d looks: %d databases, %v", left, total, len(dbs), err)
		}
		if ctx.after > 3 {
			t.Errorf("stopped after %d looks, it looked %d times more", left, ctx.after)
		}
	}
	dbs, err := r.Read(context.Background(), f.input())
	if err != nil || asJSON(t, shapesOf(dbs)) != want {
		t.Errorf("what is read after it is not the same: %v", err)
	}
}
