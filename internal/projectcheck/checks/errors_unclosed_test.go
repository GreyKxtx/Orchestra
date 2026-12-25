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
		{"read by lines and left", inGo("bufio os", `func f() { file, err := os.OpenFile("a", 0, 0); s := bufio.NewScanner(file); for s.Scan() { use(s.Text()) } }`), []string{"unclosed os.OpenFile file"}},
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
		{"an answer read in passing", inGo("encoding/json net/http", `func f(v any) { resp, err := http.Get("a"); json.NewDecoder(resp.Body).Decode(v) }`), []string{"unclosed http.Get resp"}},
		{"an answer to a request", inGo("net/http", `func f(c *http.Client) int { req, err := http.NewRequest("GET", "a", nil); resp, err := c.Do(req); return resp.StatusCode }`), []string{"unclosed c.Do resp"}},
		{"nobody keeps the answer", inGo("net/http", `func f() { _, err := http.Get("a"); use(err) }`), []string{"unclosed http.Get"}},
		{"closed", inGo("net/http", `func f() { resp, err := http.Get("a"); defer resp.Body.Close() }`), nil},
		{"the body is given on", inGo("net/http", `func f() io.Reader { resp, err := http.Get("a"); return resp.Body }`), nil},
		{"something else that does", inGo("net/http", `func f(c C, x X) { resp, err := c.Do(x); use(resp.StatusCode) }`), nil},
		{"rows", inGo("database/sql", `func f(db *sql.DB) { rows, err := db.Query("a"); if err != nil { return }; for rows.Next() { if rows.Scan(&x) != nil { return } } }`), []string{"unclosed db.Query rows"}},
		{"rows closed", inGo("database/sql", `func f(db *sql.DB) { rows, err := db.Query("a"); defer rows.Close(); for rows.Next() {} }`), nil},
		{"a query of another kind", inGo("net/url", `func f(u U) { q, _ := u.Query("a"); use(q.Len()) }`), nil},
	})
}

func TestErrorsUnclosed_TimersAndLocks(t *testing.T) {
	testErrors(t, "errors.unclosed", []errorsCase{
		{"a ticker", inGo("time", `func f(done chan int) { t := time.NewTicker(9); for { select { case <-t.C: use(); case <-done: return } } }`), []string{"unclosed time.NewTicker t"}},
		{"stopped", inGo("time", `func f() { t := time.NewTicker(9); defer t.Stop(); <-t.C }`), nil},
		{"for as long as the program runs", inGo("time", `func f() { t := time.NewTicker(9); for range t.C { use() } }`), nil},
		{"a timer waited for", inGo("time", `func f() { t := time.NewTimer(9); <-t.C }`), nil},
		{"a lock", inGo("", `func (s *S) f() { s.mu.Lock(); s.n++ }`), []string{"unclosed s.mu.Lock"}},
		{"another lock is let go", inGo("", `func (s *S) f() { s.mu.RLock(); defer s.mu.Unlock() }`), []string{"unclosed s.mu.RLock"}},
		{"a lock let go", inGo("", `func (s *S) f() { s.mu.Lock(); defer s.mu.Unlock(); s.other.RLock(); s.other.RUnlock() }`), nil},
		{"the caller lets go", inGo("", `func (s *S) f() func() { s.mu.Lock(); return s.mu.Unlock }`), nil},
		{"a pair of functions", inGo("", `func (s *S) lockAll() { s.mu.Lock() }; func (s *S) unlockAll() { s.mu.Unlock() }`), nil},
		{"let go by what it calls", inGo("", `func (s *S) f() { s.mu.Lock(); s.finish() }; func (s *S) finish() { s.n++; s.mu.Unlock() }`), nil},
		{"locked and given back", inGo("", `func (s *S) f() *E { e := s.find(); e.Lock(); return e }`), nil},
	})
}

func TestErrorsUnclosed_ALongFunctionTakesNoLongTime(t *testing.T) {
	src := "package a\n\nimport \"os\"\n\nfunc f() {\n" + strings.Repeat("\tfile, err = os.Open(\"a\")\n", 20000) + "\tfile, err := os.Open(\"b\")\n}\n"
	start := time.Now()
	o := outcomeOf(t, registered(t, "errors.unclosed"), map[string]string{"a.go": src})
	if o.State != rules.StateDone || len(o.Unseen) > 0 || len(o.Findings) == 0 {
		t.Errorf("%s, unseen %v, %d findings", o.State, o.Unseen, len(o.Findings))
	}
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("it took %s", d)
	}
}
