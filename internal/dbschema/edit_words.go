package dbschema

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// What stands in this file is put into SQL that somebody runs, and comes from a
// person or a model. Every form is one that is known: a name of plain letters, a
// type from a list, one number, one text of harmless signs. There is no list of
// what is dangerous.

var (
	plainWord = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	typeForm  = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9]*(?: +[A-Za-z]+)*?) *(?:\( *([0-9]{1,5})(?: *, *([0-9]{1,5}))? *\))?((?: +[A-Za-z]+)*)(\[\])?$`)
	plainSum  = regexp.MustCompile(`^[+-]?([0-9]{1,65})(?:\.([0-9]{1,30}))?$`)
	uuidForm  = regexp.MustCompile(`^[0-9A-Fa-f]{8}(?:-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}$`)
)

func isPlainWord(s string) bool { return plainWord.MatchString(s) }

// The words that are no names of fields without quotes. They would be with
// them; but then every query needs the quotes too.
var reserved = map[string]map[string]bool{
	Postgres: wordSet(`ALL ANALYSE ANALYZE AND ANY ARRAY AS ASC ASYMMETRIC AUTHORIZATION BINARY BOTH CASE CAST CHECK COLLATE COLLATION
		COLUMN CONCURRENTLY CONSTRAINT CREATE CROSS CURRENT_CATALOG CURRENT_DATE CURRENT_ROLE CURRENT_SCHEMA CURRENT_TIME
		CURRENT_TIMESTAMP CURRENT_USER DEFAULT DEFERRABLE DESC DISTINCT DO ELSE END EXCEPT FALSE FETCH FOR FOREIGN FREEZE FROM FULL
		GRANT GROUP HAVING ILIKE IN INITIALLY INNER INTERSECT INTO IS ISNULL JOIN LATERAL LEADING LEFT LIKE LIMIT LOCALTIME
		LOCALTIMESTAMP NATURAL NOT NOTNULL NULL OFFSET ON ONLY OR ORDER OUTER OVERLAPS PLACING PRIMARY REFERENCES RETURNING RIGHT
		SELECT SESSION_USER SIMILAR SOME SYMMETRIC SYSTEM_USER TABLE TABLESAMPLE THEN TO TRAILING TRUE UNION UNIQUE USER USING
		VARIADIC VERBOSE WHEN WHERE WINDOW WITH`),
	SQLite: wordSet(`ADD ALL ALTER AND AS ASC AUTOINCREMENT BETWEEN CASE CHECK COLLATE COMMIT CONSTRAINT CREATE CROSS CURRENT_DATE
		CURRENT_TIME CURRENT_TIMESTAMP DEFAULT DEFERRABLE DELETE DESC DISTINCT DROP ELSE ESCAPE EXCEPT EXISTS FALSE FOREIGN FROM FULL
		GROUP HAVING IN INDEX INNER INSERT INTERSECT INTO IS ISNULL JOIN LEFT LIMIT NATURAL NOT NOTHING NOTNULL NULL ON OR ORDER OUTER
		PRIMARY REFERENCES RETURNING RIGHT SELECT SET TABLE THEN TO TRANSACTION TRUE UNION UNIQUE UPDATE USING VALUES WHEN WHERE`),
	MySQL: wordSet(`ACCESSIBLE ADD ALL ALTER ANALYZE AND AS ASC ASENSITIVE BEFORE BETWEEN BIGINT BINARY BLOB BOTH BY CALL CASCADE CASE
		CHANGE CHAR CHARACTER CHECK COLLATE COLUMN CONDITION CONSTRAINT CONTINUE CONVERT CREATE CROSS CUBE CUME_DIST CURRENT_DATE
		CURRENT_TIME CURRENT_TIMESTAMP CURRENT_USER CURSOR DATABASE DATABASES DAY_HOUR DAY_MICROSECOND DAY_MINUTE DAY_SECOND DEC
		DECIMAL DECLARE DEFAULT DELAYED DELETE DENSE_RANK DESC DESCRIBE DETERMINISTIC DISTINCT DISTINCTROW DIV DOUBLE DROP DUAL EACH
		ELSE ELSEIF EMPTY ENCLOSED ESCAPED EXCEPT EXISTS EXIT EXPLAIN FALSE FETCH FIRST_VALUE FLOAT FLOAT4 FLOAT8 FOR FORCE FOREIGN
		FROM FULLTEXT FUNCTION GENERATED GET GRANT GROUP GROUPING GROUPS HAVING HIGH_PRIORITY HOUR_MICROSECOND HOUR_MINUTE HOUR_SECOND
		IF IGNORE IN INDEX INFILE INNER INOUT INSENSITIVE INSERT INT INT1 INT2 INT3 INT4 INT8 INTEGER INTERSECT INTERVAL INTO
		IO_AFTER_GTIDS IO_BEFORE_GTIDS IS ITERATE JOIN JSON_TABLE KEY KEYS KILL LAG LAST_VALUE LATERAL LEAD LEADING LEAVE LEFT LIKE
		LIMIT LINEAR LINES LOAD LOCALTIME LOCALTIMESTAMP LOCK LONG LONGBLOB LONGTEXT LOOP LOW_PRIORITY MANUAL MASTER_BIND
		MASTER_SSL_VERIFY_SERVER_CERT MATCH MAXVALUE MEDIUMBLOB MEDIUMINT MEDIUMTEXT MIDDLEINT MINUTE_MICROSECOND MINUTE_SECOND MOD
		MODIFIES NATURAL NOT NO_WRITE_TO_BINLOG NTH_VALUE NTILE NULL NUMERIC OF OFFSET ON OPTIMIZE OPTIMIZER_COSTS OPTION OPTIONALLY OR
		ORDER OUT OUTER OUTFILE OVER PARALLEL PARTITION PERCENT_RANK PRECISION PRIMARY PROCEDURE PURGE QUALIFY RANGE RANK READ READS
		READ_WRITE REAL RECURSIVE REFERENCES REGEXP RELEASE RENAME REPEAT REPLACE REQUIRE RESIGNAL RESTRICT RETURN RETURNING REVOKE
		RIGHT RLIKE ROW ROWS ROW_NUMBER SCHEMA SCHEMAS SECOND_MICROSECOND SELECT SENSITIVE SEPARATOR SET SHOW SIGNAL SMALLINT SPATIAL
		SPECIFIC SQL SQLEXCEPTION SQLSTATE SQLWARNING SQL_BIG_RESULT SQL_CALC_FOUND_ROWS SQL_SMALL_RESULT SSL STARTING STORED
		STRAIGHT_JOIN SYSTEM TABLE TABLESAMPLE TERMINATED THEN TINYBLOB TINYINT TINYTEXT TO TRAILING TRIGGER TRUE UNDO UNION UNIQUE
		UNLOCK UNSIGNED UPDATE USAGE USE USING UTC_DATE UTC_TIME UTC_TIMESTAMP VALUES VARBINARY VARCHAR VARCHARACTER VARYING VIRTUAL
		WHEN WHERE WHILE WINDOW WITH WRITE XOR YEAR_MONTH ZEROFILL`),
}

// Fields every table has already, whether it says so or not.
var ownFields = map[string]map[string]bool{
	Postgres: wordSet("CTID XMIN XMAX CMIN CMAX TABLEOID OID"),
	SQLite:   wordSet("ROWID OID _ROWID_"),
}

// isReserved asks all the dialects when it is not known which it is.
func isReserved(words map[string]map[string]bool, dialect, name string) bool {
	name = strings.ToUpper(name)
	if dialect != "" {
		return words[dialect][name]
	}
	return words[Postgres][name] || words[SQLite][name] || words[MySQL][name]
}

// newName is a name for a field: as the model writes it, and as SQL does.
type newName struct{ model, sql string }

// newName takes a name that is asked for, or says why it does not. PostgreSQL
// makes small letters of capitals without quotes; with them every query needs
// them too, so capitals are for a table that has such fields already.
func (e *editor) newName(t *Table, name string) (newName, string) {
	limit := maxName
	if e.dialect == MySQL {
		limit++
	}
	if !isPlainWord(name) || len(name) > limit || isReserved(reserved, e.dialect, name) || isReserved(ownFields, e.dialect, name) {
		return newName{}, RefuseBadName
	}
	if e.dialect == Postgres && strings.ToLower(name) != name && !slices.ContainsFunc(t.Columns, func(c Column) bool {
		return strings.HasPrefix(c.Name, `"`) && isPlainWord(unquote(c.Name))
	}) {
		return newName{}, RefuseCapitals
	}
	sql, code := e.quoted(name)
	if code != "" {
		return newName{}, code
	}
	return newName{nameOf(e.dialect, token{kind: quoted, text: `"` + name + `"`}), sql}, ""
}

