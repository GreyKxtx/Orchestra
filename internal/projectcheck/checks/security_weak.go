package checks

import (
	"bytes"
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"

	"github.com/orchestra/orchestra/internal/projectcheck/rules"
)

func init() {
	rules.Register(rules.Check{
		Sub: "security.weak_protection", Rev: 1,
		On:    true,
		Trial: "eight projects and two collections of some 280 packages each, in Go, TypeScript and JavaScript: 11 found, all looked at, 10 right",
		Langs: append([]string{"go"}, rules.Scripts...),
		File:  weakHits,
	})
}

const (
	weakHashNote   = "%s is made to be fast, so a stolen one is guessed fast: bcrypt, scrypt or argon2 are made for passwords"
	weakTLSNote    = "whoever stands in between can pass for the other side: the certificate is not checked"
	weakRandomNote = "%s can be foretold: a secret needs %s"
)

// weakHits finds passwords under a fast hash, connections that trust anybody,
// and secrets that can be foretold. It goes by names: what a value is for
// nothing else in one file tells. Tests may do all of it.
func weakHits(f *rules.File) []rules.Hit {
	switch {
	case f.Test:
		return nil
	case f.Language == "go":
		return weakGoHits(f)
	}
	return weakScriptHits(f)
}

// --- names ---

// weakIsPassword reports a name of a password itself: not of its hash, of a
// file with it, or of how long it is. A pwd alone is the working folder as
// often; field says that it is one of something, as in user.pwd.
func weakIsPassword(name string, field bool) bool {
	words := goCodeWords(name)
	for len(words) > 1 && slices.Contains([]string{"bytes", "byte", "str", "string", "text", "raw", "plain", "value", "val", "input", "buf", "data"}, words[len(words)-1]) {
		words = words[:len(words)-1]
	}
	if len(words) == 0 || slices.ContainsFunc(words, func(w string) bool {
		return slices.Contains([]string{"hash", "hashed", "encrypted", "encoded", "masked", "has", "is", "no", "without"}, w)
	}) {
		return false
	}
	last := strings.TrimRight(words[len(words)-1], "0123456789")
	switch last {
	case "pwd":
		return field || len(words) > 1
	case "pass":
		return len(words) == 1 || slices.Contains([]string{"user", "db", "admin", "login", "old", "new"}, words[len(words)-2])
	}
	return strings.HasSuffix(last, "password") || strings.HasSuffix(last, "passwd") || strings.HasSuffix(last, "passphrase")
}

// weakHashesPasswords reports a function that is there to hash passwords.
func weakHashesPasswords(name string) bool {
	_, method, ok := strings.Cut(name, ".")
	if !ok {
		method = name
	}
	words := goCodeWords(method)
	return slices.ContainsFunc(words, func(w string) bool {
		return slices.Contains([]string{"password", "passwd", "pwd", "passphrase"}, w)
	}) && slices.ContainsFunc(words, func(w string) bool {
		return slices.Contains([]string{"hash", "encrypt", "encode", "digest", "crypt", "md5", "sha1", "sha256"}, w)
	})
}

// weakIsSecret reports a name of what nobody may guess. of is what it is made
// with: a code alone may be any, one of six digits is sent to somebody. filled
// says that it is made byte by byte, as only keys are.
func weakIsSecret(name string, long, filled bool) bool {
	words := goCodeWords(name)
	for len(words) > 1 && slices.Contains([]string{"str", "string", "value", "bytes", "hex"}, words[len(words)-1]) {
		words = words[:len(words)-1]
	}
	if len(words) == 0 || slices.ContainsFunc(words, func(w string) bool {
		return slices.Contains([]string{"cancel", "render", "load", "page", "mock", "fake", "test", "dummy", "example", "sample", "demo"}, w)
	}) {
		return false
	}
	last := strings.TrimRight(words[len(words)-1], "0123456789")
	with := func(which ...string) bool {
		return slices.ContainsFunc(words[:len(words)-1], func(w string) bool { return slices.Contains(which, w) })
	}
	switch last {
	case "token", "secret", "salt", "nonce", "otp", "csrf", "xsrf", "apikey", "passcode", "pincode":
		return true
	case "key":
		return filled && len(words) == 1 ||
			with("api", "secret", "private", "encryption", "access", "auth", "session", "signing", "master", "license", "crypt", "aes", "hmac", "jwt")
	case "code":
		return long && len(words) == 1 ||
			with("verification", "verify", "auth", "login", "reset", "confirm", "confirmation", "sms", "otp", "invite", "invitation", "access", "security", "activation", "recovery", "pin")
	}
	return weakIsPassword(name, false)
}

