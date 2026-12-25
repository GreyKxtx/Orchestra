package checks

import (
	"github.com/orchestra/orchestra/internal/projectcheck/rules"
	"github.com/orchestra/orchestra/internal/secretscan"
)

// security.secrets finds the keys that lie in the files of a project. What
// looks like a key is for package secretscan to say; here is what it means for
// the project. A match brings no value with it, and none is read here: the
// value must not get into a finding, a log or an error.
//
// What secretscan hides for its look alone, a random string with no name, is
// not said: in the trial these were hashes, public keys and parts of addresses,
// but for examples in documents.
func init() {
	rules.Register(rules.Check{
		Sub: "security.secrets", Rev: 1, On: true,
		Trial: "11 public projects (3 Go, 5 JavaScript and TypeScript, 2 Python, 1 PHP), 37 findings, 26 right: " +
			"16 of 17 known keys and 10 of 20 values that look like one. Wrong were an id in a comment, hashes of passwords, " +
			"a token in a description of an interface and keys of servers that live for one run of the tests. " +
			"Two of the projects are vulnerable on purpose; without them 12 of 20 were right, and none of 7 values that look like a key.",
		Generated: true, // a key in a bundle is as open as one in the source
		File:      secretsIn,
	})
}

func secretsIn(f *rules.File) []rules.Hit {
	var hits []rules.Hit
	shown := secretsShown(f.Path)
	for _, m := range secretscan.Find(f.Path, string(f.Src)) {
		f.Checkpoint()
		if h, ok := secretsHit(m, f.Test, shown); ok {
			hits = append(hits, h)
		}
	}
	f.Checkpoint()
	return hits
}

// secretsHit is what a match means, if anything. test: it is in a file that is
// there for the tests alone. shown: in one that shows how something is used.
func secretsHit(m secretscan.Match, test, shown bool) (rules.Hit, bool) {
	h := rules.Hit{Line: m.Line, Subject: m.Kind}
	switch {
	case m.Example:
		return h, false
	case m.Known && m.Kind != "jwt":
		h.Kind = "known_key"
		if test {
			h.Note = "a key in this form, in a file of the tests: make one up when the test runs, and nobody takes it for real"
			return h, true
		}
		fact := true
		h.Fact, h.Grave = &fact, true
		h.Note = "whoever sees the file can use the key: revoke it, and read the new one from outside the project"
		return h, true
	case test || shown || m.Kind == "random" || !m.Random:
		return h, false
	}
	h.Kind = "secret_like"
	switch m.Kind {
	case "jwt":
		h.Note = "a signed token: it lets in whoever has it for as long as it holds"
	case "url_password":
		h.Note = "a password in an address that nobody would think up: it looks real"
	default:
		h.Note = "a long random value in a place for a secret: it looks real"
	}
	return h, true
}