// quote is a name of the model as SQL writes it; code says why that cannot be
// told. The model leaves out the quotes that change nothing for a name, and
// with them it stands for the same whatever words the server has.
func (e *editor) quote(name string) (sql, code string) {
	if e.dialect == Postgres {
		if !strings.HasPrefix(name, `"`) {
			for _, r := range name {
				if r >= utf8.RuneSelf && unicode.ToLower(r) != r {
					return "", RefuseBadName // the encoding of the server says whether it is made small
				}
			}
			return e.quoted(strings.ToLower(name))
		}
		name = unquote(name)
	}
	return e.quoted(name)
}

func (e *editor) quoted(name string) (sql, code string) {
	switch {
	case name == "", wasCut(name), strings.ContainsAny(name, "\"`'[]\\;"), strings.Contains(name, "--"), strings.Contains(name, "/*"),
		strings.Contains(name, "${"), strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }), !utf8.ValidString(name):
		return "", RefuseBadName
	case e.dialect == Postgres && len(name) > maxName:
		return "", RefuseBadName
	case e.dialect == MySQL:
		return "`" + name + "`", ""
	case e.dialect != "":
		return `"` + name + `"`, ""
	case !isPlainWord(name) || isReserved(reserved, "", name):
		return "", RefuseDialect // each has quotes of its own
	}
	return name, ""
}

