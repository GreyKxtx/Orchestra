package depreports

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Names and numbers are made up here, piece by piece: a list of libraries with
// holes, even of none that exist, has no place in the repository.
var (
	lib   = "example." + "test/lib"
	other = "example." + "test/other"
	app   = "example." + "test/app"
	hole  = func(n int) string { return fmt.Sprintf("GO-%d-%04d", 1900, n) }
	ghsa  = func(s string) string { return "GH" + "SA-" + s }
)

type m = map[string]any

func stream(messages ...any) string {
	var out strings.Builder
	for _, one := range messages {
		b, err := json.MarshalIndent(one, "", "  ")
		if err != nil {
			panic(err)
		}
		out.Write(append(b, '\n'))
	}
	return out.String()
}

func config(level string) m {
	return m{"config": m{"protocol_version": "v1.0.0", "scanner_name": "govulncheck", "scan_level": level, "scan_mode": "source"}}
}

func frame(module, version, function, file string, line int) m {
	f := m{"module": module, "package": module + "/x"}
	if version != "" {
		f["version"] = version
	}
	if function != "" {
		f["function"] = function
	}
	if file != "" {
		f["position"] = m{"filename": file, "line": line}
	}
	return f
}

func finding(id, fixed string, trace ...m) m {
	return m{"finding": m{"osv": id, "fixed_version": fixed, "trace": trace}}
}

