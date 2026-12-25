package depfiles

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const (
	mit = "MIT License\n\nCopyright (c) 2020 Somebody\n\nPermission is hereby granted, free of charge, to any person obtaining a copy\nof this software and associated documentation files, to deal in the Software,\nsubject to the following conditions:\n\nThe above copyright notice and this permission notice shall be included in all\ncopies.\n"
	bsd = "Copyright 2009 The Authors.\n\nRedistribution and use in source and binary forms, with or without\nmodification, are permitted provided that the following conditions are met:\n"
	gpl = "                    GNU GENERAL PUBLIC LICENSE\n                       Version 3, 29 June 2007\n\n Copyright (C) 2007 Free Software Foundation, Inc.\n\nThe GNU General Public License is a free, copyleft license.\n 13. Use with the GNU Affero General Public License.\n the GNU Lesser General Public License instead\n"
)

type tree struct {
	t    *testing.T
	root string
}

func newTree(t *testing.T, files map[string]string) tree {
	t.Helper()
	tr := tree{t, t.TempDir()}
	for path, body := range files {
		tr.put(path, body)
	}
	return tr
}

func (tr tree) put(path, body string) {
	tr.t.Helper()
	path = filepath.Join(tr.root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		tr.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		tr.t.Fatal(err)
	}
}

func (tr tree) licenses(deps ...Dep) ([]License, []Dep) {
	tr.t.Helper()
	found, unseen, err := Licenses(tr.t.Context(), tr.root, deps)
	if err != nil {
		tr.t.Fatal(err)
	}
	return found, unseen
}

func npm(name string) Dep {
	return Dep{Name: name, Version: "1", Scope: "dependencies", File: "package.json", Line: 1, Direct: true}
}

func gomod(name string) Dep {
	return Dep{Name: name, Version: "v1.0.0", Scope: "require", File: "go.mod", Line: 1, Direct: true}
}

func TestLicenses_ChoiceIsNotCopyleft(t *testing.T) {
	for field, want := range map[string]struct {
		id       string
		copyleft bool
		unknown  bool
	}{
		`"MIT OR GPL-3.0"`:                         {id: "MIT OR GPL-3.0"},
		`"(GPL-2.0-only OR (AGPL-3.0 AND MIT))"`:   {id: "(GPL-2.0-only OR (AGPL-3.0 AND MIT))", copyleft: true},
		`"MIT AND GPL-3.0-or-later"`:               {id: "MIT AND GPL-3.0-or-later", copyleft: true},
		`"GPL-3.0"`:                                {id: "GPL-3.0", copyleft: true},
		`"gpl-2.0+"`:                               {id: "gpl-2.0+", copyleft: true},
		`"GPLv3"`:                                  {id: "GPL-3.0", copyleft: true},
		`"SSPL-1.0"`:                               {id: "SSPL-1.0", copyleft: true},
		`"GPL-2.0 WITH Classpath-exception-2.0"`:   {id: "GPL-2.0 WITH Classpath-exception-2.0"},
		`"GPL-2.0 WITH Some-exception"`:            {id: "GPL-2.0 WITH Some-exception", copyleft: true},
		`"Apache-2.0 WITH LLVM-exception"`:         {id: "Apache-2.0 WITH LLVM-exception"},
		`"LGPL-3.0"`:                               {id: "LGPL-3.0"},
		`"MPL-2.0"`:                                {id: "MPL-2.0"},
		`"MIT OR Made-Up-1.0"`:                     {id: "MIT OR Made-Up-1.0"},
		`"MIT AND Made-Up-1.0"`:                    {unknown: true},
		`"Made-Up-1.0"`:                            {unknown: true},
		`"MIT OR"`:                                 {unknown: true},
		`"(MIT"`:                                   {unknown: true},
		`"` + strings.Repeat("(", 5000) + `"`:      {unknown: true},
		`"<script>"`:                               {unknown: true},
		`"UNLICENSED"`:                             {id: "UNLICENSED"},
		`"Apache License, Version 2.0"`:            {id: "Apache-2.0"},
		`{"type": "ISC", "url": "x"}`:              {id: "ISC"},
		`["MIT"]`:                                  {unknown: true},
		`42`:                                       {unknown: true},
		`"SEE LICENSE IN ../../secret"`:            {unknown: true},
		`"SEE LICENSE IN terms.txt"`:               {unknown: true},
		`"SEE LICENSE IN gpl.txt"`:                 {id: "GPL-3.0", copyleft: true},
		`"MIT", "licenses": [{"type": "GPL-3.0"}]`: {id: "MIT"},
		`"", "licenses": [{"type": "GPL-2.0"}, "MIT"]`: {id: "GPL-2.0 OR MIT"},
		`null, "licenses": [{"type": "GPL-2.0"}]`:      {id: "GPL-2.0", copyleft: true},
	} {
		tr := newTree(t, map[string]string{
			"node_modules/x/package.json": `{"name": "x", "license": ` + field + `}`,
			"node_modules/x/terms.txt":    "ask us", "node_modules/x/gpl.txt": gpl, "secret": gpl,
		})
		found, unseen := tr.licenses(npm("x"))
		if len(found) != 1 || len(unseen) != 0 {
			t.Errorf("%s: found %+v, unseen %+v", field, found, unseen)
			continue
		}
		got := found[0]
		if got.Dep != "x" || got.File == "" || got.ID != want.id || got.Copyleft != want.copyleft || (got.Unknown != "") != want.unknown {
			t.Errorf("%.60s: got %+v", field, got)
		}
		if strings.Contains(got.Unknown, "script") {
			t.Errorf("%s: %q quotes the file", field, got.Unknown)
		}
	}
}