// tableName is the table as SQL writes it, with its schema where it has one or
// where the author wrote it.
func (e *editor) tableName(t *Table) (sql, code string) {
	schema, last := cutSchema(t.Name)
	if schema != "" && e.dialect != Postgres && e.dialect != MySQL {
		return "", RefuseSettings // which file it is in is said by whoever opens it
	}
	if last, code = e.quote(last); code != "" {
		return "", code
	}
	if schema == "" && e.dialect == Postgres {
		if c := (cursor{toks: e.source(t.At)}); c.see("public") && c.at(1, ".") || c.peek().text == `"public"` && c.at(1, ".") {
			schema = "public"
		}
	}
	if schema == "" {
		return last, ""
	}
	if schema, code = e.quote(schema); code != "" {
		return "", code
	}
	return schema + "." + last, ""
}

// valueKind is what a default is.
type valueKind int

const (
	isNull valueKind = iota
	isBool
	isNumber
	isText
	isNow // the time when a row is put in
)

type value struct {
	kind       valueKind
	sql        string
	whole, cut string // the digits of a number before its point and after it
	minus      bool
	text       string // what a text says
	digits     int    // of the seconds of a time
}

// nowForm is all the ways to say now that are taken.
var nowForm = regexp.MustCompile(`^(?i)(?:now\(\)|current_timestamp(?:\(([1-6])\))?)$`)

// maxText is how long the text of a default may be.
const maxText = 1000

// readDefault reads a value that stands by itself: NULL, TRUE, FALSE, a number
// a text of signs that mean nothing to any server, nor to a tool that cuts a file
// into statements or puts values into it, or the time now.
func readDefault(sql string) (value, bool) {
	sql = strings.Trim(sql, " ")
	switch strings.ToUpper(sql) {
	case "NULL":
		return value{kind: isNull, sql: sql}, true
	case "TRUE", "FALSE":
		return value{kind: isBool, sql: sql}, true
	}
	if m := plainSum.FindStringSubmatch(sql); m != nil {
		return value{kind: isNumber, sql: sql, whole: strings.TrimLeft(m[1], "0"), cut: m[2], minus: sql[0] == '-'}, true
	}
	if m := nowForm.FindStringSubmatch(sql); m != nil {
		n, _ := strconv.Atoi(m[1])
		return value{kind: isNow, sql: sql, digits: n}, true
	}
	if len(sql) < 2 || len(sql) > maxText || sql[0] != '\'' || sql[len(sql)-1] != '\'' {
		return value{}, false
	}
	in := sql[1 : len(sql)-1]
	said := strings.ReplaceAll(in, "''", "\x00")
	for _, r := range said {
		if r != 0 && !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(` _-.,:/+@#%&*=<>()[]{}!?|"^~`, r) || r == utf8.RuneError {
			return value{}, false
		}
	}
	if strings.ContainsRune(in, 0) || strings.Contains(in, "--") || strings.Contains(in, "/*") || strings.Contains(in, "*/") ||
		strings.Contains(in, "{{") || strings.Contains(in, "}}") {
		return value{}, false
	}
	return value{kind: isText, sql: sql, text: strings.ReplaceAll(said, "\x00", "'")}, true
}

