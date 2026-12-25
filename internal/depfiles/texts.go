package depfiles

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// A license is told by its first words, its last ones and the length between
// them, if nothing in it forbids what the known text does not, or from the
// notice its authors give for it. What stands around it in the file must have
// nothing to say: a title, who has the copyright, an address. A file that says
// more may take back what the text gives or mean only a part, and is unknown.

// body is a whole license as it stands in a file, by its first and last words
// and the length between them, with room for what copies differ in.
type body struct {
	id          string // "" when variant tells it
	first       string
	last        []string // the last one within the length counts
	least, most int
	variant     func(text string) string // "" for one with other conditions
}

// Longer ones first: they name the others.
var bodies = []body{
	{id: "SSPL-1.0", first: "server side public license version 1, october 16, 2018", last: []string{"end of terms and conditions"}, least: 27000, most: 30300},
	{id: "AGPL-3.0", first: "gnu affero general public license version 3, 19 november 2007", last: []string{"end of terms and conditions", "www.gnu.org/licenses/"}, least: 29400, most: 35000},
	{id: "LGPL-2.1", first: "gnu lesser general public license version 2.1, february 1999", last: []string{"end of terms and conditions", "that s all there is to it!"}, least: 22200, most: 26900},
	{id: "LGPL-2.0", first: "gnu library general public license version 2, june 1991", last: []string{"end of terms and conditions", "that s all there is to it!"}, least: 21200, most: 25700},
	{id: "LGPL-3.0", first: "gnu lesser general public license version 3, 29 june 2007", last: []string{"to choose that version for the library"}, least: 6700, most: 7700},
	{id: "GPL-3.0", first: "gnu general public license version 3, 29 june 2007", last: []string{"end of terms and conditions", "why-not-lgpl.html"}, least: 29400, most: 35600},
	{id: "GPL-2.0", first: "gnu general public license version 2, june 1991", last: []string{"end of terms and conditions", "ty coon, president of vice", "instead of this license"}, least: 13800, most: 18300},
	{id: "GPL-1.0", first: "gnu general public license version 1, february 1989", last: []string{"end of terms and conditions", "that s all there is to it!"}, least: 9000, most: 12700},
	{id: "MPL-2.0", first: "mozilla public license version 2.0", last: []string{"by the mozilla public license, v. 2.0"}, least: 13400, most: 15800},
	{id: "EPL-2.0", first: "eclipse public license - v 2.0", last: []string{"notices of copyright ownership", "to this agreement"}, least: 12000, most: 14600},
	{id: "EPL-1.0", first: "eclipse public license - v 1.0", last: []string{"in any resulting litigation"}, least: 10400, most: 11700},
	{id: "CC-BY-4.0", first: "attribution 4.0 international", last: []string{"contacted at creativecommons.org"}, least: 15000, most: 19500},
	{id: "CC0-1.0", first: "cc0 1.0 universal", last: []string{"this cc0 or use of the work"}, least: 6300, most: 7300},
	{id: "Apache-2.0", first: "apache license version 2.0, january 2004", last: []string{"end of terms and conditions", "limitations under the license"}, least: 8400, most: 10700},
	{id: "Apache-2.0", first: "licensed under the apache license, version 2.0 (the license )", last: []string{"limitations under the license"}, least: 450, most: 700},
	{id: "BSL-1.0", first: "boost software license - version 1.0", last: []string{"dealings in the software"}, least: 1200, most: 1420},
	{id: "Unlicense", first: "this is free and unencumbered software released into the public domain", last: []string{"dealings in the software", "please refer to http://unlicense.org", "please refer to https://unlicense.org", "please refer to <https://unlicense.org", "please refer to <http://unlicense.org"}, least: 1050, most: 1260},
	{id: "Zlib", first: "this software is provided as-is", last: []string{"from any source distribution"}, least: 700, most: 880},
	{id: "WTFPL", first: "do what the fuck you want to public license", last: []string{"you just do what the fuck you want to"}, least: 200, most: 480},
	{first: "permission is hereby granted, free of charge, to any person obtaining a copy", last: []string{"in the software"}, least: 780, most: 1110, variant: variantOfMIT},
	{first: "permission to use, copy, modify, and/or distribute this software for any purpose with or without fee is hereby granted", last: []string{"performance of this software"}, least: 540, most: 760, variant: variantOfISC},
	{first: "permission to use, copy, modify, and distribute this software for any purpose with or without fee is hereby granted", last: []string{"performance of this software"}, least: 540, most: 760, variant: variantOfISC},
	{first: "redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met", last: []string{"possibility of such damage"}, least: 1100, most: 1900, variant: variantOfBSD},
}

