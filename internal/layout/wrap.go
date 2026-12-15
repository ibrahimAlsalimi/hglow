package layout

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"hglow/internal/doc"
)

// cluster is one user-perceived character: a base with its accents, an Arabic
// letter with its vowel marks, or a whole emoji sequence. Wrapping works on
// these, so it can never cut a character in half.
type cluster struct {
	text     string
	width    int
	style    doc.Style
	canBreak bool // Unicode allows a line break after it
	rows     int  // height of an image, 0 for text
}

// isSpace is false for button padding, which must survive at line edges.
func (c cluster) isSpace() bool { return c.text == " " && !c.style.Button && c.rows == 0 }

func (e *engine) paragraph(b *doc.Block, width int) []Line {
	var lines []Line
	blank := false
	cs := e.clusters(b.Spans, width)
	if len(cs) == 0 { // only decoration that is not shown
		return nil
	}
	for _, hard := range splitLines(cs) {
		if b.Kind == doc.Paragraph {
			// <br><br> gives one blank line, a longer run no more than that.
			if isBlank(hard) {
				if !blank {
					lines = append(lines, Line{})
				}
				blank = true
				continue
			}
			blank = false
		}
		for _, cs := range wrap(hard, width, b.Kind == doc.Pre) {
			for _, l := range rows(cs) {
				if b.Kind == doc.Pre { // code gets an even right edge
					fill := space(width - l.Width())
					fill.Style.Code = true
					l.Segs = append(l.Segs, fill)
				}
				lines = append(lines, align(l, b, width))
			}
		}
	}
	return lines
}

// clusters segments the whole paragraph at once, because a character or a
// break opportunity can span two styles, and then maps styles back by offset.
func (e *engine) clusters(spans []doc.Span, width int) []cluster {
	var all strings.Builder
	for _, s := range spans {
		all.WriteString(s.Text)
	}
	var out []cluster
	rest, state := all.String(), -1
	pos, idx, end := 0, 0, 0
	if len(spans) > 0 {
		end = len(spans[0].Text)
	}
	for rest != "" {
		var text string
		var bounds int
		text, rest, bounds, state = uniseg.StepString(rest, state)
		for pos >= end && idx+1 < len(spans) {
			idx++
			end += len(spans[idx].Text)
		}
		pos += len(text)
		c := cluster{text: text, style: spans[idx].Style,
			canBreak: bounds&uniseg.MaskLine != uniseg.LineDontBreak}
		if text == " " { // looks like a space, but canBreak stays false
			c.text = " "
		}
		c.width = ansi.StringWidth(c.text)
		out = append(out, c)
	}
	return e.images(out, width)
}

// images replaces the description of every image that can be shown by one
// large cluster. Pictures that are pure decoration have no description; they
// vanish when not shown.
func (e *engine) images(cs []cluster, width int) []cluster {
	if !slices.ContainsFunc(cs, func(c cluster) bool { return c.style.Image != 0 }) {
		return cs
	}
	var out []cluster
	for i := 0; i < len(cs); {
		id, from := cs[i].style.Image, i
		for i++; id != 0 && i < len(cs) && cs[i].style.Image == id; i++ {
		}
		if id == 0 {
			out = append(out, cs[from])
			continue
		}
		cols, rows := e.size(id, width)
		switch {
		case rows > 0:
			if n := len(out); n > 0 {
				out[n-1].canBreak = true
			}
			out = append(out, cluster{text: strings.Repeat(" ", cols), width: cols,
				style: cs[from].style, canBreak: true, rows: rows})
		case cs[from].text != doc.Decoration:
			out = append(out, cs[from:i]...)
		case i < len(cs) && cs[i].isSpace() && (len(out) == 0 || out[len(out)-1].isSpace()):
			i++ // do not leave two spaces around the gap
		}
	}
	// Without its decoration a paragraph may begin or end in line breaks.
	empty := func(c cluster) bool { return c.isSpace() || c.text == "\n" }
	for len(out) > 0 && empty(out[0]) && cs[0].text == doc.Decoration {
		out = out[1:]
	}
	for len(out) > 0 && empty(out[len(out)-1]) {
		out = out[:len(out)-1]
	}
	return out
}

func splitLines(cs []cluster) [][]cluster {
	var out [][]cluster
	start := 0
	for i, c := range cs {
		if c.text == "\n" {
			out = append(out, cs[start:i])
			start = i + 1
		}
	}
	return append(out, cs[start:])
}

func isBlank(cs []cluster) bool {
	for _, c := range cs {
		if strings.TrimSpace(c.text) != "" || c.rows > 0 {
			return false
		}
	}
	return true
}

// wrap breaks greedily at the last opportunity that fits. A word longer than
// the line, usually a URL, is cut at the edge.
func wrap(cs []cluster, width int, pre bool) [][]cluster {
	var out [][]cluster
	start, brk, w := 0, -1, 0
	emit := func(end int) {
		l := cs[start:end]
		for len(l) > 0 && l[len(l)-1].isSpace() {
			l = l[:len(l)-1]
		}
		out = append(out, l)
		start = end
		for !pre && start < len(cs) && cs[start].isSpace() {
			start++
		}
	}
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		// A space may hang over the edge; it is trimmed if the line ends there.
		if w+c.width > width && i > start && !(c.isSpace() && !pre) {
			if brk > start && !pre {
				emit(brk)
			} else {
				emit(i)
			}
			brk, w = -1, 0
			i = start - 1 // measure again from the new line start
			continue
		}
		w += c.width
		if c.canBreak {
			brk = i + 1
		}
	}
	if start < len(cs) || len(out) == 0 {
		emit(len(cs))
	}
	return out
}

// rows turns one wrapped line into screen lines. Usually that is a single one.
// With images it is as high as the highest, and text stands at the bottom.
func rows(cs []cluster) []Line {
	height := 1
	for _, c := range cs {
		height = max(height, c.rows)
	}
	out := make([]Line, height)
	for y := range out {
		up := height - y // 1 for the bottom line
		l := &out[y]
		for i := 0; i < len(cs); {
			if c := cs[i]; c.rows > 0 {
				s := space(c.width)
				if up <= c.rows {
					s.Style = c.style
					s.ImgRow, s.ImgRows = c.rows-up+1, c.rows
				}
				l.Segs = append(l.Segs, s)
				i++
				continue
			}
			s := Segment{Style: cs[i].style}
			var text strings.Builder
			for ; i < len(cs) && cs[i].rows == 0 && cs[i].style == s.Style; i++ {
				text.WriteString(cs[i].text)
				s.Width += cs[i].width
			}
			if s.Text = text.String(); up > 1 {
				s = space(s.Width)
			}
			l.Segs = append(l.Segs, s)
		}
	}
	return out
}

func align(l Line, b *doc.Block, width int) Line {
	a := b.Align
	if a == doc.AlignStart && b.RTL {
		a = doc.AlignRight
	}
	free := width - l.Width()
	if a == doc.AlignCenter {
		free /= 2
	} else if a != doc.AlignRight {
		free = 0
	}
	if free > 0 && len(l.Segs) > 0 {
		l.Segs = append([]Segment{space(free)}, l.Segs...)
	}
	return l
}