// typeClass is what a server takes for a default of a type.
type typeClass int

const (
	classInt   typeClass = iota
	classFloat           // any number
	classExact           // so many digits
	classText
	classBool
	classDate
	classClock  // a time of day
	classStamp  // a date with a time and no zone
	classMoment // one with a zone: what a text means depends on the settings
	classUUID
	classJSON
	classLong // MySQL: a text that has no default
	classNone // of the defaults only NULL is known
	classEnum // PostgreSQL: a list of words the project has made
)

// typeOf is one of the types that are known.
type typeOf struct {
	class typeClass
	bits  int // of a whole number, with its sign
	// How many numbers may stand in brackets after it, and the most the first
	// of them may be.
	least, most, limit int
}

type fieldType struct {
	typeOf
	sql      string
	args     []int
	unsigned bool
	list     bool // PostgreSQL's x[]
}

var (
	integers = map[string]int{"smallint": 16, "integer": 32, "int": 32, "bigint": 64}

	// typesOf is the types by dialect, in small letters.
	typesOf = map[string]map[string]typeOf{
		Postgres: types(map[string]typeOf{
			"int2": {class: classInt, bits: 16}, "int4": {class: classInt, bits: 32}, "int8": {class: classInt, bits: 64},
			"real": {class: classFloat}, "float4": {class: classFloat}, "float8": {class: classFloat}, "double precision": {class: classFloat},
			"numeric": {class: classExact, most: 2, limit: 1000}, "decimal": {class: classExact, most: 2, limit: 1000},
			"text": {class: classText}, "varchar": {class: classText, most: 1, limit: 10485760}, "character varying": {class: classText, most: 1, limit: 10485760},
			"char": {class: classText, most: 1, limit: 10485760}, "character": {class: classText, most: 1, limit: 10485760},
			"bool": {class: classBool}, "boolean": {class: classBool}, "date": {class: classDate},
			"time": {class: classClock, most: 1, limit: 6}, "time without time zone": {class: classClock, most: 1, limit: 6},
			"timestamp": {class: classStamp, most: 1, limit: 6}, "timestamp without time zone": {class: classStamp, most: 1, limit: 6},
			"timestamptz": {class: classMoment, most: 1, limit: 6}, "timestamp with time zone": {class: classMoment, most: 1, limit: 6},
			"uuid": {class: classUUID}, "json": {class: classJSON}, "jsonb": {class: classJSON},
			"bytea": {class: classNone}, "interval": {class: classNone}, "inet": {class: classNone}, "cidr": {class: classNone},
		}),
		SQLite: types(map[string]typeOf{
			// It keeps any whole number whatever the type says.
			"smallint": {class: classInt, bits: 64}, "int": {class: classInt, bits: 64}, "integer": {class: classInt, bits: 64},
			"real": {class: classFloat}, "double": {class: classFloat}, "double precision": {class: classFloat}, "float": {class: classFloat},
			"numeric": {class: classExact, most: 2, limit: 1000}, "decimal": {class: classExact, most: 2, limit: 1000},
			"text": {class: classText}, "clob": {class: classText}, "varchar": {class: classText, most: 1, limit: 99999}, "char": {class: classText, most: 1, limit: 99999},
			"bool": {class: classBool}, "boolean": {class: classBool}, "date": {class: classDate}, "time": {class: classClock},
			"datetime": {class: classStamp}, "timestamp": {class: classStamp}, "json": {class: classJSON}, "blob": {class: classNone},
		}),
		MySQL: types(map[string]typeOf{
			"tinyint": {class: classInt, bits: 8, most: 1, limit: 255}, "mediumint": {class: classInt, bits: 24, most: 1, limit: 255},
			"smallint": {class: classInt, bits: 16, most: 1, limit: 255}, "int": {class: classInt, bits: 32, most: 1, limit: 255},
			"integer": {class: classInt, bits: 32, most: 1, limit: 255}, "bigint": {class: classInt, bits: 64, most: 1, limit: 255},
			"float": {class: classFloat}, "double": {class: classFloat}, "double precision": {class: classFloat},
			"numeric": {class: classExact, most: 2, limit: 65}, "decimal": {class: classExact, most: 2, limit: 65},
			// What fits into a row depends on the letters; this much does with any.
			"varchar": {class: classText, least: 1, most: 1, limit: 16383}, "char": {class: classText, most: 1, limit: 255},
			"tinytext": {class: classLong}, "text": {class: classLong}, "mediumtext": {class: classLong}, "longtext": {class: classLong},
			"tinyblob": {class: classLong}, "blob": {class: classLong}, "mediumblob": {class: classLong}, "longblob": {class: classLong}, "json": {class: classLong},
			"binary": {class: classNone, most: 1, limit: 255}, "varbinary": {class: classNone, least: 1, most: 1, limit: 65000},
			"bool": {class: classBool}, "boolean": {class: classBool}, "date": {class: classDate}, "time": {class: classClock, most: 1, limit: 6},
			"datetime": {class: classStamp, most: 1, limit: 6}, "timestamp": {class: classMoment, most: 1, limit: 6},
		}),
		// What all of them have, with what none of them refuses.
		"": types(map[string]typeOf{
			"real": {class: classFloat}, "double precision": {class: classFloat},
			"numeric": {class: classExact, most: 2, limit: 65}, "decimal": {class: classExact, most: 2, limit: 65},
			"varchar": {class: classText, least: 1, most: 1, limit: 16383}, "char": {class: classText, most: 1, limit: 255},
			"text": {class: classLong}, "boolean": {class: classBool}, "date": {class: classDate},
		}),
	}

	// strictTypes is those of a STRICT table of SQLite.
	strictTypes = map[string]typeOf{
		"int": {class: classInt, bits: 64}, "integer": {class: classInt, bits: 64}, "real": {class: classFloat},
		"text": {class: classText}, "blob": {class: classNone}, "any": {class: classNone},
	}
)

