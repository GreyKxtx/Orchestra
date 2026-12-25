package parse

import "regexp"

var (
	tscPlain  = regexp.MustCompile(`^(.+?)\((\d{1,9}),(\d{1,9})\): error (TS\d+: .*)$`)
	tscPretty = regexp.MustCompile(`^(.+?):(\d{1,9}):(\d{1,9}) - error (TS\d+: .*)$`)
	tscGlobal = regexp.MustCompile(`^error (TS\d+: .*)$`)
)

// TSC reads the output of tsc, plain and pretty. root is the folder it ran
// in, exit its exit code: as with Go, the code says whether it failed, and one
// that failed never gives an empty list.
func TSC(out, root string, exit int) []Diagnostic {
	d := diagnostics{of: newProject(root)}
	eachLine(out, func(s, raw string) {
		d.raw = raw
		if s == "" {
			d.open = false
			return
		}
		if s[0] == ' ' {
			d.goOn(s)
			return
		}
		d.open = false
		if m := tscPlain.FindStringSubmatch(s); m != nil {
			d.add(m[1], m[2], m[3], "", m[4])
		} else if m := tscPretty.FindStringSubmatch(s); m != nil {
			d.add(m[1], m[2], m[3], "", m[4])
		} else if m := tscGlobal.FindStringSubmatch(s); m != nil {
			d.add("", "", "", "", m[1])
		}
	})
	d.raw = ""
	return d.whole(out, exit)
}