// forbidding are words of conditions no known license has, once its own are
// taken out. A license with a sentence put in or changed is looked for by
// them only: what stands between its first and last words is not compared.
var (
	forbidding = regexp.MustCompile(`non-?commercial|commercial (?:use|purpose|entit|product|gain|service|customer|licen)|for[- ]profit|` +
		`paid (?:agreement|licen|subscription|plan)|military|nuclear|weapon|forbidden|prohibited|non-production|production use|` +
		`evaluation (?:purpose|only)|not permitted|(?:may|must|shall|can) ?not (?:sell|host|be sold)`)
	itsOwn = regexp.MustCompile(`occasionally and noncommercially|only for noncommercial distribution|commercial or non-commercial|` +
		`these actions are prohibited by law|facilitate the commercial use of the program|in a commercial product offering|` +
		`including without limitation commercial purposes|to the extent prohibited by statute`)
)

const allOfMIT = "without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies"

// added are words the short licenses do not have.
var added = regexp.MustCompile(`commercial|military|nuclear|consent|unless|except|\bonly\b|allowed|prohibit`)

func variantOfMIT(text string) string {
	switch {
	case strings.Contains(text, "used for good, not evil"):
		return "JSON"
	case added.MatchString(text) || !strings.Contains(text, allOfMIT):
		return ""
	case strings.Contains(text, "the above copyright notice and this permission notice"):
		return "MIT"
	case !strings.Contains(text, "subject to the following"):
		return "MIT-0"
	}
	return ""
}

func variantOfISC(text string) string {
	switch {
	case added.MatchString(text):
		return ""
	case strings.Contains(text, "granted, provided that the above copyright notice"):
		return "ISC"
	case !strings.Contains(text, "provided that"):
		return "0BSD"
	}
	return ""
}

func variantOfBSD(text string) string {
	switch {
	case added.MatchString(text):
	case strings.Contains(text, "all advertising materials mentioning"):
		return "BSD-4-Clause"
	case strings.Contains(text, "neither the name") || strings.Contains(text, "may not be used to endorse"):
		if len(text) < 1650 {
			return "BSD-3-Clause"
		}
	case len(text) < 1310:
		return "BSD-2-Clause"
	}
	return ""
}

var (
	marks = regexp.MustCompile("[\\s*#>_=`\"“”‘’']+")
	// ownerLine says whose it is and nothing more.
	ownerLine = regexp.MustCompile(`(?i)^[\s*#/;>-]*(?:copyright|©|\(c\))`)
	address   = regexp.MustCompile(`<?(?:https?://|www\.)\S+|<?\S+@\S+`)
	// telling are words that may change what a license says or what it covers.
	telling = regexp.MustCompile(`licen[cs]|gpl\b|permi[st]|propriet|commercial|copied|copying|modif|distribut|restrict|terms|condition|clause|except|` +
		`warrant|prohibit|forbid|allow|consent|grant|public domain|\bnot\b|n t\b|\bno\b|\bmay\b|\bmust\b|\bonly\b|\bfiles?\b|\bparts?\b|portion|component|` +
		`bundl|includ|contain|third|\bcode\b|\bunder\b|reserved|cover|folder|director|applies`)
	gnuNotice = regexp.MustCompile(`(?:this [a-z]+ is free software[:;,.]? )?you can redistribute it and/or modify it under the terms of the ` +
		`gnu (affero |lesser |library )?general public license as published by the free software foundation[:;,]? (?:either )?version ([1-3](?:\.[01])?)` +
		`(?: of the license)?(?:,? or \(?at your option\)? any later version)?`)
	gnuRest = regexp.MustCompile(`this [a-z]+ is distributed in the hope that it will be useful.{0,250}? for more details|` +
		`you should have received a copy of the gnu .{0,250}?(?:/licenses/?|\busa\b)`)
	linkingClause = regexp.MustCompile(`(?:linking this library statically or dynamically .{0,250}? cover the whole combination\. )?` +
		`as a special exception, the copyright holders of this (?:library|program|software) give you permission to link this (?:library|program|software) ` +
		`with independent modules.{0,900}? delete this exception statement from your version`)
)

