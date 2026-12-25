package rules

import (
	"strings"
	"testing"
)

// The lines as the document on the quality of a project has them: id, kind,
// certainty, stage, what it needs, when it is shown, whether models slip there.
const document = `
build.compiles           quality fact      5  run
build.warnings           quality fact      5  run
build.missing            quality fact      5  slip
build.platforms          fill    suspicion 5b
tests.present            fill    fact      1
tests.pass               quality fact      5  run
tests.coverage           fill    fact      5  run
tests.disabled           quality fact      5  slip
tests.empty              quality suspicion 5  slip
security.secrets         quality suspicion 5
security.tainted_path    quality suspicion 5
security.weak_protection quality suspicion 5
security.access          quality suspicion 5  model
security.logic           quality suspicion 5  model
security.foreign_text    quality suspicion 5  model when:model
security.settings        quality suspicion 5b
security.personal_logs   quality suspicion 5b
security.outbound        note    fact      5b
contracts.missing        note    suspicion 5  when:sides
contracts.unused         quality suspicion 5  when:sides
contracts.fields         quality suspicion 5  when:sides
contracts.compat         quality fact      5b when:sides
errors.swallowed         quality suspicion 5  slip
errors.no_timeout        quality suspicion 5
errors.unclosed          quality suspicion 5
errors.races             quality suspicion 5b run
arch.cycles              quality fact      1
arch.layers              quality fact      1
arch.hubs                quality suspicion 1
arch.bounds              quality fact      6
clean.heavy              quality fact      1
clean.clones             quality fact      5
clean.stubs              quality suspicion 5  slip
clean.dead               quality suspicion 5b
fragile.repairs          quality fact      5
fragile.hidden           quality suspicion 5b
db.keys                  quality fact      4  when:db
db.indexes               quality suspicion 4  when:db
db.queries               quality fact      4  when:db
db.rollback              fill    fact      4  when:db
db.loop                  quality suspicion 5b when:db
deps.vulnerable          quality fact      5  run net
deps.outdated            quality fact      5  net
deps.unused              quality suspicion 5
deps.licenses            quality suspicion 5b
docs.packages            fill    fact      1
docs.start               fill    fact      5
docs.lies                quality suspicion 5b
ready.settings           fill    fact      5
ready.ci                 fill    fact      5
ready.start              fill    fact      5
ready.log                fill    suspicion 5
ready.weight             quality fact      5b
ready.ui                 quality suspicion 5b when:ui
`

func line(s Sub) string {
	parts := []string{s.ID, string(s.Kind), "suspicion", s.Stage}
	if s.Fact {
		parts[2] = "fact"
	}
	for _, n := range []struct {
		need Need
		word string
	}{{NeedRun, "run"}, {NeedNet, "net"}, {NeedModel, "model"}} {
		if s.Needs&n.need != 0 {
			parts = append(parts, n.word)
		}
	}
	if s.When != "" {
		parts = append(parts, "when:"+s.When)
	}
	if s.Slip {
		parts = append(parts, "slip")
	}
	return strings.Join(parts, " ")
}

func TestCatalog_IsTheDocument(t *testing.T) {
	want := strings.Split(strings.TrimSpace(document), "\n")
	got := Catalog()
	if len(got) != 54 || len(want) != 54 {
		t.Fatalf("%d lines, the document has %d, want 54", len(got), len(want))
	}
	notes, categories := 0, []string{}
	for i, s := range got {
		if w := strings.Join(strings.Fields(want[i]), " "); line(s) != w {
			t.Errorf("line %d: %q, want %q", i+1, line(s), w)
		}
		if s.Kind == KindNote {
			notes++
		}
		if !strings.HasPrefix(s.ID, s.Category+".") {
			t.Errorf("%s is of category %q", s.ID, s.Category)
		}
		if len(categories) == 0 || categories[len(categories)-1] != s.Category {
			categories = append(categories, s.Category)
		}
		if one, ok := SubOf(s.ID); !ok || one != s {
			t.Errorf("SubOf(%s) = %+v, %v", s.ID, one, ok)
		}
	}
	if notes != 2 {
		t.Errorf("%d notes, want 2: 52 lines are checked", notes)
	}
	if got := strings.Join(categories, " "); got != "build tests security contracts errors arch clean fragile db deps docs ready" {
		t.Errorf("categories: %s", got)
	}
	got[0].ID = "spoiled"
	if Catalog()[0].ID != "build.compiles" {
		t.Error("the catalogue can be changed from outside")
	}
	if _, ok := SubOf("tests.nothing"); ok {
		t.Error("a line that is not there")
	}
}
