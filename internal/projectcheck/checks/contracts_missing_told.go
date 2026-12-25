package checks

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// contractsMostNamed is how many servers and folders the note names.
const contractsMostNamed = 5

// contractsTold is what becomes of the calls that were read: of those of a
// kind, _read is the sum of all the others.
type contractsTold struct {
	counts  map[string]int
	hosts   []string       // the named servers nothing is compared of
	folders map[string]int // the applications without a call that has a route here, and their calls
}

func (t *contractsTold) add(reason string, n int) {
	if n > 0 {
		t.counts[reason] += n
	}
}

// contractsReasons are what the note says of the calls that are neither
// answered nor on the list: what was seen, and no more than that.
var contractsReasons = []struct{ count, one, more, is string }{
	{"addresses_no_route", "address", "addresses", "not compared: no route is seen"},
	{"addresses_named", "address", "addresses", "found in another file that may serve, in a way that is not read"},
	{"addresses_unparsed", "address", "addresses", "found in a language that is not read"},
	{"addresses_below", "address", "addresses", "below files, a profiler or a proxy, and what is there is not read"},
	{"addresses_files", "address", "addresses", "of a file by its ending, and not compared"},
	{"addresses_top", "address", "addresses", "the top of a server, a single word or no path"},
	{"addresses_unread", "address", "addresses", "known only while the program runs"},
	{"addresses_generated", "address", "addresses", "in generated code"},
	{"messages_no_handler", "call that may send a message", "calls that may send a message", "not compared: no handler of one is seen"},
	{"messages_of_others", "message", "messages", "named like those of the language server protocol or MCP"},
	{"messages_unparsed", "message", "messages", "found in a page or in a language that is not read"},
	{"messages_generated", "message", "messages", "in generated code"},
	{"messages_unread", "call that may send a message", "calls that may send a message", "of a name known only while the program runs"},
	{"messages_words", "call that may send a message", "calls that may send a message", "of a single word or a file"},
}

func (t *contractsTold) note() string {
	var said []string
	say := func(n int, one, more, is string) {
		switch n {
		case 0:
		case 1:
			said = append(said, "1 "+one+" is "+is)
		default:
			said = append(said, fmt.Sprintf("%d %s are %s", n, more, is))
		}
	}
	slices.Sort(t.hosts)
	hosts := slices.Compact(t.hosts)
	named := strings.Join(hosts[:min(len(hosts), contractsMostNamed)], ", ")
	if more := len(hosts) - contractsMostNamed; more > 0 {
		named += fmt.Sprintf(" and %d more", more)
	}
	n := t.counts["addresses_hosts"]
	say(n, "address", "addresses", map[bool]string{true: "of a server with a name", false: "of servers with a name"}[n == 1]+", and not compared: "+named)

	folders, rest := slices.Sorted(maps.Keys(t.folders)), 0
	for i, dir := range folders {
		if i < contractsMostNamed {
			say(t.folders[dir], "address", "addresses", "not compared: no call of "+dir+"/ has a route here, so its server may be another")
		} else {
			rest += t.folders[dir]
		}
	}
	if more := len(folders) - contractsMostNamed; more == 1 {
		say(rest, "address", "addresses", "not compared: no call of 1 more folder has a route here, so its server may be another")
	} else {
		say(rest, "address", "addresses", fmt.Sprintf("not compared: no call of %d more folders has a route here, so their servers may be others", more))
	}
	n = t.counts["addresses_driven"]
	say(n, "address", "addresses", "not compared: a script that drives a browser, or an extension of one, asks for "+map[bool]string{true: "it", false: "them"}[n == 1]+", so the server may be that of the page")
	for _, r := range contractsReasons {
		say(t.counts[r.count], r.one, r.more, r.is)
	}
	return strings.Join(said, "; ")
}