const (
	aLicense = `(?:mit|expat|isc|(?:new )?bsd|` +
		`(?:apache(?: licen[cs]e)?|mozilla public licen[cs]e|mpl|gnu (?:affero |lesser )?general public licen[cs]e|[al]?gpl)(?:,?[ -]?(?:version |v)?[0-9](?:\.[0-9])?)?)`
	theWork = `(?:(?:this|the) (?:software|project|library|program|package|module|work) is )?`
)

// choice is a clause that offers one of two licenses.
var choice = regexp.MustCompile(theWork + `(?:dual[- ]licensed|licensed|available|released|distributed) under (?:the terms of )?` +
	`(?:either (?:of )?|your choice of )?(?:the )?(` + aLicense + `)(?: licen[cs]es?)? or (?:the )?(` + aLicense + `)(?: licen[cs]es?)?(?:,? at your option)?`)

var aNumber = regexp.MustCompile(`[0-9](?:\.[0-9])?$`)

// chosen is the id of a license as a choice names it, "" when it leaves open
// which it is.
func chosen(name string) string {
	number := aNumber.FindString(name)
	if number != "" && !strings.Contains(number, ".") {
		number += ".0"
	}
	numbered := ""
	switch {
	case name == "mit" || name == "expat":
		return "MIT"
	case name == "isc":
		return "ISC"
	case strings.HasSuffix(name, "bsd"):
		return "BSD"
	case strings.HasPrefix(name, "apache"):
		numbered = "Apache-"
	case strings.HasPrefix(name, "m"):
		numbered = "MPL-"
	case strings.HasPrefix(name, "agpl") || strings.HasPrefix(name, "gnu affero"):
		numbered = "AGPL-"
	case strings.HasPrefix(name, "lgpl") || strings.HasPrefix(name, "gnu lesser"):
		numbered = "LGPL-"
	default:
		numbered = "GPL-"
	}
	if number == "" || kindOf(numbered+number) == unknown {
		return ""
	}
	return numbered + number
}

// title is how a file may name the license whose text it has.
func title(id string) *regexp.Regexp {
	number := id[strings.LastIndexByte(id, '-')+1:]
	name := regexp.QuoteMeta(strings.ToLower(id)) + ` licen[cs]e`
	numbered := `,? (?:version |v)?` + regexp.QuoteMeta(strings.TrimSuffix(number, ".0")) + `(?:\.0)?`
	switch {
	case id == "MIT":
		name = `(?:mit/x11|mit|expat)(?: \(expat\))? licen[cs]e`
	case id == "MIT-0":
		name = `mit no attribution`
	case strings.HasPrefix(id, "BSD"):
		name = `(?:new |modified |revised |simplified |[234]-clause )?bsd(?: [234]-clause)?(?: new| revised| simplified)? licen[cs]e`
	case strings.HasPrefix(id, "GPL-"):
		name = `gnu general public licen[cs]e` + numbered
	case strings.HasPrefix(id, "AGPL-"):
		name = `gnu affero general public licen[cs]e` + numbered
	case strings.HasPrefix(id, "LGPL-"):
		name = `gnu lesser general public licen[cs]e` + numbered
	case strings.HasPrefix(id, "Apache-"):
		name = `apache licen[cs]e` + numbered
	case strings.HasPrefix(id, "CC"):
		name = `creative commons legal code`
	}
	return regexp.MustCompile(theWork + `(?:(?:released|licensed|distributed|available|provided) under (?:the terms of )?)?(?:the )?` +
		`(?:spdx-license-identifier: ` + regexp.QuoteMeta(strings.ToLower(id)) + `(?: |$)|` + name + `(?: \([a-z0-9 .-]{1,20}\))?)`)
}