// weakByPermission reports a condition on somebody's having asked for it.
func weakByPermission(name string) bool {
	return slices.ContainsFunc(goCodeWords(name), func(w string) bool {
		return slices.Contains([]string{"insecure", "skip", "verify", "unauthorized", "unsafe", "ignore", "selfsigned", "self"}, w)
	})
}

// weakIsPermission reports a function that is there to turn the check off.
func weakIsPermission(fn string) bool {
	return slices.ContainsFunc(goCodeWords(fn), func(w string) bool { return w == "insecure" || w == "skip" || w == "unsafe" })
}

// weakProtocol reports a name of a protocol that asks for a fast hash of the
// password: nobody using it can choose another.
func weakProtocol(name string) bool {
	if len(name) < 3 || len(name) > 60 {
		return false // most names, and quickly
	}
	return slices.ContainsFunc(goCodeWords(name), func(w string) bool {
		return slices.Contains([]string{"realm", "nonce", "cnonce", "challenge", "scramble", "ha1", "ha2"}, w)
	})
}

// --- hashes ---

// weakHash is a hash of a password a function makes, until all of the function
// was seen.
type weakHash struct {
	hit    rules.Hit
	sha256 bool
	guess  bool // only the name of the function says that it is one of a password
}

// weakFunc is what of a function tells whether its hashes are at fault.
type weakFunc struct {
	alias    map[string]string // other names a password goes by in it
	hashes   map[string]string // names of hashes that are written into
	origins  map[string]int
	found    []weakHash
	had      map[int]bool // where they are
	protocol bool         // it speaks one that asks for the hash
	sums     int
	verifies bool // it checks certificates in its own way
	compares bool // in the same time whatever is compared
	stretch  bool // a hash in a loop
}

func newWeakFunc() *weakFunc {
	return &weakFunc{alias: map[string]string{}, hashes: map[string]string{}, origins: map[string]int{}, had: map[int]bool{}}
}

// add notes the hash made at a place, once however often it is written into.
func (w *weakFunc) add(at, line int, algorithm, password, fn string) {
	if w.had[at] {
		return
	}
	w.had[at] = true
	subject := algorithm + " of " + password
	if password == "" {
		subject = algorithm + " in " + fn
	}
	w.found = append(w.found, weakHash{rules.Hit{
		Kind: "weak_hash", Line: line, Symbol: fn, Subject: subject, Note: strings.Replace(weakHashNote, "%s", algorithm, 1),
	}, algorithm == "SHA-256", password == ""})
}

func (w *weakFunc) hits() (hits []rules.Hit) {
	if w.protocol || w.compares && w.sums > 1 {
		return nil // hashed so that the two are as long as each other
	}
	for _, h := range w.found {
		// What only the function's name tells is one thing, and none beside
		// what the names of the values tell.
		if (!h.sha256 || !w.stretch) && (!h.guess || len(hits) == 0) {
			hits = append(hits, h.hit)
		}
	}
	return hits
}

// --- Go ---

var weakGoHashes = map[string]string{"crypto/md5": "MD5", "crypto/sha1": "SHA-1", "crypto/sha256": "SHA-256"}

