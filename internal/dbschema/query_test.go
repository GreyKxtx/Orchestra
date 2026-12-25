package dbschema

import (
	"database/sql"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"
)

// querySchema is what the queries of these tests are about. notes is read
// whole only in the tests that need no doubt about it.
const querySchema = `
CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT NOT NULL UNIQUE, name TEXT, age INT, "key" TEXT);
CREATE TABLE posts (id INTEGER PRIMARY KEY, user_id INT REFERENCES users(id), title TEXT, body TEXT, likes INT);
CREATE TABLE tags (post_id INT, tag TEXT, PRIMARY KEY (post_id, tag));
CREATE VIRTUAL TABLE docs USING fts5(content);`

const withoutRowid = `
CREATE TABLE pairs (a INT, b INT, PRIMARY KEY (a, b)) WITHOUT ROWID;`

func queryTables(t testing.TB) []Table {
	return readDDL(t, "schema.sql", querySchema, SQLite).tables
}

// asked is what readQuery says of a text. The places are checked on the way:
// each is the name itself.
func asked(t testing.TB, sql, dialect string, tables []Table) (uses, missing, hand []string) {
	t.Helper()
	toks, _ := lexFor(dialect, sql)
	u, m, h := readQuery(toks, tables, dialect)
	name := func(table, column string, at Place) string {
		if at.Start < 0 || at.End > len(sql) || at.Start >= at.End {
			t.Fatalf("%s: %s.%s is at %+v", sql, table, column, at)
		}
		text := sql[at.Start:at.End]
		want := column
		if column == "" {
			_, want = cutSchema(table)
		}
		if column == "*" {
			if text != "*" && !sameName(dialect, text, want) && dialect != Postgres {
				want = table
			} else {
				want = text
			}
		}
		if !strings.EqualFold(unquote(text), unquote(want)) {
			t.Errorf("%s: %s.%s points at %q", sql, table, column, text)
		}
		if column == "" {
			return table
		}
		return table + "." + column
	}
	for _, x := range u {
		uses = append(uses, x.How+" "+name(x.Table, x.Column, x.At))
	}
	for _, x := range m {
		missing = append(missing, name(x.Table, x.Column, x.At))
	}
	for _, x := range h {
		if x.Reason == HandUnjudged {
			name("", sql[x.At.Start:x.At.End], x.At)
			hand = append(hand, x.Reason)
			continue
		}
		hand = append(hand, x.Reason+" "+name(x.Table, x.Column, x.At))
	}
	return uses, missing, hand
}

func TestQuery_Uses(t *testing.T) {
	for _, c := range []struct{ name, dialect, sql, uses, hand string }{
		{"one table", SQLite, "SELECT email, u.name FROM users u WHERE age > ? ORDER BY id DESC LIMIT 5",
			"read users.email, read users.name, read users, filter users.age, read users.id", ""},
		{"a join", SQLite, "SELECT u.email, p.title FROM users AS u LEFT JOIN posts p ON p.user_id = u.id AND likes > 1 WHERE u.age > 5",
			"read users.email, read posts.title, read users, read posts, join posts.user_id, join users.id, join posts.likes, filter users.age", ""},
		{"the names of the tables", SQLite, "select main.users.email from main.users, Posts where Users.ID = POSTS.user_id",
			"read users.email, read users, read posts, lookup users.id, lookup posts.user_id", ""},
		{"UPDATE", SQLite, "UPDATE users SET name = lower(email), age = age + 1 WHERE id = ? RETURNING key",
			"write users, write users.name, read users.email, write users.age, read users.age, lookup users.id, read users.key", ""},
		{"UPDATE OR", SQLite, "UPDATE OR IGNORE users SET (name, age) = (SELECT title, likes FROM posts) WHERE email = 'x'",
			"write users, write users.name, write users.age, read posts.title, read posts.likes, read posts, lookup users.email", ""},
		{"UPDATE FROM", Postgres, "UPDATE posts p SET title = u.name FROM users u WHERE u.id = p.user_id",
			"write posts, write posts.title, read users.name, read users, lookup users.id, lookup posts.user_id", ""},
		{"an upsert", SQLite, "INSERT INTO users (id, email) VALUES (?, ?) ON CONFLICT(email) DO UPDATE SET email = excluded.email, name = users.name WHERE age > 1 RETURNING *",
			"write users, write users.id, write users.email, filter users.email, write users.email, read users.email, write users.name, read users.name, filter users.age, read users.*", ""},
		{"INSERT of a query", SQLite, "INSERT OR IGNORE INTO tags SELECT id, title FROM posts WHERE likes > 0",
			"write tags, write tags.*, read posts.id, read posts.title, read posts, filter posts.likes", ""},
		{"a row of MySQL", MySQL, "INSERT INTO users (id, age) VALUES (1, 2) ON DUPLICATE KEY UPDATE age = VALUES(age) + 1, `name` = 'x'",
			"write users, write users.id, write users.age, write users.age, read users.age, write users.name", ""},
		{"INSERT SET", MySQL, "INSERT INTO users SET email = 'x', age = 3", "write users, write users.email, write users.age", ""},
		{"UPDATE of two", MySQL, "UPDATE users u JOIN posts p ON p.user_id = u.id SET u.age = 1, title = 'x'",
			"write users, read posts, join posts.user_id, join users.id, write users.age, write posts.title", ""},
		{"DELETE", SQLite, "DELETE FROM posts WHERE user_id = ? RETURNING title", "write posts, lookup posts.user_id, read posts.title", ""},
		{"DELETE USING", Postgres, "DELETE FROM posts p USING users u WHERE u.id = p.user_id AND age IS DISTINCT FROM likes",
			"write posts, read users, lookup users.id, lookup posts.user_id, filter users.age, filter posts.likes", ""},
		{"DELETE of MySQL", MySQL, "DELETE p FROM posts p JOIN users u ON u.id = p.user_id WHERE u.age = 1",
			"write posts, read users, join users.id, join posts.user_id, lookup users.age", ""},
		{"USING", SQLite, "SELECT title FROM posts JOIN users USING (id)", "read posts.title, read posts, read users, join posts.id, join users.id", ""},
		{"NATURAL", SQLite, "SELECT title FROM posts NATURAL LEFT JOIN users", "read posts.title, read posts, read users, join users.*", ""},
		{"stars", SQLite, "SELECT *, count(*), 2 * age, u.* FROM users u", "read users.*, read users.age, read users.*, read users", ""},
		{"a query inside", SQLite, "SELECT email FROM users WHERE EXISTS (SELECT 1 FROM posts WHERE user_id = users.id AND likes > age)",
			"read users.email, read users, read posts, lookup posts.user_id, lookup users.id, filter posts.likes, filter users.age", ""},
		{"brackets around tables", SQLite, "SELECT title, email FROM (posts JOIN users ON user_id = age)",
			"read posts.title, read users.email, read posts, read users, join posts.user_id, join users.age", ""},
		{"groups", SQLite, "SELECT age, count(DISTINCT email) FROM users GROUP BY age HAVING max(key) > 1",
			"read users.age, read users.email, read users, read users.age, read users.key", ""},
		{"UNION", SQLite, "SELECT email FROM users UNION ALL SELECT title FROM posts ORDER BY email", "read users.email, read users, read posts.title, read posts", "ambiguous users.email"},
		{"a window", Postgres, "SELECT sum(likes) OVER (PARTITION BY user_id ORDER BY title ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) s, rank() OVER w FROM posts WINDOW w AS (ORDER BY body)",
			"read posts.likes, read posts.user_id, read posts.title, read posts, read posts.body", ""},
		{"PostgreSQL", Postgres, "SELECT DISTINCT ON (age) name, CAST(age AS text), id::numeric(10,2)::text x, email COLLATE \"de_DE\", extract(year FROM body), body AT TIME ZONE 'UTC' FROM users JOIN posts ON true WHERE title = $1 FOR UPDATE OF users",
			"read users.age, read users.name, read users.age, read users.email, read posts.body, read posts.body, read users, read posts, lookup posts.title", "ambiguous users.id, ambiguous posts.id"},
		{"names in quotes", SQLite, "SELECT \"email\", [name], `age` FROM \"users\" WHERE \"users\".\"key\" = 1", "read users.email, read users.name, read users.age, read users, lookup users.key", ""},
		{"several have it", SQLite, "SELECT id FROM users, posts", "read users, read posts", "ambiguous users.id, ambiguous posts.id"},
		{"another has it too", SQLite, "SELECT id, name FROM users WHERE age IN (SELECT user_id FROM posts)",
			"read users.id, read users.name, read users, lookup users.age, read posts.user_id, read posts", ""},
		{"only a query inside has it", SQLite, "SELECT likes FROM users WHERE id IN (SELECT user_id FROM posts)",
			"read users, lookup users.id, read posts.user_id, read posts", "ambiguous posts.likes"},
		{"WITH", SQLite, "WITH x AS (SELECT email FROM users WHERE age > 1) SELECT email FROM x", "read users.email, read users, filter users.age", "ambiguous users.email"},
		{"the same name for the result", SQLite, "SELECT lower(email) AS email FROM users ORDER BY email", "read users.email, read users", "ambiguous users.email"},
		{"text of MySQL", MySQL, `SELECT id FROM users WHERE name = "email"`, "read users.id, read users, lookup users.name", "ambiguous users.email"},
		{"a part unknown", SQLite, "SELECT email FROM users WHERE " + hole + " AND age = 1", "read users.email, read users, lookup users.age", "not_judged"},
		{"a table unknown", SQLite, "SELECT u.email, title FROM users u JOIN t_" + hole + " x ON x.a = u.id JOIN posts ON 1", "read users.email, read posts.title, read users, join users.id, read posts", "not_judged"},
		{"MERGE", Postgres, "MERGE INTO users USING posts ON true WHEN MATCHED THEN DELETE", "", "mention users, mention posts, not_judged"},
		{"an open bracket", SQLite, "SELECT email FROM users WHERE id IN (", "", "mention users, not_judged"},
		{"several statements", SQLite, "SELECT email FROM users; SELECT title FROM posts", "read users.email, read users, read posts.title, read posts", ""},
		{"EXPLAIN", SQLite, "EXPLAIN QUERY PLAN SELECT email FROM users", "read users.email, read users", ""},
		{"no query", SQLite, "CREATE TABLE users (email text)", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			uses, missing, hand := asked(t, c.sql, c.dialect, queryTables(t))
			if got := strings.Join(uses, ", "); got != c.uses {
				t.Errorf("%s\nuses %s\nwant %s", c.sql, got, c.uses)
			}
			if got := strings.Join(hand, ", "); got != c.hand {
				t.Errorf("%s\nhand %s\nwant %s", c.sql, got, c.hand)
			}
			if len(missing) > 0 {
				t.Errorf("%s: missing %q", c.sql, missing)
			}
		})
	}
}