// recognise tells the license of a file.
func recognise(data []byte) License {
	refuse := func(why string) License { return License{Unknown: why} }
	const other = "its text is not one of a license this program knows"

	text := plain(string(data))
	if text == "" {
		return refuse("the file is empty")
	}
	var ids []string
	for _, b := range bodies {
		for range mostTexts {
			start, end := b.in(text)
			if end == 0 {
				break
			}
			id := b.id
			if forbidding.MatchString(itsOwn.ReplaceAllString(text[start:end], " ")) {
				id = ""
			} else if b.variant != nil {
				id = b.variant(text[start:end])
			}
			if id == "" {
				return refuse("its text has conditions this program does not know")
			}
			ids = append(ids, id)
			text = text[:start] + " | " + text[end:]
		}
	}
	if m := gnuNotice.FindStringSubmatch(text); m != nil {
		id := map[string]string{"": "GPL-", "affero ": "AGPL-", "lesser ": "LGPL-", "library ": "LGPL-"}[m[1]] + m[2]
		if !strings.Contains(m[2], ".") {
			id += ".0"
		}
		if kindOf(id) == unknown {
			return refuse(other)
		}
		ids = append(ids, id)
		text = gnuRest.ReplaceAllString(gnuNotice.ReplaceAllString(text, " | "), " | ")
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)

	var offered []string
	if at := choice.FindStringSubmatchIndex(text); at != nil {
		offered = []string{chosen(text[at[2]:at[3]]), chosen(text[at[4]:at[5]])}
		text = text[:at[0]] + " | " + text[at[1]:]
		if slices.Contains(offered, "") {
			return refuse("it offers a choice of licenses, and not all of them are clear")
		}
		for _, id := range ids {
			if !slices.ContainsFunc(offered, func(o string) bool { return o == id || o == "BSD" && strings.HasPrefix(id, "BSD-") }) {
				return refuse("it offers a choice of licenses, and has the text of another")
			}
		}
	}
	linked := false
	if len(ids) == 1 && offered == nil && strings.HasPrefix(ids[0], "GPL-") && linkingClause.MatchString(text) {
		linked = true
		text = linkingClause.ReplaceAllString(text, " | ")
	}
	if len(ids) == 0 && offered == nil {
		return refuse(other)
	}
	if !saysNothing(text, append(slices.Clone(ids), offered...)) {
		return refuse("there is more in the file than the text of a license")
	}
	switch {
	case offered != nil:
		return named(strings.Join(offered, " OR "))
	case linked:
		return named(ids[0] + " WITH Classpath-exception-2.0")
	}
	var all []License
	for _, id := range ids {
		all = append(all, named(id))
	}
	return together(all)
}

func named(id string) License {
	l := License{}
	l.ID, l.Copyleft, l.Unknown = expression(id)
	return l
}

// plain is a text without what copies of it differ in: case, line ends,
// marks, and the lines that say who has the copyright.
func plain(text string) string {
	var s strings.Builder
	for line := range strings.Lines(text) {
		if ownerLine.MatchString(line) && len(line) < 200 {
			line = strings.ReplaceAll(strings.ToLower(line), "all rights reserved", "")
			if !telling.MatchString(address.ReplaceAllString(line, "")) {
				continue
			}
		}
		s.WriteString(line)
	}
	return strings.TrimSpace(marks.ReplaceAllString(strings.ToLower(s.String()), " "))
}

// in finds the license in a text; end is 0 when it is not there whole.
func (b body) in(text string) (start, end int) {
	start = strings.Index(text, b.first)
	if start < 0 {
		return 0, 0
	}
	within := text[start:min(len(text), start+b.most)]
	for _, last := range b.last {
		if at := strings.LastIndex(within, last); at >= 0 && at+len(last) >= b.least {
			end = max(end, start+at+len(last))
		}
	}
	return start, end
}

// saysNothing reports that what is left of a file beside its licenses has no
// say in them.
func saysNothing(text string, ids []string) bool {
	text = address.ReplaceAllString(text, " ")
	for _, id := range ids {
		text = title(id).ReplaceAllString(text, " ")
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "all rights reserved", " "))
	text = strings.TrimSpace(strings.TrimPrefix(text, "software "))
	for _, heading := range []string{"license agreement", "license", "licence"} {
		text = strings.TrimPrefix(text, heading)
	}
	foreign := strings.ContainsFunc(text, func(r rune) bool { return unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) })
	return len(text) < 1000 && !foreign && !telling.MatchString(text)
}
