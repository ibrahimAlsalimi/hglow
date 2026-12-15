// Package sanitize is the security boundary between untrusted HTML and the
// terminal. Every piece of text and every URL passes through it exactly once,
// when the document tree is built, so later stages may assume clean input.
package sanitize

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Text removes everything a terminal could interpret as a command, and
// invisible characters that can make text look different from what it is.
// Tabs and newlines survive: the caller handles whitespace.
func Text(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\f' || r == '\r':
			return r
		case r == ' ' || r == ' ': // line and paragraph separators
			return '\n'
		case r < 0x20 || (r >= 0x7f && r <= 0x9f): // C0, DEL, C1 (0x9b is CSI)
			return -1
		case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069: // bidi overrides
			return -1
		case r == 0xad, r == 0x34f, r == 0x200b, r >= 0x2060 && r <= 0x2065, r == 0xfeff:
			return -1 // soft hyphen, joiners and zero-width padding
		case r == 0x10eeee: // Kitty image placeholder: mail must not forge one
			return -1
		case r == utf8.RuneError:
			return '�'
		}
		return r
	}, s)
}

// Blank reports whether s has nothing visible in it.
func Blank(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) && !unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}
