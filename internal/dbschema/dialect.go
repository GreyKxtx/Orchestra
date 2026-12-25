package dbschema

import (
	"slices"
	"strings"
)

// dialectOf tells the dialect by what only one of them has, and is "" when
// nothing in the text decides. Words in comments and texts do not count.
func dialectOf(sql string) string {
	toks, _ := lex(sql)
	runs := slices.ContainsFunc(toks, executable)
	toks = code(Postgres, toks)
	said := map[string]map[string]int{SQLite: {}, Postgres: {}, MySQL: {}}
	// sure is a word no other dialect has; the rest only lean to one side.
	const sure, leans = 3, 1
	if runs {
		said[MySQL]["/*!"] = sure
	}
	begins := true
	for i, t := range toks {
		c := &cursor{toks: toks, i: i}
		say := func(dialect string, weight int) { said[dialect][strings.ToUpper(t.text)] = weight }
		// A type follows the name of its field; in "serial text" serial is the name.
		isType := i > 0 && isName(toks[i-1]) && !toks[i-1].is("COLUMN") && !toks[i-1].is("ADD") && !toks[i-1].is("EXISTS")
		switch {
		case begins && c.see("PRAGMA"), c.see("AUTOINCREMENT"), c.see("WITHOUT", "ROWID"), c.see("VIRTUAL", "TABLE"),
			c.see("INSERT", "OR"), c.see("sqlite_master"), c.see("sqlite_schema"), i > 0 && toks[i-1].text == ")" && c.see("STRICT"):
			say(SQLite, sure)
		case c.see("AUTO_INCREMENT"), c.see("ENGINE") && c.at(1, "="), c.see("ON", "DUPLICATE"), c.see("INSERT", "IGNORE"),
			isType && (c.see("UNSIGNED") || c.see("TINYINT") || c.see("MEDIUMTEXT") || c.see("LONGTEXT") || c.see("MEDIUMINT")),
			t.kind == text && len(t.text) > 9 && strings.EqualFold(t.text[:9], "DELIMITER"):
			say(MySQL, sure)
		case t.text == "::" && t.kind == punct, t.text == "[" && t.kind == punct && c.at(1, "]"), t.kind == text && t.text[0] == '$',
			c.see("CREATE", "EXTENSION"), c.see("CONCURRENTLY"), c.see("ILIKE"), c.see("plpgsql"), c.see("AS", "IDENTITY"),
			c.see("WITH", "TIME", "ZONE"), c.see("ALTER", "TABLE", "ONLY"),
			isType && (c.see("SERIAL") || c.see("BIGSERIAL") || c.see("SMALLSERIAL") || c.see("JSONB") || c.see("TIMESTAMPTZ") || c.see("BYTEA")):
			say(Postgres, sure)
		case t.kind == quoted && t.text[0] == '`':
			said[MySQL]["`"] = leans
		case t.kind == quoted && t.text[0] == '[':
			said[SQLite]["["] = leans
		}
		begins = t.kind == punct && t.text == ";"
	}
	best, most, tied := "", leans, false
	for _, dialect := range []string{SQLite, Postgres, MySQL} {
		sum := 0
		for _, weight := range said[dialect] {
			sum += weight
		}
		if sum > most {
			best, most, tied = dialect, sum, false
		} else if sum == most && best != "" {
			tied = true
		}
	}
	if tied {
		return ""
	}
	return best
}
