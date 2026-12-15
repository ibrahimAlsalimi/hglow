// Package css implements the small part of CSS that matters for reading mail:
// declarations, simple selectors, the cascade, lengths and colors.
package css

import (
	"strconv"
	"strings"
)

// Decl is one declaration with a lower-case name. Shorthands that matter to
// us are already expanded, so each property has exactly one name.
type Decl struct {
	Name, Value string
	Important   bool
}

// Props maps property names to their final values.
type Props map[string]string

// Get returns a property value in lower case, or "".
func (p Props) Get(name string) string { return strings.ToLower(p[name]) }

// ParseDecls parses the contents of a style attribute or a rule body.
func ParseDecls(s string) []Decl {
	var out []Decl
	for _, d := range splitTop(stripComments(s), ';') {
		name, value, ok := strings.Cut(d, ":")
		if !ok {
			continue
		}
		name = strings.ToLower(strings.TrimSpace(name))
		value = strings.TrimSpace(value)
		imp := false
		if i := strings.LastIndexByte(value, '!'); i >= 0 &&
			strings.EqualFold(strings.TrimSpace(value[i+1:]), "important") {
			value, imp = strings.TrimSpace(value[:i]), true
		}
		if name == "" || value == "" {
			continue
		}
		expand(name, value, func(n, v string) { out = append(out, Decl{n, v, imp}) })
	}
	return out
}

// Cascade merges declaration lists given in increasing priority. Important
// declarations beat all normal ones.
func Cascade(lists ...[]Decl) Props {
	p := Props{}
	for _, important := range []bool{false, true} {
		for _, l := range lists {
			for _, d := range l {
				if d.Important == important {
					p[d.Name] = d.Value
				}
			}
		}
	}
	return p
}

// expand rewrites shorthands into the longhands this program looks at, so that
// "background" and "background-color" override each other in source order.
func expand(name, value string, emit func(name, value string)) {
	switch name {
	case "background":
		emit("background-color", backgroundColor(value))
	case "background-image":
		// A gradient counts as its first color; a picture is never loaded.
		if c := backgroundColor(value); c != "transparent" {
			emit("gradient-color", c)
		}
	case "margin", "padding":
		f := strings.Fields(value)
		if len(f) == 0 || len(f) > 4 {
			return
		}
		for i, side := range []string{"top", "right", "bottom", "left"} {
			// One to four values: a missing side copies its opposite.
			for i >= len(f) {
				i = max(i-2, 0)
			}
			emit(name+"-"+side, f[i])
		}
	case "font":
		for _, f := range strings.Fields(strings.ToLower(value)) {
			size, _, _ := strings.Cut(f, "/")
			_, isSize := Length(size, 16)
			switch n, err := strconv.Atoi(f); {
			case f == "bold" || f == "bolder" || err == nil && n >= 100 && n <= 900:
				emit("font-weight", f)
			case f == "italic" || f == "oblique":
				emit("font-style", f)
			case isSize:
				emit("font-size", size)
				return // only the family follows
			}
		}
	default:
		emit(name, value)
	}
}

// backgroundColor finds the color in a background shorthand, or the first one
// in a gradient.
func backgroundColor(v string) string {
	v = strings.ToLower(v)
	for _, f := range splitTop(v, ' ') {
		if _, ok := ParseColor(f); ok {
			return f
		}
	}
	if _, args, ok := strings.Cut(v, "gradient("); ok {
		for _, stop := range splitTop(args, ',') {
			for _, f := range splitTop(strings.TrimSpace(stop), ' ') {
				if _, ok := ParseColor(f); ok {
					return f
				}
			}
		}
	}
	return "transparent"
}

func stripComments(s string) string {
	if !strings.Contains(s, "/*") {
		return s
	}
	var b strings.Builder
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		b.WriteByte(' ')
		j := strings.Index(s[i+2:], "*/")
		if j < 0 {
			return b.String()
		}
		s = s[i+2+j+2:]
	}
}

// splitTop splits s at sep, ignoring separators inside quotes or parentheses,
// as in url(data:image/png;base64,...).
func splitTop(s string, sep byte) []string {
	var out []string
	start := 0
	scanTop(s, func(i int, c byte) bool {
		if c == sep {
			out = append(out, s[start:i])
			start = i + 1
		}
		return true
	})
	return append(out, s[start:])
}

// scanTop calls f for each byte outside quotes and parentheses until f
// returns false.
func scanTop(s string, f func(i int, c byte) bool) {
	var quote byte
	depth := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')' && depth > 0:
			depth--
		case depth == 0:
			if !f(i, c) {
				return
			}
		}
	}
}

// Length converts a CSS length to pixels. em is the size that "1em" and "100%"
// stand for.
func Length(v string, em float64) (px float64, ok bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	n := 0
	for n < len(v) && (v[n] >= '0' && v[n] <= '9' || v[n] == '.' || n == 0 && (v[n] == '-' || v[n] == '+')) {
		n++
	}
	f, err := strconv.ParseFloat(v[:n], 64)
	if err != nil {
		return 0, false
	}
	switch strings.TrimSpace(v[n:]) {
	case "", "px":
		return f, true
	case "em":
		return f * em, true
	case "rem":
		return f * 16, true
	case "%":
		return f * em / 100, true
	case "pt":
		return f * 4 / 3, true
	}
	return 0, false
}