// types puts the whole numbers to a list that has none of its own.
func types(list map[string]typeOf) map[string]typeOf {
	for name, bits := range integers {
		if _, ok := list[name]; !ok {
			list[name] = typeOf{class: classInt, bits: bits}
		}
	}
	return list
}

// readType reads a type of the list of the dialect; one of the project's own, or
// one that makes more than a field, is none.
func readType(dialect string, strict bool, sql string) (fieldType, bool) {
	m := typeForm.FindStringSubmatch(strings.Trim(sql, " "))
	if m == nil {
		return fieldType{}, false
	}
	before, after := strings.Fields(m[1]), strings.Fields(m[4])
	if m[2] == "" { // the words are all of one part
		before, after = slices.Concat(before, after), nil
	}
	out := fieldType{list: m[5] != ""}
	words := slices.Concat(before, after)
	if last := len(words) - 1; dialect == MySQL && last > 0 && strings.EqualFold(words[last], "unsigned") {
		words, out.unsigned = words[:last], true
	}
	list := typesOf[dialect]
	if strict && dialect == SQLite {
		list = strictTypes
	}
	known, ok := list[strings.ToLower(strings.Join(words, " "))]
	if !ok || out.list && dialect != Postgres || out.unsigned && known.class != classInt && known.class != classExact && known.class != classFloat {
		return fieldType{}, false
	}
	// "character varying(9)", "timestamp(3) with time zone", "int(11) unsigned":
	// the brackets stand behind the name of the type and before what is said of it.
	if m[2] != "" && len(before) > 1 && !strings.EqualFold(strings.Join(before, " "), "character varying") {
		return fieldType{}, false
	}
	if len(after) > 0 && !(out.unsigned && len(after) == 1) && !strings.EqualFold(before[0], "timestamp") && !strings.EqualFold(before[0], "time") {
		return fieldType{}, false
	}
	out.typeOf = known
	for _, arg := range m[2:4] {
		if arg != "" {
			n, _ := strconv.Atoi(arg)
			out.args = append(out.args, n)
		}
	}
	if len(out.args) < known.least || len(out.args) > known.most {
		return fieldType{}, false
	}
	if len(out.args) > 0 {
		first := out.args[0]
		if first > known.limit || first == 0 && known.class != classClock && known.class != classStamp && known.class != classMoment {
			return fieldType{}, false
		}
	}
	if len(out.args) == 2 && (out.args[1] > out.args[0] || dialect != Postgres && out.args[1] > 30) {
		return fieldType{}, false
	}
	out.sql = strings.Join(before, " ")
	for i, n := range out.args {
		out.sql += string("(,"[i]) + strconv.Itoa(n)
	}
	if len(out.args) > 0 {
		out.sql += ")"
	}
	if len(after) > 0 {
		out.sql += " " + strings.Join(after, " ")
	}
	if out.list {
		out.sql += "[]"
	}
	return out, true
}

