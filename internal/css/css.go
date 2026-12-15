// Package css implements the small part of CSS that matters for reading mail.
package css

import (
	"strconv"
	"strings"
)

// Props maps lower-case property names to their values.
type Props map[string]string

// ParseInline parses the contents of a style attribute. Later declarations
// win, except that they do not override an !important one.
func ParseInline(s string) Props {
	p := Props{}
	important := map[string]bool{}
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
		if name == "" || value == "" || important[name] && !imp {
			continue
		}
		p[name] = value
		important[name] = imp
	}
	return p
}

// Get returns a property value in lower case, or "".
func (p Props) Get(name string) string { return strings.ToLower(p[name]) }

func stripComments(s string) string {
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i+2:], "*/")
		if j < 0 {
			return s[:i]
		}
		s = s[:i] + " " + s[i+2+j+2:]
	}
}

// splitTop splits s at sep, ignoring separators inside quotes or parentheses,
// as in url(data:image/png;base64,...).
func splitTop(s string, sep byte) []string {
	var out []string
	var quote byte
	depth, start := 0, 0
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
		case c == sep && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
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

// Side returns the value for one side of a box property such as "margin",
// honouring the one-to-four value shorthand. side is top, right, bottom or left.
func (p Props) Side(prop, side string) string {
	if v := p.Get(prop + "-" + side); v != "" {
		return v
	}
	f := strings.Fields(p.Get(prop))
	if len(f) == 0 {
		return ""
	}
	idx := map[string][4]int{ // index by number of values given
		"top": {0, 0, 0, 0}, "right": {0, 1, 1, 1},
		"bottom": {0, 0, 2, 2}, "left": {0, 1, 1, 3},
	}[side][min(len(f), 4)-1]
	return f[idx]
}
