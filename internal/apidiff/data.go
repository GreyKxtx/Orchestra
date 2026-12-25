package apidiff

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	ofContract  = regexp.MustCompile(`(?i)openapi|swagger|\.schema\.`)
	hasContract = regexp.MustCompile(`(?m)^[\s{]*["']?(?:openapi|swagger)["']?\s*:|json-schema\.org|[{,]\s*"(?:openapi|swagger)"\s*:`)
	ownRef      = regexp.MustCompile(`^#/(?:components/schemas|definitions|\$defs)/([^/]+)$`)
	httpVerbs   = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}
)

// data reads a description of an API or a JSON Schema. Other files of these
// kinds promise nothing here.
func (b *builder) data(src []byte) string {
	if !ofContract.MatchString(path.Base(b.file)) && !hasContract.Match(src) {
		return ""
	}
	var top *yaml.Node
	var err error
	if strings.EqualFold(path.Ext(b.file), ".json") {
		top, err = fromJSON(src)
	} else {
		top, err = fromYAML(src)
	}
	if err != nil {
		return whyBroken
	}
	d := description{b, OpenAPI}
	switch {
	case d.get(top, "openapi") != nil || d.get(top, "swagger") != nil:
		info := d.get(top, "info")
		if v := value(d.get(info, "version")); v != "" {
			name := "info.version"
			if title := value(d.get(info, "title")); title != "" {
				name += " (" + title[:min(len(title), 100)] + ")"
			}
			b.version(b.file, name, v)
		}
		d.paths(d.get(top, "paths"))
		d.types(d.get(d.get(top, "components"), "schemas"))
		d.types(d.get(top, "definitions"))
	case strings.Contains(value(d.get(top, "$schema")), "json-schema.org"):
		d.kind = Schema
		name, _, _ := strings.Cut(path.Base(b.file), ".") // a title often has the version in it
		name = cmp.Or(name, "schema")
		if v := value(d.get(top, "version")); v != "" && b.fits(name) {
			b.version(b.file, "schema "+name, v)
		}
		if b.add(Schema, name, max(top.Line, 1)) {
			b.s.types[key(Schema, name)] = true
			d.fields(name, top, 0)
		}
		d.types(d.get(top, "$defs"))
		d.types(d.get(top, "definitions"))
	}
	return ""
}

func fromYAML(src []byte) (top *yaml.Node, err error) {
	defer func() {
		if recover() != nil { // the parser is not ours
			top, err = nil, errors.New(whyBroken)
		}
	}()
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, errors.New(whyEmpty)
	}
	return doc.Content[0], nil
}

// fromJSON gives the same nodes: YAML does not take every JSON.
func fromJSON(src []byte) (*yaml.Node, error) {
	src = bytes.TrimPrefix(src, []byte("\ufeff"))
	d := json.NewDecoder(bytes.NewReader(src))
	d.UseNumber()
	doc := &yaml.Node{Kind: yaml.SequenceNode}
	open := []*yaml.Node{doc}
	line, seen := 1, 0
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) && len(open) == 1 && len(doc.Content) == 1 {
			return doc.Content[0], nil
		}
		if err != nil {
			return nil, err
		}
		to := int(d.InputOffset())
		line += bytes.Count(src[seen:to], []byte("\n"))
		seen = to
		n := &yaml.Node{Kind: yaml.ScalarNode, Line: line}
		switch t := t.(type) {
		case json.Delim:
			switch t {
			case '{':
				n.Kind = yaml.MappingNode
			case '[':
				n.Kind = yaml.SequenceNode
			default:
				open = open[:len(open)-1]
				continue
			}
		case string:
			n.Value = t
		case json.Number:
			n.Value = t.String()
		}
		in := open[len(open)-1]
		in.Content = append(in.Content, n)
		if n.Kind != yaml.ScalarNode {
			if len(open) > 5000 {
				return nil, errors.New(whyDeep)
			}
			open = append(open, n)
		}
	}
}

type description struct {
	*builder
	kind string
}

func follow(n *yaml.Node) *yaml.Node {
	for range 10 {
		if n == nil || n.Kind != yaml.AliasNode {
			return n
		}
		n = n.Alias
	}
	return nil
}

func value(n *yaml.Node) string {
	if n = follow(n); n == nil || n.Kind != yaml.ScalarNode {
		return ""
	}
	return n.Value
}

// each goes through a mapping.
func (d *description) each(n *yaml.Node, do func(key, value *yaml.Node)) {
	if n = follow(n); n == nil || n.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(n.Content) && d.spend(1); i += 2 {
		if k := follow(n.Content[i]); k != nil && k.Kind == yaml.ScalarNode {
			if k.Value == "<<" { // what is brought in from elsewhere is not followed
				d.why = whyInPart
				continue
			}
			do(k, follow(n.Content[i+1]))
		}
	}
}

func (d *description) get(n *yaml.Node, name string) (found *yaml.Node) {
	d.each(n, func(k, v *yaml.Node) {
		if k.Value == name {
			found = v
		}
	})
	return found
}

func (d *description) paths(paths *yaml.Node) {
	d.each(paths, func(at, item *yaml.Node) {
		if !strings.HasPrefix(at.Value, "/") || !d.fits(at.Value) {
			return
		}
		if d.get(item, "$ref") != nil {
			d.why = whyInPart
		}
		for _, verb := range httpVerbs {
			how := d.get(item, verb)
			if how == nil {
				continue
			}
			route := strings.ToUpper(verb) + " " + plainPath(at.Value)
			d.add(d.kind, route, max(how.Line, at.Line))
			for _, list := range []*yaml.Node{d.get(item, "parameters"), d.get(how, "parameters")} {
				if list == nil || list.Kind != yaml.SequenceNode {
					continue
				}
				for _, p := range list.Content {
					if !d.spend(1) {
						return
					}
					p = follow(p)
					if ref := value(d.get(p, "$ref")); ref != "" {
						d.link(d.kind, route, "?"+ref[:min(len(ref), 100)])
					} else if name := value(d.get(p, "name")); name != "" && value(d.get(p, "in")) != "path" {
						d.add(d.kind, route+" ?"+name, p.Line)
					}
				}
			}
		}
	})
}

func (d *description) types(all *yaml.Node) {
	d.each(all, func(name, n *yaml.Node) {
		if d.add(d.kind, name.Value, name.Line) {
			d.s.types[key(d.kind, name.Value)] = true
			d.fields(name.Value, n, 0)
		}
	})
}

func (d *description) fields(prefix string, n *yaml.Node, deep int) {
	if deep > mostDeep {
		d.why = whyDeep
		return
	}
	d.each(n, func(k, v *yaml.Node) {
		switch k.Value {
		case "$ref":
			ref := value(v)
			if m := ownRef.FindStringSubmatch(ref); m != nil {
				d.link(d.kind, prefix, m[1])
			} else if ref != "" {
				d.link(d.kind, prefix, "?"+ref[:min(len(ref), 100)])
			}
		case "properties":
			d.each(v, func(name, of *yaml.Node) {
				if at := prefix + "." + name.Value; d.add(d.kind, at, name.Line) {
					d.fields(at, of, deep+1)
				}
			})
		case "items", "additionalProperties":
			d.fields(prefix, v, deep+1)
		case "allOf", "oneOf", "anyOf":
			if v != nil && v.Kind == yaml.SequenceNode {
				for _, part := range v.Content {
					if !d.spend(1) {
						return
					}
					d.fields(prefix, part, deep+1)
				}
			}
		}
	})
}
