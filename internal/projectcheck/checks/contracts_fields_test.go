package checks

import (
	"fmt"
	"strings"
	"testing"

	"github.com/orchestra/orchestra/internal/arch"
)

// contractsFieldsUser is the Go side, with one more field of these tags.
func contractsFieldsUser(tag string) string {
	return "package api\n\ntype User struct {\n\tID string `json:\"id\"`\n\tName string `json:\"name\"`\n\tEmail string `json:\"email\"`\n\t" + tag + "\n}\n"
}

func TestContractsFields_OneSide(t *testing.T) {
	const whole = "id: string; name: string; email: string;"
	for name, c := range map[string]struct{ tag, ts, want string }{
		"the same":                  {"Age int `json:\"age\"`", "interface User { " + whole + " age: number }", ""},
		"only in Go":                {"Age int `json:\"age\"`", "interface User { " + whole + " }", "~User.age"},
		"only in TypeScript":        {"", "interface User { " + whole + " age: number }", "~User.age"},
		"spelt in another way":      {"BornAt int `json:\"born_at\"`", "interface User { " + whole + " bornAt: number }", "~User.bornAt"},
		"so spelt and left out":     {"BornAt int `json:\"born_at,omitempty\"`", "interface User { " + whole + " bornAt?: number }", "~User.bornAt"},
		"no tag is the field":       {"Age int", "interface User { " + whole + " Age: number }", ""},
		"a tag with no name":        {"Age int `json:\",omitempty\"`", "interface User { " + whole + " Age?: number }", ""},
		"kept to itself":            {"Age int `json:\"-\"`", "interface User { " + whole + " }", ""},
		"a field called -":          {"Age int `json:\"-,\"`", "interface User { " + whole + " '-': number }", ""},
		"not exported":              {"age int", "interface User { " + whole + " }", ""},
		"left out when empty":       {"Age int `json:\"age,omitempty\"`", "interface User { " + whole + " }", "~User.age"},
		"left out when zero":        {"Age int `json:\"age,omitzero\"`", "interface User { " + whole + " }", "~User.age"},
		"may be missing":            {"", "interface User { " + whole + " age?: number }", ""},
		"may be undefined":          {"", "interface User { " + whole + " age: number | undefined }", ""},
		"optional on both":          {"Age int `json:\"age,omitempty\"`", "interface User { " + whole + " age?: number }", ""},
		"optional on one":           {"Age int `json:\"age,omitempty\"`", "interface User { " + whole + " age: number }", "~User.age"},
		"a type":                    {"", "type User = { " + whole + " age: number }", "~User.age"},
		"a prefix":                  {"", "interface IUser { " + whole + " age: number }", "~IUser.age"},
		"another case":              {"", "interface user { " + whole + " age: number }", "~user.age"},
		"no prefix but a word":      {"", "interface Tuser { " + whole + " age: number }", ""},
		"a function":                {"", "interface User { " + whole + " greet(): void; wave: () => void }", ""},
		"any other name":            {"", "interface User { " + whole + " [key: string]: unknown; age: number }", "~User.age"},
		"any other name, and in Go": {"Age int `json:\"age\"`", "interface User { " + whole + " [key: string]: unknown }", ""},
		"too few in common":         {"", "interface User { id: string; name: string; age: number }", ""},
		"a string for a name":       {"Age int `json:\"the-age\"`", "interface User { " + whole + " 'the-age': number }", ""},
		"read only":                 {"Age int `json:\"age\"`", "interface User { " + whole + " readonly age: number }", ""},
	} {
		if got := contractsSaid(t, "contracts.fields", map[string]string{"api/user.go": contractsFieldsUser(c.tag), "web/user.ts": c.ts + "\n"}); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// What a type is made of counts as its own; what nobody can see leaves it open.
func TestContractsFields_WhatATypeIsMadeOf(t *testing.T) {
	const whole = "id: string; name: string; email: string;"
	for name, c := range map[string]struct{ tag, more, ts, want string }{
		"embedded":                     {"Base", "type Base struct {\n\tAge int `json:\"age\"`\n}\n", "interface User { " + whole + " age: number }", ""},
		"embedded, and missing":        {"*Base", "type Base struct {\n\tAge int `json:\"age\"`\n}\n", "interface User { " + whole + " }", "~User.age"},
		"embedded by a name":           {"Base `json:\"base\"`", "type Base struct {\n\tAge int `json:\"age\"`\n}\n", "interface User { " + whole + " base: object }", ""},
		"embedded from nowhere":        {"other.Base", "", "interface User { " + whole + " age: number }", ""},
		"its own way to write":         {"", "func (u User) MarshalJSON() ([]byte, error) { return nil, nil }\n", "interface User { " + whole + " age: number }", ""},
		"extends":                      {"Age int `json:\"age\"`", "", "interface Base { age: number }\ninterface User extends Base { " + whole + " }", ""},
		"extends, and missing":         {"", "", "interface Base { age: number }\ninterface User extends Base { " + whole + " }", "~User.age"},
		"extends what is not here":     {"Age int `json:\"age\"`", "", "import { Base } from 'far';\ninterface User extends Base { " + whole + " }", ""},
		"extends a part":               {"Age int `json:\"age\"`", "", "interface Base { age: number }\ninterface User extends Partial<Base> { " + whole + " }", ""},
		"an intersection":              {"Age int `json:\"age\"`", "", "interface Base { age: number }\ntype User = Base & { " + whole + " }", ""},
		"one of several":               {"Age int `json:\"age\"`", "", "type User = { " + whole + " } | null;", "not_applicable"},
		"a type made of itself":        {"Age int `json:\"age\"`", "", "interface User extends User { " + whole + " }", "~User.age"},
		"the outer field is the field": {"Base\n\tAge int `json:\"-\"`", "type Base struct {\n\tID int `json:\"id,omitempty\"`\n}\n", "interface User { " + whole + " }", ""},
	} {
		files := map[string]string{"api/user.go": contractsFieldsUser(c.tag), "web/user.ts": c.ts + "\n"}
		if c.more != "" {
			files["api/more.go"] = "package api\n\n" + c.more
		}
		if got := contractsSaid(t, "contracts.fields", files); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// With several types of one name nobody knows which is meant.
func TestContractsFields_SeveralOfOneNameAreByHand(t *testing.T) {
	const whole = "interface User { id: string; name: string; email: string }\n"
	const more = "interface User { id: string; name: string; email: string; age: number }\n"
	bare := contractsFieldsUser("")
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"one of them agrees":          {map[string]string{"a/u.go": bare, "b/u.go": contractsFieldsUser("Age int `json:\"age\"`"), "w.ts": more}, "?User"},
		"every one has its own":       {map[string]string{"a/u.go": bare, "b/u.go": contractsFieldsUser("Age int `json:\"age\"`"), "w.ts": more, "v.ts": whole}, ""},
		"none agrees":                 {map[string]string{"a/u.go": bare, "b/u.go": contractsFieldsUser("Sex int `json:\"sex\"`"), "w.ts": more}, "?User"},
		"the other has little of it":  {map[string]string{"a/u.go": bare, "b/u.go": "package b\n\ntype User struct {\n\tID int `json:\"id\"`\n}\n", "w.ts": more}, "~User.age"},
		"the other is a test's":       {map[string]string{"a/u.go": bare, "b/u_test.go": contractsFieldsUser("Age int `json:\"age\"`"), "w.ts": more}, "~User.age"},
		"the other is no one's work":  {map[string]string{"a/u.go": bare, "b/u.gen.go": contractsFieldsUser("Age int `json:\"age\"`"), "w.ts": more}, "?User"},
		"two of the client disagree":  {map[string]string{"a/u.go": bare, "w.ts": more, "v.ts": whole}, "?User"},
		"no one's work on both sides": {map[string]string{"a/u.gen.go": bare, "w.gen.ts": more}, ""},
		"no one's work in Go":         {map[string]string{"a/u.gen.go": bare, "w.ts": more}, "~User.age"},
		"no one's work in TypeScript": {map[string]string{"a/u.go": bare, "w.gen.ts": more}, "~User.age"},
		"one side alone":              {map[string]string{"a/u.go": bare}, "not_applicable"},
	} {
		if got := contractsSaid(t, "contracts.fields", c.files); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestContractsFields_AFindingNamesBothSides(t *testing.T) {
	o := outcomeOf(t, registered(t, "contracts.fields"), map[string]string{
		"api/user.go": contractsFieldsUser("Base"), "api/base.go": "package api\n\ntype Base struct {\n\tAge int `json:\"age\"`\n}\n",
		"web/user.ts": "export interface User {\n  id: string;\n  name: string;\n  email: string;\n}\n",
	})
	if len(o.Findings) != 1 {
		t.Fatalf("%+v", o)
	}
	want := []arch.Place{{File: "api/base.go", Line: 4}, {File: "web/user.ts", Line: 1}, {File: "api/user.go", Line: 3}}
	got := o.Findings[0].Places
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("%+v, want %+v", got, want)
	}
}

// Too many types of a name, and no two of the first of them alike: it says so.
func TestContractsFields_TooManyToTell(t *testing.T) {
	var client strings.Builder
	for i := range 80 {
		fmt.Fprintf(&client, "namespace n%d { interface User { y%d: string } }\n", i, i)
	}
	files := map[string]string{"c.ts": client.String()}
	for i := range 80 {
		files[fmt.Sprintf("p%d/u.go", i)] = fmt.Sprintf("package p\n\ntype User struct {\n\tX%d int `json:\"x%d\"`\n}\n", i, i)
	}
	if o := outcomeOf(t, registered(t, "contracts.fields"), files); len(o.Findings) != 0 || o.Partial != "the types of 1 name are too many to compare" {
		t.Errorf("%+v", o)
	}
}

// A type with fields without end is not looked through to the last of them,
// and then nothing is said to be missing in it.
func TestContractsFields_ATypeWithTooManyFieldsIsOpen(t *testing.T) {
	var more strings.Builder
	for i := range 1500 {
		fmt.Fprintf(&more, "\tX%d int `json:\"x%d\"`\n", i, i)
	}
	files := map[string]string{"u.go": contractsFieldsUser(strings.TrimSpace(more.String())), "u.ts": "interface User { id: string; name: string; email: string; x1499: number }\n"}
	o := outcomeOf(t, registered(t, "contracts.fields"), files)
	for _, f := range o.Findings {
		if f.Subject == "User.x1499" {
			t.Errorf("%+v", f)
		}
	}
}