// A name belongs to the nearest scope whose tables have it.
func TestQuery_TheNearestScopeDecides(t *testing.T) {
	tables := queryTables(t)
	for i := range tables {
		if tables[i].Name == "tags" {
			tables[i].Whole = false
		}
	}
	const both = "ambiguous users.id, ambiguous posts.id"
	for _, c := range []struct{ name, dialect, sql, id, hand string }{
		{"inside and outside", "", "SELECT id FROM users WHERE id IN (SELECT id FROM posts)", "users users posts", ""},
		{"correlated", "", "SELECT 1 FROM users WHERE EXISTS (SELECT 1 FROM posts WHERE user_id = email AND id = 1)", "posts", ""},
		{"from two scopes out", "", "SELECT 1 FROM users WHERE EXISTS (SELECT 1 WHERE EXISTS (SELECT 1 WHERE id = 1))", "users", ""},
		{"two in one scope", "", "SELECT 1 FROM users, posts WHERE id = 1", "", both},
		{"two in the scope outside", "", "SELECT 1 FROM users, posts WHERE EXISTS (SELECT 1 WHERE id = 1)", "", both},
		{"two outside, one inside", "", "SELECT 1 FROM users, posts WHERE EXISTS (SELECT 1 FROM users WHERE id = 1)", "users", ""},
		{"an unknown table inside", "", "SELECT 1 FROM users WHERE EXISTS (SELECT 1 FROM accounts WHERE id = 1)", "", "ambiguous users.id"},
		{"a table inside that is not whole", "", "SELECT 1 FROM users WHERE EXISTS (SELECT 1 FROM tags WHERE id = 1)", "", "ambiguous users.id"},
		{"an unknown table outside", "", "SELECT 1 FROM accounts WHERE EXISTS (SELECT 1 FROM users WHERE id = 1)", "users", ""},
		{"a query in FROM inside", "", "SELECT 1 FROM users WHERE EXISTS (SELECT 1 FROM (SELECT 1) x WHERE id = 1)", "", "ambiguous users.id"},
		{"WITH", "", "WITH x AS (SELECT id FROM users) SELECT id FROM x", "users", "ambiguous users.id"},
		{"WITH inside", "", "WITH x AS (SELECT 1) SELECT id FROM users WHERE EXISTS (SELECT 1 FROM x WHERE id = 1)", "users", "ambiguous users.id"},
		{"WITH sees what is around it", "", "SELECT 1 FROM users WHERE EXISTS (WITH x AS (SELECT id) SELECT 1 FROM x)", "users", ""},
		{"UNION", "", "SELECT id FROM users UNION SELECT id FROM posts", "users posts", ""},
		{"an arm of UNION inside", "", "SELECT 1 FROM users WHERE 1 IN (SELECT id FROM posts UNION SELECT id)", "posts users", ""},
		{"the other arm has it", "", "SELECT 1 FROM tags UNION SELECT likes FROM posts UNION SELECT likes FROM users", "", "ambiguous posts.likes"},
		{"siblings in FROM", "", "SELECT 1 FROM users, (SELECT id FROM posts) x, (SELECT id) y", "posts", both},
		{"siblings in FROM see what is outside", "", "SELECT 1 FROM users WHERE EXISTS (SELECT 1 FROM posts, (SELECT id) y)", "users", ""},
		{"LATERAL", Postgres, "SELECT 1 FROM users, LATERAL (SELECT id) y", "users", ""},
		{"LATERAL sees only what stands before it", Postgres, "SELECT 1 FROM tags, LATERAL (SELECT 1) z, users, LATERAL (SELECT id) y, posts", "users", "not_judged"},
		{"LATERAL before the table", Postgres, "SELECT 1 FROM LATERAL (SELECT id) y, users", "", "ambiguous users.id"},
		{"LATERAL past an unknown table", Postgres, "SELECT 1 FROM users WHERE EXISTS (SELECT 1 FROM accounts, LATERAL (SELECT id) y)", "", "ambiguous users.id"},
		{"LATERAL in a join", Postgres, "SELECT 1 FROM posts JOIN LATERAL (SELECT 1 FROM users WHERE id = 1) y ON true", "users", ""},
		{"the arguments of a function", Postgres, "SELECT 1 FROM users, f(id) y, posts", "users", ""},
		{"a result named inside", SQLite, "SELECT 1 FROM users WHERE EXISTS (SELECT 1 AS id WHERE id = 1)", "", "ambiguous users.id"},
		{"what every row has", SQLite, "SELECT 1 FROM users WHERE EXISTS (SELECT 1 FROM posts WHERE rowid = 1)", "", "not_judged"},
		{"a name for a result and nothing else", "", "SELECT 1 AS likes FROM users WHERE id IN (SELECT user_id FROM posts) ORDER BY likes", "users", ""},
		{"INSERT of a query", MySQL, "INSERT INTO users (age) SELECT user_id FROM posts ON DUPLICATE KEY UPDATE id = VALUES(id) + id", "users users", both},
		{"what comes back", SQLite, "UPDATE users SET age = likes FROM posts RETURNING id", "users", ""},
		{"what comes back in PostgreSQL", Postgres, "UPDATE users SET age = likes FROM posts RETURNING id", "", both},
	} {
		uses, missing, hand := asked(t, c.sql, c.dialect, tables)
		var id []string
		for _, u := range uses {
			if _, name, _ := strings.Cut(u, " "); strings.HasSuffix(name, ".id") {
				id = append(id, strings.TrimSuffix(name, ".id"))
			}
		}
		if got := strings.Join(id, " "); got != c.id || strings.Join(hand, ", ") != c.hand || len(missing) > 0 {
			t.Errorf("%s: %s\nid is of %q, want %q; by hand %q, want %q; missing %q", c.name, c.sql, got, c.id, hand, c.hand, missing)
		}
	}
}