func weakGoHits(f *rules.File) []rules.Hit {
	g, ok := goCodeOf(f)
	if !ok {
		return nil
	}
	var hits []rules.Hit
	leaked := weakAsksWhetherLeaked(f)
	sources := map[string]bool{} // variables of the file that math/rand answers for
	fns := g.funcs()
	for _, fn := range fns {
		if fn.decl == nil {
			weakGoSources(g, fn, sources)
		}
	}
	for _, fn := range fns {
		w := newWeakFunc()
		var off []rules.Hit
		mine := map[string]bool{}
		weakGoSources(g, fn, mine)
		said := map[string]bool{}
		g.walk(fn.node, func(n ast.Node, above []ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				w.protocol = w.protocol || weakProtocol(n.Name)
				w.verifies = w.verifies || n.Name == "VerifyPeerCertificate" || n.Name == "VerifyConnection"
			case *ast.KeyValueExpr:
				if k, ok := n.Key.(*ast.Ident); ok && k.Name == "InsecureSkipVerify" && weakIsTrue(n.Value) &&
					!weakGoAsked(g, fn, above) {
					off = append(off, rules.Hit{Kind: "tls_off", Line: g.line(n.Pos()), Symbol: fn.name, Subject: k.Name, Note: weakTLSNote})
				}
			case *ast.AssignStmt:
				if len(n.Lhs) != len(n.Rhs) {
					break
				}
				for i, l := range n.Lhs {
					if s, ok := l.(*ast.SelectorExpr); ok && s.Sel.Name == "InsecureSkipVerify" && weakIsTrue(n.Rhs[i]) && !weakGoAsked(g, fn, above) {
						off = append(off, rules.Hit{Kind: "tls_off", Line: g.line(n.Pos()), Symbol: fn.name, Subject: s.Sel.Name, Note: weakTLSNote})
					}
					id, ok := l.(*ast.Ident)
					if !ok {
						continue
					}
					delete(w.alias, id.Name)
					if password := weakGoCarries(g, fn, w, n.Rhs[i]); password != "" {
						w.alias[id.Name] = password
					}
					if call, ok := n.Rhs[i].(*ast.CallExpr); ok {
						if of, name := g.called(fn, call); name == "New" && weakGoHashes[of] != "" {
							w.hashes[id.Name], w.origins[id.Name] = weakGoHashes[of], int(call.Pos())
						}
					}
				}
			case *ast.CallExpr:
				weakGoCall(g, fn, w, n, above)
				if hit, ok := weakGoRandom(g, fn, n, above, func(name string) bool {
					return mine[name] || sources[name] && !fn.locals[name]
				}); ok && !said[hit.Subject] {
					said[hit.Subject] = true
					hits = append(hits, hit)
				}
			}
			return true
		})
		if !w.verifies {
			hits = append(hits, off...)
		}
		if !leaked {
			hits = append(hits, w.hits()...)
		}
	}
	return hits
}

// weakAsksWhetherLeaked reports the one service that wants the SHA-1 of a
// password: it says whether the password is known to thieves.
func weakAsksWhetherLeaked(f *rules.File) bool {
	return bytes.Contains(f.Src, []byte("pwnedpasswords"))
}

func weakIsTrue(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "true"
}

// weakGoAsked reports a place that is reached only when somebody asked for it.
func weakGoAsked(g *goCode, fn *goFunc, above []ast.Node) bool {
	if weakIsPermission(fn.name) {
		return true
	}
	for i := len(above) - 1; i >= max(0, len(above)-20); i-- {
		asked := false
		see := func(e ast.Node, also ...string) {
			g.f.Inspect(e, func(n ast.Node) bool {
				name := ""
				switch n := n.(type) {
				case *ast.Ident:
					name = n.Name
				case *ast.BasicLit:
					name = n.Value
				}
				asked = asked || weakByPermission(name) || slices.ContainsFunc(also, func(part string) bool { return strings.Contains(strings.ToLower(name), part) })
				return !asked
			})
		}
		switch s := above[i].(type) {
		case *ast.IfStmt:
			see(s.Cond)
		case *ast.SwitchStmt: // one of the ways there are to connect
			if s.Tag != nil {
				see(s.Tag, "tls", "ssl")
			}
		case *ast.CaseClause:
			for _, e := range s.List {
				see(e)
			}
		}
		if asked {
			return true
		}
	}
	return false
}

