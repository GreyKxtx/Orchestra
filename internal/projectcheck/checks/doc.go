// Package checks holds the checks of a project's state, each in a file of its
// own that registers itself. There is no list of them anywhere: two checks
// made at the same time touch no file in common.
//
// To add one:
//
//  1. Make <category>_<name>.go and its test. The package is shared, so every
//     name in the file starts with the check's.
//  2. Call rules.Register from init. The line of the catalogue is there.
//  3. Put examples under testdata/<id of the line>/fires and .../silent. Each
//     folder in these two is a project of its own ("go", "typescript", or what
//     the case is about): the check must find something in each of the first
//     and nothing in each of the second. Every language it reads needs a
//     finding in one of the first and a file in one of the second; the four
//     script languages are one. An example must be looked at whole: one that
//     does not parse, or is mostly in another language, proves nothing and is
//     refused. A finding about two sides may name both files in its Places.
//     An example that cannot lie in the repository — a key, a folder Git
//     leaves out — is made by the check's test with example. Go files must be
//     formatted, here too. The order of layers is read from .orchestra.yml in
//     the example.
//  4. Try it on real projects, never to be named:
//     ORCH_TRIAL_DIR=<folder> ORCH_TRIAL_CHECK=<id> go test ./internal/projectcheck/checks -run TestTrial -v
//     Write what came of it in Trial, and set On when at least half of the
//     findings were right.
//
// When a check comes to find other things than before, raise its Rev.
//
// # Going through a file
//
// A project may hold a file made to hang what reads it, and nothing can stop a
// check from outside. Go through a tree with File.Walk or File.Inspect: they
// leave the check when the run is cancelled or its time is up, and Walk needs
// no recursion. Do not write a walk with Child(i): it is slow on a wide node
// and overflows on a deep one. A long loop of another kind calls
// File.Checkpoint.
//
//	func disabledHits(f *rules.File) []rules.Hit {
//		root, err := f.Tree()
//		if err != nil {
//			return nil // the run says it was not looked at
//		}
//		var hits []rules.Hit
//		f.Walk(root, func(n *sitter.Node) bool {
//			if n.Type() == "call_expression" && … {
//				hits = append(hits, rules.Hit{Kind: "disabled_test", Line: int(n.StartPoint().Row) + 1, …})
//			}
//			return true // false: not what is below it
//		})
//		return hits
//	}
//
// For Go it is f.Go() and f.Inspect. A Project check looks at its ctx itself.
//
// # What is not there
//
// A Join may find that something is absent: a call no server has a route for,
// a test whose helper compares nothing. In a file nobody could look at — half
// edited, too large — the missing thing may well be. The run therefore keeps a
// finding back while an unseen file could hold what it misses, and says that
// the line was not checked in full, with the files. Which files could is for
// the check to say, in CouldHold; without it any unseen file keeps back every
// finding, a broken fixture too, so a check that finds something should say:
//
//	rules.Join{
//		Collect: …,
//		Done:    …,
//		CouldHold: func(f arch.Finding, u rules.Unseen) bool {
//			if f.Kind != "missing_endpoint" {
//				return false // it rests on what was seen alone
//			}
//			// Routes are read from Go; those of fixtures are nobody's.
//			return u.Language == "go" && !rules.IsTestFile(u.Path)
//		},
//	}
//
// Done has the same files in p.Unseen, with the reason for each. The test of
// the examples makes the files of each one unreadable in turn: whatever the
// check then finds and did not find before is false. So a silent example of a
// Join should have the thing and what needs it in two files.
//
// # What may be said
//
// The value of a secret never leaves the function that found it: not in a
// Subject, a Note or a Why, and not in the error of a Project check, which is
// shown as it is. An error says what went wrong and never quotes a file; the
// errors of parsers do.
package checks
