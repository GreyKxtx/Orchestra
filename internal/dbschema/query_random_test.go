package dbschema

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
)

// randomSchema has fields that are words of the language as well.
const randomSchema = querySchema + withoutRowid + `
CREATE TABLE logs (id INTEGER PRIMARY KEY, user_id INT, date TEXT, value INT, level INT, "order" INT, first TEXT, UNIQUE (date, value));`

// queryMaker writes queries at random: every one of them can be read, and many
// name what is not there.
type queryMaker struct {
	*rand.Rand
	sources []string // what the sources of the query being written go by
	results []string // the names its results were given
}

func (m *queryMaker) one(of ...string) string { return of[m.Intn(len(of))] }

func (m *queryMaker) table() string { return m.one("users", "posts", "tags", "logs", "pairs") }

// known is a field of the table most of the time.
func (m *queryMaker) known(table string) string {
	fields := map[string][]string{
		"users": {"id", "email", "name", "age", "key"},
		"posts": {"id", "user_id", "title", "body", "likes"},
		"tags":  {"post_id", "tag"},
		"pairs": {"a", "b"},
		"logs":  {"id", "user_id", "date", "value", "level", "first", `"order"`},
	}[table]
	if len(fields) == 0 || m.Intn(12) == 0 {
		return m.field()
	}
	return m.one(fields...)
}

func (m *queryMaker) field() string {
	if m.Intn(8) == 0 && len(m.results) > 0 {
		return m.one(m.results...)
	}
	return m.one("id", "id", "email", "name", "age", "key", "user_id", "title", "likes", "post_id", "tag", "date", "value", "level", "first",
		"nope", "emial", "rank", "row", "year", "user", "text", "rowid", "oid", "n", "x", "excluded", `"z"`, `"name"`, "[nope]", "`likes`", "[key]")
}

func (m *queryMaker) column() string {
	if m.Intn(3) > 0 || len(m.sources) == 0 {
		if m.Intn(2) == 0 && len(m.sources) > 0 {
			return m.known(m.one(m.sources...))
		}
		return m.field()
	}
	source := m.one(m.sources...)
	if m.Intn(25) == 0 {
		source = m.one("x", "users", "excluded", "new", "u")
	}
	return source + "." + m.known(source)
}

func (m *queryMaker) expr(depth int) string {
	switch n := m.Intn(16); {
	case n < 8 || depth <= 0:
		return m.column()
	case n == 8:
		return m.one("1", "?", "'t'", "NULL", "CURRENT_DATE")
	case n == 9:
		return m.one("lower", "abs", "length") + "(" + m.expr(depth-1) + ")"
	case n == 10:
		return m.expr(depth-1) + m.one(" + ", " = ", " IS ", " IS NOT ", " || ", " < ", " LIKE ") + m.expr(depth-1)
	case n == 11:
		return "CASE WHEN " + m.expr(depth-1) + " THEN " + m.expr(depth-1) + " ELSE " + m.expr(depth-1) + " END"
	case n == 12:
		return "CAST(" + m.expr(depth-1) + " AS " + m.one("TEXT", "INTEGER", "DOUBLE PRECISION") + ")"
	case n == 13:
		return "(" + m.inside(depth-1, 1) + ")"
	case n == 14:
		return m.one("", "NOT ") + "EXISTS (" + m.inside(depth-1, 0) + ")"
	}
	return m.column() + m.one(" IN ", " NOT IN ") + "(" + m.inside(depth-1, 1) + ")"
}

// inside is a query in brackets: it has names of its own, and sees those
// around it.
func (m *queryMaker) inside(depth, columns int) string {
	sources, results := m.sources, m.results
	q := m.query(depth, columns)
	m.sources, m.results = sources, results
	return q
}

