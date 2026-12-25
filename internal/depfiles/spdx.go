package depfiles

import (
	"regexp"
	"slices"
	"strings"
)

type licenseKind int

const (
	unknown licenseKind = iota
	free                // the program's own code may stay closed
	copyleft
)

// permissive are the licenses, in lower case, that ask nothing of a program's
// own code; the last ones ask to open changes of the library itself.
var permissive = func() map[string]bool {
	ids := map[string]bool{}
	for _, id := range strings.Fields(`
		mit mit-0 x11 isc 0bsd bsd bsd-1-clause bsd-2-clause bsd-2-clause-views bsd-3-clause bsd-3-clause-clear
		bsd-4-clause bsd-source-code bsd-2-clause-patent apache-1.1 apache-2.0 zlib libpng libpng-2.0 bsl-1.0
		unlicense wtfpl cc0-1.0 cc-by-3.0 cc-by-4.0 python-2.0 psf-2.0 python-2.0.1 artistic-1.0 artistic-2.0
		blueoak-1.0.0 upl-1.0 ncsa ms-pl postgresql unicode-dfs-2015 unicode-dfs-2016 unicode-3.0 curl openssl
		json afl-2.1 afl-3.0 ofl-1.1 ftl hpnd ijg w3c w3c-20150513 zpl-2.1 vim ruby php-3.01 mulanpsl-2.0
		mpl-1.1 mpl-2.0 mpl-2.0-no-copyleft-exception epl-1.0 epl-2.0 cddl-1.0 cddl-1.1 ms-rl
		lgpl-2.0 lgpl-2.1 lgpl-3.0`) {
		ids[id] = true
	}
	return ids
}()

var opening = regexp.MustCompile(`^(gpl-[123]\.0|agpl-[13]\.0|sspl-1\.0|osl-[123]\.[01]|eupl-1\.[012]|cecill-[12]\.[01]|cecill-2\.0|cpal-1\.0|rpl-1\.[15]|sleepycat|qpl-1\.0|cc-by-sa-[34]\.0)$`)

func kindOf(id string) licenseKind {
	id = strings.ToLower(id)
	id = strings.TrimSuffix(id, "+")
	id = strings.TrimSuffix(strings.TrimSuffix(id, "-only"), "-or-later")
	switch {
	case permissive[id]:
		return free
	case opening.MatchString(id):
		return copyleft
	}
	return unknown
}

// linking are the exceptions, in lower case, that let a closed program use the
// library.
var linking = []string{
	"classpath-exception-2.0", "gcc-exception-2.0", "gcc-exception-3.1", "gpl-3.0-linking-exception",
	"gpl-3.0-linking-source-exception", "linux-syscall-note", "openjdk-assembly-exception-1.0", "font-exception-2.0",
	"bison-exception-2.2", "autoconf-exception-2.0", "autoconf-exception-3.0", "libtool-exception",
	"wxwindows-exception-3.1", "ocaml-lgpl-linking-exception", "universal-foss-exception-1.0",
}

// spoken are names people write for the ones on the list of SPDX.
var spoken = map[string]string{
	"mit license": "MIT", "the mit license": "MIT", "the mit license (mit)": "MIT", "mit/x11": "MIT",
	"apache 2.0": "Apache-2.0", "apache 2": "Apache-2.0", "apache-2": "Apache-2.0", "apache2": "Apache-2.0",
	"apache license 2.0": "Apache-2.0", "apache license, version 2.0": "Apache-2.0", "apache license version 2.0": "Apache-2.0",
	"bsd-2": "BSD-2-Clause", "bsd 2-clause": "BSD-2-Clause", "simplified bsd": "BSD-2-Clause",
	"bsd-3": "BSD-3-Clause", "bsd 3-clause": "BSD-3-Clause", "new bsd": "BSD-3-Clause", "isc license": "ISC",
	"gplv2": "GPL-2.0", "gpl-2": "GPL-2.0", "gplv3": "GPL-3.0", "gpl-3": "GPL-3.0",
	"agplv3": "AGPL-3.0", "agpl-3": "AGPL-3.0", "lgplv3": "LGPL-3.0", "lgpl-3": "LGPL-3.0", "mpl 2.0": "MPL-2.0", "mplv2": "MPL-2.0",
}

var expressionText = regexp.MustCompile(`^[A-Za-z0-9.+\-() ]{1,300}$`)

