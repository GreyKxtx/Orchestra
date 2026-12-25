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
			"The id says since then that it is no key by itself. " +
			"Two of the projects are vulnerable on purpose; without them 12 of 20 were right, and none of 7 values that look like a key.",
		Generated: true, // a key in a bundle is as open as one in the source
		File:      secretsIn,
	})
}

func secretsIn(f *rules.File) []rules.Hit {
	var hits []rules.Hit
	shown := secretsShown(f.Path)
	found := secretscan.Find(f.Path, string(f.Src))
	halves := secretsHalvesOf(found)
	for _, m := range found {
		f.Checkpoint()
		if h, ok := secretsHit(m, f.Test, shown, halves.beside(m.Line)); ok {
			h.Note += secretsCovers(m)
			hits = append(hits, h)
		}
	}
	f.Checkpoint()
	return hits
}

// secretsHit is what a match means, if anything. test: it is in a file that is
// there for the tests alone. shown: in one that shows how something is used.
// beside: the secret half of a key stands close to it.
func secretsHit(m secretscan.Match, test, shown, beside bool) (rules.Hit, bool) {
	h := rules.Hit{Line: m.Line, Subject: secretsSubject(m)}
	switch {
	case m.Example:
		return h, false
	case m.Known && m.Kind != "jwt":
		h.Kind = "known_key"
		fact := !test
		h.Grave = fact
		switch {
		case m.Kind == "google":
			// Pages and applications carry such a key to everyone who opens them,
			// and the form does not tell whether this one is meant for that.
			fact, h.Grave = false, false
			h.Note = "it may be meant to be public, as in a web page: look at what it is limited to, and whether it can call paid services"
		case m.Kind == "aws_id" && !beside:
			fact, h.Grave = false, false
			h.Note = "the name of a key, not the key: it lets nobody in without its secret; look where that is kept"
		case test:
			h.Note = "a key in this form, in a file of the tests: make one up when the test runs, and nobody takes it for real"
		case m.Kind == "stripe_test":
			h.Grave = false
			h.Note = "a key for tests: it moves no money, but whoever sees the file has it; read it from outside the project"
		default:
			h.Note = "whoever sees the file has the key: revoke it, and read the new one from outside the project"
		}
		h.Fact = &fact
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

// secretsCovers is what a person has to know who accepts a finding that no
// digest ties to its value: see secretsSubject.
func secretsCovers(m secretscan.Match) string {
	switch {
	case m.Digest != "":
		return ""
	case m.Name != "":
		return "; accepting it holds for any value under this name in this file"
	}
	return "; accepting it holds for any value of this kind in this file"
}

// secretsSubject says which secret of the file it is, and so what an acceptance
// by a person is for: a key written above an accepted one must not take its
// place. A key that a provider made is told by a piece of its digest, which
// leads nobody back to it. The value of anything else may be a word, and
// whoever has the digest could try words until one fits: that is told by the
// name beside it only, and equal ones by their order.
func secretsSubject(m secretscan.Match) string {
	switch {
	case m.Digest != "":
		return m.Kind + " " + m.Digest
	case m.Name != "":
		return m.Kind + " " + m.Name
	}
	return m.Kind
}
