package dbschema

import (
	"fmt"
	"strings"
	"testing"
)

var kindNames = map[tokenKind]string{
	word: "word", quoted: "quoted", text: "text", number: "number",
	punct: "punct", param: "param", comment: "comment",
}

// show writes tokens as "kind:text", one per line of a want.
func show(toks []token) string {
	var b []string
	for _, t := range toks {
		b = append(b, fmt.Sprintf("%s:%s", kindNames[t.kind], t.text))
	}
	return strings.Join(b, " | ")
}

// checkTokens holds what every caller leans on: a token is the text at its
// offsets, tokens go forward, and between them there is only white space.
func checkTokens(t *testing.T, sql string, toks []token) {
	t.Helper()
	last := 0
	for _, k := range toks {
		if k.start < last || k.end <= k.start || k.end > len(sql) {
			t.Fatalf("token %q at %d:%d after %d in a text of %d", k.text, k.start, k.end, last, len(sql))
		}
		if sql[k.start:k.end] != k.text {
			t.Fatalf("token %q stands where the text is %q", k.text, sql[k.start:k.end])
		}
		if gap := strings.ReplaceAll(sql[last:k.start], "\ufeff", ""); strings.TrimSpace(gap) != "" {
			t.Fatalf("%q was passed over", gap)
		}
		last = k.end
	}
}

func TestLex_Table(t *testing.T) {
	for _, c := range []struct{ name, sql, want string }{
		{"words", "SELECT a_1 FROM таблица", "word:SELECT | word:a_1 | word:FROM | word:таблица"},
		{"byte order mark", "\ufeffSELECT 1", "word:SELECT | number:1"},
		{"quoted names", "\"x\" `x` [x] \"a\"\"b\" `a``b` [two words]",
			"quoted:\"x\" | quoted:`x` | quoted:[x] | quoted:\"a\"\"b\" | quoted:`a``b` | quoted:[two words]"},
		{"brackets of an array", "text[] a[1] ARRAY['x'] int []",
			"word:text | punct:[ | punct:] | word:a | punct:[ | number:1 | punct:] | word:ARRAY | punct:[ | text:'x' | punct:] | word:int | punct:[ | punct:]"},
		{"a quote in a text", "'a''b' ''", "text:'a''b' | text:''"},
		{"a text with a prefix", `E'a\'b' x'00' N'y' e_'z'`, `text:E'a\'b' | text:x'00' | text:N'y' | word:e_ | text:'z'`},
		{"a backslash is a letter", `'C:\' , 'b'`, `text:'C:\' | punct:, | text:'b'`},
		{"a backslash of MySQL", `'it\'s' , 'b'`, `text:'it\'s' | punct:, | text:'b'`},
		{"params", "$1 ? ?2 :a @a a::int", "param:$1 | param:? | param:?2 | param::a | param:@a | word:a | punct::: | word:int"},
		{"a dollar in a word", "a$b", "word:a$b"},
		{"line comments", "a -- b 'c\n# d\nd", "word:a | comment:-- b 'c | comment:# d | word:d"},
		{"json operators are no comments", "a #>> b #- c", "word:a | punct:# | punct:> | punct:> | word:b | punct:# | punct:- | word:c"},
		{"comments in comments", "/* a /* b */ c */ d", "comment:/* a /* b */ c */ | word:d"},
		{"comments that do not nest", "/* a /* b */ d", "comment:/* a /* b */ | word:d"},
		{"dollar quotes", "$$ a ' $x$ ; $$ $f$ $$ $f$ b", "text:$$ a ' $x$ ; $$ | text:$f$ $$ $f$ | word:b"},
		{"numbers", "1 1.5 .5 1e-3 0xFF a.1", "number:1 | number:1.5 | number:.5 | number:1e-3 | number:0xFF | word:a | number:.1"},
		{"operators", "a<=b||c->>'d'<>1", "word:a | punct:<= | word:b | punct:|| | word:c | punct:->> | text:'d' | punct:<> | number:1"},
		{"rows of a dump", "COPY t (a) FROM stdin;\nit's\t\\N\n\\.\nSELECT 1",
			"word:COPY | word:t | punct:( | word:a | punct:) | word:FROM | word:stdin | punct:; | comment:\nit's\t\\N\n\\. | word:SELECT | number:1"},
		{"a command of psql", "\\connect it's\nSELECT 1", "comment:\\connect it's | word:SELECT | number:1"},
		{"another delimiter", "DELIMITER $$\nCREATE x; $$ y $$\nDELIMITER ;\na",
			"text:DELIMITER $$\nCREATE x; $$ y $$\nDELIMITER  | punct:; | word:a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			toks, ok := lex(c.sql)
			if !ok {
				t.Error("said to be unclosed")
			}
			// The rows of a dump begin with the end of the line before them,
			// which strings.TrimSpace would not tell from a gap.
			if got := show(toks); got != c.want {
				t.Errorf("\n got %q\nwant %q", got, c.want)
			}
			checkTokens(t, c.sql, toks)
		})
	}
}

