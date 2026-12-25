package depfiles

import (
	"strings"
	"testing"
	"time"
)

const (
	mit = `MIT License

Copyright (c) 2020 Somebody

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
`
	isc = `ISC License

Copyright (c) 2020, Somebody

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
`
	bsdThird = `
   * Neither the name of the owner nor the names of its contributors may be
used to endorse or promote products derived from this software without
specific prior written permission.
`
	bsd3 = `Copyright (c) 2009 The Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above copyright
notice, this list of conditions and the following disclaimer in the
documentation and/or other materials provided with the distribution.
` + bsdThird + `
THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT OWNER OR CONTRIBUTORS BE LIABLE FOR
ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
`
	apacheNotice = `
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
`
	gplNotice = `This program is free software: you can redistribute it and/or modify
it under the terms of the GNU General Public License as published by
the Free Software Foundation, either version 2 of the License, or
(at your option) any later version.
`
	classpath = `As a special exception, the copyright holders of this library give you
permission to link this library with independent modules to produce an
executable, regardless of the license terms of these independent modules.
If you do not wish to do so, delete this exception statement from your version.
`
)

// long is a license of the length of the real one: its first and last words,
// and in between the names of others, as they all have.
// inside puts a sentence into the middle of a license.
func inside(text, more string) string {
	half := len(text)/2 + strings.IndexByte(text[len(text)/2:], ' ')
	return text[:half] + " " + more + text[half:]
}

func long(first, last string, size int) string {
	between := " and so on, or the GNU Affero General Public License, the GNU Lesser General Public License, a special exception"
	return "      " + first + "\n" + strings.Repeat(between, (size-len(first)-len(last))/len(between)) + "\n" + last + "\n"
}

var (
	gpl2   = long("GNU GENERAL PUBLIC LICENSE\n   Version 2, June 1991\n", "END OF TERMS AND CONDITIONS", 14793)
	gpl    = long("GNU GENERAL PUBLIC LICENSE\n   Version 3, 29 June 2007\n", "END OF TERMS AND CONDITIONS", 31634)
	agpl   = long("GNU AFFERO GENERAL PUBLIC LICENSE\n   Version 3, 19 November 2007\n", "END OF TERMS AND CONDITIONS", 31561)
	lgpl3  = long("GNU LESSER GENERAL PUBLIC LICENSE\n   Version 3, 29 June 2007\n", "to choose that version for the Library.", 7297)
	lgpl2  = long("GNU LESSER GENERAL PUBLIC LICENSE\n   Version 2.1, February 1999\n", "END OF TERMS AND CONDITIONS", 23862)
	sspl   = long("Server Side Public License\n VERSION 1, OCTOBER 16, 2018\n", "END OF TERMS AND CONDITIONS", 29087)
	mpl    = long("Mozilla Public License Version 2.0\n===\n", "as defined by the Mozilla Public License, v. 2.0.", 15054)
	apache = long("Apache License\n   Version 2.0, January 2004\n", "END OF TERMS AND CONDITIONS", 9098)
)