// SQLite itself says whose a name is: when a field is renamed, it writes the
// new name into the views, and only where the field is meant.
func TestQuery_BindsAsSQLiteDoes(t *testing.T) {
	for _, q := range []string{
		"SELECT id FROM users WHERE id IN (SELECT user_id FROM posts)",
		"SELECT id FROM users WHERE id IN (SELECT id FROM posts WHERE user_id = age)",
		"SELECT id FROM posts WHERE EXISTS (SELECT 1 FROM users WHERE id = user_id)",
		"SELECT title FROM posts WHERE EXISTS (SELECT 1 FROM tags WHERE post_id = id)",
		"SELECT (SELECT id FROM posts LIMIT 1), id FROM users",
		"SELECT id FROM users UNION SELECT id FROM posts",
		"SELECT name FROM users WHERE 1 IN (SELECT id FROM posts UNION SELECT id)",
		"SELECT x.n FROM users u JOIN (SELECT id AS n FROM posts) x ON x.n = u.id",
		"SELECT name FROM users WHERE EXISTS (SELECT 1 FROM posts, (SELECT id) y)",
	} {
		for _, table := range []string{"users", "posts"} {
			db := openSQLite(t, querySchema, "CREATE VIEW v AS "+q, "ALTER TABLE "+table+" RENAME COLUMN id TO renamed")
			got := strings.ReplaceAll(rows(t, db, "SELECT sql FROM sqlite_master WHERE name = 'v'")[0][0].(string), "\"", "")
			toks, _ := lexFor(SQLite, q)
			uses, _, hand := readQuery(toks, queryTables(t), SQLite)
			hand = slices.DeleteFunc(hand, func(h Hand) bool { return h.Reason == HandUnjudged })
			want := q
			for _, u := range slices.Backward(slices.SortedFunc(slices.Values(uses), func(a, b Use) int { return a.At.Start - b.At.Start })) {
				if u.Table == table && u.Column == "id" {
					want = want[:u.At.Start] + "renamed" + want[u.At.End:]
				}
			}
			if want = "CREATE VIEW v AS " + want; got != want || len(hand) > 0 {
				t.Errorf("%s.id is renamed\nSQLite: %s\nread:   %s\nby hand %+v", table, got, want, hand)
			}
		}
	}
}

func TestQuery_MissingColumn(t *testing.T) {
	for _, c := range []struct{ dialect, sql, missing string }{
		{SQLite, "SELECT u.emial FROM users u", "users.emial"},
		{SQLite, "SELECT emial FROM users", "users.emial"},
		{SQLite, "SELECT u.likes FROM users u JOIN posts p ON p.user_id = u.id", "users.likes"},
		{SQLite, "SELECT emial FROM users JOIN posts", ".emial"},
		{SQLite, "INSERT INTO users (id, emial) VALUES (1, 2)", "users.emial"},
		{SQLite, "UPDATE users SET emial = 1, nmae = 2 WHERE agee = 3", "users.emial, users.nmae, users.agee"},
		{SQLite, "INSERT INTO users (id) VALUES (1) ON CONFLICT (emial) DO UPDATE SET nmae = 1", "users.emial, users.nmae"},
		{SQLite, "INSERT INTO users (id) SELECT idd FROM posts", ".idd"},
		{SQLite, "SELECT id FROM users WHERE EXISTS (SELECT 1 FROM posts WHERE usr = 1)", ".usr"},
		{SQLite, "SELECT count(*) FROM users WHERE lower([emial]) = `nmae`", "users.emial, users.nmae"},
		{SQLite, "SELECT x.nope FROM users u", "users.nope"},
		{SQLite, "SELECT email FROM users ORDER BY emial", "users.emial"},
		{SQLite, "DELETE FROM users WHERE emial = 1 RETURNING nmae", "users.emial, users.nmae"},
		// The row that could not be inserted has the fields of the table, and so
		// has the table that is written to, whatever is read beside it.
		{SQLite, "INSERT INTO users (id) VALUES (1) ON CONFLICT (id) DO UPDATE SET age = excluded.nope", "users.nope"},
		{SQLite, "INSERT INTO users (id) VALUES (1) ON CONFLICT (id) DO UPDATE SET age = (SELECT max(likes) FROM posts WHERE id = excluded.likes)", "users.likes"},
		{SQLite, "WITH x AS (SELECT 1 AS n) INSERT INTO users (nope) SELECT n FROM x", "users.nope"},
		{SQLite, "UPDATE users SET nope = 1 FROM (SELECT 1) x", "users.nope"},
		// With the table before it, a name is no word of the language and no text.
		{SQLite, "SELECT u.date, u.value, u.\"z\" FROM users u", "users.date, users.value, users.z"},
		{SQLite, "SELECT emial AS emial FROM users", "users.emial"},
		{MySQL, "SELECT age AS n FROM users JOIN posts ON n = 1", ".n"},
		// PostgreSQL knows no names of results in HAVING.
		{Postgres, "SELECT count(*) FROM users HAVING count > 1", "users.count"},
		{Postgres, `SELECT "Email" FROM users`, `users."Email"`},
		{MySQL, "UPDATE users u SET u.emial = 1", "users.emial"},
	} {
		if _, missing, _ := asked(t, c.sql, c.dialect, queryTables(t)); strings.Join(missing, ", ") != c.missing {
			t.Errorf("%s: missing %q, want %s", c.sql, missing, c.missing)
		}
	}
}