func TestLicenses_Texts(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  License
	}{
		"MIT":              {map[string]string{"LICENSE": mit}, License{ID: "MIT", File: "LICENSE"}},
		"lower case":       {map[string]string{"license.md": mit}, License{ID: "MIT", File: "license.md"}},
		"British":          {map[string]string{"LICENCE.txt": mit}, License{ID: "MIT", File: "LICENCE.txt"}},
		"BSD of three":     {map[string]string{"LICENSE": bsd + "* Neither the name of X nor the names"}, License{ID: "BSD-3-Clause", File: "LICENSE"}},
		"BSD of two":       {map[string]string{"LICENSE": bsd}, License{ID: "BSD-2-Clause", File: "LICENSE"}},
		"GPL":              {map[string]string{"COPYING": gpl}, License{ID: "GPL-3.0", File: "COPYING", Copyleft: true}},
		"AGPL":             {map[string]string{"LICENSE": strings.Replace(gpl, "GNU GENERAL", "GNU AFFERO GENERAL", 1)}, License{ID: "AGPL-3.0", File: "LICENSE", Copyleft: true}},
		"LGPL":             {map[string]string{"LICENSE": "GNU LESSER GENERAL PUBLIC LICENSE\nVersion 2.1, February 1999\n GNU General Public License version 2"}, License{ID: "LGPL-2.1", File: "LICENSE"}},
		"LGPL in two":      {map[string]string{"COPYING": gpl, "COPYING.LESSER": "GNU LESSER GENERAL PUBLIC LICENSE\n Version 3, 29 June 2007\n"}, License{ID: "LGPL-3.0", File: "COPYING.LESSER"}},
		"a notice":         {map[string]string{"LICENSE": "you can redistribute it under the terms of the GNU General Public License as published by\nthe Free Software Foundation, either version 2 of the License"}, License{ID: "GPL-2.0", File: "LICENSE", Copyleft: true}},
		"MPL names GPL":    {map[string]string{"LICENSE": "Mozilla Public License Version 2.0\n1.12. \"Secondary License\" means the GNU General Public License, Version 2.0"}, License{ID: "MPL-2.0", File: "LICENSE"}},
		"Apache":           {map[string]string{"LICENSE": "  Apache License\n  Version 2.0, January 2004\n"}, License{ID: "Apache-2.0", File: "LICENSE"}},
		"two that allow":   {map[string]string{"LICENSE": mit + "\nLicensed under the Apache License, Version 2.0"}, License{ID: "Apache-2.0, MIT", File: "LICENSE"}},
		"two files":        {map[string]string{"LICENSE-MIT": mit, "LICENSE-APACHE": "Apache License Version 2.0"}, License{ID: "Apache-2.0, MIT", File: "LICENSE-APACHE"}},
		"with others'":     {map[string]string{"LICENSE": mit, "LICENSE-3rdparty.txt": gpl, "license.go": "package x"}, License{ID: "MIT", File: "LICENSE"}},
		"MIT beside GPL":   {map[string]string{"LICENSE": mit + gpl}, License{File: "LICENSE", Unknown: "?"}},
		"a clause added":   {map[string]string{"LICENSE": "\"Commons Clause\" License Condition v1.0\n" + mit}, License{File: "LICENSE", Unknown: "?"}},
		"one's own words":  {map[string]string{"LICENSE": "All rights reserved."}, License{File: "LICENSE", Unknown: "?"}},
		"empty":            {map[string]string{"LICENSE": ""}, License{File: "LICENSE", Unknown: "?"}},
		"too long":         {map[string]string{"LICENSE": mit + strings.Repeat("and more\n", 8000)}, License{File: "LICENSE", Unknown: "?"}},
		"a folder of that": {map[string]string{"LICENSE/a.txt": mit}, License{File: "LICENSE", Unknown: "?"}},
		"MIT names GPL":    {map[string]string{"LICENSE": mit + "Parts are under the GNU General Public License."}, License{File: "LICENSE", Unknown: "?"}},
		"none":             {nil, License{Unknown: "?"}}, // go mod vendor would have left out LICENCE
	} {
		tr := newTree(t, map[string]string{
			"vendor/modules.txt":       "# a.b/c v1.0.0\n## explicit\na.b/c\n",
			"vendor/a.b/c/c.go":        "package c\n",
			"vendor/a.b/c/README.md":   "MIT",
			"vendor/a.b/c/sub/LICENSE": mit,
		})
		for file, body := range c.files {
			tr.put("vendor/a.b/c/"+file, body)
		}
		found, unseen := tr.licenses(gomod("a.b/c"))
		if len(found) != 1 || len(unseen) != 0 {
			t.Errorf("%s: found %+v, unseen %+v", name, found, unseen)
			continue
		}
		got := found[0]
		if got.Unknown != "" {
			got.Unknown = "?"
		}
		c.want.Dep = "a.b/c"
		if c.want.File != "" {
			c.want.File = "vendor/a.b/c/" + c.want.File
		}
		if got != c.want {
			t.Errorf("%s:\n got  %+v\n want %+v", name, found[0], c.want)
		}
	}
}