func weakGoCall(g *goCode, fn *goFunc, w *weakFunc, call *ast.CallExpr, above []ast.Node) {
	of, name := g.called(fn, call)
	if of == "crypto/subtle" && name == "ConstantTimeCompare" {
		w.compares = true
	}
	hash, at, args := "", int(call.Pos()), call.Args
	switch {
	case weakGoHashes[of] != "" && (name == "Sum" || name == "Sum256"):
		hash = weakGoHashes[of]
	case (of == "io" && name == "WriteString" || of == "fmt" && strings.HasPrefix(name, "Fprint")) && len(args) > 1:
		if id, ok := args[0].(*ast.Ident); ok {
			hash, at, args = w.hashes[id.Name], w.origins[id.Name], args[1:]
		}
	case of == "":
		s, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || s.Sel.Name != "Write" && s.Sel.Name != "Sum" {
			return
		}
		if id, ok := s.X.(*ast.Ident); ok {
			hash, at = w.hashes[id.Name], w.origins[id.Name]
		}
	}
	if hash == "" {
		return
	}
	w.sums++
	w.stretch = w.stretch || slices.ContainsFunc(above, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			return true
		}
		return false
	})
	for _, a := range args {
		if password := weakGoCarries(g, fn, w, a); password != "" {
			w.add(at, g.line(call.Pos()), hash, password, fn.name)
			return
		}
	}
	if weakHashesPasswords(fn.name) {
		w.add(at, g.line(call.Pos()), hash, "", fn.name)
	}
}

// weakGoCarries is the name of the password that is in a value as it is: put
// together with something, or in another type. What a function made of it is
// another thing.
func weakGoCarries(g *goCode, fn *goFunc, w *weakFunc, e ast.Expr) string {
	found := ""
	see := func(name string, field bool) {
		if found != "" {
			return
		}
		if of := w.alias[name]; of != "" && !field {
			found = of
		} else if weakIsPassword(name, field) {
			found = strings.Clone(name)
		}
	}
	g.f.Inspect(e, func(n ast.Node) bool {
		if found != "" {
			return false
		}
		switch n := n.(type) {
		case *ast.Ident:
			see(n.Name, false)
		case *ast.SelectorExpr:
			see(n.Sel.Name, true)
			return false
		case *ast.CallExpr:
			if len(n.Args) == 0 { // password.String(), form.Password()
				if s, ok := n.Fun.(*ast.SelectorExpr); ok {
					see(s.Sel.Name, true)
					if id, ok := s.X.(*ast.Ident); ok {
						see(id.Name, false)
					}
				}
				return false
			}
			return weakGoKeeps(g, fn, n)
		case *ast.FuncLit, *ast.CompositeLit, *ast.IndexExpr:
			return false
		}
		return true
	})
	return found
}

// weakGoKeeps reports a call whose arguments are in what it gives.
func weakGoKeeps(g *goCode, fn *goFunc, call *ast.CallExpr) bool {
	of, name := g.called(fn, call)
	switch of {
	case "fmt":
		return strings.HasPrefix(name, "Sprint")
	case "strings", "bytes", "strconv", "encoding/hex":
		return !slices.Contains([]string{"Contains", "Count", "Index", "Compare", "Equal", "EqualFold", "HasPrefix", "HasSuffix"}, name)
	}
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.ArrayType:
		return true
	case *ast.Ident:
		return !fn.locals[fun.Name] && slices.Contains([]string{
			"string", "append", "byte", "rune", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64",
		}, fun.Name)
	case *ast.SelectorExpr: // base64.StdEncoding.EncodeToString
		if x, ok := fun.X.(*ast.SelectorExpr); ok {
			of, _ := g.member(fn, x)
			return of == "encoding/base64" && fun.Sel.Name == "EncodeToString"
		}
	}
	return false
}