func TestLex_UnclosedIsNotOK(t *testing.T) {
	for _, sql := range []string{
		"a 'b", `a "b`, "a `b", "a /* b", "a $$ b", "a $x$ b $y$", `E'a\'`, "COPY t FROM stdin;\n1\n",
	} {
		toks, ok := lex(sql)
		if ok {
			t.Errorf("%q is said to be closed", sql)
		}
		checkTokens(t, sql, toks)
	}
}

func statements(t *testing.T, sql string) []string {
	t.Helper()
	toks, ok := lex(sql)
	if !ok {
		t.Fatalf("%q is not closed", sql)
	}
	var out []string
	for _, s := range split(toks) {
		out = append(out, sql[s[0].start:s[len(s)-1].end])
	}
	return out
}

func wantStatements(t *testing.T, sql string, want ...string) {
	t.Helper()
	if got := statements(t, sql); strings.Join(got, "\n--\n") != strings.Join(want, "\n--\n") {
		t.Errorf("%q\n got %q\nwant %q", sql, got, want)
	}
}

func TestSplit_TriggerIsOneStatement(t *testing.T) {
	trigger := "CREATE TEMP TRIGGER x AFTER INSERT ON a BEGIN UPDATE a SET b = CASE WHEN 1 THEN 2 END; DELETE FROM c; END"
	wantStatements(t, trigger+"; SELECT 1;", trigger, "SELECT 1")
	routine := "CREATE PROCEDURE p() BEGIN IF a THEN SELECT 1; END IF; CASE b WHEN 1 THEN SELECT 2; END CASE; END"
	wantStatements(t, routine+"; SELECT 1", routine, "SELECT 1")
	// PostgreSQL's trigger has no body, and a transaction's BEGIN is no body.
	wantStatements(t, "CREATE TRIGGER x AFTER INSERT ON a EXECUTE FUNCTION f(); BEGIN; SELECT 1; COMMIT",
		"CREATE TRIGGER x AFTER INSERT ON a EXECUTE FUNCTION f()", "BEGIN", "SELECT 1", "COMMIT")
	wantStatements(t, "CREATE TABLE trigger (begin int); SELECT 1", "CREATE TABLE trigger (begin int)", "SELECT 1")
}

func TestSplit_SemicolonInTextAndDollarQuotes(t *testing.T) {
	wantStatements(t, "a ';' b; $$ c; d $$; \"e;\" -- f;\n g", "a ';' b", "$$ c; d $$", "\"e;\" -- f;\n g")
	wantStatements(t, ";; -- nothing;\n;")
}

func TestSameName_ByDialect(t *testing.T) {
	for _, c := range []struct {
		dialect, a, b string
		want          bool
	}{
		{"", "Users", "users", true},
		{SQLite, `"Users"`, "users", true},
		{SQLite, "[Users]", "`users`", true},
		{MySQL, "`Users`", "users", true},
		{MySQL, "users", "user", false},
		{Postgres, "Users", "users", true},
		{Postgres, `"users"`, "Users", true},
		{Postgres, `"Users"`, "Users", false},
		{Postgres, `"Users"`, `"Users"`, true},
		{Postgres, `"Users"`, `"users"`, false},
		{Postgres, `Auth."userId"`, `auth."userId"`, true},
		{Postgres, `auth."userId"`, `auth.userid`, false},
		{Postgres, `"a.b"`, `a.b`, false},
	} {
		if got := sameName(c.dialect, c.a, c.b); got != c.want {
			t.Errorf("sameName(%q, %s, %s) = %v", c.dialect, c.a, c.b, got)
		}
	}
}

// What the model keeps of a name is enough to compare it by, and no more.
func TestNameOf_KeepsTheQuotesThatMeanSomething(t *testing.T) {
	for _, c := range []struct{ dialect, sql, want string }{
		{Postgres, `"userId"`, `"userId"`},
		{Postgres, `"two words"`, `"two words"`},
		{Postgres, `"email"`, "email"},
		{Postgres, "userId", "userId"},
		{MySQL, "`userId`", "userId"},
		{SQLite, "[userId]", "userId"},
		{SQLite, `"a""b"`, `a"b`},
		{"", `"userId"`, "userId"},
	} {
		toks, _ := lex(c.sql)
		if got := nameOf(c.dialect, toks[0]); got != c.want {
			t.Errorf("%s in %q is kept as %s, want %s", c.sql, c.dialect, got, c.want)
		}
	}
}

func FuzzLex(f *testing.F) {
	for _, s := range []string{
		"SELECT 'a''b', \"c\" FROM [d] WHERE e = $1 -- f\n/* g */", `'it\'s'`, "$$ a $$ $x$", "a::b :c @d ?1 1.5e-3",
		"COPY t FROM stdin;\n1\n\\.\n", "DELIMITER //\nx//\nDELIMITER ;\n", "CREATE TRIGGER a BEGIN b; END;", "\ufeff\x80 #",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, sql string) {
		mysql, _ := lexFor(MySQL, sql)
		checkTokens(t, sql, mysql)
		toks, _ := lex(sql)
		checkTokens(t, sql, toks)
		last := 0
		for _, s := range split(toks) {
			if len(s) == 0 || s[0].start < last {
				t.Fatal("a statement is empty or stands before the last one")
			}
			last = s[len(s)-1].end
		}
	})
}
