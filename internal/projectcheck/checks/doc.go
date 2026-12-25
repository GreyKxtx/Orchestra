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
//     file in one of the second, and a finding in one of the first; the four
//     script languages are one. A finding about one side has none in the
//     languages of the other: there it will do that a finding is kept back
//     when the file in that language is hidden, see "What is not there". An
//     example must be looked at whole: one that does not parse, or is mostly in
//     another language, proves nothing and is refused. An example that cannot
//     lie in the repository — a key, a folder Git leaves out — is made by the
//     check's test with example. Go files must be formatted, here too. The
//     order of layers is read from .orchestra.yml in the example.
//  4. Try it on real projects, never to be named:
//     ORCH_TRIAL_DIR=<folder> ORCH_TRIAL_CHECK=<id> go test ./internal/projectcheck/checks -run TestTrial -v
//     Write what came of it in Trial, and set On when at least half of the
//     findings were right.
//
// When a check comes to find other things than before, raise its Rev.
//
// # A finding
//
// Places names every file the finding rests on, the one to look at first: the
// call, and the declaration in another file that makes it wrong. A finding is
// called fixed when it is not found and all of its files were looked at, so a
// file left out is one whose half-made edit "fixes" it:
//
//	f := rules.FindingOf(sub, call.Path, n, hit)
//	f.Places = append(f.Places, arch.Place{File: decl.Path, Line: decl.Line})
//
// Line 0 is the whole file, and a Place without a file the whole project: for
// what is missing altogether. That is called fixed only when no file at all
// was left unseen, so name files where there are any.
//
// Two findings of a file may be alike in all but the line. FindingsOf numbers
// them, if it gets all hits of a file at once; called for one hit at a time it
// calls each the first.
//
// A finding that is certain in a line that is suspicion by default says so in
// Fact. Nothing but a reader notices when it does not, except in the two lines
// the catalogue names as mixed.
//
// # Going through a file
//
// A project may hold a file made to hang what reads it, and nothing can stop a
// check from outside. Go through a tree with File.Walk or File.Inspect: they
// leave the check when the run is cancelled or its time is up, and Walk needs
// no recursion. Do not write a walk with Child(i): it is slow on a wide node
// and overflows on a deep one. A long loop of another kind calls
// File.Checkpoint, and one of a Done Project.Checkpoint.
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
// What compares many things once every file was seen — Done, Holds, a Project
// check — calls Project.Checkpoint in the loop.
// To go over the children of one node, Walk it and return false for each of
// them. A recursion over the types of go/ast by hand calls File.Checkpoint in
// every step: the tests do not see one that forgot.
//
// Do not recover: the check is left by a panic, and a check that catches it
// goes on for ever.
//
// Let go of the file. The tests see a node that is kept; they do not see a
// string. A piece of f.Src made without copying keeps the whole file, and
// n.Content or string(f.Src) cut into parts keep what they were cut from: of
// what is kept from a large piece, keep strings.Clone.
//
// # What is not there
//
// A Join or a Project check may find that something is absent: a call no server has a route for,
// a test whose helper compares nothing. In a file nobody could look at — half
// edited, too large — the missing thing may well be. The run therefore keeps a
// finding back while an unseen file could hold what it misses, and says that
// the line was not checked in full, with the files. Which files could is for
// the check to say, in CouldHold; without it any unseen file keeps back every
// finding. That is safe, and mute on many a real project: a broken fixture or
// a large file of data somewhere is enough. So is a CouldHold that always says
// yes, and no test notices either. So a check that finds something should say:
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
// A Project check has a CouldHold of its own, beside Project. It is told of
// every file nobody can look at, in whatever language, and its line is called
// not checked in full only for those in its Langs, for those it asked for
// itself and for those that kept a finding back.
//
// Done and Project have these files in p.Unseen, with the reason for each. What
// a check reads itself with p.Read comes on top: when it gets no go.mod, there
// is none, or nobody could read it. It need not tell the two apart. It finds
// what it would without the file, and the run keeps that back in the second
// case. "Not about this project" is not believed either, then or when a file
// the check should have been shown could not be looked at. A file it got and
// could make nothing of — a package.json that is no JSON — only the check
// knows of: it names it in Outcome.Unseen, and says so in Partial. The graph
// takes in what it can of a file half edited, and a Project check is not told.
//
// The test of the examples makes the files of each one unreadable in turn, and
// takes them out of the graph. Whatever the check then finds and did not find
// before is false. Whatever it then no longer finds must be kept back or name
// the file in its Places. So a silent example should have the thing and what
// needs it in two files: in one, both are hidden at once.
//
// # A way through the code
//
// security.tainted_path says nothing unless the source, the way and the place
// are all in sight, and nothing once anybody has decided by the value, by what
// was made of it or by what it is a part of. It rather misses a fault than
// tells of one that is none. What it misses:
//
//   - a poor check: strings.HasPrefix, the length, the error of url.Parse are
//     all believed. Whether there is a value at all is no check, nor is the
//     error of os.Stat or of decoding;
//   - http.ServeFile given a value of the form: it looks at the path of the
//     request alone. It is silent with http.FileServer, os.DirFS and os.Root;
//   - values in fields of a struct the program made, in a strings.Builder or in
//     variables of the package; clients in fields and variables of the package;
//     middleware, and routers other than those it names;
//   - a variable set in two branches: the last one in the text counts. A check
//     counts in all of the function after it, in whichever branch it is, but
//     two closures with a request each are two;
//   - more than one call on the way, a call through an interface or a variable,
//     and a function declared in more files than a finding can name.
//
// And what it may tell of wrongly, for it does not see the check: a function
// that is given the request and says whether it will do (allowed(r)), one that
// panics or ends the request and gives nothing back (must(a)), a check in a
// function that wraps the handler, one that a tag of a field asks of whoever
// decodes ("oneof=…"). http.ServeMux makes the path of a request
// clean before a handler sees it, so r.URL.Path put after a folder may be
// harmless there.
//
// # What may be said
//
// The value of a secret never leaves the function that found it: not in a
// Subject, a Note or a Why, and not in the error of a Project check, which is
// shown as it is. An error says what went wrong and never quotes a file; the
// errors of parsers do.
package checks