func TestQuery_SilentWhereItCannotKnow(t *testing.T) {
	partial := queryTables(t)
	partial[0].Whole = false
	for _, c := range []struct{ name, dialect, sql string }{
		{"WITH", SQLite, "WITH x AS (SELECT id AS n FROM users) SELECT n, nope FROM x"},
		{"WITH beside a table", SQLite, "WITH RECURSIVE x(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM x) SELECT nope FROM users, x"},
		{"WITH in the place of a table", SQLite, "WITH users AS (SELECT 1 AS nope) SELECT nope FROM users"},
		{"a query in FROM", SQLite, "SELECT nope FROM (SELECT id AS nope FROM users)"},
		{"a query in FROM with a name", SQLite, "SELECT x.nope, users.nope FROM users JOIN (SELECT id AS nope FROM users) AS x"},
		{"a function for a table", SQLite, "SELECT value, nope FROM users, json_each(users.name)"},
		{"a function with names", Postgres, "SELECT a, b FROM generate_series(1, 2) AS g(a, b)"},
		{"other names for the fields", Postgres, "SELECT a FROM users AS u (a, b)"},
		{"what every row has", SQLite, "SELECT rowid, oid, _rowid_ FROM users"},
		{"what every row has in PostgreSQL", Postgres, "SELECT ctid, xmin, u.tableoid FROM users u"},
		{"new and old", SQLite, "SELECT new.nope, old.nope FROM users"},
		{"the new row of MySQL", MySQL, "INSERT INTO users (id) VALUES (1) AS n ON DUPLICATE KEY UPDATE age = n.nope"},
		{"sqlite_master", SQLite, "SELECT name, sql, nope FROM sqlite_master"},
		{"information_schema", Postgres, "SELECT column_name FROM information_schema.columns"},
		{"pragma_", SQLite, "SELECT dflt_value FROM pragma_table_info('users')"},
		{"the name of a result", SQLite, "SELECT age + 1 AS next_age, email mail FROM users WHERE next_age > 1 GROUP BY mail ORDER BY next_age"},
		{"the results of a UNION", SQLite, "SELECT age AS n FROM users UNION SELECT likes FROM posts ORDER BY n"},
		{"a text in double quotes", SQLite, `SELECT id FROM users WHERE name = "nope"`},
		{"a text in double quotes of MySQL", MySQL, `SELECT id FROM users WHERE name = "nope"`},
		{"the clock", SQLite, "SELECT CURRENT_TIMESTAMP, current_date FROM users WHERE name < CURRENT_TIME"},
		{"a table that is not whole", "partial", "SELECT nope, users.nope FROM users"},
		{"beside a table that is not whole", "partial", "SELECT nope, posts.nope FROM users, posts"},
		{"an unknown table", SQLite, "SELECT nope FROM accounts"},
		{"beside an unknown table", SQLite, "SELECT nope, u.nope FROM users u JOIN accounts a ON a.nope = u.nope"},
		{"a table of another schema", Postgres, "SELECT nope FROM audit.users"},
		{"a temporary table", SQLite, "SELECT nope FROM temp.users"},
		{"what a virtual table keeps", SQLite, "SELECT rank, content, docs FROM docs WHERE docs MATCH ? ORDER BY bm25(docs), rank"},
		{"a part that is not known", SQLite, "SELECT nope FROM users " + hole},
		{"a name put together", SQLite, "SELECT nope_" + hole + ", nope FROM users"},
		{"units", MySQL, "SELECT DATE_ADD(name, INTERVAL age DAY), TIMESTAMPDIFF(HOUR, name, email), CONVERT(age, CHAR), CONVERT(name USING utf8mb4) FROM users"},
		{"types", Postgres, "SELECT date '2020-01-01', interval '1 day', age::double precision, CAST(name AS character varying(10)), name::citext[] FROM users"},
		{"words of the language", Postgres, "SELECT trim(BOTH FROM name), substring(name FROM 1 FOR 2), count(*) FILTER (WHERE age > 1), string_agg(name, ',' ORDER BY age NULLS LAST), make_interval(days => age) FROM users WHERE name IS NOT NULL AND age BETWEEN 1 AND 2 GROUP BY ROLLUP (age) LIMIT ALL OFFSET 5 ROWS FETCH NEXT 5 ROWS ONLY"},
		{"words of MySQL", MySQL, "SELECT SQL_NO_CACHE DISTINCT id FROM users USE INDEX (by_nope) WHERE MATCH(name) AGAINST('x' IN BOOLEAN MODE) AND BINARY name = 'x' LOCK IN SHARE MODE"},
		{"an index that is asked for", SQLite, "SELECT id FROM users INDEXED BY by_nope WHERE age = 1"},
		{"a whole row", Postgres, "SELECT row_to_json(u) FROM users u"},
		{"a constraint", Postgres, "INSERT INTO users (id) VALUES (1) ON CONFLICT ON CONSTRAINT nope DO NOTHING"},
		{"a partition", MySQL, "INSERT INTO users PARTITION (nope) (id) VALUES (1)"},
		{"a part of a value", Postgres, "SELECT (name).nope, name.nope FROM users"},
		{"a variable", Postgres, "SELECT id INTO nope FROM users"},
		{"a window made of another", Postgres, "SELECT sum(age) OVER (w ORDER BY id), sum(age) OVER (w) FROM users WINDOW v AS (PARTITION BY name), w AS (v ORDER BY age)"},
		{"a parameter of sqlc", Postgres, "SELECT id FROM users WHERE name = sqlc.arg(first_name) AND age > sqlc.narg('years')"},
		{"what a tool fills in", Postgres, "SELECT nope FROM users WHERE name = %(first_name)s"},
		{"a name in braces", Postgres, "SELECT nope FROM users WHERE {{ condition }}"},
		{"a variable of psql", Postgres, "SELECT :\"field\" FROM users"},
		{"a variable for what comes back", Postgres, "INSERT INTO users (id) VALUES (1) RETURNING id INTO nope"},
		{"a result named around it", MySQL, "SELECT age AS n, (SELECT n) FROM users"},
		{"what is locked", Postgres, "SELECT id FROM users u FOR UPDATE OF u SKIP LOCKED"},
	} {
		tables, dialect := queryTables(t), c.dialect
		if dialect == "partial" {
			tables, dialect = partial, SQLite
		}
		if _, missing, _ := asked(t, c.sql, dialect, tables); len(missing) != 0 {
			t.Errorf("%s: %s: missing %q", c.name, c.sql, missing)
		}
	}
}

// sqliteMisses asks SQLite itself whether a query names a field that is not
// there. It says so when the query is prepared, in one of two ways; anything
// else it does not like makes the query useless for the test.
func sqliteMisses(t *testing.T, db *sql.DB, query string) bool {
	t.Helper()
	stmt, err := db.Prepare(query)
	if err == nil {
		_ = stmt.Close()
		return false
	}
	if !strings.Contains(err.Error(), "no such column") && !strings.Contains(err.Error(), "has no column named") {
		t.Fatalf("SQLite says of %q: %v", query, err)
	}
	return true
}

// The name a result has without AS is the query's own: it is never missing,
// and where a table has a field of that name too, a person has to tell.
func TestQuery_ResultsHaveNamesOfTheirOwn(t *testing.T) {
	orders := []Table{{Name: "orders", Whole: true, Columns: []Column{{Name: "id"}, {Name: "status"}, {Name: "created"}}}}
	names := []string{"count", "sum", "max", "lower", "date_trunc", "case", "exists", "array", "coalesce", "date", "total", "id2", "btrim", "f", "int4", "current_date", `"?column?"`}
	with := []Table{{Name: "orders", Whole: true, Columns: slices.Clone(orders[0].Columns)}}
	for _, n := range names {
		with[0].Columns = append(with[0].Columns, Column{Name: n})
	}
	for _, c := range []struct{ dialects, item, name string }{
		{"postgres ", "count(*)", "count"},
		{"postgres ", "sum(id)", "sum"},
		{"postgres ", "max(id) + 0 * max(id)", "max"},
		{"postgres ", "lower(status)", "lower"},
		{"postgres ", "date_trunc('day', created)", "date_trunc"},
		{"postgres ", "pg_catalog.count(*)", "count"},
		{"postgres ", "CASE WHEN id = 1 THEN 1 ELSE 2 END", `"case"`},
		{"postgres ", "EXISTS (SELECT 1)", `"exists"`},
		{"postgres ", "ARRAY(SELECT 1)", `"array"`},
		{"postgres ", "coalesce(status, 'x')", `"coalesce"`},
		{"postgres ", "'2020-01-01'::date", "date"},
		{"postgres ", "CAST('2020-01-01' AS date)", "date"},
		{"postgres ", "'1'::int", "int4"},
		{"postgres ", "trim(status)", "btrim"},
		{"postgres ", "(created).f", "f"},
		{"postgres ", "1 + 1", `"?column?"`},
		{"postgres ", "current_date", `"current_date"`},
		{"postgres ", "(SELECT max(id) FROM orders)", "max"},
		{"postgres ", "(SELECT id AS id2 FROM orders)", "id2"},
		{"sqlite mysql ", "count(*) 'total'", "total"},
		{"sqlite mysql ", "status 'total'", "total"},
		{"sqlite mysql ", "count(*) AS 'total'", "total"},
		{"sqlite mysql ", "count(*) \"total\"", "total"},
	} {
		dialects := strings.Split(c.dialects, " ")
		if !slices.Contains(dialects, "") {
			t.Errorf("%s: the dialect that is not known is left out", c.item)
		}
		for _, dialect := range dialects {
			sql := "SELECT status, " + c.item + " FROM orders GROUP BY status ORDER BY " + c.name + " DESC"
			if _, missing, _ := asked(t, sql, dialect, orders); len(missing) > 0 {
				t.Errorf("%s: %s: missing %q", dialect, sql, missing)
			}
			if c.dialects == "sqlite mysql " && dialect == "" {
				continue
			}
			toks, _ := lexFor(dialect, sql)
			uses, _, hand := readQuery(toks, with, dialect)
			at := strings.LastIndex(sql, c.name)
			if slices.ContainsFunc(uses, func(u Use) bool { return u.At.Start == at }) {
				t.Errorf("%s: %s: ORDER BY is said to mean the field for certain", dialect, sql)
			}
			if !slices.ContainsFunc(hand, func(h Hand) bool { return h.At.Start == at && h.Reason == HandAmbiguous }) {
				t.Errorf("%s: %s: nobody is asked about ORDER BY: %+v", dialect, sql, hand)
			}
		}
	}
	// A query inside does not take the names of the one around it.
	uses, _, hand := asked(t, "SELECT (SELECT status FROM orders ORDER BY status LIMIT 1), lower(status) FROM orders ORDER BY id", Postgres, with)
	if len(uses) != 6 || len(hand) > 0 {
		t.Errorf("uses %q, by hand %q", uses, hand)
	}
}

