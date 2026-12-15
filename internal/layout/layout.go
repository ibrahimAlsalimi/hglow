// Package layout turns a document tree into lines that fit a given width.
// It is a pure function of (document, width), so a resize just calls it again.
package layout

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"hglow/internal/doc"
)

// Segment is a run of text in one style. Width is in terminal cells.
type Segment struct {
	Text  string
	Width int
	Style doc.Style
}

// Line is one screen line, in logical order: right-to-left text is stored in
// reading order and the terminal decides how to draw it.
type Line struct {
	Segs []Segment
}

// Width returns the number of cells the line occupies.
func (l Line) Width() int {
	w := 0
	for _, s := range l.Segs {
		w += s.Width
	}
	return w
}

// Text returns the line without styling.
func (l Line) Text() string {
	var b strings.Builder
	for _, s := range l.Segs {
		b.WriteString(s.Text)
	}
	return b.String()
}

// box is the result of laying out one block. Margins are kept apart from the
// lines because neighbouring margins collapse.
type box struct {
	lines       []Line
	top, bottom int
}

// minInner is the narrowest column worth indenting for. Deeper nesting stops
// shifting to the right instead of squeezing the text away.
const minInner = 12

// Layout lays the whole document out.
func Layout(d *doc.Document, width int) []Line {
	return block(d.Root, max(width, 1)).lines
}

func block(b *doc.Block, width int) box {
	out := box{top: b.Top, bottom: b.Bottom}
	switch b.Kind {
	case doc.Spacer:
	case doc.Rule:
		out.lines = []Line{{[]Segment{seg(strings.Repeat("─", width), doc.Style{Faint: true})}}}
	case doc.Paragraph, doc.Pre:
		out.lines = paragraph(b, width)
	case doc.ListItem:
		if b.Marker == "" {
			return merge(out, children(b, width))
		}
		return merge(out, prefixed(b, width, b.Marker+" "))
	case doc.Quote:
		return merge(out, prefixed(b, width, "│ "))
	case doc.Indent:
		return merge(out, prefixed(b, width, "  "))
	default:
		return merge(out, children(b, width))
	}
	return out
}

// merge collapses a container's own margins with those of its contents.
func merge(own, inner box) box {
	inner.top = max(own.top, inner.top)
	inner.bottom = max(own.bottom, inner.bottom)
	return inner
}

// children stacks child blocks, with the larger of two adjacent margins as the
// gap between them.
func children(b *doc.Block, width int) box {
	var out box
	gap := 0
	for _, ch := range b.Children {
		c := block(ch, width)
		gap = max(gap, c.top)
		if len(c.lines) == 0 { // empty: its margins join the current gap
			gap = max(gap, c.bottom)
			continue
		}
		if len(out.lines) == 0 {
			out.top = gap
		} else {
			for range gap {
				out.lines = append(out.lines, Line{})
			}
		}
		out.lines = append(out.lines, c.lines...)
		gap = c.bottom
	}
	if len(out.lines) == 0 {
		out.top = gap
	} else {
		out.bottom = gap
	}
	return out
}

// prefixed lays children out next to a marker or bar. In right-to-left blocks
// it goes on the right-hand side.
func prefixed(b *doc.Block, width int, prefix string) box {
	pw := ansi.StringWidth(prefix)
	if width-pw < minInner {
		return children(b, width)
	}
	out := children(b, width-pw)
	style := doc.Style{Faint: true}
	for i, l := range out.lines {
		p := prefix
		if b.Kind == doc.ListItem && i > 0 {
			p = strings.Repeat(" ", pw)
		}
		if !b.RTL {
			out.lines[i].Segs = append([]Segment{seg(p, style)}, l.Segs...)
			continue
		}
		p = " " + strings.TrimRight(p, " ")
		if n := strings.TrimSuffix(b.Marker, "."); n != b.Marker && i == 0 {
			p = " ." + n // "1." as seen from the right
		}
		fill := width - l.Width() - ansi.StringWidth(p)
		out.lines[i].Segs = append(l.Segs, space(fill), seg(p, style))
	}
	return out
}

func seg(text string, st doc.Style) Segment {
	return Segment{Text: text, Width: ansi.StringWidth(text), Style: st}
}

func space(n int) Segment {
	return Segment{Text: strings.Repeat(" ", max(n, 0)), Width: max(n, 0)}
}