// takes reports whether every server of the dialect takes the value for a field
// of the type, and keeps it as it is written.
func (t *fieldType) takes(dialect string, v value) bool {
	if v.kind == isNull {
		return true
	}
	if t.list {
		return v.kind == isText && v.text == "{}"
	}
	if v.kind == isNow {
		called := strings.HasPrefix(strings.ToLower(v.sql), "now")
		switch dialect {
		case Postgres:
			return (t.class == classStamp || t.class == classMoment) && v.digits == 0
		case MySQL: // it takes only as many digits as the type has
			return (t.class == classStamp || t.class == classMoment) && !called && v.digits == cmp.Or(slices.Concat(t.args, []int{0})...)
		}
		return false
	}
	switch t.class {
	case classInt:
		return v.kind == isNumber && v.cut == "" && fitsBits(v, t.bits, t.unsigned)
	case classFloat:
		return v.kind == isNumber && len(v.whole) <= 30 && !(t.unsigned && v.minus)
	case classExact:
		whole, cut := 0, 0
		switch {
		case len(t.args) > 0:
			whole = t.args[0]
			if len(t.args) > 1 {
				whole, cut = whole-t.args[1], t.args[1]
			}
		case dialect == Postgres:
			whole, cut = 1000, 1000
		default:
			whole = 10
		}
		return v.kind == isNumber && len(v.whole) <= whole && len(v.cut) <= cut && !(t.unsigned && v.minus)
	case classText:
		length := maxText
		if len(t.args) > 0 {
			length = t.args[0]
		} else if name, _, _ := strings.Cut(strings.ToLower(t.sql), " "); name == "char" || t.sql != "" && strings.EqualFold(t.sql, "character") {
			length = 1
		}
		return v.kind == isText && utf8.RuneCountInString(v.text) <= length
	case classBool:
		return v.kind == isBool || v.kind == isNumber && dialect != Postgres && dialect != "" && (v.sql == "0" || v.sql == "1")
	case classUUID:
		return v.kind == isText && uuidForm.MatchString(v.text)
	case classJSON:
		return v.kind == isText && json.Valid([]byte(v.text))
	}
	if v.kind != isText {
		return false
	}
	switch t.class {
	case classDate:
		return isTime(v.text, "2006-01-02")
	case classClock:
		return isTime(v.text, "15:04:05") || isTime(v.text, "15:04")
	case classStamp:
		return isTime(v.text, "2006-01-02 15:04:05")
	case classMoment:
		return dialect == Postgres && (isTime(v.text, "2006-01-02 15:04:05Z07:00") || isTime(v.text, "2006-01-02 15:04:05-07"))
	}
	return false
}

func isTime(s, layout string) bool {
	t, err := time.Parse(layout, s)
	return err == nil && (t.Year() >= 1000 || !strings.HasPrefix(layout, "2006")) && !strings.Contains(s, ".")
}

