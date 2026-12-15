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

	// For one row of an image, ImgRow counts from 1 to ImgRows and Text is
	// blank. Style.Image says which image.
	ImgRow, ImgRows int
}

// Sizer returns the size of an image in cells when at most maxCols columns are
// available. Zero rows means that the image is not shown and its description
// takes its place.
type Sizer func(image, maxCols int) (cols, rows int)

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

// Layout lays the whole document out without images.
func Layout(d *doc.Document, width int) []Line {
	return WithImages(d, width, func(int, int) (int, int) { return 0, 0 })
}

// WithImages lays the whole document out, leaving room for images.
func WithImages(d *doc.Document, width int, size Sizer) []Line {
	e := &engine{size: size}
	return e.block(d.Root, max(width, 1)).lines
}

type engine struct{ size Sizer }

func (e *engine) block(b *doc.Block, width int) box {
	if b.BG.IsSet() {
		return e.painted(b, width)
	}
	out := e.unpainted(b, width)
	out.top, out.bottom = max(out.top, b.PadTop), max(out.bottom, b.PadBottom)
	return out
}

// painted fills a block's background. Margins of its contents cannot leave
// the box, so they become blank lines inside it.
func (e *engine) painted(b *doc.Block, width int) box {
	side := 2
	if width < 40 {
		side = 1
	}
	if width < minInner {
		side = 0
	}
	plain := *b
	plain.Top, plain.Bottom = 0, 0
	inner := e.unpainted(&plain, width-2*side)
	out := box{top: b.Top, bottom: b.Bottom}
	if len(inner.lines) == 0 {
		return out
	}
	for range max(inner.top, b.PadTop) {
		out.lines = append(out.lines, Line{})
	}
	out.lines = append(out.lines, inner.lines...)
	for range max(inner.bottom, b.PadBottom) {
		out.lines = append(out.lines, Line{})
	}
	for i, l := range out.lines {
		segs := append([]Segment{space(side)}, l.Segs...)
		segs = append(segs, space(width-side-l.Width()))
		for j := range segs {
			if !segs[j].Style.BG.IsSet() {
				segs[j].Style.BG = b.BG
			}
		}
		out.lines[i].Segs = segs
	}
	return out
}

func (e *engine) unpainted(b *doc.Block, width int) box {
	out := box{top: b.Top, bottom: b.Bottom}
	switch b.Kind {
	case doc.Spacer:
	case doc.Rule:
		out.lines = []Line{{[]Segment{seg(strings.Repeat("─", width), doc.Style{Faint: true})}}}
	case doc.Paragraph, doc.Pre:
		out.lines = e.paragraph(b, width)
	case doc.ListItem:
		if b.Marker == "" {
			return merge(out, e.children(b, width))
		}
		return merge(out, e.prefixed(b, width, b.Marker+" "))
	case doc.Quote:
		return merge(out, e.prefixed(b, width, "│ "))
	case doc.Indent:
		return merge(out, e.prefixed(b, width, "  "))
	case doc.Table:
		out.lines = e.table(b, width)
	default:
		return merge(out, e.children(b, width))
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
func (e *engine) children(b *doc.Block, width int) box {
	var out box
	gap := 0
	for _, ch := range b.Children {
		c := e.block(ch, width)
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
func (e *engine) prefixed(b *doc.Block, width int, prefix string) box {
	pw := ansi.StringWidth(prefix)
	if width-pw < minInner {
		return e.children(b, width)
	}
	out := e.children(b, width-pw)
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