// Words of the language in places that are not known one by one: none of them
// is a missing field.
func TestQuery_WordsOfTheLanguageAreNotMissing(t *testing.T) {
	for _, c := range []struct {
		dialect, sql string
		hand         string // the field that is missing too, and is asked about
	}{
		{Postgres, "SELECT xmlforest(name AS a, age AS b) FROM users", ""},
		{Postgres, "SELECT normalize(name, NFC), name IS NFC NORMALIZED, name IS NOT NORMALIZED FROM users", ""},
		{Postgres, "SELECT name IS JSON OBJECT WITH UNIQUE KEYS, nope FROM users", "nope"},
		{Postgres, "SELECT json_value(name, '$.a' RETURNING int ERROR ON EMPTY ERROR ON ERROR), nope FROM users", "nope"},
		{Postgres, "SELECT json_query(name, '$.a' WITH CONDITIONAL WRAPPER), nope FROM users", "nope"},
		{Postgres, "SELECT SYSTEM_USER, user, current_schema FROM users", ""},
		{Postgres, `SELECT U&'\0041', u&'d!0061' UESCAPE '!' FROM users`, ""},
		{Postgres, "SELECT id FROM users WHERE EXISTS (TABLE posts)", ""},
		{Postgres, "SELECT my_type 'x', auth.my_type 'y' FROM users", ""},
		{Postgres, "UPDATE users SET age = 1 RETURNING WITH (OLD AS o, NEW AS n) o.age, n.age", ""},
		{Postgres, "SELECT a::interval b, id FROM (SELECT 1) x", ""},
		{Postgres, "SELECT name::interval span FROM users ORDER BY span", ""},
		{MySQL, "SELECT CHAR(77 USING utf8mb4) FROM users", ""},
		{MySQL, "SELECT id FROM users USE INDEX FOR ORDER BY (y) IGNORE KEY (z) WHERE age = 1", ""},
		{MySQL, "SELECT id FROM users WHERE age = 1 INTO OUTFILE 'x' FIELDS TERMINATED BY ','", ""},
		{MySQL, "SELECT id FROM users INTO OUTFILE 'x'", ""},
		{MySQL, "SELECT GROUP_CONCAT(DISTINCT name ORDER BY age SEPARATOR ', '), left(name, 2) FROM users WHERE name SOUNDS LIKE 'x' AND MATCH(name) AGAINST ('x' WITH QUERY EXPANSION)", ""},
		{MySQL, "SELECT id, INTERVAL 1 DAY + name, name + INTERVAL age MONTH later FROM users", ""},
		{"", "SELECT nope FROM users WHERE age SOMEHOW LIKE 'x'", "nope"},
		{"", "SELECT value, nope FROM users", "nope"},
	} {
		_, missing, hand := asked(t, c.sql, c.dialect, queryTables(t))
		if len(missing) > 0 {
			t.Errorf("%s: missing %q", c.sql, missing)
		}
		if c.hand == "" {
			if slices.ContainsFunc(hand, func(h string) bool { return strings.HasPrefix(h, HandUnsure) && !strings.Contains(h, "UESCAPE") }) {
				t.Errorf("%s: by hand %q", c.sql, hand)
			}
		} else if !slices.Contains(hand, HandUnsure+" users."+c.hand) && !slices.Contains(hand, HandUnsure+" ."+c.hand) {
			t.Errorf("%s: nobody is asked about %s: %q", c.sql, c.hand, hand)
		}
	}
	// What is known for certain takes nothing from the rest.
	for _, c := range [][2]string{
		{Postgres, "SELECT nope, count(*) FILTER (WHERE age > 1) OVER (PARTITION BY name ORDER BY age), percentile_cont(0.5) WITHIN GROUP (ORDER BY age) p, trim(BOTH 'x' FROM name) FROM users GROUP BY GROUPING SETS ((age), (name)) LIMIT 5 OFFSET 2"},
		{Postgres, "SELECT xmlforest(name AS a), date '2020-01-01' + interval '1 day' x, name AT TIME ZONE 'UTC' y, nope::timestamp with time zone z FROM users LEFT JOIN tags ON true FOR UPDATE SKIP LOCKED"},
		{MySQL, "SELECT SQL_NO_CACHE nope, DATE_ADD(name, INTERVAL age DAY), CONVERT(name USING utf8mb4) FROM users USE INDEX (a) WHERE BINARY name = 'x'"},
		{SQLite, "SELECT nope, total(age) t, CAST(age AS REAL) r, name COLLATE NOCASE FROM users WHERE name NOT GLOB 'a' ESCAPE 'b' AND name REGEXP 'x' OR name MATCH 'x' LIMIT 1"},
	} {
		if _, missing, hand := asked(t, c[1], c[0], queryTables(t)); len(missing) != 1 || len(hand) > 0 {
			t.Errorf("%s: missing %q, by hand %q", c[1], missing, hand)
		}
	}
}

// Of a dialect that is not known, what is a word of the language in any of them
// is no missing field.
func TestQuery_AnyDialectMayBeMeant(t *testing.T) {
	for _, sql := range []string{
		"SELECT SYSTEM_USER FROM users", "SELECT user FROM users", "SELECT CURRENT_CATALOG FROM users", "SELECT UTC_DATE FROM users",
		"SELECT my_type 'x' FROM users", "SELECT id FROM users WHERE name = my_type 'x'", "SELECT _utf8 'x' FROM users",
		"SELECT name IS NFC NORMALIZED FROM users", "SELECT name IS DOCUMENT FROM users", "SELECT name IS JSON OBJECT FROM users", "SELECT name IS NOT UNKNOWN FROM users",
		"SELECT xmlforest(name AS a) FROM users", "SELECT normalize(name, NFC) FROM users", "SELECT U&'x' FROM users",
		"SELECT json_value(name, '$.a' ERROR ON EMPTY) FROM users", "SELECT json_query(name, '$.a' WITH CONDITIONAL WRAPPER) FROM users",
		"SELECT EXISTS (TABLE posts) FROM users", "SELECT CHAR(77 USING utf8mb4) FROM users", "SELECT id FROM users USE INDEX FOR ORDER BY (y)",
		"SELECT id FROM users INTO OUTFILE 'x'", "UPDATE users SET age = 1 RETURNING WITH (OLD AS o, NEW AS n) o.age, n.age",
		"SELECT id FROM users WHERE id BETWEEN SYMMETRIC 2 AND 1", "SELECT trim(BOTH FROM name) FROM users", "SELECT f(VARIADIC name) FROM users",
		"SELECT name FROM users WHERE name = \"nope\"", "SELECT rowid, ctid, _rowid FROM users", "SELECT count(*) FROM users HAVING count > 1",
		"SELECT age n FROM users WHERE n = 1", "SELECT age n FROM users JOIN posts ON n = 1", "SELECT users FROM users",
		"UPDATE users u JOIN posts p ON p.user_id = u.id SET title = 'x'", "SELECT id FROM users ORDER BY id",
	} {
		if _, missing, _ := asked(t, sql, "", queryTables(t)); len(missing) > 0 {
			t.Errorf("%s: missing %q", sql, missing)
		}
	}
	tables := readDDL(t, "schema.sql", randomSchema, SQLite).tables
	m := &queryMaker{Rand: rand.New(rand.NewSource(7))}
	missed := 0
	for range 4000 {
		sql := m.statement()
		at := map[string][]Place{}
		for _, dialect := range []string{"", SQLite, Postgres, MySQL} {
			toks, _ := lexFor(dialect, sql)
			_, missing, _ := readQuery(toks, tables, dialect)
			for _, u := range missing {
				at[dialect] = append(at[dialect], u.At)
			}
		}
		for _, p := range at[""] {
			missed++
			for _, dialect := range []string{SQLite, Postgres, MySQL} {
				if !slices.Contains(at[dialect], p) {
					t.Errorf("%s: %q is missing, and in %s it is not", sql, sql[p.Start:p.End], dialect)
				}
			}
		}
	}
	if missed < 200 {
		t.Errorf("only %d are missing", missed)
	}
}