func TestGovulncheck_FoundAndClean(t *testing.T) {
	got, err := Govulncheck(strings.NewReader(stream(config("symbol"), m{"progress": m{"message": "x"}},
		m{"osv": m{"id": hole(1), "details": "text"}}, m{"osv": m{"id": hole(9)}}, m{"news": m{}},
		finding(hole(1), "v1.2.0", frame(lib, "v1.1.0", "", "", 0)),
		finding(hole(1), "v1.2.0", frame(lib, "v1.1.0", "Parse", "parse.go", 7), frame(other, "v0.1.0", "Do", "do.go", 3),
			frame(app, "", "run", "cmd/run.go", 12), frame(app, "", "main", "main.go", 5)))))
	want := []Vuln{{ID: hole(1), Dep: lib, Version: "v1.1.0", Fixed: "v1.2.0", Called: true, Places: []string{app + "/cmd/run.go:12"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v", got, err)
	}
	got, err = Govulncheck(strings.NewReader(stream(config("symbol"), m{"osv": m{"id": hole(9)}})))
	if err != nil || len(got) != 0 {
		t.Errorf("clean: %+v, %v", got, err)
	}
}

func TestGovulncheck_OneVulnerabilityOnce(t *testing.T) {
	messages := []any{config("symbol"),
		finding(hole(2), "", frame(other, "v0.3.0", "", "", 0)),
		finding(hole(1), "v1.2.0", frame(lib, "v1.1.0", "", "", 0)),
	}
	for i := range 5 {
		messages = append(messages, finding(hole(1), "v1.2.0", frame(lib, "v1.1.0", "Parse", "parse.go", 7), frame(app, "", "f", "f.go", 10+i)))
	}
	messages = append(messages, messages[len(messages)-1])
	got, err := Govulncheck(strings.NewReader(stream(messages...)))
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	if v := got[0]; v.ID != hole(1) || !v.Called || len(v.Places) != 5 {
		t.Errorf("%+v", v)
	}
	// Not called: nothing in the project leads to it.
	if want := (Vuln{ID: hole(2), Dep: other, Version: "v0.3.0"}); !reflect.DeepEqual(got[1], want) {
		t.Errorf("%+v", got[1])
	}
}

// A scan that did not look at calls cannot say that nothing is called.
func TestGovulncheck_ScanWithoutCallsIsAnError(t *testing.T) {
	if got, err := Govulncheck(strings.NewReader(stream(config("module")))); err == nil {
		t.Errorf("%+v", got)
	}
}

func advisory(id, dep string) m {
	return m{"source": 1, "name": dep, "dependency": dep, "title": "a hole", "url": "https://host.example/advisories/" + id, "severity": "high", "range": "<2.0.0"}
}

func npm7(vulns m) string {
	return stream(m{"auditReportVersion": 2, "vulnerabilities": vulns, "metadata": m{"vulnerabilities": m{"high": len(vulns), "total": len(vulns)}}})
}

func TestNPMAudit_BothFormats(t *testing.T) {
	got, err := NPMAudit([]byte(npm7(m{
		"made-lib": m{"name": "made-lib", "via": []any{advisory(ghsa("aaaa"), "made-lib"), advisory(ghsa("bbbb"), "made-lib")},
			"nodes": []any{"node_modules/made-lib", "node_modules/x/node_modules/made-lib"}, "fixAvailable": m{"name": "made-lib", "version": "2.0.0", "isSemVerMajor": true}},
		"made-top": m{"name": "made-top", "via": []any{"made-lib"}, "nodes": []any{"node_modules/made-top"}, "fixAvailable": true},
	})))
	places := []string{"node_modules/made-lib", "node_modules/x/node_modules/made-lib"}
	want := []Vuln{{ID: ghsa("aaaa"), Dep: "made-lib", Fixed: "2.0.0", Places: places}, {ID: ghsa("bbbb"), Dep: "made-lib", Fixed: "2.0.0", Places: places}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("new: %+v, %v", got, err)
	}

	old := func(patched string) string {
		return stream(m{"actions": []any{}, "metadata": m{"vulnerabilities": m{"high": 1}}, "advisories": m{"77": m{
			"id": 77, "module_name": "made-lib", "patched_versions": patched, "vulnerable_versions": "<2.0.0", "url": "https://host.example/advisories/" + ghsa("aaaa"),
			"findings": []any{m{"version": "1.0.0", "paths": []any{"made-lib", "made-top>made-lib"}}, m{"version": "1.5.0", "paths": []any{"z>made-lib"}}}}}})
	}
	got, err = NPMAudit([]byte(old(">=2.0.0")))
	want = []Vuln{
		{ID: ghsa("aaaa"), Dep: "made-lib", Version: "1.0.0", Fixed: "2.0.0", Places: []string{"made-lib", "made-top>made-lib"}},
		{ID: ghsa("aaaa"), Dep: "made-lib", Version: "1.5.0", Fixed: "2.0.0", Places: []string{"z>made-lib"}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("old: %+v, %v", got, err)
	}
	if got, err = NPMAudit([]byte(old("<0.0.0"))); err != nil || len(got) == 0 || got[0].Fixed != "" {
		t.Errorf("no fix: %+v, %v", got, err)
	}

	for name, clean := range map[string]string{
		"new": npm7(m{}),
		"old": stream(m{"actions": []any{}, "advisories": m{}, "metadata": m{"vulnerabilities": m{"high": 0}}}),
	} {
		if got, err := NPMAudit([]byte(clean)); err != nil || len(got) != 0 {
			t.Errorf("clean, %s: %+v, %v", name, got, err)
		}
	}
	// The fix of the library it came with is not a version of the library itself.
	got, err = NPMAudit([]byte(npm7(m{"made-lib": m{"via": []any{advisory(ghsa("aaaa"), "made-lib")}, "fixAvailable": m{"name": "made-top", "version": "9.0.0"}}})))
	if err != nil || len(got) == 0 || got[0].Fixed != "" {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestGoList_FoundAndClean(t *testing.T) {
	when := time.Date(2020, 2, 3, 4, 5, 6, 0, time.UTC)
	main := m{"Path": app, "Main": true}
	got, err := GoList(strings.NewReader(stream(main,
		m{"Path": other, "Version": "v0.9.0", "Time": when, "Update": m{"Path": other, "Version": "v1.0.0"}},
		m{"Path": lib, "Version": "v1.1.0", "Time": when, "Update": m{"Path": lib, "Version": "v1.2.0"}},
		m{"Path": lib + "/a", "Version": "v1.1.0", "Time": when},
		// What is replaced by a folder does not age.
		m{"Path": lib + "/b", "Version": "v1.1.0", "Replace": m{"Path": "../b"}, "Update": m{"Path": lib + "/b", "Version": "v1.2.0"}})))
	want := []Old{{Dep: lib, Have: "v1.1.0", Latest: "v1.2.0", Released: when}, {Dep: other, Have: "v0.9.0", Latest: "v1.0.0", Major: true, Released: when}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v", got, err)
	}
	if got, err := GoList(strings.NewReader(stream(main))); err != nil || len(got) != 0 {
		t.Errorf("clean: %+v, %v", got, err)
	}
	// What could not be asked is an error, and what was found is kept.
	got, err = GoList(strings.NewReader(stream(main, m{"Path": lib, "Version": "v1.1.0", "Update": m{"Version": "v1.2.0"}},
		m{"Path": other, "Error": m{"Err": "a secret address"}})))
	if err == nil || len(got) != 1 || strings.Contains(err.Error(), "address") {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestNPMOutdated_FoundAndClean(t *testing.T) {
	entry := func(current, latest string) m {
		e := m{"wanted": current, "latest": latest, "dependent": "app", "location": "node_modules/x"}
		if current != "" {
			e["current"] = current
		}
		return e
	}
	got, err := NPMOutdated([]byte(stream(m{
		"made-z": entry("1.9.0", "10.0.0"), "made-a": []any{entry("1.0.0", "1.1.0"), entry("1.0.0", "1.1.0"), entry("0.9.0", "1.1.0")},
		"same": entry("1.0.0", "1.0.0"), "ahead": entry("2.0.0-beta.1", "1.10.0"), "linked": entry("1.0.0", "linked"), "absent": entry("", "3.0.0"),
		"error": entry("1.0.0", "2.0.0"),
	})))
	want := []Old{{Dep: "absent", Latest: "3.0.0"}, {Dep: "error", Have: "1.0.0", Latest: "2.0.0", Major: true}, {Dep: "made-a", Have: "0.9.0", Latest: "1.1.0", Major: true},
		{Dep: "made-a", Have: "1.0.0", Latest: "1.1.0"}, {Dep: "made-z", Have: "1.9.0", Latest: "10.0.0", Major: true}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v", got, err)
	}
	if got, err := NPMOutdated([]byte("{}\n")); err != nil || len(got) != 0 {
		t.Errorf("clean: %+v, %v", got, err)
	}
}

var programs = map[string]struct {
	read func(string) (int, error)
	good string
}{
	"govulncheck": {func(s string) (int, error) { v, err := Govulncheck(strings.NewReader(s)); return len(v), err },
		stream(config("symbol"), finding(hole(1), "", frame(lib, "v1.0.0", "", "", 0)))},
	"npm audit": {func(s string) (int, error) { v, err := NPMAudit([]byte(s)); return len(v), err },
		npm7(m{"made-lib": m{"via": []any{advisory(ghsa("aaaa"), "made-lib")}}})},
	"go list": {func(s string) (int, error) { v, err := GoList(strings.NewReader(s)); return len(v), err },
		stream(m{"Path": app, "Main": true}, m{"Path": lib, "Version": "v1.0.0", "Update": m{"Version": "v1.1.0"}})},
	"npm outdated": {func(s string) (int, error) { v, err := NPMOutdated([]byte(s)); return len(v), err },
		stream(m{"made-lib": m{"current": "1.0.0", "latest": "1.1.0"}})},
}

func TestReports_BrokenAnswerIsAnError(t *testing.T) {
	for name, p := range programs {
		if n, err := p.read(p.good); n != 1 || err != nil {
			t.Fatalf("%s: the good answer: %d, %v", name, n, err)
		}
		bad := map[string]string{
			"empty": "", "space": " \n", "HTML": "<!DOCTYPE html><html><body>hidden words</body></html>", "null": "null", "list": "[]", "text": `"hidden words"`,
			"cut": p.good[:len(p.good)*2/3], "cut at the end": strings.TrimRight(p.good, "\n")[:len(p.good)-2], "more behind": p.good + "<html>hidden words",
			"npm says no": `{"error": {"code": "ENOLOCK", "summary": "hidden words", "detail": ""}}`, "other JSON": `{"message": "hidden words"}`,
			"deep": strings.Repeat("[", 1<<20), "too large": p.good + strings.Repeat(" ", mostAnswer),
		}
		for what, answer := range bad {
			n, err := p.read(answer)
			if err == nil {
				t.Errorf("%s, %s: no error, %d found", name, what, n)
			} else if strings.Contains(err.Error(), "hidden") || strings.Contains(err.Error(), "<") {
				t.Errorf("%s, %s: the error quotes the answer: %v", name, what, err)
			}
		}
	}
	for name, answer := range map[string]string{
		"no version":        stream(m{"config": m{"scan_level": "symbol"}}),
		"another protocol":  stream(m{"config": m{"protocol_version": "v2.0.0", "scan_level": "symbol"}}),
		"no config":         stream(finding(hole(1), "", frame(lib, "v1", "", "", 0))),
		"a finding of none": stream(config("symbol"), m{"finding": m{"osv": hole(1)}}),
	} {
		if v, err := Govulncheck(strings.NewReader(answer)); err == nil {
			t.Errorf("govulncheck, %s: %+v", name, v)
		}
	}
	for name, answer := range map[string]string{
		"counted, not named": stream(m{"auditReportVersion": 2, "vulnerabilities": m{}, "metadata": m{"vulnerabilities": m{"total": 3}}}),
		"another version":    stream(m{"auditReportVersion": 3, "vulnerabilities": m{}}),
		"through nothing":    npm7(m{"made-top": m{"via": []any{"made-lib"}}}),
	} {
		if v, err := NPMAudit([]byte(answer)); err == nil {
			t.Errorf("npm audit, %s: %+v", name, v)
		}
	}
	if v, err := GoList(strings.NewReader(stream(m{"Path": lib, "Version": "v1.0.0"}))); err == nil {
		t.Errorf("go list without the project itself: %+v", v)
	}
	if v, err := Govulncheck(io.MultiReader(strings.NewReader(programs["govulncheck"].good), failing{})); err == nil {
		t.Errorf("the pipe broke: %+v", v)
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, io.ErrClosedPipe }

// race is one report as the detector prints it.
func race(first, second [2]string, line int) string {
	return fmt.Sprintf(`==================
WARNING: DATA RACE
Read at 0x00c00012%04d by goroutine 8:
  runtime.slicebytetostring()
      /opt/go/src/runtime/string.go:80 +0x1
  sort.Slice()
      /opt/go/src/sort/slice.go:20 +0x1
  %s()
      %s:%d +0x44

Previous write at 0x00c00012%04d by goroutine 7:
  %s()
      %s:%d +0x55
  example.test/app.TestX()
      /home/me/app/x_test.go:9 +0x1

Goroutine 8 (running) created at:
  example.test/app.TestX()
      /home/me/app/x_test.go:8 +0x1
  testing.tRunner()
      /opt/go/src/testing/testing.go:1934 +0x1
==================
`, line, first[0], first[1], line, line, second[0], second[1], line+1)
}

var (
	reads  = [2]string{app + ".(*T).Get", "/home/me/app/t.go"}
	writes = [2]string{app + ".(*T).Set", "/home/me/app/t.go"}
	third  = [2]string{app + ".Run.func1", `C:/My Code/app/run.go`}
)

func TestGoRace_OneRaceOnce(t *testing.T) {
	out := "=== RUN TestX\n" + race(reads, writes, 14) + race(writes, reads, 14) + race(reads, writes, 14) + race(third, writes, 30) +
		"    testing.go:1617: race detected during execution of test\n--- FAIL: TestX (0.00s)\nFAIL\n"
	got := GoRace([]byte(out))
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if want := []string{"/home/me/app/t.go:14", "/home/me/app/t.go:15"}; !reflect.DeepEqual(got[0].Places, want) {
		t.Errorf("%q", got[0].Places)
	}
	if want := []string{"C:/My Code/app/run.go:30", "/home/me/app/t.go:31"}; !reflect.DeepEqual(got[1].Places, want) {
		t.Errorf("%q", got[1].Places)
	}
	// Moved in its file, printed on Windows, cut before its end: the same race.
	for _, other := range []string{race(reads, writes, 200), strings.ReplaceAll(race(reads, writes, 14), "\n", "\r\n"), strings.SplitAfter(race(reads, writes, 14), "Goroutine")[0]} {
		if again := GoRace([]byte(other)); len(again) != 1 || again[0].Print != got[0].Print {
			t.Errorf("another print: %+v\n%s", again, other)
		}
	}
	if got[0].Print == got[1].Print || got[0].Print == "" || strings.Contains(got[0].Print, "/") {
		t.Errorf("prints %q, %q", got[0].Print, got[1].Print)
	}
}

func TestGoRace_AFailedTestIsNoRace(t *testing.T) {
	for _, out := range []string{
		"", "ok  \texample.test/app\t0.1s\n",
		"--- FAIL: TestX (0.00s)\n    x_test.go:9: want 1\nFAIL\n",
		"    x_test.go:9: the text WARNING: DATA RACE is not in the log\n",
		"WARNING: DATA RACE\n", "==================\n==================\n",
		"panic: x\n\ngoroutine 7 [running]:\nmain.f()\n\t/a/b.go:3 +0x1\n",
	} {
		if got := GoRace([]byte(out)); len(got) != 0 {
			t.Errorf("%q: %+v", out, got)
		}
	}
	// One side whose stack is lost is still a race.
	one := "==================\nWARNING: DATA RACE\nWrite at 0x1 by goroutine 8:\n  main.f()\n      /a/b.go:3 +0x1\n\nPrevious write at 0x1 by goroutine 7:\n  [failed to restore the stack]\n==================\n"
	if got := GoRace([]byte(one)); len(got) != 1 || !reflect.DeepEqual(got[0].Places, []string{"/a/b.go:3"}) {
		t.Errorf("%+v", got)
	}
}

// The detector said there was a race, though it could not say where.
func TestGoRace_WithoutPlacesIsSaid(t *testing.T) {
	const lost = "  [failed to restore the stack]\n\n"
	both := "==================\nWARNING: DATA RACE\nWrite at 0x1 by goroutine 8:\n" + lost + "Previous write at 0x1 by goroutine 7:\n" + lost + "==================\n"
	for _, out := range []string{both, both + both, "==================\nWARNING: DATA RACE\n"} {
		got := GoRace([]byte(out))
		if len(got) != 1 || got[0].Print == "" || len(got[0].Places) != 0 {
			t.Errorf("%q: %+v", out, got)
		}
	}
	if got := GoRace([]byte(both + race(reads, writes, 14))); len(got) != 2 || got[0].Print == got[1].Print {
		t.Errorf("%+v", got)
	}
}

func TestReports_LargeAnswersEnd(t *testing.T) {
	messages := []any{config("symbol")}
	for i := range 20000 {
		messages = append(messages, finding(hole(i%50), "", frame(lib, "v1.0.0", "F", "f.go", 1), frame(app, "", "g", "g.go", i)))
	}
	start := time.Now()
	got, err := Govulncheck(strings.NewReader(stream(messages...)))
	if err != nil || len(got) != 50 || len(got[0].Places) != mostPlaces {
		t.Errorf("%d, %v", len(got), err)
	}
	GoRace(bytes.Repeat([]byte(race(reads, writes, 14)), 20000))
	GoRace(bytes.Repeat([]byte("==================\nWARNING: DATA RACE\n"), 200000))
	if took := time.Since(start); took > 15*time.Second {
		t.Errorf("took %v", took)
	}
}

func FuzzReports(f *testing.F) {
	for _, p := range programs {
		f.Add([]byte(p.good))
	}
	f.Add([]byte(race(reads, writes, 14)))
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = Govulncheck(bytes.NewReader(b))
		_, _ = NPMAudit(b)
		_, _ = GoList(bytes.NewReader(b))
		_, _ = NPMOutdated(b)
		GoRace(b)
	})
}