func TestLicenses_NoFolderIsUnseen(t *testing.T) {
	tr := newTree(t, map[string]string{
		"node_modules/here/package.json":   `{"license": "MIT"}`,
		"node_modules/empty/index.js":      "",
		"node_modules/broken/package.json": `{"license": `,
		"vendor/modules.txt":               "# a.b/listed v1.0.0\n## explicit; go 1.20\n# a.b/used v1.0.0\na.b/used/x\n",
		"vendor/a.b/listed/other/LICENSE":  mit,
		"vendor/a.b/used/x/x.go":           "package x\n",
		"vendor/a.b/unlisted/x.go":         "package x\n",
	})
	found, unseen := tr.licenses(npm("gone"), npm("here"), npm("empty"), npm("broken"),
		gomod("a.b/gone"), gomod("a.b/listed"), gomod("a.b/used"), gomod("a.b/unlisted"),
		Dep{Name: "a.b/used/cmd", Scope: "tool", File: "go.mod", Line: 2, Direct: true},
		Dep{Name: "serde", File: "Cargo.toml", Line: 2})
	want := []License{{Dep: "a.b/used", Unknown: "it has no license file in vendor, where go copies only those of some names"},
		{Dep: "here", ID: "MIT", File: "node_modules/here/package.json"}}
	if !reflect.DeepEqual(found, want) {
		t.Errorf("found %+v", found)
	}
	var names []string
	for _, d := range unseen {
		names = append(names, d.Name)
		if d.Unseen == "" || d.Line == 0 {
			t.Errorf("no reason for %+v", d)
		}
	}
	if want := []string{"a.b/gone", "a.b/listed", "a.b/unlisted", "broken", "empty", "gone", "serde"}; !reflect.DeepEqual(names, want) {
		t.Errorf("unseen %q", names)
	}

	none := newTree(t, nil)
	if found, unseen := none.licenses(npm("x"), gomod("a.b/c")); len(found) != 0 || len(unseen) != 2 {
		t.Errorf("no folders at all: %v, %v", found, unseen)
	}
	if found, unseen := none.licenses(); found != nil || unseen != nil {
		t.Errorf("nothing asked: %v, %v", found, unseen)
	}
}