// A statement that is not judged to the end says so.
func TestQuery_WhatIsNotJudgedIsSaid(t *testing.T) {
	for _, c := range []struct{ dialect, sql, want string }{
		{SQLite, "WITH x AS (SELECT stauts FROM users) SELECT stauts FROM x", HandUnjudged},
		{SQLite, "SELECT x.nope FROM (SELECT id FROM users) x", HandUnjudged},
		{SQLite, "SELECT j.value FROM users, json_each(users.name) j", HandUnjudged},
		{SQLite, "SELECT nope FROM accounts", HandUnjudged},
		{"", "SELECT frobnicate(age WITHOUT nope) FROM users", HandUnjudged},
		{SQLite, "SELECT new.nope FROM users", HandUnjudged},
		{SQLite, "SELECT x.* FROM users", HandUnjudged},
		{SQLite, "SELECT id FROM users LIMIT nope", HandUnjudged},
		{SQLite, "SELECT id FROM users UNION SELECT id FROM posts ORDER BY nope", HandUnjudged},
		{SQLite, "SELECT id FROM users a JOIN users b", HandAmbiguous + " users.id"},
		{SQLite, "SELECT date, value FROM users", HandUnsure + " users.date, " + HandUnsure + " users.value"},
		{Postgres, "MERGE INTO users USING posts ON nope = 1 WHEN MATCHED THEN DELETE", "mention users, mention posts, " + HandUnjudged},
		{Postgres, "SELECT XMLELEMENT(name x, nope) FROM users", HandUnjudged},
		{SQLite, "SELECT nope FROM users WHERE " + hole, HandUnjudged},
		{SQLite, "SELECT nope FROM users -- " + hole, HandUnjudged},
		{SQLite, "SELECT id FROM users u " + hole, ""},
		{SQLite, "SELECT users.id FROM users " + hole, ""},
		{SQLite, "SELECT x.n, id FROM users a JOIN users b USING (id) ORDER BY n", HandUnjudged},
		{SQLite, "SELECT id, rowid FROM users WHERE age = 1", ""},
		// Nothing tells whether such a table has a rowid.
		{SQLite, "SELECT rowid FROM pairs", HandUnjudged},
		{SQLite, "SELECT p.rowid, nope FROM pairs p", HandUnjudged},
		{SQLite, "SELECT id AS n FROM users UNION SELECT id FROM posts ORDER BY n", ""},
	} {
		_, missing, hand := asked(t, c.sql, c.dialect, readDDL(t, "schema.sql", querySchema+withoutRowid, SQLite).tables)
		if strings.Contains(c.sql, "nope FROM pairs") {
			if !slices.Equal(missing, []string{"pairs.nope"}) || strings.Join(hand, ", ") != c.want {
				t.Errorf("%s: missing %q, by hand %q", c.sql, missing, hand)
			}
			continue
		}
		if c.sql == "SELECT x.n, id FROM users a JOIN users b USING (id) ORDER BY n" {
			if len(missing) != 2 || len(hand) != 0 {
				t.Errorf("%s: missing %q, by hand %q", c.sql, missing, hand)
			}
			continue
		}
		if got := strings.Join(hand, ", "); got != c.want || len(missing) > 0 {
			t.Errorf("%s: by hand %q, want %q; missing %q", c.sql, got, c.want, missing)
		}
	}
}

// Rows are looked up by a field when "=" or IN stands beside it, and no OR
// lets other rows through.
func TestQuery_Lookups(t *testing.T) {
	for where, want := range map[string]string{
		"id = ? AND name IS NULL AND age > 1":            "lookup id, filter name, filter age",
		"? = id AND age IN (1, 2)":                       "lookup id, lookup age",
		"id = 1 OR age = 2":                              "filter id, filter age",
		"(id = 1 OR age = 2) AND name = 'x'":             "filter id, filter age, lookup name",
		"NOT (id = 1) AND age NOT IN (1)":                "filter id, filter age",
		"id + 1 = 2 AND lower(name) = 'x' AND age <> 1":  "filter id, filter name, filter age",
		"age = 1 AND (name = 'x' AND (id = 2))":          "lookup age, lookup name, lookup id",
		"coalesce(id = 1, name) AND age BETWEEN 1 AND 2": "filter id, filter name, filter age",
	} {
		uses, _, _ := asked(t, "SELECT 1 FROM users WHERE "+where, SQLite, queryTables(t))
		got := strings.ReplaceAll(strings.Join(uses[1:], ", "), "users.", "")
		if got != want {
			t.Errorf("%s: %s, want %s", where, got, want)
		}
	}
}