func (m *queryMaker) from(depth int) string {
	var b strings.Builder
	around := m.sources
	var own []string
	for i := range 1 + m.Intn(2) + m.Intn(2) {
		join := ""
		if i > 0 {
			join = m.one(", ", " JOIN ", " LEFT JOIN ", " NATURAL JOIN ")
		}
		b.WriteString(join)
		name := ""
		switch n := m.Intn(12); {
		case n < 9 || depth <= 0:
			table := m.table()
			b.WriteString(table)
			if name = table; m.Intn(3) == 0 {
				name = m.one("a", "b", "u", "p")
				b.WriteString(m.one(" ", " AS ") + name)
			}
		case n == 9:
			b.WriteString("json_each('[1]')")
			if name = "json_each"; m.Intn(2) == 0 {
				name = "j"
				b.WriteString(" j")
			}
		default:
			m.sources = around
			name = "x" + strconv.Itoa(i)
			b.WriteString("(" + m.inside(depth-1, 0) + ")" + m.one(" ", " AS ") + name)
		}
		own = append(own, name)
		m.sources = append(own[:len(own):len(own)], around...)
		if i > 0 && strings.HasSuffix(join, "JOIN ") && !strings.Contains(join, "NATURAL") {
			switch m.Intn(4) {
			case 0:
				b.WriteString(" USING (" + m.field() + ")")
			case 1, 2:
				b.WriteString(" ON " + m.expr(depth-1))
			}
		}
	}
	return b.String()
}

// query is a SELECT; columns is how many results it has to have, 0 for any.
func (m *queryMaker) query(depth, columns int) string {
	with := ""
	cte := ""
	if depth > 0 && m.Intn(8) == 0 {
		cte = m.one("w", "users")
		with = "WITH " + cte + " AS (" + m.inside(depth-1, 0) + ") "
	}
	n := columns
	if n == 0 {
		n = 1 + m.Intn(3)
	}
	m.results = nil
	arm := func() string {
		from := m.from(depth)
		if cte != "" && m.Intn(2) == 0 {
			from += ", " + cte
			m.sources = append([]string{cte}, m.sources...)
		}
		var results []string
		var named []string
		for range n {
			if columns == 0 && m.Intn(10) == 0 {
				results = append(results, m.one("*", m.one(m.sources...)+".*"))
				continue
			}
			item := m.expr(depth - 1)
			if m.Intn(3) == 0 {
				name := m.one("n", "x", "id", "email", "total", "emial", "date", "'s'")
				item += m.one(" ", " AS ") + name
				named = append(named, strings.Trim(name, "'"))
			}
			results = append(results, item)
		}
		m.results = named
		q := "SELECT " + m.one("", "", "DISTINCT ") + strings.Join(results, ", ") + " FROM " + from
		if m.Intn(2) == 0 {
			q += " WHERE " + m.expr(depth-1)
		}
		if m.Intn(6) == 0 {
			q += " GROUP BY " + m.column()
			if m.Intn(2) == 0 {
				q += " HAVING " + m.expr(depth-1)
			}
		}
		return q
	}
	q := with + arm()
	if depth > 0 && m.Intn(8) == 0 {
		q += m.one(" UNION ", " UNION ALL ", " EXCEPT ") + arm()
	}
	if m.Intn(4) == 0 {
		q += " ORDER BY " + m.column() + m.one("", " DESC", " COLLATE NOCASE")
	}
	if m.Intn(8) == 0 {
		q += " LIMIT " + m.one("1", "?", "1 OFFSET 2", "nope")
	}
	return q
}

func (m *queryMaker) statement() string {
	m.sources, m.results = nil, nil
	table := m.table()
	set := func() string { return m.known(table) + " = " + m.expr(1) }
	returning := func() string {
		if m.Intn(3) > 0 {
			return ""
		}
		return " RETURNING " + m.expr(1)
	}
	switch m.Intn(12) {
	case 0:
		m.sources = []string{table}
		q := "UPDATE " + table + " SET " + set()
		if m.Intn(3) == 0 {
			q += " FROM (SELECT id AS n FROM posts) AS s"
			m.sources = append(m.sources, "s")
		}
		q += " WHERE " + m.expr(2)
		m.sources = []string{table}
		return q + returning()
	case 1:
		m.sources = []string{table}
		return "DELETE FROM " + table + " WHERE " + m.expr(2) + returning()
	case 2:
		return "INSERT INTO " + table + " (" + m.known(table) + ") " + m.query(1, 1)
	case 3, 4:
		m.sources = []string{table, "excluded"}
		key := map[string]string{"users": "email", "posts": "id", "tags": "post_id, tag", "pairs": "a, b", "logs": "date, value"}[table]
		values := "VALUES (1, 2" + strings.Repeat(", 3", strings.Count(key, ",")) + ")"
		// Without the key among its fields SQLite may see that no row is ever in
		// the way, and then it does not read what is to be done about one.
		q := "INSERT INTO " + table + " (" + key + ", " + m.known(table) + ") " + values + " ON CONFLICT (" + key + ") DO UPDATE SET " + m.known(table) + " = "
		if m.Intn(2) == 0 {
			q += "excluded." + m.known(table)
		} else {
			q += m.expr(2)
		}
		m.sources = []string{table}
		return q + returning()
	}
	return m.query(2, 0)
}