func TestLicenses_NearestFolder(t *testing.T) {
	tr := newTree(t, map[string]string{
		"node_modules/up/package.json":       `{"license": "MIT"}`,
		"node_modules/both/package.json":     `{"license": "MIT"}`,
		"web/node_modules/both/package.json": `{"license": "GPL-3.0"}`,
	})
	in := func(file, name string) Dep { d := npm(name); d.File = file; return d }
	found, unseen := tr.licenses(in("web/package.json", "up"), in("web/package.json", "both"), in("package.json", "both"), in("package.json", "both"))
	want := []License{
		{Dep: "both", ID: "MIT", File: "node_modules/both/package.json"},
		{Dep: "both", ID: "GPL-3.0", File: "web/node_modules/both/package.json", Copyleft: true},
		{Dep: "up", ID: "MIT", File: "node_modules/up/package.json"},
	}
	if !reflect.DeepEqual(found, want) || len(unseen) != 0 {
		t.Errorf("found %+v, unseen %+v", found, unseen)
	}
}

// A folder of the project in the place of a library is the project's own
// matter: that it has no license is no finding.
func TestLicenses_OwnFolders(t *testing.T) {
	tr := newTree(t, map[string]string{"llm/go.mod": "module x", "fork/LICENSE": gpl, "app/go.mod": "module y",
		"node_modules/lib/package.json": "{}"})
	local := func(version string) Dep {
		return Dep{Name: "m" + version, Version: version, Scope: "require", File: "app/go.mod", Line: 1}
	}
	workspace := npm("lib")
	workspace.Version = "workspace:*"
	found, unseen := tr.licenses(local("../llm"), local("../fork"), local("../../out"), local("/etc"), local(`C:\x`), workspace)
	if len(found) != 3 || len(unseen) != 3 {
		t.Fatalf("found %+v, unseen %+v", found, unseen)
	}
	for _, l := range found {
		if fork := l.Dep == "m../fork"; fork != (l.ID == "GPL-3.0") || fork == (l.Unknown != "") {
			t.Errorf("got %+v", l)
		}
	}
}

func TestLicenses_LinkOutsideIsNotRead(t *testing.T) {
	out := newTree(t, map[string]string{"package.json": `{"license": "GPL-3.0"}`, "LICENSE": gpl, "modules.txt": "# a.b/c v1\na.b/c\n"})
	tr := newTree(t, map[string]string{
		"node_modules/in/package.json":          `{"name": "in"}`,
		"node_modules/.store/real/package.json": `{"license": "MIT"}`,
		"node_modules/other/package.json":       `{"name": "other"}`,
	})
	link(t, out.root, filepath.Join(tr.root, "node_modules", "linked"))
	link(t, filepath.Join(tr.root, "node_modules", ".store", "real"), filepath.Join(tr.root, "node_modules", "inside"))
	found, unseen := tr.licenses(npm("linked"), npm("inside"))
	if want := []License{{Dep: "inside", ID: "MIT", File: "node_modules/inside/package.json"}}; !reflect.DeepEqual(found, want) {
		t.Errorf("found %+v", found)
	}
	if len(unseen) != 1 || unseen[0].Name != "linked" || !strings.Contains(unseen[0].Unseen, "outside") {
		t.Errorf("unseen %+v", unseen)
	}

	// The whole folder of libraries, and a license alone.
	whole := newTree(t, nil)
	link(t, out.root, filepath.Join(whole.root, "vendor"))
	if found, unseen := whole.licenses(gomod("a.b/c")); len(found) != 0 || len(unseen) != 1 {
		t.Errorf("a linked vendor: found %+v, unseen %+v", found, unseen)
	}
	if err := os.Symlink(filepath.Join(out.root, "LICENSE"), filepath.Join(tr.root, "node_modules", "in", "LICENSE")); err != nil {
		t.Logf("no links to files here: %v", err)
		return
	}
	found, _ = tr.licenses(npm("in"))
	if len(found) != 1 || found[0].ID != "" || found[0].Unknown == "" {
		t.Errorf("a linked license: %+v", found)
	}
}