func TestQuery_AgreesWithSQLite(t *testing.T) {
	db := openSQLite(t, querySchema)
	// That it speaks at all when a query is only prepared.
	if !sqliteMisses(t, db, "SELECT nope FROM users") || sqliteMisses(t, db, "SELECT id FROM users") {
		t.Fatal("SQLite does not judge a query that is only prepared")
	}
	queries := []string{
		"SELECT id, email FROM users WHERE age > ?",
		"SELECT id, emial FROM users WHERE age > ?",
		"SELECT u.email, p.title FROM users u JOIN posts p ON p.user_id = u.id",
		"SELECT u.email, p.titel FROM users u JOIN posts p ON p.user_id = u.id",
		"SELECT u.email FROM users u JOIN posts p ON p.userid = u.id",
		"SELECT u.title FROM users u JOIN posts p ON p.user_id = u.id",
		"SELECT rowid, _rowid_ FROM users ORDER BY oid",
		"SELECT count(*) AS n FROM users GROUP BY age HAVING n > 1 ORDER BY n",
		"SELECT count(*) AS n FROM users GROUP BY agee",
		"SELECT age * 2 AS twice FROM users WHERE twice > 10",
		"SELECT \"nothing\", [key], `name` FROM users",
		"SELECT [nothing] FROM users",
		"INSERT INTO users (id, email) VALUES (?, ?)",
		"INSERT INTO users (id, mail) VALUES (?, ?)",
		"INSERT INTO users (id, email) VALUES (1, 'x') ON CONFLICT (email) DO UPDATE SET email = excluded.email, age = users.age + 1",
		"INSERT INTO users (id, email) VALUES (1, 'x') ON CONFLICT (email) DO UPDATE SET mail = excluded.email",
		"INSERT INTO tags SELECT id, title FROM posts WHERE likes > 1",
		"INSERT INTO tags SELECT id, titel FROM posts",
		"UPDATE users SET name = upper(name) WHERE id = 1 RETURNING age",
		"UPDATE users SET nmae = 'x' WHERE id = 1",
		"UPDATE posts SET likes = u.age FROM users u WHERE u.id = posts.user_id",
		"UPDATE posts SET likes = u.years FROM users u WHERE u.id = posts.user_id",
		"DELETE FROM posts WHERE user_id IN (SELECT id FROM users WHERE age < 5)",
		"DELETE FROM posts WHERE user_id IN (SELECT id FROM users WHERE agee < 5)",
		"SELECT email FROM users WHERE EXISTS (SELECT 1 FROM posts WHERE user_id = users.id AND likes > age)",
		"SELECT email FROM users WHERE EXISTS (SELECT 1 FROM posts WHERE user_id = users.uid)",
		"SELECT title FROM posts JOIN users USING (id)",
		"SELECT p.*, t.tag FROM (posts p JOIN tags t ON t.post_id = p.id) WHERE t.tag LIKE 'a%' ESCAPE '!'",
		"SELECT CASE WHEN age > 1 THEN name ELSE CAST(age AS TEXT) END label, sum(age) FILTER (WHERE age > 1) OVER (ORDER BY id ROWS BETWEEN 1 PRECEDING AND CURRENT ROW) FROM users",
		"SELECT sum(age) OVER (ORDER BY idd) FROM users",
		"SELECT email FROM users UNION SELECT title FROM posts ORDER BY email",
		"SELECT email FROM users UNION SELECT titel FROM posts",
		"SELECT name FROM users WHERE name = CURRENT_TIMESTAMP COLLATE nocase AND age IS NOT NULL ORDER BY age DESC NULLS LAST LIMIT 1 OFFSET 2",
		"SELECT content, rank FROM docs WHERE docs MATCH 'x' ORDER BY rank",
		"WITH a AS (SELECT id AS n FROM users) SELECT n FROM a",
		"SELECT value FROM users, json_each(users.name)",
		"SELECT id FROM users WHERE id IN (SELECT user_id FROM posts)",
		"SELECT id FROM users WHERE idd IN (SELECT user_id FROM posts)",
		"SELECT email FROM users WHERE EXISTS (SELECT 1 FROM posts WHERE id = user_id AND likes < age)",
		"SELECT email FROM users WHERE EXISTS (SELECT 1 FROM posts WHERE id = user_id AND likes < years)",
		"SELECT users.id FROM users, posts WHERE title = name",
		"SELECT users.id FROM users, posts WHERE titel = name",
		"WITH a AS (SELECT id FROM users) SELECT id FROM a WHERE id IN (SELECT id FROM posts)",
		"SELECT id FROM users UNION SELECT id FROM posts",
		"SELECT name FROM users WHERE 1 IN (SELECT id FROM posts UNION SELECT age)",
		"SELECT name FROM users WHERE 1 IN (SELECT id FROM posts UNION SELECT years)",
		"SELECT name FROM users WHERE EXISTS (SELECT 1 FROM posts, (SELECT age) y)",
		"SELECT x.n FROM (SELECT id AS n FROM users) x",
	}
	if len(queries) < 30 {
		t.Fatalf("only %d queries", len(queries))
	}
	wrong := 0
	for _, q := range queries {
		misses := sqliteMisses(t, db, q)
		if misses {
			wrong++
		}
		if _, missing, _ := asked(t, q, SQLite, queryTables(t)); (len(missing) > 0) != misses {
			t.Errorf("%s\nmissing %q, SQLite misses a field: %v", q, missing, misses)
		}
	}
	if wrong < 10 {
		t.Errorf("only %d of the queries are wrong", wrong)
	}
}

// Who cannot tell says so: these SQLite refuses, and readQuery asks a person,
// because the name is there, only not where the query looks for it.
func TestQuery_AFieldOutOfReachIsAskedAbout(t *testing.T) {
	db := openSQLite(t, querySchema)
	for _, q := range []string{
		"SELECT likes FROM users WHERE id IN (SELECT user_id FROM posts)",
		"SELECT x.email FROM users u",
		"SELECT users.email FROM users u",
	} {
		uses, missing, hand := asked(t, q, SQLite, queryTables(t))
		if !sqliteMisses(t, db, q) || len(missing) != 0 || !slices.ContainsFunc(hand, func(h string) bool { return strings.HasPrefix(h, HandAmbiguous) }) {
			t.Errorf("%s: uses %q, missing %q, hand %q", q, uses, missing, hand)
		}
	}
}

func TestQuery_NamesOfPostgres(t *testing.T) {
	s := readDDL(t, "a.sql", `CREATE TABLE auth.users ("userId" int, email text); CREATE TABLE "Plan" (id int, "Name" text);`, Postgres)
	for sql, want := range map[string]string{
		`SELECT u."userId", EMAIL FROM auth.users u`:    `read auth.users."userId", read auth.users.email, read auth.users`,
		`SELECT "Name" FROM public."Plan" WHERE ID = 1`: `read "Plan"."Name", read "Plan", lookup "Plan".id`,
		`SELECT users.email FROM Auth.Users`:            `read auth.users.email, read auth.users`,
	} {
		uses, missing, _ := asked(t, sql, Postgres, s.tables)
		if got := strings.Join(uses, ", "); got != want || len(missing) > 0 {
			t.Errorf("%s: %s, missing %q; want %s", sql, got, missing, want)
		}
	}
	if _, missing, _ := asked(t, `SELECT userId FROM auth.users`, Postgres, s.tables); len(missing) != 1 {
		t.Errorf("userId without quotes is another name: %q", missing)
	}
}

// Statements made to be slow. One that is too much is not read, and says what
// it mentions.
func TestQuery_CostIsBounded(t *testing.T) {
	many := func(n int, s string) string { return strings.Repeat(s, n) }
	wide := queryTables(t)
	for i := range 3000 {
		wide = append(wide, Table{Name: fmt.Sprint("t", i), Whole: true, Columns: []Column{{Name: "a"}, {Name: fmt.Sprint("c", i)}}})
	}
	var joined, named strings.Builder
	joined.WriteString("SELECT a FROM t0")
	named.WriteString("SELECT id")
	for i := range 3000 {
		fmt.Fprintf(&joined, " JOIN t%d ON a = c%d", i, i)
		fmt.Fprintf(&named, ", n%d", i)
	}
	for name, sql := range map[string]string{
		"brackets":           "SELECT " + many(300000, "("),
		"brackets closed":    "SELECT " + many(150000, "(") + "1" + many(150000, ")") + " FROM users",
		"queries":            many(30000, "SELECT (") + "SELECT 1" + many(30000, ")") + " FROM users",
		"queries in FROM":    many(30000, "SELECT a FROM (") + "SELECT 1" + many(30000, ")"),
		"many tables":        joined.String(),
		"many names":         named.String() + " FROM users WHERE " + many(100000, "x = y AND ") + " 1",
		"many aliases":       "SELECT a FROM users u" + many(100000, ", users u"),
		"many unknown":       "SELECT u.a FROM users u" + many(100000, ", x u"),
		"many stars":         "SELECT " + many(3000, "*, ") + "1 FROM users" + many(3000, ", posts"),
		"many depths":        many(90, "SELECT (") + "SELECT " + many(100000, "z, ") + "1 FROM users" + many(90, ")") + " FROM users",
		"dots":               "SELECT " + many(300000, "a.") + "b FROM users",
		"UNION":              many(50000, "SELECT id FROM users UNION ") + "SELECT 1",
		"WITH":               "WITH " + many(50000, "a AS (SELECT 1), ") + "b AS (SELECT 1) SELECT id FROM users",
		"no words of a kind": many(300000, "WITH ON SET VALUES "),
	} {
		t.Run(name, func(t *testing.T) {
			toks, _ := lexFor(SQLite, sql)
			start := time.Now()
			uses, missing, hand := readQuery(toks, wide, SQLite)
			if took := time.Since(start); took > 20*time.Second {
				t.Errorf("%d bytes took %v", len(sql), took)
			} else {
				t.Logf("%d bytes in %v: %d uses, %d missing, %d by hand", len(sql), took, len(uses), len(missing), len(hand))
			}
			if len(uses)+len(missing)+len(hand) > 12*len(toks) {
				t.Errorf("%d tokens gave %d uses, %d missing, %d by hand", len(toks), len(uses), len(missing), len(hand))
			}
		})
	}
	if uses, _, hand := asked(t, joined.String(), SQLite, wide); len(uses) != 0 || len(hand) != 3002 || !strings.HasPrefix(hand[0], HandMention) {
		t.Errorf("a query of 3000 tables: %d uses, %d by hand", len(uses), len(hand))
	}
}