// typeOfServer is a type PostgreSQL has by itself: a type of that name that the
// project makes is only found with its schema before it. The first line cannot
// be the name of one without quotes.
var typeOfServer = wordSet(`BETWEEN BIT COALESCE DEC EXISTS EXTRACT FLOAT GREATEST GROUPING INOUT INTERVAL LEAST NATIONAL NCHAR NONE NULLIF OUT OVERLAY POSITION PRECISION ROW SETOF SUBSTRING TREAT TRIM VALUES
	ACLITEM BOX BPCHAR CID CIDR CIRCLE CSTRING GTSVECTOR INET INTERNAL JSONPATH LINE LSEG MACADDR MACADDR8 MONEY NAME OID OPAQUE PATH POINT POLYGON RECORD REFCURSOR REGCLASS REGCOLLATION REGCONFIG
	REGDICTIONARY REGNAMESPACE REGOPER REGOPERATOR REGPROC REGPROCEDURE REGROLE REGTYPE TID TIMETZ TRIGGER TSQUERY TSVECTOR UNKNOWN VARBIT VOID XID XID8 XML
	INT4RANGE INT8RANGE NUMRANGE TSRANGE TSTZRANGE DATERANGE INT4MULTIRANGE INT8MULTIRANGE NUMMULTIRANGE TSMULTIRANGE TSTZMULTIRANGE DATEMULTIRANGE ANYELEMENT ANYARRAY ANYENUM ANYRANGE`)

// typeOfProject reads a type that the migrations make: of PostgreSQL's enums
// one that is found by its name alone, or in the schema public.
func (e *editor) typeOfProject(sql string) (fieldType, bool) {
	name := strings.ToLower(strings.Trim(sql, " "))
	bare := strings.TrimPrefix(name, "public.")
	if e.dialect != Postgres || !e.facts.enums[bare] || !isPlainWord(bare) || isReserved(reserved, Postgres, bare) ||
		typeOfServer[strings.ToUpper(bare)] || strings.HasPrefix(bare, "pg_") {
		return fieldType{}, false
	}
	if _, known := typesOf[Postgres][bare]; known {
		return fieldType{}, false
	}
	return fieldType{typeOf: typeOf{class: classEnum}, sql: name}, true
}

// whyNoType is why a type is not taken: another server may have it.
func (e *editor) whyNoType(sql string) string {
	if e.dialect == "" && e.anyServer(sql, func(string, *fieldType) bool { return true }) {
		return RefuseDialect
	}
	return RefuseBadType
}

// whyNoDefault is why a default is not taken for a type, nil when there is
// none and NOT NULL asks for one.
func (e *editor) whyNoDefault(t *fieldType, v *value) string {
	takes := func(dialect string, t *fieldType) bool {
		if v == nil {
			return t.class != classLong && t.class != classNone
		}
		return t.takes(dialect, *v)
	}
	switch {
	case v != nil && v.kind == isNow && e.dialect == SQLite && (t.class == classStamp || t.class == classDate || t.class == classClock || t.class == classText):
		return RefuseDefaultMoves
	case e.dialect == "" && (v != nil || t.class == classLong) && e.anyServer(t.sql, takes):
		return RefuseDialect
	case t.class == classLong, t.class == classNone, t.class == classEnum:
		return RefuseNoDefault
	case v == nil:
		return RefuseNeedsDefault
	}
	return RefuseDefaultType
}

func (e *editor) anyServer(sql string, is func(dialect string, t *fieldType) bool) bool {
	return slices.ContainsFunc([]string{SQLite, Postgres, MySQL}, func(dialect string) bool {
		t, ok := readType(dialect, false, sql)
		return ok && is(dialect, &t)
	})
}

// fitsBits reports whether a whole number fits into so many bits.
func fitsBits(v value, bits int, unsigned bool) bool {
	digits := v.whole
	if digits == "" {
		digits = "0"
	}
	if unsigned {
		_, err := strconv.ParseUint(digits, 10, bits)
		return err == nil && !v.minus
	}
	if v.minus {
		digits = "-" + digits
	}
	_, err := strconv.ParseInt(digits, 10, bits)
	return err == nil
}