func weakIsGoRandom(of string) bool { return of == "math/rand" || of == "math/rand/v2" }

// weakGoSources are the names given to sources of math/rand.
func weakGoSources(g *goCode, fn *goFunc, into map[string]bool) {
	see := func(names []*ast.Ident, values []ast.Expr) {
		for i, v := range values {
			if call, ok := v.(*ast.CallExpr); ok && i < len(names) && names[i] != nil {
				if of, name := g.called(fn, call); weakIsGoRandom(of) && name == "New" {
					into[names[i].Name] = true
				}
			}
		}
	}
	g.f.Inspect(fn.node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.ValueSpec:
			see(n.Names, n.Values)
		case *ast.AssignStmt:
			names := make([]*ast.Ident, len(n.Lhs))
			for i, l := range n.Lhs {
				names[i], _ = l.(*ast.Ident)
			}
			see(names, n.Rhs)
		}
		return true
	})
}

// weakGoRandom is what a call of math/rand has to do with a secret.
func weakGoRandom(g *goCode, fn *goFunc, call *ast.CallExpr, above []ast.Node, source func(string) bool) (rules.Hit, bool) {
	of, name := g.called(fn, call)
	if of == "" {
		s, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return rules.Hit{}, false
		}
		if id, ok := s.X.(*ast.Ident); !ok || !source(id.Name) {
			return rules.Hit{}, false
		}
		of, name = "math/rand", s.Sel.Name
	}
	if !weakIsGoRandom(of) || slices.Contains([]string{"New", "NewSource", "NewPCG", "NewChaCha8", "Seed", "Shuffle", "Perm"}, name) {
		return rules.Hit{}, false
	}
	target, filled := "", false
	if name == "Read" && len(call.Args) == 1 {
		a := call.Args[0]
		if s, ok := a.(*ast.SliceExpr); ok {
			a = s.X
		}
		target, filled = goCodePath(a), true
	} else {
		target, filled = weakGoTarget(g, fn, call, above)
	}
	target = target[strings.LastIndex(target, ".")+1:]
	hit := rules.Hit{
		Kind: "weak_random", Line: g.line(call.Pos()), Symbol: fn.name,
		Note: strings.NewReplacer("%s can", "math/rand can", "%s", "crypto/rand").Replace(weakRandomNote),
	}
	switch _, method, _ := strings.Cut("."+fn.name[strings.LastIndex(fn.name, ".")+1:], "."); {
	case target != "" && weakIsSecret(target, weakGoLong(g, call, above), filled):
		hit.Subject = strings.Clone(target)
	case !weakIsDelay(target) && weakIsSecret(method, false, false):
		hit.Subject = method
	default:
		return rules.Hit{}, false
	}
	return hit, true
}

func weakIsDelay(name string) bool {
	return slices.ContainsFunc(goCodeWords(name), func(w string) bool {
		return slices.Contains([]string{"delay", "jitter", "wait", "timeout", "sleep", "backoff", "ttl", "interval"}, w)
	})
}

