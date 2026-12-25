package checks

import (
	"slices"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

// swallowedCatches finds the catch clauses that do nothing, or give back
// nothing, and do not say why.
func swallowedCatches(f *rules.File) []fault {
	if scriptIsMinified(f) {
		return nil
	}
	root, err := f.Tree()
	if err != nil {
		return nil
	}
	type clause struct {
		hit              fault
		try, first, last int
	}
	var found []clause
	commented := map[int]bool{}
	scriptWalk(f, root, func(n *sitter.Node, kind string, above []scriptAbove, fn *scriptFunc) bool {
		switch kind {
		case "comment":
			for l := scriptLine(n); l <= int(n.EndPoint().Row)+1; l++ {
				commented[l] = true
			}
		case "catch_clause":
			if len(above) == 0 {
				break
			}
			try := above[len(above)-1].node
			note := swallowedCatch(f, n.ChildByFieldName("body"))
			if body := try.ChildByFieldName("body"); note != "" && !swallowedTidiesUp(f, body) && !swallowedAsks(f, body) {
				found = append(found, clause{
					fault{rules.Hit{Kind: "empty_catch", Line: scriptLine(n), Symbol: fn.name, Subject: "catch", Note: note}, swallowedCallsIn(f, body)},
					scriptLine(try), scriptLine(n), int(n.EndPoint().Row) + 1,
				})
			}
		}
		return true
	})
	var faults []fault
	for _, c := range found {
		if !commented[c.try-1] && !commented[c.first-1] && !commented[c.first] && !commented[c.last] {
			faults = append(faults, c.hit)
		}
	}
	return faults
}

// swallowedCallsIn is where the calls of a try begin, its errors are theirs.
func swallowedCallsIn(f *rules.File, body *sitter.Node) (at []int) {
	f.Walk(body, func(n *sitter.Node) bool {
		switch kind := n.Type(); {
		case scriptIsFunc(kind):
			return false
		case kind == "call_expression", kind == "new_expression":
			at = append(at, int(n.StartByte()))
		}
		return true
	})
	return at
}

// swallowedStatements are the first statements of a block. comment says that
// something is said in it.
func swallowedStatements(f *rules.File, block *sitter.Node, most int) (statements []*sitter.Node, comment bool) {
	f.Walk(block, func(n *sitter.Node) bool {
		if block.Equal(n) {
			return true
		}
		switch {
		case n.Type() == "comment":
			comment = true
		case n.IsNamed() && len(statements) < most:
			statements = append(statements, n)
		}
		return false
	})
	return statements, comment
}

// swallowedCatch is what is wrong with the body of a catch, or "".
func swallowedCatch(f *rules.File, body *sitter.Node) string {
	if body == nil {
		return ""
	}
	statements, comment := swallowedStatements(f, body, 2)
	switch {
	case comment || len(statements) > 1:
		return ""
	case len(statements) == 0:
		return swallowedCatchNote
	case statements[0].Type() != "return_statement":
		return ""
	}
	value := statements[0].NamedChild(0)
	if value == nil {
		return swallowedCatchNilNote
	}
	switch value.Type() {
	case "null", "undefined":
		return swallowedCatchNilNote
	case "identifier", "string", "array", "object":
		switch strings.Join(strings.Fields(scriptText(f, value)), "") {
		case "undefined", `""`, "''", "[]", "{}":
			return swallowedCatchNilNote
		}
	}
	return ""
}

// swallowedAsks reports a try that only asks whether something is there, or is
// what it should be: the error is the answer no. So does one that gives back
// true, and one that calls nothing.
func swallowedAsks(f *rules.File, body *sitter.Node) bool {
	if body == nil {
		return false
	}
	asks, does, yes, calls := false, false, false, false
	f.Walk(body, func(n *sitter.Node) bool {
		name, kind := "", n.Type()
		if scriptIsFunc(kind) {
			return false
		}
		switch kind {
		case "return_statement":
			value := n.NamedChild(0)
			yes = yes || value != nil && value.Type() == "true"
			return true
		case "call_expression":
			callee := n.ChildByFieldName("function")
			if callee != nil && callee.Type() == "call_expression" {
				return true // require("x")(y)
			}
			name = scriptName(f, callee)
		case "new_expression":
			// What is made of a thing shows whether it can be: new URL(s).
			calls = true
			if scriptName(f, n.ChildByFieldName("constructor")) == "Promise" {
				does = true
			}
			asks = true
			return true
		default:
			return true
		}
		calls = true
		switch name {
		case "stat", "statSync", "lstat", "lstatSync", "access", "accessSync", "require", "resolve":
			asks = true
		case "String", "Boolean", "trim", "replace", "toString", "toLowerCase", "isFile", "isDirectory", "isSymbolicLink":
		default:
			does = true
		}
		return true
	})
	return yes || !calls || asks && !does
}

// swallowedTidiesUp reports a try that only lets go of something: that it was
// gone already is no trouble, as with a deferred Close.
func swallowedTidiesUp(f *rules.File, body *sitter.Node) bool {
	if body == nil {
		return false
	}
	statements, _ := swallowedStatements(f, body, 4)
	for _, s := range statements {
		if s.Type() != "expression_statement" {
			return false
		}
		call := s.NamedChild(0)
		if call != nil && call.Type() == "await_expression" {
			call = call.NamedChild(0)
		}
		if call == nil || call.Type() != "call_expression" {
			return false
		}
		words := goCodeWords(scriptName(f, call.ChildByFieldName("function")))
		if len(words) == 0 || !slices.Contains([]string{
			"close", "destroy", "kill", "unlink", "rm", "rmdir", "remove", "abort", "cancel", "end", "dispose", "terminate", "release",
			"disconnect", "stop", "revoke", "unref", "cleanup",
		}, words[0]) {
			return false
		}
	}
	return len(statements) > 0 && len(statements) < 4
}