func TestLicenses_Texts(t *testing.T) {
	bsd2 := strings.Replace(bsd3, bsdThird, "", 1)
	for name, c := range map[string]struct {
		files map[string]string
		want  License
	}{
		"MIT":            {map[string]string{"LICENSE": mit}, License{ID: "MIT", File: "LICENSE"}},
		"another title":  {map[string]string{"LICENSE": strings.Replace(mit, "MIT License\n", "The MIT License (MIT)\nhttps://example.com/license\n", 1)}, License{ID: "MIT", File: "LICENSE"}},
		"lower case":     {map[string]string{"license.md": mit}, License{ID: "MIT", File: "license.md"}},
		"British":        {map[string]string{"LICENCE.txt": mit}, License{ID: "MIT", File: "LICENCE.txt"}},
		"ISC":            {map[string]string{"LICENSE": isc}, License{ID: "ISC", File: "LICENSE"}},
		"BSD of three":   {map[string]string{"LICENSE": bsd3}, License{ID: "BSD-3-Clause", File: "LICENSE"}},
		"BSD of two":     {map[string]string{"LICENSE": bsd2}, License{ID: "BSD-2-Clause", File: "LICENSE"}},
		"GPL":            {map[string]string{"COPYING": gpl}, License{ID: "GPL-3.0", File: "COPYING", Copyleft: true}},
		"GPL 2":          {map[string]string{"COPYING": gpl2}, License{ID: "GPL-2.0", File: "COPYING", Copyleft: true}},
		"AGPL":           {map[string]string{"LICENSE": agpl}, License{ID: "AGPL-3.0", File: "LICENSE", Copyleft: true}},
		"SSPL":           {map[string]string{"LICENSE": sspl}, License{ID: "SSPL-1.0", File: "LICENSE", Copyleft: true}},
		"LGPL":           {map[string]string{"LICENSE": lgpl2}, License{ID: "LGPL-2.1", File: "LICENSE"}},
		"LGPL in two":    {map[string]string{"COPYING": gpl, "COPYING.LESSER": lgpl3}, License{ID: "LGPL-3.0", File: "COPYING.LESSER"}},
		"a notice":       {map[string]string{"LICENSE": gplNotice}, License{ID: "GPL-2.0", File: "LICENSE", Copyleft: true}},
		"MPL":            {map[string]string{"LICENSE": mpl}, License{ID: "MPL-2.0", File: "LICENSE"}},
		"Apache":         {map[string]string{"LICENSE": apache}, License{ID: "Apache-2.0", File: "LICENSE"}},
		"Apache, notice": {map[string]string{"LICENSE": "Copyright 2020 Somebody\n" + apacheNotice}, License{ID: "Apache-2.0", File: "LICENSE"}},
		"two that allow": {map[string]string{"LICENSE": mit + "\n" + apacheNotice}, License{ID: "Apache-2.0, MIT", File: "LICENSE"}},
		"two files":      {map[string]string{"LICENSE-MIT": mit, "LICENSE-APACHE": apache}, License{ID: "Apache-2.0, MIT", File: "LICENSE-APACHE"}},
		"with others'":   {map[string]string{"LICENSE": mit, "LICENSE-3rdparty.txt": gpl, "license.go": "package x"}, License{ID: "MIT", File: "LICENSE"}},

		// To choose from is not to have to take all.
		"a choice":              {map[string]string{"LICENSE": "Dual licensed under the MIT or GPL Version 2 licenses."}, License{ID: "MIT OR GPL-2.0", File: "LICENSE"}},
		"a choice and a title":  {map[string]string{"LICENSE": "Dual licensed under the MIT or GPL Version 2 licenses. GNU General Public License version 2"}, License{ID: "MIT OR GPL-2.0", File: "LICENSE"}},
		"a choice and texts":    {map[string]string{"LICENSE": "This library is dual-licensed under the MIT or GPL Version 2 licenses.\n" + mit + gpl2}, License{ID: "MIT OR GPL-2.0", File: "LICENSE"}},
		"a choice of the same":  {map[string]string{"LICENSE": "Licensed under either the GPL v2 or the AGPL v3."}, License{ID: "GPL-2.0 OR AGPL-3.0", File: "LICENSE", Copyleft: true}},
		"a choice of no number": {map[string]string{"LICENSE": "Dual licensed under the MIT or GPL licenses."}, License{File: "LICENSE", Unknown: "?"}},
		"both of them":          {map[string]string{"LICENSE": "Dual licensed under the MIT and GPL Version 2 licenses."}, License{File: "LICENSE", Unknown: "?"}},
		"no choice":             {map[string]string{"LICENSE": "This is not dual licensed under the MIT or GPL Version 2 licenses."}, License{File: "LICENSE", Unknown: "?"}},
		"a choice for a part":   {map[string]string{"LICENSE": "The parser is dual licensed under the MIT or GPL Version 2 licenses, some files are not."}, License{File: "LICENSE", Unknown: "?"}},
		"a choice, other text":  {map[string]string{"LICENSE": "Dual licensed under the MIT or GPL Version 2 licenses.\n" + agpl}, License{File: "LICENSE", Unknown: "?"}},

		"GPL and the exception": {map[string]string{"LICENSE": gpl2 + "\n" + classpath}, License{ID: "GPL-2.0 WITH Classpath-exception-2.0", File: "LICENSE"}},
		"GPL and an exception":  {map[string]string{"LICENSE": gpl2 + "\nAs a special exception, you may link it with OpenSSL."}, License{File: "LICENSE", Unknown: "?"}},
		"GPL and conditions":    {map[string]string{"LICENSE": gpl + "\nThis does not cover the folder doc."}, License{File: "LICENSE", Unknown: "?"}},

		// A mention is no license.
		"not the GPL":         {map[string]string{"LICENSE": "This is not released under the GNU General Public License version 3. All rights reserved."}, License{File: "LICENSE", Unknown: "?"}},
		"no GPL notice":       {map[string]string{"LICENSE": "It is not true that " + gplNotice}, License{File: "LICENSE", Unknown: "?"}},
		"a part of it":        {map[string]string{"LICENSE": "Proprietary. All rights reserved. Portions are licensed under the Apache License, Version 2.0."}, License{File: "LICENSE", Unknown: "?"}},
		"a part, with notice": {map[string]string{"LICENSE": "Proprietary. All rights reserved. Portions:\n" + apacheNotice}, License{File: "LICENSE", Unknown: "?"}},
		"files of it":         {map[string]string{"LICENSE": "The following files were ported from C and are covered by:\n" + mit + apacheNotice}, License{File: "LICENSE", Unknown: "?"}},
		"BSD that forbids":    {map[string]string{"LICENSE": "Redistribution and use in source and binary forms are not permitted without written consent."}, License{File: "LICENSE", Unknown: "?"}},
		"BSD and more":        {map[string]string{"LICENSE": strings.Replace(bsd2, "\nTHIS SOFTWARE IS", "\n   * Use in products that compete with the owner is not allowed to anybody, at any time or place, for any reason whatever it be, and ends all of the rights given here.\n\nTHIS SOFTWARE IS", 1)}, License{File: "LICENSE", Unknown: "?"}},
		"MIT for some":        {map[string]string{"LICENSE": strings.Replace(mit, "deal\nin the Software without", "deal\nnon-commercially in the Software without", 1)}, License{File: "LICENSE", Unknown: "?"}},
		"a title alone":       {map[string]string{"LICENSE": "Apache License Version 2.0"}, License{File: "LICENSE", Unknown: "?"}},
		"half of it":          {map[string]string{"LICENSE": gpl[:len(gpl)/2]}, License{File: "LICENSE", Unknown: "?"}},
		"MIT for schools":     {map[string]string{"LICENSE": strings.Replace(mit, "without restriction", "for schools", 1)}, License{File: "LICENSE", Unknown: "?"}},
		"MIT without selling": {map[string]string{"LICENSE": strings.Replace(mit, "sublicense, and/or sell", "and/or sublicense", 1)}, License{File: "LICENSE", Unknown: "?"}},
		"Apache for money":    {map[string]string{"LICENSE": inside(apache, "Any commercial use of the Work is forbidden without a paid agreement.")}, License{File: "LICENSE", Unknown: "?"}},
		"GPL without arms":    {map[string]string{"LICENSE": inside(gpl2, "The Program must not be part of a weapon.")}, License{File: "LICENSE", Unknown: "?"}},
		"GPL with its own":    {map[string]string{"LICENSE": inside(gpl2, "(This alternative is allowed only for noncommercial distribution.) These actions are\nprohibited by law if you do not accept this License.")}, License{ID: "GPL-2.0", File: "LICENSE", Copyleft: true}},
		"MPL with its own":    {map[string]string{"LICENSE": inside(mpl, "Except to the extent prohibited by statute or regulation, such")}, License{ID: "MPL-2.0", File: "LICENSE"}},
		"MIT names GPL":       {map[string]string{"LICENSE": mit + "Parts are under the GNU General Public License."}, License{File: "LICENSE", Unknown: "?"}},
		"MIT beside GPL":      {map[string]string{"LICENSE": mit + gpl}, License{File: "LICENSE", Unknown: "?"}},
		"a clause added":      {map[string]string{"LICENSE": "\"Commons Clause\" License Condition v1.0\n" + mit}, License{File: "LICENSE", Unknown: "?"}},
		"words of another":    {map[string]string{"LICENSE": mit + "\nИспользование в школах запрещено.\n"}, License{File: "LICENSE", Unknown: "?"}},
		"one's own words":     {map[string]string{"LICENSE": "All rights reserved."}, License{File: "LICENSE", Unknown: "?"}},
		"empty":               {map[string]string{"LICENSE": ""}, License{File: "LICENSE", Unknown: "?"}},
		"too long":            {map[string]string{"LICENSE": mit + strings.Repeat("and more\n", 8000)}, License{File: "LICENSE", Unknown: "?"}},
		"a folder of that":    {map[string]string{"LICENSE/a.txt": mit}, License{File: "LICENSE", Unknown: "?"}},
		"none":                {nil, License{Unknown: "?"}}, // go mod vendor would have left out LICENCE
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

// A file with a name of its own is a license file too, and one that is not
// read is not one that is missing.
func TestLicenses_FileNames(t *testing.T) {
	for name, want := range map[string]string{
		"MIT-LICENSE.txt": "MIT", "mit-license.md": "MIT", "LICENSE-thirdeye.txt": "MIT", "MIT.LICENSE": "MIT", "UNLICENSE": "MIT",
		"LICENSE.js": "?", "LICENSE-THIRD-PARTY.txt": "?", "third_party_licenses.md": "?", "check-licence.ts": "?", "COPYING.go": "?",
		"readme.md": "", "index.js": "",
	} {
		tr := newTree(t, map[string]string{"node_modules/x/package.json": "{}", "node_modules/x/" + name: mit})
		found, unseen := tr.licenses(npm("x"))
		if len(found) != 1 || len(unseen) != 0 {
			t.Errorf("%s: %+v, %+v", name, found, unseen)
			continue
		}
		if got := found[0]; got.ID != strings.Trim(want, "?") || (got.Unknown != "") != (want == "?") {
			t.Errorf("%s: got %+v, want %q", name, got, want)
		}
	}
}

func TestLicenses_HasALimitOfItsOwn(t *testing.T) {
	old := lookFor
	defer func() { lookFor = old }()
	lookFor = time.Nanosecond
	tr := newTree(t, map[string]string{"node_modules/x/package.json": `{"license": "MIT"}`})
	found, unseen := tr.licenses(npm("x"), npm("y"))
	if len(found) != 0 || len(unseen) != 2 || !strings.Contains(unseen[0].Unseen, "time") {
		t.Errorf("found %+v, unseen %+v", found, unseen)
	}
}
