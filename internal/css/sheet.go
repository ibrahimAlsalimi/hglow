package css

import (
	"cmp"
	"slices"
	"strings"
)

// Element is what selectors are matched against. Keeping it an interface
// means this package does not depend on the HTML parser.
type Element interface {
	Tag() string
	ID() string
	Classes() []string
	Parent() Element // nil at the top
}

// maxRules stops a hostile stylesheet from making every element slow.
const maxRules = 20000

// maxTests bounds the selector tests for one document, for the same reason.
// Past it, elements simply go unstyled. Real mail stays far below.
const maxTests = 2_000_000

// compound is a selector without combinators, such as "a.button#main".
type compound struct {
	tag, id string
	classes []string
	child   bool // joined to the next compound by ">" instead of a space
}

type rule struct {
	sel   []compound // outermost first
	spec  int        // specificity
	order int
	decls []Decl
}

// Sheet holds all <style> rules of a document.
type Sheet struct {
	// Rules are filed under the most specific part of their last compound, so
	// an element is only tested against rules that could match.
	index map[string][]*rule
	count int
	tests int
}

// Add parses a stylesheet and appends its rules.
func (s *Sheet) Add(text string) {
	text = strings.NewReplacer("<!--", " ", "-->", " ").Replace(stripComments(text))
	s.block(text, 0)
}

func (s *Sheet) block(text string, depth int) {
	for text != "" && s.count < maxRules {
		// Find the end of the prelude: "{" opens a body, ";" ends an at-rule.
		end, stop := len(text), byte(0)
		scanTop(text, func(i int, c byte) bool {
			if c == '{' || c == '}' || c == ';' {
				end, stop = i, c
				return false
			}
			return true
		})
		prelude := strings.TrimSpace(text[:end])
		if end == len(text) {
			return
		}
		text = text[end+1:]
		if stop != '{' {
			continue
		}
		// Find the matching "}". A missing one means the body runs to the end.
		level, end := 1, len(text)
		scanTop(text, func(i int, c byte) bool {
			switch c {
			case '{':
				level++
			case '}':
				level--
			}
			if level == 0 {
				end = i
				return false
			}
			return true
		})
		body := text[:end]
		text = text[min(end+1, len(text)):]

		if strings.HasPrefix(prelude, "@") {
			name, query, _ := strings.Cut(prelude[1:], " ")
			if strings.EqualFold(name, "media") && MediaApplies(query) && depth < 4 {
				s.block(body, depth+1)
			}
			continue
		}
		decls := ParseDecls(body)
		if len(decls) == 0 {
			continue
		}
		for _, sel := range splitTop(prelude, ',') {
			if c, ok := parseSelector(sel); ok && s.count < maxRules {
				s.add(c, decls)
			}
		}
	}
}

// MediaApplies accepts only queries that are true on any screen. Size and
// dark-mode queries are left out: the sender's default design is the one
// we adapt.
func MediaApplies(query string) bool {
	for _, q := range strings.Split(strings.ToLower(query), ",") {
		switch strings.TrimSpace(q) {
		case "", "all", "screen", "only screen":
			return true
		}
	}
	return false
}

// parseSelector rejects everything beyond tags, classes, ids, descendants and
// children. Such a rule is dropped, which is what browsers do with syntax
// they do not know.
func parseSelector(sel string) ([]compound, bool) {
	sel = strings.ReplaceAll(sel, ">", " > ")
	var out []compound
	for _, part := range strings.Fields(sel) {
		if part == ">" {
			if len(out) == 0 || out[len(out)-1].child {
				return nil, false
			}
			out[len(out)-1].child = true
			continue
		}
		part = strings.TrimSuffix(part, ":link")
		if strings.ContainsAny(part, `:[]+~\()"'`) {
			return nil, false
		}
		var c compound
		n := strings.IndexAny(part, ".#")
		if n < 0 {
			n = len(part)
		}
		if c.tag = strings.ToLower(part[:n]); c.tag == "*" {
			c.tag = ""
		}
		for rest := part[n:]; rest != ""; {
			kind := rest[0]
			rest = rest[1:]
			n := strings.IndexAny(rest, ".#")
			if n < 0 {
				n = len(rest)
			}
			if n == 0 {
				return nil, false
			}
			if kind == '#' {
				c.id = rest[:n]
			} else {
				c.classes = append(c.classes, rest[:n])
			}
			rest = rest[n:]
		}
		out = append(out, c)
	}
	return out, len(out) > 0 && !out[len(out)-1].child
}

func (s *Sheet) add(sel []compound, decls []Decl) {
	r := &rule{sel: sel, order: s.count, decls: decls}
	for _, c := range sel {
		if c.id != "" {
			r.spec += 1 << 20
		}
		r.spec += len(c.classes) << 10
		if c.tag != "" {
			r.spec++
		}
	}
	last := sel[len(sel)-1]
	key := last.tag
	if len(last.classes) > 0 {
		key = "." + last.classes[0]
	}
	if last.id != "" {
		key = "#" + last.id
	}
	if s.index == nil {
		s.index = map[string][]*rule{}
	}
	s.index[key] = append(s.index[key], r)
	s.count++
}

// Match returns the declarations that apply to e, weakest first.
func (s *Sheet) Match(e Element) []Decl {
	if s.count == 0 {
		return nil
	}
	keys := []string{"", e.Tag(), "#" + e.ID()}
	for _, c := range e.Classes() {
		keys = append(keys, "."+c)
	}
	slices.Sort(keys)
	var hits []*rule
	for _, k := range slices.Compact(keys) {
		for _, r := range s.index[k] {
			if s.tests++; s.tests > maxTests {
				return nil
			}
			if s.matches(r.sel, e) {
				hits = append(hits, r)
			}
		}
	}
	slices.SortFunc(hits, func(a, b *rule) int {
		return cmp.Or(cmp.Compare(a.spec, b.spec), cmp.Compare(a.order, b.order))
	})
	var out []Decl
	for _, r := range hits {
		out = append(out, r.decls...)
	}
	return out
}

// matches tests the last compound against e and the others against its
// ancestors. Taking the nearest fitting ancestor is enough for the selectors
// found in mail; only odd mixes of " " and ">" would need backtracking.
func (s *Sheet) matches(sel []compound, e Element) bool {
	i := len(sel) - 1
	if !sel[i].matches(e) {
		return false
	}
	for i--; i >= 0; i-- {
		e = e.Parent()
		for e != nil && !sel[i].matches(e) {
			if sel[i].child {
				return false
			}
			s.tests++
			e = e.Parent()
		}
		if e == nil {
			return false
		}
	}
	return true
}

func (c compound) matches(e Element) bool {
	if c.tag != "" && c.tag != e.Tag() || c.id != "" && c.id != e.ID() {
		return false
	}
	for _, want := range c.classes {
		if !slices.Contains(e.Classes(), want) {
			return false
		}
	}
	return true
}