// What SQLite says of a name that is not there, or is there twice. Anything
// else it does not like is no concern of a map of fields.
var aboutNames = []string{"no such column", "has no column named", "ambiguous column name", "cannot join using column", "no such table",
	"ORDER BY term does not match"}

// SQLite judges queries nobody has thought of: it accepts none that readQuery
// finds a missing field in, and refuses none that readQuery has nothing to say
// about.
//
// ORCHESTRA_QUERIES is how many there are, when it is to be more.
func TestQuery_RandomOnesAgreeWithSQLite(t *testing.T) {
	const enough = 4000
	n := enough
	if s := os.Getenv("ORCHESTRA_QUERIES"); s != "" {
		n, _ = strconv.Atoi(s)
	}
	db := openSQLite(t, randomSchema)
	tables := readDDL(t, "schema.sql", randomSchema, SQLite).tables
	m := &queryMaker{Rand: rand.New(rand.NewSource(20261225))}
	r := newQueryReader(tables, SQLite)
	count := map[string]int{}
	shown := 0
	for range n {
		q := m.statement()
		refused := ""
		if stmt, err := db.Prepare(q); err != nil {
			refused = err.Error()
		} else {
			_ = stmt.Close()
		}
		toks, _ := lexFor(SQLite, q)
		_, missing, hand := r.read(toks)
		said := "nothing"
		switch {
		case len(missing) > 0:
			said = "missing"
		case len(hand) > 0:
			said = hand[0].Reason
		}
		about := refused == ""
		for _, s := range aboutNames {
			about = about || strings.Contains(refused, s)
		}
		switch {
		case !about:
			count["refused for another reason"]++
			if strings.Contains(refused, "syntax error") {
				t.Fatalf("the query cannot be read: %s: %s", q, refused)
			}
			continue
		case refused == "":
			count["accepted, "+said]++
		default:
			count["refused, "+said]++
		}
		if (refused == "") == (said == "missing") && refused == "" || refused != "" && said == "nothing" {
			if shown++; shown <= 10 {
				t.Errorf("%s\nSQLite: %q; read: missing %+v, by hand %+v", q, refused, missing, hand)
			}
		}
	}
	if shown > 0 {
		t.Errorf("%d of %d are read wrong", shown, n)
	}
	t.Log(fmt.Sprint(count))
	if n >= enough && (count["accepted, nothing"] < n/20 || count["refused, missing"] < n/20 || count["refused for another reason"] > n/3) {
		t.Errorf("the queries try too little: %v", count)
	}
}

// Words of SQL in no order at all: nothing of it may stop the reader.
func TestQuery_WordsInAnyOrder(t *testing.T) {
	words := strings.Fields(`SELECT SELECT FROM FROM WHERE JOIN NATURAL LEFT ON USING GROUP BY ORDER BY HAVING LIMIT OFFSET UNION UNION EXCEPT WITH AS AS
		INSERT INTO UPDATE DELETE SET VALUES RETURNING CONFLICT DO DUPLICATE KEY LATERAL TABLE WINDOW OVER PARTITION CAST CASE END IS NOT NULL IN AND OR
		USE INDEX FOR INTERVAL DAY AT TIME ZONE MERGE U& COLUMNS DISTINCT FILTER VARIADIC ( ( ( ( ) ) ) ) , , , . . * * = = :: 'x' "x" 1 ? OLD NEW EXCLUDED
		users users posts u u a id id email nope count`)
	words = append(words, hole)
	tables := queryTables(t)
	r := rand.New(rand.NewSource(1))
	for range 20000 {
		var b strings.Builder
		b.WriteString([]string{"SELECT ", "INSERT INTO users ", "UPDATE users ", "DELETE FROM users ", "WITH a AS (", "SELECT 1 UNION SELECT 2 ORDER BY 1 "}[r.Intn(6)])
		for range 1 + r.Intn(24) {
			b.WriteString(words[r.Intn(len(words))] + " ")
		}
		sql := b.String()
		for _, dialect := range []string{SQLite, Postgres, MySQL, ""} {
			func() {
				defer func() {
					if p := recover(); p != nil {
						t.Fatalf("%s: %s: %v", dialect, sql, p)
					}
				}()
				toks, _ := lexFor(dialect, sql)
				readQuery(toks, tables, dialect)
			}()
		}
	}
}
