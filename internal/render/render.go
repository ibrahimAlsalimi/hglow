// Package render writes laid-out lines as terminal output.
package render

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"hglow/internal/doc"
	"hglow/internal/layout"
)

// Plain writes text only, without a single escape code.
func Plain(w io.Writer, lines []layout.Line) error {
	bw := bufio.NewWriter(w)
	for _, l := range lines {
		bw.WriteString(strings.TrimRight(l.Text(), " "))
		bw.WriteByte('\n')
	}
	return bw.Flush() // bufio keeps the first write error and returns it here
}

// ANSI writes styled text with OSC 8 hyperlinks.
func ANSI(w io.Writer, d *doc.Document, lines []layout.Line) error {
	bw := bufio.NewWriter(w)
	for _, l := range lines {
		bw.WriteString(Line(d, l))
		bw.WriteByte('\n')
	}
	return bw.Flush()
}

// Line renders one line. Each line resets its own styles and closes its own
// links, so lines can be printed in any order.
func Line(d *doc.Document, l layout.Line) string {
	var b strings.Builder
	open := 0
	for _, s := range l.Segs {
		if s.Text == "" {
			continue
		}
		if s.Style.Link != open {
			if open = s.Style.Link; open == 0 {
				b.WriteString(closeLink)
			} else {
				// The shared id joins the pieces of a link that wraps.
				fmt.Fprintf(&b, "\x1b]8;id=hglow-%d;%s\x1b\\", open, d.Links[open-1].URL)
			}
		}
		if codes := sgr(s.Style); codes != "" {
			b.WriteString("\x1b[" + codes + "m" + s.Text + "\x1b[0m")
		} else {
			b.WriteString(s.Text)
		}
	}
	if open != 0 {
		b.WriteString(closeLink)
	}
	return b.String()
}

const closeLink = "\x1b]8;;\x1b\\"

func sgr(s doc.Style) string {
	var codes []string
	add := func(on bool, code string) {
		if on {
			codes = append(codes, code)
		}
	}
	add(s.Bold || s.Warn, "1")
	add(s.Faint, "2")
	add(s.Italic, "3")
	add(s.Underline || s.Link != 0, "4")
	add(s.Strike, "9")
	return strings.Join(codes, ";")
}
