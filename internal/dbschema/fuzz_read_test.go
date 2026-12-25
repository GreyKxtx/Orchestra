package dbschema

import (
	"context"
	"strings"
	"testing"
)

// Whatever the files hold, reading them ends, says the same twice, and shows
// no sign of its own.
func FuzzRead(f *testing.F) {
	f.Add("CREATE TABLE a (id int);", "-- +goose Up\nALTER TABLE a ADD b int;\n-- +goose Down\nDROP TABLE a;", "package p\n\nconst a = `SELECT id FROM a`\n")
	f.Add("BEGIN; CREATE TABLE a (id int", "DO $$ BEGIN ALTER TABLE a ADD b int; END $$", "package p\n\nfunc f(q func(string), t string) { q(\"ALTER TABLE \" + t + \" ADD \" + t); q(\"CREATE TABLE a (\" + t + \" int, b int DEFAULT \" + t + \")\") }\n")
	f.Add("/*!40101 CREATE TABLE a (id int) */;", "\ufeffUSE x;", "package p\n\nvar l = []struct{ t, c, d string }{{\"a\", \"b\", \"int\"}}\n\nfunc f(q func(string)) { for _, c := range l { q(\"ALTER TABLE \" + c.t + \" ADD COLUMN \" + c.c + \" \" + c.d) } }\n")
	f.Fuzz(func(t *testing.T, one, two, code string) {
		for _, p := range []files{
			{"m/1.sql": one, "m/2.sql": two, "p/a.go": code, "a.ts": two},
			{"s/a.sql": one, "s/b.sql": two, "p/a.go": code},
			{"p/a.go": code, "p/b.go": "package p\n\nconst z = `" + strings.ReplaceAll(one, "`", "") + "`\n"},
		} {
			r := NewReader()
			first, err := r.Read(context.Background(), p.input())
			if err != nil {
				t.Fatal(err)
			}
			shown := asJSON(t, shapesOf(first))
			if strings.Contains(shown, hole) && !strings.Contains(one+two+code, hole) {
				t.Errorf("the mark of what is not known is shown: %s", shown)
			}
			Judge(first)
			again, err := r.Read(context.Background(), p.input())
			if err != nil || asJSON(t, shapesOf(again)) != shown {
				t.Errorf("read again it is\n%s\nand was\n%s", asJSON(t, shapesOf(again)), shown)
			}
		}
	})
}