// growsEvenly runs something on an input and on one four times as large. What
// is linear takes four times as long, what is quadratic sixteen.
func growsEvenly(t *testing.T, name string, run func(n int), n int) {
	t.Helper()
	best := func(n int) time.Duration {
		least := time.Hour
		for range 3 {
			start := time.Now()
			run(n)
			least = min(least, time.Since(start))
		}
		return least
	}
	small, large := best(n), best(4*n)
	t.Logf("%s: %v, and four times as much in %v", name, small, large)
	if large > 9*small+100*time.Millisecond {
		t.Errorf("%s: %v, and four times as much in %v", name, small, large)
	}
}

func TestQuery_CostGrowsEvenly(t *testing.T) {
	tables := queryTables(t)
	for _, c := range []struct {
		name, dialect string
		sql           func(n int) string
	}{
		{"sources and RETURNING", SQLite, func(n int) string {
			var b strings.Builder
			b.WriteString("UPDATE users SET age = 1 FROM posts p")
			for i := range n {
				fmt.Fprintf(&b, ", posts p%d", i)
			}
			return b.String() + strings.Repeat(" RETURNING id", n)
		}},
		{"sources and ON DUPLICATE KEY", MySQL, func(n int) string {
			var b strings.Builder
			b.WriteString("UPDATE users u0")
			for i := range n {
				fmt.Fprintf(&b, ", posts p%d", i)
			}
			return b.String() + " SET age = 1" + strings.Repeat(" ON DUPLICATE KEY UPDATE age = 1", n)
		}},
		{"sources and stars", SQLite, func(n int) string {
			return "SELECT " + strings.Repeat("*, ", n) + "1 FROM users" + strings.Repeat(", posts", n)
		}},
		{"OR and brackets", SQLite, func(n int) string {
			return "SELECT id FROM users WHERE " + strings.Repeat("(id = 1 OR age = 2) OR id = 3 OR ", n) + "1"
		}},
	} {
		growsEvenly(t, c.name, func(n int) {
			toks, _ := lexFor(c.dialect, c.sql(n))
			readQuery(toks, tables, c.dialect)
		}, 5000)
	}
}

func FuzzQuery(f *testing.F) {
	for _, s := range []string{
		"SELECT u.id, \"x\", count(*) AS n FROM users u LEFT JOIN posts USING (id) WHERE a IN (SELECT 1) GROUP BY n",
		"INSERT INTO users (id) VALUES (1) ON CONFLICT (id) DO UPDATE SET name = excluded.name WHERE 1 RETURNING *",
		"WITH a(b) AS (SELECT 1 UNION SELECT 2) UPDATE users SET (id, x) = (1, 2), y = z::text[] FROM (posts JOIN a) ORDER BY 1",
		"SELECT 1 UNION SELECT 2 ORDER BY a.*, (SELECT b) FROM a JOIN b USING (c)", "TABLE a", "SELECT x::a.b c 'd' LIMIT e OFFSET f",
		"DELETE p FROM posts p; INSERT INTO tags SELECT * FROM f(1) AS g(a); UPDATE a.b.c SET d.e = CAST(x AS int) " + hole,
		") ( FROM . , * AS ON SELECT", "INSERT", "SELECT DISTINCT ON (a) b ORDER BY", "UPDATE users SET", "EXPLAIN", "SELECT (a).b.*, x.y.z.* FROM users.",
	} {
		f.Add(s)
	}
	tables := queryTables(f)
	f.Fuzz(func(t *testing.T, sql string) {
		for _, dialect := range []string{SQLite, Postgres, MySQL, ""} {
			toks, _ := lexFor(dialect, sql)
			uses, missing, hand := readQuery(toks, tables, dialect)
			check := func(at Place) {
				if at.Start < 0 || at.Start >= at.End || at.End > len(sql) {
					t.Fatalf("%q: a place %+v", sql, at)
				}
			}
			for _, u := range append(uses, missing...) {
				check(u.At)
			}
			for _, h := range hand {
				check(h.At)
			}
			if strings.Contains(sql, hole) && len(missing) > 0 && len(split(toks)) == 1 {
				t.Fatalf("%q has a part unknown, and misses %+v", sql, missing)
			}
		}
	})
}

// wideTables is tables that look as ones WITHOUT ROWID do up to their very
// last field.
func wideTables(n, fields int) []Table {
	columns := make([]Column, 0, fields)
	for i := range fields - 1 {
		columns = append(columns, Column{Name: fmt.Sprint("c", i), NotNull: true})
	}
	columns = append(columns, Column{Name: "id"})
	tables := make([]Table, n)
	for i := range tables {
		tables[i] = Table{
			Name: fmt.Sprint("t", i), Whole: true, Columns: columns, Key: []string{"id"},
			Indexes: []Index{{Columns: []string{"id"}, Unique: true, Implicit: true}},
		}
	}
	return tables
}

// The fields of the tables are gone over for the rowid once, and only when it
// is asked for: not for every name, nor for every statement of a text.
func TestQuery_RowidIsLookedIntoOnce(t *testing.T) {
	const tables, fields = 60, 2000
	schema := wideTables(tables, fields)
	all := " FROM t0"
	for i := 1; i < tables; i++ {
		all += fmt.Sprint(", t", i)
	}
	const once = tables * (fields + 1)
	for _, c := range []struct {
		name, sql string
		want      int
	}{
		{"names that are none", "SELECT 1" + strings.Repeat(", c1, nope, t1.nope", 300) + all, 0},
		{"the field written to", "UPDATE t0 SET id = 1, c1 = 2", 0},
		{"the rowid", "SELECT 1" + strings.Repeat(", t1.rowid, rowid", 300) + all, once},
		{"many statements", strings.Repeat("SELECT t1.rowid"+all+"; ", 20), once},
	} {
		toks, _ := lexFor(SQLite, c.sql)
		r := newQueryReader(schema, SQLite)
		if r.read(toks); r.walked != c.want {
			t.Errorf("%s: %d fields and indexes were gone over, want %d", c.name, r.walked, c.want)
		}
	}
}

// What a statement asks for is taken from the work there may be for it, and as
// much of it whatever was asked before.
func TestQuery_WorkIsCounted(t *testing.T) {
	const tables, fields = 40, 500
	r := newQueryReader(wideTables(tables, fields), SQLite)
	work := func(sql string) int {
		toks, _ := lexFor(SQLite, sql)
		q := &query{r: r, toks: code(SQLite, toks)}
		if !q.walk() {
			t.Fatalf("%.80s was not read", sql)
		}
		q.resolve()
		return q.work
	}
	join := "SELECT 1 FROM t0"
	for i := 1; i < tables; i++ {
		join += fmt.Sprint(" JOIN t", i)
	}
	first, again := work(join+" WHERE t1.rowid = 1"), work(join+" WHERE t1.rowid = 1")
	if first < tables*fields || first != again {
		t.Errorf("the rowid takes %d, and then %d, of at least %d", first, again, tables*fields)
	}
	// Every table that has the field is kept for every name in USING.
	const names = 200
	if got := work(join + " USING (id" + strings.Repeat(", id", names-1) + ")"); got < names*tables {
		t.Errorf("USING takes %d, of at least %d", got, names*tables)
	}
}