// expression reads the license a library names for itself. What is not
// understood is not quoted: it may be any text.
func expression(field string) (id string, isCopyleft bool, why string) {
	const strange = "it names a license this program does not know"
	if id, ok := spoken[strings.ToLower(field)]; ok {
		return id, kindOf(id) == copyleft, ""
	}
	if strings.EqualFold(field, "UNLICENSED") {
		return "UNLICENSED", false, ""
	}
	if !expressionText.MatchString(field) {
		return "", false, strange
	}
	e := expr{words: strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ").Replace(field))}
	kind, ok := e.or(0)
	if !ok || len(e.words) > 0 || kind == unknown {
		return "", false, strange
	}
	return field, kind == copyleft, ""
}

type expr struct{ words []string }

func (e *expr) next(word string) bool {
	if len(e.words) == 0 || !strings.EqualFold(e.words[0], word) {
		return false
	}
	e.words = e.words[1:]
	return true
}

// or is a choice: one license that asks for nothing is enough.
func (e *expr) or(depth int) (licenseKind, bool) {
	var kinds []licenseKind
	for {
		k, ok := e.and(depth)
		if !ok {
			return unknown, false
		}
		if kinds = append(kinds, k); !e.next("OR") {
			break
		}
	}
	switch {
	case slices.Contains(kinds, free):
		return free, true
	case slices.Contains(kinds, unknown):
		return unknown, true
	}
	return copyleft, true
}

// and is all of them at once.
func (e *expr) and(depth int) (licenseKind, bool) {
	var kinds []licenseKind
	for {
		k, ok := e.one(depth)
		if !ok {
			return unknown, false
		}
		if kinds = append(kinds, k); !e.next("AND") {
			break
		}
	}
	switch {
	case slices.Contains(kinds, unknown):
		return unknown, true
	case slices.Contains(kinds, copyleft):
		return copyleft, true
	}
	return free, true
}

func (e *expr) one(depth int) (licenseKind, bool) {
	if e.next("(") {
		if depth > 50 {
			return unknown, false
		}
		k, ok := e.or(depth + 1)
		return k, ok && e.next(")")
	}
	if len(e.words) == 0 || slices.Contains([]string{")", "OR", "AND", "WITH"}, strings.ToUpper(e.words[0])) {
		return unknown, false
	}
	k := kindOf(e.words[0])
	e.words = e.words[1:]
	if e.next("WITH") {
		if len(e.words) == 0 {
			return unknown, false
		}
		if k == copyleft && slices.Contains(linking, strings.ToLower(e.words[0])) {
			k = free
		}
		e.words = e.words[1:]
	}
	return k, true
}

// marks are the words by which a text is known, after its marks and line ends
// are taken out; the narrower stand first. without is what must not be there as well.
var marks = []struct {
	id, has, and, without string
}{
	{"MIT", "permission is hereby granted, free of charge, to any person obtaining a copy", "the above copyright notice and this permission notice", "used for good, not evil"},
	{"JSON", "permission is hereby granted, free of charge, to any person obtaining a copy", "used for good, not evil", ""},
	{"MIT-0", "permission is hereby granted, free of charge, to any person obtaining a copy", "", "subject to the following"},
	{"ISC", "distribute this software for any purpose with or without fee is hereby granted", "provided that the above copyright notice", ""},
	{"0BSD", "distribute this software for any purpose with or without fee is hereby granted", "", "provided that"},
	{"BSD-4-Clause", "redistribution and use in source and binary forms", "all advertising materials mentioning", ""},
	{"BSD-3-Clause", "redistribution and use in source and binary forms", "neither the name", ""},
	{"BSD-3-Clause", "redistribution and use in source and binary forms", "may not be used to endorse", ""},
	{"BSD-2-Clause", "redistribution and use in source and binary forms", "", ""},
	{"Apache-2.0", "apache license version 2.0", "", ""},
	{"Apache-2.0", "apache license, version 2.0", "", ""},
	{"Unlicense", "this is free and unencumbered software released into the public domain", "", ""},
	{"CC0-1.0", "cc0 1.0 universal", "", ""},
	{"CC-BY-4.0", "attribution 4.0 international", "", "sharealike"},
	{"Zlib", "altered source versions must be plainly marked as such", "", ""},
	{"BSL-1.0", "boost software license - version 1.0", "", ""},
	{"WTFPL", "do what the fuck you want to public license", "", ""},
}

// Of the licenses that name each other the first in the text is the one it is.
var (
	titled = regexp.MustCompile(`(gnu (affero |lesser |library )?general public license|mozilla public license|eclipse public license)` +
		`(?: as published by the free software foundation)?[,;:]?(?: -)? (?:either )?\(?v(?:ersion |\.? ?)([0-9](?:\.[0-9])?)`)
	gnu        = regexp.MustCompile(`gnu (affero |lesser |library )?general public license`)
	restricted = []string{"commons clause", "business source license", "server side public license", "elastic license",
		"attribution-noncommercial", "attribution-sharealike", "polyform"}
	noise = regexp.MustCompile("[\\s*#>_=`\"“”‘’']+")
)

// recognise tells the licenses whose texts a file holds.
func recognise(data []byte) (ids []string, why string) {
	text := noise.ReplaceAllString(strings.ToLower(string(data)), " ")
	if strings.TrimSpace(text) == "" {
		return nil, "the file is empty"
	}
	for _, word := range restricted {
		if strings.Contains(text, word) {
			return nil, "its text has conditions this program does not know"
		}
	}
	told := map[string]bool{} // of one text the first that fits
	for _, m := range marks {
		if !told[m.has] && strings.Contains(text, m.has) && strings.Contains(text, m.and) && (m.without == "" || !strings.Contains(text, m.without)) &&
			!slices.Contains(ids, m.id) {
			told[m.has] = true
			ids = append(ids, m.id)
		}
	}
	m := titled.FindStringSubmatch(text)
	if m == nil && gnu.MatchString(text) {
		return nil, "its text names a license of GNU, but not which"
	}
	if m != nil {
		id := map[string]string{
			"gnu general public license": "GPL-", "gnu affero general public license": "AGPL-",
			"gnu lesser general public license": "LGPL-", "gnu library general public license": "LGPL-",
			"mozilla public license": "MPL-", "eclipse public license": "EPL-",
		}[m[1]] + m[3]
		if !strings.Contains(m[3], ".") {
			id += ".0"
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, "its text is not one of a license this program knows"
	}
	for _, id := range ids {
		if kindOf(id) == unknown {
			return nil, "its text is not one of a license this program knows"
		}
	}
	return ids, ""
}
