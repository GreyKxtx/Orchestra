package dbschema

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// keysOf is the tables of which it is told that they have no key.
func keysOf(dbs []Database) string {
	var out []string
	_, found := Judge(dbs)
	for _, f := range found {
		if f.Kind == KindNoKey {
			out = append(out, f.DB+" "+f.Table)
		}
	}
	return strings.Join(out, ", ")
}

const (
	keyed   = "CREATE TABLE a (id INT PRIMARY KEY, x INT);"
	keyless = "CREATE TABLE a (id INT, y INT);"
	linked  = "CREATE TABLE b (id INT PRIMARY KEY, a_id INT REFERENCES a (id));"
)

// Two services may have a table of one name, and neither says anything of the
// other's.
func TestRead_TwoServicesAreTwoDatabases(t *testing.T) {
	const both = "x/m: a(id, x) | y/m: a(id, y)"
	for name, c := range map[string]struct {
		f          files
		want, keys string
	}{
		"a table of one name":       {files{"x/m/1.sql": keyed, "y/m/1.sql": keyless}, both, "y/m a"},
		"in the other order":        {files{"x/m/1.sql": keyless, "y/m/1.sql": keyed}, "x/m: a(id, y) | y/m: a(id, x)", "x/m a"},
		"two modules":               {files{"x/go.mod": "module x\n", "x/m/1.sql": keyed, "y/go.mod": "module y\n", "y/m/1.sql": keyless}, both, "y/m a"},
		"beside each other":         {files{"migrations/x/1.sql": keyed, "migrations/y/1.sql": keyless}, "migrations/x: a(id, x) | migrations/y: a(id, y)", "migrations/y a"},
		"each with its dump":        {files{"x/m/1.sql": keyed, "x/schema.sql": keyed, "y/m/1.sql": keyless, "y/schema.sql": keyless}, both, "y/m a"},
		"a link of each":            {files{"x/m/1.sql": keyed + linked + "CREATE INDEX i ON b (a_id);", "y/m/1.sql": keyed + linked}, "x/m: a(id, x); b(id, a_id) | y/m: a(id, x); b(id, a_id)", ""},
		"steps of Flyway":           {files{"db/x/V1__a.sql": keyed, "db/x/V2__b.sql": "ALTER TABLE a ADD z INT;", "db/y/V1__a.sql": keyless}, "db/x: a(id, x, z) | db/y: a(id, y)", "db/y a"},
		"an index of one name":      {files{"x/m/1.sql": keyed + "CREATE INDEX i ON a (x);", "y/m/1.sql": keyless + "DROP INDEX IF EXISTS i;"}, both, "y/m a"},
		"dropped before it is made": {files{"x/m/1.sql": keyed, "y/m/1.sql": "DROP TABLE IF EXISTS a;" + keyless}, both, "y/m a"},
		"one of them in two folders": {files{"x/m/1.sql": keyed, "x/more/1.sql": "ALTER TABLE a ADD z INT;", "y/m/1.sql": keyless},
			"x/m: a(id, x)? unplaced x/more/1.sql | y/m: a(id, y)", "y/m a"},
		"a dump, and not known of which": {files{"x/m/1.sql": keyed, "y/m/1.sql": keyless, "schema.sql": keyed}, "x/m: a(id, x) | y/m: a(id, y)? unplaced schema.sql", ""},
		"of two servers": {files{"x/m/1.sql": "CREATE TABLE a (id bigserial PRIMARY KEY, x jsonb);", "y/m/1.sql": "CREATE TABLE b (id int AUTO_INCREMENT PRIMARY KEY) ENGINE=InnoDB; ALTER TABLE a ADD z INT;"},
			"x/m: a(id, x) | y/m: b(id)? unknown_table y/m/1.sql", ""},
	} {
		dbs := readAll(t, c.f.input())
		if got := told(dbs); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
		if got := keysOf(dbs); got != c.keys {
			t.Errorf("%s: without a key %q, want %q", name, got, c.keys)
		}
	}
}

