package checks

import (
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func weakScriptFaults(f *rules.File) []fault {
	if scriptIsMinified(f) {
		return nil
	}
	root, err := f.Tree()
	if err != nil {
		return nil
	}
	var faults []fault
	leaked := weakAsksWhetherLeaked(f)
	seen := map[*scriptFunc]*weakFunc{}
	var order []*weakFunc
	of := func(fn *scriptFunc) *weakFunc {
		w := seen[fn]
		if w == nil {
			w = newWeakFunc()
			seen[fn] = w
			order = append(order, w)
		}
		return w
	}
	type place struct {
		fn      *scriptFunc
		subject string
	}
	said := map[place]bool{}
	scriptWalk(f, root, func(n *sitter.Node, kind string, above []scriptAbove, fn *scriptFunc) bool {
		switch kind {
		case "identifier", "property_identifier", "shorthand_property_identifier":
			if weakProtocol(scriptText(f, n)) {
				of(fn).protocol = true
			}
		case "variable_declarator":
			w, name, value := of(fn), scriptName(f, n.ChildByFieldName("name")), n.ChildByFieldName("value")
			if name == "" || value == nil {
				break
			}
			delete(w.alias, name)
			delete(w.hashes, name)
			if password := weakScriptCarries(f, w, value); password != "" {
				w.alias[name] = password
			}
			if hash, at := weakScriptCreated(f, w, value); hash != "" {
				w.hashes[name], w.origins[name] = hash, at
			}
		case "pair", "assignment_expression":
			key, value := "key", "value"
			if kind != "pair" {
				key, value = "left", "right"
				if left := n.ChildByFieldName(key); scriptKind(left) == "identifier" {
					w, name := of(fn), scriptText(f, left)
					delete(w.alias, name)
					delete(w.hashes, name)
					if hash, at := weakScriptCreated(f, w, n.ChildByFieldName(value)); hash != "" {
						w.hashes[name], w.origins[name] = hash, at
					}
				}
			}
			if v := n.ChildByFieldName(value); v != nil && v.Type() == "false" &&
				scriptName(f, n.ChildByFieldName(key)) == "rejectUnauthorized" && !weakIsPermission(fn.name) && !weakScriptAsked(f, above) {
				faults = append(faults, fault{
					rules.Hit{Kind: "tls_off", Line: scriptLine(n), Symbol: fn.name, Subject: "rejectUnauthorized", Note: weakTLSNote},
					append(weakScriptSettingOf(above), int(n.StartByte())),
				})
			}
		case "call_expression":
			weakScriptCall(f, n, above, fn, of(fn))
			if subject := weakScriptRandom(f, n, above, fn); subject != "" && !said[place{fn, subject}] {
				said[place{fn, subject}] = true
				faults = append(faults, fault{rules.Hit{
					Kind: "weak_random", Line: scriptLine(n), Symbol: fn.name, Subject: subject,
					Note: strings.NewReplacer("%s can", "Math.random can", "%s", "crypto.getRandomValues or crypto.randomBytes").Replace(weakRandomNote),
				}, []int{int(n.StartByte())}})
			}
		}
		return true
	})
	if !leaked {
		for _, w := range order {
			faults = append(faults, w.faults()...)
		}
	}
	return faults
}

// weakScriptSettingOf is weakGoSettingOf for a script, where the literal is
// given to what uses it.
func weakScriptSettingOf(above []scriptAbove) (at []int) {
	for i := len(above) - 1; i >= 0; i-- {
		switch above[i].kind {
		case "object", "new_expression", "call_expression":
			at = append(at, int(above[i].from))
		case "pair", "arguments", "parenthesized_expression", "as_expression", "satisfies_expression":
		default:
			return at
		}
	}
	return at
}

func weakScriptAsked(f *rules.File, above []scriptAbove) bool {
	for i := len(above) - 1; i >= max(0, len(above)-20); i-- {
		if above[i].kind != "if_statement" {
			continue
		}
		cond := above[i].node.ChildByFieldName("condition")
		asked := false
		f.Walk(cond, func(n *sitter.Node) bool {
			switch n.Type() {
			case "identifier", "property_identifier":
				asked = asked || weakByPermission(scriptText(f, n))
			}
			return !asked
		})
		if asked {
			return true
		}
	}
	return false
}

// weakAlgorithm is a hash by what libraries call it.
func weakAlgorithm(name string) string {
	switch strings.ReplaceAll(strings.ToLower(name), "-", "") {
	case "md5":
		return "MD5"
	case "sha1":
		return "SHA-1"
	case "sha256":
		return "SHA-256"
	}
	return ""
}

// weakScriptCreated is the hash an expression goes on with, and where it was
// made: createHash("md5"), whatever was already written into it, or a name it
// was given.
func weakScriptCreated(f *rules.File, w *weakFunc, n *sitter.Node) (hash string, at int) {
	for range 8 {
		if n == nil {
			break
		}
		if n.Type() == "identifier" {
			name := scriptText(f, n)
			return w.hashes[name], w.origins[name]
		}
		if n.Type() != "call_expression" {
			break
		}
		callee := n.ChildByFieldName("function")
		switch scriptName(f, callee) {
		case "createHash":
			if args := scriptArgs(f, n); len(args) > 0 {
				return weakAlgorithm(scriptString(f, args[0])), int(n.StartByte())
			}
			return "", 0
		case "update":
			n = callee.ChildByFieldName("object")
		default:
			return "", 0
		}
	}
	return "", 0
}

func weakScriptCall(f *rules.File, call *sitter.Node, above []scriptAbove, fn *scriptFunc, w *weakFunc) {
	callee := call.ChildByFieldName("function")
	name := scriptName(f, callee)
	hash, at := "", int(call.StartByte())
	args := func() []*sitter.Node { return scriptArgs(f, call) }
	switch {
	case name == "timingSafeEqual":
		w.compares = true
	case name == "update" && callee.Type() == "member_expression":
		hash, at = weakScriptCreated(f, w, callee.ChildByFieldName("object"))
	case name == "digest" && callee.Type() == "member_expression" && scriptName(f, callee.ChildByFieldName("object")) == "subtle":
		if a := args(); len(a) == 2 {
			hash = weakAlgorithm(scriptString(f, a[0]))
			args = func() []*sitter.Node { return a[1:] }
		}
	default:
		hash = weakAlgorithm(name)
	}
	if hash == "" {
		return
	}
	w.sums++
	for i := len(above) - 1; i >= max(0, len(above)-20) && above[i].fn == fn; i-- {
		switch above[i].kind {
		case "for_statement", "for_in_statement", "while_statement", "do_statement":
			w.stretch = true
		}
	}
	for _, a := range args() {
		if password := weakScriptCarries(f, w, a); password != "" {
			w.add(at, int(call.StartByte()), scriptLine(call), hash, password, fn.name)
			return
		}
	}
	if weakHashesPasswords(fn.name) {
		w.add(at, int(call.StartByte()), scriptLine(call), hash, "", fn.name)
	}
}

// weakScriptCarries is weakGoCarries for a script.
func weakScriptCarries(f *rules.File, w *weakFunc, e *sitter.Node) string {
	found := ""
	see := func(name string, field bool) {
		if of := w.alias[name]; of != "" && !field {
			found = of
		} else if weakIsPassword(name, field) {
			found = name
		}
	}
	f.Walk(e, func(n *sitter.Node) bool {
		if found != "" {
			return false
		}
		switch n.Type() {
		case "identifier":
			see(scriptText(f, n), false)
		case "member_expression":
			see(scriptName(f, n), true)
			return false
		case "call_expression":
			callee := n.ChildByFieldName("function")
			switch scriptName(f, callee) {
			case "String", "encode", "from", "encodeURIComponent", "parse":
				for _, a := range scriptArgs(f, n) {
					switch a.Type() {
					case "identifier":
						see(scriptText(f, a), false)
					case "member_expression":
						see(scriptName(f, a), true)
					}
				}
			case "trim", "toString", "normalize", "concat", "toLowerCase", "toUpperCase":
				if callee.Type() == "member_expression" {
					switch x := callee.ChildByFieldName("object"); scriptKind(x) {
					case "identifier":
						see(scriptText(f, x), false)
					case "member_expression":
						see(scriptName(f, x), true)
					}
				}
			}
			return false
		case "arguments", "binary_expression", "template_string", "template_substitution", "parenthesized_expression",
			"as_expression", "non_null_expression", "satisfies_expression":
			return true
		}
		return false
	})
	return found
}

// weakScriptRandom is the secret a call of Math.random makes, or "".
func weakScriptRandom(f *rules.File, call *sitter.Node, above []scriptAbove, fn *scriptFunc) string {
	callee := call.ChildByFieldName("function")
	if callee == nil || callee.Type() != "member_expression" || scriptName(f, callee) != "random" ||
		scriptName(f, callee.ChildByFieldName("object")) != "Math" {
		return ""
	}
	target, long, filled := weakScriptTarget(f, call, above)
	switch {
	case target != "" && weakIsSecret(target, long, filled):
		return target
	case !weakIsDelay(target) && weakIsSecret(fn.name, false, false):
		return fn.name
	}
	return ""
}

// weakScriptTarget is weakGoTarget for a script; long says that the number is
// drawn from a thousand or more.
func weakScriptTarget(f *rules.File, call *sitter.Node, above []scriptAbove) (name string, long, filled bool) {
	at := call.StartByte()
	for i := len(above) - 1; i >= max(0, len(above)-24); i-- {
		in := above[i]
		switch in.kind {
		case "member_expression", "parenthesized_expression", "template_substitution", "template_string", "subscript_expression",
			"unary_expression", "as_expression", "non_null_expression", "satisfies_expression", "ternary_expression", "arguments", "array", "arrow_function":
			// An arrow function gets here only as an argument of what is let
			// through below.
		case "binary_expression":
			for _, side := range []string{"left", "right"} {
				if n := in.node.ChildByFieldName(side); n != nil && n.Type() == "number" {
					long = long || weakIsLong(scriptText(f, n))
				}
			}
			if op := in.node.ChildByFieldName("operator"); op != nil && strings.ContainsAny(op.Type(), "=<>&|") {
				return "", false, false
			}
		case "call_expression":
			callee := in.node.ChildByFieldName("function")
			if callee == nil {
				return "", false, false
			}
			if callee.StartByte() <= at && at < callee.EndByte() {
				continue // a method of the value
			}
			switch scriptName(f, callee) {
			case "floor", "round", "ceil", "trunc", "abs", "String", "Number", "parseInt", "btoa", "from", "map", "replace", "charAt", "concat", "push", "padStart":
			default:
				return "", false, false
			}
		case "variable_declarator", "assignment_expression", "augmented_assignment_expression", "pair", "public_field_definition", "field_definition":
			if left := in.node.ChildByFieldName("left"); left != nil {
				filled = left.Type() == "subscript_expression"
			}
			return scriptTarget(f, in), long, filled
		default:
			return "", false, false
		}
	}
	return "", false, false
}