// link makes a link to a folder: a junction on Windows, where it needs no
// right of its own.
func link(t *testing.T, to, at string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", at, to).CombinedOutput(); err != nil {
			t.Skipf("no junctions: %v %s", err, out)
		}
		return
	}
	if err := os.Symlink(to, at); err != nil {
		t.Fatal(err)
	}
}

func TestLicenses_NamesThatLeadElsewhere(t *testing.T) {
	tr := newTree(t, map[string]string{"app/package.json": "{}", "secret/package.json": `{"license": "MIT"}`, "secret/LICENSE": mit,
		"app/node_modules/x/package.json": "{}"})
	var deps []Dep
	for _, name := range []string{"../../secret", "..", ".", "", "/secret", "x/../../../secret", `..\..\secret`, "C:/secret", "x\x00", "x ", "a//b", strings.Repeat("a", 5000), "NUL:"} {
		d := npm(name)
		d.File = "app/package.json"
		g := d
		g.File = "app/go.mod"
		deps = append(deps, d, g)
	}
	d := npm("x")
	d.File = "../package.json"
	found, unseen := tr.licenses(append(deps, d)...)
	if len(found) != 0 || len(unseen) != len(deps)+1 {
		t.Errorf("found %+v, %d unseen of %d", found, len(unseen), len(deps)+1)
	}
}

// None is said only of a library that was looked at whole.
func TestLicenses_NoneIsNotUnknown(t *testing.T) {
	tr := newTree(t, map[string]string{"node_modules/x/package.json": "{}", "node_modules/x/README.md": "MIT"})
	found, unseen := tr.licenses(npm("x"))
	if want := []License{{Dep: "x"}}; !reflect.DeepEqual(found, want) || len(unseen) != 0 {
		t.Errorf("found %+v, unseen %+v", found, unseen)
	}
}

// The project may be made to keep the reading busy: many texts in a folder,
// and many names for it.
func TestLicenses_TooMuchIsNotRead(t *testing.T) {
	tr := newTree(t, map[string]string{"node_modules/x/package.json": "{}"})
	for i := range mostTexts + 1 {
		tr.put(fmt.Sprintf("node_modules/x/LICENSE-%d", i), mit)
	}
	if found, _ := tr.licenses(npm("x")); len(found) != 1 || found[0].Unknown == "" {
		t.Errorf("many texts: %+v", found)
	}

	large := newTree(t, map[string]string{"real/package.json": `{"license": "MIT", "x": "` + strings.Repeat("x", mostPackage-100) + `"}`})
	if err := os.MkdirAll(filepath.Join(large.root, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := mostRead
	defer func() { mostRead = old }()
	mostRead = 5 * mostPackage
	var deps []Dep
	for i := range 12 {
		name := fmt.Sprintf("x%02d", i)
		link(t, filepath.Join(large.root, "real"), filepath.Join(large.root, "node_modules", name))
		deps = append(deps, npm(name))
	}
	found, unseen := large.licenses(deps...)
	if len(found) == 0 || len(found) > 6 || len(found)+len(unseen) != len(deps) {
		t.Fatalf("%d found, %d unseen", len(found), len(unseen))
	}
	for _, d := range unseen {
		if !strings.Contains(d.Unseen, "too much") {
			t.Errorf("%s: %s", d.Name, d.Unseen)
		}
	}
}

func TestLicenses_StopsWhenTold(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := Licenses(ctx, t.TempDir(), []Dep{npm("x")}); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}