// weakGoTarget is the name of what a value becomes, as far as it is still
// itself. filled says that it is a part of what has the name.
func weakGoTarget(g *goCode, fn *goFunc, call *ast.CallExpr, above []ast.Node) (name string, filled bool) {
	at := call.Pos()
	for i := len(above) - 1; i >= max(0, len(above)-20); i-- {
		switch n := above[i].(type) {
		case *ast.CallExpr:
			if n.Fun.Pos() <= at && at < n.Fun.End() {
				continue // a method of the value
			}
			if !weakGoKeeps(g, fn, n) {
				return "", false
			}
		case *ast.BinaryExpr:
			switch n.Op {
			case token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ, token.LAND, token.LOR:
				return "", false
			}
		case *ast.KeyValueExpr:
			switch k := n.Key.(type) {
			case *ast.Ident:
				return k.Name, false
			case *ast.BasicLit:
				key, _ := strconv.Unquote(k.Value)
				return key, false
			}
			return "", false
		case *ast.ValueSpec:
			for j, v := range n.Values {
				if v.Pos() <= at && at < v.End() && j < len(n.Names) {
					return n.Names[j].Name, false
				}
			}
			return "", false
		case *ast.AssignStmt:
			for j, r := range n.Rhs {
				if r.Pos() <= at && at < r.End() && len(n.Lhs) == len(n.Rhs) {
					l := n.Lhs[j]
					if x, ok := l.(*ast.IndexExpr); ok {
						return goCodePath(x.X), true
					}
					return goCodePath(l), false
				}
			}
			return "", false
		case *ast.IndexExpr, *ast.SelectorExpr, *ast.ParenExpr, *ast.UnaryExpr, *ast.SliceExpr, *ast.CompositeLit:
		default:
			return "", false
		}
	}
	return "", false
}

// weakGoLong reports a number drawn from a thousand or more: long enough to be
// sent to somebody as a code.
func weakGoLong(g *goCode, call *ast.CallExpr, above []ast.Node) bool {
	long := false
	see := func(e ast.Expr) {
		if b, ok := e.(*ast.BasicLit); ok && b.Kind == token.INT {
			long = long || weakIsLong(b.Value)
		}
	}
	for _, a := range call.Args {
		see(a)
	}
	for i := len(above) - 1; i >= max(0, len(above)-4); i-- {
		if b, ok := above[i].(*ast.BinaryExpr); ok {
			see(b.X)
			see(b.Y)
		}
	}
	return long
}

func weakIsLong(number string) bool {
	n, err := strconv.ParseFloat(strings.ReplaceAll(number, "_", ""), 64)
	return err == nil && n >= 1000
}

// --- TypeScript and JavaScript ---

func weakScriptHits(f *rules.File) []rules.Hit {
	if scriptIsMinified(f) {
		return nil
	}
	root, err := f.Tree()
	if err != nil {
		return nil
	}
	var hits []rules.Hit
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
			}
			if v := n.ChildByFieldName(value); v != nil && v.Type() == "false" &&
				scriptName(f, n.ChildByFieldName(key)) == "rejectUnauthorized" && !weakIsPermission(fn.name) && !weakScriptAsked(f, above) {
				hits = append(hits, rules.Hit{Kind: "tls_off", Line: scriptLine(n), Symbol: fn.name, Subject: "rejectUnauthorized", Note: weakTLSNote})
			}
		case "call_expression":
			weakScriptCall(f, n, above, fn, of(fn))
			if subject := weakScriptRandom(f, n, above, fn); subject != "" && !said[place{fn, subject}] {
				said[place{fn, subject}] = true
				hits = append(hits, rules.Hit{
					Kind: "weak_random", Line: scriptLine(n), Symbol: fn.name, Subject: subject,
					Note: strings.NewReplacer("%s can", "Math.random can", "%s", "crypto.getRandomValues or crypto.randomBytes").Replace(weakRandomNote),
				})
			}
		}
		return true
	})
	if !leaked {
		for _, w := range order {
			hits = append(hits, w.hits()...)
		}
	}
	return hits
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
			w.add(at, scriptLine(call), hash, password, fn.name)
			return
		}
	}
	if weakHashesPasswords(fn.name) {
		w.add(at, scriptLine(call), hash, "", fn.name)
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
					switch x := callee.ChildByFieldName("object"); x.Type() {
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
