package checks

import (
	"strings"
	"testing"
	"time"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func TestErrorsUnclosed_Files(t *testing.T) {
	testErrors(t, "errors.unclosed", []errorsCase{
		{"a file", inGo("os", `func f() { file, err := os.Open("a"); if err != nil { return }; use(file.Name()) }`), []string{"unclosed os.Open file"}},
		{"read and left", inGo("io os", `func f() ([]byte, error) { file, err := os.Open("a"); if err != nil { return nil, err }; return io.ReadAll(file) }`), []string{"unclosed os.Open file"}},
		{"read by lines and left", inGo("bufio os", `func f() { file, err := os.OpenFile("a", 0, 0); use(err); s := bufio.NewScanner(file); for s.Scan() { use(s.Text()) } }`), []string{"unclosed os.OpenFile file"}},
		{"nobody keeps it", inGo("os", `func f() error { _, err := os.Create("a"); return err }`), []string{"unclosed os.Create"}},
		{"closed", inGo("os", `func f() { file, err := os.Open("a"); defer file.Close() }`), nil},
		{"closed in a closure", inGo("os", `func f() { file, err := os.Open("a"); defer func() { file.Close() }() }`), nil},
		{"somebody is told how to close it", inGo("os", `func f() { file, err := os.Open("a"); cleanup(file.Close) }`), nil},
		{"given back", inGo("os", `func f() (*os.File, error) { file, err := os.Open("a"); return file, err }`), nil},
		{"given back by its name", inGo("os", `func f() (file *os.File, err error) { file, err = os.Open("a"); return }`), nil},
		{"put in a field", inGo("os", `func f(s *S) { file, err := os.Open("a"); s.file = file; s.other, _ = os.Open("b") }`), nil},
		{"put in a literal", inGo("os", `func f() { file, err := os.Open("a"); use(S{file: file}) }`), nil},
		{"given on", inGo("os", `func f() { file, err := os.Open("a"); use(file) }`), nil},
		{"given on in a reader", inGo("bufio os", `func f() *bufio.Reader { file, err := os.Open("a"); r := bufio.NewReader(file); return r }`), nil},
		{"a variable of the package", inGo("os", `var file *os.File; func f() { file, _ = os.Open("a") }`), nil},
		{"open until the program ends", map[string]string{"a.go": "package main\n\nimport \"os\"\n\nfunc main() { file, err := os.Open(\"a\"); println(file.Name()) }\n"}, nil},
	})
}

func TestErrorsUnclosed_AnswersAndRows(t *testing.T) {
	testErrors(t, "errors.unclosed", []errorsCase{
		{"an answer", inGo("io net/http", `func f() { resp, err := http.Get("a"); if err != nil { return }; io.ReadAll(resp.Body) }`), []string{"unclosed http.Get resp"}},
		{"an answer read in passing", inGo("encoding/json net/http", `func f(v any) { resp, err := http.Get("a"); use(err); json.NewDecoder(resp.Body).Decode(v) }`), []string{"unclosed http.Get resp"}},
		{"an answer to a request", inGo("net/http", `func f(c *http.Client) int { req, err := http.NewRequest("GET", "a", nil); use(err); resp, err := c.Do(req); use(err); return resp.StatusCode }`), []string{"unclosed c.Do resp"}},
		{"nobody keeps the answer", inGo("net/http", `func f() { _, err := http.Get("a"); use(err) }`), []string{"unclosed http.Get"}},
		{"closed", inGo("net/http", `func f() { resp, err := http.Get("a"); defer resp.Body.Close() }`), nil},
		{"the body is given on", inGo("net/http", `func f() io.Reader { resp, err := http.Get("a"); return resp.Body }`), nil},
		{"something else that does", inGo("net/http", `func f(c C, x X) { resp, err := c.Do(x); use(resp.StatusCode) }`), nil},
		{"rows", inGo("database/sql", `func f(db *sql.DB) { rows, err := db.Query("a"); if err != nil { return }; for rows.Next() { if rows.Scan(&x) != nil { return } } }`), []string{"unclosed db.Query rows"}},
		{"rows closed", inGo("database/sql", `func f(db *sql.DB) { rows, err := db.Query("a"); defer rows.Close(); for rows.Next() {} }`), nil},
		{"rows of a statement written out", inGo("", `func f(c Conn) { rows, err := c.Query("SELECT a FROM b"); use(err); for rows.Next() {} }`), []string{"unclosed c.Query rows"}},
		{"rows by the declaration", inGo("", `func (c *C) Query(a string) (*Rows, error) { return nil, failed }; func f(c *C) { rows, err := c.Query("a"); use(err); for rows.Next() {} }`), []string{"unclosed c.Query rows"}},
		{"rows by the declaration, of the driver", inGo("database/sql/driver", `func (s *S) QueryContext(a []int) (driver.Rows, error) { return nil, failed }; func (s *S) f() { rows, err := s.QueryContext(a); use(err); for rows.Next() {} }`), []string{"unclosed s.QueryContext rows"}},
		{"rows by their name alone", inGo("", `func f(x X) { rows, ok := x.Query("a"); use(ok); for rows.Next() {} }`), nil},
		{"another declaration", inGo("database/sql", `func (x *X) Query(a string) (*Rows, bool) { return nil, false }; func f(x *X) { rows, ok := x.Query("a"); use(ok); for rows.Next() {} }`), nil},
		{"of another package", inGo("database/sql example.com/index", `func f(x *index.Index) { rows, ok := x.Query("a"); use(ok); for rows.Next() {} }`), nil},
		{"a field of another package's type", inGo("database/sql example.com/index", `type S struct { x *index.Index; db *sql.DB }; func (s *S) f() { rows, ok := s.x.Query("a"); use(ok); for rows.Next() {} }`), nil},
		{"a field in a field", inGo("database/sql example.com/index", `type T struct { x index.Index }; type S struct { in *T; db *sql.DB }; func f(s S) { rows, ok := s.in.x.Query("a"); use(ok); for rows.Next() {} }`), nil},
		{"a field of a type declared here", inGo("database/sql", `type X struct { db *sql.DB }; func (x *X) Query(a string) (*Rows, bool) { return nil, false }; type S struct { x *X }; func (s *S) f() { rows, ok := s.x.Query("a"); use(ok); for rows.Next() {} }`), nil},
		{"a field that is the database", inGo("database/sql", `type S struct { n int; db *sql.DB }; func (s *S) f() { rows, err := s.db.Query(q); use(err); for rows.Next() {} }`), []string{"unclosed s.db.Query rows"}},
		{"a field of a file with a database", inGo("database/sql", `func (s *S) f() { rows, err := s.db.Query(q); use(err); for rows.Next() {} }`), []string{"unclosed s.db.Query rows"}},
		{"a query of another kind", inGo("net/url", `func f(u U) { q, _ := u.Query("a"); use(q.Len()) }`), nil},
	})
}

func TestErrorsUnclosed_Locks(t *testing.T) {
	testErrors(t, "errors.unclosed", []errorsCase{
		{"a lock", inGo("", `func (s *S) f() { s.mu.Lock(); s.n++ }`), []string{"unclosed s.mu.Lock"}},
		{"another lock is let go", inGo("", `func (s *S) f() { s.mu.RLock(); defer s.mu.Unlock() }`), []string{"unclosed s.mu.RLock"}},
		{"a lock let go", inGo("", `func (s *S) f() { s.mu.Lock(); defer s.mu.Unlock(); s.other.RLock(); s.other.RUnlock() }`), nil},
		{"the caller lets go", inGo("", `func (s *S) f() func() { s.mu.Lock(); return s.mu.Unlock }`), nil},
		{"a pair of functions", inGo("", `func (s *S) lockAll() { s.mu.Lock() }; func (s *S) unlockAll() { s.mu.Unlock() }`), nil},
		{"let go by what it calls", inGo("", `func (s *S) f() { s.mu.Lock(); s.finish() }; func (s *S) finish() { s.n++; s.mu.Unlock() }`), nil},
		{"locked and given back", inGo("", `func (s *S) f() *E { e := s.find(); e.Lock(); return e }`), nil},
	})
}

// Which Go a module asks for decides about timers, and one file does not tell.
func TestErrorsUnclosed_TimersAreNotLookedAt(t *testing.T) {
	testErrors(t, "errors.unclosed", []errorsCase{
		{"a ticker", inGo("time", `func f(done chan int) { t := time.NewTicker(9); select { case <-t.C: use(); case <-done: } }`), nil},
	})
	if c := registered(t, "errors.unclosed"); !strings.Contains(c.Trial, "timers and tickers are not looked at") {
		t.Errorf("Trial does not say so: %q", c.Trial)
	}
}

func TestErrorsUnclosed_ALongFunctionTakesNoLongTime(t *testing.T) {
	src := "package a\n\nimport \"os\"\n\nfunc f() {\n" + strings.Repeat("\tfile, e = os.Open(\"a\")\n", 10000) + "\tfile, e := os.Open(\"b\")\n}\n"
	start := time.Now()
	o := outcomeOf(t, registered(t, "errors.unclosed"), map[string]string{"a.go": src})
	if o.State != rules.StateDone || len(o.Unseen) > 0 || len(o.Findings) == 0 {
		t.Errorf("%s, unseen %v, %d findings", o.State, o.Unseen, len(o.Findings))
	}
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("it took %s", d)
	}
}
