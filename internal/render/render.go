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

// Renderer turns lines of one document into terminal output.
type Renderer struct {
	doc   *doc.Document
	theme Theme
	codes map[doc.Style]string // SGR codes, computed once per style
}

// New returns a Renderer for d.
func New(d *doc.Document, t Theme) *Renderer {
	return &Renderer{doc: d, theme: t, codes: map[doc.Style]string{}}
}

// Write writes styled text with OSC 8 hyperlinks.
func (r *Renderer) Write(w io.Writer, lines []layout.Line) error {
	bw := bufio.NewWriter(w)
	for _, l := range lines {
		bw.WriteString(r.Line(l))
		bw.WriteByte('\n')
	}
	return bw.Flush()
}

// Line renders one line. Each line resets its own styles and closes its own
// links, so lines can be printed in any order.
func (r *Renderer) Line(l layout.Line) string {
	var b strings.Builder
	link, codes := 0, ""
	for _, s := range l.Segs {
		if s.Text == "" {
			continue
		}
		if next := r.sgr(s.Style); next != codes {
			if codes != "" {
				b.WriteString("\x1b[0m")
			}
			if codes = next; codes != "" {
				b.WriteString("\x1b[" + codes + "m")
			}
		}
		if s.Style.Link != link {
			if link = s.Style.Link; link == 0 {
				b.WriteString(closeLink)
			} else {
				// The shared id joins the pieces of a link that wraps.
				fmt.Fprintf(&b, "\x1b]8;id=hglow-%d;%s\x1b\\", link, r.doc.Links[link-1].URL)
			}
		}
		b.WriteString(s.Text)
	}
	if link != 0 {
		b.WriteString(closeLink)
	}
	if codes != "" {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

const closeLink = "\x1b]8;;\x1b\\"

func (r *Renderer) sgr(s doc.Style) string {
	// The codes do not depend on which link or image it is.
	s.Link, s.Image = min(s.Link, 1), min(s.Image, 1)
	if c, ok := r.codes[s]; ok {
		return c
	}
	var codes []string
	add := func(on bool, code string) {
		if on {
			codes = append(codes, code)
		}
	}
	add(s.Bold || s.Warn || s.Button, "1")
	add(s.Faint, "2")
	add(s.Italic, "3")
	add(s.Underline || s.Link != 0 && !s.Button, "4")
	// Without colors, reverse video still shows boxes and marks.
	add(r.theme.NoColor && (s.Button != (s.Mark != doc.NoMark)), "7")
	add(s.Strike, "9")
	fg, bg := r.theme.colors(s)
	add(fg.IsSet(), fmt.Sprintf("38;2;%d;%d;%d", fg.R, fg.G, fg.B))
	add(bg.IsSet(), fmt.Sprintf("48;2;%d;%d;%d", bg.R, bg.G, bg.B))
	c := strings.Join(codes, ";")
	r.codes[s] = c
	return c
}
