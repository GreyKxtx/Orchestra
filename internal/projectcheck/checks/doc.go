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
//     and nothing in each of the second, and every language it reads needs a
//     firing one. An example that cannot lie in the repository — a key, a
//     folder Git leaves out — is made by the check's test with example. Go
//     files must be formatted, here too.
//  4. Try it on real projects, never to be named:
//     ORCH_TRIAL_DIR=<folder> ORCH_TRIAL_CHECK=<id> go test ./internal/projectcheck/checks -run TestTrial -v
//     Write what came of it in Trial, and set On when at least half of the
//     findings were right.
//
// When a check comes to find other things than before, raise its Rev.
package checks
