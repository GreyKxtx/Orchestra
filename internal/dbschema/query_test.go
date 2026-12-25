package dbschema

import (
	"database/sql"
	"fmt"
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
			"read users.email, read users, read posts, filter users.id, filter posts.user_id", ""},
		{"UPDATE", SQLite, "UPDATE users SET name = lower(email), age = age + 1 WHERE id = ? RETURNING key",
			"write users, write users.name, read users.email, write users.age, read users.age, filter users.id, read users.key", ""},
		{"UPDATE OR", SQLite, "UPDATE OR IGNORE users SET (name, age) = (SELECT title, likes FROM posts) WHERE email = 'x'",
			"write users, write users.name, write users.age, read posts.title, read posts.likes, read posts, filter users.email", ""},
		{"UPDATE FROM", Postgres, "UPDATE posts p SET title = u.name FROM users u WHERE u.id = p.user_id",
			"write posts, write posts.title, read users.name, read users, filter users.id, filter posts.user_id", ""},
		{"an upsert", SQLite, "INSERT INTO users (id, email) VALUES (?, ?) ON CONFLICT(email) DO UPDATE SET email = excluded.email, name = users.name WHERE age > 1 RETURNING *",
			"write users, write users.id, write users.email, filter users.email, write users.email, read users.email, write users.name, read users.name, filter users.age, read users.*", ""},
		{"INSERT of a query", SQLite, "INSERT OR IGNORE INTO tags SELECT id, title FROM posts WHERE likes > 0",
			"write tags, write tags.*, read posts.id, read posts.title, read posts, filter posts.likes", ""},
		{"a row of MySQL", MySQL, "INSERT INTO users (id, age) VALUES (1, 2) ON DUPLICATE KEY UPDATE age = VALUES(age) + 1, `name` = 'x'",
			"write users, write users.id, write users.age, write users.age, read users.age, write users.name", ""},
		{"INSERT SET", MySQL, "INSERT INTO users SET email = 'x', age = 3", "write users, write users.email, write users.age", ""},
		{"UPDATE of two", MySQL, "UPDATE users u JOIN posts p ON p.user_id = u.id SET u.age = 1, title = 'x'",
			"write users, read posts, join posts.user_id, join users.id, write users.age, write posts.title", ""},
		{"DELETE", SQLite, "DELETE FROM posts WHERE user_id = ? RETURNING title", "write posts, filter posts.user_id, read posts.title", ""},
		{"DELETE USING", Postgres, "DELETE FROM posts p USING users u WHERE u.id = p.user_id AND age IS DISTINCT FROM likes",
			"write posts, read users, filter users.id, filter posts.user_id, filter users.age, filter posts.likes", ""},
		{"DELETE of MySQL", MySQL, "DELETE p FROM posts p JOIN users u ON u.id = p.user_id WHERE u.age = 1",
			"write posts, read users, join users.id, join posts.user_id, filter users.age", ""},
		{"USING", SQLite, "SELECT title FROM posts JOIN users USING (id)", "read posts.title, read posts, read users, join posts.id, join users.id", ""},
		{"NATURAL", SQLite, "SELECT title FROM posts NATURAL LEFT JOIN users", "read posts.title, read posts, read users, join users.*", ""},
		{"stars", SQLite, "SELECT *, count(*), 2 * age, u.* FROM users u", "read users.*, read users.age, read users.*, read users", ""},
		{"a query inside", SQLite, "SELECT email FROM users WHERE EXISTS (SELECT 1 FROM posts WHERE user_id = users.id AND likes > age)",
			"read users.email, read users, read posts, filter posts.user_id, filter users.id, filter posts.likes, filter users.age", ""},
		{"brackets around tables", SQLite, "SELECT title, email FROM (posts JOIN users ON user_id = age)",
			"read posts.title, read users.email, read posts, read users, join posts.user_id, join users.age", ""},
		{"groups", SQLite, "SELECT age, count(DISTINCT email) FROM users GROUP BY age HAVING max(key) > 1",
			"read users.age, read users.email, read users, read users.age, read users.key", ""},
		{"UNION", SQLite, "SELECT email FROM users UNION ALL SELECT title FROM posts ORDER BY email", "read users.email, read users, read posts.title, read posts", "ambiguous users.email"},
		{"a window", Postgres, "SELECT sum(likes) OVER (PARTITION BY user_id ORDER BY title ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) s, rank() OVER w FROM posts WINDOW w AS (ORDER BY body)",
			"read posts.likes, read posts.user_id, read posts.title, read posts, read posts.body", ""},
		{"PostgreSQL", Postgres, "SELECT DISTINCT ON (age) name, CAST(age AS text), id::numeric(10,2)::text x, email COLLATE \"de_DE\", extract(year FROM body), body AT TIME ZONE 'UTC' FROM users JOIN posts ON true WHERE title = $1 FOR UPDATE OF users",
			"read users.age, read users.name, read users.age, read users.email, read posts.body, read posts.body, read users, read posts, filter posts.title", "ambiguous users.id, ambiguous posts.id"},
		{"names in quotes", SQLite, "SELECT \"email\", [name], `age` FROM \"users\" WHERE \"users\".\"key\" = 1", "read users.email, read users.name, read users.age, read users, filter users.key", ""},
		{"several have it", SQLite, "SELECT id FROM users, posts", "read users, read posts", "ambiguous users.id, ambiguous posts.id"},
		{"another has it too", SQLite, "SELECT id, name FROM users WHERE age IN (SELECT user_id FROM posts)",
			"read users.id, read users.name, read users, filter users.age, read posts.user_id, read posts", ""},
		{"only a query inside has it", SQLite, "SELECT likes FROM users WHERE id IN (SELECT user_id FROM posts)",
			"read users, filter users.id, read posts.user_id, read posts", "ambiguous posts.likes"},
		{"WITH", SQLite, "WITH x AS (SELECT email FROM users WHERE age > 1) SELECT email FROM x", "read users.email, read users, filter users.age", "ambiguous users.email"},
		{"the same name for the result", SQLite, "SELECT lower(email) AS email FROM users ORDER BY email", "read users.email, read users", "ambiguous users.email"},
		{"text of MySQL", MySQL, `SELECT id FROM users WHERE name = "email"`, "read users.id, read users, filter users.name", "ambiguous users.email"},
		{"a part unknown", SQLite, "SELECT email FROM users WHERE " + hole + " AND age = 1", "read users.email, read users, filter users.age", ""},
		{"a table unknown", SQLite, "SELECT u.email, title FROM users u JOIN t_" + hole + " x ON x.a = u.id JOIN posts ON 1", "read users.email, read posts.title, read users, join users.id, read posts", ""},
		{"MERGE", Postgres, "MERGE INTO users USING posts ON true WHEN MATCHED THEN DELETE", "", "mention users, mention posts"},
		{"an open bracket", SQLite, "SELECT email FROM users WHERE id IN (", "", "mention users"},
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
		{"LATERAL sees only what stands before it", Postgres, "SELECT 1 FROM tags, LATERAL (SELECT 1) z, users, LATERAL (SELECT id) y, posts", "users", ""},
		{"LATERAL before the table", Postgres, "SELECT 1 FROM LATERAL (SELECT id) y, users", "", "ambiguous users.id"},
		{"LATERAL past an unknown table", Postgres, "SELECT 1 FROM users WHERE EXISTS (SELECT 1 FROM accounts, LATERAL (SELECT id) y)", "", "ambiguous users.id"},
		{"LATERAL in a join", Postgres, "SELECT 1 FROM posts JOIN LATERAL (SELECT 1 FROM users WHERE id = 1) y ON true", "users", ""},
		{"the arguments of a function", Postgres, "SELECT 1 FROM users, f(id) y, posts", "users", ""},
		{"a result named inside", SQLite, "SELECT 1 FROM users WHERE EXISTS (SELECT 1 AS id WHERE id = 1)", "", "ambiguous users.id"},
		{"what every row has", SQLite, "SELECT 1 FROM users WHERE EXISTS (SELECT 1 FROM posts WHERE rowid = 1)", "", ""},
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
		{"excluded", SQLite, "INSERT INTO users (id) VALUES (1) ON CONFLICT (id) DO UPDATE SET age = excluded.nope"},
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
		`SELECT "Name" FROM public."Plan" WHERE ID = 1`: `read "Plan"."Name", read "Plan", filter "Plan".id`,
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
	if uses, _, hand := asked(t, joined.String(), SQLite, wide); len(uses) != 0 || len(hand) != 3001 || !strings.HasPrefix(hand[0], HandMention) {
		t.Errorf("a query of 3000 tables: %d uses, %d by hand", len(uses), len(hand))
	}
}

func FuzzQuery(f *testing.F) {
	for _, s := range []string{
		"SELECT u.id, \"x\", count(*) AS n FROM users u LEFT JOIN posts USING (id) WHERE a IN (SELECT 1) GROUP BY n",
		"INSERT INTO users (id) VALUES (1) ON CONFLICT (id) DO UPDATE SET name = excluded.name WHERE 1 RETURNING *",
		"WITH a(b) AS (SELECT 1 UNION SELECT 2) UPDATE users SET (id, x) = (1, 2), y = z::text[] FROM (posts JOIN a) ORDER BY 1",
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