// With a sign that they are one, what one history says of a table counts for
// the other, and what may be a mistake is not told.
func TestRead_OneDatabaseInTwoFolders(t *testing.T) {
	const more = "CREATE TABLE IF NOT EXISTS a (id INT PRIMARY KEY, x INT);"
	const q = "CREATE TABLE q (id INT PRIMARY KEY);"
	for name, c := range map[string]struct {
		f    files
		want string
	}{
		"a table of the other is changed": {files{"m/v1/1.sql": keyless + q, "m/v2/1.sql": more + "ALTER TABLE q ADD z INT;"},
			"m/v1: a(id, y)? unplaced m/v2/1.sql; q(id)? unplaced m/v2/1.sql | m/v2: a(id, x)"},
		"far from each other": {files{"x/m/1.sql": keyless + q, "y/n/1.sql": more + "ALTER TABLE q ADD z INT;"},
			"x/m: a(id, y)? unplaced y/n/1.sql; q(id)? unplaced y/n/1.sql | y/n: a(id, x)"},
		"a table of the other is dropped": {files{"m/v1/1.sql": keyless + q, "m/v2/1.sql": more + "DROP TABLE IF EXISTS q;"},
			"m/v1: a(id, y)? unplaced m/v2/1.sql; q(id)? unplaced m/v2/1.sql | m/v2: a(id, x)"},
		"an index of the other is dropped": {files{"m/v1/1.sql": keyless + q + "CREATE INDEX i ON q (id);", "m/v2/1.sql": more + "DROP INDEX i;"},
			"m/v1: a(id, y)? unplaced m/v2/1.sql; q(id)? unplaced m/v2/1.sql | m/v2: a(id, x)"},
		"a link to a table of the other": {files{"m/v1/1.sql": keyless + q, "m/v2/1.sql": more + "CREATE TABLE r (id INT PRIMARY KEY, q_id INT REFERENCES q (id));"},
			"m/v1: a(id, y)? unplaced m/v2/1.sql; q(id) | m/v2: a(id, x); r(id, q_id)? unplaced m/v2/1.sql"},
		"something becomes a table of the other": {files{"m/v1/1.sql": keyless + q, "m/v2/1.sql": more + "ALTER TABLE p RENAME TO q;"},
			"m/v1: a(id, y)? unplaced m/v2/1.sql; q(id)? unplaced m/v2/1.sql | m/v2: a(id, x)? unknown_table m/v2/1.sql"},
		"by a third": {files{"m/v1/1.sql": keyless + q, "m/v2/1.sql": "CREATE TABLE r (id INT PRIMARY KEY); ALTER TABLE q ADD z INT;", "m/v3/1.sql": more + "ALTER TABLE r ADD z INT;"},
			"m/v1: a(id, y)? unplaced m/v3/1.sql; q(id)? unplaced m/v2/1.sql | m/v2: r(id)? unplaced m/v3/1.sql | m/v3: a(id, x)"},
		"folders of Flyway": {files{"db/2023/V1__a.sql": keyless, "db/2024/V2__a.sql": more}, "db/2023: a(id, y)? unplaced db/2024/V2__a.sql | db/2024: a(id, x)"},
		// It is one of them, and not known which.
		"one of two": {files{"m/v1/1.sql": keyless, "m/v2/1.sql": keyed, "m/v3/1.sql": "ALTER TABLE a ADD PRIMARY KEY (id); ALTER TABLE a ADD z INT;"},
			"m/v1: a(id, y)? unplaced m/v3/1.sql | m/v2: a(id, x)? unplaced m/v3/1.sql"},
		"the one of two that has more of it": {files{"m/v1/1.sql": keyless, "m/v2/1.sql": keyed + q, "m/v3/1.sql": "ALTER TABLE a ADD z INT; ALTER TABLE q ADD z INT;"},
			"m/v1: a(id, y) | m/v2: a(id, x)? unplaced m/v3/1.sql; q(id)? unplaced m/v3/1.sql"},
	} {
		dbs := readAll(t, c.f.input())
		if got := told(dbs); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
		if got := keysOf(dbs); got != "" && name != "the one of two that has more of it" {
			t.Errorf("%s: without a key %q", name, got)
		}
	}
}

func TestRead_ManyServices(t *testing.T) {
	for name, step := range map[string]string{"numbered": "1.sql", "Flyway": "V%d__a.sql"} {
		growsEvenly(t, name, func(n int) {
			f := files{}
			for i := range n {
				file := step
				if name == "Flyway" {
					file = fmt.Sprintf(step, i+1)
				}
				f[fmt.Sprintf("s/x%d/%s", i, file)] = "CREATE TABLE a (id INT, x INT); CREATE TABLE b (id INT PRIMARY KEY);"
			}
			readAll(t, f.input())
		}, 200)
	}
}

// Whichever comes first, both services can be edited.
func TestPropose_EachOfTwoServices(t *testing.T) {
	f := files{"x/m/1_a.sql": "PRAGMA x;\n" + keyed, "x/schema.sql": keyed, "y/m/1_a.sql": "PRAGMA x;\n" + keyless, "y/schema.sql": keyless}
	r := NewReader()
	dbs, err := r.Read(context.Background(), f.input())
	if err != nil || len(dbs) != 2 {
		t.Fatalf("%s, %v", told(dbs), err)
	}
	for _, db := range dbs {
		p, err := r.Propose(context.Background(), f.input(), db.ID, db.Version, []Edit{{Kind: EditAddColumn, Table: "a", Column: "z", Type: "integer"}}, editTime)
		if err != nil {
			t.Errorf("%s: %v", db.ID, err)
		} else if !slices.ContainsFunc(p.Files, func(c FileChange) bool { return strings.HasPrefix(c.Path, db.ID+"/2_") }) {
			t.Errorf("%s: %s", db.ID, pathsOf(p))
		}
	}
}
